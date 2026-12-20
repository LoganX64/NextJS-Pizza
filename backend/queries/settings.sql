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
