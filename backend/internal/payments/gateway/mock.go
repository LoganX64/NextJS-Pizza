package gateway

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

const defaultMockPublicKeyID = "mock_public_key"

// Mock is the offline mock payment provider. It never performs network I/O
// and generates deterministic-format identifiers for intents and refunds.
type Mock struct {
	publicKeyID   string
	webhookSecret string
}

// NewMock builds a mock provider. An empty publicKeyID defaults to
// "mock_public_key".
func NewMock(publicKeyID, webhookSecret string) *Mock {
	if strings.TrimSpace(publicKeyID) == "" {
		publicKeyID = defaultMockPublicKeyID
	}
	return &Mock{
		publicKeyID:   publicKeyID,
		webhookSecret: webhookSecret,
	}
}

// FromConfig builds a mock provider from runtime configuration. A nil config
// falls back to defaults with an empty webhook secret.
func FromConfig(cfg *config.Config) *Mock {
	if cfg == nil {
		return NewMock("", "")
	}
	return NewMock(cfg.MockPublicKeyID, cfg.MockWebhookSecret)
}

// Name implements Gateway.
func (m *Mock) Name() string {
	return ProviderMock
}

// CreateIntent implements Gateway.
func (m *Mock) CreateIntent(_ context.Context, req CreateIntentRequest) (Intent, error) {
	return Intent{
		ProviderOrderID: "mock_order_" + uuid.NewString(),
		AmountPaise:     req.AmountPaise,
		Currency:        req.Currency,
		PublicKeyID:     m.publicKeyID,
	}, nil
}

// VerifySignature implements Gateway. The mock provider only checks that the
// provider order matches and a provider payment id is present; the signature
// value itself is ignored.
func (m *Mock) VerifySignature(_ context.Context, req VerifyRequest) error {
	if req.ProviderOrderID == "" || req.ProviderOrderID != req.ExpectedProviderOrderID {
		return ErrOrderMismatch
	}
	if strings.TrimSpace(req.ProviderPaymentID) == "" {
		return ErrPaymentIDRequired
	}
	return nil
}

// Refund implements Gateway. Refunds succeed offline immediately.
func (m *Mock) Refund(_ context.Context, _ RefundRequest) (RefundResult, error) {
	return RefundResult{
		ProviderRefundID: "mock_refund_" + uuid.NewString(),
		Status:           "processed",
	}, nil
}

// ParseWebhook implements Gateway. It verifies the lowercase hex HMAC-SHA256
// signature over the exact raw body bytes, then decodes the JSON object.
func (m *Mock) ParseWebhook(rawBody []byte, signature string) (WebhookEvent, error) {
	if m == nil || m.webhookSecret == "" {
		return WebhookEvent{}, ErrInvalidSignature
	}
	sig := strings.TrimSpace(signature)
	if sig == "" {
		return WebhookEvent{}, ErrInvalidSignature
	}
	provided, err := hex.DecodeString(sig)
	if err != nil || len(provided) != sha256.Size || sig != hex.EncodeToString(provided) {
		return WebhookEvent{}, ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(m.webhookSecret))
	_, _ = mac.Write(rawBody)
	expected := mac.Sum(nil)
	if !hmac.Equal(provided, expected) {
		return WebhookEvent{}, ErrInvalidSignature
	}

	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return WebhookEvent{}, fmt.Errorf("%w: body must be a JSON object", ErrInvalidPayload)
	}
	var event WebhookEvent
	if err := json.Unmarshal(trimmed, &event); err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if strings.TrimSpace(event.ID) == "" || strings.TrimSpace(event.Type) == "" {
		return WebhookEvent{}, fmt.Errorf("%w: id and type are required", ErrInvalidPayload)
	}
	return event, nil
}
