package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestM2AuthSchemaConstraints(t *testing.T) {
	_, pool := m2Setup(t)

	// Defaults and case-insensitive email (citext).
	userID := newUUID(t)
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash, full_name) VALUES ($1, 'MixedCase@Example.com', 'hash', 'Mixed Case')`, userID)

	var role, language, avatarKey, email string
	var notifications, blocked bool
	if err := pool.QueryRow(context.Background(), `SELECT role, language, avatar_key, email, notifications_enabled, is_blocked FROM users WHERE id = $1`, userID).
		Scan(&role, &language, &avatarKey, &email, &notifications, &blocked); err != nil {
		t.Fatalf("read user defaults: %v", err)
	}
	if role != "customer" || language != "english" || avatarKey != "neutral-default" || email != "MixedCase@Example.com" || !notifications || blocked {
		t.Errorf("unexpected defaults: role=%q language=%q avatar=%q email=%q notifications=%t blocked=%t", role, language, avatarKey, email, notifications, blocked)
	}

	var lookedUp uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, "mixedcase@example.com").Scan(&lookedUp); err != nil {
		t.Fatalf("citext lookup failed: %v", err)
	}
	if lookedUp != userID {
		t.Errorf("citext lookup id = %s, want %s", lookedUp, userID)
	}

	// Unique email is case-insensitive.
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash, full_name) VALUES ($1, 'mixedcase@EXAMPLE.com', 'hash', 'Duplicate')`, []any{newUUID(t)}, "23505")
	// CHECK constraints and NOT NULL.
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash, full_name, role) VALUES ($1, 'bad-role@example.com', 'hash', 'Bad Role', 'owner')`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash, full_name, gender) VALUES ($1, 'bad-gender@example.com', 'hash', 'Bad Gender', 'unknown')`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash, full_name, language) VALUES ($1, 'bad-lang@example.com', 'hash', 'Bad Lang', 'french')`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash, full_name) VALUES ($1, NULL, 'hash', 'No Email')`, []any{newUUID(t)}, "23502")
	expectPgError(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ($1, 'no-name@example.com', 'hash')`, []any{newUUID(t)}, "23502")

	// Refresh tokens: FK, unique token hash, cascade with the user.
	mustExec(t, pool, `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at) VALUES ($1, $2, 'refresh-hash-1', $3, now() + interval '1 day')`, newUUID(t), userID, newUUID(t))
	expectPgError(t, pool, `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at) VALUES ($1, $2, 'refresh-hash-1', $3, now() + interval '1 day')`, []any{newUUID(t), userID, newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, expires_at) VALUES ($1, $2, 'refresh-hash-2', $3, now() + interval '1 day')`, []any{newUUID(t), newUUID(t), newUUID(t)}, "23503")

	// Email OTP codes: enum and non-negative attempts.
	mustExec(t, pool, `INSERT INTO email_otp_codes (id, user_id, code_hash, expires_at) VALUES ($1, $2, 'otp-hash-1', now() + interval '10 minutes')`, newUUID(t), userID)
	if got := queryString(t, pool, `SELECT purpose FROM email_otp_codes WHERE user_id = $1 LIMIT 1`, userID); got != "email_verification" {
		t.Errorf("otp purpose default = %q, want email_verification", got)
	}
	expectPgError(t, pool, `INSERT INTO email_otp_codes (id, user_id, purpose, code_hash, expires_at) VALUES ($1, $2, 'password_reset', 'otp-hash-2', now())`, []any{newUUID(t), userID}, "23514")
	expectPgError(t, pool, `INSERT INTO email_otp_codes (id, user_id, code_hash, expires_at, attempts) VALUES ($1, $2, 'otp-hash-3', now(), -1)`, []any{newUUID(t), userID}, "23514")

	// Password reset action tokens: purpose check and unique token hash.
	mustExec(t, pool, `INSERT INTO auth_action_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'password_reset', 'action-hash-1', now() + interval '1 hour')`, newUUID(t), userID)
	expectPgError(t, pool, `INSERT INTO auth_action_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'password_reset', 'action-hash-1', now() + interval '1 hour')`, []any{newUUID(t), userID}, "23505")
	expectPgError(t, pool, `INSERT INTO auth_action_tokens (id, user_id, purpose, token_hash, expires_at) VALUES ($1, $2, 'email_verification', 'action-hash-2', now() + interval '1 hour')`, []any{newUUID(t), userID}, "23514")

	// OAuth accounts: provider whitelist and (provider, provider_user_id) uniqueness.
	mustExec(t, pool, `INSERT INTO oauth_accounts (id, user_id, provider, provider_user_id) VALUES ($1, $2, 'google', 'google-user-1')`, newUUID(t), userID)
	expectPgError(t, pool, `INSERT INTO oauth_accounts (id, user_id, provider, provider_user_id) VALUES ($1, $2, 'google', 'google-user-1')`, []any{newUUID(t), userID}, "23505")
	expectPgError(t, pool, `INSERT INTO oauth_accounts (id, user_id, provider, provider_user_id) VALUES ($1, $2, 'twitter', 'twitter-user-1')`, []any{newUUID(t), userID}, "23514")
	expectPgError(t, pool, `INSERT INTO oauth_accounts (id, user_id, provider, provider_user_id) VALUES ($1, $2, 'google', 'google-user-2')`, []any{newUUID(t), newUUID(t)}, "23503")

	// Deleting the user cascades every auth table.
	mustExec(t, pool, `DELETE FROM users WHERE id = $1`, userID)
	for _, table := range []string{"refresh_tokens", "email_otp_codes", "auth_action_tokens", "oauth_accounts"} {
		if got := queryInt(t, pool, `SELECT count(*) FROM `+table+` WHERE user_id = $1`, userID); got != 0 {
			t.Errorf("%s rows after user delete = %d, want 0", table, got)
		}
	}
}
