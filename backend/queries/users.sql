-- name: CreateUser :one
INSERT INTO users (
    id, email, password_hash, full_name, phone, phone_verified_at, gender, avatar_key,
    role, email_verified_at, is_blocked, language, notifications_enabled, last_login_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14
)
RETURNING *;

-- name: LockUserByID :one
SELECT id FROM users
WHERE id = $1
FOR UPDATE;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1 AND deleted_at IS NULL;

-- name: UpdateUserProfile :one
UPDATE users
SET full_name = $2,
    phone = $3,
    gender = $4,
    avatar_key = $5,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateUserPreferences :one
UPDATE users
SET notifications_enabled = $2,
    language = $3,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: UpdateUserPassword :execrows
UPDATE users
SET password_hash = $2,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: SetUserEmailVerified :one
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, now()),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetUserLastLogin :exec
UPDATE users
SET last_login_at = now(),
    updated_at = now()
WHERE id = $1;

-- name: SetUserBlocked :one
UPDATE users
SET is_blocked = $2,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SetUserRole :one
UPDATE users
SET role = $2,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteUser :execrows
UPDATE users
SET deleted_at = now(),
    email = $2,
    full_name = 'Deleted user',
    phone = NULL,
    gender = NULL,
    avatar_key = 'neutral-default',
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: CountUsers :one
SELECT COUNT(*)::BIGINT FROM users WHERE deleted_at IS NULL;
