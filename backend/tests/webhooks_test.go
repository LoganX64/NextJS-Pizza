//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM8WebhookErrorsAndIgnoredEvents(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-webhook-errors@example.com")
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	intent := m8CreateIntentOK(t, app, token, checkout.Order.ID)
	orderID := m8ParseUUID(t, "order id", checkout.Order.ID)

	capturedData := map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_wh_err",
		"amountPaise":       checkout.Order.TotalPaise,
		"currency":          "INR",
	}
	capturedRaw := m8WebhookEvent(t, "evt_err_captured", gateway.EventPaymentCaptured, capturedData)

	// Provider-generic route rejects unknown providers.
	w := m8WebhookDo(t, app, "stripe", capturedRaw, m8SignBody(app, capturedRaw))
	m7ExpectError(t, "webhook unsupported provider", w, http.StatusBadRequest, response.CodeValidationError, "unsupported payment provider")

	// Signature checks.
	w = m8WebhookDo(t, app, "mock", capturedRaw, "")
	m7ExpectError(t, "webhook missing signature", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook signature")
	w = m8WebhookDo(t, app, "mock", capturedRaw, "deadbeef")
	m7ExpectError(t, "webhook short signature", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook signature")
	w = m8WebhookDo(t, app, "mock", capturedRaw, m8SignBody(app, capturedRaw)+"0")
	m7ExpectError(t, "webhook tampered signature", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook signature")
	w = m8WebhookDo(t, app, "mock", capturedRaw, "00"+m8SignBody(app, capturedRaw)[2:])
	m7ExpectError(t, "webhook wrong signature", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook signature")
	// Signature must cover the exact raw body.
	w = m8WebhookDo(t, app, "mock", append(capturedRaw, ' '), m8SignBody(app, capturedRaw))
	m7ExpectError(t, "webhook signature raw body mismatch", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook signature")

	// Malformed payloads signed with the valid secret.
	before := m7CountRows(t, app)
	for _, raw := range [][]byte{
		[]byte(`not json`),
		[]byte(`[]`),
		[]byte(`{"id":"","type":"payment.captured","data":{}}`),
		[]byte(`{"id":"evt_1","type":"","data":{}}`),
		m8WebhookEvent(t, "evt_missing_data", gateway.EventPaymentCaptured, map[string]any{}),
		m8WebhookEvent(t, "evt_missing_payment_id", gateway.EventPaymentCaptured, map[string]any{
			"providerOrderId": intent.ProviderOrderID,
			"amountPaise":     checkout.Order.TotalPaise,
			"currency":        "INR",
		}),
		m8WebhookEvent(t, "evt_zero_amount", gateway.EventPaymentCaptured, map[string]any{
			"providerOrderId":   intent.ProviderOrderID,
			"providerPaymentId": "mock_pay_zero",
			"amountPaise":       0,
			"currency":          "INR",
		}),
		m8WebhookEvent(t, "evt_failed_missing_order", gateway.EventPaymentFailed, map[string]any{}),
		m8WebhookEvent(t, "evt_refund_missing_id", gateway.EventRefundProcessed, map[string]any{}),
	} {
		w = m8SendWebhook(t, app, raw)
		m7ExpectError(t, "webhook invalid payload "+string(raw), w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook payload")
	}
	m7AssertCountsEqual(t, "invalid webhooks wrote nothing", m7CountRows(t, app), before)

	// Unknown event types and unknown provider order IDs are accepted as no-ops.
	unknownType := m8WebhookEvent(t, "evt_unknown_type", "invoice.created", map[string]any{
		"providerOrderId": intent.ProviderOrderID,
	})
	m8ExpectWebhookAck(t, "unknown event type", m8SendWebhook(t, app, unknownType))
	unknownOrder := m8WebhookEvent(t, "evt_unknown_order", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   "mock_order_" + uuid.NewString(),
		"providerPaymentId": "mock_pay_unknown",
		"amountPaise":       checkout.Order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "unknown provider order", m8SendWebhook(t, app, unknownOrder))
	unknownRefund := m8WebhookEvent(t, "evt_unknown_refund", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_" + uuid.NewString(),
		"amountPaise":      100,
		"currency":         "INR",
	})
	m8ExpectWebhookAck(t, "unknown provider refund", m8SendWebhook(t, app, unknownRefund))
	m7AssertCountsEqual(t, "ignored webhooks wrote nothing", m7CountRows(t, app), before)

	// Payment and order remain pending after all rejected/ignored events.
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 || payments[0].Status != "created" {
		t.Errorf("payments after ignored events = %+v, want one created row", payments)
	}
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order status", row.Status, "pending_payment")
	m6AssertString(t, "order payment status", row.PaymentStatus, "pending")
}

func TestM8WebhookPaymentCaptured(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-webhook-captured@example.com")
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order id", order.ID)
	intent := m8CreateIntentOK(t, app, token, order.ID)

	raw := m8WebhookEvent(t, "evt_captured_1", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_webhook_1",
		"amountPaise":       order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "payment.captured", m8SendWebhook(t, app, raw))

	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order status after webhook", row.Status, "placed")
	m6AssertString(t, "order payment status after webhook", row.PaymentStatus, "paid")
	if !row.PlacedAt.Valid || !row.EstimatedDeliveryAt.Valid {
		t.Fatalf("placed order missing placed_at/estimated_delivery_at: %+v", row)
	}
	restaurant, err := sqlc.New(app.pool).GetRestaurant(context.Background())
	if err != nil {
		t.Fatalf("GetRestaurant: %v", err)
	}
	wantETA := row.PlacedAt.Time.Add(time.Duration(restaurant.EstimatedDeliveryMinutes) * time.Minute)
	if !row.EstimatedDeliveryAt.Time.Equal(wantETA) {
		t.Errorf("estimated_delivery_at = %s, want %s", row.EstimatedDeliveryAt.Time, wantETA)
	}
	history := m7HistoryRowList(t, app, orderID)
	if len(history) != 2 {
		t.Fatalf("history rows = %d, want 2", len(history))
	}
	m6AssertString(t, "last history toStatus", history[1].ToStatus, "placed")
	if history[1].ChangedByUserID.Valid {
		t.Errorf("webhook history changed_by_user_id = %+v, want null", history[1].ChangedByUserID)
	}

	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 {
		t.Fatalf("payments = %d, want 1", len(payments))
	}
	m6AssertString(t, "payment status after webhook", payments[0].Status, "captured")
	if !payments[0].ProviderPaymentID.Valid || payments[0].ProviderPaymentID.String != "mock_pay_webhook_1" {
		t.Errorf("provider_payment_id = %+v, want mock_pay_webhook_1", payments[0].ProviderPaymentID)
	}
	if len(payments[0].RawResponse) == 0 {
		t.Errorf("raw_response is empty after webhook capture")
	}

	// Duplicate deliveries are idempotent and write nothing.
	before := m7CountRows(t, app)
	placedAt := row.PlacedAt.Time
	m8ExpectWebhookAck(t, "duplicate payment.captured", m8SendWebhook(t, app, raw))
	dupEvent := m8WebhookEvent(t, "evt_captured_1_retry", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_webhook_1",
		"amountPaise":       order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "duplicate captured different event id", m8SendWebhook(t, app, dupEvent))
	m7AssertCountsEqual(t, "duplicate captured counts", m7CountRows(t, app), before)
	rowAfter := m7OrderByID(t, app, orderID)
	if !rowAfter.PlacedAt.Time.Equal(placedAt) {
		t.Errorf("duplicate webhook changed placed_at: %s -> %s", placedAt, rowAfter.PlacedAt.Time)
	}
	paymentsAfter := m7PaymentRows(t, app, orderID)
	if len(paymentsAfter) != 1 || paymentsAfter[0].Status != "captured" {
		t.Errorf("payments after duplicate = %+v", paymentsAfter)
	}

	// Captured webhook for an already verified order is a no-op.
	verifiedOrder, verifiedPayment, _ := m8PaidOrder(t, app, token)
	verifyRaw := m8WebhookEvent(t, "evt_captured_after_verify", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   *verifiedPayment.ProviderOrderID,
		"providerPaymentId": *verifiedPayment.ProviderPaymentID,
		"amountPaise":       verifiedOrder.TotalPaise,
		"currency":          "INR",
	})
	before = m7CountRows(t, app)
	m8ExpectWebhookAck(t, "captured after verify", m8SendWebhook(t, app, verifyRaw))
	m7AssertCountsEqual(t, "captured after verify counts", m7CountRows(t, app), before)
}

func TestM8WebhookCapturedInvariantsAndStateGuards(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-webhook-invariants@example.com")

	// Amount and currency mismatches reject the event without writes.
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order id", order.ID)
	intent := m8CreateIntentOK(t, app, token, order.ID)
	before := m7CountRows(t, app)

	badAmount := m8WebhookEvent(t, "evt_bad_amount", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_bad_amount",
		"amountPaise":       order.TotalPaise + 1,
		"currency":          "INR",
	})
	w := m8SendWebhook(t, app, badAmount)
	m7ExpectError(t, "captured amount mismatch", w, http.StatusBadRequest, response.CodeValidationError, "payment amount does not match order")
	m7AssertCountsEqual(t, "captured amount mismatch counts", m7CountRows(t, app), before)

	badCurrency := m8WebhookEvent(t, "evt_bad_currency", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_bad_currency",
		"amountPaise":       order.TotalPaise,
		"currency":          "USD",
	})
	w = m8SendWebhook(t, app, badCurrency)
	m7ExpectError(t, "captured currency mismatch", w, http.StatusBadRequest, response.CodeValidationError, "payment amount does not match order")
	m7AssertCountsEqual(t, "captured currency mismatch counts", m7CountRows(t, app), before)

	// Stored payment amount disagreeing with the order total is rejected too.
	paymentID := m8ParseUUID(t, "payment id", checkout.Payment.ID)
	m8SetPaymentAmount(t, app, paymentID, order.TotalPaise+1)
	storedMismatch := m8WebhookEvent(t, "evt_stored_mismatch", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_stored_mismatch",
		"amountPaise":       order.TotalPaise + 1,
		"currency":          "INR",
	})
	w = m8SendWebhook(t, app, storedMismatch)
	m7ExpectError(t, "stored payment invariant", w, http.StatusBadRequest, response.CodeValidationError, "payment amount does not match order")
	m8SetPaymentAmount(t, app, paymentID, order.TotalPaise)

	// Captured event for a cancelled order is accepted as a no-op.
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+order.ID+"/cancel", token, map[string]any{})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel order: status=%d body=%q", w.Code, w.Body.String())
	}
	before = m7CountRows(t, app)
	cancelledCapture := m8WebhookEvent(t, "evt_cancelled_capture", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_cancelled_order",
		"amountPaise":       order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "captured for cancelled order", m8SendWebhook(t, app, cancelledCapture))
	m7AssertCountsEqual(t, "captured cancelled order counts", m7CountRows(t, app), before)
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "cancelled order status", row.Status, "cancelled")
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 || payments[0].Status != "created" {
		t.Errorf("cancelled order payment = %+v, want untouched created row", payments)
	}
}

func TestM8WebhookPaymentFailedAndRetry(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-webhook-failed@example.com")
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order id", order.ID)
	intent := m8CreateIntentOK(t, app, token, order.ID)

	// Amount/currency mismatches on payment.failed are rejected without writes.
	before := m7CountRows(t, app)
	badAmount := m8WebhookEvent(t, "evt_failed_bad_amount", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": intent.ProviderOrderID,
		"amountPaise":     order.TotalPaise + 1,
		"currency":        "INR",
	})
	w := m8SendWebhook(t, app, badAmount)
	m7ExpectError(t, "failed amount mismatch", w, http.StatusBadRequest, response.CodeValidationError, "payment amount does not match order")
	m7AssertCountsEqual(t, "failed amount mismatch counts", m7CountRows(t, app), before)

	// Signed payment.failed marks the payment failed, keeps order pending_payment.
	raw := m8WebhookEvent(t, "evt_failed_1", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": intent.ProviderOrderID,
		"amountPaise":     order.TotalPaise,
		"currency":        "INR",
		"failureReason":   "  card declined  ",
	})
	m8ExpectWebhookAck(t, "payment.failed", m8SendWebhook(t, app, raw))
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 {
		t.Fatalf("payments = %d, want 1", len(payments))
	}
	m6AssertString(t, "failed payment status", payments[0].Status, "failed")
	if !payments[0].FailureReason.Valid || payments[0].FailureReason.String != "card declined" {
		t.Errorf("failure_reason = %+v, want card declined", payments[0].FailureReason)
	}
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order status after failed payment", row.Status, "pending_payment")
	m6AssertString(t, "order payment status after failed payment", row.PaymentStatus, "pending")
	if row.PlacedAt.Valid || row.EstimatedDeliveryAt.Valid {
		t.Errorf("failed payment placed the order: %+v", row)
	}

	// Duplicate failed event and late captured event are no-ops.
	before = m7CountRows(t, app)
	m8ExpectWebhookAck(t, "duplicate payment.failed", m8SendWebhook(t, app, raw))
	changedReason := m8WebhookEvent(t, "evt_failed_1_retry", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": intent.ProviderOrderID,
		"amountPaise":     order.TotalPaise,
		"currency":        "INR",
		"failureReason":   "different reason",
	})
	m8ExpectWebhookAck(t, "duplicate failed different event", m8SendWebhook(t, app, changedReason))
	lateCapture := m8WebhookEvent(t, "evt_late_capture", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_late_capture",
		"amountPaise":       order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "late captured after failed", m8SendWebhook(t, app, lateCapture))
	m7AssertCountsEqual(t, "failed duplicates counts", m7CountRows(t, app), before)
	payments = m7PaymentRows(t, app, orderID)
	if payments[0].Status != "failed" || payments[0].FailureReason.String != "card declined" {
		t.Errorf("failed payment changed after duplicate/late events: %+v", payments[0])
	}

	// Retry creates a new attempt and succeeds; default failure reason is applied.
	retryIntent := m8CreateIntentOK(t, app, token, order.ID)
	if retryIntent.PaymentID == intent.PaymentID {
		t.Errorf("retry reused failed payment %q", intent.PaymentID)
	}
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   retryIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_retry_after_fail",
		"signature":         "mock",
	})
	retryOrder, retryPayment, _ := m8DecodeOrderPaymentOK(t, "verify retry", w)
	m6AssertString(t, "retry order status", retryOrder.Status, "placed")
	m6AssertString(t, "retry payment status", retryPayment.Status, "captured")

	defaultCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	defaultIntent := m8CreateIntentOK(t, app, token, defaultCheckout.Order.ID)
	defaultRaw := m8WebhookEvent(t, "evt_failed_default_reason", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": defaultIntent.ProviderOrderID,
	})
	m8ExpectWebhookAck(t, "payment.failed default reason", m8SendWebhook(t, app, defaultRaw))
	defaultRows := m7PaymentRows(t, app, m8ParseUUID(t, "default order id", defaultCheckout.Order.ID))
	if len(defaultRows) != 1 || defaultRows[0].Status != "failed" || !defaultRows[0].FailureReason.Valid || defaultRows[0].FailureReason.String != "payment failed" {
		t.Errorf("default failed payment = %+v, want failed with reason 'payment failed'", defaultRows)
	}
}

func TestM8WebhookRefundProcessed(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-webhook-refund@example.com")
	order, payment, _ := m8PaidOrder(t, app, token)
	orderID := m8ParseUUID(t, "order id", order.ID)
	paymentID := m8ParseUUID(t, "payment id", payment.ID)

	// Partial pending refund processed via webhook.
	partialAmount := int64(100)
	partialID := m8InsertPendingRefund(t, app, paymentID, orderID, partialAmount, "mock_refund_pending_partial")
	rawPartial := m8WebhookEvent(t, "evt_refund_partial", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_pending_partial",
		"amountPaise":      partialAmount,
		"currency":         "INR",
	})
	m8ExpectWebhookAck(t, "refund.processed partial", m8SendWebhook(t, app, rawPartial))

	refunds := m7RefundRows(t, app, orderID)
	if len(refunds) != 1 || refunds[0].ID != partialID {
		t.Fatalf("refund rows = %+v, want one partial pending row", refunds)
	}
	m6AssertString(t, "partial refund status", refunds[0].Status, "processed")
	if !refunds[0].ProcessedAt.Valid {
		t.Errorf("processed refund has null processed_at")
	}
	payments := m7PaymentRows(t, app, orderID)
	m6AssertString(t, "payment status after partial webhook refund", payments[0].Status, "partially_refunded")
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order payment status after partial webhook refund", row.PaymentStatus, "partially_refunded")
	m6AssertString(t, "order status unchanged", row.Status, "placed")

	// Duplicate refund.processed is idempotent.
	before := m7CountRows(t, app)
	processedAt := refunds[0].ProcessedAt.Time
	m8ExpectWebhookAck(t, "duplicate refund.processed", m8SendWebhook(t, app, rawPartial))
	m7AssertCountsEqual(t, "duplicate refund counts", m7CountRows(t, app), before)
	refunds = m7RefundRows(t, app, orderID)
	if !refunds[0].ProcessedAt.Time.Equal(processedAt) {
		t.Errorf("duplicate refund webhook changed processed_at: %s -> %s", processedAt, refunds[0].ProcessedAt.Time)
	}

	// Remaining pending refund marks both payment and order fully refunded.
	remaining := order.TotalPaise - partialAmount
	remainingID := m8InsertPendingRefund(t, app, paymentID, orderID, remaining, "mock_refund_pending_remaining")
	rawRemaining := m8WebhookEvent(t, "evt_refund_remaining", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_pending_remaining",
		"amountPaise":      remaining,
		"currency":         "INR",
	})
	m8ExpectWebhookAck(t, "refund.processed remaining", m8SendWebhook(t, app, rawRemaining))
	refunds = m7RefundRows(t, app, orderID)
	if len(refunds) != 2 {
		t.Fatalf("refund rows after remaining = %d, want 2", len(refunds))
	}
	foundRemaining := false
	for _, r := range refunds {
		if r.ID == remainingID {
			foundRemaining = true
			m6AssertString(t, "remaining refund status", r.Status, "processed")
			if !r.ProcessedAt.Valid {
				t.Errorf("remaining refund has null processed_at")
			}
		}
	}
	if !foundRemaining {
		t.Errorf("remaining refund row %s not found", remainingID)
	}
	payments = m7PaymentRows(t, app, orderID)
	m6AssertString(t, "payment status after full webhook refund", payments[0].Status, "refunded")
	row = m7OrderByID(t, app, orderID)
	m6AssertString(t, "order payment status after full webhook refund", row.PaymentStatus, "refunded")

	// Amount and currency mismatches reject pending refunds without writes.
	otherOrder, otherPayment, _ := m8PaidOrder(t, app, token)
	otherOrderID := m8ParseUUID(t, "other order id", otherOrder.ID)
	otherPaymentID := m8ParseUUID(t, "other payment id", otherPayment.ID)
	badID := m8InsertPendingRefund(t, app, otherPaymentID, otherOrderID, 100, "mock_refund_pending_bad")
	before = m7CountRows(t, app)
	badAmount := m8WebhookEvent(t, "evt_refund_bad_amount", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_pending_bad",
		"amountPaise":      50,
		"currency":         "INR",
	})
	w := m8SendWebhook(t, app, badAmount)
	m7ExpectError(t, "refund amount mismatch", w, http.StatusBadRequest, response.CodeValidationError, "invalid webhook payload")
	badCurrency := m8WebhookEvent(t, "evt_refund_bad_currency", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_pending_bad",
		"amountPaise":      100,
		"currency":         "USD",
	})
	w = m8SendWebhook(t, app, badCurrency)
	m7ExpectError(t, "refund currency mismatch", w, http.StatusBadRequest, response.CodeValidationError, "payment amount does not match order")
	m7AssertCountsEqual(t, "refund mismatch counts", m7CountRows(t, app), before)
	otherRefunds := m7RefundRows(t, app, otherOrderID)
	if len(otherRefunds) != 1 || otherRefunds[0].ID != badID || otherRefunds[0].Status != "pending" {
		t.Errorf("pending refund after mismatches = %+v, want untouched pending row", otherRefunds)
	}
	otherPayments := m7PaymentRows(t, app, otherOrderID)
	m6AssertString(t, "other payment unchanged", otherPayments[0].Status, "captured")
}
