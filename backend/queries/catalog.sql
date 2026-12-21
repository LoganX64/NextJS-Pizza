-- name: ListActiveCategories :many
SELECT * FROM categories
WHERE is_active
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: ListAllCategories :many
SELECT * FROM categories
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: GetCategoryByID :one
SELECT * FROM categories
WHERE id = $1;

-- name: GetCategoryBySlug :one
SELECT * FROM categories
WHERE slug = $1;

-- name: CreateCategory :one
INSERT INTO categories (
    id, slug, name, image_url, sort_order, is_active, kind
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories
SET slug = $2,
    name = $3,
    image_url = $4,
    sort_order = $5,
    is_active = $6,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeactivateCategory :execrows
UPDATE categories
SET is_active = false,
    updated_at = now()
WHERE id = $1;

-- name: DeleteProductCategoriesForCategory :exec
DELETE FROM product_categories
WHERE category_id = $1;

-- name: AddProductCategory :exec
INSERT INTO product_categories (product_id, category_id, sort_order)
VALUES ($1, $2, $3)
ON CONFLICT (product_id, category_id) DO UPDATE
SET sort_order = EXCLUDED.sort_order;

-- name: ListProductsByCuratedCategory :many
SELECT p.* FROM products p
JOIN product_categories pc ON pc.product_id = p.id
WHERE pc.category_id = $1 AND p.deleted_at IS NULL
ORDER BY pc.sort_order ASC, p.sort_order ASC, p.name ASC, p.id ASC;

-- name: ListCategoryIDsForProduct :many
SELECT pc.category_id FROM product_categories pc
WHERE pc.product_id = $1
ORDER BY pc.sort_order ASC, pc.created_at ASC;

-- name: GetProductBySlug :one
SELECT * FROM products
WHERE slug = $1 AND deleted_at IS NULL;

-- name: GetProductBySlugIncludingDeleted :one
SELECT * FROM products
WHERE slug = $1;

-- name: GetProductByID :one
SELECT * FROM products
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListAvailableProducts :many
SELECT * FROM products
WHERE deleted_at IS NULL AND is_available
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: ListCatalogProducts :many
SELECT * FROM products
WHERE deleted_at IS NULL
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: ListAllProductsIncludingDeleted :many
SELECT * FROM products
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: ListActiveSizes :many
SELECT * FROM sizes
WHERE is_active
ORDER BY sort_order ASC, id ASC;

-- name: ListAllSizes :many
SELECT * FROM sizes
ORDER BY sort_order ASC, id ASC;

-- name: ListActiveCrusts :many
SELECT * FROM crusts
WHERE is_active
ORDER BY sort_order ASC, id ASC;

-- name: ListAllCrusts :many
SELECT * FROM crusts
ORDER BY sort_order ASC, id ASC;

-- name: ListAvailableToppings :many
SELECT * FROM toppings
WHERE is_available
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: ListAllToppings :many
SELECT * FROM toppings
ORDER BY sort_order ASC, name ASC, id ASC;

-- name: GetToppingByID :one
SELECT * FROM toppings
WHERE id = $1;

-- name: GetToppingBySlug :one
SELECT * FROM toppings
WHERE slug = $1;

-- name: ListProductToppingIDs :many
SELECT topping_id FROM product_toppings
WHERE product_id = $1;

-- name: ListProductAvailableToppings :many
SELECT t.* FROM toppings t
JOIN product_toppings pt ON pt.topping_id = t.id
WHERE pt.product_id = $1 AND t.is_available
ORDER BY t.sort_order ASC, t.name ASC, t.id ASC;

-- name: ListAllProductToppings :many
SELECT product_id, topping_id FROM product_toppings
ORDER BY product_id ASC, topping_id ASC;
