-- name: CreateAddress :one
INSERT INTO addresses (
    id, user_id, label, recipient_name, phone, line1, line2, city, state,
    postal_code, country, latitude, longitude, is_default
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9,
    $10, $11, $12, $13, $14
)
RETURNING *;

-- name: ListAddressesByUser :many
SELECT * FROM addresses
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY is_default DESC, created_at ASC, id ASC;

-- name: GetAddressByIDForUser :one
SELECT * FROM addresses
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: CountActiveAddressesByUser :one
SELECT COUNT(*)::BIGINT FROM addresses
WHERE user_id = $1 AND deleted_at IS NULL;

-- name: LockActiveAddressesByUser :many
SELECT id FROM addresses
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY id
FOR UPDATE;

-- name: UnsetDefaultAddresses :exec
UPDATE addresses
SET is_default = false,
    updated_at = now()
WHERE user_id = $1 AND is_default AND deleted_at IS NULL;

-- name: SetAddressDefault :one
UPDATE addresses
SET is_default = true,
    updated_at = now()
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateAddress :one
UPDATE addresses
SET label = $3,
    recipient_name = $4,
    phone = $5,
    line1 = $6,
    line2 = $7,
    city = $8,
    state = $9,
    postal_code = $10,
    country = $11,
    latitude = $12,
    longitude = $13,
    is_default = $14,
    updated_at = now()
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteAddress :execrows
UPDATE addresses
SET deleted_at = now(),
    is_default = false,
    updated_at = now()
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: PromoteOldestAddressAsDefault :one
UPDATE addresses AS a
SET is_default = true,
    updated_at = now()
WHERE a.id = (
    SELECT b.id FROM addresses AS b
    WHERE b.user_id = $1 AND b.deleted_at IS NULL
    ORDER BY b.created_at ASC, b.id ASC
    LIMIT 1
)
RETURNING a.*;
