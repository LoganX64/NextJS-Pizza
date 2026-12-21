package tests

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM3ForgotPasswordAndResetFlow(t *testing.T) {
	app := newM3App(t, nil)
	session := registerAndVerify(t, app, "reset@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "reset@example.com")

	// Validation errors.
	for _, tc := range []struct {
		name string
		body any
	}{
		{"invalid email", map[string]any{"email": "bad"}},
		{"missing email", map[string]any{}},
		{"malformed JSON", `{"email":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", tc.body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		})
	}

	// Unknown email: generic 202, no email, no token row.
	w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "unknown-reset@example.com"})
	if w.Code != http.StatusAccepted {
		t.Fatalf("unknown forgot-password status = %d, body=%s", w.Code, w.Body.String())
	}
	var msg struct {
		Message string `json:"message"`
	}
	m3DecodeData(t, w, &msg)
	if msg.Message != auth.MessageForgotPassword {
		t.Errorf("forgot-password message = %q, want %q", msg.Message, auth.MessageForgotPassword)
	}
	if got := len(app.notifier.Resets()); got != 0 {
		t.Errorf("unknown forgot-password sent %d emails, want 0", got)
	}
	if n := tableCount(t, app.pool, "auth_action_tokens"); n != 0 {
		t.Errorf("unknown forgot-password created %d action tokens, want 0", n)
	}

	// Blocked users also get generic 202 without an email.
	blockedID, _ := registerAndGetOTP(t, app, "blocked-reset@example.com", "Pizza1234")
	mustExec(t, app.pool, `UPDATE users SET is_blocked = true WHERE id = $1`, blockedID)
	w = app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "blocked-reset@example.com"})
	if w.Code != http.StatusAccepted {
		t.Fatalf("blocked forgot-password status = %d, body=%s", w.Code, w.Body.String())
	}
	if got := len(app.notifier.Resets()); got != 0 {
		t.Errorf("blocked forgot-password sent %d emails, want 0", got)
	}

	// Existing verified user: 202 + captured reset link + stored hashed token.
	before := len(app.notifier.Resets())
	started := time.Now()
	w = app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "  RESET@Example.com "})
	if w.Code != http.StatusAccepted {
		t.Fatalf("forgot-password status = %d, body=%s", w.Code, w.Body.String())
	}
	m3DecodeData(t, w, &msg)
	if msg.Message != auth.MessageForgotPassword {
		t.Errorf("forgot-password message = %q", msg.Message)
	}
	if got := len(app.notifier.WaitResets(t, before+1)); got != before+1 {
		t.Fatalf("reset notifier delta = %d, want 1", got-before)
	}
	reset := app.notifier.LastReset(t)
	if reset.To != "reset@example.com" || reset.ExpiresIn != time.Hour {
		t.Errorf("reset email metadata = %+v", reset)
	}
	linkPrefix := "http://localhost:3000/reset-password?token="
	if !strings.HasPrefix(reset.Link, linkPrefix) {
		t.Fatalf("reset link = %q, want prefix %q", reset.Link, linkPrefix)
	}
	parsed, err := url.Parse(reset.Link)
	if err != nil {
		t.Fatalf("parse reset link: %v", err)
	}
	token := parsed.Query().Get("token")
	if token == "" || strings.Contains(reset.Link, "?token=&") {
		t.Fatalf("reset link missing token: %q", reset.Link)
	}

	var tokenHash, purpose, tokenUser string
	var expiresAt time.Time
	var usedAt *time.Time
	if err := app.pool.QueryRow(context.Background(), `
		SELECT token_hash, purpose, user_id::text, expires_at, used_at
		FROM auth_action_tokens ORDER BY created_at DESC LIMIT 1`).Scan(&tokenHash, &purpose, &tokenUser, &expiresAt, &usedAt); err != nil {
		t.Fatalf("read action token: %v", err)
	}
	if purpose != "password_reset" || tokenHash != sha256Hex(token) || tokenUser != userID.String() || usedAt != nil {
		t.Errorf("stored reset token mismatch: purpose=%q user=%s used=%v", purpose, tokenUser, usedAt)
	}
	m3TimeWithin(t, expiresAt, started.Add(time.Hour), 2*time.Minute, "password reset token expiry")

	// Per-email rate limit: 3/hour.
	if w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "reset@example.com"}); w.Code != http.StatusAccepted {
		t.Fatalf("forgot #2 status = %d, body=%s", w.Code, w.Body.String())
	}
	if w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "reset@example.com"}); w.Code != http.StatusAccepted {
		t.Fatalf("forgot #3 status = %d, body=%s", w.Code, w.Body.String())
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "reset@example.com"})
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if retry, err := time.ParseDuration(w.Header().Get("Retry-After") + "s"); err != nil || retry < time.Second {
		t.Errorf("Retry-After = %q, want positive seconds", w.Header().Get("Retry-After"))
	}
	if w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "other-unlimited@example.com"}); w.Code != http.StatusAccepted {
		t.Fatalf("forgot for other email status = %d, body=%s", w.Code, w.Body.String())
	}

	// Reset validation errors.
	for _, tc := range []struct {
		name string
		body any
	}{
		{"missing token", map[string]any{"newPassword": "NewPizza5678"}},
		{"weak password", map[string]any{"token": token, "newPassword": "short"}},
		{"unknown token", map[string]any{"token": "not-a-real-token", "newPassword": "NewPizza5678"}},
		{"malformed JSON", `{"token":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodPost, "/api/v1/auth/reset-password", tc.body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		})
	}

	// Valid reset: consumes token, changes password, revokes all families.
	w = app.do(t, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{"token": token, "newPassword": "NewPizza5678"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("reset-password status = %d, body=%s", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("reset-password body = %q, want empty", w.Body.String())
	}
	if err := app.pool.QueryRow(context.Background(), `SELECT used_at FROM auth_action_tokens WHERE token_hash = $1`, sha256Hex(token)).Scan(&usedAt); err != nil {
		t.Fatalf("read used reset token: %v", err)
	}
	if usedAt == nil {
		t.Errorf("reset token used_at is NULL after reset")
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 0 {
		t.Errorf("active sessions after password reset = %d, want 0", n)
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session.RefreshToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)

	// Reused token fails.
	w = app.do(t, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{"token": token, "newPassword": "Another5678"})
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)

	// Old password no longer works; new password does.
	w = m3Login(t, app, "reset@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = m3Login(t, app, "reset@example.com", "NewPizza5678")
	if w.Code != http.StatusOK {
		t.Fatalf("login with new password status = %d, body=%s", w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) == false {
		t.Errorf("login with new password did not set refresh cookie")
	}
}

func TestM3ResetPasswordExpiredToken(t *testing.T) {
	app := newM3App(t, nil)
	registerAndGetOTP(t, app, "expired-reset@example.com", "Pizza1234")
	if w := app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": "expired-reset@example.com"}); w.Code != http.StatusAccepted {
		t.Fatalf("forgot status = %d, body=%s", w.Code, w.Body.String())
	}
	expiredToken := parseTokenFromLink(t, app.notifier.WaitResets(t, 1)[0].Link)
	mustExec(t, app.pool, `UPDATE auth_action_tokens SET expires_at = now() - interval '1 minute' WHERE token_hash = $1`, sha256Hex(expiredToken))
	w := app.do(t, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{"token": expiredToken, "newPassword": "NewPizza5678"})
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	var usedAt *time.Time
	if err := app.pool.QueryRow(context.Background(), `SELECT used_at FROM auth_action_tokens WHERE token_hash = $1`, sha256Hex(expiredToken)).Scan(&usedAt); err != nil {
		t.Fatalf("read expired token: %v", err)
	}
	if usedAt != nil {
		t.Errorf("expired reset token was marked used")
	}
}

func parseTokenFromLink(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link %q: %v", link, err)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("link %q has no token", link)
	}
	return token
}

func TestM3ChangePassword(t *testing.T) {
	app := newM3App(t, nil)
	session1 := registerAndVerify(t, app, "change@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "change@example.com")

	// Two more sessions.
	w := m3Login(t, app, "change@example.com", "Pizza1234")
	if w.Code != http.StatusOK {
		t.Fatalf("login #2 status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie2 := refreshCookie(t, w).Value
	w = m3Login(t, app, "change@example.com", "Pizza1234")
	if w.Code != http.StatusOK {
		t.Fatalf("login #3 status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie3 := refreshCookie(t, w).Value

	// Anonymous is rejected.
	w = app.do(t, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"currentPassword": "Pizza1234", "newPassword": "Changed9876",
	})
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	// Wrong current password and policy failures.
	w = app.do(t, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"currentPassword": "Wrong1234", "newPassword": "Changed9876",
	}, withBearer(session1.AccessToken))
	env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	if len(env.Error.Details) == 0 || env.Error.Details[0].Field != "currentPassword" {
		t.Errorf("wrong current password details = %+v", env.Error.Details)
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"currentPassword": "Pizza1234", "newPassword": "short",
	}, withBearer(session1.AccessToken))
	env = m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	if len(env.Error.Details) == 0 || env.Error.Details[0].Field != "newPassword" {
		t.Errorf("weak new password details = %+v", env.Error.Details)
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/change-password", `{"currentPassword":`, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)

	// Valid change keeps the current session family and revokes the others.
	w = app.do(t, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"currentPassword": "Pizza1234", "newPassword": "Changed9876",
	}, withBearer(session1.AccessToken), withRefreshCookie(session1.RefreshToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("change-password status = %d, body=%s", w.Code, w.Body.String())
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 1 {
		t.Errorf("active sessions after change-password = %d, want 1 (current family)", n)
	}
	if w := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session1.RefreshToken)); w.Code != http.StatusOK {
		t.Fatalf("current family was revoked: status=%d body=%s", w.Code, w.Body.String())
	}
	for _, old := range []string{cookie2, cookie3} {
		w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(old))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	}
	w = m3Login(t, app, "change@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	if w := m3Login(t, app, "change@example.com", "Changed9876"); w.Code != http.StatusOK {
		t.Fatalf("login with changed password status = %d, body=%s", w.Code, w.Body.String())
	}

	// Without the current refresh cookie, all sessions are revoked.
	app2 := newM3App(t, nil)
	s1 := registerAndVerify(t, app2, "change-all@example.com", "Pizza1234")
	w = m3Login(t, app2, "change-all@example.com", "Pizza1234")
	if w.Code != http.StatusOK {
		t.Fatalf("login status = %d", w.Code)
	}
	s2Cookie := refreshCookie(t, w).Value
	w = app2.do(t, http.MethodPost, "/api/v1/auth/change-password", map[string]any{
		"currentPassword": "Pizza1234", "newPassword": "Changed9876",
	}, withBearer(s1.AccessToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("change-password without cookie status = %d, body=%s", w.Code, w.Body.String())
	}
	for _, token := range []string{s1.RefreshToken, s2Cookie} {
		w = app2.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(token))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	}
}

func insertOTP(t *testing.T, app *m3App, userID string, id string, createdAt, expiresAt time.Time, consumedAt *time.Time) {
	t.Helper()
	mustExec(t, app.pool, `
		INSERT INTO email_otp_codes (id, user_id, purpose, code_hash, expires_at, attempts, created_at, consumed_at)
		VALUES ($1, $2, 'email_verification', 'hash', $3, 0, $4, $5)`,
		id, userID, expiresAt, createdAt, consumedAt)
}

func insertActionToken(t *testing.T, app *m3App, userID string, expiresAt time.Time, usedAt *time.Time) {
	t.Helper()
	mustExec(t, app.pool, `
		INSERT INTO auth_action_tokens (id, user_id, purpose, token_hash, expires_at, used_at)
		VALUES ($1, $2, 'password_reset', $3, $4, $5)`,
		newUUID(t).String(), userID, "action-"+newUUID(t).String(), expiresAt, usedAt)
}

func TestM3HousekeepingCleanup(t *testing.T) {
	app := newM3App(t, nil)
	userID := insertTestUser(t, app.pool, "hk@example.com", "customer")

	now := time.Now().UTC()
	yesterday := now.Add(-24 * time.Hour)
	consumed := now.Add(-time.Minute)
	newestID := newUUID(t).String()
	olderID := newUUID(t).String()
	oldestID := newUUID(t).String()
	staleID := newUUID(t).String()
	consumedID := newUUID(t).String()

	// Two stale rows: expired-unconsumed and consumed-unexpired.
	insertOTP(t, app, userID.String(), staleID, now.Add(-time.Hour), now.Add(-time.Minute), nil)
	insertOTP(t, app, userID.String(), consumedID, now.Add(-time.Hour), now.Add(time.Hour), &consumed)
	// Three active rows; only the newest must survive.
	insertOTP(t, app, userID.String(), newestID, now, now.Add(10*time.Minute), nil)
	insertOTP(t, app, userID.String(), olderID, now.Add(-time.Minute), now.Add(10*time.Minute), nil)
	insertOTP(t, app, userID.String(), oldestID, now.Add(-2*time.Minute), now.Add(10*time.Minute), nil)

	// Action tokens: expired, used, valid.
	insertActionToken(t, app, userID.String(), yesterday, nil)
	insertActionToken(t, app, userID.String(), now.Add(time.Hour), &consumed)
	validActionID := newUUID(t).String()
	mustExec(t, app.pool, `
		INSERT INTO auth_action_tokens (id, user_id, purpose, token_hash, expires_at, used_at)
		VALUES ($1, $2, 'password_reset', $3, $4, NULL)`,
		validActionID, userID.String(), "action-valid-"+validActionID, now.Add(time.Hour))

	result, err := app.server.Auth().CleanupAuthData(context.Background())
	if err != nil {
		t.Fatalf("CleanupAuthData: %v", err)
	}
	if result.StaleOTPs != 2 {
		t.Errorf("StaleOTPs = %d, want 2", result.StaleOTPs)
	}
	if result.ExcessOTPs != 2 {
		t.Errorf("ExcessOTPs = %d, want 2", result.ExcessOTPs)
	}
	if result.StaleActionTokens != 2 {
		t.Errorf("StaleActionTokens = %d, want 2", result.StaleActionTokens)
	}
	if n := tableCount(t, app.pool, "email_otp_codes"); n != 1 {
		t.Fatalf("remaining OTP rows = %d, want 1", n)
	}
	if got := queryString(t, app.pool, `SELECT id::text FROM email_otp_codes`); got != newestID {
		t.Errorf("remaining OTP id = %q, want newest %q", got, newestID)
	}
	if n := tableCount(t, app.pool, "auth_action_tokens"); n != 1 {
		t.Fatalf("remaining action tokens = %d, want 1", n)
	}
	if got := queryString(t, app.pool, `SELECT id::text FROM auth_action_tokens`); got != validActionID {
		t.Errorf("remaining action token id = %q, want valid %q", got, validActionID)
	}

	result, err = app.server.Auth().CleanupAuthData(context.Background())
	if err != nil {
		t.Fatalf("second CleanupAuthData: %v", err)
	}
	if result != (auth.CleanupResult{}) {
		t.Errorf("second cleanup result = %+v, want zero", result)
	}

	// Housekeeper RunOnce returns the same counts and tolerates a nil service.
	insertOTP(t, app, userID.String(), newUUID(t).String(), now.Add(-time.Hour), now.Add(-time.Minute), nil)
	hk := auth.NewHousekeeper(app.server.Auth(), time.Hour, slog.New(slog.NewTextHandler(&strings.Builder{}, nil)))
	res := hk.RunOnce(context.Background())
	if res.StaleOTPs != 1 {
		t.Errorf("RunOnce StaleOTPs = %d, want 1", res.StaleOTPs)
	}
	if got := auth.NewHousekeeper(nil, time.Hour, nil).RunOnce(context.Background()); got != (auth.CleanupResult{}) {
		t.Errorf("nil service RunOnce = %+v", got)
	}
}

func TestM3HousekeepingScheduler(t *testing.T) {
	// Immediate startup pass even with a long interval.
	app := newM3App(t, nil, httpserver.WithCleanupInterval(time.Hour))
	userID := insertTestUser(t, app.pool, "hk-start@example.com", "customer")
	now := time.Now().UTC()
	insertOTP(t, app, userID.String(), newUUID(t).String(), now.Add(-time.Hour), now.Add(-time.Minute), nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.server.StartHousekeeping(ctx)
	waitForCount(t, app, "email_otp_codes", 0, time.Second)

	// Interval pass.
	app2 := newM3App(t, nil, httpserver.WithCleanupInterval(25*time.Millisecond))
	user2 := insertTestUser(t, app2.pool, "hk-interval@example.com", "customer")
	insertOTP(t, app2, user2.String(), newUUID(t).String(), now.Add(-time.Hour), now.Add(-time.Minute), nil)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	app2.server.StartHousekeeping(ctx2)
	waitForCount(t, app2, "email_otp_codes", 0, time.Second)

	insertOTP(t, app2, user2.String(), newUUID(t).String(), now.Add(-time.Hour), now.Add(-time.Minute), nil)
	waitForCount(t, app2, "email_otp_codes", 0, time.Second)

	// Cancellation stops the loop.
	cancel2()
	time.Sleep(60 * time.Millisecond)
	insertOTP(t, app2, user2.String(), newUUID(t).String(), now.Add(-time.Hour), now.Add(-time.Minute), nil)
	time.Sleep(150 * time.Millisecond)
	if n := queryInt(t, app2.pool, `SELECT count(*) FROM email_otp_codes`); n != 1 {
		t.Errorf("OTP rows after scheduler cancellation = %d, want 1 (cleanup should stop)", n)
	}
}

func waitForCount(t *testing.T, app *m3App, table string, want int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if got := tableCount(t, app.pool, table); got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s count = %d, got %d", table, want, tableCount(t, app.pool, table))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestM3RBACMiddlewareAndProtectedRoutes(t *testing.T) {
	app := newM3App(t, nil)

	customer := registerAndVerify(t, app, "rbac-customer@example.com", "Pizza1234")
	registerAndVerify(t, app, "rbac-admin@example.com", "Pizza1234")
	mustExec(t, app.pool, `UPDATE users SET role = 'admin' WHERE email = 'rbac-admin@example.com'`)
	w := m3Login(t, app, "rbac-admin@example.com", "Pizza1234")
	if w.Code != http.StatusOK {
		t.Fatalf("admin login status = %d, body=%s", w.Code, w.Body.String())
	}
	var adminSession m3AuthData
	m3DecodeData(t, w, &adminSession)

	engine := app.server.Engine()
	engine.GET("/api/v1/test-admin-only",
		app.server.Auth().RequireAuth(),
		app.server.Auth().RequireRole("admin"),
		func(c *gin.Context) { response.OK(c, gin.H{"ok": true}) },
	)
	engine.GET("/api/v1/test-role-only",
		app.server.Auth().RequireRole("admin"),
		func(c *gin.Context) { response.OK(c, gin.H{"ok": true}) },
	)

	w = app.do(t, http.MethodGet, "/api/v1/test-admin-only", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodGet, "/api/v1/test-admin-only", nil, withBearer(customer.AccessToken))
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	w = app.do(t, http.MethodGet, "/api/v1/test-admin-only", nil, withBearer(adminSession.AccessToken))
	if w.Code != http.StatusOK {
		t.Fatalf("admin route status = %d, body=%s", w.Code, w.Body.String())
	}
	var okBody struct {
		OK bool `json:"ok"`
	}
	m3DecodeData(t, w, &okBody)
	if !okBody.OK {
		t.Errorf("admin route body = %s", w.Body.String())
	}

	w = app.do(t, http.MethodGet, "/api/v1/test-role-only", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodGet, "/api/v1/test-role-only", nil, withBearer(customer.AccessToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	// Protected placeholder routes reject anonymous callers with 401 and
	// authenticated callers get 404 until M6/M7 register the real handlers.
	probes := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/cart"},
		{http.MethodPost, "/api/v1/cart"},
		{http.MethodPatch, "/api/v1/cart"},
		{http.MethodDelete, "/api/v1/cart/items/abc"},
		{http.MethodGet, "/api/v1/cart/items"},
		{http.MethodGet, "/api/v1/orders"},
		{http.MethodPost, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders/123"},
	}
	for _, probe := range probes {
		w := app.do(t, probe.method, probe.path, nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous status = %d, want 401 (body=%s)", probe.method, probe.path, w.Code, w.Body.String())
			continue
		}
		env := m3DecodeError(t, w)
		if env.Error.Code != response.CodeUnauthenticated {
			t.Errorf("%s %s anonymous code = %q, want %q", probe.method, probe.path, env.Error.Code, response.CodeUnauthenticated)
		}
	}
	// The cart placeholder route still returns 404 for authenticated callers.
	w = app.do(t, http.MethodGet, "/api/v1/cart/items", nil, withBearer(customer.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	// The real GET /orders handler lists the caller's empty history with
	// pagination metadata.
	w = app.do(t, http.MethodGet, "/api/v1/orders", nil, withBearer(customer.AccessToken))
	if w.Code != http.StatusOK {
		t.Fatalf("authenticated GET /api/v1/orders status = %d, body=%s", w.Code, w.Body.String())
	}
	if body := strings.TrimSpace(w.Body.String()); body != `{"data":[],"meta":{"page":1,"limit":20,"total":0,"totalPages":0}}` {
		t.Errorf("authenticated GET /api/v1/orders body = %s", body)
	}
	// The real GET /orders/{idOrNumber} handler returns 404 for unknown orders.
	w = app.do(t, http.MethodGet, "/api/v1/orders/123", nil, withBearer(customer.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	// The real GET /api/v1/cart handler exists now. In this unseeded M3 fixture
	// it cannot load restaurant configuration, but it must pass auth and not
	// fall through to a 401/404 route response.
	if w := app.do(t, http.MethodGet, "/api/v1/cart", nil, withBearer(customer.AccessToken)); w.Code == http.StatusUnauthorized || w.Code == http.StatusNotFound {
		t.Errorf("authenticated GET /api/v1/cart status = %d, want real authenticated handler (body=%s)", w.Code, w.Body.String())
	}

	// Route-table assertion: every registered cart/order route is protected.
	protectedCount := 0
	for _, route := range engine.Routes() {
		if !strings.HasPrefix(route.Path, "/api/v1/cart") && !strings.HasPrefix(route.Path, "/api/v1/orders") {
			continue
		}
		protectedCount++
		concrete := strings.ReplaceAll(route.Path, "*rest", "probe")
		w := app.do(t, route.Method, concrete, nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("route %s %s is reachable anonymously: status=%d body=%s", route.Method, route.Path, w.Code, w.Body.String())
			continue
		}
		env := m3DecodeError(t, w)
		if env.Error.Code != response.CodeUnauthenticated {
			t.Errorf("route %s %s anonymous code = %q", route.Method, route.Path, env.Error.Code)
		}
	}
	if protectedCount < 2 {
		t.Errorf("protected cart/order routes = %d, want at least 2", protectedCount)
	}
}

func TestM3AuthLoggingDoesNotLeakSecrets(t *testing.T) {
	app := newM3App(t, nil)
	email := "secret-user@example.com"
	password := "SecretPass123"
	newPassword := "AnotherSecret456"

	_, code := registerAndGetOTP(t, app, email, password)
	w := verifyEmail(t, app, email, code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	var session m3AuthData
	m3DecodeData(t, w, &session)
	refresh := refreshCookie(t, w).Value

	w = m3Login(t, app, email, "WrongSecret789")
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	w = app.do(t, http.MethodPost, "/api/v1/auth/forgot-password", map[string]any{"email": email})
	if w.Code != http.StatusAccepted {
		t.Fatalf("forgot status = %d, body=%s", w.Code, w.Body.String())
	}
	resetLink := app.notifier.WaitResets(t, 1)[0].Link
	resetToken := parseTokenFromLink(t, resetLink)

	w = app.do(t, http.MethodPost, "/api/v1/auth/reset-password", map[string]any{"token": resetToken, "newPassword": newPassword})
	if w.Code != http.StatusNoContent {
		t.Fatalf("reset status = %d, body=%s", w.Code, w.Body.String())
	}

	logs := app.logs.String()
	forbidden := []string{
		email, password, newPassword, code, session.AccessToken, refresh, resetToken, "WrongSecret789",
	}
	for _, secret := range forbidden {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain secret %q", secret)
		}
	}
}
