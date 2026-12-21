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

-- name: ClearExpiredPaymentIdempotencyKeys :exec
UPDATE payments
SET idempotency_key = NULL
WHERE order_id = $1
  AND idempotency_key IS NOT NULL
  AND created_at < now() - INTERVAL '24 hours';

-- name: GetPaymentByIdempotencyKey :one
SELECT * FROM payments
WHERE order_id = $1 AND idempotency_key = $2;

-- name: GetReusablePaymentForOrder :one
SELECT * FROM payments
WHERE order_id = $1
  AND status = 'created'
  AND provider_order_id IS NULL
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: UpdatePaymentIntent :one
UPDATE payments
SET provider_order_id = $2,
    idempotency_key = $3,
    raw_response = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: GetPaymentForUpdate :one
SELECT * FROM payments
WHERE id = $1
FOR UPDATE;

-- name: GetPaymentByProviderPaymentID :one
SELECT * FROM payments
WHERE provider = $1 AND provider_payment_id = $2;

-- name: GetRefundablePaymentByOrder :one
SELECT * FROM payments
WHERE order_id = $1
  AND status IN ('captured', 'partially_refunded')
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: SumProcessedRefundsByPayment :one
SELECT COALESCE(SUM(amount_paise), 0)::BIGINT FROM refunds
WHERE payment_id = $1 AND status = 'processed';

-- name: GetRefundByProviderRefundID :one
SELECT * FROM refunds
WHERE provider_refund_id = $1;

-- name: MarkRefundProcessed :one
UPDATE refunds
SET status = 'processed',
    processed_at = $2
WHERE id = $1
RETURNING *;

-- name: MarkPaymentFailed :one
UPDATE payments
SET status = 'failed',
    failure_reason = $2,
    raw_response = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListAdminPayments :many
SELECT * FROM payments
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('provider')::text IS NULL OR provider = sqlc.narg('provider')::text)
  AND (sqlc.narg('from_ts')::timestamptz IS NULL OR created_at >= sqlc.narg('from_ts')::timestamptz)
  AND (sqlc.narg('to_ts')::timestamptz IS NULL OR created_at < sqlc.narg('to_ts')::timestamptz)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAdminPayments :one
SELECT COUNT(*)::BIGINT FROM payments
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('provider')::text IS NULL OR provider = sqlc.narg('provider')::text)
  AND (sqlc.narg('from_ts')::timestamptz IS NULL OR created_at >= sqlc.narg('from_ts')::timestamptz)
  AND (sqlc.narg('to_ts')::timestamptz IS NULL OR created_at < sqlc.narg('to_ts')::timestamptz);

-- name: ListAdminRefunds :many
SELECT * FROM refunds
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAdminRefunds :one
SELECT COUNT(*)::BIGINT FROM refunds
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text);
