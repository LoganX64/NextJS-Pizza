-- name: CreateOrder :one
INSERT INTO orders (
    id, order_number, user_id, status, payment_status, payment_method,
    address_snapshot, subtotal_paise, delivery_fee_paise, discount_paise,
    tax_paise, total_paise, currency, special_instructions, idempotency_key,
    placed_at, confirmed_at, estimated_delivery_at, delivered_at, cancelled_at,
    cancellation_reason
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10,
    $11, $12, $13, $14, $15,
    $16, $17, $18, $19, $20,
    $21
)
RETURNING *;

-- name: GetOrderByID :one
SELECT * FROM orders
WHERE id = $1;

-- name: GetOrderByNumber :one
SELECT * FROM orders
WHERE order_number = $1;

-- name: GetOrderByIdempotencyKey :one
SELECT * FROM orders
WHERE user_id = $1 AND idempotency_key = $2;

-- name: GetActiveOrderByUser :one
SELECT * FROM orders
WHERE user_id = $1
  AND status NOT IN ('delivered', 'cancelled')
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListOrdersByUser :many
SELECT * FROM orders
WHERE user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountOrdersByUser :one
SELECT COUNT(*)::BIGINT FROM orders
WHERE user_id = $1;

-- name: UpdateOrderStatus :one
UPDATE orders
SET status = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateOrderPaymentStatus :one
UPDATE orders
SET payment_status = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateOrderPlacement :one
UPDATE orders
SET status = $2,
    payment_status = $3,
    placed_at = $4,
    estimated_delivery_at = $5,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateOrderCancellation :one
UPDATE orders
SET status = 'cancelled',
    cancelled_at = now(),
    cancellation_reason = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: NextOrderNumberCounter :one
INSERT INTO order_number_counters (day, last_value)
VALUES ($1::date, 1)
ON CONFLICT (day) DO UPDATE
SET last_value = order_number_counters.last_value + 1
RETURNING last_value;

-- name: CreateOrderItem :one
INSERT INTO order_items (
    id, order_id, product_id, product_slug, name_snapshot, image_snapshot,
    category_snapshot, is_veg_snapshot, size_slug, size_label, size_delta_paise,
    crust_slug, crust_label, crust_delta_paise, base_price_paise, toppings_snapshot,
    unit_price_paise, quantity, line_total_paise
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    $12, $13, $14, $15, $16,
    $17, $18, $19
)
RETURNING *;

-- name: ListOrderItemsByOrder :many
SELECT * FROM order_items
WHERE order_id = $1
ORDER BY created_at ASC, id ASC;

-- name: AddOrderStatusHistory :one
INSERT INTO order_status_history (
    id, order_id, from_status, to_status, note, changed_by_user_id
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: ListOrderStatusHistoryByOrder :many
SELECT * FROM order_status_history
WHERE order_id = $1
ORDER BY created_at ASC, id ASC;
