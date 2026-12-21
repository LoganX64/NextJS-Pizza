package payments

import (
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
)

// PaymentIntent is the data payload of POST /orders/{idOrNumber}/payments
// (OpenAPI PaymentIntent schema).
type PaymentIntent struct {
	PaymentID       string `json:"paymentId"`
	Provider        string `json:"provider"`
	ProviderOrderID string `json:"providerOrderId"`
	AmountPaise     int64  `json:"amountPaise"`
	Currency        string `json:"currency"`
	PublicKeyID     string `json:"publicKeyId"`
}

// VerifyRequest is the JSON body of POST /orders/{idOrNumber}/payments/verify
// (OpenAPI PaymentVerifyRequest schema) and the service argument.
type VerifyRequest struct {
	ProviderOrderID   string `json:"providerOrderId"`
	ProviderPaymentID string `json:"providerPaymentId"`
	Signature         string `json:"signature"`
}

// OrderPayment is the data payload of the verify endpoint: the updated order
// plus its captured payment.
type OrderPayment struct {
	Order   orders.Order   `json:"order"`
	Payment orders.Payment `json:"payment"`
}

// Refund is the refund ledger DTO (OpenAPI Refund schema).
type Refund struct {
	ID               string  `json:"id"`
	OrderID          string  `json:"orderId"`
	PaymentID        string  `json:"paymentId"`
	AmountPaise      int64   `json:"amountPaise"`
	Reason           *string `json:"reason"`
	ProviderRefundID *string `json:"providerRefundId"`
	Status           string  `json:"status"`
	CreatedAt        string  `json:"createdAt"`
	ProcessedAt      *string `json:"processedAt"`
}

// AdminRefundRequest is the JSON body of POST /admin/orders/{id}/refunds. Both
// fields are optional; an omitted AmountPaise refunds the full remaining
// captured amount.
type AdminRefundRequest struct {
	AmountPaise *int64  `json:"amountPaise"`
	Reason      *string `json:"reason"`
}

// AdminPaymentFilters are the validated filters for GET /admin/payments.
// FromDate and ToDate are inclusive IST calendar dates formatted YYYY-MM-DD;
// the service converts them to UTC half-open timestamptz bounds.
type AdminPaymentFilters struct {
	Status   string
	Provider string
	FromDate string
	ToDate   string
	Page     int
	Limit    int
}

// AdminRefundFilters are the validated filters for GET /admin/refunds.
type AdminRefundFilters struct {
	Status string
	Page   int
	Limit  int
}

// refundFromRow converts a persisted refund row into its API DTO. Timestamps
// are RFC3339 UTC with a Z suffix; processedAt stays null until processed.
func refundFromRow(row sqlc.Refund) Refund {
	reason := textPointer(row.Reason)
	providerRefundID := textPointer(row.ProviderRefundID)
	var processedAt *string
	if row.ProcessedAt.Valid {
		value := row.ProcessedAt.Time.UTC().Format(time.RFC3339)
		processedAt = &value
	}
	return Refund{
		ID:               row.ID.String(),
		OrderID:          row.OrderID.String(),
		PaymentID:        row.PaymentID.String(),
		AmountPaise:      row.AmountPaise,
		Reason:           reason,
		ProviderRefundID: providerRefundID,
		Status:           row.Status,
		CreatedAt:        row.CreatedAt.Time.UTC().Format(time.RFC3339),
		ProcessedAt:      processedAt,
	}
}
