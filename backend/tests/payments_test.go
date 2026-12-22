//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM8IntentCreation(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m8-intent@example.com")
	_, otherToken := m7NewUser(t, app, "m8-intent-other@example.com")

	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order.id", order.ID)
	m6AssertString(t, "checkout order status", order.Status, "pending_payment")
	m6AssertString(t, "checkout order paymentStatus", order.PaymentStatus, "pending")
	m6AssertString(t, "checkout order paymentMethod", order.PaymentMethod, "online")
	m6AssertString(t, "checkout payment status", checkout.Payment.Status, "created")
	m6AssertString(t, "checkout payment provider", checkout.Payment.Provider, "mock")
	m6AssertStringPtr(t, "checkout payment providerOrderId", checkout.Payment.ProviderOrderID, nil)

	// First intent creation reuses the checkout payment row.
	intent := m8CreateIntentOK(t, app, token, order.ID)
	m6AssertString(t, "intent paymentId", intent.PaymentID, checkout.Payment.ID)
	m6AssertString(t, "intent provider", intent.Provider, "mock")
	if !strings.HasPrefix(intent.ProviderOrderID, "mock_order_") {
		t.Errorf("intent.providerOrderId = %q, want mock_order_<uuid>", intent.ProviderOrderID)
	}
	if _, err := uuid.Parse(strings.TrimPrefix(intent.ProviderOrderID, "mock_order_")); err != nil {
		t.Errorf("intent.providerOrderId suffix is not a UUID: %q (%v)", intent.ProviderOrderID, err)
	}
	m6AssertInt64(t, "intent.amountPaise", intent.AmountPaise, order.TotalPaise)
	m6AssertString(t, "intent.currency", intent.Currency, "INR")
	m6AssertString(t, "intent.publicKeyId", intent.PublicKeyID, app.cfg.MockPublicKeyID)

	rows := m7PaymentRows(t, app, orderID)
	if len(rows) != 1 {
		t.Fatalf("payments rows after first intent = %d, want 1", len(rows))
	}
	if !rows[0].ProviderOrderID.Valid || rows[0].ProviderOrderID.String != intent.ProviderOrderID {
		t.Errorf("db provider_order_id = %+v, want %q", rows[0].ProviderOrderID, intent.ProviderOrderID)
	}
	m6AssertString(t, "db payment status", rows[0].Status, "created")

	// Without an Idempotency-Key every call creates a new attempt.
	second := m8CreateIntentOK(t, app, token, order.OrderNumber)
	if second.PaymentID == intent.PaymentID {
		t.Errorf("second intent reused paymentId %q without idempotency key", second.PaymentID)
	}
	if second.ProviderOrderID == intent.ProviderOrderID {
		t.Errorf("second intent reused providerOrderId %q without idempotency key", second.ProviderOrderID)
	}
	if got := len(m7PaymentRows(t, app, orderID)); got != 2 {
		t.Errorf("payments rows after second intent = %d, want 2", got)
	}

	// Same Idempotency-Key within 24h replays the same intent without a new row.
	key := "m8-intent-key-1"
	third := m8CreateIntentOK(t, app, token, order.ID, withHeader("Idempotency-Key", key))
	replay := m8CreateIntentOK(t, app, token, order.ID, withHeader("Idempotency-Key", key))
	if replay != third {
		t.Errorf("idempotent replay = %+v, want %+v", replay, third)
	}
	if got := len(m7PaymentRows(t, app, orderID)); got != 3 {
		t.Errorf("payments rows after idempotent replay = %d, want 3", got)
	}
	if third.PaymentID == second.PaymentID || third.PaymentID == intent.PaymentID {
		t.Errorf("keyed intent did not create a new attempt: %q", third.PaymentID)
	}

	// Header validation.
	longKey := strings.Repeat("k", 256)
	w := m8CreateIntentDo(t, app, token, order.ID, withHeader("Idempotency-Key", longKey))
	m7ExpectValidationError(t, "long idempotency key", w, "Idempotency-Key|must be at most 255 characters")

	// Request body validation.
	w = m7Do(t, app, http.MethodPost, m8OrderPaymentsPath(order.ID), token, map[string]any{})
	m7ExpectValidationError(t, "missing provider", w, "provider|is required")
	w = m7Do(t, app, http.MethodPost, m8OrderPaymentsPath(order.ID), token, map[string]any{"provider": "razorpay"})
	m7ExpectValidationError(t, "unsupported provider", w, "provider|must be one of mock")
	for _, body := range []any{
		"",
		"{",
		"[]",
		`{"provider":"mock","amountPaise":100}`,
		`{"provider":"mock"} {"x":1}`,
		`{"provider":1}`,
	} {
		w = m7Do(t, app, http.MethodPost, m8OrderPaymentsPath(order.ID), token, body)
		m7ExpectInvalidBody(t, "invalid create intent body "+stringifyBody(body), w)
	}

	// Auth and ownership.
	w = m7Do(t, app, http.MethodPost, m8OrderPaymentsPath(order.ID), "", map[string]any{"provider": "mock"})
	m7ExpectError(t, "intent no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8CreateIntentDo(t, app, otherToken, order.ID)
	m8ExpectNotFound(t, "intent foreign order", w, "order not found")
	w = m8CreateIntentDo(t, app, token, uuid.NewString())
	m8ExpectNotFound(t, "intent unknown order", w, "order not found")
	w = m8CreateIntentDo(t, app, token, "not-a-uuid-or-number")
	m8ExpectNotFound(t, "intent malformed order", w, "order not found")

	// Blocked states: paid, cancelled.
	paidOrder, _, _ := m8PaidOrder(t, app, token)
	w = m8CreateIntentDo(t, app, token, paidOrder.ID)
	m8ExpectInvalidState(t, "intent paid order", w, "order is not awaiting payment")

	cancelCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelCheckout.Order.ID+"/cancel", token, map[string]any{"reason": "changed mind"})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel pending order: status=%d body=%q", w.Code, w.Body.String())
	}
	w = m8CreateIntentDo(t, app, token, cancelCheckout.Order.ID)
	m8ExpectInvalidState(t, "intent cancelled order", w, "order is not awaiting payment")

	// Amount/currency invariants between the stored payment and order.
	invCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	invOrderID := m8ParseUUID(t, "inv order id", invCheckout.Order.ID)
	invPaymentID := m8ParseUUID(t, "inv payment id", invCheckout.Payment.ID)
	m8SetPaymentAmount(t, app, invPaymentID, invCheckout.Order.TotalPaise+1)
	w = m8CreateIntentDo(t, app, token, invCheckout.Order.ID)
	m8ExpectInvalidState(t, "intent amount invariant", w, "payment amount does not match order")
	m8SetPaymentAmount(t, app, invPaymentID, invCheckout.Order.TotalPaise)
	m8SetPaymentCurrency(t, app, invPaymentID, "USD")
	w = m8CreateIntentDo(t, app, token, invCheckout.Order.ID)
	m8ExpectInvalidState(t, "intent currency invariant", w, "payment amount does not match order")
	if got := len(m7PaymentRows(t, app, invOrderID)); got != 1 {
		t.Errorf("invariant failures created payment rows: %d, want 1", got)
	}

	// COD is rejected by checkout validation (no COD path exists).
	codBody := m7BaseCheckoutBody()
	codBody["paymentMethod"] = "cod"
	w = m7CheckoutDo(t, app, token, codBody)
	m7ExpectValidationError(t, "COD checkout", w, "paymentMethod|must be online")

	_ = userID
}

func stringifyBody(body any) string {
	switch v := body.(type) {
	case string:
		if v == "" {
			return "empty"
		}
		return v
	default:
		return "value"
	}
}

func TestM8VerifyPayment(t *testing.T) {
	app := m8NewApp(t)
	userID, token := m7NewUser(t, app, "m8-verify@example.com")
	_, otherToken := m7NewUser(t, app, "m8-verify-other@example.com")

	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	orderID := m8ParseUUID(t, "order.id", order.ID)
	intent := m8CreateIntentOK(t, app, token, order.ID)

	// Request validation.
	w := m8VerifyDo(t, app, token, order.ID, map[string]any{})
	m7ExpectValidationError(t, "verify empty body", w,
		"providerOrderId|is required",
		"providerPaymentId|is required",
		"signature|is required",
	)
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   " ",
		"providerPaymentId": "",
		"signature":         "",
	})
	m7ExpectValidationError(t, "verify blank fields", w,
		"providerOrderId|is required",
		"providerPaymentId|is required",
		"signature|is required",
	)
	for _, body := range []any{
		"",
		"{",
		"[]",
		`{"providerOrderId":"x","providerPaymentId":"y","signature":"mock","extra":1}`,
		`{"providerOrderId":"x","providerPaymentId":"y","signature":"mock"} {"x":1}`,
		`{"providerOrderId":1,"providerPaymentId":"y","signature":"mock"}`,
	} {
		w = m8VerifyDo(t, app, token, order.ID, body)
		m7ExpectInvalidBody(t, "invalid verify body "+stringifyBody(body), w)
	}

	// Auth and ownership.
	validBody := map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_verify_1",
		"signature":         "mock",
	}
	w = m8VerifyDo(t, app, "", order.ID, validBody)
	m7ExpectError(t, "verify no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8VerifyDo(t, app, otherToken, order.ID, validBody)
	m8ExpectNotFound(t, "verify foreign order", w, "order not found")
	w = m8VerifyDo(t, app, token, uuid.NewString(), validBody)
	m8ExpectNotFound(t, "verify unknown order", w, "order not found")
	w = m8VerifyDo(t, app, token, "not-a-uuid", validBody)
	m8ExpectNotFound(t, "verify malformed order", w, "order not found")

	// Mismatched provider order IDs.
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   "mock_order_" + uuid.NewString(),
		"providerPaymentId": "mock_pay_verify_1",
		"signature":         "mock",
	})
	m7ExpectValidationError(t, "verify unknown providerOrderId", w, "providerOrderId|does not belong to this order")

	otherCheckout, _, _ := m7CheckoutOK(t, app, otherToken, m7BaseCheckoutBody())
	otherIntent := m8CreateIntentOK(t, app, otherToken, otherCheckout.Order.ID)
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   otherIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_verify_other",
		"signature":         "mock",
	})
	m7ExpectValidationError(t, "verify other order providerOrderId", w, "providerOrderId|does not belong to this order")

	// Amount/currency invariants between the stored payment and order.
	invCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	invIntent := m8CreateIntentOK(t, app, token, invCheckout.Order.ID)
	invPaymentID := m8ParseUUID(t, "inv payment id", invCheckout.Payment.ID)
	invBody := map[string]any{
		"providerOrderId":   invIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_inv",
		"signature":         "mock",
	}
	m8SetPaymentAmount(t, app, invPaymentID, invCheckout.Order.TotalPaise+1)
	w = m8VerifyDo(t, app, token, invCheckout.Order.ID, invBody)
	m8ExpectInvalidState(t, "verify amount invariant", w, "payment amount does not match order")
	m8SetPaymentAmount(t, app, invPaymentID, invCheckout.Order.TotalPaise)
	m8SetPaymentCurrency(t, app, invPaymentID, "USD")
	w = m8VerifyDo(t, app, token, invCheckout.Order.ID, invBody)
	m8ExpectInvalidState(t, "verify currency invariant", w, "payment amount does not match order")

	// Success captures the payment and places the order.
	w = m8VerifyDo(t, app, token, order.ID, validBody)
	verifiedOrder, verifiedPayment, _ := m8DecodeOrderPaymentOK(t, "POST verify", w)
	m6AssertString(t, "verified order status", verifiedOrder.Status, "placed")
	m6AssertString(t, "verified order paymentStatus", verifiedOrder.PaymentStatus, "paid")
	if verifiedOrder.PlacedAt == nil || verifiedOrder.EstimatedDeliveryAt == nil {
		t.Fatalf("verified order missing placedAt/estimatedDeliveryAt: %+v", verifiedOrder)
	}
	placedAt := m7ParseTime(t, "placedAt", *verifiedOrder.PlacedAt)
	eta := m7ParseTime(t, "estimatedDeliveryAt", *verifiedOrder.EstimatedDeliveryAt)
	restaurant, err := sqlc.New(app.pool).GetRestaurant(context.Background())
	if err != nil {
		t.Fatalf("GetRestaurant: %v", err)
	}
	wantETA := placedAt.Add(time.Duration(restaurant.EstimatedDeliveryMinutes) * time.Minute)
	if !eta.Equal(wantETA) {
		t.Errorf("estimatedDeliveryAt = %s, want placedAt + %d minutes = %s", eta, restaurant.EstimatedDeliveryMinutes, wantETA)
	}
	lastHistory := verifiedOrder.StatusHistory[len(verifiedOrder.StatusHistory)-1]
	m6AssertString(t, "history fromStatus", *lastHistory.FromStatus, "pending_payment")
	m6AssertString(t, "history toStatus", lastHistory.ToStatus, "placed")
	m6AssertStringPtr(t, "history changedByUserId", lastHistory.ChangedByUserID, m6StringPtr(userID.String()))

	m6AssertString(t, "verified payment id", verifiedPayment.ID, checkout.Payment.ID)
	m6AssertString(t, "verified payment status", verifiedPayment.Status, "captured")
	m6AssertStringPtr(t, "verified payment providerOrderId", verifiedPayment.ProviderOrderID, m6StringPtr(intent.ProviderOrderID))
	m6AssertStringPtr(t, "verified payment providerPaymentId", verifiedPayment.ProviderPaymentID, m6StringPtr("mock_pay_verify_1"))
	m6AssertStringPtr(t, "verified payment failureReason", verifiedPayment.FailureReason, nil)
	m6AssertInt64(t, "verified payment amount", verifiedPayment.AmountPaise, order.TotalPaise)
	m6AssertString(t, "verified payment currency", verifiedPayment.Currency, "INR")

	dbPayment := m7PaymentRows(t, app, orderID)[0]
	m6AssertString(t, "db payment status", dbPayment.Status, "captured")
	if !dbPayment.ProviderPaymentID.Valid || dbPayment.ProviderPaymentID.String != "mock_pay_verify_1" {
		t.Errorf("db provider_payment_id = %+v, want mock_pay_verify_1", dbPayment.ProviderPaymentID)
	}
	if !dbPayment.ProviderSignature.Valid || dbPayment.ProviderSignature.String != "mock" {
		t.Errorf("db provider_signature = %+v, want mock", dbPayment.ProviderSignature)
	}

	// Replay with the same provider payment ID is idempotent and writes nothing.
	before := m7CountRows(t, app)
	w = m8VerifyDo(t, app, token, order.ID, validBody)
	replayOrder, replayPayment, _ := m8DecodeOrderPaymentOK(t, "POST verify replay", w)
	after := m7CountRows(t, app)
	m7AssertCountsEqual(t, "verify replay counts", after, before)
	m6AssertString(t, "replay order status", replayOrder.Status, "placed")
	m6AssertString(t, "replay payment status", replayPayment.Status, "captured")
	m6AssertStringPtr(t, "replay placedAt", replayOrder.PlacedAt, verifiedOrder.PlacedAt)
	m6AssertStringPtr(t, "replay estimatedDeliveryAt", replayOrder.EstimatedDeliveryAt, verifiedOrder.EstimatedDeliveryAt)

	// Replay with a different provider payment ID is rejected.
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_verify_other",
		"signature":         "mock",
	})
	m8ExpectInvalidState(t, "verify captured payment different payment id", w, "payment cannot be verified in its current state")

	// ETA is set once at placement and never recalculated by later transitions.
	if _, err := m7TransitionApply(t, app, orderID, orders.StatusConfirmed, nil, nil); err != nil {
		t.Fatalf("transition placed->confirmed: %v", err)
	}
	afterConfirm := m7OrderGetOK(t, app, token, order.ID)
	m6AssertStringPtr(t, "confirmed placedAt", afterConfirm.PlacedAt, verifiedOrder.PlacedAt)
	m6AssertStringPtr(t, "confirmed estimatedDeliveryAt", afterConfirm.EstimatedDeliveryAt, verifiedOrder.EstimatedDeliveryAt)
	if afterConfirm.ConfirmedAt == nil {
		t.Errorf("confirmed order has null confirmedAt")
	}

	// Verify on a cancelled order is rejected.
	cancelCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	cancelIntent := m8CreateIntentOK(t, app, token, cancelCheckout.Order.ID)
	w = m7Do(t, app, http.MethodPost, "/api/v1/orders/"+cancelCheckout.Order.ID+"/cancel", token, map[string]any{})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel order: status=%d body=%q", w.Code, w.Body.String())
	}
	w = m8VerifyDo(t, app, token, cancelCheckout.Order.ID, map[string]any{
		"providerOrderId":   cancelIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_cancelled",
		"signature":         "mock",
	})
	m8ExpectInvalidState(t, "verify cancelled order", w, "payment cannot be verified in its current state")

	// Failed payment cannot be verified, but a new intent can be created and verified.
	failedCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	failedIntent := m8CreateIntentOK(t, app, token, failedCheckout.Order.ID)
	failedEvent := m8WebhookEvent(t, "evt_failed_verify", gateway.EventPaymentFailed, map[string]any{
		"providerOrderId": failedIntent.ProviderOrderID,
		"amountPaise":     failedCheckout.Order.TotalPaise,
		"currency":        "INR",
		"failureReason":   "card declined",
	})
	m8ExpectWebhookAck(t, "payment.failed webhook", m8SendWebhook(t, app, failedEvent))
	w = m8VerifyDo(t, app, token, failedCheckout.Order.ID, map[string]any{
		"providerOrderId":   failedIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_after_fail",
		"signature":         "mock",
	})
	m8ExpectInvalidState(t, "verify failed payment", w, "payment cannot be verified in its current state")

	retryIntent := m8CreateIntentOK(t, app, token, failedCheckout.Order.ID)
	if retryIntent.PaymentID == failedIntent.PaymentID || retryIntent.ProviderOrderID == failedIntent.ProviderOrderID {
		t.Errorf("retry after failed payment reused the failed attempt: %+v", retryIntent)
	}
	w = m8VerifyDo(t, app, token, failedCheckout.Order.ID, map[string]any{
		"providerOrderId":   retryIntent.ProviderOrderID,
		"providerPaymentId": "mock_pay_retry_ok",
		"signature":         "mock",
	})
	retryOrder, retryPayment, _ := m8DecodeOrderPaymentOK(t, "verify retry intent", w)
	m6AssertString(t, "retry order status", retryOrder.Status, "placed")
	m6AssertString(t, "retry payment status", retryPayment.Status, "captured")
}

func TestM8VerifyGatewayErrors(t *testing.T) {
	app, faulty := m8NewAppWithGateway(t)
	_, token := m7NewUser(t, app, "m8-verify-faulty@example.com")
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	intent := m8CreateIntentOK(t, app, token, checkout.Order.ID)
	body := map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_faulty",
		"signature":         "mock",
	}

	faulty.setFailVerify(gateway.ErrInvalidSignature)
	w := m8VerifyDo(t, app, token, checkout.Order.ID, body)
	m7ExpectValidationError(t, "verify gateway invalid signature", w, "signature|is invalid")

	faulty.setFailVerify(gateway.ErrOrderMismatch)
	w = m8VerifyDo(t, app, token, checkout.Order.ID, body)
	m7ExpectValidationError(t, "verify gateway order mismatch", w, "providerOrderId|does not belong to this order")

	faulty.setFailVerify(gateway.ErrPaymentIDRequired)
	w = m8VerifyDo(t, app, token, checkout.Order.ID, body)
	m7ExpectValidationError(t, "verify gateway payment id required", w, "providerPaymentId|is required")

	faulty.setFailVerify(nil)
	w = m8VerifyDo(t, app, token, checkout.Order.ID, body)
	_, payment, _ := m8DecodeOrderPaymentOK(t, "verify after gateway recovery", w)
	m6AssertString(t, "payment status after recovery", payment.Status, "captured")
}

func TestM8ListOrderPayments(t *testing.T) {
	app := m8NewApp(t)
	_, tokenA := m7NewUser(t, app, "m8-list-a@example.com")
	_, tokenB := m7NewUser(t, app, "m8-list-b@example.com")

	checkoutA, _, _ := m7CheckoutOK(t, app, tokenA, m7BaseCheckoutBody())
	orderA := checkoutA.Order
	first := m8CreateIntentOK(t, app, tokenA, orderA.ID)
	second := m8CreateIntentOK(t, app, tokenA, orderA.ID)

	// Unauthenticated and unauthorized reads.
	w := m7Do(t, app, http.MethodGet, m8OrderPaymentsPath(orderA.ID), "", nil)
	m7ExpectError(t, "list payments no auth", w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
	w = m8ListOrderPaymentsDo(t, app, tokenB, orderA.ID)
	m8ExpectNotFound(t, "list payments foreign order", w, "order not found")
	w = m8ListOrderPaymentsDo(t, app, tokenA, uuid.NewString())
	m8ExpectNotFound(t, "list payments unknown order", w, "order not found")
	w = m8ListOrderPaymentsDo(t, app, tokenA, "not-a-uuid")
	m8ExpectNotFound(t, "list payments malformed order", w, "order not found")

	// Owner sees every attempt, newest first, with exact payment keys. The
	// first intent reused the checkout payment row, so two rows exist.
	w = m8ListOrderPaymentsDo(t, app, tokenA, orderA.ID)
	items, count := m8DecodePaymentListOK(t, "GET order payments", w)
	if count != 2 || len(items) != 2 {
		t.Fatalf("order payments count=%d len=%d, want 2", count, len(items))
	}
	if items[0].ID != second.PaymentID || items[1].ID != first.PaymentID || items[1].ID != checkoutA.Payment.ID {
		t.Errorf("payment order = [%s, %s], want newest-first [%s, %s]",
			items[0].ID, items[1].ID, second.PaymentID, checkoutA.Payment.ID)
	}
	for i, item := range items {
		m6AssertString(t, "payment orderId", item.OrderID, orderA.ID)
		m6AssertString(t, "payment provider", item.Provider, "mock")
		m6AssertString(t, "payment status", item.Status, "created")
		m6AssertInt64(t, "payment amount", item.AmountPaise, orderA.TotalPaise)
		if item.CreatedAt == "" {
			t.Errorf("items[%d].createdAt is empty", i)
		}
	}

	// Order number resolves the same list; paid orders list captured attempts.
	byNumberW := m8ListOrderPaymentsDo(t, app, tokenA, orderA.OrderNumber)
	_, byNumberCount := m8DecodePaymentListOK(t, "GET order payments by number", byNumberW)
	if byNumberCount != 2 {
		t.Errorf("by-number payment count = %d, want 2", byNumberCount)
	}

	// Another user's order only exposes its own payments.
	checkoutB, _, _ := m7CheckoutOK(t, app, tokenB, m7BaseCheckoutBody())
	paidB, capturedB, _ := m8PaidOrder(t, app, tokenB)
	w = m8ListOrderPaymentsDo(t, app, tokenB, paidB.ID)
	itemsB, countB := m8DecodePaymentListOK(t, "GET other order payments", w)
	if countB != 1 || len(itemsB) != 1 {
		t.Fatalf("other order payments count=%d len=%d, want 1", countB, len(itemsB))
	}
	m6AssertString(t, "other order payment id", itemsB[0].ID, capturedB.ID)
	m6AssertString(t, "other order payment status", itemsB[0].Status, "captured")
	m6AssertStringPtr(t, "other order providerPaymentId", itemsB[0].ProviderPaymentID, capturedB.ProviderPaymentID)
	if itemsB[0].OrderID != paidB.ID {
		t.Errorf("other order payment orderId = %q, want %q", itemsB[0].OrderID, paidB.ID)
	}
	_ = checkoutB
}

func TestM8AdminVisibilityAfterCapture(t *testing.T) {
	app := m8NewApp(t)
	_, token := m7NewUser(t, app, "m8-admin-visible@example.com")
	adminToken := m7AdminToken(t, app)

	// An unpaid pending_payment order stays customer-only: admin detail is 404
	// and admin payment-status/refund actions treat it as not found.
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	order := checkout.Order
	w := m7OrderGet(t, app, adminToken, order.ID)
	m8ExpectNotFound(t, "admin detail unpaid order", w, "order not found")
	w = m8AdminPaymentStatusDo(t, app, adminToken, order.ID, map[string]any{"paymentStatus": "paid", "note": "premature"})
	m8ExpectNotFound(t, "admin payment-status unpaid order", w, "order not found")
	w = m8AdminRefundDo(t, app, adminToken, order.ID, map[string]any{})
	m8ExpectNotFound(t, "admin refund unpaid order", w, "order not found")

	// Verify capture places the order and makes it visible to the admin.
	intent := m8CreateIntentOK(t, app, token, order.ID)
	w = m8VerifyDo(t, app, token, order.ID, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_admin_visible",
		"signature":         "mock",
	})
	verified, payment, _ := m8DecodeOrderPaymentOK(t, "verify admin-visible order", w)
	adminView := m7OrderGetOK(t, app, adminToken, order.ID)
	m6AssertString(t, "admin view status", adminView.Status, "placed")
	m6AssertString(t, "admin view paymentStatus", adminView.PaymentStatus, "paid")
	m6AssertStringPtr(t, "admin view placedAt", adminView.PlacedAt, verified.PlacedAt)
	m6AssertStringPtr(t, "admin view estimatedDeliveryAt", adminView.EstimatedDeliveryAt, verified.EstimatedDeliveryAt)
	byNumber := m7OrderGetOK(t, app, adminToken, order.OrderNumber)
	m6AssertString(t, "admin view by number id", byNumber.ID, order.ID)

	// The captured payment appears in the admin ledger.
	w = m8AdminPaymentsGet(t, app, adminToken, urlValues{"status": "captured", "provider": "mock"})
	items, count := m8DecodePaymentListOK(t, "GET admin payments captured", w)
	if count != 1 || len(items) != 1 || items[0].ID != payment.ID {
		t.Fatalf("captured ledger = count %d items %+v, want payment %s", count, items, payment.ID)
	}
	m6AssertStringPtr(t, "ledger providerPaymentId", items[0].ProviderPaymentID, payment.ProviderPaymentID)
}

func TestM8IntentProviderFailureAndInvariants(t *testing.T) {
	app, faulty := m8NewAppWithGateway(t)
	_, token := m7NewUser(t, app, "m8-faulty-intent@example.com")
	checkout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	orderID := m8ParseUUID(t, "order id", checkout.Order.ID)
	paymentID := m8ParseUUID(t, "payment id", checkout.Payment.ID)

	// Provider timeout returns 500, leaves the order pending_payment and writes nothing.
	before := m7CountRows(t, app)
	faulty.setFailCreateOnce(true)
	w := m8CreateIntentDo(t, app, token, checkout.Order.ID)
	m7ExpectError(t, "intent provider timeout", w, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
	after := m7CountRows(t, app)
	m7AssertCountsEqual(t, "provider failure counts", after, before)
	row := m7OrderByID(t, app, orderID)
	m6AssertString(t, "order status after provider failure", row.Status, "pending_payment")
	m6AssertString(t, "order payment status after provider failure", row.PaymentStatus, "pending")
	payments := m7PaymentRows(t, app, orderID)
	if len(payments) != 1 {
		t.Fatalf("payments after provider failure = %d, want 1", len(payments))
	}
	if payments[0].ID != paymentID || payments[0].ProviderOrderID.Valid {
		t.Errorf("payment row changed after provider failure: %+v", payments[0])
	}

	// Retry succeeds once the provider recovers.
	intent := m8CreateIntentOK(t, app, token, checkout.Order.ID)
	if intent.PaymentID != checkout.Payment.ID {
		t.Errorf("retry intent paymentId = %q, want reused checkout payment %q", intent.PaymentID, checkout.Payment.ID)
	}

	// A gateway intent whose amount differs from the order is rejected and rolled back.
	secondCheckout, _, _ := m7CheckoutOK(t, app, token, m7BaseCheckoutBody())
	secondOrderID := m8ParseUUID(t, "second order id", secondCheckout.Order.ID)
	faulty.setWrongIntentAmount(true)
	before = m7CountRows(t, app)
	w = m8CreateIntentDo(t, app, token, secondCheckout.Order.ID)
	m8ExpectInvalidState(t, "gateway amount mismatch", w, "payment amount does not match order")
	m7AssertCountsEqual(t, "gateway mismatch counts", m7CountRows(t, app), before)
	payments = m7PaymentRows(t, app, secondOrderID)
	if len(payments) != 1 || payments[0].ProviderOrderID.Valid {
		t.Errorf("payment row after gateway amount mismatch = %+v, want single untouched checkout row", payments)
	}
	faulty.setWrongIntentAmount(false)
	m8CreateIntentOK(t, app, token, secondCheckout.Order.ID)
}
