//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM8AdminRefundFullPartialAndBounds(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m8-refund-user@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	// Auth guards.
	w := m8AdminRefundDo(t, app, "", uuid.NewString(), map[string]any{})
	m7ExpectError(t, "admin refund no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8AdminRefundDo(t, app, token, uuid.NewString(), map[string]any{})
	m7ExpectError(t, "admin refund customer forbidden", w, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")

	// Unknown, malformed and unpaid pending_payment orders return 404.
	order, payment, _ := m8PaidOrder(t, app, token)
	orderID := m8ParseUUID(t, "order id", order.ID)
	w = m8AdminRefundDo(t, app, adminToken, "not-a-uuid", map[string]any{})
	m8ExpectNotFound(t, "admin refund malformed id", w, "order not found")
	w = m8AdminRefundDo(t, app, adminToken, uuid.NewString(), map[string]any{})
	m8ExpectNotFound(t, "admin refund unknown order", w, "order not found")
	pendingCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	w = m8AdminRefundDo(t, app, adminToken, pendingCheckout.Order.ID, map[string]any{})
	m8ExpectNotFound(t, "admin refund pending_payment order", w, "order not found")

	// Body validation rejects malformed and invalid payloads without writes.
	before := m7CountRows(t, app)
	for _, body := range []any{
		nil,
		"",
		"{",
		"[]",
		`{"amountPaise":100,"extra":1}`,
		`{"amountPaise":100} {"x":1}`,
		`{"amountPaise":"100"}`,
		`{"reason":123}`,
	} {
		w = m8AdminRefundDo(t, app, adminToken, order.ID, body)
		m7ExpectInvalidBody(t, "admin refund invalid body "+stringifyBody(body), w)
	}
	w = m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{"amountPaise": 0})
	m7ExpectValidationError(t, "admin refund zero amount", w, "amountPaise|must be greater than 0")
	w = m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{"amountPaise": -5})
	m7ExpectValidationError(t, "admin refund negative amount", w, "amountPaise|must be greater than 0")
	longReason := strings.Repeat("r", 501)
	w = m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{"amountPaise": 0, "reason": longReason})
	m7ExpectValidationError(t, "admin refund aggregated validation", w,
		"amountPaise|must be greater than 0",
		"reason|must be at most 500 characters",
	)
	m7AssertCountsEqual(t, "admin refund validation counts", m7CountRows(t, app), before)
	if got := len(m8AuditRows(t, app, "order.refund")); got != 0 {
		t.Errorf("audit rows after validation errors = %d, want 0", got)
	}

	// Partial refund with a trimmed reason.
	refund := m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{
		"amountPaise": 100,
		"reason":      "  damaged  ",
	})
	if refund.ID == "" || refund.OrderID != order.ID || refund.PaymentID != payment.ID {
		t.Errorf("partial refund ids = %+v, want order %s payment %s", refund, order.ID, payment.ID)
	}
	m6AssertInt64(t, "partial refund amount", refund.AmountPaise, 100)
	m6AssertStringPtr(t, "partial refund reason", refund.Reason, m6StringPtr("damaged"))
	m6AssertString(t, "partial refund status", refund.Status, "processed")
	if refund.ProviderRefundID == nil || !strings.HasPrefix(*refund.ProviderRefundID, "mock_refund_") {
		t.Errorf("partial refund providerRefundId = %v, want mock_refund_<uuid>", refund.ProviderRefundID)
	}
	if _, err := uuid.Parse(strings.TrimPrefix(*refund.ProviderRefundID, "mock_refund_")); err != nil {
		t.Errorf("providerRefundId suffix is not a UUID: %v", err)
	}
	m8AssertRFC3339Z(t, "refund.createdAt", refund.CreatedAt)
	if refund.ProcessedAt == nil {
		t.Fatalf("partial refund processedAt is null")
	}
	m8AssertRFC3339Z(t, "refund.processedAt", *refund.ProcessedAt)

	refundID := m8ParseUUID(t, "refund id", refund.ID)
	refundRows := m7RefundRows(t, app, orderID)
	if len(refundRows) != 1 || refundRows[0].ID != refundID {
		t.Fatalf("refund rows = %+v, want one row %s", refundRows, refundID)
	}
	m6AssertString(t, "db refund status", refundRows[0].Status, "processed")
	if !refundRows[0].CreatedByUserID.Valid || refundRows[0].CreatedByUserID.UUID != adminID {
		t.Errorf("db refund created_by_user_id = %+v, want admin %s", refundRows[0].CreatedByUserID, adminID)
	}
	if !refundRows[0].ProcessedAt.Valid {
		t.Errorf("db refund processed_at is null")
	}
	m6AssertString(t, "payment status after partial refund", m7PaymentRows(t, app, orderID)[0].Status, "partially_refunded")
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order payment status after partial refund", row.PaymentStatus, "partially_refunded")
	m6AssertString(t, "order status after partial refund", row.Status, "placed")

	audits := m8AuditRows(t, app, "order.refund")
	if len(audits) != 1 {
		t.Fatalf("audit rows after partial refund = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
		t.Errorf("audit actor = %v, want admin %s", audit.ActorUserID, adminID)
	}
	if audit.EntityType == nil || *audit.EntityType != "order" || audit.EntityID == nil || *audit.EntityID != order.ID {
		t.Errorf("audit entity = %v/%v, want order/%s", audit.EntityType, audit.EntityID, order.ID)
	}
	if audit.Metadata["source"] != "admin" ||
		audit.Metadata["refundId"] != refund.ID ||
		audit.Metadata["paymentId"] != payment.ID ||
		audit.Metadata["orderPaymentStatus"] != "partially_refunded" ||
		audit.Metadata["reason"] != "damaged" ||
		audit.Metadata["amountPaise"] != float64(100) {
		t.Errorf("audit metadata = %v, want admin partial refund metadata", audit.Metadata)
	}

	// Omitted amount refunds the full remaining captured amount; blank reason is null.
	remainingRefund := m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{"reason": "   "})
	m6AssertInt64(t, "remaining refund amount", remainingRefund.AmountPaise, order.TotalPaise-100)
	m6AssertStringPtr(t, "remaining refund reason", remainingRefund.Reason, nil)
	m6AssertString(t, "remaining refund status", remainingRefund.Status, "processed")
	m6AssertString(t, "payment status after full refund", m7PaymentRows(t, app, orderID)[0].Status, "refunded")
	row = m7OrderByID(t, app, orderID)
	m6AssertString(t, "order payment status after full refund", row.PaymentStatus, "refunded")
	audits = m8AuditRows(t, app, "order.refund")
	if len(audits) != 2 {
		t.Fatalf("audit rows after full refund = %d, want 2", len(audits))
	}
	if audits[1].Metadata["source"] != "admin" || audits[1].Metadata["amountPaise"] != float64(order.TotalPaise-100) {
		t.Errorf("full refund audit metadata = %v", audits[1].Metadata)
	}
	if _, ok := audits[1].Metadata["reason"]; ok {
		t.Errorf("full refund audit unexpectedly has reason: %v", audits[1].Metadata)
	}
	refundRows = m7RefundRows(t, app, orderID)
	var processedSum int64
	for _, r := range refundRows {
		if r.Status == "processed" {
			processedSum += r.AmountPaise
		}
	}
	m6AssertInt64(t, "processed refund sum", processedSum, order.TotalPaise)

	// Further refund when nothing remains is rejected.
	before = m7CountRows(t, app)
	w = m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund after fully refunded", w, "no captured payment to refund")
	m7AssertCountsEqual(t, "refund after fully refunded counts", m7CountRows(t, app), before)

	// Over-refund is rejected; partial then over-remaining is rejected.
	overOrder, _, _ := m8PaidOrder(t, app, token)
	overOrderID := m8ParseUUID(t, "over order id", overOrder.ID)
	before = m7CountRows(t, app)
	w = m8AdminRefundDo(t, app, adminToken, overOrder.ID, map[string]any{"amountPaise": overOrder.TotalPaise + 1})
	m8ExpectInvalidState(t, "over-refund", w, "refund amount exceeds remaining captured amount")
	m7AssertCountsEqual(t, "over-refund counts", m7CountRows(t, app), before)
	m8AdminRefundOK(t, app, adminToken, overOrder.ID, map[string]any{"amountPaise": 100})
	w = m8AdminRefundDo(t, app, adminToken, overOrder.ID, map[string]any{"amountPaise": overOrder.TotalPaise - 50})
	m8ExpectInvalidState(t, "over remaining refund", w, "refund amount exceeds remaining captured amount")
	m8AdminRefundOK(t, app, adminToken, overOrder.ID, map[string]any{})
	if got := len(m7RefundRows(t, app, overOrderID)); got != 2 {
		t.Errorf("refund rows after over-refund rejections = %d, want 2", got)
	}

	// No captured payment and nothing-remaining errors.
	noCaptured, noCapturedPayment, _ := m8PaidOrder(t, app, token)
	m7SetPaymentStatus(t, app, m8ParseUUID(t, "no captured payment id", noCapturedPayment.ID), "failed")
	w = m8AdminRefundDo(t, app, adminToken, noCaptured.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund without captured payment", w, "no captured payment to refund")

	nothing, nothingPayment, _ := m8PaidOrder(t, app, token)
	nothingOrderID := m8ParseUUID(t, "nothing order id", nothing.ID)
	nothingPaymentID := m8ParseUUID(t, "nothing payment id", nothingPayment.ID)
	m7Exec(t, app, `
		INSERT INTO refunds (id, payment_id, order_id, amount_paise, reason, provider_refund_id, status, processed_at)
		VALUES ($1, $2, $3, $4, NULL, $5, 'processed', now())`,
		newUUID(t), nothingPaymentID, nothingOrderID, nothing.TotalPaise, "mock_refund_fixture_full")
	w = m8AdminRefundDo(t, app, adminToken, nothing.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund nothing remaining", w, "no remaining captured amount to refund")

	// Allowed in placed and confirmed; rejected once preparation starts or terminal.
	confirmedOrder, _, _ := m8PaidOrder(t, app, token)
	confirmedOrderID := m8ParseUUID(t, "confirmed order id", confirmedOrder.ID)
	if _, err := m7TransitionApply(t, app, confirmedOrderID, orders.StatusConfirmed, nil, nil); err != nil {
		t.Fatalf("transition placed->confirmed: %v", err)
	}
	m8AdminRefundOK(t, app, adminToken, confirmedOrder.ID, map[string]any{"amountPaise": 50})

	prepOrder, _, _ := m8PaidOrder(t, app, token)
	prepOrderID := m8ParseUUID(t, "prep order id", prepOrder.ID)
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusConfirmed, nil, nil); err != nil {
		t.Fatalf("transition placed->confirmed: %v", err)
	}
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusPreparing, nil, nil); err != nil {
		t.Fatalf("transition confirmed->preparing: %v", err)
	}
	before = m7CountRows(t, app)
	w = m8AdminRefundDo(t, app, adminToken, prepOrder.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund in preparing", w, "refund is only allowed before preparation starts")
	m7AssertCountsEqual(t, "refund in preparing counts", m7CountRows(t, app), before)
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusOutForDelivery, nil, nil); err != nil {
		t.Fatalf("transition preparing->out_for_delivery: %v", err)
	}
	w = m8AdminRefundDo(t, app, adminToken, prepOrder.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund out_for_delivery", w, "refund is only allowed before preparation starts")
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusDelivered, nil, nil); err != nil {
		t.Fatalf("transition out_for_delivery->delivered: %v", err)
	}
	w = m8AdminRefundDo(t, app, adminToken, prepOrder.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund delivered", w, "refund is only allowed before preparation starts")

	cancelledOrder, _, _ := m8PaidOrder(t, app, token)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelledOrder.ID+"/cancel", token, map[string]any{"reason": "cancel before admin"})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel paid order: status=%d body=%q", w.Code, w.Body.String())
	}
	w = m8AdminRefundDo(t, app, adminToken, cancelledOrder.ID, map[string]any{})
	m8ExpectInvalidState(t, "refund cancelled order", w, "refund is only allowed before preparation starts")
	_ = userID
}

func TestM8AdminRefundProviderFailure(t *testing.T) {
	app, faulty := m8NewAppWithGateway(t)
	_, token := m7NewUser(t, app, "m8-refund-fail@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	order, _, _ := m8PaidOrder(t, app, token)
	orderID := m8ParseUUID(t, "order id", order.ID)

	// Provider refund failure returns 500 and records only a failed refund row.
	faulty.setFailRefund(true)
	before := m7CountRows(t, app)
	w := m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{
		"amountPaise": 100,
		"reason":      "provider down",
	})
	m7ExpectError(t, "admin refund provider failure", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
	after := m7CountRows(t, app)
	if after.Refunds != before.Refunds+1 {
		t.Errorf("refund rows after provider failure = %d, want %d", after.Refunds, before.Refunds+1)
	}
	if after.Payments != before.Payments || after.Orders != before.Orders {
		t.Errorf("provider failure changed payment/order counts: before=%+v after=%+v", before, after)
	}
	refunds := m7RefundRows(t, app, orderID)
	if len(refunds) != 1 {
		t.Fatalf("refund rows = %d, want 1 failed row", len(refunds))
	}
	failed := refunds[0]
	m6AssertString(t, "failed refund status", failed.Status, "failed")
	m6AssertInt64(t, "failed refund amount", failed.AmountPaise, 100)
	if !failed.Reason.Valid || failed.Reason.String != "provider down" {
		t.Errorf("failed refund reason = %+v, want provider down", failed.Reason)
	}
	if failed.ProviderRefundID.Valid || failed.ProcessedAt.Valid {
		t.Errorf("failed refund has provider id/processed_at set: %+v", failed)
	}
	if !failed.CreatedByUserID.Valid || failed.CreatedByUserID.UUID != adminID {
		t.Errorf("failed refund created_by = %+v, want admin", failed.CreatedByUserID)
	}
	m6AssertString(t, "payment status after failed refund", m7PaymentRows(t, app, orderID)[0].Status, "captured")
	m6AssertString(t, "order payment status after failed refund", m7OrderByID(t, app, orderID).PaymentStatus, "paid")
	if got := len(m8AuditRows(t, app, "order.refund")); got != 0 {
		t.Errorf("audit rows after failed refund = %d, want 0", got)
	}

	// The failed refund appears in the admin refund ledger under status=failed.
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"status": "failed"})
	failedItems, failedMeta := m8DecodeAdminRefundsOK(t, "GET admin refunds failed", w)
	if len(failedItems) != 1 || failedMeta.Total != 1 {
		t.Fatalf("failed refunds = %d total=%d, want 1", len(failedItems), failedMeta.Total)
	}
	m6AssertString(t, "ledger failed refund id", failedItems[0].ID, failed.ID.String())
	m6AssertStringPtr(t, "ledger failed providerRefundId", failedItems[0].ProviderRefundID, nil)
	m6AssertStringPtr(t, "ledger failed processedAt", failedItems[0].ProcessedAt, nil)

	// Provider recovery allows a successful full refund; failed row stays recorded.
	faulty.setFailRefund(false)
	refund := m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{})
	m6AssertInt64(t, "recovered refund amount", refund.AmountPaise, order.TotalPaise)
	m6AssertString(t, "payment status after recovered refund", m7PaymentRows(t, app, orderID)[0].Status, "refunded")
	m6AssertString(t, "order payment status after recovered refund", m7OrderByID(t, app, orderID).PaymentStatus, "refunded")
	if got := len(m7RefundRows(t, app, orderID)); got != 2 {
		t.Errorf("refund rows after recovery = %d, want failed + processed", got)
	}
	if got := len(m8AuditRows(t, app, "order.refund")); got != 1 {
		t.Errorf("audit rows after recovered refund = %d, want 1", got)
	}

	// Customer cancel with a failing provider refunds nothing and leaves the order placed.
	cancelOrder, cancelPayment, _ := m8PaidOrder(t, app, token)
	cancelOrderID := m8ParseUUID(t, "cancel order id", cancelOrder.ID)
	cancelPaymentID := m8ParseUUID(t, "cancel payment id", cancelPayment.ID)
	faulty.setFailRefund(true)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelOrder.ID+"/cancel", token, map[string]any{"reason": "changed mind"})
	m7ExpectError(t, "customer cancel refund failure", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
	row := m7OrderByID(t, app, cancelOrderID)
	m6AssertString(t, "order status after failed cancel refund", row.Status, "placed")
	m6AssertString(t, "order payment status after failed cancel refund", row.PaymentStatus, "paid")
	cancelPayments := m7PaymentRows(t, app, cancelOrderID)
	if len(cancelPayments) != 1 || cancelPayments[0].ID != cancelPaymentID || cancelPayments[0].Status != "captured" {
		t.Errorf("payment after failed cancel refund = %+v, want captured row", cancelPayments)
	}
	cancelRefunds := m7RefundRows(t, app, cancelOrderID)
	if len(cancelRefunds) != 1 || cancelRefunds[0].Status != "failed" || cancelRefunds[0].AmountPaise != cancelOrder.TotalPaise {
		t.Errorf("cancel refunds after failure = %+v, want one failed full row", cancelRefunds)
	}
	for _, a := range m8AuditRows(t, app, "order.refund") {
		if a.EntityID != nil && *a.EntityID == cancelOrder.ID {
			t.Errorf("failed cancel refund wrote audit row: %+v", a)
		}
	}

	// Retry succeeds once the provider recovers.
	faulty.setFailRefund(false)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelOrder.ID+"/cancel", token, map[string]any{"reason": "changed mind"})
	cancelled, _ := m7DecodeOrderOK(t, "cancel retry", w)
	m6AssertString(t, "cancelled order status", cancelled.Status, "cancelled")
	m6AssertString(t, "cancelled order payment status", cancelled.PaymentStatus, "refunded")
	cancelRefunds = m7RefundRows(t, app, cancelOrderID)
	processed := 0
	for _, r := range cancelRefunds {
		if r.Status == "processed" {
			processed++
		}
	}
	if processed != 1 {
		t.Errorf("processed cancel refunds = %d, want 1 (rows=%+v)", processed, cancelRefunds)
	}
}

func TestM8AdminPaymentStatus(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-paystatus@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	// Auth guards.
	w := m8AdminPaymentStatusDo(t, app, "", uuid.NewString(), map[string]any{"paymentStatus": "paid", "note": "x"})
	m7ExpectError(t, "payment-status no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8AdminPaymentStatusDo(t, app, token, uuid.NewString(), map[string]any{"paymentStatus": "paid", "note": "x"})
	m7ExpectError(t, "payment-status customer forbidden", w, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")

	order, payment, _ := m8PaidOrder(t, app, token)
	orderID := m8ParseUUID(t, "order id", order.ID)

	// Body validation.
	for _, body := range []any{
		nil,
		"",
		"{",
		"[]",
		`{"paymentStatus":"paid","note":"x","extra":1}`,
		`{"paymentStatus":"paid","note":"x"} {"x":1}`,
		`{"paymentStatus":1,"note":"x"}`,
	} {
		w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, body)
		m7ExpectInvalidBody(t, "payment-status invalid body "+stringifyBody(body), w)
	}
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{})
	m7ExpectValidationError(t, "payment-status missing fields", w,
		"paymentStatus|is required",
		"note|is required",
	)
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "bogus", "note": "x"})
	m7ExpectValidationError(t, "payment-status invalid enum", w,
		"paymentStatus|must be one of pending, authorized, paid, failed, refunded, partially_refunded",
	)
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "authorized", "note": "   "})
	m7ExpectValidationError(t, "payment-status blank note", w, "note|is required")
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "authorized", "note": strings.Repeat("n", 501)})
	m7ExpectValidationError(t, "payment-status long note", w, "note|must be at most 500 characters")
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "bogus", "note": strings.Repeat("n", 501)})
	m7ExpectValidationError(t, "payment-status aggregated details", w,
		"paymentStatus|must be one of pending, authorized, paid, failed, refunded, partially_refunded",
		"note|must be at most 500 characters",
	)

	// Unknown, malformed and unpaid orders return 404.
	w = m8AdminPaymentStatusDo(t, app, adminToken, "not-a-uuid", map[string]any{"paymentStatus": "paid", "note": "x"})
	m8ExpectNotFound(t, "payment-status malformed id", w, "order not found")
	w = m8AdminPaymentStatusDo(t, app, adminToken, uuid.NewString(), map[string]any{"paymentStatus": "paid", "note": "x"})
	m8ExpectNotFound(t, "payment-status unknown order", w, "order not found")
	pendingCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	w = m8AdminPaymentStatusDo(t, app, adminToken, pendingCheckout.Order.ID, map[string]any{"paymentStatus": "paid", "note": "x"})
	m8ExpectNotFound(t, "payment-status pending_payment order", w, "order not found")

	// Success updates only orders.payment_status and writes an audit row.
	paymentsBefore := m7PaymentRows(t, app, orderID)
	refundsBefore := m7RefundRows(t, app, orderID)
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{
		"paymentStatus": "authorized",
		"note":          "  manual check  ",
	})
	updated, _ := m7DecodeOrderOK(t, "PATCH payment-status", w)
	m6AssertString(t, "updated order paymentStatus", updated.PaymentStatus, "authorized")
	m6AssertString(t, "updated order status", updated.Status, "placed")
	m6AssertStringPtr(t, "updated order placedAt", updated.PlacedAt, order.PlacedAt)
	m6AssertStringPtr(t, "updated order estimatedDeliveryAt", updated.EstimatedDeliveryAt, order.EstimatedDeliveryAt)
	paymentsAfter := m7PaymentRows(t, app, orderID)
	if len(paymentsAfter) != len(paymentsBefore) {
		t.Fatalf("payment rows changed: %d -> %d", len(paymentsBefore), len(paymentsAfter))
	}
	if paymentsAfter[0].ID != paymentsBefore[0].ID || paymentsAfter[0].Status != paymentsBefore[0].Status ||
		paymentsAfter[0].ProviderPaymentID != paymentsBefore[0].ProviderPaymentID ||
		paymentsAfter[0].AmountPaise != paymentsBefore[0].AmountPaise {
		t.Errorf("payment row modified by payment-status update: before=%+v after=%+v", paymentsBefore[0], paymentsAfter[0])
	}
	if got := len(m7RefundRows(t, app, orderID)); got != len(refundsBefore) {
		t.Errorf("refund rows changed: %d -> %d", len(refundsBefore), got)
	}
	audits := m8AuditRows(t, app, "order.payment_status.update")
	if len(audits) != 1 {
		t.Fatalf("audit rows after payment-status update = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
		t.Errorf("audit actor = %v, want admin %s", audit.ActorUserID, adminID)
	}
	if audit.EntityType == nil || *audit.EntityType != "order" || audit.EntityID == nil || *audit.EntityID != order.ID {
		t.Errorf("audit entity = %v/%v, want order/%s", audit.EntityType, audit.EntityID, order.ID)
	}
	if audit.Metadata["from"] != "paid" || audit.Metadata["to"] != "authorized" || audit.Metadata["note"] != "manual check" {
		t.Errorf("audit metadata = %v, want from=paid to=authorized note='manual check'", audit.Metadata)
	}

	// Any enum value is accepted; payment rows stay untouched.
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "refunded", "note": "reconciled"})
	updated, _ = m7DecodeOrderOK(t, "PATCH payment-status refunded", w)
	m6AssertString(t, "updated order paymentStatus refunded", updated.PaymentStatus, "refunded")
	m6AssertString(t, "payment row still captured", m7PaymentRows(t, app, orderID)[0].Status, "captured")
	if got := len(m7RefundRows(t, app, orderID)); got != 0 {
		t.Errorf("payment-status update created refund rows: %d", got)
	}
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "pending", "note": "back to pending"})
	updated, _ = m7DecodeOrderOK(t, "PATCH payment-status pending", w)
	m6AssertString(t, "updated order paymentStatus pending", updated.PaymentStatus, "pending")
	audits = m8AuditRows(t, app, "order.payment_status.update")
	if len(audits) != 3 {
		t.Fatalf("audit rows = %d, want 3", len(audits))
	}
	if audits[1].Metadata["from"] != "authorized" || audits[1].Metadata["to"] != "refunded" ||
		audits[2].Metadata["from"] != "refunded" || audits[2].Metadata["to"] != "pending" {
		t.Errorf("audit transitions = %v, %v", audits[1].Metadata, audits[2].Metadata)
	}
	_ = payment

	// Paid-then-cancelled orders remain admin-visible and editable.
	cancelOrder, _, _ := m8PaidOrder(t, app, token)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelOrder.ID+"/cancel", token, map[string]any{})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel paid order: status=%d body=%q", w.Code, w.Body.String())
	}
	w = m8AdminPaymentStatusDo(t, app, adminToken, cancelOrder.ID, map[string]any{"paymentStatus": "failed", "note": "post-cancel correction"})
	cancelled, _ := m7DecodeOrderOK(t, "PATCH cancelled order payment-status", w)
	m6AssertString(t, "cancelled order status", cancelled.Status, "cancelled")
	m6AssertString(t, "cancelled order paymentStatus", cancelled.PaymentStatus, "failed")
}

func TestM8AdminLedgers(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-ledgers@example.com")
	adminToken := m7AdminToken(t, app)

	// Auth guards for both ledger endpoints.
	w := m8AdminPaymentsGet(t, app, "", nil)
	m7ExpectError(t, "admin payments no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8AdminPaymentsGet(t, app, token, nil)
	m7ExpectError(t, "admin payments customer forbidden", w, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")
	w = m8AdminRefundsGet(t, app, "", nil)
	m7ExpectError(t, "admin refunds no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8AdminRefundsGet(t, app, token, nil)
	m7ExpectError(t, "admin refunds customer forbidden", w, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")

	// Create payments in every ledger status with deterministic timestamps.
	createdCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	createdIntent := m8CreateIntentOK(t, app, token, createdCheckout.Order.ID)
	p1 := createdIntent.PaymentID

	capturedOrder, capturedPayment, _ := m8PaidOrder(t, app, token)
	p2 := capturedPayment.ID
	_ = capturedOrder

	failedCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	failedIntent := m8CreateIntentOK(t, app, token, failedCheckout.Order.ID)
	p3 := failedIntent.PaymentID
	failedRaw := m8WebhookEvent(t, "evt_ledger_failed", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": failedIntent.ProviderOrderID,
		"amountPaise":     failedCheckout.Order.TotalPaise,
		"currency":        "INR",
		"failureReason":   "ledger failure",
	})
	m8ExpectWebhookAck(t, "ledger failed webhook", m8SendWebhook(t, app, failedRaw))

	partialOrder, partialPayment, _ := m8PaidOrder(t, app, token)
	p4 := partialPayment.ID
	rPartial := m8AdminRefundOK(t, app, adminToken, partialOrder.ID, map[string]any{"amountPaise": 100})

	refundedOrder, refundedPayment, _ := m8PaidOrder(t, app, token)
	p5 := refundedPayment.ID
	rFull := m8AdminRefundOK(t, app, adminToken, refundedOrder.ID, map[string]any{})

	// Add pending and failed refund fixtures for the refund ledger.
	order2ID := m8ParseUUID(t, "order2 id", capturedOrder.ID)
	payment2ID := m8ParseUUID(t, "payment2 id", p2)
	rPendingID := newUUID(t)
	m7Exec(t, app, `
		INSERT INTO refunds (id, payment_id, order_id, amount_paise, reason, provider_refund_id, status, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending', NULL)`,
		rPendingID, payment2ID, order2ID, 50, "pending test", "mock_refund_pending_ledger")
	rFailedID := newUUID(t)
	m7Exec(t, app, `
		INSERT INTO refunds (id, payment_id, order_id, amount_paise, reason, provider_refund_id, status, processed_at)
		VALUES ($1, $2, $3, $4, $5, NULL, 'failed', NULL)`,
		rFailedID, payment2ID, order2ID, 25, "failed test")

	m8SetPaymentCreatedAt(t, app, m8ParseUUID(t, "p1", p1), time.Date(2026, 12, 20, 18, 29, 59, 0, time.UTC))
	m8SetPaymentCreatedAt(t, app, m8ParseUUID(t, "p2", p2), time.Date(2026, 12, 20, 18, 30, 0, 0, time.UTC))
	m8SetPaymentCreatedAt(t, app, m8ParseUUID(t, "p3", p3), time.Date(2026, 12, 21, 6, 0, 0, 0, time.UTC))
	m8SetPaymentCreatedAt(t, app, m8ParseUUID(t, "p4", p4), time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	m8SetPaymentCreatedAt(t, app, m8ParseUUID(t, "p5", p5), time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC))

	m8SetRefundCreatedAt(t, app, rFailedID, time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC))
	m8SetRefundCreatedAt(t, app, rPendingID, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	m8SetRefundCreatedAt(t, app, m8ParseUUID(t, "rPartial", rPartial.ID), time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC))
	m8SetRefundCreatedAt(t, app, m8ParseUUID(t, "rFull", rFull.ID), time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))

	// GET /admin/payments default: newest first, count meta.
	w = m8AdminPaymentsGet(t, app, adminToken, nil)
	payments, total := m8DecodePaymentListOK(t, "GET admin payments", w)
	if total != 5 || len(payments) != 5 {
		t.Fatalf("admin payments total=%d len=%d, want 5", total, len(payments))
	}
	wantOrder := []string{p5, p4, p3, p2, p1}
	for i, want := range wantOrder {
		if payments[i].ID != want {
			t.Errorf("admin payments[%d] = %s, want %s", i, payments[i].ID, want)
		}
	}
	for _, p := range payments {
		m6AssertString(t, "ledger payment provider", p.Provider, "mock")
	}

	// Status and provider filters.
	for _, tc := range []struct {
		status string
		want   string
	}{
		{"created", p1},
		{"captured", p2},
		{"failed", p3},
		{"partially_refunded", p4},
		{"refunded", p5},
	} {
		w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": tc.status})
		items, count := m8DecodePaymentListOK(t, "GET admin payments status="+tc.status, w)
		if count != 1 || len(items) != 1 || items[0].ID != tc.want {
			t.Errorf("status=%s returned count=%d items=%+v, want %s", tc.status, count, items, tc.want)
		}
	}
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": "authorized"})
	items, count := m8DecodePaymentListOK(t, "GET admin payments empty status", w)
	if count != 0 || len(items) != 0 {
		t.Errorf("status=authorized returned count=%d len=%d, want 0", count, len(items))
	}
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"provider": "mock"})
	_, count = m8DecodePaymentListOK(t, "GET admin payments provider=mock", w)
	if count != 5 {
		t.Errorf("provider=mock count = %d, want 5", count)
	}

	// Validation errors.
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": "bogus"})
	m7ExpectValidationError(t, "admin payments invalid status", w,
		"status|must be one of created, authorized, captured, failed, refunded, partially_refunded",
	)
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"provider": "stripe"})
	m7ExpectValidationError(t, "admin payments invalid provider", w, "provider|must be one of mock")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"from": "2026-13-01"})
	m7ExpectValidationError(t, "admin payments invalid from", w, "from|must be a date (YYYY-MM-DD)")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"to": "bad"})
	m7ExpectValidationError(t, "admin payments invalid to", w, "to|must be a date (YYYY-MM-DD)")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"from": "2026-12-23", "to": "2026-12-22"})
	m7ExpectValidationError(t, "admin payments from after to", w, "from|must not be after to")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"page": "0"})
	m7ExpectValidationError(t, "admin payments page 0", w, "page|must be at least 1")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"page": "abc"})
	m7ExpectValidationError(t, "admin payments page non-int", w, "page|must be an integer")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "0"})
	m7ExpectValidationError(t, "admin payments limit 0", w, "limit|must be between 1 and 100")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "101"})
	m7ExpectValidationError(t, "admin payments limit 101", w, "limit|must be between 1 and 100")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "abc"})
	m7ExpectValidationError(t, "admin payments limit non-int", w, "limit|must be an integer")
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": "bogus", "provider": "stripe", "from": "bad", "to": "bad", "page": "0", "limit": "999"})
	m7ExpectValidationError(t, "admin payments aggregated filters", w,
		"status|must be one of created, authorized, captured, failed, refunded, partially_refunded",
		"provider|must be one of mock",
		"from|must be a date (YYYY-MM-DD)",
		"to|must be a date (YYYY-MM-DD)",
		"page|must be at least 1",
		"limit|must be between 1 and 100",
	)

	// Inclusive IST calendar-day date filters.
	for _, tc := range []struct {
		name  string
		query urlValues
		want  []string
	}{
		{"from=to Dec 20 IST", urlValues{"from": "2026-12-20", "to": "2026-12-20"}, []string{p1}},
		{"from=to Dec 21 IST", urlValues{"from": "2026-12-21", "to": "2026-12-21"}, []string{p3, p2}},
		{"from Dec 22", urlValues{"from": "2026-12-22"}, []string{p5, p4}},
		{"to Dec 21", urlValues{"to": "2026-12-21"}, []string{p3, p2, p1}},
		{"from Dec 21 to Dec 22", urlValues{"from": "2026-12-21", "to": "2026-12-22"}, []string{p4, p3, p2}},
	} {
		w = m8AdminPaymentsGet(t, app, adminToken, tc.query)
		items, count := m8DecodePaymentListOK(t, "GET admin payments "+tc.name, w)
		if int(count) != len(tc.want) || len(items) != len(tc.want) {
			t.Errorf("%s: count=%d len=%d, want %d", tc.name, count, len(items), len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if items[i].ID != want {
				t.Errorf("%s: items[%d] = %s, want %s", tc.name, i, items[i].ID, want)
			}
		}
	}

	// Pagination for payments.
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "2", "page": "1"})
	items, count = m8DecodePaymentListOK(t, "GET admin payments page 1", w)
	if count != 5 || len(items) != 2 || items[0].ID != p5 || items[1].ID != p4 {
		t.Errorf("page 1 = count %d items %+v, want [p5 p4]", count, items)
	}
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "2", "page": "2"})
	items, count = m8DecodePaymentListOK(t, "GET admin payments page 2", w)
	if count != 5 || len(items) != 2 || items[0].ID != p3 || items[1].ID != p2 {
		t.Errorf("page 2 = count %d items %+v, want [p3 p2]", count, items)
	}
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"limit": "2", "page": "3"})
	items, count = m8DecodePaymentListOK(t, "GET admin payments page 3", w)
	if count != 5 || len(items) != 1 || items[0].ID != p1 {
		t.Errorf("page 3 = count %d items %+v, want [p1]", count, items)
	}

	// GET /admin/refunds default and filters.
	w = m8AdminRefundsGet(t, app, adminToken, nil)
	refunds, meta := m8DecodeAdminRefundsOK(t, "GET admin refunds", w)
	if len(refunds) != 4 || meta.Page != 1 || meta.Limit != 20 || meta.Total != 4 || meta.TotalPages != 1 {
		t.Fatalf("admin refunds len=%d meta=%+v, want 4 rows and page meta {1 20 4 1}", len(refunds), meta)
	}
	wantRefunds := []string{rFull.ID, rPartial.ID, rPendingID.String(), rFailedID.String()}
	for i, want := range wantRefunds {
		if refunds[i].ID != want {
			t.Errorf("admin refunds[%d] = %s, want %s", i, refunds[i].ID, want)
		}
	}

	for _, tc := range []struct {
		status string
		want   []string
	}{
		{"processed", []string{rFull.ID, rPartial.ID}},
		{"pending", []string{rPendingID.String()}},
		{"failed", []string{rFailedID.String()}},
	} {
		w = m8AdminRefundsGet(t, app, adminToken, urlValues{"status": tc.status})
		items, gotMeta := m8DecodeAdminRefundsOK(t, "GET admin refunds status="+tc.status, w)
		if len(items) != len(tc.want) || gotMeta.Total != int64(len(tc.want)) {
			t.Errorf("refund status=%s len=%d total=%d, want %d", tc.status, len(items), gotMeta.Total, len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if items[i].ID != want {
				t.Errorf("refund status=%s items[%d] = %s, want %s", tc.status, i, items[i].ID, want)
			}
		}
	}

	// Pending/failed fixture DTO fields.
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"status": "pending"})
	pendingItems, _ := m8DecodeAdminRefundsOK(t, "GET admin refunds pending detail", w)
	if len(pendingItems) == 1 {
		m6AssertStringPtr(t, "pending refund providerRefundId", pendingItems[0].ProviderRefundID, m6StringPtr("mock_refund_pending_ledger"))
		m6AssertStringPtr(t, "pending refund processedAt", pendingItems[0].ProcessedAt, nil)
		m6AssertStringPtr(t, "pending refund reason", pendingItems[0].Reason, m6StringPtr("pending test"))
		m6AssertInt64(t, "pending refund amount", pendingItems[0].AmountPaise, 50)
	}

	// Refund ledger validation and pagination meta.
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"status": "bogus"})
	m7ExpectValidationError(t, "admin refunds invalid status", w, "status|must be one of pending, processed, failed")
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"page": "0", "limit": "101"})
	m7ExpectValidationError(t, "admin refunds invalid page/limit", w,
		"page|must be at least 1",
		"limit|must be between 1 and 100",
	)
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"limit": "2", "page": "1"})
	refundItems, meta := m8DecodeAdminRefundsOK(t, "GET admin refunds page 1", w)
	if len(refundItems) != 2 || meta.Page != 1 || meta.Limit != 2 || meta.Total != 4 || meta.TotalPages != 2 {
		t.Errorf("refund page 1 len=%d meta=%+v, want 2 rows and {1 2 4 2}", len(refundItems), meta)
	}
	if refundItems[0].ID != rFull.ID || refundItems[1].ID != rPartial.ID {
		t.Errorf("refund page 1 ids = %s, %s", refundItems[0].ID, refundItems[1].ID)
	}
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"limit": "2", "page": "2"})
	refundItems, meta = m8DecodeAdminRefundsOK(t, "GET admin refunds page 2", w)
	if len(refundItems) != 2 || meta.Page != 2 || meta.Total != 4 || meta.TotalPages != 2 {
		t.Errorf("refund page 2 len=%d meta=%+v, want 2 rows and totalPages 2", len(refundItems), meta)
	}
	if refundItems[0].ID != rPendingID.String() || refundItems[1].ID != rFailedID.String() {
		t.Errorf("refund page 2 ids = %s, %s", refundItems[0].ID, refundItems[1].ID)
	}
	w = m8AdminRefundsGet(t, app, adminToken, urlValues{"limit": "2", "page": "3"})
	refundItems, meta = m8DecodeAdminRefundsOK(t, "GET admin refunds page 3", w)
	if len(refundItems) != 0 || meta.Page != 3 || meta.Total != 4 || meta.TotalPages != 2 {
		t.Errorf("refund page 3 len=%d meta=%+v, want 0 rows and totalPages 2", len(refundItems), meta)
	}
}

func TestM8CustomerCancelRefundShared(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m8-cancel@example.com")
	adminToken := m7AdminToken(t, app)

	// Pending-payment cancellation issues no refund and writes no refund audit.
	pendingCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	pendingOrderID := m8ParseUUID(t, "pending order id", pendingCheckout.Order.ID)
	w := m7Do(t, app, http.MethodPost, "/api/v1/orders/"+pendingCheckout.Order.ID+"/cancel", token, map[string]any{"reason": "changed mind"})
	cancelled, _ := m7DecodeOrderOK(t, "cancel pending order", w)
	m6AssertString(t, "pending cancel status", cancelled.Status, "cancelled")
	m6AssertString(t, "pending cancel paymentStatus", cancelled.PaymentStatus, "pending")
	if got := len(m7RefundRows(t, app, pendingOrderID)); got != 0 {
		t.Errorf("pending cancel created refund rows: %d", got)
	}
	payments := m7PaymentRows(t, app, pendingOrderID)
	if len(payments) != 1 || payments[0].Status != "created" {
		t.Errorf("pending cancel changed payment: %+v", payments)
	}
	if got := len(m8AuditRows(t, app, "order.refund")); got != 0 {
		t.Errorf("pending cancel wrote refund audit rows: %d", got)
	}

	// Paid placed order cancellation issues a full processed refund + audit row.
	order, payment, _ := m8PaidOrder(t, app, token)
	orderID := m8ParseUUID(t, "order id", order.ID)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+order.ID+"/cancel", token, map[string]any{"reason": "  changed mind  "})
	cancelled, _ = m7DecodeOrderOK(t, "cancel paid order", w)
	m6AssertString(t, "paid cancel status", cancelled.Status, "cancelled")
	m6AssertString(t, "paid cancel paymentStatus", cancelled.PaymentStatus, "refunded")
	m6AssertStringPtr(t, "paid cancel placedAt preserved", cancelled.PlacedAt, order.PlacedAt)
	m6AssertStringPtr(t, "paid cancel eta preserved", cancelled.EstimatedDeliveryAt, order.EstimatedDeliveryAt)
	m6AssertStringPtr(t, "paid cancel reason", cancelled.CancellationReason, m6StringPtr("changed mind"))

	refunds := m7RefundRows(t, app, orderID)
	if len(refunds) != 1 {
		t.Fatalf("cancel refund rows = %d, want 1", len(refunds))
	}
	m6AssertString(t, "cancel refund status", refunds[0].Status, "processed")
	m6AssertInt64(t, "cancel refund amount", refunds[0].AmountPaise, order.TotalPaise)
	if !refunds[0].ProviderRefundID.Valid || !strings.HasPrefix(refunds[0].ProviderRefundID.String, "mock_refund_") {
		t.Errorf("cancel refund provider_refund_id = %+v, want mock_refund_<uuid>", refunds[0].ProviderRefundID)
	}
	if !refunds[0].CreatedByUserID.Valid || refunds[0].CreatedByUserID.UUID != userID {
		t.Errorf("cancel refund created_by = %+v, want user %s", refunds[0].CreatedByUserID, userID)
	}
	if !refunds[0].Reason.Valid || refunds[0].Reason.String != "changed mind" {
		t.Errorf("cancel refund reason = %+v, want changed mind", refunds[0].Reason)
	}
	if !refunds[0].ProcessedAt.Valid {
		t.Errorf("cancel refund processed_at is null")
	}
	m6AssertString(t, "payment status after cancel refund", m7PaymentRows(t, app, orderID)[0].Status, "refunded")

	audits := m8AuditRows(t, app, "order.refund")
	if len(audits) != 1 {
		t.Fatalf("refund audit rows = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.ActorUserID == nil || *audit.ActorUserID != userID {
		t.Errorf("cancel audit actor = %v, want user %s", audit.ActorUserID, userID)
	}
	if audit.EntityType == nil || *audit.EntityType != "order" || audit.EntityID == nil || *audit.EntityID != order.ID {
		t.Errorf("cancel audit entity = %v/%v, want order/%s", audit.EntityType, audit.EntityID, order.ID)
	}
	if audit.Metadata["source"] != "customer_cancel" ||
		audit.Metadata["refundId"] != refunds[0].ID.String() ||
		audit.Metadata["paymentId"] != payment.ID ||
		audit.Metadata["amountPaise"] != float64(order.TotalPaise) ||
		audit.Metadata["orderPaymentStatus"] != "refunded" ||
		audit.Metadata["reason"] != "changed mind" {
		t.Errorf("cancel audit metadata = %v", audit.Metadata)
	}

	// Confirmed order cancellation also refunds fully.
	confirmedOrder, _, _ := m8PaidOrder(t, app, token)
	confirmedOrderID := m8ParseUUID(t, "confirmed order id", confirmedOrder.ID)
	if _, err := m7TransitionApply(t, app, confirmedOrderID, orders.StatusConfirmed, nil, nil); err != nil {
		t.Fatalf("transition placed->confirmed: %v", err)
	}
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+confirmedOrder.ID+"/cancel", token, map[string]any{})
	cancelled, _ = m7DecodeOrderOK(t, "cancel confirmed order", w)
	m6AssertString(t, "confirmed cancel status", cancelled.Status, "cancelled")
	m6AssertString(t, "confirmed cancel paymentStatus", cancelled.PaymentStatus, "refunded")
	if got := len(m7RefundRows(t, app, confirmedOrderID)); got != 1 {
		t.Errorf("confirmed cancel refund rows = %d, want 1", got)
	}

	// After an admin partial refund, customer cancel refunds only the remainder.
	partialOrder, _, _ := m8PaidOrder(t, app, token)
	partialOrderID := m8ParseUUID(t, "partial order id", partialOrder.ID)
	m8AdminRefundOK(t, app, adminToken, partialOrder.ID, map[string]any{"amountPaise": 100})
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+partialOrder.ID+"/cancel", token, map[string]any{"reason": "cancel after partial"})
	cancelled, _ = m7DecodeOrderOK(t, "cancel partially refunded order", w)
	m6AssertString(t, "partial cancel paymentStatus", cancelled.PaymentStatus, "refunded")
	partialRefunds := m7RefundRows(t, app, partialOrderID)
	var sum int64
	for _, r := range partialRefunds {
		if r.Status == "processed" {
			sum += r.AmountPaise
		}
	}
	m6AssertInt64(t, "partial cancel processed sum", sum, partialOrder.TotalPaise)
	// The customer cancel audit row records the remaining amount; the earlier
	// admin partial refund audit row is preserved alongside it.
	latestAudit := m8AuditRows(t, app, "order.refund")
	foundCancelAudit := false
	for _, a := range latestAudit {
		if a.EntityID != nil && *a.EntityID == partialOrder.ID && a.Metadata["source"] == "customer_cancel" {
			foundCancelAudit = true
			if a.Metadata["amountPaise"] != float64(partialOrder.TotalPaise-100) {
				t.Errorf("partial cancel audit metadata = %v", a.Metadata)
			}
		}
	}
	if !foundCancelAudit {
		t.Errorf("missing customer cancel audit row for partial order %s", partialOrder.ID)
	}

	// Cancellation after preparation starts is rejected with no refund.
	prepOrder, _, _ := m8PaidOrder(t, app, token)
	prepOrderID := m8ParseUUID(t, "prep order id", prepOrder.ID)
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusConfirmed, nil, nil); err != nil {
		t.Fatalf("transition placed->confirmed: %v", err)
	}
	if _, err := m7TransitionApply(t, app, prepOrderID, orders.StatusPreparing, nil, nil); err != nil {
		t.Fatalf("transition confirmed->preparing: %v", err)
	}
	before := m7CountRows(t, app)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+prepOrder.ID+"/cancel", token, map[string]any{})
	m7ExpectError(t, "cancel preparing", w, http.StatusUnprocessableEntity, response.CodeInvalidState, "order cannot be cancelled in its current state")
	m7AssertCountsEqual(t, "cancel preparing counts", m7CountRows(t, app), before)
}
