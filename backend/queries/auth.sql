-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (
    id, user_id, token_hash, family_id, expires_at, revoked_at,
    replaced_by_token_id, user_agent, ip, last_used_at
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10
)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1;

-- name: GetRefreshTokenByID :one
SELECT * FROM refresh_tokens
WHERE id = $1;

-- name: ListRefreshTokensByFamily :many
SELECT * FROM refresh_tokens
WHERE family_id = $1
ORDER BY created_at ASC, id ASC;

-- name: ListActiveRefreshTokensByUser :many
SELECT * FROM refresh_tokens
WHERE user_id = $1
  AND revoked_at IS NULL
  AND expires_at > now()
ORDER BY last_used_at DESC NULLS LAST, created_at DESC, id DESC;

-- name: RevokeRefreshToken :execrows
UPDATE refresh_tokens
SET revoked_at = now(),
    updated_at = now()
WHERE id = $1 AND revoked_at IS NULL;

-- name: RotateRefreshToken :execrows
UPDATE refresh_tokens
SET revoked_at = now(),
    replaced_by_token_id = $2,
    updated_at = now()
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = now(),
    updated_at = now()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = now(),
    updated_at = now()
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshTokensExceptFamily :exec
UPDATE refresh_tokens
SET revoked_at = now(),
    updated_at = now()
WHERE user_id = $1 AND family_id <> $2 AND revoked_at IS NULL;

-- name: GetRefreshTokenByHashForUpdate :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: RevokeUserRefreshTokenByID :execrows
UPDATE refresh_tokens
SET revoked_at = now(),
    updated_at = now()
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: TouchRefreshToken :exec
UPDATE refresh_tokens
SET last_used_at = now(),
    updated_at = now()
WHERE id = $1;

-- name: CreateEmailOTPCode :one
INSERT INTO email_otp_codes (
    id, user_id, purpose, code_hash, expires_at
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: InvalidateEmailOTPCodes :exec
UPDATE email_otp_codes
SET consumed_at = now()
WHERE user_id = $1 AND purpose = $2 AND consumed_at IS NULL;

-- name: GetLatestEmailOTPCode :one
SELECT * FROM email_otp_codes
WHERE user_id = $1
  AND purpose = $2
  AND consumed_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: GetLatestEmailOTPCodeForUpdate :one
SELECT * FROM email_otp_codes
WHERE user_id = $1
  AND purpose = $2
  AND consumed_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT 1
FOR UPDATE;

-- name: IncrementEmailOTPCodeAttempts :one
UPDATE email_otp_codes
SET attempts = attempts + 1
WHERE id = $1
RETURNING *;

-- name: ConsumeEmailOTPCode :execrows
UPDATE email_otp_codes
SET consumed_at = now()
WHERE id = $1 AND consumed_at IS NULL;

-- name: DeleteStaleEmailOTPCodes :execrows
DELETE FROM email_otp_codes
WHERE expires_at < now() OR consumed_at IS NOT NULL;

-- name: DeleteExcessEmailOTPCodes :execrows
DELETE FROM email_otp_codes
WHERE id IN (
    SELECT id FROM (
        SELECT id, row_number() OVER (
            PARTITION BY user_id, purpose
            ORDER BY created_at DESC, id DESC
        ) AS rn
        FROM email_otp_codes
        WHERE consumed_at IS NULL AND expires_at >= now()
    ) ranked
    WHERE rn > 1
);

-- name: CreateAuthActionToken :one
INSERT INTO auth_action_tokens (
    id, user_id, purpose, token_hash, expires_at
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: GetAuthActionTokenByHash :one
SELECT * FROM auth_action_tokens
WHERE token_hash = $1
  AND purpose = $2
  AND used_at IS NULL
  AND expires_at > now();

-- name: MarkAuthActionTokenUsed :execrows
UPDATE auth_action_tokens
SET used_at = now()
WHERE id = $1 AND used_at IS NULL;

-- name: DeleteStaleAuthActionTokens :execrows
DELETE FROM auth_action_tokens
WHERE expires_at < now() OR used_at IS NOT NULL;

-- name: UpsertOAuthAccount :one
INSERT INTO oauth_accounts (
    id, user_id, provider, provider_user_id, email
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (provider, provider_user_id) DO UPDATE
SET email = EXCLUDED.email,
    updated_at = now()
RETURNING *;
