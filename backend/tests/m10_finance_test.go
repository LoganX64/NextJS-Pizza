package tests

import (
	"net/http"
	"testing"
)

func TestM10AdminFinanceViewsEndToEnd(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-finance@example.com")
	adminToken := m7AdminToken(t, app)

	order1, payment1, _ := m8PaidOrder(t, app, customerToken)
	order2, payment2, _ := m8PaidOrder(t, app, customerToken)
	order3, payment3, _ := m8PaidOrder(t, app, customerToken)

	// Payment ledger lists every captured payment newest first.
	payments, total := m8DecodePaymentListOK(t, "admin payments default", m8AdminPaymentsGet(t, app, adminToken, nil))
	if total != 3 || len(payments) != 3 {
		t.Fatalf("admin payments total=%d len=%d, want 3", total, len(payments))
	}
	if payments[0].ID != payment3.ID || payments[1].ID != payment2.ID || payments[2].ID != payment1.ID {
		t.Errorf("admin payments order = %s,%s,%s, want %s,%s,%s",
			payments[0].ID, payments[1].ID, payments[2].ID, payment3.ID, payment2.ID, payment1.ID)
	}
	for _, p := range payments {
		if p.Status != "captured" || p.Provider != "mock" {
			t.Errorf("admin payments default entry = %+v, want captured mock", p)
		}
	}
	payments, total = m8DecodePaymentListOK(t, "admin payments provider filter", m8AdminPaymentsGet(t, app, adminToken, urlValues{"provider": "mock"}))
	if total != 3 || len(payments) != 3 {
		t.Errorf("admin payments provider=mock total=%d len=%d, want 3/3", total, len(payments))
	}

	// #59 payment-status correction: updates orders.payment_status + audit only.
	order1ID := m8ParseUUID(t, "order1 id", order1.ID)
	paymentsBefore := m7PaymentRows(t, app, order1ID)
	w := m8AdminPaymentStatusDo(t, app, adminToken, order1.ID, map[string]any{
		"paymentStatus": "authorized",
		"note":          "  manual reconciliation  ",
	})
	corrected, _ := m7DecodeOrderOK(t, "admin payment-status correction", w)
	m6AssertString(t, "corrected order paymentStatus", corrected.PaymentStatus, "authorized")
	m6AssertString(t, "corrected order status", corrected.Status, "placed")
	if got := m7PaymentRows(t, app, order1ID); len(got) != len(paymentsBefore) || got[0].Status != "captured" {
		t.Errorf("payment rows changed by payment-status correction: %+v", got)
	}
	if got := m7RefundRows(t, app, order1ID); len(got) != 0 {
		t.Errorf("payment-status correction created refunds: %+v", got)
	}
	audits := m8AuditRows(t, app, "order.payment_status.update")
	if len(audits) != 1 || audits[0].Metadata["from"] != "paid" ||
		audits[0].Metadata["to"] != "authorized" || audits[0].Metadata["note"] != "manual reconciliation" {
		t.Errorf("payment-status audit rows = %+v", audits)
	}
	detail := m10DecodeData[m10AdminOrderDetail](t, "admin order detail after correction", m10OrderDetailGet(t, app, adminToken, order1.ID), http.StatusOK)
	if detail.PaymentStatus != "authorized" || len(detail.Payments) != 1 || detail.Payments[0].Status != "captured" {
		t.Errorf("admin detail after payment correction = paymentStatus %q payments %+v", detail.PaymentStatus, detail.Payments)
	}

	// #58 admin cancellation issues a full refund visible in the refund ledger.
	w = m10OrderStatusDo(t, app, adminToken, order2.ID, map[string]any{"status": "cancelled", "note": "finance test cancel"})
	m10DecodeData[m7Order](t, "admin cancel for finance view", w, http.StatusOK)

	// #60 direct admin partial refund remains available under the admin group.
	partial := m8AdminRefundOK(t, app, adminToken, order3.ID, map[string]any{
		"amountPaise": 100,
		"reason":      "goodwill",
	})

	refunds, meta := m8DecodeAdminRefundsOK(t, "admin refunds default", m8AdminRefundsGet(t, app, adminToken, nil))
	if len(refunds) != 2 || meta.Total != 2 {
		t.Fatalf("admin refunds = %d meta=%+v, want 2", len(refunds), meta)
	}
	byOrder := map[string]m8Refund{}
	for _, refund := range refunds {
		byOrder[refund.OrderID] = refund
	}
	full, ok := byOrder[order2.ID]
	if !ok || full.Status != "processed" || full.AmountPaise != order2.TotalPaise || full.ProviderRefundID == nil {
		t.Errorf("full admin cancel refund = %+v (found=%v), want processed full for order2", full, ok)
	}
	part, ok := byOrder[order3.ID]
	if !ok || part.ID != partial.ID || part.Status != "processed" || part.AmountPaise != 100 || part.Reason == nil || *part.Reason != "goodwill" {
		t.Errorf("partial admin refund = %+v (found=%v), want processed 100 goodwill", part, ok)
	}
	processed, processedMeta := m8DecodeAdminRefundsOK(t, "admin refunds processed", m8AdminRefundsGet(t, app, adminToken, urlValues{"status": "processed"}))
	if len(processed) != 2 || processedMeta.Total != 2 {
		t.Errorf("admin refunds status=processed = %d meta=%+v, want 2", len(processed), processedMeta)
	}
	pending, pendingMeta := m8DecodeAdminRefundsOK(t, "admin refunds pending", m8AdminRefundsGet(t, app, adminToken, urlValues{"status": "pending"}))
	if len(pending) != 0 || pendingMeta.Total != 0 {
		t.Errorf("admin refunds status=pending = %d meta=%+v, want 0", len(pending), pendingMeta)
	}

	// Refund ledger entries are also inspectable via the audit trail (#92).
	refundAudits, auditMeta := m10DecodeList[m10AuditLog](t, "audit refund entries", m10AuditLogsGet(t, app, adminToken, urlValues{"action": "order.refund"}))
	if int(auditMeta.Total) != 2 || len(refundAudits) != 2 {
		t.Errorf("audit action=order.refund = %d meta=%+v, want 2", len(refundAudits), auditMeta)
	}

	// Payment ledger reflects the admin cancellation/payment refund state.
	refunded, refundedTotal := m8DecodePaymentListOK(t, "admin payments refunded", m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": "refunded"}))
	if refundedTotal != 1 || len(refunded) != 1 || refunded[0].ID != payment2.ID {
		t.Errorf("admin payments status=refunded = total %d %+v, want payment2 %s", refundedTotal, refunded, payment2.ID)
	}
}
