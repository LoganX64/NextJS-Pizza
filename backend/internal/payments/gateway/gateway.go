// Package gateway defines the payment provider boundary used by the payments
// service and the offline mock provider.
package gateway

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// Provider and webhook event constants.
const (
	ProviderMock = "mock"

	EventPaymentCaptured = "payment.captured"
	EventPaymentFailed   = "payment.failed"
	EventRefundProcessed = "refund.processed"
)

// Sentinel gateway errors.
var (
	ErrInvalidSignature  = errors.New("gateway: invalid signature")
	ErrInvalidPayload    = errors.New("gateway: invalid payload")
	ErrOrderMismatch     = errors.New("gateway: order mismatch")
	ErrPaymentIDRequired = errors.New("gateway: provider payment id is required")
)

// Gateway is the payment provider abstraction. The MVP ships only the offline
// mock provider.
type Gateway interface {
	Name() string
	CreateIntent(ctx context.Context, req CreateIntentRequest) (Intent, error)
	VerifySignature(ctx context.Context, req VerifyRequest) error
	ParseWebhook(rawBody []byte, signature string) (WebhookEvent, error)
	Refund(ctx context.Context, req RefundRequest) (RefundResult, error)
}

// CreateIntentRequest is the input for creating a provider payment intent.
type CreateIntentRequest struct {
	OrderID     uuid.UUID
	AmountPaise int64
	Currency    string
}

// Intent is the provider-side payment intent returned to the client.
type Intent struct {
	ProviderOrderID string
	AmountPaise     int64
	Currency        string
	PublicKeyID     string
}

// VerifyRequest is the payment verification request sent after client checkout.
type VerifyRequest struct {
	ProviderOrderID         string
	ProviderPaymentID       string
	Signature               string
	ExpectedProviderOrderID string
}

// RefundRequest is the input for issuing a provider refund.
type RefundRequest struct {
	OrderID           uuid.UUID
	PaymentID         uuid.UUID
	ProviderPaymentID string
	AmountPaise       int64
	Currency          string
	Reason            *string
}

// RefundResult is the provider response for a refund.
type RefundResult struct {
	ProviderRefundID string
	Status           string
}

// WebhookEvent is the provider webhook envelope.
type WebhookEvent struct {
	ID   string           `json:"id"`
	Type string           `json:"type"`
	Data WebhookEventData `json:"data"`
}

// WebhookEventData is the payload carried by a provider webhook event.
type WebhookEventData struct {
	ProviderOrderID   string `json:"providerOrderId"`
	ProviderPaymentID string `json:"providerPaymentId"`
	ProviderRefundID  string `json:"providerRefundId"`
	AmountPaise       int64  `json:"amountPaise"`
	Currency          string `json:"currency"`
	FailureReason     string `json:"failureReason"`
}
