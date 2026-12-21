//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- Shared helpers ---------------------------------------------------------

func m7SubtractCounts(after, before m7RowCounts) m7RowCounts {
	return m7RowCounts{
		Orders:             after.Orders - before.Orders,
		OrderItems:         after.OrderItems - before.OrderItems,
		OrderHistory:       after.OrderHistory - before.OrderHistory,
		Payments:           after.Payments - before.Payments,
		Refunds:            after.Refunds - before.Refunds,
		Carts:              after.Carts - before.Carts,
		CartItems:          after.CartItems - before.CartItems,
		CartItemToppings:   after.CartItemToppings - before.CartItemToppings,
		OrderNumberCounter: after.OrderNumberCounter - before.OrderNumberCounter,
	}
}

func m7AssertCountDelta(t *testing.T, label string, before, after, wantDelta m7RowCounts) {
	t.Helper()
	got := m7SubtractCounts(after, before)
	if got != wantDelta {
		t.Errorf("%s: row count delta = %+v, want %+v", label, got, wantDelta)
	}
}

func m7ExpectHTTPError(t *testing.T, label string, err error, status int, code, message string) *orders.HTTPError {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected error, got nil", label)
	}
	var httpErr *orders.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("%s: error type %T (%v), want *orders.HTTPError", label, err, err)
	}
	if httpErr.Status != status || httpErr.Code != code {
		t.Errorf("%s: error = %d %s (%q), want %d %s", label, httpErr.Status, httpErr.Code, httpErr.Message, status, code)
	}
	if message != "" && httpErr.Message != message {
		t.Errorf("%s: error message = %q, want %q", label, httpErr.Message, message)
	}
	return httpErr
}

func m7HistoryForStatus(t *testing.T, label string, rows []sqlc.OrderStatusHistory, to string) sqlc.OrderStatusHistory {
	t.Helper()
	for _, row := range rows {
		if row.ToStatus == to {
			return row
		}
	}
	t.Fatalf("%s: no history row with to_status=%q (rows=%d)", label, to, len(rows))
	return sqlc.OrderStatusHistory{}
}

func m7AssertOrderEvent(t *testing.T, label string, event orders.OrderEvent, wantType string, orderID uuid.UUID, orderNumber string, userID uuid.UUID, from, to orders.OrderStatus, actorID *uuid.UUID, note *string, notBefore, notAfter time.Time) {
	t.Helper()
	m6AssertString(t, label+".type", event.Type, wantType)
	if event.OrderID != orderID {
		t.Errorf("%s.orderId = %s, want %s", label, event.OrderID, orderID)
	}
	m6AssertString(t, label+".orderNumber", event.OrderNumber, orderNumber)
	if event.UserID != userID {
		t.Errorf("%s.userId = %s, want %s", label, event.UserID, userID)
	}
	m6AssertString(t, label+".fromStatus", string(event.FromStatus), string(from))
	m6AssertString(t, label+".toStatus", string(event.ToStatus), string(to))
	switch {
	case actorID == nil && event.ActorID == nil:
	case actorID == nil:
		t.Errorf("%s.actorId = %s, want nil", label, *event.ActorID)
	case event.ActorID == nil:
		t.Errorf("%s.actorId = nil, want %s", label, *actorID)
	case *event.ActorID != *actorID:
		t.Errorf("%s.actorId = %s, want %s", label, *event.ActorID, *actorID)
	}
	switch {
	case note == nil && event.Note == nil:
	case note == nil:
		t.Errorf("%s.note = %q, want nil", label, *event.Note)
	case event.Note == nil:
		t.Errorf("%s.note = nil, want %q", label, *note)
	case *event.Note != *note:
		t.Errorf("%s.note = %q, want %q", label, *event.Note, *note)
	}
	if event.OccurredAt.IsZero() {
		t.Errorf("%s.occurredAt is zero", label)
	} else if event.OccurredAt.Before(notBefore.Add(-time.Second)) || event.OccurredAt.After(notAfter.Add(time.Second)) {
		t.Errorf("%s.occurredAt = %s, want within [%s, %s]", label, event.OccurredAt, notBefore, notAfter)
	}
}

// m7AdvanceOrder drives an order from pending_payment to target through the
// shared TransitionOrder state machine. cancelled advances directly from
// pending_payment (the only legal pre-payment cancelled transition).
func m7AdvanceOrder(t *testing.T, app *m3App, orderID uuid.UUID, target orders.OrderStatus) {
	t.Helper()
	if target == orders.StatusPendingPayment {
		return
	}
	var path []orders.OrderStatus
	if target == orders.StatusCancelled {
		path = []orders.OrderStatus{orders.StatusCancelled}
	} else {
		reached := false
		for _, next := range []orders.OrderStatus{
			orders.StatusPlaced,
			orders.StatusConfirmed,
			orders.StatusPreparing,
			orders.StatusOutForDelivery,
			orders.StatusDelivered,
		} {
			path = append(path, next)
			if next == target {
				reached = true
				break
			}
		}
		if !reached {
			t.Fatalf("m7AdvanceOrder: unsupported target status %q", target)
		}
	}
	for _, next := range path {
		if _, err := m7TransitionApply(t, app, orderID, next, nil, nil); err != nil {
			t.Fatalf("advance order %s to %s: %v", orderID, next, err)
		}
	}
}

// --- Cancel -----------------------------------------------------------------

func m7CancelRequest(t *testing.T, app *m3App, token, ref string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m7OrdersPath+"/"+ref+"/cancel", token, body)
}

func m7CancelOK(t *testing.T, label string, w *httptest.ResponseRecorder) m7Order {
	t.Helper()
	order, _ := m7DecodeOrderOK(t, label, w)
	return order
}

func m7CancelledPendingSteps(t *testing.T, label string, steps []m7TrackingStep) {
	t.Helper()
	m7AssertSteps(t, label, steps, []m7StepWant{
		{Key: "order_placed", Label: "Order Placed", State: "pending"},
		{Key: "preparing", Label: "Preparing", State: "pending"},
		{Key: "on_the_way", Label: "On the Way", State: "pending"},
		{Key: "delivered", Label: "Delivered", State: "pending"},
	})
}

func TestM7CancelOrder(t *testing.T) {
	app := m7NewApp(t)
	userID, token := m7NewUser(t, app, "m7-cancel-owner@example.com")
	_, otherToken := m7NewUser(t, app, "m7-cancel-other@example.com")
	adminToken := m7AdminToken(t, app)

	t.Run("pending_payment cancel creates no refund and returns cancelled tracking", func(t *testing.T) {
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		orderID := uuid.MustParse(order.ID)
		paymentsBefore := m7PaymentRows(t, app, orderID)
		if len(paymentsBefore) != 1 || paymentsBefore[0].Status != "created" {
			t.Fatalf("checkout payment = %+v, want one created payment", paymentsBefore)
		}
		if n := len(m7RefundRows(t, app, orderID)); n != 0 {
			t.Fatalf("checkout refunds = %d, want 0", n)
		}
		beforeCounts := m7CountRows(t, app)

		before := time.Now().UTC()
		w := m7CancelRequest(t, app, token, order.ID, map[string]any{"reason": "  Customer changed mind  "})
		after := time.Now().UTC()
		cancelled := m7CancelOK(t, "pending cancel", w)

		m6AssertString(t, "response.status", cancelled.Status, "cancelled")
		m6AssertString(t, "response.paymentStatus", cancelled.PaymentStatus, "pending")
		m6AssertStringPtr(t, "response.placedAt", cancelled.PlacedAt, nil)
		m6AssertStringPtr(t, "response.confirmedAt", cancelled.ConfirmedAt, nil)
		m6AssertStringPtr(t, "response.estimatedDeliveryAt", cancelled.EstimatedDeliveryAt, nil)
		m6AssertStringPtr(t, "response.deliveredAt", cancelled.DeliveredAt, nil)
		if cancelled.CancelledAt == nil {
			t.Fatalf("response.cancelledAt = null, want timestamp")
		}
		m7AssertTimeWithin(t, "response.cancelledAt", *cancelled.CancelledAt, before, after.Sub(before)+time.Second)
		m6AssertStringPtr(t, "response.cancellationReason", cancelled.CancellationReason, m6StringPtr("Customer changed mind"))
		m7CancelledPendingSteps(t, "response.trackingSteps", cancelled.TrackingSteps)

		rows := m7HistoryRowList(t, app, orderID)
		if len(rows) != 2 {
			t.Fatalf("history rows = %d, want 2", len(rows))
		}
		cancelRow := m7HistoryForStatus(t, "pending cancel history", rows, "cancelled")
		if !cancelRow.FromStatus.Valid || cancelRow.FromStatus.String != "pending_payment" {
			t.Errorf("cancel history from_status = %+v, want pending_payment", cancelRow.FromStatus)
		}
		if !cancelRow.Note.Valid || cancelRow.Note.String != "Customer changed mind" {
			t.Errorf("cancel history note = %+v, want Customer changed mind", cancelRow.Note)
		}
		if !cancelRow.ChangedByUserID.Valid || cancelRow.ChangedByUserID.UUID != userID {
			t.Errorf("cancel history changed_by_user_id = %+v, want %s", cancelRow.ChangedByUserID, userID)
		}

		// Tracking endpoint returns the same cancelled timeline.
		w = m7TrackingGet(t, app, token, order.ID)
		tracking, _ := m7DecodeTrackingOK(t, "tracking after pending cancel", w)
		m6AssertString(t, "tracking.status", tracking.Status, "cancelled")
		m6AssertString(t, "tracking.statusLabel", tracking.StatusLabel, "Cancelled")
		m6AssertStringPtr(t, "tracking.estimatedDeliveryAt", tracking.EstimatedDeliveryAt, nil)
		m7CancelledPendingSteps(t, "tracking.steps", tracking.Steps)
		if len(tracking.History) != 2 {
			t.Errorf("tracking.history len = %d, want 2", len(tracking.History))
		}

		paymentsAfter := m7PaymentRows(t, app, orderID)
		if len(paymentsAfter) != 1 || paymentsAfter[0].ID != paymentsBefore[0].ID || paymentsAfter[0].Status != "created" {
			t.Errorf("payments after pending cancel = %+v, want unchanged created payment", paymentsAfter)
		}
		if n := len(m7RefundRows(t, app, orderID)); n != 0 {
			t.Errorf("refunds after pending cancel = %d, want 0", n)
		}
		row := m7OrderByID(t, app, orderID)
		m6AssertString(t, "db.status", row.Status, "cancelled")
		m6AssertString(t, "db.paymentStatus", row.PaymentStatus, "pending")
		m7AssertCountDelta(t, "pending cancel rows", beforeCounts, m7CountRows(t, app), m7RowCounts{OrderHistory: 1})
	})

	t.Run("placed paid cancel creates full processed mock refund and preserves ETA", func(t *testing.T) {
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		orderID := uuid.MustParse(order.ID)
		placedRes, err := m7TransitionApply(t, app, orderID, orders.StatusPlaced, nil, nil)
		if err != nil {
			t.Fatalf("transition to placed: %v", err)
		}
		paymentRows := m7PaymentRows(t, app, orderID)
		if len(paymentRows) != 1 {
			t.Fatalf("payments = %d, want 1", len(paymentRows))
		}
		payment := paymentRows[0]
		m7SetPaymentStatus(t, app, payment.ID, "captured")
		placedAt := placedRes.Order.PlacedAt.Time.UTC()
		eta := placedRes.Order.EstimatedDeliveryAt.Time.UTC()

		// Changing restaurant ETA now must not recalculate this order's stored ETA.
		m7Exec(t, app, `UPDATE restaurants SET estimated_delivery_minutes = 90`)
		beforeCounts := m7CountRows(t, app)

		before := time.Now().UTC()
		w := m7CancelRequest(t, app, token, order.OrderNumber, map[string]any{"reason": "  Kitchen mistake  "})
		after := time.Now().UTC()
		cancelled := m7CancelOK(t, "placed cancel", w)

		m6AssertString(t, "response.status", cancelled.Status, "cancelled")
		m6AssertString(t, "response.paymentStatus", cancelled.PaymentStatus, "refunded")
		m6AssertStringPtr(t, "response.placedAt", cancelled.PlacedAt, m6StringPtr(placedAt.Format(time.RFC3339)))
		m6AssertStringPtr(t, "response.estimatedDeliveryAt", cancelled.EstimatedDeliveryAt, m6StringPtr(eta.Format(time.RFC3339)))
		if cancelled.CancelledAt == nil {
			t.Fatalf("response.cancelledAt = null, want timestamp")
		}
		m7AssertTimeWithin(t, "response.cancelledAt", *cancelled.CancelledAt, before, after.Sub(before)+time.Second)
		m6AssertStringPtr(t, "response.cancellationReason", cancelled.CancellationReason, m6StringPtr("Kitchen mistake"))
		m7AssertSteps(t, "response.trackingSteps", cancelled.TrackingSteps, []m7StepWant{
			{Key: "order_placed", Label: "Order Placed", State: "done", CompletedAt: m6StringPtr(placedAt.Format(time.RFC3339))},
			{Key: "preparing", Label: "Preparing", State: "pending"},
			{Key: "on_the_way", Label: "On the Way", State: "pending"},
			{Key: "delivered", Label: "Delivered", State: "pending"},
		})

		rows := m7HistoryRowList(t, app, orderID)
		if len(rows) != 3 {
			t.Fatalf("history rows = %d, want 3", len(rows))
		}
		cancelRow := m7HistoryForStatus(t, "placed cancel history", rows, "cancelled")
		if !cancelRow.FromStatus.Valid || cancelRow.FromStatus.String != "placed" {
			t.Errorf("cancel history from_status = %+v, want placed", cancelRow.FromStatus)
		}
		if !cancelRow.Note.Valid || cancelRow.Note.String != "Kitchen mistake" {
			t.Errorf("cancel history note = %+v, want Kitchen mistake", cancelRow.Note)
		}
		if !cancelRow.ChangedByUserID.Valid || cancelRow.ChangedByUserID.UUID != userID {
			t.Errorf("cancel history changed_by = %+v, want %s", cancelRow.ChangedByUserID, userID)
		}

		refunds := m7RefundRows(t, app, orderID)
		if len(refunds) != 1 {
			t.Fatalf("refunds = %d, want 1", len(refunds))
		}
		refund := refunds[0]
		if refund.PaymentID != payment.ID {
			t.Errorf("refund.paymentId = %s, want %s", refund.PaymentID, payment.ID)
		}
		if refund.OrderID != orderID {
			t.Errorf("refund.orderId = %s, want %s", refund.OrderID, orderID)
		}
		m6AssertInt64(t, "refund.amountPaise", refund.AmountPaise, payment.AmountPaise)
		m6AssertInt64(t, "refund full total", refund.AmountPaise, cancelled.TotalPaise)
		if !refund.Reason.Valid || refund.Reason.String != "Kitchen mistake" {
			t.Errorf("refund.reason = %+v, want Kitchen mistake", refund.Reason)
		}
		if !refund.ProviderRefundID.Valid || !strings.HasPrefix(refund.ProviderRefundID.String, "mock_refund_") {
			t.Fatalf("refund.providerRefundId = %+v, want mock_refund_<uuid>", refund.ProviderRefundID)
		}
		if _, err := uuid.Parse(strings.TrimPrefix(refund.ProviderRefundID.String, "mock_refund_")); err != nil {
			t.Errorf("refund.providerRefundId suffix is not a UUID: %q (%v)", refund.ProviderRefundID.String, err)
		}
		m6AssertString(t, "refund.status", refund.Status, "processed")
		if !refund.CreatedByUserID.Valid || refund.CreatedByUserID.UUID != userID {
			t.Errorf("refund.createdByUserId = %+v, want %s", refund.CreatedByUserID, userID)
		}
		if !refund.ProcessedAt.Valid {
			t.Errorf("refund.processedAt = invalid, want timestamp")
		} else if refund.ProcessedAt.Time.Before(before.Add(-time.Second)) || refund.ProcessedAt.Time.After(after.Add(time.Second)) {
			t.Errorf("refund.processedAt = %s, want within [%s, %s]", refund.ProcessedAt.Time, before, after)
		}

		paymentsAfter := m7PaymentRows(t, app, orderID)
		if len(paymentsAfter) != 1 || paymentsAfter[0].ID != payment.ID || paymentsAfter[0].Status != "refunded" {
			t.Errorf("payments after paid cancel = %+v, want single refunded payment %s", paymentsAfter, payment.ID)
		}
		row := m7OrderByID(t, app, orderID)
		m6AssertString(t, "db.status", row.Status, "cancelled")
		m6AssertString(t, "db.paymentStatus", row.PaymentStatus, "refunded")
		if !row.CancellationReason.Valid || row.CancellationReason.String != "Kitchen mistake" {
			t.Errorf("db.cancellationReason = %+v, want Kitchen mistake", row.CancellationReason)
		}
		if !row.PlacedAt.Valid || !row.PlacedAt.Time.Equal(placedAt) {
			t.Errorf("db.placedAt = %+v, want %s", row.PlacedAt, placedAt)
		}
		if !row.EstimatedDeliveryAt.Valid || !row.EstimatedDeliveryAt.Time.Equal(eta) {
			t.Errorf("db.estimatedDeliveryAt = %+v, want %s (unchanged)", row.EstimatedDeliveryAt, eta)
		}
		if !row.CancelledAt.Valid {
			t.Errorf("db.cancelledAt invalid, want timestamp")
		}
		m7AssertCountDelta(t, "paid cancel rows", beforeCounts, m7CountRows(t, app), m7RowCounts{OrderHistory: 1, Refunds: 1})

		// Duplicate cancellation is 422 INVALID_STATE and writes nothing.
		beforeDupCounts := m7CountRows(t, app)
		w = m7CancelRequest(t, app, token, order.ID, nil)
		m7ExpectError(t, "duplicate cancel", w, http.StatusUnprocessableEntity, response.CodeInvalidState, "order cannot be cancelled in its current state")
		m7AssertCountsEqual(t, "duplicate cancel rows", m7CountRows(t, app), beforeDupCounts)
		if n := len(m7RefundRows(t, app, orderID)); n != 1 {
			t.Errorf("refunds after duplicate cancel = %d, want 1", n)
		}
	})

	t.Run("confirmed paid cancel creates refund and cancelled tracking", func(t *testing.T) {
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		orderID := uuid.MustParse(order.ID)
		placedRes, err := m7TransitionApply(t, app, orderID, orders.StatusPlaced, nil, nil)
		if err != nil {
			t.Fatalf("transition placed: %v", err)
		}
		confirmedRes, err := m7TransitionApply(t, app, orderID, orders.StatusConfirmed, nil, nil)
		if err != nil {
			t.Fatalf("transition confirmed: %v", err)
		}
		placedAt := placedRes.Order.PlacedAt.Time.UTC()
		eta := placedRes.Order.EstimatedDeliveryAt.Time.UTC()
		confirmedAt := confirmedRes.Order.ConfirmedAt.Time.UTC()
		payment := m7PaymentRows(t, app, orderID)[0]
		m7SetPaymentStatus(t, app, payment.ID, "captured")
		beforeCounts := m7CountRows(t, app)

		w := m7CancelRequest(t, app, token, order.ID, nil)
		cancelled := m7CancelOK(t, "confirmed cancel", w)
		m6AssertString(t, "response.status", cancelled.Status, "cancelled")
		m6AssertString(t, "response.paymentStatus", cancelled.PaymentStatus, "refunded")
		m6AssertStringPtr(t, "response.placedAt", cancelled.PlacedAt, m6StringPtr(placedAt.Format(time.RFC3339)))
		m6AssertStringPtr(t, "response.confirmedAt", cancelled.ConfirmedAt, m6StringPtr(confirmedAt.Format(time.RFC3339)))
		m6AssertStringPtr(t, "response.estimatedDeliveryAt", cancelled.EstimatedDeliveryAt, m6StringPtr(eta.Format(time.RFC3339)))
		m6AssertStringPtr(t, "response.cancellationReason", cancelled.CancellationReason, nil)
		m7AssertSteps(t, "response.trackingSteps", cancelled.TrackingSteps, []m7StepWant{
			{Key: "order_placed", Label: "Order Placed", State: "done", CompletedAt: m6StringPtr(placedAt.Format(time.RFC3339))},
			{Key: "preparing", Label: "Preparing", State: "pending"},
			{Key: "on_the_way", Label: "On the Way", State: "pending"},
			{Key: "delivered", Label: "Delivered", State: "pending"},
		})

		rows := m7HistoryRowList(t, app, orderID)
		if len(rows) != 4 {
			t.Fatalf("history rows = %d, want 4", len(rows))
		}
		cancelRow := m7HistoryForStatus(t, "confirmed cancel history", rows, "cancelled")
		if !cancelRow.FromStatus.Valid || cancelRow.FromStatus.String != "confirmed" {
			t.Errorf("cancel history from_status = %+v, want confirmed", cancelRow.FromStatus)
		}
		if cancelRow.Note.Valid {
			t.Errorf("cancel history note = %+v, want null", cancelRow.Note)
		}
		if !cancelRow.ChangedByUserID.Valid || cancelRow.ChangedByUserID.UUID != userID {
			t.Errorf("cancel history changed_by = %+v, want %s", cancelRow.ChangedByUserID, userID)
		}

		refunds := m7RefundRows(t, app, orderID)
		if len(refunds) != 1 {
			t.Fatalf("refunds = %d, want 1", len(refunds))
		}
		refund := refunds[0]
		m6AssertInt64(t, "refund amount", refund.AmountPaise, payment.AmountPaise)
		m6AssertString(t, "refund status", refund.Status, "processed")
		if refund.Reason.Valid {
			t.Errorf("refund reason = %+v, want null", refund.Reason)
		}
		if !refund.ProviderRefundID.Valid || !strings.HasPrefix(refund.ProviderRefundID.String, "mock_refund_") {
			t.Errorf("refund providerRefundId = %+v, want mock_refund_<uuid>", refund.ProviderRefundID)
		}
		row := m7OrderByID(t, app, orderID)
		m6AssertString(t, "db.status", row.Status, "cancelled")
		m6AssertString(t, "db.paymentStatus", row.PaymentStatus, "refunded")
		if row.CancellationReason.Valid {
			t.Errorf("db.cancellationReason = %+v, want null", row.CancellationReason)
		}
		if !row.ConfirmedAt.Valid || !row.ConfirmedAt.Time.Equal(confirmedAt) {
			t.Errorf("db.confirmedAt = %+v, want %s", row.ConfirmedAt, confirmedAt)
		}
		m7AssertCountDelta(t, "confirmed cancel rows", beforeCounts, m7CountRows(t, app), m7RowCounts{OrderHistory: 1, Refunds: 1})
	})

	t.Run("cancel is rejected after preparation starts and for terminal orders", func(t *testing.T) {
		for _, target := range []orders.OrderStatus{
			orders.StatusPreparing,
			orders.StatusOutForDelivery,
			orders.StatusDelivered,
			orders.StatusCancelled,
		} {
			t.Run(string(target), func(t *testing.T) {
				order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
				orderID := uuid.MustParse(order.ID)
				m7AdvanceOrder(t, app, orderID, target)
				beforeCounts := m7CountRows(t, app)

				w := m7CancelRequest(t, app, token, order.ID, map[string]any{"reason": "too late"})
				m7ExpectError(t, string(target)+" cancel", w, http.StatusUnprocessableEntity, response.CodeInvalidState, "order cannot be cancelled in its current state")
				m7AssertCountsEqual(t, string(target)+" cancel rows", m7CountRows(t, app), beforeCounts)
				row := m7OrderByID(t, app, orderID)
				m6AssertString(t, "db.status", row.Status, string(target))
				if row.CancellationReason.Valid {
					t.Errorf("db.cancellationReason = %+v, want null after rejected cancel", row.CancellationReason)
				}
				if n := len(m7RefundRows(t, app, orderID)); n != 0 {
					t.Errorf("refunds after rejected cancel = %d, want 0", n)
				}
			})
		}
	})

	t.Run("non-owner admin unknown and malformed cancel refs return 404 without writes", func(t *testing.T) {
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		orderID := uuid.MustParse(order.ID)
		beforeCounts := m7CountRows(t, app)
		cases := []struct {
			name  string
			token string
			ref   string
		}{
			{"other customer by id", otherToken, order.ID},
			{"other customer by number", otherToken, order.OrderNumber},
			{"admin non-owner by id", adminToken, order.ID},
			{"admin non-owner by number", adminToken, order.OrderNumber},
			{"owner unknown uuid", token, newUUID(t).String()},
			{"owner unknown number", token, "PZ20990101-001"},
			{"owner malformed ref", token, "not-a-ref"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := m7CancelRequest(t, app, tc.token, tc.ref, map[string]any{"reason": "not allowed"})
				m7ExpectError(t, tc.name, w, http.StatusNotFound, response.CodeNotFound, "order not found")
				m7AssertCountsEqual(t, tc.name+" rows", m7CountRows(t, app), beforeCounts)
			})
		}
		row := m7OrderByID(t, app, orderID)
		m6AssertString(t, "order still pending", row.Status, "pending_payment")
		if row.CancellationReason.Valid {
			t.Errorf("cancellation reason written by rejected cancel: %+v", row.CancellationReason)
		}
	})

	t.Run("admin can cancel own order", func(t *testing.T) {
		order := m7CreateOrder(t, app, adminToken, m7BaseCheckoutBody())
		w := m7CancelRequest(t, app, adminToken, order.ID, nil)
		cancelled := m7CancelOK(t, "admin own cancel", w)
		m6AssertString(t, "status", cancelled.Status, "cancelled")
		m6AssertString(t, "paymentStatus", cancelled.PaymentStatus, "pending")
	})

	t.Run("reason normalization", func(t *testing.T) {
		reason500 := strings.Repeat("é", 500)
		cases := []struct {
			name string
			body any
			want *string
		}{
			{"no body", nil, nil},
			{"empty raw body", "", nil},
			{"whitespace raw body", "  \n\t ", nil},
			{"empty object", "{}", nil},
			{"null reason", `{"reason":null}`, nil},
			{"blank reason", `{"reason":"   "}`, nil},
			{"trimmed reason", map[string]any{"reason": "  Changed mind  "}, m6StringPtr("Changed mind")},
			{"500 unicode runes with surrounding spaces", map[string]any{"reason": "  " + reason500 + "  "}, &reason500},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
				orderID := uuid.MustParse(order.ID)
				w := m7CancelRequest(t, app, token, order.ID, tc.body)
				cancelled := m7CancelOK(t, tc.name, w)
				m6AssertStringPtr(t, "response.cancellationReason", cancelled.CancellationReason, tc.want)

				row := m7OrderByID(t, app, orderID)
				if tc.want == nil {
					if row.CancellationReason.Valid {
						t.Errorf("db.cancellationReason = %+v, want null", row.CancellationReason)
					}
				} else if !row.CancellationReason.Valid || row.CancellationReason.String != *tc.want {
					t.Errorf("db.cancellationReason = %+v, want %q", row.CancellationReason, *tc.want)
				}
				rows := m7HistoryRowList(t, app, orderID)
				cancelRow := m7HistoryForStatus(t, tc.name+" history", rows, "cancelled")
				if tc.want == nil {
					if cancelRow.Note.Valid {
						t.Errorf("cancel history note = %+v, want null", cancelRow.Note)
					}
				} else if !cancelRow.Note.Valid || cancelRow.Note.String != *tc.want {
					t.Errorf("cancel history note = %+v, want %q", cancelRow.Note, *tc.want)
				}
			})
		}
	})

	t.Run("reason over 500 runes and malformed cancel bodies are 400 without writes", func(t *testing.T) {
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		orderID := uuid.MustParse(order.ID)
		beforeCounts := m7CountRows(t, app)

		for _, reason := range []string{strings.Repeat("a", 501), strings.Repeat("é", 501)} {
			w := m7CancelRequest(t, app, token, order.ID, map[string]any{"reason": reason})
			m7ExpectValidationError(t, "reason over 500 runes", w, "reason|must be at most 500 characters")
			m7AssertCountsEqual(t, "reason over 500 rows", m7CountRows(t, app), beforeCounts)
		}

		malformed := []struct {
			name string
			body any
		}{
			{"truncated object", "{"},
			{"array body", "[]"},
			{"null body", "null"},
			{"string body", `"reason"`},
			{"number reason", `{"reason":123}`},
			{"array reason", `{"reason":[]}`},
			{"unknown field", `{"reason":"ok","extra":true}`},
			{"trailing value", `{"reason":"ok"} {"reason":"again"}`},
			{"truncated reason", `{"reason":"ok"`},
		}
		for _, tc := range malformed {
			t.Run("body/"+tc.name, func(t *testing.T) {
				w := m7CancelRequest(t, app, token, order.ID, tc.body)
				m7ExpectInvalidBody(t, tc.name, w)
				m7AssertCountsEqual(t, tc.name+" rows", m7CountRows(t, app), beforeCounts)
			})
		}
		row := m7OrderByID(t, app, orderID)
		m6AssertString(t, "order unchanged", row.Status, "pending_payment")
		if row.CancellationReason.Valid {
			t.Errorf("cancellation_reason = %+v, want null", row.CancellationReason)
		}
		if n := len(m7HistoryRowList(t, app, orderID)); n != 1 {
			t.Errorf("history rows = %d, want 1", n)
		}
		if n := len(m7RefundRows(t, app, orderID)); n != 0 {
			t.Errorf("refund rows = %d, want 0", n)
		}
	})
}

// --- Shared TransitionOrder + events ---------------------------------------

func TestM7SharedTransitionOrder(t *testing.T) {
	app := m7NewApp(t)
	userID, token := m7NewUser(t, app, "m7-transition-user@example.com")
	order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	orderID := uuid.MustParse(order.ID)

	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "initial status", row.Status, "pending_payment")
	m6AssertString(t, "initial paymentStatus", row.PaymentStatus, "pending")
	if row.PlacedAt.Valid || row.ConfirmedAt.Valid || row.EstimatedDeliveryAt.Valid || row.DeliveredAt.Valid || row.CancelledAt.Valid {
		t.Errorf("initial order timestamps should be null: placed=%+v confirmed=%+v eta=%+v delivered=%+v cancelled=%+v",
			row.PlacedAt, row.ConfirmedAt, row.EstimatedDeliveryAt, row.DeliveredAt, row.CancelledAt)
	}
	initialCounts := m7CountRows(t, app)

	// Invalid transitions from pending_payment fail the shared state machine
	// without writing and return InvalidTransitionError.
	for _, to := range []orders.OrderStatus{
		orders.StatusConfirmed,
		orders.StatusPreparing,
		orders.StatusOutForDelivery,
		orders.StatusDelivered,
		orders.StatusPendingPayment,
		orders.OrderStatus("shipped"),
	} {
		t.Run("invalid pending to "+string(to), func(t *testing.T) {
			_, err := m7TransitionDryRun(t, app, orderID, to, nil, nil)
			var invalid *orders.InvalidTransitionError
			if !errors.As(err, &invalid) {
				t.Fatalf("TransitionOrder error = %T (%v), want *orders.InvalidTransitionError", err, err)
			}
			if invalid.From != orders.StatusPendingPayment || invalid.To != to {
				t.Errorf("InvalidTransitionError = %+v, want from pending_payment to %s", invalid, to)
			}
			wantMsg := fmt.Sprintf("orders: invalid transition from pending_payment to %s", to)
			m6AssertString(t, "InvalidTransitionError.Error", invalid.Error(), wantMsg)
			m7AssertCountsEqual(t, "invalid transition rows", m7CountRows(t, app), initialCounts)
		})
	}

	t.Run("unknown order returns pgx.ErrNoRows", func(t *testing.T) {
		_, err := m7TransitionDryRun(t, app, newUUID(t), orders.StatusPlaced, nil, nil)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("TransitionOrder unknown order error = %T (%v), want pgx.ErrNoRows", err, err)
		}
		m7AssertCountsEqual(t, "unknown order rows", m7CountRows(t, app), initialCounts)
	})

	// pending_payment -> placed sets placed_at, ETA once (placed_at + 45m),
	// paid payment_status, history and event.
	notePlaced := "payment verified"
	beforePlaced := time.Now().UTC()
	placed, err := m7TransitionApply(t, app, orderID, orders.StatusPlaced, &userID, &notePlaced)
	afterPlaced := time.Now().UTC()
	if err != nil {
		t.Fatalf("transition pending_payment->placed: %v", err)
	}
	if placed.Order.ID != orderID || placed.Order.Status != "placed" {
		t.Fatalf("placed result = id %s status %s", placed.Order.ID, placed.Order.Status)
	}
	m6AssertString(t, "placed.paymentStatus", placed.Order.PaymentStatus, "paid")
	if !placed.Order.PlacedAt.Valid || !placed.Order.EstimatedDeliveryAt.Valid {
		t.Fatalf("placed timestamps = placed %+v eta %+v, want both valid", placed.Order.PlacedAt, placed.Order.EstimatedDeliveryAt)
	}
	if placed.Order.ConfirmedAt.Valid || placed.Order.DeliveredAt.Valid || placed.Order.CancelledAt.Valid {
		t.Errorf("placed unexpected timestamps: confirmed=%+v delivered=%+v cancelled=%+v",
			placed.Order.ConfirmedAt, placed.Order.DeliveredAt, placed.Order.CancelledAt)
	}
	placedAt := placed.Order.PlacedAt.Time.UTC()
	eta := placed.Order.EstimatedDeliveryAt.Time.UTC()
	if got := eta.Sub(placedAt); got != 45*time.Minute {
		t.Errorf("ETA - placedAt = %s, want 45m", got)
	}
	if placedAt.Before(beforePlaced.Add(-time.Second)) || placedAt.After(afterPlaced.Add(time.Second)) {
		t.Errorf("placedAt = %s, want within [%s, %s]", placedAt, beforePlaced, afterPlaced)
	}
	m7AssertOrderEvent(t, "placed event", placed.Event, orders.EventOrderStatusChanged, orderID, order.OrderNumber,
		userID, orders.StatusPendingPayment, orders.StatusPlaced, &userID, &notePlaced, beforePlaced, afterPlaced)

	history := m7HistoryRowList(t, app, orderID)
	if len(history) != 2 {
		t.Fatalf("history after placed = %d, want 2", len(history))
	}
	placedHistory := m7HistoryForStatus(t, "placed history", history, "placed")
	if !placedHistory.FromStatus.Valid || placedHistory.FromStatus.String != "pending_payment" {
		t.Errorf("placed history from_status = %+v, want pending_payment", placedHistory.FromStatus)
	}
	if !placedHistory.Note.Valid || placedHistory.Note.String != notePlaced {
		t.Errorf("placed history note = %+v, want %q", placedHistory.Note, notePlaced)
	}
	if !placedHistory.ChangedByUserID.Valid || placedHistory.ChangedByUserID.UUID != userID {
		t.Errorf("placed history changed_by = %+v, want %s", placedHistory.ChangedByUserID, userID)
	}
	m7AssertCountDelta(t, "placed rows", initialCounts, m7CountRows(t, app), m7RowCounts{OrderHistory: 1})

	// Changing the restaurant ETA after placement must never recalculate the
	// stored ETA on later transitions.
	m7Exec(t, app, `UPDATE restaurants SET estimated_delivery_minutes = 90`)

	notePrep := "kitchen started"
	steps := []struct {
		to    orders.OrderStatus
		actor *uuid.UUID
		note  *string
	}{
		{orders.StatusConfirmed, &userID, nil},
		{orders.StatusPreparing, nil, &notePrep},
		{orders.StatusOutForDelivery, &userID, nil},
		{orders.StatusDelivered, nil, nil},
	}
	prev := orders.StatusPlaced
	var confirmedAt time.Time
	for i, step := range steps {
		label := "step " + string(step.to)
		before := time.Now().UTC()
		res, err := m7TransitionApply(t, app, orderID, step.to, step.actor, step.note)
		after := time.Now().UTC()
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if res.Order.ID != orderID || res.Order.Status != string(step.to) {
			t.Fatalf("%s: result = id %s status %s", label, res.Order.ID, res.Order.Status)
		}
		m6AssertString(t, label+".paymentStatus", res.Order.PaymentStatus, "paid")
		if !res.Order.PlacedAt.Valid || !res.Order.PlacedAt.Time.Equal(placedAt) {
			t.Errorf("%s: placedAt = %+v, want unchanged %s", label, res.Order.PlacedAt, placedAt)
		}
		if !res.Order.EstimatedDeliveryAt.Valid || !res.Order.EstimatedDeliveryAt.Time.Equal(eta) {
			t.Errorf("%s: estimatedDeliveryAt = %+v, want unchanged %s", label, res.Order.EstimatedDeliveryAt, eta)
		}
		if res.Order.CancelledAt.Valid {
			t.Errorf("%s: cancelledAt = %+v, want invalid", label, res.Order.CancelledAt)
		}
		switch step.to {
		case orders.StatusConfirmed:
			if !res.Order.ConfirmedAt.Valid {
				t.Fatalf("%s: confirmedAt invalid, want timestamp", label)
			}
			confirmedAt = res.Order.ConfirmedAt.Time.UTC()
			if confirmedAt.Before(before.Add(-time.Second)) || confirmedAt.After(after.Add(time.Second)) {
				t.Errorf("%s: confirmedAt = %s, want within [%s, %s]", label, confirmedAt, before, after)
			}
		default:
			if !res.Order.ConfirmedAt.Valid || !res.Order.ConfirmedAt.Time.Equal(confirmedAt) {
				t.Errorf("%s: confirmedAt = %+v, want unchanged %s", label, res.Order.ConfirmedAt, confirmedAt)
			}
		}
		switch step.to {
		case orders.StatusDelivered:
			if !res.Order.DeliveredAt.Valid {
				t.Errorf("%s: deliveredAt invalid, want timestamp", label)
			} else if res.Order.DeliveredAt.Time.Before(before.Add(-time.Second)) || res.Order.DeliveredAt.Time.After(after.Add(time.Second)) {
				t.Errorf("%s: deliveredAt = %s, want within [%s, %s]", label, res.Order.DeliveredAt.Time, before, after)
			}
		default:
			if res.Order.DeliveredAt.Valid {
				t.Errorf("%s: deliveredAt = %+v, want invalid", label, res.Order.DeliveredAt)
			}
		}

		m7AssertOrderEvent(t, label+" event", res.Event, orders.EventOrderStatusChanged, orderID, order.OrderNumber,
			userID, prev, step.to, step.actor, step.note, before, after)

		history = m7HistoryRowList(t, app, orderID)
		if wantLen := 3 + i; len(history) != wantLen {
			t.Fatalf("%s: history rows = %d, want %d", label, len(history), wantLen)
		}
		h := m7HistoryForStatus(t, label+" history", history, string(step.to))
		if !h.FromStatus.Valid || h.FromStatus.String != string(prev) {
			t.Errorf("%s: history from_status = %+v, want %s", label, h.FromStatus, prev)
		}
		switch {
		case step.note == nil && !h.Note.Valid:
		case step.note == nil:
			t.Errorf("%s: history note = %+v, want null", label, h.Note)
		case !h.Note.Valid:
			t.Errorf("%s: history note invalid, want %q", label, *step.note)
		case h.Note.String != *step.note:
			t.Errorf("%s: history note = %q, want %q", label, h.Note.String, *step.note)
		}
		switch {
		case step.actor == nil && !h.ChangedByUserID.Valid:
		case step.actor == nil:
			t.Errorf("%s: history changed_by = %+v, want null", label, h.ChangedByUserID)
		case !h.ChangedByUserID.Valid:
			t.Errorf("%s: history changed_by invalid, want %s", label, *step.actor)
		case h.ChangedByUserID.UUID != *step.actor:
			t.Errorf("%s: history changed_by = %s, want %s", label, h.ChangedByUserID.UUID, *step.actor)
		}
		if !h.CreatedAt.Valid {
			t.Errorf("%s: history created_at invalid", label)
		}
		prev = step.to
	}

	// Delivered is terminal: every transition out fails without writes.
	deliveredCounts := m7CountRows(t, app)
	deliveredRow := m7OrderByID(t, app, orderID)
	for _, to := range []orders.OrderStatus{
		orders.StatusPendingPayment,
		orders.StatusPlaced,
		orders.StatusConfirmed,
		orders.StatusPreparing,
		orders.StatusOutForDelivery,
		orders.StatusDelivered,
		orders.StatusCancelled,
	} {
		t.Run("invalid delivered to "+string(to), func(t *testing.T) {
			_, err := m7TransitionDryRun(t, app, orderID, to, nil, nil)
			var invalid *orders.InvalidTransitionError
			if !errors.As(err, &invalid) {
				t.Fatalf("TransitionOrder error = %T (%v), want *orders.InvalidTransitionError", err, err)
			}
			if invalid.From != orders.StatusDelivered || invalid.To != to {
				t.Errorf("InvalidTransitionError = %+v, want from delivered to %s", invalid, to)
			}
			m7AssertCountsEqual(t, "invalid delivered rows", m7CountRows(t, app), deliveredCounts)
		})
	}
	unchanged := m7OrderByID(t, app, orderID)
	m6AssertString(t, "delivered status preserved", unchanged.Status, "delivered")
	if !unchanged.DeliveredAt.Valid || !unchanged.DeliveredAt.Time.Equal(deliveredRow.DeliveredAt.Time) {
		t.Errorf("deliveredAt changed by failed transitions: got %+v, want %+v", unchanged.DeliveredAt, deliveredRow.DeliveredAt)
	}
}

func TestM7OrderCancelEvents(t *testing.T) {
	app := m7NewApp(t)
	userID, token := m7NewUser(t, app, "m7-event-owner@example.com")
	otherID, _ := m7NewUser(t, app, "m7-event-other@example.com")
	sink := &m7EventSink{}
	svc := m7DirectOrdersService(t, app, orders.WithEventSink(sink))
	ctx := context.Background()

	order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	orderID := uuid.MustParse(order.ID)
	rawReason := "  no longer needed  "
	wantNote := "no longer needed"

	before := time.Now().UTC()
	got, err := svc.Cancel(ctx, userID, order.ID, &rawReason)
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("direct cancel pending_payment: %v", err)
	}
	m6AssertString(t, "direct cancel status", got.Status, "cancelled")
	m6AssertString(t, "direct cancel paymentStatus", got.PaymentStatus, "pending")
	m6AssertStringPtr(t, "direct cancel reason", got.CancellationReason, &wantNote)
	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("events after successful cancel = %d, want 1", len(events))
	}
	m7AssertOrderEvent(t, "successful cancel event", events[0], orders.EventOrderStatusChanged, orderID, order.OrderNumber,
		userID, orders.StatusPendingPayment, orders.StatusCancelled, &userID, &wantNote, before, after)

	// Failed cancels emit no events and write nothing.
	failures := []struct {
		label   string
		userID  uuid.UUID
		ref     string
		status  int
		code    string
		message string
	}{
		{"duplicate cancel", userID, order.ID, http.StatusUnprocessableEntity, response.CodeInvalidState, "order cannot be cancelled in its current state"},
		{"foreign owner", otherID, order.ID, http.StatusNotFound, response.CodeNotFound, "order not found"},
	}
	for _, tc := range failures {
		t.Run(tc.label, func(t *testing.T) {
			beforeCounts := m7CountRows(t, app)
			_, err := svc.Cancel(ctx, tc.userID, tc.ref, &rawReason)
			_ = m7ExpectHTTPError(t, tc.label, err, tc.status, tc.code, tc.message)
			if got := len(sink.Events()); got != 1 {
				t.Errorf("%s: events = %d, want still 1", tc.label, got)
			}
			m7AssertCountsEqual(t, tc.label+" rows", m7CountRows(t, app), beforeCounts)
		})
	}

	// Invalid state (preparing) also emits no event.
	prepOrder := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	prepID := uuid.MustParse(prepOrder.ID)
	m7AdvanceOrder(t, app, prepID, orders.StatusPreparing)
	beforePrepCounts := m7CountRows(t, app)
	_, err = svc.Cancel(ctx, userID, prepOrder.ID, &rawReason)
	_ = m7ExpectHTTPError(t, "preparing cancel", err, http.StatusUnprocessableEntity, response.CodeInvalidState, "order cannot be cancelled in its current state")
	if got := len(sink.Events()); got != 1 {
		t.Errorf("preparing cancel: events = %d, want still 1", got)
	}
	m7AssertCountsEqual(t, "preparing cancel rows", m7CountRows(t, app), beforePrepCounts)

	// Paid cancel emits exactly one event after the refund commits.
	paidOrder := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	paidID := uuid.MustParse(paidOrder.ID)
	if _, err := m7TransitionApply(t, app, paidID, orders.StatusPlaced, nil, nil); err != nil {
		t.Fatalf("transition paid order to placed: %v", err)
	}
	payment := m7PaymentRows(t, app, paidID)[0]
	m7SetPaymentStatus(t, app, payment.ID, "captured")
	before = time.Now().UTC()
	paidGot, err := svc.Cancel(ctx, userID, paidOrder.ID, &rawReason)
	after = time.Now().UTC()
	if err != nil {
		t.Fatalf("direct cancel paid placed: %v", err)
	}
	m6AssertString(t, "paid cancel status", paidGot.Status, "cancelled")
	m6AssertString(t, "paid cancel paymentStatus", paidGot.PaymentStatus, "refunded")
	events = sink.Events()
	if len(events) != 2 {
		t.Fatalf("events after paid cancel = %d, want 2", len(events))
	}
	m7AssertOrderEvent(t, "paid cancel event", events[1], orders.EventOrderStatusChanged, paidID, paidOrder.OrderNumber,
		userID, orders.StatusPlaced, orders.StatusCancelled, &userID, &wantNote, before, after)
	refunds := m7RefundRows(t, app, paidID)
	if len(refunds) != 1 || refunds[0].Status != "processed" {
		t.Errorf("paid cancel refunds = %+v, want one processed refund", refunds)
	}
	m6AssertString(t, "paid cancel db payment", m7PaymentRows(t, app, paidID)[0].Status, "refunded")
	m6AssertString(t, "paid cancel db order", m7OrderByID(t, app, paidID).PaymentStatus, "refunded")
}

// --- Reorder -----------------------------------------------------------------

func m7ReorderRequest(t *testing.T, app *m3App, token, ref string) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m7OrdersPath+"/"+ref+"/reorder", token, nil)
}

func m7ReorderOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	return m6CartDecodeOK(t, label, w)
}

func TestM7ReorderMergesExistingCartAtCurrentPrices(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-reorder-main@example.com")
	pepsiID := m5ProductID(t, app, "pepsi")
	cheeseID := m5ToppingID(t, app, "cheese")
	pepsiKey := m6CartExpectedKey(pepsiID, "", "")

	order := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 12),
		m6PizzaItem("margherita", "medium", "thick", []string{"cheese"}, 2),
		m6SimpleItem("lemonade", 1),
		m6SimpleItem("pepsi", 3),
	}, m7InlineAddress()))
	if len(order.Items) != 4 {
		t.Fatalf("checkout order items = %d, want 4", len(order.Items))
	}
	m6AssertInt64(t, "old order pizza unit snapshot", order.Items[1].UnitPricePaise, 49900)
	orderID := uuid.MustParse(order.ID)

	// Existing cart: one pepsi line that will merge/cap, plus an unrelated
	// iced-tea line that must be retained unchanged.
	existingCart, _ := m6CartAddOK(t, app, token, map[string]any{"productId": "pepsi", "quantity": 12})
	if len(existingCart.Items) != 1 {
		t.Fatalf("existing cart items = %d, want 1", len(existingCart.Items))
	}
	pepsiCartID := existingCart.Items[0].ID
	cartID := *existingCart.ID
	m6AssertString(t, "existing pepsi key", existingCart.Items[0].CustomizationKey, pepsiKey)
	existingCart, _ = m6CartAddOK(t, app, token, map[string]any{"productId": "iced-tea", "quantity": 1})
	icedTeaCartItem := m6CartItemBySlug(t, "existing iced-tea", existingCart, "iced-tea")
	icedTeaCartID := icedTeaCartItem.ID

	// Advance to delivered to prove reorder is allowed for terminal statuses.
	m7AdvanceOrder(t, app, orderID, orders.StatusDelivered)

	// Change current catalog prices; reorder must price from the live snapshot.
	m7Exec(t, app, `UPDATE products SET base_price_paise = 6500 WHERE slug = 'pepsi'`)
	m7Exec(t, app, `UPDATE products SET base_price_paise = 7000 WHERE slug = 'lemonade'`)
	m7Exec(t, app, `UPDATE products SET base_price_paise = 31000 WHERE slug = 'margherita'`)
	m7Exec(t, app, `UPDATE sizes SET price_delta_paise = 2000 WHERE slug = 'medium'`)
	m7Exec(t, app, `UPDATE crusts SET price_delta_paise = 1500 WHERE slug = 'thick'`)
	m7Exec(t, app, `UPDATE toppings SET price_paise = 6000 WHERE slug = 'cheese'`)

	beforeCounts := m7CountRows(t, app)
	w := m7ReorderRequest(t, app, token, order.OrderNumber)
	cart, raw := m7ReorderOK(t, "reorder delivered by number", w)
	_ = cartID
	if len(cart.Items) != 4 {
		t.Fatalf("reordered cart items = %d, want 4 (existing 2 + new 2)", len(cart.Items))
	}
	if len(cart.Warnings) != 0 {
		t.Errorf("reordered cart warnings = %+v, want none", cart.Warnings)
	}
	m6AssertRawJSON(t, "raw warnings", raw["warnings"], "[]")

	pepsi := m6CartItemBySlug(t, "reordered pepsi", cart, "pepsi")
	m6AssertString(t, "pepsi id preserved/merged", pepsi.ID, pepsiCartID)
	m6AssertString(t, "pepsi customizationKey", pepsi.CustomizationKey, pepsiKey)
	m6AssertInt(t, "pepsi quantity capped", pepsi.Quantity, 20)
	m6AssertInt64(t, "pepsi current unit", pepsi.UnitPricePaise, 6500)
	m6AssertInt64(t, "pepsi line total", pepsi.LineTotalPaise, 130000)
	m6AssertBool(t, "pepsi available", pepsi.IsAvailable, true)
	m6AssertStringPtr(t, "pepsi size", pepsi.Size, nil)
	m6AssertStringPtr(t, "pepsi crust", pepsi.Crust, nil)
	if len(pepsi.Toppings) != 0 {
		t.Errorf("pepsi toppings = %+v, want none", pepsi.Toppings)
	}

	icedTea := m6CartItemBySlug(t, "retained iced-tea", cart, "iced-tea")
	m6AssertString(t, "iced-tea id retained", icedTea.ID, icedTeaCartID)
	m6AssertInt(t, "iced-tea quantity", icedTea.Quantity, 1)
	m6AssertInt64(t, "iced-tea current unit", icedTea.UnitPricePaise, 9000)
	m6AssertInt64(t, "iced-tea line total", icedTea.LineTotalPaise, 9000)

	pizza := m6CartItemBySlug(t, "reordered margherita", cart, "margherita")
	m6AssertStringPtr(t, "pizza size", pizza.Size, m6StringPtr("medium"))
	m6AssertStringPtr(t, "pizza crust", pizza.Crust, m6StringPtr("thick"))
	m6AssertInt(t, "pizza quantity", pizza.Quantity, 2)
	m6AssertInt64(t, "pizza current unit", pizza.UnitPricePaise, 40500)
	m6AssertInt64(t, "pizza line total", pizza.LineTotalPaise, 81000)
	m6AssertBool(t, "pizza available", pizza.IsAvailable, true)
	if len(pizza.Toppings) != 1 {
		t.Fatalf("pizza toppings = %+v, want 1 cheese", pizza.Toppings)
	}
	topping := pizza.Toppings[0]
	m6AssertStringPtr(t, "pizza topping id", topping.ID, m6StringPtr(cheeseID.String()))
	m6AssertStringPtr(t, "pizza topping slug", topping.Slug, m6StringPtr("cheese"))
	m6AssertString(t, "pizza topping name", topping.Name, "Cheese")
	m6AssertInt64(t, "pizza topping current price", topping.PricePaise, 6000)
	m6AssertBoolPtr(t, "pizza topping isVeg", topping.IsVeg, m6BoolPtr(true))

	lemonade := m6CartItemBySlug(t, "reordered lemonade", cart, "lemonade")
	m6AssertInt(t, "lemonade quantity", lemonade.Quantity, 1)
	m6AssertInt64(t, "lemonade current unit", lemonade.UnitPricePaise, 7000)
	m6AssertInt64(t, "lemonade line total", lemonade.LineTotalPaise, 7000)
	m6AssertStringPtr(t, "lemonade size", lemonade.Size, nil)
	m6AssertStringPtr(t, "lemonade crust", lemonade.Crust, nil)

	m6CartAssertTotals(t, "reordered cart totals", cart, m6CartSeedTotals(24, 227000, 0, 227000, 0))
	m6CartAssertUpdatedAtFresh(t, "reordered cart.updatedAt", cart.UpdatedAt)

	// Persisted state matches the response.
	quantity, unit, key, _ := m6CartDBItemState(t, app, pepsiCartID)
	if quantity != 20 || unit != 6500 || key != pepsiKey {
		t.Errorf("persisted pepsi = qty %d unit %d key %q, want qty 20 unit 6500 key %q", quantity, unit, key, pepsiKey)
	}
	m6CartAssertPersistedToppings(t, "persisted pepsi has no toppings", app, pepsiCartID)
	m6CartAssertPersistedToppings(t, "persisted pizza toppings", app, pizza.ID, cheeseID)
	quantity, unit, key, _ = m6CartDBItemState(t, app, icedTeaCartID)
	if quantity != 1 || unit != 9000 || key != m6CartExpectedKey(m5ProductID(t, app, "iced-tea"), "", "") {
		t.Errorf("persisted iced-tea = qty %d unit %d key %q", quantity, unit, key)
	}
	m7AssertCountDelta(t, "reorder rows", beforeCounts, m7CountRows(t, app), m7RowCounts{CartItems: 2, CartItemToppings: 1})
	orderRow := m7OrderByID(t, app, orderID)
	m6AssertString(t, "reorder leaves order status", orderRow.Status, "delivered")
	if n := len(m7OrderItemsRows(t, app, orderID)); n != 4 {
		t.Errorf("order_items after reorder = %d, want 4", n)
	}
}

func TestM7ReorderWorksAnyStatus(t *testing.T) {
	app := m7NewApp(t)
	statuses := []orders.OrderStatus{
		orders.StatusPendingPayment,
		orders.StatusPlaced,
		orders.StatusConfirmed,
		orders.StatusPreparing,
		orders.StatusOutForDelivery,
		orders.StatusDelivered,
		orders.StatusCancelled,
	}
	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			_, token := m7NewUser(t, app, "m7-reorder-status-"+string(status)+"@example.com")
			order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
			m7AdvanceOrder(t, app, uuid.MustParse(order.ID), status)

			w := m7ReorderRequest(t, app, token, order.ID)
			cart, raw := m7ReorderOK(t, "reorder from "+string(status), w)
			if len(cart.Items) != 1 || len(cart.Warnings) != 0 {
				t.Fatalf("reordered cart = %d items / %d warnings, want 1/0", len(cart.Items), len(cart.Warnings))
			}
			m6AssertRawJSON(t, "raw warnings", raw["warnings"], "[]")
			item := cart.Items[0]
			m6AssertString(t, "item.productSlug", item.ProductSlug, "pepsi")
			m6AssertInt(t, "item.quantity", item.Quantity, 1)
			m6AssertInt64(t, "item.unitPricePaise", item.UnitPricePaise, 6000)
			m6AssertInt64(t, "item.lineTotalPaise", item.LineTotalPaise, 6000)
			m6AssertBool(t, "item.isAvailable", item.IsAvailable, true)
			m6AssertInt(t, "cart.itemCount", cart.ItemCount, 1)
			m6AssertInt64(t, "cart.subtotalPaise", cart.SubtotalPaise, 6000)
			m6AssertInt64(t, "cart.deliveryFeePaise", cart.DeliveryFeePaise, 4900)
			m6AssertInt64(t, "cart.totalPaise", cart.TotalPaise, 10900)
		})
	}
}

func TestM7ReorderPartialUnavailableWarnings(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-reorder-partial@example.com")
	cheeseID := m5ToppingID(t, app, "cheese")

	order := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 1),                                             // 0 available
		m6SimpleItem("lemonade", 2),                                          // 1 unavailable product
		m6SimpleItem("iced-tea", 1),                                          // 2 soft-deleted product
		m6SimpleItem("chocolate-sundae", 1),                                  // 3 hard-deleted missing product
		m6PizzaItem("margherita", "small", "thick", nil, 1),                  // 4 deleted size ref
		m6PizzaItem("margherita", "medium", "thin", nil, 1),                  // 5 inactive crust
		m6PizzaItem("margherita", "large", "thick", []string{"jalapeno"}, 1), // 6 unavailable topping
		m6PizzaItem("margherita", "large", "thick", []string{"chicken"}, 1),  // 7 deleted topping ref
		m6PizzaItem("margherita", "medium", "thick", []string{"cheese"}, 1),  // 8 available
	}, m7InlineAddress()))
	if len(order.Items) != 9 {
		t.Fatalf("checkout order items = %d, want 9", len(order.Items))
	}

	m7Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'lemonade'`)
	m7Exec(t, app, `UPDATE products SET deleted_at = now() WHERE slug = 'iced-tea'`)
	m7Exec(t, app, `DELETE FROM products WHERE slug = 'chocolate-sundae'`)
	m7Exec(t, app, `DELETE FROM sizes WHERE slug = 'small'`)
	m7Exec(t, app, `UPDATE crusts SET is_active = false WHERE slug = 'thin'`)
	m7Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'jalapeno'`)
	m7Exec(t, app, `DELETE FROM toppings WHERE slug = 'chicken'`)

	beforeCounts := m7CountRows(t, app)
	w := m7ReorderRequest(t, app, token, order.ID)
	cart, _ := m7ReorderOK(t, "partial reorder", w)

	if len(cart.Items) != 2 {
		t.Fatalf("available items = %d, want 2 (pepsi + margherita)", len(cart.Items))
	}
	if len(cart.Warnings) != 7 {
		t.Fatalf("warnings = %d, want 7: %+v", len(cart.Warnings), cart.Warnings)
	}
	const (
		productMessage = "This product is currently unavailable."
		toppingMessage = "One or more selected toppings are currently unavailable."
		optionMessage  = "One or more selected options are currently unavailable."
	)
	expected := map[string]m6CartWarning{
		order.Items[1].ID: {Code: "PRODUCT_UNAVAILABLE", ItemID: order.Items[1].ID, Message: productMessage},
		order.Items[2].ID: {Code: "PRODUCT_UNAVAILABLE", ItemID: order.Items[2].ID, Message: productMessage},
		order.Items[3].ID: {Code: "PRODUCT_UNAVAILABLE", ItemID: order.Items[3].ID, Message: productMessage},
		order.Items[4].ID: {Code: "OPTION_UNAVAILABLE", ItemID: order.Items[4].ID, Message: optionMessage},
		order.Items[5].ID: {Code: "OPTION_UNAVAILABLE", ItemID: order.Items[5].ID, Message: optionMessage},
		order.Items[6].ID: {Code: "TOPPING_UNAVAILABLE", ItemID: order.Items[6].ID, Message: toppingMessage},
		order.Items[7].ID: {Code: "TOPPING_UNAVAILABLE", ItemID: order.Items[7].ID, Message: toppingMessage},
	}
	seen := make(map[string]bool, len(expected))
	for i, got := range cart.Warnings {
		label := fmt.Sprintf("warning[%d]", i)
		want, ok := expected[got.ItemID]
		if !ok {
			t.Errorf("%s: unexpected warning %+v", label, got)
			continue
		}
		if seen[got.ItemID] {
			t.Errorf("%s: duplicate warning for item %s", label, got.ItemID)
			continue
		}
		seen[got.ItemID] = true
		m6CartAssertWarning(t, label, got, want.Code, want.ItemID, want.Message)
	}
	for itemID := range expected {
		if !seen[itemID] {
			t.Errorf("missing warning for skipped order item %s", itemID)
		}
	}

	pepsi := m6CartItemBySlug(t, "partial pepsi", cart, "pepsi")
	m6AssertInt(t, "pepsi quantity", pepsi.Quantity, 1)
	m6AssertInt64(t, "pepsi unit", pepsi.UnitPricePaise, 6000)
	m6AssertInt64(t, "pepsi line total", pepsi.LineTotalPaise, 6000)

	pizza := m6CartItemBySlug(t, "partial margherita", cart, "margherita")
	m6AssertStringPtr(t, "pizza size", pizza.Size, m6StringPtr("medium"))
	m6AssertStringPtr(t, "pizza crust", pizza.Crust, m6StringPtr("thick"))
	m6AssertInt(t, "pizza quantity", pizza.Quantity, 1)
	m6AssertInt64(t, "pizza unit", pizza.UnitPricePaise, 49900)
	m6AssertInt64(t, "pizza line total", pizza.LineTotalPaise, 49900)
	if len(pizza.Toppings) != 1 {
		t.Fatalf("pizza toppings = %+v, want 1 cheese", pizza.Toppings)
	}
	m6CartAssertPersistedToppings(t, "partial persisted pizza toppings", app, pizza.ID, cheeseID)
	m7AssertCountDelta(t, "partial reorder rows", beforeCounts, m7CountRows(t, app), m7RowCounts{Carts: 1, CartItems: 2, CartItemToppings: 1})
}

func TestM7ReorderAllUnavailableConflict(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-reorder-all-unavailable@example.com")

	existingCart, _ := m6CartAddOK(t, app, token, map[string]any{"productId": "lemonade", "quantity": 1})
	if len(existingCart.Items) != 1 {
		t.Fatalf("existing cart items = %d, want 1", len(existingCart.Items))
	}
	existingID := existingCart.Items[0].ID

	order := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 1),
		m6PizzaItem("margherita", "small", "thin", nil, 1),
	}, m7InlineAddress()))
	m7Exec(t, app, `UPDATE products SET is_available = false WHERE slug IN ('pepsi', 'margherita')`)

	beforeCounts := m7CountRows(t, app)
	w := m7ReorderRequest(t, app, token, order.ID)
	m7ExpectError(t, "all unavailable reorder", w, http.StatusConflict, response.CodeConflict, "no items from this order are currently available")
	m7AssertCountsEqual(t, "all unavailable rows", m7CountRows(t, app), beforeCounts)

	unchanged, _ := m6CartGetOK(t, app, token)
	if len(unchanged.Items) != 1 {
		t.Fatalf("existing cart items after failed reorder = %d, want 1", len(unchanged.Items))
	}
	m6AssertString(t, "existing cart item id", unchanged.Items[0].ID, existingID)
	m6AssertString(t, "existing cart item slug", unchanged.Items[0].ProductSlug, "lemonade")
	m6AssertInt(t, "existing cart item quantity", unchanged.Items[0].Quantity, 1)
}

func TestM7ReorderCartFullConflict(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-reorder-full@example.com")
	pepsiID := m5ProductID(t, app, "pepsi")
	canonicalKey := m6CartExpectedKey(pepsiID, "", "")

	initialCart, _ := m6CartAddOK(t, app, token, map[string]any{"productId": "pepsi", "quantity": 1})
	if len(initialCart.Items) != 1 {
		t.Fatalf("initial cart items = %d, want 1", len(initialCart.Items))
	}
	cartID := *initialCart.ID
	canonicalItem := initialCart.Items[0]
	m6AssertString(t, "canonical pepsi key", canonicalItem.CustomizationKey, canonicalKey)

	// Fill the cart to the 50-line cap with distinct customization keys.
	for i := 0; i < 49; i++ {
		m7Exec(t, app, `
			INSERT INTO cart_items (
				id, cart_id, product_id, size_slug, crust_slug, quantity,
				topping_ids, unit_price_paise, customization_key
			) VALUES ($1, $2, $3, NULL, NULL, 1, '[]'::jsonb, 6000, $4)`,
			newUUID(t), cartID, pepsiID, fmt.Sprintf("filler-key-%02d", i))
	}
	if counts := m7CountRows(t, app); counts.CartItems != 50 {
		t.Fatalf("setup cart items = %d, want 50", counts.CartItems)
	}

	// The pePsi line would merge into the canonical item, but the new
	// margherita line needs a 51st slot: the whole reorder rolls back.
	order := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 2),
		m6PizzaItem("margherita", "medium", "thick", nil, 1),
	}, m7InlineAddress()))
	beforeCounts := m7CountRows(t, app)
	w := m7ReorderRequest(t, app, token, order.ID)
	m7ExpectError(t, "full cart reorder", w, http.StatusConflict, response.CodeConflict, "cart cannot contain more than 50 distinct items")
	m7AssertCountsEqual(t, "full cart conflict rows", m7CountRows(t, app), beforeCounts)
	quantity, unit, key, _ := m6CartDBItemState(t, app, canonicalItem.ID)
	if quantity != 1 || unit != 6000 || key != canonicalKey {
		t.Errorf("canonical pepsi after rollback = qty %d unit %d key %q, want qty 1 unit 6000 key %q", quantity, unit, key, canonicalKey)
	}

	// Merging only into an existing line still succeeds at the 50-line cap.
	mergeOrder := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 2),
	}, m7InlineAddress()))
	beforeMergeCounts := m7CountRows(t, app)
	w = m7ReorderRequest(t, app, token, mergeOrder.ID)
	merged, _ := m7ReorderOK(t, "merge at 50-line cap", w)
	if len(merged.Items) != 50 {
		t.Fatalf("merged cart lines = %d, want 50", len(merged.Items))
	}
	m6AssertInt(t, "merged item count", merged.ItemCount, 52)
	mergedPepsi := m6CartItemByID(t, "merged pepsi at cap", merged, canonicalItem.ID)
	m6AssertInt(t, "merged pepsi quantity", mergedPepsi.Quantity, 3)
	m6AssertInt64(t, "merged pepsi unit", mergedPepsi.UnitPricePaise, 6000)
	m6AssertInt64(t, "merged pepsi line total", mergedPepsi.LineTotalPaise, 18000)
	if len(merged.Warnings) != 0 {
		t.Errorf("merged warnings = %+v, want none", merged.Warnings)
	}
	m7AssertCountsEqual(t, "merge at cap row counts", m7CountRows(t, app), beforeMergeCounts)
	quantity, unit, key, _ = m6CartDBItemState(t, app, canonicalItem.ID)
	if quantity != 3 || unit != 6000 || key != canonicalKey {
		t.Errorf("persisted merged pepsi = qty %d unit %d key %q, want qty 3 unit 6000 key %q", quantity, unit, key, canonicalKey)
	}
}

func TestM7ReorderOwnershipNotFound(t *testing.T) {
	app := m7NewApp(t)
	_, tokenA := m7NewUser(t, app, "m7-reorder-owner@example.com")
	_, tokenB := m7NewUser(t, app, "m7-reorder-other@example.com")
	adminToken := m7AdminToken(t, app)

	order := m7CreateOrder(t, app, tokenA, m7BaseCheckoutBody())
	beforeCounts := m7CountRows(t, app)
	cases := []struct {
		name  string
		token string
		ref   string
	}{
		{"foreign customer by id", tokenB, order.ID},
		{"foreign customer by number", tokenB, order.OrderNumber},
		{"admin non-owner by id", adminToken, order.ID},
		{"admin non-owner by number", adminToken, order.OrderNumber},
		{"owner unknown uuid", tokenA, newUUID(t).String()},
		{"owner unknown number", tokenA, "PZ20990101-001"},
		{"owner malformed ref", tokenA, "not-a-ref"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := m7ReorderRequest(t, app, tc.token, tc.ref)
			m7ExpectError(t, tc.name, w, http.StatusNotFound, response.CodeNotFound, "order not found")
			m7AssertCountsEqual(t, tc.name+" rows", m7CountRows(t, app), beforeCounts)
		})
	}
}
