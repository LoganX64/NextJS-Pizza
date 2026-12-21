-- name: GetRestaurant :one
SELECT * FROM restaurants
ORDER BY created_at ASC, id ASC
LIMIT 1;

-- name: GetRestaurantBySlug :one
SELECT * FROM restaurants
WHERE slug = $1;

-- name: ListOpeningHours :many
SELECT * FROM opening_hours
WHERE restaurant_id = $1
ORDER BY day_of_week ASC;

-- name: BumpCatalogVersion :one
UPDATE restaurants
SET catalog_version = catalog_version + 1,
    updated_at = now()
WHERE id = $1
RETURNING catalog_version;

-- name: UpdateRestaurantSettings :one
UPDATE restaurants
SET name = $2,
    tagline = $3,
    description = $4,
    phone = $5,
    email = $6,
    address_line1 = $7,
    address_line2 = $8,
    city = $9,
    state = $10,
    postal_code = $11,
    country = $12,
    latitude = $13,
    longitude = $14,
    timezone = $15,
    delivery_fee_paise = $16,
    free_delivery_threshold_paise = $17,
    min_order_paise = $18,
    estimated_delivery_minutes = $19,
    is_accepting_orders = $20,
    tax_inclusive = $21,
    social_links = $22,
    catalog_version = catalog_version + 1,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpsertOpeningHour :exec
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
