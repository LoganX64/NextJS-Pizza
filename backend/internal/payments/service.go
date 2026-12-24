package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/refunds"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	defaultMockPublicKeyID = "mock_public_key"
	defaultListLimit       = 20
	maxListLimit           = 100
	maxPostgresOffset      = int64(1<<31 - 1)
	maxIdempotencyKeyLen   = 255
	maxReasonLen           = 500
	dateLayout             = "2006-01-02"
)

// kolkataLocation is the restaurant timezone used for admin ledger calendar
// day filters. The time/tzdata import embeds the zone database so lookups work
// without OS tzdata.
var kolkataLocation = loadKolkataLocation()

func loadKolkataLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Kolkata"); err == nil {
		return loc
	}
	return time.FixedZone("IST", 5*3600+30*60)
}

// RefundNotifier receives processed-refund notifications after commit. It is
// best-effort and must not block the request path.
type RefundNotifier interface {
	NotifyRefundProcessed(ctx context.Context, orderID, refundID uuid.UUID)
}

// Service implements the mock payment lifecycle: intent creation, client
// verification, signed webhooks, payment reads, admin refunds, manual payment
// status reconciliation and the admin payment/refund ledgers.
type Service struct {
	cfg            *config.Config
	logger         *slog.Logger
	pool           *pgxpool.Pool
	q              *sqlc.Queries
	gw             gateway.Gateway
	now            func() time.Time
	events         orders.EventSink
	refundNotifier RefundNotifier
}

// Option customizes optional payment service dependencies (gateway, clock and
// event sink). All three exist for deterministic tests and observability.
type Option func(*Service)

// WithGateway overrides the payment provider gateway.
func WithGateway(gw gateway.Gateway) Option {
	return func(s *Service) {
		if gw != nil {
			s.gw = gw
		}
	}
}

// WithClock overrides the clock used for refund and webhook timestamps.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithEventSink overrides the metadata-only event sink emitted after order
// status transitions commit.
func WithEventSink(sink orders.EventSink) Option {
	return func(s *Service) {
		if sink != nil {
			s.events = sink
		}
	}
}

// WithRefundNotifier overrides the best-effort processed-refund notifier.
func WithRefundNotifier(notifier RefundNotifier) Option {
	return func(s *Service) {
		if notifier != nil {
			s.refundNotifier = notifier
		}
	}
}

// NewService wires the payments service. A nil logger falls back to
// slog.Default; a nil database pool is an error. A nil config falls back to
// gateway defaults.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, opts ...Option) (*Service, error) {
	if pool == nil {
		return nil, errors.New("payments: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		cfg:    cfg,
		logger: logger,
		pool:   pool,
		q:      sqlc.New(pool),
		now:    time.Now,
		events: orders.NewLogEventSink(logger),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.events == nil {
		s.events = orders.NewLogEventSink(logger)
	}
	if s.gw == nil {
		s.gw = gateway.FromConfig(cfg)
	}
	return s, nil
}

// --- CreateIntent (#50) -----------------------------------------------------

// CreateIntent creates or replays a mock payment intent for a pending_payment
// online order owned by userID. The order reference may be a UUID or an order
// number. A supplied Idempotency-Key replays the same intent for 24 hours.
func (s *Service) CreateIntent(ctx context.Context, userID uuid.UUID, ref, provider string, idempotencyKey *string) (PaymentIntent, error) {
	normalizedProvider := strings.TrimSpace(provider)
	switch {
	case normalizedProvider == "":
		return PaymentIntent{}, fieldValidationError("provider", "is required")
	case normalizedProvider != gateway.ProviderMock:
		return PaymentIntent{}, fieldValidationError("provider", "must be one of mock")
	}
	key, keyErr := normalizeIdempotencyKey(idempotencyKey)
	if keyErr != nil {
		return PaymentIntent{}, keyErr
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	order, err := s.ownedOrderForUpdate(ctx, qtx, userID, ref, "create_intent")
	if err != nil {
		return PaymentIntent{}, err
	}
	if order.Status != string(orders.StatusPendingPayment) ||
		order.PaymentMethod != "online" ||
		order.PaymentStatus != "pending" {
		return PaymentIntent{}, invalidStateError("order is not awaiting payment")
	}

	paymentsForOrder, err := qtx.ListPaymentsByOrder(ctx, order.ID)
	if err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_list_payments", err)
	}
	for _, row := range paymentsForOrder {
		if row.AmountPaise != order.TotalPaise || row.Currency != order.Currency {
			return PaymentIntent{}, invalidStateError("payment amount does not match order")
		}
	}

	if err := qtx.ClearExpiredPaymentIdempotencyKeys(ctx, order.ID); err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_clear_expired_keys", err)
	}

	if key != nil {
		existing, lookupErr := qtx.GetPaymentByIdempotencyKey(ctx, sqlc.GetPaymentByIdempotencyKeyParams{
			OrderID:        order.ID,
			IdempotencyKey: text(*key),
		})
		if lookupErr == nil {
			if existing.ProviderOrderID.Valid && existing.ProviderOrderID.String != "" {
				if err := tx.Commit(ctx); err != nil {
					return PaymentIntent{}, s.internalError(ctx, "create_intent_replay_commit", err)
				}
				return PaymentIntent{
					PaymentID:       existing.ID.String(),
					Provider:        gateway.ProviderMock,
					ProviderOrderID: existing.ProviderOrderID.String,
					AmountPaise:     order.TotalPaise,
					Currency:        order.Currency,
					PublicKeyID:     s.defaultPublicKeyID(),
				}, nil
			}
		} else if !errors.Is(lookupErr, pgx.ErrNoRows) {
			return PaymentIntent{}, s.internalError(ctx, "create_intent_lookup_idempotency", lookupErr)
		}
	}

	intent, err := s.gw.CreateIntent(ctx, gateway.CreateIntentRequest{
		OrderID:     order.ID,
		AmountPaise: order.TotalPaise,
		Currency:    order.Currency,
	})
	if err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_provider", err)
	}
	if intent.AmountPaise != order.TotalPaise || intent.Currency != order.Currency {
		return PaymentIntent{}, invalidStateError("payment amount does not match order")
	}
	providerOrderID := strings.TrimSpace(intent.ProviderOrderID)
	if providerOrderID == "" {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_provider", errors.New("payments: provider returned empty order id"))
	}
	publicKeyID := strings.TrimSpace(intent.PublicKeyID)
	if publicKeyID == "" {
		publicKeyID = s.defaultPublicKeyID()
	}

	rawResponse, err := json.Marshal(intentRawResponse{
		ProviderOrderID: providerOrderID,
		PublicKeyID:     publicKeyID,
		AmountPaise:     order.TotalPaise,
		Currency:        order.Currency,
	})
	if err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_encode_response", err)
	}

	var paymentID uuid.UUID
	reusable, reuseErr := qtx.GetReusablePaymentForOrder(ctx, order.ID)
	switch {
	case reuseErr == nil:
		updated, updateErr := qtx.UpdatePaymentIntent(ctx, sqlc.UpdatePaymentIntentParams{
			ID:              reusable.ID,
			ProviderOrderID: text(providerOrderID),
			IdempotencyKey:  textValue(key),
			RawResponse:     rawResponse,
		})
		if updateErr != nil {
			return PaymentIntent{}, s.internalError(ctx, "create_intent_update_payment", updateErr)
		}
		paymentID = updated.ID
	case errors.Is(reuseErr, pgx.ErrNoRows):
		created, createErr := qtx.CreatePayment(ctx, sqlc.CreatePaymentParams{
			ID:              newUUID(),
			OrderID:         order.ID,
			Provider:        gateway.ProviderMock,
			ProviderOrderID: text(providerOrderID),
			AmountPaise:     order.TotalPaise,
			Currency:        order.Currency,
			Status:          "created",
			Method:          text("online"),
			RawResponse:     rawResponse,
			IdempotencyKey:  textValue(key),
		})
		if createErr != nil {
			return PaymentIntent{}, s.internalError(ctx, "create_intent_create_payment", createErr)
		}
		paymentID = created.ID
	default:
		return PaymentIntent{}, s.internalError(ctx, "create_intent_reusable_payment", reuseErr)
	}

	if err := tx.Commit(ctx); err != nil {
		return PaymentIntent{}, s.internalError(ctx, "create_intent_commit", err)
	}
	return PaymentIntent{
		PaymentID:       paymentID.String(),
		Provider:        gateway.ProviderMock,
		ProviderOrderID: providerOrderID,
		AmountPaise:     order.TotalPaise,
		Currency:        order.Currency,
		PublicKeyID:     publicKeyID,
	}, nil
}

type intentRawResponse struct {
	ProviderOrderID string `json:"providerOrderId"`
	PublicKeyID     string `json:"publicKeyId"`
	AmountPaise     int64  `json:"amountPaise"`
	Currency        string `json:"currency"`
}

// --- Verify (#51) -----------------------------------------------------------

// Verify verifies the client payment callback for the caller's order, captures
// the mock payment and transitions the order pending_payment -> placed. Repeat
// calls for an already captured payment with the same provider payment ID are
// idempotent and do not write or emit events.
func (s *Service) Verify(ctx context.Context, userID uuid.UUID, ref string, req VerifyRequest) (OrderPayment, error) {
	providerOrderID := strings.TrimSpace(req.ProviderOrderID)
	providerPaymentID := strings.TrimSpace(req.ProviderPaymentID)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	order, err := s.ownedOrderForUpdate(ctx, qtx, userID, ref, "verify")
	if err != nil {
		return OrderPayment{}, err
	}

	payment, err := qtx.GetPaymentByProviderOrderID(ctx, sqlc.GetPaymentByProviderOrderIDParams{
		Provider:        gateway.ProviderMock,
		ProviderOrderID: text(providerOrderID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderPayment{}, fieldValidationError("providerOrderId", "does not belong to this order")
		}
		return OrderPayment{}, s.internalError(ctx, "verify_lookup_payment", err)
	}
	if payment.OrderID != order.ID {
		return OrderPayment{}, fieldValidationError("providerOrderId", "does not belong to this order")
	}
	if payment.AmountPaise != order.TotalPaise || payment.Currency != order.Currency {
		return OrderPayment{}, invalidStateError("payment amount does not match order")
	}

	switch payment.Status {
	case "captured", "partially_refunded", "refunded":
		if payment.ProviderPaymentID.Valid && payment.ProviderPaymentID.String == providerPaymentID {
			orderDTO, loadErr := orders.LoadOrder(ctx, qtx, order)
			if loadErr != nil {
				return OrderPayment{}, s.internalError(ctx, "verify_replay_load_order", loadErr)
			}
			if err := tx.Commit(ctx); err != nil {
				return OrderPayment{}, s.internalError(ctx, "verify_replay_commit", err)
			}
			return OrderPayment{
				Order:   orderDTO,
				Payment: orders.PaymentFromRow(payment),
			}, nil
		}
		return OrderPayment{}, invalidStateError("payment cannot be verified in its current state")
	case "failed":
		return OrderPayment{}, invalidStateError("payment cannot be verified in its current state")
	}
	if order.Status != string(orders.StatusPendingPayment) {
		return OrderPayment{}, invalidStateError("payment cannot be verified in its current state")
	}

	expectedProviderOrderID := ""
	if payment.ProviderOrderID.Valid {
		expectedProviderOrderID = payment.ProviderOrderID.String
	}
	if err := s.gw.VerifySignature(ctx, gateway.VerifyRequest{
		ProviderOrderID:         providerOrderID,
		ProviderPaymentID:       providerPaymentID,
		Signature:               req.Signature,
		ExpectedProviderOrderID: expectedProviderOrderID,
	}); err != nil {
		switch {
		case errors.Is(err, gateway.ErrInvalidSignature):
			return OrderPayment{}, fieldValidationError("signature", "is invalid")
		case errors.Is(err, gateway.ErrOrderMismatch):
			return OrderPayment{}, fieldValidationError("providerOrderId", "does not belong to this order")
		case errors.Is(err, gateway.ErrPaymentIDRequired):
			return OrderPayment{}, fieldValidationError("providerPaymentId", "is required")
		default:
			return OrderPayment{}, s.internalError(ctx, "verify_signature", err)
		}
	}

	other, otherErr := qtx.GetPaymentByProviderPaymentID(ctx, sqlc.GetPaymentByProviderPaymentIDParams{
		Provider:          gateway.ProviderMock,
		ProviderPaymentID: text(providerPaymentID),
	})
	if otherErr == nil {
		if other.ID != payment.ID {
			return OrderPayment{}, invalidStateError("payment cannot be verified in its current state")
		}
	} else if !errors.Is(otherErr, pgx.ErrNoRows) {
		return OrderPayment{}, s.internalError(ctx, "verify_lookup_provider_payment", otherErr)
	}

	rawResponse, err := json.Marshal(verifyRawResponse{
		ProviderOrderID:   providerOrderID,
		ProviderPaymentID: providerPaymentID,
		Verified:          true,
	})
	if err != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_encode_response", err)
	}
	updatedPayment, err := qtx.UpdatePaymentStatus(ctx, sqlc.UpdatePaymentStatusParams{
		ID:                payment.ID,
		Status:            "captured",
		ProviderPaymentID: text(providerPaymentID),
		ProviderSignature: text(req.Signature),
		FailureReason:     pgtype.Text{},
		RawResponse:       rawResponse,
	})
	if err != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_update_payment", err)
	}

	transition, err := orders.TransitionOrder(ctx, tx, order.ID, orders.StatusPlaced, &userID, nil)
	if err != nil {
		var invalid *orders.InvalidTransitionError
		if errors.As(err, &invalid) {
			return OrderPayment{}, invalidStateError("payment cannot be verified in its current state")
		}
		return OrderPayment{}, s.internalError(ctx, "verify_transition_order", err)
	}

	if clearErr := s.clearUserCart(ctx, qtx, userID); clearErr != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_clear_cart", clearErr)
	}

	orderDTO, err := orders.LoadOrder(ctx, qtx, transition.Order)
	if err != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_load_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderPayment{}, s.internalError(ctx, "verify_commit", err)
	}
	s.emitEvent(ctx, transition.Event)
	return OrderPayment{
		Order:   orderDTO,
		Payment: orders.PaymentFromRow(updatedPayment),
	}, nil
}

type verifyRawResponse struct {
	ProviderOrderID   string `json:"providerOrderId"`
	ProviderPaymentID string `json:"providerPaymentId"`
	Verified          bool   `json:"verified"`
}

// --- ListOrderPayments (#53) ------------------------------------------------

// ListOrderPayments returns all payment attempts for the caller's order, newest
// first. Unknown, malformed and foreign references all map to 404.
func (s *Service) ListOrderPayments(ctx context.Context, userID uuid.UUID, ref string) ([]orders.Payment, error) {
	row, err := findOrderByRef(ctx, s.q, ref)
	if err != nil {
		if isHTTPError(err) {
			return nil, err
		}
		return nil, s.internalError(ctx, "list_order_payments_lookup", err)
	}
	if row.UserID != userID {
		return nil, orderNotFoundError()
	}
	rows, err := s.q.ListPaymentsByOrder(ctx, row.ID)
	if err != nil {
		return nil, s.internalError(ctx, "list_order_payments", err)
	}
	items := make([]orders.Payment, 0, len(rows))
	for _, r := range rows {
		items = append(items, orders.PaymentFromRow(r))
	}
	return items, nil
}

// --- HandleWebhook (#52) ----------------------------------------------------

// HandleWebhook verifies and processes a provider webhook event. Duplicate and
// ignored events return nil (200). Malformed payloads roll back without writes
// and return 400 VALIDATION_ERROR.
func (s *Service) HandleWebhook(ctx context.Context, provider string, rawBody []byte, signature string) error {
	if provider != gateway.ProviderMock {
		return badRequestError("unsupported payment provider")
	}
	event, err := s.gw.ParseWebhook(rawBody, signature)
	if err != nil {
		switch {
		case errors.Is(err, gateway.ErrInvalidSignature):
			return badRequestError("invalid webhook signature")
		case errors.Is(err, gateway.ErrInvalidPayload):
			return badRequestError("invalid webhook payload")
		default:
			return badRequestError("invalid webhook payload")
		}
	}

	switch event.Type {
	case gateway.EventPaymentCaptured:
		return s.handlePaymentCaptured(ctx, rawBody, event)
	case gateway.EventPaymentFailed:
		return s.handlePaymentFailed(ctx, rawBody, event)
	case gateway.EventRefundProcessed:
		return s.handleRefundProcessed(ctx, event)
	default:
		return nil
	}
}

func (s *Service) handlePaymentCaptured(ctx context.Context, rawBody []byte, event gateway.WebhookEvent) error {
	providerOrderID := strings.TrimSpace(event.Data.ProviderOrderID)
	providerPaymentID := strings.TrimSpace(event.Data.ProviderPaymentID)
	currency := strings.TrimSpace(event.Data.Currency)
	if providerOrderID == "" || providerPaymentID == "" || event.Data.AmountPaise <= 0 || currency == "" {
		return badRequestError("invalid webhook payload")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "webhook_captured_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	payment, err := qtx.GetPaymentByProviderOrderID(ctx, sqlc.GetPaymentByProviderOrderIDParams{
		Provider:        gateway.ProviderMock,
		ProviderOrderID: text(providerOrderID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "webhook_captured_lookup_payment", err)
	}
	order, err := qtx.GetOrderForUpdate(ctx, payment.OrderID)
	if err != nil {
		return s.internalError(ctx, "webhook_captured_lock_order", err)
	}
	lockedPayment, err := qtx.GetPaymentForUpdate(ctx, payment.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "webhook_captured_lock_payment", err)
	}
	if lockedPayment.AmountPaise != order.TotalPaise || lockedPayment.Currency != order.Currency {
		return badRequestError("payment amount does not match order")
	}
	if event.Data.AmountPaise != lockedPayment.AmountPaise || currency != lockedPayment.Currency {
		return badRequestError("payment amount does not match order")
	}

	switch lockedPayment.Status {
	case "captured", "partially_refunded", "refunded", "failed":
		return nil
	}
	if order.Status != string(orders.StatusPendingPayment) {
		return nil
	}

	other, otherErr := qtx.GetPaymentByProviderPaymentID(ctx, sqlc.GetPaymentByProviderPaymentIDParams{
		Provider:          gateway.ProviderMock,
		ProviderPaymentID: text(providerPaymentID),
	})
	if otherErr == nil {
		if other.ID != lockedPayment.ID {
			return nil
		}
	} else if !errors.Is(otherErr, pgx.ErrNoRows) {
		return s.internalError(ctx, "webhook_captured_lookup_provider_payment", otherErr)
	}

	if _, err := qtx.UpdatePaymentStatus(ctx, sqlc.UpdatePaymentStatusParams{
		ID:                lockedPayment.ID,
		Status:            "captured",
		ProviderPaymentID: text(providerPaymentID),
		ProviderSignature: pgtype.Text{},
		FailureReason:     pgtype.Text{},
		RawResponse:       rawBody,
	}); err != nil {
		return s.internalError(ctx, "webhook_captured_update_payment", err)
	}

	transition, err := orders.TransitionOrder(ctx, tx, order.ID, orders.StatusPlaced, nil, nil)
	if err != nil {
		var invalid *orders.InvalidTransitionError
		if errors.As(err, &invalid) {
			return nil
		}
		return s.internalError(ctx, "webhook_captured_transition", err)
	}
	if clearErr := s.clearUserCart(ctx, qtx, order.UserID); clearErr != nil {
		return s.internalError(ctx, "webhook_captured_clear_cart", clearErr)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "webhook_captured_commit", err)
	}
	s.emitEvent(ctx, transition.Event)
	return nil
}

func (s *Service) clearUserCart(ctx context.Context, qtx *sqlc.Queries, userID uuid.UUID) error {
	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if err := qtx.DeleteCartItemsByCart(ctx, cartRow.ID); err != nil {
		return err
	}
	return qtx.TouchCart(ctx, cartRow.ID)
}

func (s *Service) handlePaymentFailed(ctx context.Context, rawBody []byte, event gateway.WebhookEvent) error {
	providerOrderID := strings.TrimSpace(event.Data.ProviderOrderID)
	if providerOrderID == "" {
		return badRequestError("invalid webhook payload")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "webhook_failed_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	payment, err := qtx.GetPaymentByProviderOrderID(ctx, sqlc.GetPaymentByProviderOrderIDParams{
		Provider:        gateway.ProviderMock,
		ProviderOrderID: text(providerOrderID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "webhook_failed_lookup_payment", err)
	}
	lockedPayment, err := qtx.GetPaymentForUpdate(ctx, payment.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "webhook_failed_lock_payment", err)
	}
	if event.Data.AmountPaise != 0 && event.Data.AmountPaise != lockedPayment.AmountPaise {
		return badRequestError("payment amount does not match order")
	}
	if currency := strings.TrimSpace(event.Data.Currency); currency != "" && currency != lockedPayment.Currency {
		return badRequestError("payment amount does not match order")
	}
	switch lockedPayment.Status {
	case "captured", "partially_refunded", "refunded", "failed":
		return nil
	}

	failureReason := strings.TrimSpace(event.Data.FailureReason)
	if failureReason == "" {
		failureReason = "payment failed"
	}
	if _, err := qtx.MarkPaymentFailed(ctx, sqlc.MarkPaymentFailedParams{
		ID:            lockedPayment.ID,
		FailureReason: text(failureReason),
		RawResponse:   rawBody,
	}); err != nil {
		return s.internalError(ctx, "webhook_failed_mark", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "webhook_failed_commit", err)
	}
	return nil
}

func (s *Service) handleRefundProcessed(ctx context.Context, event gateway.WebhookEvent) error {
	providerRefundID := strings.TrimSpace(event.Data.ProviderRefundID)
	if providerRefundID == "" {
		return badRequestError("invalid webhook payload")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "webhook_refund_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	refundRow, err := qtx.GetRefundByProviderRefundID(ctx, text(providerRefundID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "webhook_refund_lookup", err)
	}
	if refundRow.Status != "pending" {
		return nil
	}
	if event.Data.AmountPaise > 0 && event.Data.AmountPaise != refundRow.AmountPaise {
		return badRequestError("invalid webhook payload")
	}

	if _, err := qtx.GetOrderForUpdate(ctx, refundRow.OrderID); err != nil {
		return s.internalError(ctx, "webhook_refund_lock_order", err)
	}
	payment, err := qtx.GetPaymentForUpdate(ctx, refundRow.PaymentID)
	if err != nil {
		return s.internalError(ctx, "webhook_refund_lock_payment", err)
	}
	currency := strings.TrimSpace(event.Data.Currency)
	if currency != "" && currency != payment.Currency {
		return badRequestError("payment amount does not match order")
	}

	now := s.now().UTC()
	if _, err := qtx.MarkRefundProcessed(ctx, sqlc.MarkRefundProcessedParams{
		ID:          refundRow.ID,
		ProcessedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		return s.internalError(ctx, "webhook_refund_mark_processed", err)
	}
	sum, err := qtx.SumProcessedRefundsByPayment(ctx, payment.ID)
	if err != nil {
		return s.internalError(ctx, "webhook_refund_sum", err)
	}
	newStatus := "partially_refunded"
	if sum >= payment.AmountPaise {
		newStatus = "refunded"
	}
	if _, err := qtx.UpdatePaymentStatusOnly(ctx, sqlc.UpdatePaymentStatusOnlyParams{
		ID:     payment.ID,
		Status: newStatus,
	}); err != nil {
		return s.internalError(ctx, "webhook_refund_update_payment", err)
	}
	if _, err := qtx.UpdateOrderPaymentStatus(ctx, sqlc.UpdateOrderPaymentStatusParams{
		ID:            refundRow.OrderID,
		PaymentStatus: newStatus,
	}); err != nil {
		return s.internalError(ctx, "webhook_refund_update_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "webhook_refund_commit", err)
	}
	s.notifyRefundProcessed(ctx, refundRow.OrderID, refundRow.ID)
	return nil
}

// --- CreateAdminRefund (#60) ------------------------------------------------

// CreateAdminRefund issues a full or partial refund on a paid order that is
// still before preparation (placed or confirmed). The refund is recorded,
// payment and order payment status are updated, and an audit entry is written
// in the same transaction.
func (s *Service) CreateAdminRefund(ctx context.Context, adminID uuid.UUID, orderIDStr string, req AdminRefundRequest) (Refund, error) {
	orderID, err := uuid.Parse(strings.TrimSpace(orderIDStr))
	if err != nil {
		return Refund{}, orderNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Refund{}, s.internalError(ctx, "admin_refund_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	order, err := qtx.GetOrderForUpdate(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Refund{}, orderNotFoundError()
		}
		return Refund{}, s.internalError(ctx, "admin_refund_lock_order", err)
	}
	if order.Status == string(orders.StatusPendingPayment) {
		return Refund{}, orderNotFoundError()
	}
	if order.Status != string(orders.StatusPlaced) && order.Status != string(orders.StatusConfirmed) {
		return Refund{}, invalidStateError("refund is only allowed before preparation starts")
	}

	reason := normalizeReason(req.Reason)
	result, err := refunds.IssueInTx(ctx, tx, s.gw, s.now().UTC(), refunds.IssueParams{
		OrderID:         order.ID,
		AmountPaise:     req.AmountPaise,
		Reason:          reason,
		CreatedByUserID: &adminID,
	})
	if err != nil {
		var providerErr *refunds.ProviderError
		if errors.As(err, &providerErr) {
			if commitErr := tx.Commit(ctx); commitErr != nil {
				return Refund{}, s.internalError(ctx, "admin_refund_provider", errors.Join(providerErr.Err, commitErr))
			}
			if providerErr.Err != nil {
				return Refund{}, s.internalError(ctx, "admin_refund_provider", providerErr.Err)
			}
			return Refund{}, s.internalError(ctx, "admin_refund_provider", providerErr)
		}
		switch {
		case errors.Is(err, refunds.ErrNoCapturedPayment):
			return Refund{}, invalidStateError("no captured payment to refund")
		case errors.Is(err, refunds.ErrNothingToRefund):
			return Refund{}, invalidStateError("no remaining captured amount to refund")
		case errors.Is(err, refunds.ErrAmountExceedsRemaining):
			return Refund{}, invalidStateError("refund amount exceeds remaining captured amount")
		case errors.Is(err, refunds.ErrInvalidAmount):
			return Refund{}, invalidStateError("refund amount exceeds remaining captured amount")
		default:
			return Refund{}, s.internalError(ctx, "admin_refund", err)
		}
	}

	metadata := map[string]any{
		"source":             "admin",
		"refundId":           result.Refund.ID.String(),
		"paymentId":          result.Payment.ID.String(),
		"amountPaise":        result.Refund.AmountPaise,
		"orderPaymentStatus": result.OrderPaymentStatus,
	}
	if reason != nil {
		metadata["reason"] = *reason
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionOrderRefund,
		EntityType:  "order",
		EntityID:    order.ID.String(),
		Metadata:    metadata,
	}); err != nil {
		return Refund{}, s.internalError(ctx, "admin_refund_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Refund{}, s.internalError(ctx, "admin_refund_commit", err)
	}
	s.notifyRefundProcessed(ctx, order.ID, result.Refund.ID)
	return refundFromRow(result.Refund), nil
}

// --- UpdateAdminPaymentStatus (#59) -----------------------------------------

// UpdateAdminPaymentStatus manually reconciles orders.payment_status on an
// admin-visible paid order and writes an audit entry. It never touches payments,
// refunds or the order status.
func (s *Service) UpdateAdminPaymentStatus(ctx context.Context, adminID uuid.UUID, orderIDStr, paymentStatus, note string) (orders.Order, error) {
	normalizedStatus := strings.TrimSpace(paymentStatus)
	trimmedNote := strings.TrimSpace(note)
	var details []response.Detail
	switch {
	case normalizedStatus == "":
		details = append(details, response.Detail{Field: "paymentStatus", Issue: "is required"})
	case !isValidAdminPaymentStatus(normalizedStatus):
		details = append(details, response.Detail{
			Field: "paymentStatus",
			Issue: "must be one of pending, authorized, paid, failed, refunded, partially_refunded",
		})
	}
	switch {
	case trimmedNote == "":
		details = append(details, response.Detail{Field: "note", Issue: "is required"})
	case utf8.RuneCountInString(trimmedNote) > maxReasonLen:
		details = append(details, response.Detail{Field: "note", Issue: "must be at most 500 characters"})
	}
	if len(details) > 0 {
		return orders.Order{}, validationError(details...)
	}

	orderID, err := uuid.Parse(strings.TrimSpace(orderIDStr))
	if err != nil {
		return orders.Order{}, orderNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	order, err := qtx.GetOrderForUpdate(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return orders.Order{}, orderNotFoundError()
		}
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_lock_order", err)
	}
	if order.Status == string(orders.StatusPendingPayment) {
		return orders.Order{}, orderNotFoundError()
	}
	from := order.PaymentStatus
	updated, err := qtx.UpdateOrderPaymentStatus(ctx, sqlc.UpdateOrderPaymentStatusParams{
		ID:            order.ID,
		PaymentStatus: normalizedStatus,
	})
	if err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_update", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionOrderPaymentStatusUpdate,
		EntityType:  "order",
		EntityID:    order.ID.String(),
		Metadata: map[string]any{
			"from": from,
			"to":   normalizedStatus,
			"note": trimmedNote,
		},
	}); err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_audit", err)
	}
	dto, err := orders.LoadOrder(ctx, qtx, updated)
	if err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_load_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_payment_status_commit", err)
	}
	return dto, nil
}

// --- Admin lists ------------------------------------------------------------

// ListAdminPayments returns one page of the payment ledger filtered by status,
// provider and inclusive IST calendar-day range on created_at, newest first,
// together with the total matching count.
func (s *Service) ListAdminPayments(ctx context.Context, filters AdminPaymentFilters) ([]orders.Payment, int64, error) {
	normalized, err := validateAdminPaymentFilters(filters)
	if err != nil {
		return nil, 0, err
	}
	offset := pageOffset(normalized.Page, normalized.Limit)
	params := sqlc.ListAdminPaymentsParams{
		Status:   textValue(normalized.status),
		Provider: textValue(normalized.provider),
		FromTs:   normalized.fromTs,
		ToTs:     normalized.toTs,
		Offset:   offset,
		Limit:    int32(normalized.Limit),
	}
	rows, err := s.q.ListAdminPayments(ctx, params)
	if err != nil {
		return nil, 0, s.internalError(ctx, "list_admin_payments", err)
	}
	total, err := s.q.CountAdminPayments(ctx, sqlc.CountAdminPaymentsParams{
		Status:   params.Status,
		Provider: params.Provider,
		FromTs:   params.FromTs,
		ToTs:     params.ToTs,
	})
	if err != nil {
		return nil, 0, s.internalError(ctx, "count_admin_payments", err)
	}
	items := make([]orders.Payment, 0, len(rows))
	for _, row := range rows {
		items = append(items, orders.PaymentFromRow(row))
	}
	return items, total, nil
}

// ListAdminRefunds returns one page of the refund ledger filtered by optional
// status, newest first, with page metadata.
func (s *Service) ListAdminRefunds(ctx context.Context, filters AdminRefundFilters) ([]Refund, orders.PageMeta, error) {
	normalized, err := validateAdminRefundFilters(filters)
	if err != nil {
		return nil, orders.PageMeta{}, err
	}
	offset := pageOffset(normalized.Page, normalized.Limit)
	rows, err := s.q.ListAdminRefunds(ctx, sqlc.ListAdminRefundsParams{
		Status: textValue(normalized.status),
		Offset: offset,
		Limit:  int32(normalized.Limit),
	})
	if err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "list_admin_refunds", err)
	}
	total, err := s.q.CountAdminRefunds(ctx, textValue(normalized.status))
	if err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "count_admin_refunds", err)
	}
	items := make([]Refund, 0, len(rows))
	for _, row := range rows {
		items = append(items, refundFromRow(row))
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(normalized.Limit) - 1) / int64(normalized.Limit))
	}
	return items, orders.PageMeta{
		Page:       normalized.Page,
		Limit:      normalized.Limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

type normalizedPaymentFilters struct {
	status   *string
	provider *string
	fromTs   pgtype.Timestamptz
	toTs     pgtype.Timestamptz
	Page     int
	Limit    int
}

func validateAdminPaymentFilters(filters AdminPaymentFilters) (normalizedPaymentFilters, error) {
	var details []response.Detail
	out := normalizedPaymentFilters{Page: filters.Page, Limit: filters.Limit}

	status := strings.TrimSpace(filters.Status)
	if status != "" {
		if !isValidPaymentLedgerStatus(status) {
			details = append(details, response.Detail{
				Field: "status",
				Issue: "must be one of created, authorized, captured, failed, refunded, partially_refunded",
			})
		} else {
			out.status = &status
		}
	}
	provider := strings.TrimSpace(filters.Provider)
	if provider != "" {
		if provider != gateway.ProviderMock {
			details = append(details, response.Detail{Field: "provider", Issue: "must be one of mock"})
		} else {
			out.provider = &provider
		}
	}

	fromRaw := strings.TrimSpace(filters.FromDate)
	toRaw := strings.TrimSpace(filters.ToDate)
	var (
		fromDate time.Time
		toDate   time.Time
		fromOK   bool
		toOK     bool
	)
	if fromRaw != "" {
		parsed, ok := parseDateOnly(fromRaw)
		if !ok {
			details = append(details, response.Detail{Field: "from", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			fromDate = parsed
			fromOK = true
			out.fromTs = pgtype.Timestamptz{Time: startOfDayIST(parsed), Valid: true}
		}
	}
	if toRaw != "" {
		parsed, ok := parseDateOnly(toRaw)
		if !ok {
			details = append(details, response.Detail{Field: "to", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			toDate = parsed
			toOK = true
			out.toTs = pgtype.Timestamptz{Time: startOfDayIST(parsed).AddDate(0, 0, 1), Valid: true}
		}
	}
	if fromOK && toOK && fromDate.After(toDate) {
		details = append(details, response.Detail{Field: "from", Issue: "must not be after to"})
	}
	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return normalizedPaymentFilters{}, validationError(details...)
	}
	return out, nil
}

type normalizedRefundFilters struct {
	status *string
	Page   int
	Limit  int
}

func validateAdminRefundFilters(filters AdminRefundFilters) (normalizedRefundFilters, error) {
	var details []response.Detail
	out := normalizedRefundFilters{Page: filters.Page, Limit: filters.Limit}
	status := strings.TrimSpace(filters.Status)
	if status != "" {
		switch status {
		case "pending", "processed", "failed":
			out.status = &status
		default:
			details = append(details, response.Detail{
				Field: "status",
				Issue: "must be one of pending, processed, failed",
			})
		}
	}
	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return normalizedRefundFilters{}, validationError(details...)
	}
	return out, nil
}

func isValidPaymentLedgerStatus(status string) bool {
	switch status {
	case "created", "authorized", "captured", "failed", "refunded", "partially_refunded":
		return true
	default:
		return false
	}
}

func isValidAdminPaymentStatus(status string) bool {
	switch status {
	case "pending", "authorized", "paid", "failed", "refunded", "partially_refunded":
		return true
	default:
		return false
	}
}

// parseDateOnly parses a strict YYYY-MM-DD calendar date.
func parseDateOnly(raw string) (time.Time, bool) {
	if len(raw) != len(dateLayout) {
		return time.Time{}, false
	}
	parsed, err := time.ParseInLocation(dateLayout, raw, kolkataLocation)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

// startOfDayIST converts a calendar date parsed in Asia/Kolkata into the UTC
// instant of its 00:00 IST boundary.
func startOfDayIST(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, kolkataLocation).UTC()
}

func pageOffset(page, limit int) int32 {
	if limit <= 0 {
		return 0
	}
	if int64(page-1) > maxPostgresOffset/int64(limit) {
		return int32(maxPostgresOffset)
	}
	return int32((page - 1) * limit)
}

// --- Shared helpers ---------------------------------------------------------

// ownedOrderForUpdate resolves a customer-owned order by UUID or order number
// inside qtx, returning the row locked FOR UPDATE. Missing, malformed, unknown
// and foreign references all return the same 404 order not found error.
func (s *Service) ownedOrderForUpdate(ctx context.Context, qtx *sqlc.Queries, userID uuid.UUID, ref, scope string) (sqlc.Order, error) {
	row, err := findOrderByRef(ctx, qtx, ref)
	if err != nil {
		if isHTTPError(err) {
			return sqlc.Order{}, err
		}
		return sqlc.Order{}, s.internalError(ctx, scope+"_lookup_order", err)
	}
	if row.UserID != userID {
		return sqlc.Order{}, orderNotFoundError()
	}
	locked, err := qtx.GetOrderForUpdate(ctx, row.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Order{}, orderNotFoundError()
		}
		return sqlc.Order{}, s.internalError(ctx, scope+"_lock_order", err)
	}
	return locked, nil
}

// findOrderByRef resolves a trimmed order UUID or order number. Missing,
// malformed and unknown references return the same 404 order not found error;
// database failures are returned raw for the caller to wrap as internal errors.
func findOrderByRef(ctx context.Context, q *sqlc.Queries, ref string) (sqlc.Order, error) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return sqlc.Order{}, orderNotFoundError()
	}
	if id, err := uuid.Parse(trimmed); err == nil {
		row, err := q.GetOrderByID(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return sqlc.Order{}, orderNotFoundError()
			}
			return sqlc.Order{}, err
		}
		return row, nil
	}
	row, err := q.GetOrderByNumber(ctx, trimmed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Order{}, orderNotFoundError()
		}
		return sqlc.Order{}, err
	}
	return row, nil
}

func normalizeIdempotencyKey(raw *string) (*string, *HTTPError) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxIdempotencyKeyLen {
		return nil, fieldValidationError("Idempotency-Key", "must be at most 255 characters")
	}
	return &trimmed, nil
}

func normalizeReason(raw *string) *string {
	if raw == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *Service) defaultPublicKeyID() string {
	if s.cfg != nil {
		if key := strings.TrimSpace(s.cfg.MockPublicKeyID); key != "" {
			return key
		}
	}
	return defaultMockPublicKeyID
}

func (s *Service) emitEvent(ctx context.Context, event orders.OrderEvent) {
	if s.events == nil {
		return
	}
	s.events.EmitOrderEvent(ctx, event)
}

func (s *Service) notifyRefundProcessed(ctx context.Context, orderID, refundID uuid.UUID) {
	if s.refundNotifier == nil {
		return
	}
	s.refundNotifier.NotifyRefundProcessed(ctx, orderID, refundID)
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII and raw driver errors never reach logs or responses.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "payments operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "payments operation failed", "scope", scope)
	}
	return internalServerError()
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func text(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}
