-- Seed-only idempotent upserts. Used by internal/seed (cmd/seed).

-- name: SeedUpsertRestaurant :one
INSERT INTO restaurants (
    id, slug, name, tagline, description, phone, email, address_line1,
    city, state, postal_code, country, currency, timezone, delivery_fee_paise,
    free_delivery_threshold_paise, min_order_paise, estimated_delivery_minutes,
    is_accepting_orders, tax_inclusive, social_links
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14, $15,
    $16, $17, $18,
    $19, $20, $21
)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    tagline = EXCLUDED.tagline,
    description = EXCLUDED.description,
    phone = EXCLUDED.phone,
    email = EXCLUDED.email,
    address_line1 = EXCLUDED.address_line1,
    city = EXCLUDED.city,
    state = EXCLUDED.state,
    postal_code = EXCLUDED.postal_code,
    country = EXCLUDED.country,
    currency = EXCLUDED.currency,
    timezone = EXCLUDED.timezone,
    delivery_fee_paise = EXCLUDED.delivery_fee_paise,
    free_delivery_threshold_paise = EXCLUDED.free_delivery_threshold_paise,
    min_order_paise = EXCLUDED.min_order_paise,
    estimated_delivery_minutes = EXCLUDED.estimated_delivery_minutes,
    is_accepting_orders = EXCLUDED.is_accepting_orders,
    tax_inclusive = EXCLUDED.tax_inclusive,
    social_links = EXCLUDED.social_links,
    updated_at = now()
RETURNING id, slug, catalog_version;

-- name: SeedUpsertOpeningHour :exec
INSERT INTO opening_hours (
    id, restaurant_id, day_of_week, is_closed, opens_at, closes_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (restaurant_id, day_of_week) DO UPDATE
SET is_closed = EXCLUDED.is_closed,
    opens_at = EXCLUDED.opens_at,
    closes_at = EXCLUDED.closes_at,
    updated_at = now();

-- name: SeedUpsertCategory :one
INSERT INTO categories (
    id, slug, name, image_url, sort_order, is_active, kind
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    image_url = EXCLUDED.image_url,
    sort_order = EXCLUDED.sort_order,
    is_active = EXCLUDED.is_active,
    kind = EXCLUDED.kind,
    updated_at = now()
RETURNING id;

-- name: SeedClearCategoryProducts :exec
DELETE FROM product_categories
WHERE category_id = $1;

-- name: SeedAddCategoryProduct :exec
INSERT INTO product_categories (product_id, category_id, sort_order)
VALUES ($1, $2, $3)
ON CONFLICT (product_id, category_id) DO UPDATE
SET sort_order = EXCLUDED.sort_order;

-- name: SeedUpsertSize :exec
INSERT INTO sizes (
    id, slug, label, price_delta_paise, sort_order, is_active
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (slug) DO UPDATE
SET label = EXCLUDED.label,
    price_delta_paise = EXCLUDED.price_delta_paise,
    sort_order = EXCLUDED.sort_order,
    is_active = EXCLUDED.is_active,
    updated_at = now();

-- name: SeedUpsertCrust :exec
INSERT INTO crusts (
    id, slug, label, price_delta_paise, sort_order, is_active
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (slug) DO UPDATE
SET label = EXCLUDED.label,
    price_delta_paise = EXCLUDED.price_delta_paise,
    sort_order = EXCLUDED.sort_order,
    is_active = EXCLUDED.is_active,
    updated_at = now();

-- name: SeedUpsertTopping :exec
INSERT INTO toppings (
    id, slug, name, image_url, price_paise, is_veg, is_available, sort_order
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    image_url = EXCLUDED.image_url,
    price_paise = EXCLUDED.price_paise,
    is_veg = EXCLUDED.is_veg,
    is_available = EXCLUDED.is_available,
    sort_order = EXCLUDED.sort_order,
    updated_at = now();

-- name: SeedUpsertProduct :one
INSERT INTO products (
    id, slug, name, description, image_url, category_type, base_price_paise,
    is_veg, shape, is_available, is_popular, popular_rank, popular_tag,
    is_recommended, recommendation_rank, sort_order
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12, $13,
    $14, $15, $16
)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    description = EXCLUDED.description,
    image_url = EXCLUDED.image_url,
    category_type = EXCLUDED.category_type,
    base_price_paise = EXCLUDED.base_price_paise,
    is_veg = EXCLUDED.is_veg,
    shape = EXCLUDED.shape,
    is_available = EXCLUDED.is_available,
    is_popular = EXCLUDED.is_popular,
    popular_rank = EXCLUDED.popular_rank,
    popular_tag = EXCLUDED.popular_tag,
    is_recommended = EXCLUDED.is_recommended,
    recommendation_rank = EXCLUDED.recommendation_rank,
    sort_order = EXCLUDED.sort_order,
    deleted_at = NULL,
    updated_at = now()
RETURNING id;
