package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

const testWebhookSecret = "test-webhook-secret-1234"

func signWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestMockConstructorDefaults(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	if got := m.Name(); got != ProviderMock {
		t.Fatalf("Name() = %q, want %q", got, ProviderMock)
	}
	if got := m.publicKeyID; got != "mock_public_key" {
		t.Errorf("publicKeyID = %q, want mock_public_key", got)
	}

	custom := NewMock("pk_custom", "secret")
	if custom.publicKeyID != "pk_custom" {
		t.Errorf("custom publicKeyID = %q, want pk_custom", custom.publicKeyID)
	}

	if nilCfg := FromConfig(nil); nilCfg.Name() != ProviderMock || nilCfg.publicKeyID != "mock_public_key" || nilCfg.webhookSecret != "" {
		t.Errorf("FromConfig(nil) = %+v, want mock defaults with empty secret", nilCfg)
	}
	cfg := &config.Config{MockPublicKeyID: "pk_cfg", MockWebhookSecret: "cfg-secret"}
	if fromCfg := FromConfig(cfg); fromCfg.publicKeyID != "pk_cfg" || fromCfg.webhookSecret != "cfg-secret" || fromCfg.Name() != ProviderMock {
		t.Errorf("FromConfig(cfg) = %+v, want cfg values", fromCfg)
	}
}

func TestMockCreateIntent(t *testing.T) {
	m := NewMock("pk_test", testWebhookSecret)
	orderID := uuid.New()
	intent, err := m.CreateIntent(context.Background(), CreateIntentRequest{
		OrderID:     orderID,
		AmountPaise: 24900,
		Currency:    "INR",
	})
	if err != nil {
		t.Fatalf("CreateIntent error: %v", err)
	}
	if !strings.HasPrefix(intent.ProviderOrderID, "mock_order_") {
		t.Fatalf("ProviderOrderID = %q, want mock_order_<uuid>", intent.ProviderOrderID)
	}
	if _, err := uuid.Parse(strings.TrimPrefix(intent.ProviderOrderID, "mock_order_")); err != nil {
		t.Errorf("ProviderOrderID suffix is not a UUID: %q (%v)", intent.ProviderOrderID, err)
	}
	if intent.AmountPaise != 24900 || intent.Currency != "INR" || intent.PublicKeyID != "pk_test" {
		t.Errorf("intent = %+v, want echoed amount/currency and pk_test", intent)
	}
}

func TestMockRefund(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	reason := "customer cancel"
	result, err := m.Refund(context.Background(), RefundRequest{
		OrderID:     uuid.New(),
		PaymentID:   uuid.New(),
		AmountPaise: 10000,
		Currency:    "INR",
		Reason:      &reason,
	})
	if err != nil {
		t.Fatalf("Refund error: %v", err)
	}
	if !strings.HasPrefix(result.ProviderRefundID, "mock_refund_") {
		t.Fatalf("ProviderRefundID = %q, want mock_refund_<uuid>", result.ProviderRefundID)
	}
	if _, err := uuid.Parse(strings.TrimPrefix(result.ProviderRefundID, "mock_refund_")); err != nil {
		t.Errorf("ProviderRefundID suffix is not a UUID: %q (%v)", result.ProviderRefundID, err)
	}
	if result.Status != "processed" {
		t.Errorf("Status = %q, want processed", result.Status)
	}
}

func TestMockVerifySignature(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	ctx := context.Background()

	if err := m.VerifySignature(ctx, VerifyRequest{
		ProviderOrderID:         "mock_order_1",
		ProviderPaymentID:       "pay_1",
		Signature:               "ignored-garbage",
		ExpectedProviderOrderID: "mock_order_1",
	}); err != nil {
		t.Fatalf("VerifySignature valid request error: %v", err)
	}

	cases := []struct {
		name string
		req  VerifyRequest
		want error
	}{
		{
			name: "order mismatch",
			req: VerifyRequest{
				ProviderOrderID:         "mock_order_1",
				ProviderPaymentID:       "pay_1",
				ExpectedProviderOrderID: "mock_order_2",
			},
			want: ErrOrderMismatch,
		},
		{
			name: "empty provider order",
			req: VerifyRequest{
				ProviderPaymentID:       "pay_1",
				ExpectedProviderOrderID: "mock_order_1",
			},
			want: ErrOrderMismatch,
		},
		{
			name: "empty expected order",
			req: VerifyRequest{
				ProviderOrderID:   "mock_order_1",
				ProviderPaymentID: "pay_1",
			},
			want: ErrOrderMismatch,
		},
		{
			name: "empty payment id",
			req: VerifyRequest{
				ProviderOrderID:         "mock_order_1",
				ProviderPaymentID:       "",
				ExpectedProviderOrderID: "mock_order_1",
			},
			want: ErrPaymentIDRequired,
		},
		{
			name: "whitespace payment id",
			req: VerifyRequest{
				ProviderOrderID:         "mock_order_1",
				ProviderPaymentID:       "   ",
				ExpectedProviderOrderID: "mock_order_1",
			},
			want: ErrPaymentIDRequired,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := m.VerifySignature(ctx, tc.req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("VerifySignature error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestMockParseWebhookValid(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	payload := WebhookEvent{
		ID:   "evt_123",
		Type: EventPaymentCaptured,
		Data: WebhookEventData{
			ProviderOrderID:   "mock_order_1",
			ProviderPaymentID: "mock_pay_1",
			ProviderRefundID:  "mock_refund_1",
			AmountPaise:       24900,
			Currency:          "INR",
			FailureReason:     "",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	sig := signWebhook(testWebhookSecret, body)

	got, err := m.ParseWebhook(body, sig)
	if err != nil {
		t.Fatalf("ParseWebhook error: %v", err)
	}
	if got != payload {
		t.Errorf("event = %+v, want %+v", got, payload)
	}

	// Unknown fields are ignored and unknown event types still parse.
	raw := []byte(`{"id":"evt_other","type":"payment.unknown","extra":true,"data":{"providerOrderId":"mock_order_2","amountPaise":500}}`)
	got, err = m.ParseWebhook(raw, signWebhook(testWebhookSecret, raw))
	if err != nil {
		t.Fatalf("ParseWebhook unknown event type error: %v", err)
	}
	if got.ID != "evt_other" || got.Type != "payment.unknown" || got.Data.ProviderOrderID != "mock_order_2" || got.Data.AmountPaise != 500 {
		t.Errorf("unknown event = %+v, want parsed fields", got)
	}
}

func TestMockParseWebhookSignatureErrors(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	body := []byte(`{"id":"evt_1","type":"payment.captured","data":{}}`)
	validSig := signWebhook(testWebhookSecret, body)

	cases := []struct {
		name      string
		gateway   *Mock
		body      []byte
		signature string
	}{
		{"tampered body", m, []byte(`{"id":"evt_1","type":"payment.failed","data":{}}`), validSig},
		{"missing signature", m, body, ""},
		{"whitespace signature", m, body, "   "},
		{"malformed hex", m, body, "not-hex"},
		{"short signature", m, body, validSig[:len(validSig)-2]},
		{"uppercase signature", m, body, strings.ToUpper(validSig)},
		{"wrong secret", NewMock("", "another-secret-value"), body, validSig},
		{"empty secret", NewMock("", ""), body, validSig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.gateway.ParseWebhook(tc.body, tc.signature)
			if !errors.Is(err, ErrInvalidSignature) {
				t.Fatalf("ParseWebhook error = %v, want ErrInvalidSignature", err)
			}
		})
	}

	// A nil receiver never panics.
	var nilMock *Mock
	if _, err := nilMock.ParseWebhook(body, validSig); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("nil mock ParseWebhook error = %v, want ErrInvalidSignature", err)
	}
}

func TestMockParseWebhookPayloadErrors(t *testing.T) {
	m := NewMock("", testWebhookSecret)
	bodies := []struct {
		name string
		body string
	}{
		{"malformed json", `{"id":`},
		{"empty body", ``},
		{"array body", `[]`},
		{"string body", `"hello"`},
		{"null body", `null`},
		{"missing id", `{"id":"","type":"payment.captured"}`},
		{"missing type", `{"id":"evt_1","type":""}`},
		{"whitespace id", `{"id":"   ","type":"payment.captured"}`},
		{"wrong data type", `{"id":"evt_1","type":"payment.captured","data":[]}`},
	}
	for _, tc := range bodies {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(tc.body)
			_, err := m.ParseWebhook(raw, signWebhook(testWebhookSecret, raw))
			if !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("ParseWebhook error = %v, want ErrInvalidPayload", err)
			}
		})
	}
}
