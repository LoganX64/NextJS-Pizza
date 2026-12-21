package orders

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// OrderStatus is the lifecycle state of an order.
type OrderStatus string

// Order lifecycle statuses (D54, D58, D61).
const (
	StatusPendingPayment OrderStatus = "pending_payment"
	StatusPlaced         OrderStatus = "placed"
	StatusConfirmed      OrderStatus = "confirmed"
	StatusPreparing      OrderStatus = "preparing"
	StatusOutForDelivery OrderStatus = "out_for_delivery"
	StatusDelivered      OrderStatus = "delivered"
	StatusCancelled      OrderStatus = "cancelled" //nolint:misspell // API contract uses British spelling
)

// allOrderStatuses is the canonical status order used for validation and
// documentation-friendly error messages.
var allOrderStatuses = []OrderStatus{
	StatusPendingPayment,
	StatusPlaced,
	StatusConfirmed,
	StatusPreparing,
	StatusOutForDelivery,
	StatusDelivered,
	StatusCancelled,
}

// allowedTransitions is the state machine matrix. Terminal statuses map to an
// empty list and there are no self transitions. Preparation and later cannot be
// canceled (D54).
var allowedTransitions = map[OrderStatus][]OrderStatus{
	StatusPendingPayment: {StatusPlaced, StatusCancelled},
	StatusPlaced:         {StatusConfirmed, StatusCancelled},
	StatusConfirmed:      {StatusPreparing, StatusCancelled},
	StatusPreparing:      {StatusOutForDelivery},
	StatusOutForDelivery: {StatusDelivered},
	StatusDelivered:      {},
	StatusCancelled:      {},
}

// InvalidTransitionError reports an order transition that the state machine
// does not allow.
type InvalidTransitionError struct {
	From OrderStatus
	To   OrderStatus
}

// Error implements error.
func (e *InvalidTransitionError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("orders: invalid transition from %s to %s", e.From, e.To)
}

// IsValidStatus reports whether raw is one of the seven persisted statuses.
func IsValidStatus(raw string) bool {
	for _, status := range allOrderStatuses {
		if string(status) == raw {
			return true
		}
	}
	return false
}

// CanTransition reports whether the state machine allows from -> to. Self
// transitions, transitions out of terminal states and cancellation after
// preparation starts are never allowed.
func CanTransition(from, to OrderStatus) bool {
	for _, next := range allowedTransitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// AllowedTransitions returns a fresh slice of statuses reachable from from in
// one transition. Terminal and unknown statuses return an empty slice.
func AllowedTransitions(from OrderStatus) []OrderStatus {
	next := allowedTransitions[from]
	out := make([]OrderStatus, len(next))
	copy(out, next)
	return out
}

// IsTerminal reports whether the status is final (delivered or canceled).
func IsTerminal(status OrderStatus) bool {
	return status == StatusDelivered || status == StatusCancelled
}

// TransitionResult is the updated order row plus the event to emit once the
// surrounding transaction commits.
type TransitionResult struct {
	Order sqlc.Order
	Event OrderEvent
}

// TransitionOrder applies one state-machine transition inside tx using the
// shared business rules: it locks the order row, validates the transition,
// sets the transition timestamp(s) and payment status, appends a status
// history row and returns the updated order with its notification event.
//
// ETA is computed exactly once when the order first becomes placed
// (placed_at + restaurant.estimated_delivery_minutes) and is never recalculated
// by later transitions (D58). The caller owns the transaction: on any error the
// caller must roll back; on success the caller commits and only then emits the
// returned event.
func TransitionOrder(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, toStatus OrderStatus, actorID *uuid.UUID, note *string) (TransitionResult, error) {
	q := sqlc.New(tx)

	order, err := q.GetOrderForUpdate(ctx, orderID)
	if err != nil {
		return TransitionResult{}, err
	}
	from := OrderStatus(order.Status)
	if !IsValidStatus(order.Status) || !IsValidStatus(string(toStatus)) || !CanTransition(from, toStatus) {
		return TransitionResult{}, &InvalidTransitionError{From: from, To: toStatus}
	}

	now := time.Now().UTC()
	params := sqlc.ApplyOrderTransitionParams{
		ID:     order.ID,
		Status: string(toStatus),
	}
	switch toStatus {
	case StatusPlaced:
		placedAt := now
		if order.PlacedAt.Valid {
			placedAt = order.PlacedAt.Time.UTC()
		}
		params.PlacedAt = timestamptz(placedAt)
		if !order.EstimatedDeliveryAt.Valid {
			restaurant, err := q.GetRestaurant(ctx)
			if err != nil {
				return TransitionResult{}, err
			}
			eta := placedAt.Add(time.Duration(restaurant.EstimatedDeliveryMinutes) * time.Minute)
			params.EstimatedDeliveryAt = timestamptz(eta)
		}
		params.PaymentStatus = text("paid")
	case StatusConfirmed:
		params.ConfirmedAt = timestamptz(now)
	case StatusDelivered:
		params.DeliveredAt = timestamptz(now)
	case StatusCancelled:
		params.CancelledAt = timestamptz(now)
	}

	updated, err := q.ApplyOrderTransition(ctx, params)
	if err != nil {
		return TransitionResult{}, err
	}

	changedBy := uuid.NullUUID{}
	if actorID != nil {
		changedBy = uuid.NullUUID{UUID: *actorID, Valid: true}
	}
	historyNote := pgtype.Text{}
	var noteCopy *string
	if note != nil {
		trimmed := *note
		historyNote = text(trimmed)
		noteCopy = &trimmed
	}
	if _, err := q.AddOrderStatusHistory(ctx, sqlc.AddOrderStatusHistoryParams{
		ID:              newUUID(),
		OrderID:         updated.ID,
		FromStatus:      text(string(from)),
		ToStatus:        string(toStatus),
		Note:            historyNote,
		ChangedByUserID: changedBy,
	}); err != nil {
		return TransitionResult{}, err
	}

	var actorCopy *uuid.UUID
	if actorID != nil {
		value := *actorID
		actorCopy = &value
	}
	event := OrderEvent{
		Type:        EventOrderStatusChanged,
		OrderID:     updated.ID,
		OrderNumber: updated.OrderNumber,
		UserID:      updated.UserID,
		FromStatus:  from,
		ToStatus:    toStatus,
		ActorID:     actorCopy,
		Note:        noteCopy,
		OccurredAt:  now,
	}
	return TransitionResult{Order: updated, Event: event}, nil
}

// timestamptz wraps a time as a valid pgtype.Timestamptz.
func timestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

// text wraps a string as a valid pgtype.Text.
func text(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}
