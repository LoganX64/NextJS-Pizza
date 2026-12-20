-- name: EnsureCart :one
INSERT INTO carts (id, user_id)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET updated_at = carts.updated_at
RETURNING *;

-- name: GetCartByUserID :one
SELECT * FROM carts
WHERE user_id = $1;

-- name: GetCartByID :one
SELECT * FROM carts
WHERE id = $1;

-- name: TouchCart :exec
UPDATE carts
SET updated_at = now()
WHERE id = $1;

-- name: ListCartItemsByCart :many
SELECT * FROM cart_items
WHERE cart_id = $1
ORDER BY created_at ASC, id ASC;

-- name: ListCartItemToppingsByCart :many
SELECT ci.id AS cart_item_id, t.*
FROM cart_item_toppings cit
JOIN cart_items ci ON ci.id = cit.cart_item_id
JOIN toppings t ON t.id = cit.topping_id
WHERE ci.cart_id = $1
ORDER BY t.sort_order ASC, t.name ASC, t.id ASC;

-- name: GetCartItemByCustomizationKey :one
SELECT * FROM cart_items
WHERE cart_id = $1 AND customization_key = $2;

-- name: GetCartItemByIDForCart :one
SELECT * FROM cart_items
WHERE id = $1 AND cart_id = $2;

-- name: CountCartItems :one
SELECT COUNT(*)::BIGINT FROM cart_items
WHERE cart_id = $1;

-- name: InsertCartItem :one
INSERT INTO cart_items (
    id, cart_id, product_id, size_slug, crust_slug, quantity,
    topping_ids, unit_price_paise, customization_key
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9
)
RETURNING *;

-- name: UpdateCartItem :one
UPDATE cart_items
SET size_slug = $3,
    crust_slug = $4,
    quantity = $5,
    topping_ids = $6,
    unit_price_paise = $7,
    updated_at = now()
WHERE id = $1 AND cart_id = $2
RETURNING *;

-- name: DeleteCartItem :execrows
DELETE FROM cart_items
WHERE id = $1 AND cart_id = $2;

-- name: DeleteCartItemsByCart :exec
DELETE FROM cart_items
WHERE cart_id = $1;

-- name: InsertCartItemTopping :exec
INSERT INTO cart_item_toppings (cart_item_id, topping_id)
VALUES ($1, $2)
ON CONFLICT (cart_item_id, topping_id) DO NOTHING;

-- name: DeleteCartItemToppings :exec
DELETE FROM cart_item_toppings
WHERE cart_item_id = $1;
