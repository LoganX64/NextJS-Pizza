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

-- name: ListAdminCategories :many
SELECT c.id, c.slug, c.name, c.image_url, c.sort_order, c.is_active, c.kind, c.created_at, c.updated_at,
    (CASE c.slug
        WHEN 'all' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL)
        WHEN 'veg' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'pizza' AND p.is_veg IS TRUE)
        WHEN 'non-veg' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'pizza' AND p.is_veg IS FALSE)
        WHEN 'beverages' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'beverage')
        WHEN 'desserts' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'dessert')
        ELSE (SELECT COUNT(*)::BIGINT FROM product_categories pc JOIN products p ON p.id = pc.product_id
              WHERE pc.category_id = c.id AND p.deleted_at IS NULL)
    END)::BIGINT AS product_count
FROM categories c
ORDER BY c.sort_order ASC, c.name ASC, c.id ASC;

-- name: GetAdminCategory :one
SELECT c.id, c.slug, c.name, c.image_url, c.sort_order, c.is_active, c.kind, c.created_at, c.updated_at,
    (CASE c.slug
        WHEN 'all' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL)
        WHEN 'veg' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'pizza' AND p.is_veg IS TRUE)
        WHEN 'non-veg' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'pizza' AND p.is_veg IS FALSE)
        WHEN 'beverages' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'beverage')
        WHEN 'desserts' THEN (SELECT COUNT(*)::BIGINT FROM products p WHERE p.deleted_at IS NULL AND p.category_type = 'dessert')
        ELSE (SELECT COUNT(*)::BIGINT FROM product_categories pc JOIN products p ON p.id = pc.product_id
              WHERE pc.category_id = c.id AND p.deleted_at IS NULL)
    END)::BIGINT AS product_count
FROM categories c
WHERE c.id = $1;

-- name: DeleteProductCategoriesForProduct :exec
DELETE FROM product_categories
WHERE product_id = $1;

-- name: AddProductTopping :exec
INSERT INTO product_toppings (product_id, topping_id)
VALUES ($1, $2)
ON CONFLICT (product_id, topping_id) DO NOTHING;

-- name: DeleteProductToppingsForProduct :exec
DELETE FROM product_toppings
WHERE product_id = $1;

-- name: CreateProduct :one
INSERT INTO products (
    id, slug, name, description, image_url, category_type, base_price_paise,
    is_veg, shape, is_available, is_popular, popular_rank, popular_tag,
    is_recommended, recommendation_rank, sort_order
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13,
    $14, $15, $16
)
RETURNING *;

-- name: UpdateProduct :one
UPDATE products
SET slug = $2,
    name = $3,
    description = $4,
    image_url = $5,
    category_type = $6,
    base_price_paise = $7,
    is_veg = $8,
    shape = $9,
    is_available = $10,
    is_popular = $11,
    popular_rank = $12,
    popular_tag = $13,
    is_recommended = $14,
    recommendation_rank = $15,
    sort_order = $16,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteProduct :execrows
UPDATE products
SET deleted_at = now(),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: SetProductAvailability :one
UPDATE products
SET is_available = $2,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: GetAdminProductByID :one
SELECT * FROM products
WHERE id = $1;

-- name: ListAdminProducts :many
SELECT * FROM products p
WHERE (sqlc.arg('include_deleted')::boolean OR p.deleted_at IS NULL)
  AND (sqlc.narg('category_type')::text IS NULL OR p.category_type = sqlc.narg('category_type')::text)
  AND (sqlc.narg('diet')::text IS NULL
       OR (sqlc.narg('diet')::text = 'veg' AND p.is_veg IS TRUE)
       OR (sqlc.narg('diet')::text = 'non-veg' AND p.is_veg IS FALSE))
  AND (sqlc.narg('is_available')::boolean IS NULL OR p.is_available = sqlc.narg('is_available')::boolean)
  AND (sqlc.narg('q')::text IS NULL
       OR strpos(lower(p.name), lower(sqlc.narg('q')::text)) > 0
       OR strpos(lower(p.description), lower(sqlc.narg('q')::text)) > 0)
ORDER BY p.sort_order ASC, p.name ASC, p.id ASC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAdminProducts :one
SELECT COUNT(*)::BIGINT FROM products p
WHERE (sqlc.arg('include_deleted')::boolean OR p.deleted_at IS NULL)
  AND (sqlc.narg('category_type')::text IS NULL OR p.category_type = sqlc.narg('category_type')::text)
  AND (sqlc.narg('diet')::text IS NULL
       OR (sqlc.narg('diet')::text = 'veg' AND p.is_veg IS TRUE)
       OR (sqlc.narg('diet')::text = 'non-veg' AND p.is_veg IS FALSE))
  AND (sqlc.narg('is_available')::boolean IS NULL OR p.is_available = sqlc.narg('is_available')::boolean)
  AND (sqlc.narg('q')::text IS NULL
       OR strpos(lower(p.name), lower(sqlc.narg('q')::text)) > 0
       OR strpos(lower(p.description), lower(sqlc.narg('q')::text)) > 0);

-- name: CreateTopping :one
INSERT INTO toppings (
    id, slug, name, image_url, price_paise, is_veg, is_available, sort_order
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: UpdateTopping :one
UPDATE toppings
SET slug = $2,
    name = $3,
    image_url = $4,
    price_paise = $5,
    is_veg = $6,
    is_available = $7,
    sort_order = $8,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DisableTopping :execrows
UPDATE toppings
SET is_available = false,
    updated_at = now()
WHERE id = $1;

-- name: UpdateSizeOption :one
UPDATE sizes
SET label = $2,
    price_delta_paise = $3,
    sort_order = $4,
    is_active = $5,
    updated_at = now()
WHERE slug = $1
RETURNING *;

-- name: UpdateCrustOption :one
UPDATE crusts
SET label = $2,
    price_delta_paise = $3,
    sort_order = $4,
    is_active = $5,
    updated_at = now()
WHERE slug = $1
RETURNING *;
