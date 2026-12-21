//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func m9AssertTemplateCount(t *testing.T, app *m3App, template string, want int) {
	t.Helper()
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(template)); got != want {
		t.Errorf("%s message count = %d, want %d (all=%d)", template, got, want, len(app.notifier.Messages()))
	}
}

func TestM9NotificationsCheckoutAndOrderEmails(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m9-order-email@example.com")
	ctx := context.Background()

	// Checkout in pending_payment sends no order email.
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order id", order.ID)
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 0)

	// An explicit pending_payment event is ignored as well.
	app.server.Notifications().EmitOrderEvent(ctx, orders.OrderEvent{
		Type:        orders.EventOrderStatusChanged,
		OrderID:     orderID,
		OrderNumber: order.OrderNumber,
		UserID:      userID,
		FromStatus:  orders.StatusPendingPayment,
		ToStatus:    orders.StatusPendingPayment,
		OccurredAt:  time.Now().UTC(),
	})
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 0)

	// Payment capture via verify sends exactly one placed email.
	intent := m8CreateIntentOK(t, app, token, order.ID)
	verifyBody := map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_m9_1",
		"signature":         "mock",
	}
	w := m8VerifyDo(t, app, token, order.ID, verifyBody)
	m8DecodeOrderPaymentOK(t, "verify order 1", w)

	placed := app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 1)
	msg := placed[0]
	m6AssertString(t, "placed to", msg.To, "m9-order-email@example.com")
	m6AssertString(t, "placed fullName", msg.FullName, "Test Customer")
	if !msg.OrderSet {
		t.Errorf("placed message missing order data")
	}
	m6AssertString(t, "placed order number", msg.Order.OrderNumber, order.OrderNumber)
	m6AssertInt64(t, "placed subtotal", msg.Order.SubtotalPaise, order.SubtotalPaise)
	m6AssertInt64(t, "placed delivery fee", msg.Order.DeliveryFeePaise, order.DeliveryFeePaise)
	m6AssertInt64(t, "placed discount", msg.Order.DiscountPaise, order.DiscountPaise)
	m6AssertInt64(t, "placed tax", msg.Order.TaxPaise, order.TaxPaise)
	m6AssertInt64(t, "placed total", msg.Order.TotalPaise, order.TotalPaise)
	m6AssertString(t, "placed currency", msg.Order.Currency, order.Currency)
	if len(msg.Order.Items) != len(order.Items) {
		t.Fatalf("placed items len = %d, want %d", len(msg.Order.Items), len(order.Items))
	}
	for i := range order.Items {
		m6AssertString(t, fmt.Sprintf("placed item[%d] name", i), msg.Order.Items[i].Name, order.Items[i].Name)
		if msg.Order.Items[i].Quantity != order.Items[i].Quantity {
			t.Errorf("placed item[%d] quantity = %d, want %d", i, msg.Order.Items[i].Quantity, order.Items[i].Quantity)
		}
		m6AssertInt64(t, fmt.Sprintf("placed item[%d] line total", i), msg.Order.Items[i].LineTotalPaise, order.Items[i].LineTotalPaise)
	}
	if msg.Order.EstimatedDeliveryAt == nil {
		t.Errorf("placed email estimatedDeliveryAt = nil, want timestamp")
	} else if order.EstimatedDeliveryAt != nil {
		eta := m7ParseTime(t, "order estimatedDeliveryAt", *order.EstimatedDeliveryAt)
		m3TimeWithin(t, *msg.Order.EstimatedDeliveryAt, eta, time.Second, "placed email eta")
	}
	m6AssertStringPtr(t, "placed cancellationReason", msg.Order.CancellationReason, nil)
	m6AssertInt64(t, "placed refundAmountPaise", msg.Order.RefundAmountPaise, 0)
	m6AssertStringPtr(t, "placed refundReason", msg.Order.RefundReason, nil)

	// Verify replay and duplicate captured webhooks do not resend.
	w = m8VerifyDo(t, app, token, order.ID, verifyBody)
	if w.Code != http.StatusOK {
		t.Fatalf("verify replay: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	dupRaw := m8WebhookEvent(t, "evt_m9_dup_capture", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_m9_1",
		"amountPaise":       order.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "captured webhook after verify", m8SendWebhook(t, app, dupRaw))
	m8ExpectWebhookAck(t, "duplicate captured webhook", m8SendWebhook(t, app, dupRaw))
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 1)

	// A second order captured through a signed webhook sends a second placed email.
	checkout2, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order2 := checkout2.Order
	intent2 := m8CreateIntentOK(t, app, token, order2.ID)
	raw2 := m8WebhookEvent(t, "evt_m9_captured_2", gateway.EventPaymentCaptured, map[string]any{
		"providerOrderId":   intent2.ProviderOrderID,
		"providerPaymentId": "mock_pay_m9_2",
		"amountPaise":       order2.TotalPaise,
		"currency":          "INR",
	})
	m8ExpectWebhookAck(t, "captured webhook order 2", m8SendWebhook(t, app, raw2))
	placed = app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 2)
	m6AssertString(t, "second placed order number", placed[1].Order.OrderNumber, order2.OrderNumber)
	m6AssertString(t, "second placed to", placed[1].To, "m9-order-email@example.com")
	m8ExpectWebhookAck(t, "duplicate captured webhook order 2", m8SendWebhook(t, app, raw2))
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 2)

	// confirmed and preparing transitions send no emails.
	for _, tr := range []struct {
		from, to orders.OrderStatus
	}{
		{orders.StatusPlaced, orders.StatusConfirmed},
		{orders.StatusConfirmed, orders.StatusPreparing},
	} {
		if _, err := m7TransitionApply(t, app, orderID, tr.to, nil, nil); err != nil {
			t.Fatalf("transition to %s: %v", tr.to, err)
		}
		app.server.Notifications().EmitOrderEvent(ctx, orders.OrderEvent{
			Type:        orders.EventOrderStatusChanged,
			OrderID:     orderID,
			OrderNumber: order.OrderNumber,
			UserID:      userID,
			FromStatus:  tr.from,
			ToStatus:    tr.to,
			OccurredAt:  time.Now().UTC(),
		})
	}
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 2)
	m9AssertTemplateCount(t, app, notify.TemplateOrderOutForDelivery, 0)
	m9AssertTemplateCount(t, app, notify.TemplateOrderDelivered, 0)
	m9AssertTemplateCount(t, app, notify.TemplateOrderCancelled, 0)
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 0)

	// out_for_delivery and delivered transitions each send their email.
	if _, err := m7TransitionApply(t, app, orderID, orders.StatusOutForDelivery, nil, nil); err != nil {
		t.Fatalf("transition to out_for_delivery: %v", err)
	}
	app.server.Notifications().EmitOrderEvent(ctx, orders.OrderEvent{
		Type:        orders.EventOrderStatusChanged,
		OrderID:     orderID,
		OrderNumber: order.OrderNumber,
		UserID:      userID,
		FromStatus:  orders.StatusPreparing,
		ToStatus:    orders.StatusOutForDelivery,
		OccurredAt:  time.Now().UTC(),
	})
	outMsgs := app.notifier.WaitTemplate(t, notify.TemplateOrderOutForDelivery, 1)
	m6AssertString(t, "out for delivery order number", outMsgs[0].Order.OrderNumber, order.OrderNumber)
	m6AssertString(t, "out for delivery to", outMsgs[0].To, "m9-order-email@example.com")
	m6AssertString(t, "out for delivery fullName", outMsgs[0].FullName, "Test Customer")
	m6AssertInt64(t, "out for delivery total", outMsgs[0].Order.TotalPaise, order.TotalPaise)

	if _, err := m7TransitionApply(t, app, orderID, orders.StatusDelivered, nil, nil); err != nil {
		t.Fatalf("transition to delivered: %v", err)
	}
	app.server.Notifications().EmitOrderEvent(ctx, orders.OrderEvent{
		Type:        orders.EventOrderStatusChanged,
		OrderID:     orderID,
		OrderNumber: order.OrderNumber,
		UserID:      userID,
		FromStatus:  orders.StatusOutForDelivery,
		ToStatus:    orders.StatusDelivered,
		OccurredAt:  time.Now().UTC(),
	})
	deliveredMsgs := app.notifier.WaitTemplate(t, notify.TemplateOrderDelivered, 1)
	m6AssertString(t, "delivered order number", deliveredMsgs[0].Order.OrderNumber, order.OrderNumber)
	m6AssertString(t, "delivered to", deliveredMsgs[0].To, "m9-order-email@example.com")
	m6AssertInt64(t, "delivered total", deliveredMsgs[0].Order.TotalPaise, order.TotalPaise)

	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 2)
	m9AssertTemplateCount(t, app, notify.TemplateOrderOutForDelivery, 1)
	m9AssertTemplateCount(t, app, notify.TemplateOrderDelivered, 1)
	m9AssertTemplateCount(t, app, notify.TemplateOrderCancelled, 0)
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 0)
}

func TestM9NotificationsCancelEmails(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m9-cancel-email@example.com")

	// Paid cancellation sends one cancelled email with refund details and no separate refund email.
	order, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 1)
	w := m7CancelRequest(t, app, token, order.ID, map[string]any{"reason": "  changed mind  "})
	cancelled := m7CancelOK(t, "paid cancel", w)
	m6AssertString(t, "paid cancel status", cancelled.Status, "cancelled")

	msgs := app.notifier.WaitTemplate(t, notify.TemplateOrderCancelled, 1)
	msg := msgs[0]
	m6AssertString(t, "cancel email to", msg.To, "m9-cancel-email@example.com")
	m6AssertString(t, "cancel email fullName", msg.FullName, "Test Customer")
	m6AssertString(t, "cancel email order number", msg.Order.OrderNumber, order.OrderNumber)
	m6AssertStringPtr(t, "cancel email reason", msg.Order.CancellationReason, m6StringPtr("changed mind"))
	m6AssertInt64(t, "cancel email refund amount", msg.Order.RefundAmountPaise, order.TotalPaise)
	m6AssertStringPtr(t, "cancel email refund reason", msg.Order.RefundReason, m6StringPtr("changed mind"))
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 0)
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 1)

	// Pending-payment cancellation sends cancelled with no refund details.
	pending, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	w = m7CancelRequest(t, app, token, pending.Order.ID, map[string]any{"reason": "  no longer needed  "})
	cancelled = m7CancelOK(t, "pending cancel", w)
	m6AssertString(t, "pending cancel status", cancelled.Status, "cancelled")

	msgs = app.notifier.WaitTemplate(t, notify.TemplateOrderCancelled, 2)
	msg = msgs[1]
	m6AssertString(t, "pending cancel order number", msg.Order.OrderNumber, pending.Order.OrderNumber)
	m6AssertStringPtr(t, "pending cancel reason", msg.Order.CancellationReason, m6StringPtr("no longer needed"))
	m6AssertInt64(t, "pending cancel refund amount", msg.Order.RefundAmountPaise, 0)
	m6AssertStringPtr(t, "pending cancel refund reason", msg.Order.RefundReason, nil)
	m9AssertTemplateCount(t, app, notify.TemplateOrderPlaced, 1)
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 0)
}

func TestM9NotificationsAdminAndWebhookRefundEmails(t *testing.T) {
	app := m8NewApp(t)
	adminToken := m7AdminToken(t, app)
	_, token := m7NewUser(t, app, "m9-refund-email@example.com")

	order, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 1)

	// Partial admin refund.
	before := time.Now().UTC()
	m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{"amountPaise": 100, "reason": "  damaged  "})
	after := time.Now().UTC()
	msgs := app.notifier.WaitTemplate(t, notify.TemplateRefundProcessed, 1)
	msg := msgs[0]
	m6AssertString(t, "partial refund to", msg.To, "m9-refund-email@example.com")
	m6AssertString(t, "partial refund fullName", msg.FullName, "Test Customer")
	if !msg.RefundSet {
		t.Errorf("partial refund message missing refund data")
	}
	m6AssertString(t, "partial refund order number", msg.Refund.OrderNumber, order.OrderNumber)
	m6AssertInt64(t, "partial refund amount", msg.Refund.AmountPaise, 100)
	m6AssertStringPtr(t, "partial refund reason", msg.Refund.Reason, m6StringPtr("damaged"))
	m6AssertString(t, "partial refund payment status", msg.Refund.PaymentStatus, "partially_refunded")
	m3TimeWithin(t, msg.Refund.ProcessedAt, before, after.Sub(before)+time.Second, "partial refund processedAt")

	// Full remaining admin refund with no reason.
	remaining := m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{})
	m6AssertInt64(t, "remaining refund amount", remaining.AmountPaise, order.TotalPaise-100)
	msgs = app.notifier.WaitTemplate(t, notify.TemplateRefundProcessed, 2)
	msg = msgs[1]
	m6AssertString(t, "full refund order number", msg.Refund.OrderNumber, order.OrderNumber)
	m6AssertInt64(t, "full refund email amount", msg.Refund.AmountPaise, order.TotalPaise-100)
	m6AssertStringPtr(t, "full refund email reason", msg.Refund.Reason, nil)
	m6AssertString(t, "full refund email payment status", msg.Refund.PaymentStatus, "refunded")

	// Webhook-processed pending refund on a fresh order.
	order2, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 2)
	order2ID := m8ParseUUID(t, "order2 id", order2.ID)
	payments := m7PaymentRows(t, app, order2ID)
	if len(payments) != 1 {
		t.Fatalf("order2 payments = %d, want 1", len(payments))
	}
	pendingID := m8InsertPendingRefund(t, app, payments[0].ID, order2ID, 150, "mock_refund_m9_pending")
	raw := m8WebhookEvent(t, "evt_m9_refund_1", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_m9_pending",
		"amountPaise":      150,
		"currency":         "INR",
	})
	m8ExpectWebhookAck(t, "refund.processed webhook", m8SendWebhook(t, app, raw))
	msgs = app.notifier.WaitTemplate(t, notify.TemplateRefundProcessed, 3)
	msg = msgs[2]
	m6AssertString(t, "webhook refund order number", msg.Refund.OrderNumber, order2.OrderNumber)
	m6AssertInt64(t, "webhook refund amount", msg.Refund.AmountPaise, 150)
	m6AssertStringPtr(t, "webhook refund reason", msg.Refund.Reason, nil)
	m6AssertString(t, "webhook refund payment status", msg.Refund.PaymentStatus, "partially_refunded")
	found := false
	for _, r := range m7RefundRows(t, app, order2ID) {
		if r.ID == pendingID {
			found = true
			m6AssertString(t, "webhook refund row status", r.Status, "processed")
		}
	}
	if !found {
		t.Errorf("pending refund row %s not found", pendingID)
	}

	// Duplicate and unknown refund webhooks send no extra emails.
	m8ExpectWebhookAck(t, "duplicate refund.processed webhook", m8SendWebhook(t, app, raw))
	unknownRaw := m8WebhookEvent(t, "evt_m9_refund_unknown", gateway.EventRefundProcessed, map[string]any{
		"providerRefundId": "mock_refund_" + uuid.NewString(),
		"amountPaise":      100,
		"currency":         "INR",
	})
	m8ExpectWebhookAck(t, "unknown refund.processed webhook", m8SendWebhook(t, app, unknownRaw))
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 3)
}

func TestM9NotificationsRefundFailureNoEmail(t *testing.T) {
	app, faulty := m8NewAppWithGateway(t)
	adminToken := m7AdminToken(t, app)
	_, token := m7NewUser(t, app, "m9-refund-fail@example.com")

	order1, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 1)
	faulty.setFailRefund(true)

	// Failed admin refund returns 500 and sends no refund email.
	w := m8AdminRefundDo(t, app, adminToken, order1.ID, map[string]any{})
	m7ExpectError(t, "admin refund provider failure", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")

	// Failed customer-cancel refund returns 500 and sends no cancelled/refund email.
	order2, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 2)
	w = m7CancelRequest(t, app, token, order2.ID, map[string]any{"reason": "changed mind"})
	m7ExpectError(t, "customer cancel provider failure", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
	order2ID := m8ParseUUID(t, "order2 id", order2.ID)
	m6AssertString(t, "failed cancel order status", m7OrderByID(t, app, order2ID).Status, "placed")
	m9AssertTemplateCount(t, app, notify.TemplateRefundProcessed, 0)
	m9AssertTemplateCount(t, app, notify.TemplateOrderCancelled, 0)

	// Retrying after the provider recovers processes the refund and sends the email.
	faulty.setFailRefund(false)
	m8AdminRefundOK(t, app, adminToken, order1.ID, map[string]any{})
	msgs := app.notifier.WaitTemplate(t, notify.TemplateRefundProcessed, 1)
	msg := msgs[0]
	m6AssertString(t, "retry refund order number", msg.Refund.OrderNumber, order1.OrderNumber)
	m6AssertInt64(t, "retry refund amount", msg.Refund.AmountPaise, order1.TotalPaise)
	m6AssertString(t, "retry refund payment status", msg.Refund.PaymentStatus, "refunded")
	m9AssertTemplateCount(t, app, notify.TemplateOrderCancelled, 0)
}

func TestM9NotificationsPreferenceScope(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m9-prefs@example.com")

	w := m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": false})
	if w.Code != http.StatusOK {
		t.Fatalf("disable notifications: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}

	// Transactional order and refund emails still send with notifications disabled.
	order, _, _ := m8PaidOrder(t, app, token)
	app.notifier.WaitTemplate(t, notify.TemplateOrderPlaced, 1)
	adminToken := m7AdminToken(t, app)
	m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{"amountPaise": 100})
	app.notifier.WaitTemplate(t, notify.TemplateRefundProcessed, 1)

	// Transactional auth emails still send with notifications disabled.
	email := "m9-prefs-auth@example.com"
	m3DeleteKeys(t, app, "pizzaiolo:*")
	beforeOTPs := len(app.notifier.OTPs())
	w = m3Register(t, app, email, m7Password)
	if w.Code != http.StatusCreated {
		t.Fatalf("register auth user: status = %d, want 201 (body=%q)", w.Code, w.Body.String())
	}
	app.notifier.WaitOTPs(t, beforeOTPs+1)
	m7Exec(t, app, `UPDATE users SET notifications_enabled = false WHERE email = $1::citext`, email)
	m3DeleteKeys(t, app, "pizzaiolo:*")

	w = app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": email})
	if w.Code != http.StatusAccepted {
		t.Fatalf("resend verification: status = %d, want 202 (body=%q)", w.Code, w.Body.String())
	}
	app.notifier.WaitOTPs(t, beforeOTPs+2)

	w = app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": email})
	if w.Code != http.StatusAccepted {
		t.Fatalf("forgot password: status = %d, want 202 (body=%q)", w.Code, w.Body.String())
	}
	resets := app.notifier.WaitResets(t, 1)
	m6AssertString(t, "reset email to", resets[0].To, email)

	// Optional/marketing updates are suppressed while disabled.
	ctx := context.Background()
	if err := app.server.Notifications().SendOptionalUpdate(ctx, userID, "Weekend offer", "20% off"); err != nil {
		t.Fatalf("SendOptionalUpdate while disabled: %v", err)
	}
	m9AssertTemplateCount(t, app, notify.TemplateOptionalUpdate, 0)

	// Re-enabling the flag allows optional updates.
	w = m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": true})
	if w.Code != http.StatusOK {
		t.Fatalf("enable notifications: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	if err := app.server.Notifications().SendOptionalUpdate(ctx, userID, "Weekend offer", "20% off"); err != nil {
		t.Fatalf("SendOptionalUpdate while enabled: %v", err)
	}
	msgs := app.notifier.WaitTemplate(t, notify.TemplateOptionalUpdate, 1)
	msg := msgs[0]
	m6AssertString(t, "optional to", msg.To, "m9-prefs@example.com")
	m6AssertString(t, "optional fullName", msg.FullName, "Test Customer")
	m6AssertString(t, "optional subject", msg.Subject, "Weekend offer")
	m6AssertString(t, "optional body", msg.Text, "20% off")

	// Unknown users are a silent no-op.
	if err := app.server.Notifications().SendOptionalUpdate(ctx, uuid.New(), "Nope", "Nope"); err != nil {
		t.Errorf("SendOptionalUpdate unknown user: %v", err)
	}
	m9AssertTemplateCount(t, app, notify.TemplateOptionalUpdate, 1)
}

func TestM9NotificationsLogDriver(t *testing.T) {
	app := newM3App(t, nil, httpserver.WithNotifier(nil))

	w := m9SubmitContact(t, app, m9ContactBody())
	m9DecodeContactCreateOK(t, "contact submit with log driver", w)

	w = m3Register(t, app, "m9-log-driver@example.com", m7Password)
	if w.Code != http.StatusCreated {
		t.Fatalf("register with log driver: status = %d, want 201 (body=%q)", w.Code, w.Body.String())
	}

	logs := m9WaitLogs(t, app,
		`"msg":"email delivery (log driver)"`,
		`"template":"contact_acknowledgement"`,
		`"template":"email_verification_otp"`,
		`"text_bytes"`,
		`"html_bytes"`,
	)
	for _, secret := range []string{"ada@example.com", "My pizza arrived cold", "m9-log-driver@example.com"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked %q: %s", secret, logs)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.Messages()); got != 0 {
		t.Errorf("capture notifier messages = %d, want 0 with log driver", got)
	}
}

func TestM9NotificationsFailingSenderDoesNotRollback(t *testing.T) {
	app := m8NewApp(t)
	adminToken := m7AdminToken(t, app)
	_, token := m7NewUser(t, app, "m9-fail-sender@example.com")

	// A failing placed email does not roll back payment capture or order state.
	app.notifier.Fail(notify.TemplateOrderPlaced, errors.New("smtp down"))
	order, payment, _ := m8PaidOrder(t, app, token)
	m6AssertString(t, "order status after failing email", order.Status, "placed")
	m6AssertString(t, "payment status after failing email", payment.Status, "captured")
	orderID := m8ParseUUID(t, "order id", order.ID)
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "db order status", row.Status, "placed")
	m6AssertString(t, "db order payment status", row.PaymentStatus, "paid")
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 || payments[0].Status != "captured" {
		t.Errorf("db payments = %+v, want one captured", payments)
	}
	m9WaitLogs(t, app, `"msg":"notification delivery failed"`, `"job":"order_placed"`)
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateOrderPlaced)); got != 0 {
		t.Errorf("captured placed emails = %d, want 0", got)
	}

	// A failing refund email does not roll back the processed refund state.
	app.notifier.Fail(notify.TemplateRefundProcessed, errors.New("smtp down"))
	refund := m8AdminRefundOK(t, app, adminToken, order.ID, map[string]any{"amountPaise": 100})
	m6AssertString(t, "refund status after failing email", refund.Status, "processed")
	row = m7OrderByID(t, app, orderID)
	m6AssertString(t, "db order payment status after refund", row.PaymentStatus, "partially_refunded")
	m6AssertString(t, "db payment status after refund", m7PaymentRows(t, app, orderID)[0].Status, "partially_refunded")
	logs := m9WaitLogs(t, app, `"msg":"notification delivery failed"`, `"job":"order_placed"`, `"job":"refund_processed"`)
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateRefundProcessed)); got != 0 {
		t.Errorf("captured refund emails = %d, want 0", got)
	}
	for _, secret := range []string{"smtp down", "m9-fail-sender@example.com"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked %q: %s", secret, logs)
		}
	}
}
