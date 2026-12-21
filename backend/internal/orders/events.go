package orders

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Order event types emitted by the order service.
const (
	EventOrderStatusChanged = "order.status_changed"
)

// OrderEvent is the metadata-only notification emitted after an order status
// transition commits. It deliberately carries no address or contact details.
type OrderEvent struct {
	Type        string
	OrderID     uuid.UUID
	OrderNumber string
	UserID      uuid.UUID
	FromStatus  OrderStatus
	ToStatus    OrderStatus
	ActorID     *uuid.UUID
	Note        *string
	OccurredAt  time.Time
}

// EventSink receives order events. Implementations must not block the request
// path for long; the default sink only logs metadata.
type EventSink interface {
	EmitOrderEvent(ctx context.Context, event OrderEvent)
}

// logEventSink is the default EventSink. It logs only event metadata (type,
// order identifiers and statuses) and never customer PII, notes or addresses.
type logEventSink struct {
	logger *slog.Logger
}

func newLogEventSink(logger *slog.Logger) EventSink {
	if logger == nil {
		logger = slog.Default()
	}
	return &logEventSink{logger: logger}
}

// NewLogEventSink returns the default metadata-only EventSink. A nil logger
// falls back to slog.Default.
func NewLogEventSink(logger *slog.Logger) EventSink {
	return newLogEventSink(logger)
}

func (s *logEventSink) EmitOrderEvent(ctx context.Context, event OrderEvent) {
	logger := slog.Default()
	if s != nil && s.logger != nil {
		logger = s.logger
	}
	attrs := []any{
		"event_type", event.Type,
		"order_id", event.OrderID.String(),
		"order_number", event.OrderNumber,
		"from_status", string(event.FromStatus),
		"to_status", string(event.ToStatus),
		"occurred_at", event.OccurredAt.UTC().Format(time.RFC3339),
	}
	if event.ActorID != nil {
		attrs = append(attrs, "actor_id", event.ActorID.String())
	}
	logger.InfoContext(ctx, "order event", attrs...)
}
