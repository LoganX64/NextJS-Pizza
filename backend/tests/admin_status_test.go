//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func m10HistoryEntry(t *testing.T, label string, order m7Order, toStatus string) m7HistoryEntry {
	t.Helper()
	var found *m7HistoryEntry
	for i := range order.StatusHistory {
		if order.StatusHistory[i].ToStatus == toStatus {
			found = &order.StatusHistory[i]
		}
	}
	if found == nil {
		t.Fatalf("%s: no statusHistory entry with toStatus=%q in %+v", label, toStatus, order.StatusHistory)
	}
	return *found
}

func m10AuditRowsForEntity(t *testing.T, app *m3App, action, entityID string) []m8AuditRow {
	t.Helper()
	var out []m8AuditRow
	for _, row := range m8AuditRows(t, app, action) {
		if row.EntityID != nil && *row.EntityID == entityID {
			out = append(out, row)
		}
	}
	return out
}

func TestM10AdminOrderStatusValidationAndGuards(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-status-validation@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	order, _, _ := m8PaidOrder(t, app, customerToken)
	pending, _, _ := m7CheckoutOK(t, app, customerToken, m7BaseCheckoutBody())
	if pending.Order.Status != "pending_payment" {
		t.Fatalf("pending order status = %q", pending.Order.Status)
	}

	// Strict JSON body handling.
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"no body", nil},
		{"empty body", ""},
		{"malformed", `{"status":`},
		{"array", `[]`},
		{"unknown field", `{"status":"confirmed","priority":"high"}`},
		{"trailing json", `{"status":"confirmed"}{"status":"cancelled"}`},
		{"wrong type status", `{"status":5}`},
		{"wrong type note", `{"status":"confirmed","note":12}`},
	} {
		w := m10OrderStatusDo(t, app, adminToken, order.ID, tc.body)
		m7ExpectInvalidBody(t, "admin status "+tc.label, w)
	}

	// Field validation.
	for _, tc := range []struct {
		label string
		body  any
		want  string
	}{
		{"missing status", map[string]any{}, "status|is required"},
		{"blank status", map[string]any{"status": "   "}, "status|is required"},
		{"unknown status", map[string]any{"status": "shipped"}, "status|must be one of pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled"},
		{"note too long", map[string]any{"status": "cancelled", "note": strings.Repeat("n", 501)}, "note|must be at most 500 characters"},
	} {
		w := m10OrderStatusDo(t, app, adminToken, order.ID, tc.body)
		m7ExpectValidationError(t, "admin status "+tc.label, w, tc.want)
	}

	// 404 for malformed id, unknown id and unpaid pending_payment orders.
	for _, tc := range []struct{ label, id string }{
		{"malformed", "not-a-uuid"},
		{"unknown", uuid.NewString()},
		{"pending payment", pending.Order.ID},
	} {
		w := m10OrderStatusDo(t, app, adminToken, tc.id, map[string]any{"status": "confirmed"})
		m8ExpectNotFound(t, "admin status "+tc.label, w, "order not found")
	}

	// Invalid state transition returns 422 and writes nothing.
	before := m7CountRows(t, app)
	w := m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "preparing"})
	m8ExpectInvalidState(t, "placed -> preparing", w, "order status transition is not allowed")
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "delivered"})
	m8ExpectInvalidState(t, "placed -> delivered", w, "order status transition is not allowed")
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "placed"})
	m8ExpectInvalidState(t, "placed -> placed", w, "order status transition is not allowed")
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "pending_payment"})
	m8ExpectInvalidState(t, "placed -> pending_payment", w, "order status transition is not allowed")
	after := m7CountRows(t, app)
	if after != before {
		t.Errorf("invalid transitions changed row counts: before=%+v after=%+v", before, after)
	}
	if rows := m8AuditRows(t, app, "order.status.update"); len(rows) != 0 {
		t.Errorf("invalid transitions wrote audit rows: %+v", rows)
	}
	if row := m7OrderByID(t, app, m8ParseUUID(t, "order id", order.ID)); row.Status != "placed" {
		t.Errorf("order status after invalid transitions = %q, want placed", row.Status)
	}

	_ = adminID
}

func TestM10AdminOrderStatusLifecycleAuditAndHistory(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-status-lifecycle@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	order, _, _ := m8PaidOrder(t, app, customerToken)

	// placed -> confirmed with trimmed note.
	w := m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{
		"status": "confirmed",
		"note":   "  packed with care  ",
	})
	confirmed := m10DecodeData[m7Order](t, "placed -> confirmed", w, http.StatusOK)
	m6AssertString(t, "confirmed status", confirmed.Status, "confirmed")
	if confirmed.ConfirmedAt == nil {
		t.Fatalf("confirmedAt is null")
	}
	if confirmed.PaymentStatus != "paid" {
		t.Errorf("paymentStatus after confirm = %q, want paid", confirmed.PaymentStatus)
	}
	entry := m10HistoryEntry(t, "confirmed", confirmed, "confirmed")
	if entry.FromStatus == nil || *entry.FromStatus != "placed" {
		t.Errorf("confirmed history from = %v, want placed", entry.FromStatus)
	}
	if entry.Note == nil || *entry.Note != "packed with care" {
		t.Errorf("confirmed history note = %v, want trimmed note", entry.Note)
	}
	if entry.ChangedByUserID == nil || *entry.ChangedByUserID != adminID.String() {
		t.Errorf("confirmed history changedBy = %v, want %s", entry.ChangedByUserID, adminID)
	}

	statusAudits := m10AuditRowsForEntity(t, app, "order.status.update", order.ID)
	if len(statusAudits) != 1 {
		t.Fatalf("status audit rows after confirm = %d, want 1", len(statusAudits))
	}
	audit := statusAudits[0]
	if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
		t.Errorf("confirm audit actor = %v, want %s", audit.ActorUserID, adminID)
	}
	if audit.EntityType == nil || *audit.EntityType != "order" {
		t.Errorf("confirm audit entityType = %v, want order", audit.EntityType)
	}
	if audit.Metadata["from"] != "placed" || audit.Metadata["to"] != "confirmed" || audit.Metadata["note"] != "packed with care" {
		t.Errorf("confirm audit metadata = %v", audit.Metadata)
	}

	// confirmed -> preparing with a blank note stores null.
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{
		"status": "preparing",
		"note":   "   ",
	})
	preparing := m10DecodeData[m7Order](t, "confirmed -> preparing", w, http.StatusOK)
	m6AssertString(t, "preparing status", preparing.Status, "preparing")
	entry = m10HistoryEntry(t, "preparing", preparing, "preparing")
	if entry.FromStatus == nil || *entry.FromStatus != "confirmed" {
		t.Errorf("preparing history from = %v, want confirmed", entry.FromStatus)
	}
	if entry.Note != nil {
		t.Errorf("preparing history note = %q, want nil for blank note", *entry.Note)
	}
	statusAudits = m10AuditRowsForEntity(t, app, "order.status.update", order.ID)
	if len(statusAudits) != 2 {
		t.Fatalf("status audit rows after preparing = %d, want 2", len(statusAudits))
	}
	latest := statusAudits[1]
	if latest.Metadata["from"] != "confirmed" || latest.Metadata["to"] != "preparing" || latest.Metadata["note"] != nil {
		t.Errorf("preparing audit metadata = %v", latest.Metadata)
	}

	// Cancel after preparation is refused with 422 and no refund.
	refundsBefore := m7CountRows(t, app).Refunds
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "cancelled", "note": "too late"})
	m8ExpectInvalidState(t, "cancel after preparing", w, "order cannot be cancelled after preparation has started")
	if got := m7CountRows(t, app).Refunds; got != refundsBefore {
		t.Errorf("cancel after preparing changed refund count: %d -> %d", refundsBefore, got)
	}
	// Other forward skips are refused.
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "delivered"})
	m8ExpectInvalidState(t, "preparing -> delivered", w, "order status transition is not allowed")

	// preparing -> out_for_delivery -> delivered.
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "out_for_delivery", "note": "rider assigned"})
	out := m10DecodeData[m7Order](t, "preparing -> out_for_delivery", w, http.StatusOK)
	m6AssertString(t, "out_for_delivery status", out.Status, "out_for_delivery")
	if out.EstimatedDeliveryAt == nil {
		t.Errorf("estimatedDeliveryAt is null after out_for_delivery")
	}

	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "delivered"})
	delivered := m10DecodeData[m7Order](t, "out_for_delivery -> delivered", w, http.StatusOK)
	m6AssertString(t, "delivered status", delivered.Status, "delivered")
	if delivered.DeliveredAt == nil {
		t.Errorf("deliveredAt is null after delivered")
	}
	entry = m10HistoryEntry(t, "delivered", delivered, "delivered")
	if entry.FromStatus == nil || *entry.FromStatus != "out_for_delivery" {
		t.Errorf("delivered history from = %v, want out_for_delivery", entry.FromStatus)
	}

	// Terminal state cannot transition anywhere.
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "cancelled"})
	m8ExpectInvalidState(t, "delivered -> cancelled", w, "order cannot be cancelled after preparation has started")
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{"status": "preparing"})
	m8ExpectInvalidState(t, "delivered -> preparing", w, "order status transition is not allowed")

	statusAudits = m10AuditRowsForEntity(t, app, "order.status.update", order.ID)
	if len(statusAudits) != 4 {
		t.Fatalf("status audit rows after lifecycle = %d, want 4", len(statusAudits))
	}
	for i, want := range [][2]string{{"placed", "confirmed"}, {"confirmed", "preparing"}, {"preparing", "out_for_delivery"}, {"out_for_delivery", "delivered"}} {
		got := statusAudits[i]
		if got.Metadata["from"] != want[0] || got.Metadata["to"] != want[1] {
			t.Errorf("status audit[%d] metadata = %v, want %s -> %s", i, got.Metadata, want[0], want[1])
		}
	}
	if refundRows := m7RefundRows(t, app, m8ParseUUID(t, "order id", order.ID)); len(refundRows) != 0 {
		t.Errorf("lifecycle without cancel created refunds: %+v", refundRows)
	}
	if refundAudits := m10AuditRowsForEntity(t, app, "order.refund", order.ID); len(refundAudits) != 0 {
		t.Errorf("lifecycle without cancel wrote refund audits: %+v", refundAudits)
	}
}

func TestM10AdminCancelRefundsBeforePreparation(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-status-cancel@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	// --- Cancel from placed with note ---
	order1, payment1, _ := m8PaidOrder(t, app, customerToken)
	order1ID := m8ParseUUID(t, "order1 id", order1.ID)
	w := m10OrderStatusDo(t, app, adminToken, order1.ID, map[string]any{
		"status": "cancelled",
		"note":   "  customer called to cancel  ",
	})
	cancelled1 := m10DecodeData[m7Order](t, "cancel from placed", w, http.StatusOK)
	m6AssertString(t, "cancelled1 status", cancelled1.Status, "cancelled")
	m6AssertString(t, "cancelled1 paymentStatus", cancelled1.PaymentStatus, "refunded")
	if cancelled1.CancelledAt == nil {
		t.Errorf("cancelledAt is null after cancel")
	}
	if cancelled1.CancellationReason == nil || *cancelled1.CancellationReason != "customer called to cancel" {
		t.Errorf("cancellationReason = %v, want trimmed note", cancelled1.CancellationReason)
	}
	if cancelled1.ConfirmedAt != nil {
		t.Errorf("confirmedAt = %v, want nil for placed cancel", cancelled1.ConfirmedAt)
	}
	entry := m10HistoryEntry(t, "cancel from placed", cancelled1, "cancelled")
	if entry.FromStatus == nil || *entry.FromStatus != "placed" {
		t.Errorf("cancel history from = %v, want placed", entry.FromStatus)
	}
	if entry.Note == nil || *entry.Note != "customer called to cancel" {
		t.Errorf("cancel history note = %v, want trimmed note", entry.Note)
	}
	if entry.ChangedByUserID == nil || *entry.ChangedByUserID != adminID.String() {
		t.Errorf("cancel history changedBy = %v, want %s", entry.ChangedByUserID, adminID)
	}

	refunds1 := m7RefundRows(t, app, order1ID)
	if len(refunds1) != 1 {
		t.Fatalf("refunds after cancel from placed = %d, want 1", len(refunds1))
	}
	refund1 := refunds1[0]
	if refund1.Status != "processed" || refund1.AmountPaise != order1.TotalPaise {
		t.Errorf("refund1 = status %q amount %d, want processed/%d", refund1.Status, refund1.AmountPaise, order1.TotalPaise)
	}
	if !refund1.Reason.Valid || refund1.Reason.String != "customer called to cancel" {
		t.Errorf("refund1 reason = %+v, want trimmed note", refund1.Reason)
	}
	if !refund1.CreatedByUserID.Valid || refund1.CreatedByUserID.UUID != adminID {
		t.Errorf("refund1 createdBy = %+v, want admin", refund1.CreatedByUserID)
	}
	if !refund1.ProcessedAt.Valid || !refund1.ProviderRefundID.Valid {
		t.Errorf("refund1 is missing processedAt/providerRefundId: %+v", refund1)
	}
	payments1 := m7PaymentRows(t, app, order1ID)
	if len(payments1) != 1 || payments1[0].Status != "refunded" {
		t.Errorf("payments1 after cancel = %+v, want one refunded payment", payments1)
	}

	refundAudits1 := m10AuditRowsForEntity(t, app, "order.refund", order1.ID)
	if len(refundAudits1) != 1 {
		t.Fatalf("refund audit rows for order1 = %d, want 1", len(refundAudits1))
	}
	refundAudit := refundAudits1[0]
	if refundAudit.ActorUserID == nil || *refundAudit.ActorUserID != adminID {
		t.Errorf("refund audit actor = %v, want %s", refundAudit.ActorUserID, adminID)
	}
	if refundAudit.EntityType == nil || *refundAudit.EntityType != "order" {
		t.Errorf("refund audit entityType = %v, want order", refundAudit.EntityType)
	}
	metadata := refundAudit.Metadata
	if metadata["source"] != "admin_cancel" || metadata["refundId"] != refund1.ID.String() ||
		metadata["paymentId"] != payment1.ID || metadata["orderPaymentStatus"] != "refunded" ||
		metadata["reason"] != "customer called to cancel" {
		t.Errorf("refund audit metadata = %v", metadata)
	}
	if amount, ok := metadata["amountPaise"].(float64); !ok || int64(amount) != order1.TotalPaise {
		t.Errorf("refund audit amountPaise = %v, want %d", metadata["amountPaise"], order1.TotalPaise)
	}
	statusAudits1 := m10AuditRowsForEntity(t, app, "order.status.update", order1.ID)
	if len(statusAudits1) != 1 || statusAudits1[0].Metadata["from"] != "placed" ||
		statusAudits1[0].Metadata["to"] != "cancelled" || statusAudits1[0].Metadata["note"] != "customer called to cancel" {
		t.Errorf("cancel status audits = %+v", statusAudits1)
	}

	// --- Cancel from confirmed without note ---
	order2, _, _ := m8PaidOrder(t, app, customerToken)
	w = m10OrderStatusDo(t, app, adminToken, order2.ID, map[string]any{"status": "confirmed"})
	m10DecodeData[m7Order](t, "confirm order2", w, http.StatusOK)
	w = m10OrderStatusDo(t, app, adminToken, order2.ID, map[string]any{"status": "cancelled"})
	cancelled2 := m10DecodeData[m7Order](t, "cancel from confirmed", w, http.StatusOK)
	m6AssertString(t, "cancelled2 status", cancelled2.Status, "cancelled")
	m6AssertString(t, "cancelled2 paymentStatus", cancelled2.PaymentStatus, "refunded")
	if cancelled2.CancellationReason != nil {
		t.Errorf("cancellationReason without note = %q, want nil", *cancelled2.CancellationReason)
	}
	refunds2 := m7RefundRows(t, app, m8ParseUUID(t, "order2 id", order2.ID))
	if len(refunds2) != 1 || refunds2[0].Status != "processed" || refunds2[0].AmountPaise != order2.TotalPaise {
		t.Errorf("refunds2 = %+v, want one full processed refund", refunds2)
	}
	if refunds2[0].Reason.Valid {
		t.Errorf("refund2 reason = %q, want NULL without note", refunds2[0].Reason.String)
	}
	refundAudits2 := m10AuditRowsForEntity(t, app, "order.refund", order2.ID)
	if len(refundAudits2) != 1 {
		t.Fatalf("refund audit rows for order2 = %d, want 1", len(refundAudits2))
	}
	if _, hasReason := refundAudits2[0].Metadata["reason"]; hasReason {
		t.Errorf("refund2 audit metadata unexpectedly has reason: %v", refundAudits2[0].Metadata)
	}
	if refundAudits2[0].Metadata["source"] != "admin_cancel" {
		t.Errorf("refund2 audit source = %v, want admin_cancel", refundAudits2[0].Metadata["source"])
	}
	statusAudits2 := m10AuditRowsForEntity(t, app, "order.status.update", order2.ID)
	if len(statusAudits2) != 2 {
		t.Fatalf("status audit rows for order2 = %d, want 2", len(statusAudits2))
	}
	cancelAudit2 := statusAudits2[1]
	if cancelAudit2.Metadata["from"] != "confirmed" || cancelAudit2.Metadata["to"] != "cancelled" || cancelAudit2.Metadata["note"] != nil {
		t.Errorf("order2 cancel audit metadata = %v", cancelAudit2.Metadata)
	}
}

func TestM10AdminCancelRefundProviderFailureAndRetry(t *testing.T) {
	app, faulty := m8NewAppWithGateway(t)
	_, customerToken := m7NewUser(t, app, "m10-status-fail@example.com")
	adminToken := m7AdminToken(t, app)
	order, payment, _ := m8PaidOrder(t, app, customerToken)
	orderID := m8ParseUUID(t, "order id", order.ID)

	historyBefore := len(m7HistoryRowList(t, app, orderID))
	faulty.setFailRefund(true)
	w := m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{
		"status": "cancelled",
		"note":   "provider down",
	})
	m7ExpectError(t, "admin cancel provider failure", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")

	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order status after failed cancel", row.Status, "placed")
	m6AssertString(t, "order payment status after failed cancel", row.PaymentStatus, "paid")
	if row.CancellationReason.Valid {
		t.Errorf("cancellationReason after failed cancel = %q, want NULL", row.CancellationReason.String)
	}
	if row.CancelledAt.Valid {
		t.Errorf("cancelledAt after failed cancel is set")
	}
	refunds := m7RefundRows(t, app, orderID)
	if len(refunds) != 1 {
		t.Fatalf("refunds after provider failure = %d, want 1 failed row", len(refunds))
	}
	failed := refunds[0]
	if failed.Status != "failed" || failed.AmountPaise != order.TotalPaise || !failed.Reason.Valid || failed.Reason.String != "provider down" {
		t.Errorf("failed refund = %+v, want failed full amount with reason", failed)
	}
	if failed.ProcessedAt.Valid || failed.ProviderRefundID.Valid {
		t.Errorf("failed refund set processedAt/providerRefundId: %+v", failed)
	}
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 || payments[0].ID != m8ParseUUID(t, "payment id", payment.ID) || payments[0].Status != "captured" {
		t.Errorf("payment after failed cancel = %+v, want captured", payments)
	}
	if rows := m10AuditRowsForEntity(t, app, "order.refund", order.ID); len(rows) != 0 {
		t.Errorf("failed cancel wrote refund audit: %+v", rows)
	}
	if rows := m10AuditRowsForEntity(t, app, "order.status.update", order.ID); len(rows) != 0 {
		t.Errorf("failed cancel wrote status audit: %+v", rows)
	}
	if history := m7HistoryRowList(t, app, orderID); len(history) != historyBefore {
		t.Errorf("history rows after failed cancel = %d, want unchanged %d", len(history), historyBefore)
	}

	// Retry succeeds once the provider recovers.
	faulty.setFailRefund(false)
	w = m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{
		"status": "cancelled",
		"note":   "provider down",
	})
	cancelled := m10DecodeData[m7Order](t, "admin cancel retry", w, http.StatusOK)
	m6AssertString(t, "retry cancelled status", cancelled.Status, "cancelled")
	m6AssertString(t, "retry paymentStatus", cancelled.PaymentStatus, "refunded")
	if cancelled.CancellationReason == nil || *cancelled.CancellationReason != "provider down" {
		t.Errorf("retry cancellationReason = %v, want provider down", cancelled.CancellationReason)
	}
	processed := 0
	for _, refund := range m7RefundRows(t, app, orderID) {
		if refund.Status == "processed" && refund.AmountPaise == order.TotalPaise {
			processed++
		}
	}
	if processed != 1 {
		t.Errorf("processed full refunds after retry = %d, want 1", processed)
	}
	if rows := m10AuditRowsForEntity(t, app, "order.refund", order.ID); len(rows) != 1 {
		t.Errorf("refund audit rows after retry = %d, want 1", len(rows))
	}
	if rows := m10AuditRowsForEntity(t, app, "order.status.update", order.ID); len(rows) != 1 {
		t.Errorf("status audit rows after retry = %d, want 1", len(rows))
	}
}
