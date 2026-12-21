// Package refunds implements the shared transactional refund workflow used by
// both customer cancellation and admin order/payment operations.
package refunds

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
)

// Sentinel domain errors returned by IssueInTx.
var (
	ErrNoCapturedPayment      = errors.New("refunds: no captured payment")
	ErrNothingToRefund        = errors.New("refunds: nothing to refund")
	ErrAmountExceedsRemaining = errors.New("refunds: amount exceeds remaining refundable amount")
	ErrInvalidAmount          = errors.New("refunds: invalid amount")
)

// ProviderError reports that the payment gateway rejected or failed a refund.
// FailedRefund is the persisted (inside the caller's transaction) failed
// refund row. Callers may commit the transaction to preserve that failed row
// while leaving the payment and order untouched; otherwise rolling back
// discards everything.
type ProviderError struct {
	Err          error
	FailedRefund sqlc.Refund
}

// Error implements error.
func (e *ProviderError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err != nil {
		return fmt.Sprintf("refunds: provider refund failed: %v", e.Err)
	}
	return "refunds: provider refund failed"
}

// Unwrap exposes the underlying provider error for errors.Is/As.
func (e *ProviderError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// IssueParams describes a refund request. A nil PaymentID selects the order's
// latest refundable payment. A nil AmountPaise refunds the full remaining
// captured amount.
type IssueParams struct {
	OrderID         uuid.UUID
	PaymentID       *uuid.UUID
	AmountPaise     *int64
	Reason          *string
	CreatedByUserID *uuid.UUID
}

// IssueResult is the persisted refund, the updated payment and the resulting
// order payment status.
type IssueResult struct {
	Refund             sqlc.Refund
	Payment            sqlc.Payment
	OrderPaymentStatus string
}

// IssueInTx validates and issues one full or partial refund inside tx. The
// caller owns the transaction and must commit on success. On success the
// refund row is recorded as processed and both the payment and order payment
// status are updated to "refunded" or "partially_refunded".
//
// When the gateway fails, a failed refund row is inserted and a *ProviderError
// is returned without modifying the payment or order. A caller may commit the
// transaction in that case to persist only the failed refund row.
func IssueInTx(ctx context.Context, tx pgx.Tx, gw gateway.Gateway, now time.Time, params IssueParams) (IssueResult, error) {
	if gw == nil {
		return IssueResult{}, errors.New("refunds: payment gateway is required")
	}
	q := sqlc.New(tx)

	var (
		payment sqlc.Payment
		err     error
	)
	if params.PaymentID != nil {
		payment, err = q.GetPaymentForUpdate(ctx, *params.PaymentID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return IssueResult{}, ErrNoCapturedPayment
			}
			return IssueResult{}, err
		}
		if payment.OrderID != params.OrderID {
			return IssueResult{}, ErrNoCapturedPayment
		}
	} else {
		payment, err = q.GetRefundablePaymentByOrder(ctx, params.OrderID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return IssueResult{}, ErrNoCapturedPayment
			}
			return IssueResult{}, err
		}
		payment, err = q.GetPaymentForUpdate(ctx, payment.ID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return IssueResult{}, ErrNoCapturedPayment
			}
			return IssueResult{}, err
		}
	}

	switch payment.Status {
	case "captured", "partially_refunded":
	case "refunded":
		return IssueResult{}, ErrNothingToRefund
	default:
		return IssueResult{}, ErrNoCapturedPayment
	}

	sum, err := q.SumProcessedRefundsByPayment(ctx, payment.ID)
	if err != nil {
		return IssueResult{}, err
	}
	remaining := payment.AmountPaise - sum
	if remaining <= 0 {
		return IssueResult{}, ErrNothingToRefund
	}

	amount := remaining
	if params.AmountPaise != nil {
		amount = *params.AmountPaise
	}
	if amount <= 0 {
		return IssueResult{}, ErrInvalidAmount
	}
	if amount > remaining {
		return IssueResult{}, ErrAmountExceedsRemaining
	}

	providerPaymentID := ""
	if payment.ProviderPaymentID.Valid {
		providerPaymentID = payment.ProviderPaymentID.String
	}
	result, err := gw.Refund(ctx, gateway.RefundRequest{
		OrderID:           payment.OrderID,
		PaymentID:         payment.ID,
		ProviderPaymentID: providerPaymentID,
		AmountPaise:       amount,
		Currency:          payment.Currency,
		Reason:            params.Reason,
	})
	if err != nil {
		failedRow, createErr := q.CreateRefund(ctx, sqlc.CreateRefundParams{
			ID:               newUUID(),
			PaymentID:        payment.ID,
			OrderID:          payment.OrderID,
			AmountPaise:      amount,
			Reason:           textValue(params.Reason),
			ProviderRefundID: pgtype.Text{},
			Status:           "failed",
			CreatedByUserID:  nullUUID(params.CreatedByUserID),
			ProcessedAt:      pgtype.Timestamptz{},
		})
		if createErr != nil {
			return IssueResult{}, fmt.Errorf("refunds: record failed refund: %w (provider error: %v)", createErr, err)
		}
		return IssueResult{}, &ProviderError{Err: err, FailedRefund: failedRow}
	}

	refundID := newUUID()
	providerRefundID := strings.TrimSpace(result.ProviderRefundID)
	if providerRefundID == "" {
		providerRefundID = refundID.String()
	}
	refundRow, err := q.CreateRefund(ctx, sqlc.CreateRefundParams{
		ID:               refundID,
		PaymentID:        payment.ID,
		OrderID:          payment.OrderID,
		AmountPaise:      amount,
		Reason:           textValue(params.Reason),
		ProviderRefundID: text(providerRefundID),
		Status:           "processed",
		CreatedByUserID:  nullUUID(params.CreatedByUserID),
		ProcessedAt:      timestamptz(now.UTC()),
	})
	if err != nil {
		return IssueResult{}, err
	}

	newStatus := "partially_refunded"
	if sum+amount >= payment.AmountPaise {
		newStatus = "refunded"
	}
	updatedPayment, err := q.UpdatePaymentStatusOnly(ctx, sqlc.UpdatePaymentStatusOnlyParams{
		ID:     payment.ID,
		Status: newStatus,
	})
	if err != nil {
		return IssueResult{}, err
	}
	if _, err := q.UpdateOrderPaymentStatus(ctx, sqlc.UpdateOrderPaymentStatusParams{
		ID:            payment.OrderID,
		PaymentStatus: newStatus,
	}); err != nil {
		return IssueResult{}, err
	}
	return IssueResult{
		Refund:             refundRow,
		Payment:            updatedPayment,
		OrderPaymentStatus: newStatus,
	}, nil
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

func nullUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func timestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}
