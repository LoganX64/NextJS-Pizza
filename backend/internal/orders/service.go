package orders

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
	"github.com/LoganX64/NextJS-Pizza/backend/internal/cart"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/catalog"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/refunds"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	adminRole         = "admin"
	maxListLimit      = 100
	defaultListLimit  = 20
	maxPostgresOffset = int64(1<<31 - 1)
)

// Service implements the authenticated order lifecycle: checkout, history,
// active order, detail, tracking, cancellation with automatic refunds and
// reordering into the cart.
type Service struct {
	cfg     *config.Config
	logger  *slog.Logger
	pool    *pgxpool.Pool
	q       *sqlc.Queries
	cartSvc *cart.Service
	now     func() time.Time
	events  EventSink
	gateway gateway.Gateway
}

// Option customizes optional order service dependencies (clock and event
// sink). Both exist for deterministic tests and observability.
type Option func(*Service)

// WithClock overrides the clock used for order placement, numbering and refund
// timestamps.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithEventSink overrides the metadata-only event sink emitted after order
// status transitions commit.
func WithEventSink(sink EventSink) Option {
	return func(s *Service) {
		if sink != nil {
			s.events = sink
		}
	}
}

// WithGateway overrides the payment gateway used for refunds.
func WithGateway(gw gateway.Gateway) Option {
	return func(s *Service) {
		if gw != nil {
			s.gateway = gw
		}
	}
}

// NewService wires the orders service. A nil logger falls back to
// slog.Default; a nil database pool is an error. Configuration may be nil and
// the cart service may be nil (Reorder then returns an internal error).
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, cartSvc *cart.Service, opts ...Option) (*Service, error) {
	if pool == nil {
		return nil, errors.New("orders: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		cfg:     cfg,
		logger:  logger,
		pool:    pool,
		q:       sqlc.New(pool),
		cartSvc: cartSvc,
		now:     time.Now,
		events:  newLogEventSink(logger),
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
		s.events = newLogEventSink(logger)
	}
	if s.gateway == nil {
		s.gateway = gateway.FromConfig(cfg)
	}
	return s, nil
}

// LoadOrder loads an order's items and status history through q and assembles
// the full order DTO.
func LoadOrder(ctx context.Context, q *sqlc.Queries, row sqlc.Order) (Order, error) {
	items, err := q.ListOrderItemsByOrder(ctx, row.ID)
	if err != nil {
		return Order{}, err
	}
	history, err := q.ListOrderStatusHistoryByOrder(ctx, row.ID)
	if err != nil {
		return Order{}, err
	}
	return orderDTOFromRows(row, items, history)
}

// OrderNumberFor formats the daily order number PZYYYYMMDD-NNN using the
// calendar date in loc (the restaurant timezone, Asia/Kolkata by default). A
// nil location falls back to UTC.
func OrderNumberFor(now time.Time, loc *time.Location, seq int) string {
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	return fmt.Sprintf("PZ%s-%03d", local.Format("20060102"), seq)
}

// Checkout validates checkout input, re-prices every line from one current
// pricing snapshot, creates a pending_payment order with its created mock
// payment and initial history row, and replays an existing order for a
// supplied Idempotency-Key within the 24-hour window.
func (s *Service) Checkout(ctx context.Context, userID uuid.UUID, req OrderRequest, idempotencyKey *string) (CheckoutResult, error) {
	instructions, validationErr := validateCheckoutRequest(req)
	if validationErr != nil {
		return CheckoutResult{}, validationErr
	}
	normalizedKey, keyErr := normalizeOptionalIdempotencyKey(idempotencyKey)
	if keyErr != nil {
		return CheckoutResult{}, keyErr
	}

	addressSnapshot, addressErr := s.resolveCheckoutAddress(ctx, userID, req)
	if addressErr != nil {
		var httpErr *HTTPError
		if errors.As(addressErr, &httpErr) {
			return CheckoutResult{}, httpErr
		}
		return CheckoutResult{}, s.internalError(ctx, "checkout_resolve_address", addressErr)
	}

	inputs := make([]pricing.LineInput, 0, len(req.Items))
	for _, item := range req.Items {
		inputs = append(inputs, item.LineInput())
	}

	addressJSON, err := json.Marshal(addressSnapshot)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_encode_address", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return CheckoutResult{}, err
	}
	if err := qtx.ClearExpiredOrderIdempotencyKeys(ctx, userID); err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_clear_expired_keys", err)
	}

	if normalizedKey != nil {
		existing, lookupErr := qtx.GetOrderByIdempotencyKey(ctx, sqlc.GetOrderByIdempotencyKeyParams{
			UserID:         userID,
			IdempotencyKey: text(*normalizedKey),
		})
		if lookupErr == nil {
			return s.replayCheckout(ctx, tx, qtx, existing)
		}
		if !errors.Is(lookupErr, pgx.ErrNoRows) {
			return CheckoutResult{}, s.internalError(ctx, "checkout_lookup_idempotency", lookupErr)
		}
	}

	snapshot, err := pricing.LoadSnapshotFromQueries(ctx, qtx)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_load_snapshot", err)
	}
	quote, err := snapshot.Quote(inputs)
	if err != nil {
		if quoteValidationErr, ok := pricing.AsValidationError(err); ok {
			return CheckoutResult{}, validationError(quoteValidationErr.Details...)
		}
		return CheckoutResult{}, s.internalError(ctx, "checkout_quote", err)
	}

	restaurant, err := qtx.GetRestaurant(ctx)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_get_restaurant", err)
	}
	if !restaurant.IsAcceptingOrders {
		return CheckoutResult{}, serviceUnavailableError("The restaurant is not accepting orders right now.")
	}
	location := restaurantLocation(restaurant.Timezone)
	if s.cfg != nil && s.cfg.ScheduleEnforcement {
		hours, hoursErr := qtx.ListOpeningHours(ctx, restaurant.ID)
		if hoursErr != nil {
			return CheckoutResult{}, s.internalError(ctx, "checkout_opening_hours", hoursErr)
		}
		if !catalog.IsOpenNow(s.now(), location, hours) {
			return CheckoutResult{}, serviceUnavailableError("The restaurant is currently closed.")
		}
	}

	for _, line := range quote.Lines {
		if !line.IsAvailable {
			return CheckoutResult{}, productUnavailableError(quote.Lines)
		}
	}
	if quote.AmountToMinOrderPaise > 0 {
		return CheckoutResult{}, minOrderNotMetError()
	}

	orderNow := s.now().UTC()
	local := orderNow.In(location)
	day := pgtype.Date{
		Time:  time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC),
		Valid: true,
	}
	sequence, err := qtx.NextOrderNumberCounter(ctx, day)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_next_order_number", err)
	}

	productRows, err := qtx.ListAllProductsIncludingDeleted(ctx)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_list_products", err)
	}
	productsByID := make(map[uuid.UUID]sqlc.Product, len(productRows))
	for _, row := range productRows {
		productsByID[row.ID] = row
	}

	orderID := newUUID()
	orderRow, err := qtx.CreateOrder(ctx, sqlc.CreateOrderParams{
		ID:                  orderID,
		OrderNumber:         OrderNumberFor(orderNow, location, int(sequence)),
		UserID:              userID,
		Status:              string(StatusPendingPayment),
		PaymentStatus:       "pending",
		PaymentMethod:       "online",
		AddressSnapshot:     addressJSON,
		SubtotalPaise:       quote.SubtotalPaise,
		DeliveryFeePaise:    quote.DeliveryFeePaise,
		DiscountPaise:       quote.DiscountPaise,
		TaxPaise:            quote.TaxPaise,
		TotalPaise:          quote.TotalPaise,
		Currency:            quote.Currency,
		SpecialInstructions: textValue(instructions),
		IdempotencyKey:      textValue(normalizedKey),
	})
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_create_order", err)
	}

	itemRows := make([]sqlc.OrderItem, 0, len(quote.Lines))
	for _, line := range quote.Lines {
		productID := line.ProductUUID()
		productRow, ok := productsByID[productID]
		if !ok {
			return CheckoutResult{}, s.internalError(ctx, "checkout_product_snapshot", errors.New("product row missing for quoted line"))
		}
		productSnapshot, ok := snapshot.ResolveProduct(line.ProductID)
		if !ok {
			return CheckoutResult{}, s.internalError(ctx, "checkout_product_price", errors.New("product snapshot missing for quoted line"))
		}

		sizeSlug := pgtype.Text{}
		sizeLabel := pgtype.Text{}
		var sizeDelta int64
		if line.Size != nil {
			size, ok := snapshot.ResolveSize(*line.Size)
			if !ok {
				return CheckoutResult{}, s.internalError(ctx, "checkout_resolve_size", errors.New("size missing for quoted line"))
			}
			sizeSlug = text(size.Slug)
			sizeLabel = text(size.Label)
			sizeDelta = size.PriceDeltaPaise
		}
		crustSlug := pgtype.Text{}
		crustLabel := pgtype.Text{}
		var crustDelta int64
		if line.Crust != nil {
			crust, ok := snapshot.ResolveCrust(*line.Crust)
			if !ok {
				return CheckoutResult{}, s.internalError(ctx, "checkout_resolve_crust", errors.New("crust missing for quoted line"))
			}
			crustSlug = text(crust.Slug)
			crustLabel = text(crust.Label)
			crustDelta = crust.PriceDeltaPaise
		}

		toppings := line.Toppings
		if toppings == nil {
			toppings = make([]pricing.ToppingSnapshot, 0)
		}
		toppingsJSON, err := json.Marshal(toppings)
		if err != nil {
			return CheckoutResult{}, s.internalError(ctx, "checkout_encode_toppings", err)
		}

		itemRow, err := qtx.CreateOrderItem(ctx, sqlc.CreateOrderItemParams{
			ID:               newUUID(),
			OrderID:          orderRow.ID,
			ProductID:        uuid.NullUUID{UUID: productID, Valid: true},
			ProductSlug:      line.ProductSlug,
			NameSnapshot:     line.Name,
			ImageSnapshot:    line.ImageURL,
			CategorySnapshot: line.CategoryType,
			IsVegSnapshot:    productRow.IsVeg,
			SizeSlug:         sizeSlug,
			SizeLabel:        sizeLabel,
			SizeDeltaPaise:   sizeDelta,
			CrustSlug:        crustSlug,
			CrustLabel:       crustLabel,
			CrustDeltaPaise:  crustDelta,
			BasePricePaise:   productSnapshot.BasePricePaise,
			ToppingsSnapshot: toppingsJSON,
			UnitPricePaise:   line.UnitPricePaise,
			Quantity:         int32(line.Quantity),
			LineTotalPaise:   line.LineTotalPaise,
		})
		if err != nil {
			return CheckoutResult{}, s.internalError(ctx, "checkout_create_order_item", err)
		}
		itemRows = append(itemRows, itemRow)
	}

	historyRow, err := qtx.AddOrderStatusHistory(ctx, sqlc.AddOrderStatusHistoryParams{
		ID:              newUUID(),
		OrderID:         orderRow.ID,
		ToStatus:        string(StatusPendingPayment),
		ChangedByUserID: uuid.NullUUID{UUID: userID, Valid: true},
	})
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_create_history", err)
	}

	paymentRow, err := qtx.CreatePayment(ctx, sqlc.CreatePaymentParams{
		ID:          newUUID(),
		OrderID:     orderRow.ID,
		Provider:    "mock",
		AmountPaise: orderRow.TotalPaise,
		Currency:    orderRow.Currency,
		Status:      "created",
		Method:      text("online"),
	})
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_create_payment", err)
	}

	orderDTO, err := orderDTOFromRows(orderRow, itemRows, []sqlc.OrderStatusHistory{historyRow})
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_build_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_commit", err)
	}
	return CheckoutResult{
		Order:   orderDTO,
		Payment: paymentDTOFromRow(paymentRow),
	}, nil
}

// replayCheckout returns the already-created order and its first payment for an
// idempotent retry, skipping closed/unavailable/max/min checks.
func (s *Service) replayCheckout(ctx context.Context, tx pgx.Tx, qtx *sqlc.Queries, existing sqlc.Order) (CheckoutResult, error) {
	items, err := qtx.ListOrderItemsByOrder(ctx, existing.ID)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_replay_items", err)
	}
	history, err := qtx.ListOrderStatusHistoryByOrder(ctx, existing.ID)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_replay_history", err)
	}
	payment, err := qtx.GetFirstPaymentByOrder(ctx, existing.ID)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_replay_payment", err)
	}
	orderDTO, err := orderDTOFromRows(existing, items, history)
	if err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_replay_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutResult{}, s.internalError(ctx, "checkout_replay_commit", err)
	}
	return CheckoutResult{
		Order:   orderDTO,
		Payment: paymentDTOFromRow(payment),
	}, nil
}

// List returns one page of the caller's order summaries filtered by status
// (all, active or one lifecycle status).
func (s *Service) List(ctx context.Context, userID uuid.UUID, status string, page, limit int) (OrderList, error) {
	normalizedStatus, validationErr := validateListRequest(status, page, limit)
	if validationErr != nil {
		return OrderList{}, validationErr
	}

	var offset int32
	if int64(page-1) > maxPostgresOffset/int64(limit) {
		offset = int32(maxPostgresOffset)
	} else {
		offset = int32((page - 1) * limit)
	}

	var (
		rows  []sqlc.Order
		total int64
		err   error
	)
	switch normalizedStatus {
	case "all":
		rows, err = s.q.ListOrdersByUser(ctx, sqlc.ListOrdersByUserParams{
			UserID: userID,
			Limit:  int32(limit),
			Offset: offset,
		})
		if err != nil {
			return OrderList{}, s.internalError(ctx, "list_orders", err)
		}
		total, err = s.q.CountOrdersByUser(ctx, userID)
		if err != nil {
			return OrderList{}, s.internalError(ctx, "count_orders", err)
		}
	case "active":
		rows, err = s.q.ListActiveOrdersByUser(ctx, sqlc.ListActiveOrdersByUserParams{
			UserID: userID,
			Limit:  int32(limit),
			Offset: offset,
		})
		if err != nil {
			return OrderList{}, s.internalError(ctx, "list_active_orders", err)
		}
		total, err = s.q.CountActiveOrdersByUser(ctx, userID)
		if err != nil {
			return OrderList{}, s.internalError(ctx, "count_active_orders", err)
		}
	default:
		rows, err = s.q.ListOrdersByUserByStatus(ctx, sqlc.ListOrdersByUserByStatusParams{
			UserID: userID,
			Status: normalizedStatus,
			Limit:  int32(limit),
			Offset: offset,
		})
		if err != nil {
			return OrderList{}, s.internalError(ctx, "list_orders_by_status", err)
		}
		total, err = s.q.CountOrdersByUserByStatus(ctx, sqlc.CountOrdersByUserByStatusParams{
			UserID: userID,
			Status: normalizedStatus,
		})
		if err != nil {
			return OrderList{}, s.internalError(ctx, "count_orders_by_status", err)
		}
	}

	summaries := make([]OrderSummary, 0, len(rows))
	for _, row := range rows {
		items, itemsErr := s.q.ListOrderItemsByOrder(ctx, row.ID)
		if itemsErr != nil {
			return OrderList{}, s.internalError(ctx, "list_order_items", itemsErr)
		}
		summaries = append(summaries, orderSummaryFromRow(row, items))
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return OrderList{
		Items: summaries,
		Meta: PageMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

// Active returns the caller's current in-progress order (not delivered or
// canceled), or nil when none exists.
func (s *Service) Active(ctx context.Context, userID uuid.UUID) (*Order, error) {
	row, err := s.q.GetActiveOrderByUser(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, s.internalError(ctx, "active_order", err)
	}
	items, err := s.q.ListOrderItemsByOrder(ctx, row.ID)
	if err != nil {
		return nil, s.internalError(ctx, "active_order_items", err)
	}
	history, err := s.q.ListOrderStatusHistoryByOrder(ctx, row.ID)
	if err != nil {
		return nil, s.internalError(ctx, "active_order_history", err)
	}
	dto, err := orderDTOFromRows(row, items, history)
	if err != nil {
		return nil, s.internalError(ctx, "active_order_build", err)
	}
	return &dto, nil
}

// Get returns one order by UUID or order number. Owners always see their own
// orders (including pending_payment); non-owner admins may see paid orders
// only, and all other callers receive the same 404.
func (s *Service) Get(ctx context.Context, callerID uuid.UUID, callerRole, ref string) (Order, error) {
	row, err := s.findOrderByRef(ctx, s.q, ref)
	if err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			return Order{}, httpErr
		}
		return Order{}, s.internalError(ctx, "get_order_lookup", err)
	}
	if row.UserID != callerID {
		if callerRole != adminRole || row.Status == string(StatusPendingPayment) {
			return Order{}, orderNotFoundError()
		}
	}
	items, err := s.q.ListOrderItemsByOrder(ctx, row.ID)
	if err != nil {
		return Order{}, s.internalError(ctx, "get_order_items", err)
	}
	history, err := s.q.ListOrderStatusHistoryByOrder(ctx, row.ID)
	if err != nil {
		return Order{}, s.internalError(ctx, "get_order_history", err)
	}
	dto, err := orderDTOFromRows(row, items, history)
	if err != nil {
		return Order{}, s.internalError(ctx, "get_order_build", err)
	}
	return dto, nil
}

// Tracking returns the UI tracking timeline for one order owned by the caller.
// Unknown, malformed and foreign references all map to the same 404.
func (s *Service) Tracking(ctx context.Context, callerID uuid.UUID, ref string) (Tracking, error) {
	row, err := s.findOrderByRef(ctx, s.q, ref)
	if err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			return Tracking{}, httpErr
		}
		return Tracking{}, s.internalError(ctx, "tracking_lookup_order", err)
	}
	if row.UserID != callerID {
		return Tracking{}, orderNotFoundError()
	}
	history, err := s.q.ListOrderStatusHistoryByOrder(ctx, row.ID)
	if err != nil {
		return Tracking{}, s.internalError(ctx, "tracking_history", err)
	}
	return trackingFromRows(row, history), nil
}

// Cancel cancels the caller's order while it is still cancellable
// (pending_payment, placed or confirmed). Paid cancellations immediately issue
// a processed full refund and mark the payment and order refunded; cancellations
// after preparation starts return 422 INVALID_STATE without writing anything.
func (s *Service) Cancel(ctx context.Context, userID uuid.UUID, ref string, rawReason *string) (Order, error) {
	reason, reasonErr := normalizeCancellationReason(rawReason)
	if reasonErr != nil {
		return Order{}, reasonErr
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, s.internalError(ctx, "cancel_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return Order{}, err
	}
	row, err := s.findOrderByRef(ctx, qtx, ref)
	if err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			return Order{}, httpErr
		}
		return Order{}, s.internalError(ctx, "cancel_lookup_order", err)
	}
	if row.UserID != userID {
		return Order{}, orderNotFoundError()
	}
	locked, err := qtx.GetOrderForUpdate(ctx, row.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, orderNotFoundError()
		}
		return Order{}, s.internalError(ctx, "cancel_lock_order", err)
	}
	from := OrderStatus(locked.Status)
	if !CanTransition(from, StatusCancelled) {
		return Order{}, invalidStateError()
	}

	var refundResult *refunds.IssueResult
	if from == StatusPlaced || from == StatusConfirmed {
		result, refundErr := refunds.IssueInTx(ctx, tx, s.gateway, s.now().UTC(), refunds.IssueParams{
			OrderID:         locked.ID,
			AmountPaise:     nil,
			Reason:          reason,
			CreatedByUserID: &userID,
		})
		if refundErr != nil {
			var providerErr *refunds.ProviderError
			if errors.As(refundErr, &providerErr) {
				if commitErr := tx.Commit(ctx); commitErr != nil {
					return Order{}, s.internalError(ctx, "cancel_refund_provider", errors.Join(providerErr.Err, commitErr))
				}
				return Order{}, s.internalError(ctx, "cancel_refund_provider", providerErr.Err)
			}
			if errors.Is(refundErr, refunds.ErrNoCapturedPayment) ||
				errors.Is(refundErr, refunds.ErrNothingToRefund) ||
				errors.Is(refundErr, refunds.ErrAmountExceedsRemaining) ||
				errors.Is(refundErr, refunds.ErrInvalidAmount) {
				return Order{}, invalidStateError()
			}
			return Order{}, s.internalError(ctx, "cancel_refund", refundErr)
		}
		refundResult = &result
	}

	transition, err := TransitionOrder(ctx, tx, locked.ID, StatusCancelled, &userID, reason)
	if err != nil {
		var invalid *InvalidTransitionError
		if errors.As(err, &invalid) {
			return Order{}, invalidStateError()
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, orderNotFoundError()
		}
		return Order{}, s.internalError(ctx, "cancel_transition", err)
	}

	current, err := qtx.SetOrderCancellationReason(ctx, sqlc.SetOrderCancellationReasonParams{
		ID:                 locked.ID,
		CancellationReason: textValue(reason),
	})
	if err != nil {
		return Order{}, s.internalError(ctx, "cancel_set_reason", err)
	}

	if refundResult != nil {
		metadata := map[string]any{
			"source":             "customer_cancel",
			"refundId":           refundResult.Refund.ID.String(),
			"paymentId":          refundResult.Payment.ID.String(),
			"amountPaise":        refundResult.Refund.AmountPaise,
			"orderPaymentStatus": refundResult.OrderPaymentStatus,
		}
		if reason != nil {
			metadata["reason"] = *reason
		}
		if err := audit.Write(ctx, qtx, audit.Entry{
			ActorUserID: &userID,
			Action:      audit.ActionOrderRefund,
			EntityType:  "order",
			EntityID:    locked.ID.String(),
			Metadata:    metadata,
		}); err != nil {
			return Order{}, s.internalError(ctx, "cancel_audit_refund", err)
		}
	}

	items, err := qtx.ListOrderItemsByOrder(ctx, current.ID)
	if err != nil {
		return Order{}, s.internalError(ctx, "cancel_list_items", err)
	}
	history, err := qtx.ListOrderStatusHistoryByOrder(ctx, current.ID)
	if err != nil {
		return Order{}, s.internalError(ctx, "cancel_list_history", err)
	}
	dto, err := orderDTOFromRows(current, items, history)
	if err != nil {
		return Order{}, s.internalError(ctx, "cancel_build_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, s.internalError(ctx, "cancel_commit", err)
	}
	s.emitEvent(ctx, transition.Event)
	return dto, nil
}

// Reorder rebuilds the caller's cart from the historical order lines using
// current prices and availability. Unavailable/deleted lines are skipped and
// reported as cart warnings; when no line is available the cart service
// returns 409 CONFLICT.
func (s *Service) Reorder(ctx context.Context, userID uuid.UUID, ref string) (cart.Cart, error) {
	if s.cartSvc == nil {
		return cart.Cart{}, s.internalError(ctx, "reorder_cart_service", errors.New("cart service is not configured"))
	}
	row, err := s.findOrderByRef(ctx, s.q, ref)
	if err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			return cart.Cart{}, httpErr
		}
		return cart.Cart{}, s.internalError(ctx, "reorder_lookup_order", err)
	}
	if row.UserID != userID {
		return cart.Cart{}, orderNotFoundError()
	}
	items, err := s.q.ListOrderItemsByOrder(ctx, row.ID)
	if err != nil {
		return cart.Cart{}, s.internalError(ctx, "reorder_list_items", err)
	}
	lines := make([]cart.OrderLineInput, 0, len(items))
	for _, item := range items {
		productRef := item.ProductSlug
		if item.ProductID.Valid {
			productRef = item.ProductID.UUID.String()
		}
		toppings, parseErr := parseToppingsSnapshot(item.ToppingsSnapshot)
		if parseErr != nil {
			return cart.Cart{}, s.internalError(ctx, "reorder_parse_toppings", parseErr)
		}
		toppingRefs := make([]string, 0, len(toppings))
		for _, topping := range toppings {
			if topping.ID != nil && strings.TrimSpace(*topping.ID) != "" {
				toppingRefs = append(toppingRefs, *topping.ID)
				continue
			}
			if topping.Slug != nil && strings.TrimSpace(*topping.Slug) != "" {
				toppingRefs = append(toppingRefs, *topping.Slug)
			}
		}
		lines = append(lines, cart.OrderLineInput{
			OrderItemID: item.ID,
			ProductRef:  productRef,
			Size:        textPointer(item.SizeSlug),
			Crust:       textPointer(item.CrustSlug),
			ToppingRefs: toppingRefs,
			Quantity:    int(item.Quantity),
		})
	}
	result, err := s.cartSvc.Reorder(ctx, userID, lines)
	if err != nil {
		mapped := mapCartError(err)
		var httpErr *HTTPError
		if errors.As(mapped, &httpErr) {
			return cart.Cart{}, httpErr
		}
		return cart.Cart{}, s.internalError(ctx, "reorder", mapped)
	}
	return result, nil
}

// resolveCheckoutAddress resolves the saved address or validates the inline
// delivery address into a frozen snapshot. Domain errors (*HTTPError) are
// returned as-is for the handler; unexpected database errors are wrapped by the
// caller as internal errors.
func (s *Service) resolveCheckoutAddress(ctx context.Context, userID uuid.UUID, req OrderRequest) (AddressSnapshot, error) {
	if req.AddressID != nil {
		addressID, err := uuid.Parse(strings.TrimSpace(*req.AddressID))
		if err != nil {
			return AddressSnapshot{}, addressNotFoundError()
		}
		row, err := s.q.GetAddressByIDForUser(ctx, sqlc.GetAddressByIDForUserParams{
			ID:     addressID,
			UserID: userID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return AddressSnapshot{}, addressNotFoundError()
			}
			return AddressSnapshot{}, err
		}
		snapshot := addressSnapshotFromRow(row)
		if !isServiceable(snapshot.State, snapshot.PostalCode) {
			return AddressSnapshot{}, notServiceableError(snapshot.State, snapshot.PostalCode)
		}
		return snapshot, nil
	}
	if req.DeliveryAddress == nil {
		return AddressSnapshot{}, fieldValidationError("addressId", "addressId or deliveryAddress is required")
	}
	snapshot, httpErr := normalizeInlineAddress(*req.DeliveryAddress)
	if httpErr != nil {
		return AddressSnapshot{}, httpErr
	}
	return snapshot, nil
}

func validateCheckoutRequest(req OrderRequest) (*string, *HTTPError) {
	var details []response.Detail

	method := strings.TrimSpace(req.PaymentMethod)
	switch {
	case method == "":
		details = append(details, response.Detail{Field: "paymentMethod", Issue: "is required"})
	case method != "online":
		details = append(details, response.Detail{Field: "paymentMethod", Issue: "must be online"})
	}

	var instructions *string
	if req.SpecialInstructions != nil {
		trimmed := strings.TrimSpace(*req.SpecialInstructions)
		if trimmed != "" {
			if utf8.RuneCountInString(trimmed) > maxSpecialInstructionsLength {
				details = append(details, response.Detail{
					Field: "specialInstructions",
					Issue: "must be at most 500 characters",
				})
			} else {
				instructions = &trimmed
			}
		}
	}

	if len(req.Items) < 1 || len(req.Items) > pricing.MaxQuoteItems {
		details = append(details, response.Detail{
			Field: "items",
			Issue: fmt.Sprintf("must contain between 1 and %d items", pricing.MaxQuoteItems),
		})
	}

	hasAddressID := req.AddressID != nil
	hasDeliveryAddress := req.DeliveryAddress != nil
	switch {
	case !hasAddressID && !hasDeliveryAddress:
		details = append(details, response.Detail{Field: "addressId", Issue: "addressId or deliveryAddress is required"})
	case hasAddressID && hasDeliveryAddress:
		details = append(details, response.Detail{
			Field: "deliveryAddress",
			Issue: "must not be provided when addressId is set",
		})
	}

	if len(details) > 0 {
		return nil, validationError(details...)
	}
	return instructions, nil
}

func validateListRequest(status string, page, limit int) (string, *HTTPError) {
	var details []response.Detail

	normalizedStatus := strings.TrimSpace(status)
	if normalizedStatus == "" {
		normalizedStatus = "all"
	}
	switch {
	case normalizedStatus == "all", normalizedStatus == "active":
	case IsValidStatus(normalizedStatus):
	default:
		details = append(details, response.Detail{
			Field: "status",
			Issue: "must be one of all, active, pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled", //nolint:misspell // API contract uses British spelling
		})
	}
	if page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if limit < 1 || limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return normalizedStatus, validationError(details...)
	}
	return normalizedStatus, nil
}

func normalizeOptionalIdempotencyKey(key *string) (*string, *HTTPError) {
	if key == nil {
		return nil, nil
	}
	return normalizeIdempotencyKey(*key)
}

func normalizeIdempotencyKey(raw string) (*string, *HTTPError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxIdempotencyKeyLength {
		return nil, fieldValidationError("Idempotency-Key", "must be at most 255 characters")
	}
	return &trimmed, nil
}

func normalizeCancellationReason(raw *string) (*string, *HTTPError) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxCancellationReasonLength {
		return nil, fieldValidationError("reason", "must be at most 500 characters")
	}
	return &trimmed, nil
}

// findOrderByRef resolves a trimmed order UUID or order number. Missing,
// malformed and unknown references return the same 404 order not found error;
// database failures are returned raw for the caller to wrap as internal errors.
func (s *Service) findOrderByRef(ctx context.Context, q *sqlc.Queries, ref string) (sqlc.Order, error) {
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

func restaurantLocation(name string) *time.Location {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		if loc, err := time.LoadLocation(trimmed); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Asia/Kolkata"); err == nil {
		return loc
	}
	return time.UTC
}

// lockUser serializes order writes for a user by locking the user row.
func (s *Service) lockUser(ctx context.Context, q *sqlc.Queries, userID uuid.UUID) error {
	if _, err := q.LockUserByID(ctx, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthenticatedError("authentication required")
		}
		return s.internalError(ctx, "lock_user", err)
	}
	return nil
}

func (s *Service) emitEvent(ctx context.Context, event OrderEvent) {
	if s.events == nil {
		return
	}
	s.events.EmitOrderEvent(ctx, event)
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII and raw driver errors never reach logs or responses.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "orders operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "orders operation failed", "scope", scope)
	}
	return &HTTPError{Status: 500, Code: response.CodeInternalError, Message: "internal server error"}
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
