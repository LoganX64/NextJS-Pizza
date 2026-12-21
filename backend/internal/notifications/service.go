// Package notifications wires committed domain events to best-effort email
// delivery. Order and refund jobs reload their snapshots inside the background
// worker so nothing is sent before the transaction commits (D68).
package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
)

// Service implements orders.EventSink and payments.RefundNotifier. It logs
// order event metadata and enqueues transactional emails after commit.
type Service struct {
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	logger   *slog.Logger
	inner    notify.Notifier
	enqueuer notify.Enqueuer
	events   orders.EventSink
}

var (
	_ orders.EventSink = (*Service)(nil)
)

// NewService builds the notification event sink. inner is the raw notifier used
// inside worker jobs; enqueuer schedules the jobs. When enqueuer is nil jobs run
// synchronously as a deterministic fallback.
func NewService(pool *pgxpool.Pool, logger *slog.Logger, inner notify.Notifier, enqueuer notify.Enqueuer) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if inner == nil {
		inner = notify.NewLogNotifier(logger)
	}
	var q *sqlc.Queries
	if pool != nil {
		q = sqlc.New(pool)
	}
	return &Service{
		pool:     pool,
		q:        q,
		logger:   logger,
		inner:    inner,
		enqueuer: enqueuer,
		events:   orders.NewLogEventSink(logger),
	}
}

// EmitOrderEvent logs event metadata and schedules the selected order email
// (D69). No email is sent for pending_payment, confirmed or preparing.
func (s *Service) EmitOrderEvent(ctx context.Context, event orders.OrderEvent) {
	if s == nil {
		return
	}
	if s.events != nil {
		s.events.EmitOrderEvent(ctx, event)
	}
	if event.Type != "" && event.Type != orders.EventOrderStatusChanged {
		return
	}
	switch event.ToStatus {
	case orders.StatusPlaced, orders.StatusOutForDelivery, orders.StatusDelivered, orders.StatusCancelled:
	default:
		return
	}
	orderID := event.OrderID
	toStatus := event.ToStatus
	schedule(s, "order_"+string(toStatus), func(jobCtx context.Context) error {
		return s.sendOrderEmail(jobCtx, orderID, toStatus)
	})
}

// NotifyRefundProcessed enqueues a refund confirmation for a processed refund.
func (s *Service) NotifyRefundProcessed(ctx context.Context, orderID, refundID uuid.UUID) {
	if s == nil {
		return
	}
	schedule(s, notify.TemplateRefundProcessed, func(jobCtx context.Context) error {
		return s.sendRefundEmail(jobCtx, orderID, refundID)
	})
}

// SendOptionalUpdate sends an optional/marketing update to userID, suppressed
// when the user has notifications disabled (D67).
func (s *Service) SendOptionalUpdate(ctx context.Context, userID uuid.UUID, subject, body string) error {
	if s == nil || s.q == nil {
		return errors.New("notifications: database is not configured")
	}
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("notifications: load user: %w", err)
	}
	if !user.NotificationsEnabled {
		return nil
	}
	to := user.Email
	fullName := user.FullName
	enabled := user.NotificationsEnabled
	fn := func(jobCtx context.Context) error {
		return s.inner.SendOptionalUpdate(jobCtx, to, fullName, enabled, subject, body)
	}
	if s.enqueuer == nil {
		return runDirect(s.logger, notify.TemplateOptionalUpdate, fn)
	}
	if !s.enqueuer.Enqueue(notify.TemplateOptionalUpdate, fn) {
		return errors.New("notifications: queue unavailable")
	}
	return nil
}

func schedule(s *Service, name string, fn func(context.Context) error) {
	if s.enqueuer == nil {
		_ = runDirect(s.logger, name, fn)
		return
	}
	s.enqueuer.Enqueue(name, fn)
}

func runDirect(logger *slog.Logger, name string, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := fn(ctx); err != nil {
		if logger != nil {
			logger.Warn("notification delivery failed",
				"job", name,
				"error_type", fmt.Sprintf("%T", err),
			)
		}
		return err
	}
	return nil
}

func (s *Service) sendOrderEmail(ctx context.Context, orderID uuid.UUID, toStatus orders.OrderStatus) error {
	if s.q == nil {
		return errors.New("notifications: database is not configured")
	}
	order, err := s.q.GetOrderByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("notifications: load order: %w", err)
	}
	user, ok, err := s.loadRecipient(ctx, order.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	items, err := s.q.ListOrderItemsByOrder(ctx, order.ID)
	if err != nil {
		return fmt.Errorf("notifications: load order items: %w", err)
	}
	data := orderEmailData(order, items)
	switch toStatus {
	case orders.StatusPlaced:
		return s.inner.SendOrderPlaced(ctx, user.Email, user.FullName, data)
	case orders.StatusOutForDelivery:
		return s.inner.SendOrderOutForDelivery(ctx, user.Email, user.FullName, data)
	case orders.StatusDelivered:
		return s.inner.SendOrderDelivered(ctx, user.Email, user.FullName, data)
	case orders.StatusCancelled:
		refunds, err := s.q.ListRefundsByOrder(ctx, order.ID)
		if err != nil {
			return fmt.Errorf("notifications: load order refunds: %w", err)
		}
		var total int64
		var refundReason *string
		for _, refund := range refunds {
			if refund.Status != "processed" {
				continue
			}
			total += refund.AmountPaise
			if refundReason == nil && refund.Reason.Valid && refund.Reason.String != "" {
				reason := refund.Reason.String
				refundReason = &reason
			}
		}
		data.RefundAmountPaise = total
		data.RefundReason = refundReason
		return s.inner.SendOrderCancelled(ctx, user.Email, user.FullName, data)
	default:
		return nil
	}
}

func (s *Service) sendRefundEmail(ctx context.Context, orderID, refundID uuid.UUID) error {
	if s.q == nil {
		return errors.New("notifications: database is not configured")
	}
	order, err := s.q.GetOrderByID(ctx, orderID)
	if err != nil {
		return fmt.Errorf("notifications: load order: %w", err)
	}
	user, ok, err := s.loadRecipient(ctx, order.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	refunds, err := s.q.ListRefundsByOrder(ctx, order.ID)
	if err != nil {
		return fmt.Errorf("notifications: load refunds: %w", err)
	}
	var refund *sqlc.Refund
	for i := range refunds {
		if refunds[i].ID == refundID {
			refund = &refunds[i]
			break
		}
	}
	if refund == nil || refund.Status != "processed" {
		return nil
	}
	processedAt := time.Now().UTC()
	if refund.ProcessedAt.Valid {
		processedAt = refund.ProcessedAt.Time.UTC()
	}
	data := notify.RefundEmailData{
		OrderNumber:   order.OrderNumber,
		AmountPaise:   refund.AmountPaise,
		Reason:        textPointer(refund.Reason),
		PaymentStatus: order.PaymentStatus,
		ProcessedAt:   processedAt,
	}
	return s.inner.SendRefundProcessed(ctx, user.Email, user.FullName, data)
}

func (s *Service) loadRecipient(ctx context.Context, userID uuid.UUID) (sqlc.User, bool, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.User{}, false, nil
		}
		return sqlc.User{}, false, fmt.Errorf("notifications: load user: %w", err)
	}
	return user, true, nil
}

func orderEmailData(order sqlc.Order, items []sqlc.OrderItem) notify.OrderEmailData {
	lines := make([]notify.OrderEmailItem, 0, len(items))
	for _, item := range items {
		lines = append(lines, notify.OrderEmailItem{
			Name:           item.NameSnapshot,
			Quantity:       int(item.Quantity),
			LineTotalPaise: item.LineTotalPaise,
		})
	}
	var eta *time.Time
	if order.EstimatedDeliveryAt.Valid {
		t := order.EstimatedDeliveryAt.Time.UTC()
		eta = &t
	}
	return notify.OrderEmailData{
		OrderNumber:         order.OrderNumber,
		Items:               lines,
		SubtotalPaise:       order.SubtotalPaise,
		DeliveryFeePaise:    order.DeliveryFeePaise,
		DiscountPaise:       order.DiscountPaise,
		TaxPaise:            order.TaxPaise,
		TotalPaise:          order.TotalPaise,
		Currency:            order.Currency,
		EstimatedDeliveryAt: eta,
		CancellationReason:  textPointer(order.CancellationReason),
	}
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}
