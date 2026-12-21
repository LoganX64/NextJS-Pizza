-- name: CreatePayment :one
INSERT INTO payments (
    id, order_id, provider, provider_order_id, provider_payment_id,
    provider_signature, amount_paise, currency, status, method,
    failure_reason, raw_response, idempotency_key
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10,
    $11, $12, $13
)
RETURNING *;

-- name: GetPaymentByID :one
SELECT * FROM payments
WHERE id = $1;

-- name: GetPaymentByProviderOrderID :one
SELECT * FROM payments
WHERE provider = $1 AND provider_order_id = $2;

-- name: ListPaymentsByOrder :many
SELECT * FROM payments
WHERE order_id = $1
ORDER BY created_at DESC, id DESC;

-- name: UpdatePaymentStatus :one
UPDATE payments
SET status = $2,
    provider_payment_id = $3,
    provider_signature = $4,
    failure_reason = $5,
    raw_response = $6,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CreateRefund :one
INSERT INTO refunds (
    id, payment_id, order_id, amount_paise, reason, provider_refund_id,
    status, created_by_user_id, processed_at
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9
)
RETURNING *;

-- name: ListRefundsByOrder :many
SELECT * FROM refunds
WHERE order_id = $1
ORDER BY created_at DESC, id DESC;

-- name: ListRefundsByPayment :many
SELECT * FROM refunds
WHERE payment_id = $1
ORDER BY created_at DESC, id DESC;

-- name: SumProcessedRefundsByOrder :one
SELECT COALESCE(SUM(amount_paise), 0)::BIGINT FROM refunds
WHERE order_id = $1 AND status = 'processed';

-- name: GetFirstPaymentByOrder :one
SELECT * FROM payments
WHERE order_id = $1
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: GetCapturedPaymentByOrder :one
SELECT * FROM payments
WHERE order_id = $1 AND status = 'captured'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: GetLatestPaymentByOrder :one
SELECT * FROM payments
WHERE order_id = $1
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: UpdatePaymentStatusOnly :one
UPDATE payments
SET status = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;
