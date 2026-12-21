package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

type m3SessionInfo struct {
	ID         string  `json:"id"`
	UserAgent  *string `json:"userAgent"`
	IP         *string `json:"ip"`
	Current    bool    `json:"current"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt"`
}

type m3SessionList struct {
	Data []m3SessionInfo `json:"data"`
	Meta struct {
		Count int `json:"count"`
	} `json:"meta"`
}

func decodeSessionList(t *testing.T, w *httptest.ResponseRecorder) m3SessionList {
	t.Helper()
	var list m3SessionList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode session list: %v (body=%q)", err, w.Body.String())
	}
	return list
}

func TestM3LoginUnverifiedFlow(t *testing.T) {
	app := newM3App(t, nil)
	userID, code := registerAndGetOTP(t, app, "unverified@example.com", "Pizza1234")
	_ = code
	notifierBefore := len(app.notifier.OTPs())

	// Immediate login: cooldown from registration blocks a fresh OTP.
	w := m3Login(t, app, "unverified@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusForbidden, response.CodeEmailNotVerified)
	if hasRefreshCookie(w) {
		t.Fatalf("unverified login must not set a refresh cookie")
	}
	if n := tableCount(t, app.pool, "refresh_tokens"); n != 0 {
		t.Errorf("refresh_tokens after unverified login = %d, want 0", n)
	}
	if got := len(app.notifier.OTPs()); got != notifierBefore {
		t.Errorf("unverified login during cooldown sent an OTP: delta=%d", got-notifierBefore)
	}

	// Allow resend; login sends a fresh OTP and invalidates the previous one.
	m3DeleteKeys(t, app, "pizzaiolo:rl:auth:otp:cooldown:*")
	w = m3Login(t, app, "unverified@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusForbidden, response.CodeEmailNotVerified)
	if hasRefreshCookie(w) {
		t.Fatalf("unverified login must not set a refresh cookie")
	}
	otps := app.notifier.WaitOTPs(t, notifierBefore+1)
	if len(otps) != notifierBefore+1 {
		t.Fatalf("notifier OTP delta = %d, want 1", len(otps)-notifierBefore)
	}
	newCode := otps[len(otps)-1].Code
	if n := queryInt(t, app.pool, `SELECT count(*) FROM email_otp_codes WHERE user_id = $1 AND consumed_at IS NULL`, userID); n != 1 {
		t.Errorf("active OTP codes after login resend = %d, want 1", n)
	}
	if n := tableCount(t, app.pool, "refresh_tokens"); n != 0 {
		t.Errorf("refresh_tokens after unverified login = %d, want 0", n)
	}

	// The fresh code verifies the account.
	if w := verifyEmail(t, app, "unverified@example.com", newCode); w.Code != http.StatusOK {
		t.Fatalf("verify with login OTP status = %d, body=%s", w.Code, w.Body.String())
	}
}

func TestM3LoginBadCredentialsAndValidation(t *testing.T) {
	app := newM3App(t, nil)
	registerAndVerify(t, app, "creds@example.com", "Pizza1234")
	m3FlushRateLimits(t, app)

	wWrong := m3Login(t, app, "creds@example.com", "WrongPass1")
	envWrong := m3ExpectError(t, wWrong, http.StatusUnauthorized, response.CodeUnauthenticated)
	wUnknown := m3Login(t, app, "unknown@example.com", "WrongPass1")
	envUnknown := m3ExpectError(t, wUnknown, http.StatusUnauthorized, response.CodeUnauthenticated)
	if envWrong.Error.Message != envUnknown.Error.Message {
		t.Errorf("credential errors differ: wrong=%q unknown=%q", envWrong.Error.Message, envUnknown.Error.Message)
	}
	if hasRefreshCookie(wWrong) || hasRefreshCookie(wUnknown) {
		t.Errorf("failed login must not set a refresh cookie")
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens rt JOIN users u ON u.id = rt.user_id WHERE u.email = 'creds@example.com'`); n != 1 {
		t.Errorf("failed login created sessions: total=%d, want 1 (from verify)", n)
	}

	cases := []struct {
		name string
		body any
	}{
		{"malformed email", map[string]any{"email": "bad", "password": "Pizza1234"}},
		{"empty password", map[string]any{"email": "creds@example.com", "password": ""}},
		{"missing password", map[string]any{"email": "creds@example.com"}},
		{"malformed JSON", `{"email":`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodPost, "/api/v1/auth/login", tc.body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		})
	}
}

func TestM3LoginBlockedAndDeletedUsers(t *testing.T) {
	app := newM3App(t, nil)
	userID, _ := registerAndGetOTP(t, app, "blocked@example.com", "Pizza1234")
	code := app.notifier.LastOTP(t).Code
	w := verifyEmail(t, app, "blocked@example.com", code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	var session m3AuthData
	m3DecodeData(t, w, &session)
	refresh := refreshCookie(t, w).Value

	mustExec(t, app.pool, `UPDATE users SET is_blocked = true WHERE id = $1`, userID)

	w = m3Login(t, app, "blocked@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	if hasRefreshCookie(w) {
		t.Errorf("blocked login set a cookie")
	}
	w = m3Login(t, app, "blocked@example.com", "WrongPass1")
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh))
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)

	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(session.AccessToken))
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)

	// Deleted user is rejected everywhere.
	app2 := newM3App(t, nil)
	user2, _ := registerAndGetOTP(t, app2, "deleted@example.com", "Pizza1234")
	code2 := app2.notifier.LastOTP(t).Code
	w = verifyEmail(t, app2, "deleted@example.com", code2)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	var session2 m3AuthData
	m3DecodeData(t, w, &session2)
	refresh2 := refreshCookie(t, w).Value
	mustExec(t, app2.pool, `DELETE FROM users WHERE id = $1`, user2)

	w = app2.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(session2.AccessToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app2.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refresh2))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = m3Login(t, app2, "deleted@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
}

func TestM3LoginSuccessAndCookies(t *testing.T) {
	app := newM3App(t, nil)
	registerAndVerify(t, app, "login@example.com", "Pizza1234")
	m3FlushRateLimits(t, app)

	started := time.Now()
	w := m3Login(t, app, "login@example.com", "Pizza1234",
		withUserAgent("TestBrowser/1.0"), withRemoteIP("203.0.113.7"))
	if w.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", w.Code, w.Body.String())
	}
	var raw map[string]any
	m3DecodeData(t, w, &raw)
	if _, exists := raw["refreshToken"]; exists {
		t.Errorf("browser login JSON must not include refreshToken")
	}
	var data m3AuthData
	m3DecodeData(t, w, &data)
	if data.AccessToken == "" || data.TokenType != "Bearer" || data.ExpiresIn != 900 {
		t.Errorf("unexpected login session: %+v", data)
	}
	if data.User["email"] != "login@example.com" || data.User["emailVerified"] != true {
		t.Errorf("unexpected login user: %v", data.User)
	}
	cookie := refreshCookie(t, w)
	if cookie.Value == "" || !cookie.HttpOnly || cookie.Path != "/api/v1/auth" || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Errorf("unexpected login cookie: %+v", cookie)
	}

	var expiresAt time.Time
	var userAgent, ip string
	if err := app.pool.QueryRow(context.Background(), `
		SELECT expires_at, user_agent, host(ip)
		FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(cookie.Value)).Scan(&expiresAt, &userAgent, &ip); err != nil {
		t.Fatalf("read login session row: %v", err)
	}
	m3TimeWithin(t, expiresAt, started.Add(720*time.Hour), 2*time.Minute, "rememberMe-default expiry")
	if userAgent != "TestBrowser/1.0" || ip != "203.0.113.7" {
		t.Errorf("session metadata user_agent=%q ip=%q", userAgent, ip)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE email = 'login@example.com' AND last_login_at IS NOT NULL`); n != 1 {
		t.Errorf("last_login_at not set")
	}

	// rememberMe=false -> 7-day expiry.
	started = time.Now()
	w = app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "login@example.com", "password": "Pizza1234", "rememberMe": false,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login rememberMe=false status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie = refreshCookie(t, w)
	if err := app.pool.QueryRow(context.Background(), `SELECT expires_at FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(cookie.Value)).Scan(&expiresAt); err != nil {
		t.Fatalf("read 7-day session row: %v", err)
	}
	m3TimeWithin(t, expiresAt, started.Add(168*time.Hour), 2*time.Minute, "rememberMe=false expiry")

	// Native client receives the refresh token in JSON and no cookie.
	w = m3Login(t, app, "login@example.com", "Pizza1234", withHeader("X-Client-Type", "native"))
	if w.Code != http.StatusOK {
		t.Fatalf("native login status = %d, body=%s", w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) {
		t.Errorf("native login must not set a cookie")
	}
	var native m3AuthData
	m3DecodeData(t, w, &native)
	if native.RefreshToken == "" {
		t.Errorf("native login missing refreshToken")
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(native.RefreshToken)); n != 1 {
		t.Errorf("native refresh token not persisted")
	}
}

func TestM3RefreshCookieAttributesInProduction(t *testing.T) {
	app := newM3App(t, func(cfg *config.Config) {
		cfg.AppEnv = config.EnvProduction
		cfg.CookieSecure = true
		cfg.CookieSameSite = "none"
	})
	w := m3Register(t, app, "prod@example.com", "Pizza1234")
	if w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}
	code := app.notifier.WaitOTPs(t, 1)[0].Code
	w = verifyEmail(t, app, "prod@example.com", code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie := refreshCookie(t, w)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteNoneMode || cookie.Path != "/api/v1/auth" {
		t.Errorf("production cookie attrs: HttpOnly=%t Secure=%t SameSite=%v Path=%q", cookie.HttpOnly, cookie.Secure, cookie.SameSite, cookie.Path)
	}
	rawHeader := w.Header().Get("Set-Cookie")
	if !containsFold(rawHeader, "secure") || !containsFold(rawHeader, "httponly") || !containsFold(rawHeader, "samesite=none") {
		t.Errorf("Set-Cookie header missing production attributes: %q", rawHeader)
	}

	app2 := newM3App(t, func(cfg *config.Config) {
		cfg.CookieSecure = true
		cfg.CookieSameSite = "strict"
	})
	if w := m3Register(t, app2, "strict@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}
	w = verifyEmail(t, app2, "strict@example.com", app2.notifier.WaitOTPs(t, 1)[0].Code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie = refreshCookie(t, w)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("strict cookie attrs: %+v", cookie)
	}
}

func containsFold(haystack, needle string) bool {
	return len(needle) == 0 || len(haystack) >= len(needle) && containsLower(lower(haystack), lower(needle))
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func containsLower(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestM3LoginRateLimits(t *testing.T) {
	// Per-email: 5 attempts/min even when the IP changes each time.
	app := newM3App(t, nil)
	registerAndVerify(t, app, "limit@example.com", "Pizza1234")
	m3FlushRateLimits(t, app)
	for i := 0; i < 5; i++ {
		w := m3Login(t, app, "limit@example.com", "WrongPass1", withRemoteIP("203.0.113."+strconv.Itoa(10+i)))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	}
	w := m3Login(t, app, "limit@example.com", "Pizza1234", withRemoteIP("203.0.113.99"))
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if retry, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || retry < 1 {
		t.Errorf("Retry-After = %q, want integer >= 1", w.Header().Get("Retry-After"))
	}

	// Per-IP: 10 attempts/min across distinct emails.
	app2 := newM3App(t, nil)
	for i := 0; i < 10; i++ {
		w := m3Login(t, app2, "user"+strconv.Itoa(i)+"@example.com", "WrongPass1")
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	}
	w = m3Login(t, app2, "user10@example.com", "WrongPass1")
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if retry, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || retry < 1 {
		t.Errorf("Retry-After = %q, want integer >= 1", w.Header().Get("Retry-After"))
	}
	w = m3Login(t, app2, "user10@example.com", "WrongPass1", withRemoteIP("203.0.113.200"))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
}

func TestM3RefreshRotationReuseAndExpiry(t *testing.T) {
	app := newM3App(t, nil)
	session := registerAndVerify(t, app, "refresh@example.com", "Pizza1234")

	var oldID, oldFamily string
	var oldExpires time.Time
	if err := app.pool.QueryRow(context.Background(), `
		SELECT id::text, family_id::text, expires_at FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(session.RefreshToken)).
		Scan(&oldID, &oldFamily, &oldExpires); err != nil {
		t.Fatalf("read initial refresh token: %v", err)
	}

	// Rotate via cookie with an empty body.
	w := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session.RefreshToken))
	if w.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body=%s", w.Code, w.Body.String())
	}
	var raw map[string]any
	m3DecodeData(t, w, &raw)
	if _, exists := raw["refreshToken"]; exists {
		t.Errorf("browser refresh JSON must not include refreshToken")
	}
	var refreshed m3AuthData
	m3DecodeData(t, w, &refreshed)
	if refreshed.AccessToken == "" || refreshed.TokenType != "Bearer" || refreshed.ExpiresIn != 900 {
		t.Errorf("unexpected refresh payload: %+v", refreshed)
	}
	cookie2 := refreshCookie(t, w)
	if cookie2.Value == "" || cookie2.Value == session.RefreshToken {
		t.Fatalf("refresh did not rotate the cookie token")
	}

	var newID, newFamily string
	var newExpires time.Time
	var oldRevokedAt *time.Time
	var oldReplacedBy *string
	if err := app.pool.QueryRow(context.Background(), `
		SELECT id::text, family_id::text, expires_at FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(cookie2.Value)).
		Scan(&newID, &newFamily, &newExpires); err != nil {
		t.Fatalf("read rotated refresh token: %v", err)
	}
	if err := app.pool.QueryRow(context.Background(), `
		SELECT revoked_at, replaced_by_token_id::text FROM refresh_tokens WHERE id = $1`, oldID).
		Scan(&oldRevokedAt, &oldReplacedBy); err != nil {
		t.Fatalf("read old refresh token row: %v", err)
	}
	if oldRevokedAt == nil {
		t.Errorf("old refresh token was not revoked on rotation")
	}
	if oldReplacedBy == nil || *oldReplacedBy != newID {
		t.Errorf("old replaced_by_token_id = %v, want %s", oldReplacedBy, newID)
	}
	if newFamily != oldFamily {
		t.Errorf("rotation changed family_id: old=%s new=%s", oldFamily, newFamily)
	}
	if !newExpires.UTC().Equal(oldExpires.UTC()) {
		t.Errorf("rotation extended/changed absolute expiry: old=%s new=%s", oldExpires.UTC(), newExpires.UTC())
	}

	// Rotate again, then replay the first token: the whole family is revoked.
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(cookie2.Value))
	if w.Code != http.StatusOK {
		t.Fatalf("second refresh status = %d, body=%s", w.Code, w.Body.String())
	}
	cookie3 := refreshCookie(t, w)

	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session.RefreshToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)

	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE family_id = $1 AND revoked_at IS NULL`, oldFamily); n != 0 {
		t.Errorf("active tokens left in reused family = %d, want 0", n)
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(cookie3.Value))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)

	// Unknown and missing tokens.
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie("unknown-token-value"))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", `{"refreshToken":`)
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)

	// Native refresh via JSON body returns the rotated token in JSON.
	app2 := newM3App(t, nil)
	session2 := registerAndVerify(t, app2, "native-refresh@example.com", "Pizza1234")
	w = app2.do(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": session2.RefreshToken})
	if w.Code != http.StatusOK {
		t.Fatalf("native refresh status = %d, body=%s", w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) {
		t.Errorf("native refresh via body must not set a cookie")
	}
	var native m3AuthData
	m3DecodeData(t, w, &native)
	if native.RefreshToken == "" || native.RefreshToken == session2.RefreshToken {
		t.Errorf("native refresh did not return a new token")
	}
	w = app2.do(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": session2.RefreshToken})
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)

	// Session 2's family is now revoked; a fresh user tests expiry.
	app3 := newM3App(t, nil)
	expired := registerAndVerify(t, app3, "expired-refresh@example.com", "Pizza1234")
	mustExec(t, app3.pool, `UPDATE refresh_tokens SET expires_at = now() - interval '1 minute' WHERE token_hash = $1`, sha256Hex(expired.RefreshToken))
	w = app3.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(expired.RefreshToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	if n := queryInt(t, app3.pool, `SELECT count(*) FROM refresh_tokens WHERE token_hash = $1 AND revoked_at IS NULL`, sha256Hex(expired.RefreshToken)); n != 1 {
		t.Errorf("expired token should not be marked reused/revoked by an expiry rejection")
	}
}

func TestM3Logout(t *testing.T) {
	app := newM3App(t, nil)

	// Anonymous logout is unauthorized (and clears the cookie header).
	w := app.do(t, http.MethodPost, "/api/v1/auth/logout", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	session := registerAndVerify(t, app, "logout@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "logout@example.com")

	w = app.do(t, http.MethodPost, "/api/v1/auth/logout", nil,
		withBearer(session.AccessToken), withRefreshCookie(session.RefreshToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, body=%s", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("logout body = %q, want empty", w.Body.String())
	}
	cleared := refreshCookie(t, w)
	if cleared.Value != "" || cleared.MaxAge >= 0 || !cleared.HttpOnly || cleared.Path != "/api/v1/auth" {
		t.Errorf("logout clear cookie = %+v", cleared)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 0 {
		t.Errorf("active sessions after logout = %d, want 0", n)
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session.RefreshToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)

	// Native logout takes the refresh token from the JSON body.
	app2 := newM3App(t, nil)
	nativeSession := registerAndVerify(t, app2, "native-logout@example.com", "Pizza1234")
	w = app2.do(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email": "native-logout@example.com", "password": "Pizza1234",
	}, withHeader("X-Client-Type", "native"))
	if w.Code != http.StatusOK {
		t.Fatalf("native login status = %d, body=%s", w.Code, w.Body.String())
	}
	var native m3AuthData
	m3DecodeData(t, w, &native)
	if native.RefreshToken == "" {
		t.Fatalf("native login missing refreshToken")
	}
	w = app2.do(t, http.MethodPost, "/api/v1/auth/logout", map[string]any{"refreshToken": native.RefreshToken}, withBearer(native.AccessToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("native logout status = %d, body=%s", w.Code, w.Body.String())
	}
	w = app2.do(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": native.RefreshToken})
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	// The original verify session family is unaffected by the native logout.
	if w := app2.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(nativeSession.RefreshToken)); w.Code != http.StatusOK {
		t.Fatalf("unrelated session was revoked: status=%d body=%s", w.Code, w.Body.String())
	}

	// A foreign user's refresh token is ignored; unknown tokens are a no-op.
	app3 := newM3App(t, nil)
	a := registerAndVerify(t, app3, "usera@example.com", "Pizza1234")
	b := registerAndVerify(t, app3, "userb@example.com", "Pizza1234")
	w = app3.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(a.AccessToken), withRefreshCookie(b.RefreshToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("foreign logout status = %d, body=%s", w.Code, w.Body.String())
	}
	if w := app3.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(b.RefreshToken)); w.Code != http.StatusOK {
		t.Fatalf("foreign logout revoked user B session: status=%d body=%s", w.Code, w.Body.String())
	}
	w = app3.do(t, http.MethodPost, "/api/v1/auth/logout", nil, withBearer(a.AccessToken), withRefreshCookie("unknown-token"))
	if w.Code != http.StatusNoContent {
		t.Fatalf("logout with unknown token status = %d, body=%s", w.Code, w.Body.String())
	}
}

func TestM3SessionsAndMe(t *testing.T) {
	app := newM3App(t, nil)
	session1 := registerAndVerify(t, app, "sessions@example.com", "Pizza1234")
	w := m3Login(t, app, "sessions@example.com", "Pizza1234",
		withUserAgent("SecondDevice/2.0"), withRemoteIP("203.0.113.8"))
	if w.Code != http.StatusOK {
		t.Fatalf("second login status = %d, body=%s", w.Code, w.Body.String())
	}
	session2Cookie := refreshCookie(t, w)
	bSession := registerAndVerify(t, app, "other@example.com", "Pizza1234")

	var session1ID, session2ID string
	if err := app.pool.QueryRow(context.Background(), `SELECT id::text FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(session1.RefreshToken)).Scan(&session1ID); err != nil {
		t.Fatalf("lookup session1 id: %v", err)
	}
	if err := app.pool.QueryRow(context.Background(), `SELECT id::text FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(session2Cookie.Value)).Scan(&session2ID); err != nil {
		t.Fatalf("lookup session2 id: %v", err)
	}

	// Anonymous access is rejected.
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+session1ID, nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	// List with current-session cookie.
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil,
		withBearer(session1.AccessToken), withRefreshCookie(session1.RefreshToken))
	if w.Code != http.StatusOK {
		t.Fatalf("list sessions status = %d, body=%s", w.Code, w.Body.String())
	}
	list := decodeSessionList(t, w)
	if len(list.Data) != 2 || list.Meta.Count != 2 {
		t.Fatalf("sessions = %d meta.count = %d, want 2", len(list.Data), list.Meta.Count)
	}
	currentCount := 0
	seen := map[string]bool{}
	for _, s := range list.Data {
		if _, err := uuid.Parse(s.ID); err != nil {
			t.Errorf("session id %q is not UUID", s.ID)
		}
		seen[s.ID] = true
		if s.Current {
			currentCount++
			if s.ID != session1ID {
				t.Errorf("current session id = %s, want %s", s.ID, session1ID)
			}
		}
		if s.CreatedAt == "" {
			t.Errorf("session %s missing createdAt", s.ID)
		}
		if s.ID == session1ID || s.ID == session2ID {
			if s.IP == nil || *s.IP == "" {
				t.Errorf("session %s missing ip", s.ID)
			}
		}
		if s.ID == session2ID {
			if s.UserAgent == nil || *s.UserAgent != "SecondDevice/2.0" {
				t.Errorf("session %s userAgent = %v, want SecondDevice/2.0", s.ID, s.UserAgent)
			}
		}
	}
	if currentCount != 1 || !seen[session1ID] || !seen[session2ID] {
		t.Errorf("unexpected session listing: current=%d seen=%v", currentCount, seen)
	}

	// Without cookie, no session is marked current.
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil, withBearer(session1.AccessToken))
	if w.Code != http.StatusOK {
		t.Fatalf("list sessions without cookie status = %d, body=%s", w.Code, w.Body.String())
	}
	list = decodeSessionList(t, w)
	for _, s := range list.Data {
		if s.Current {
			t.Errorf("session %s marked current without cookie", s.ID)
		}
	}

	// Another user only sees their own session.
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil,
		withBearer(bSession.AccessToken), withRefreshCookie(bSession.RefreshToken))
	if w.Code != http.StatusOK {
		t.Fatalf("other user sessions status = %d, body=%s", w.Code, w.Body.String())
	}
	bList := decodeSessionList(t, w)
	if len(bList.Data) != 1 || bList.Meta.Count != 1 || !bList.Data[0].Current {
		t.Errorf("other user sessions = %+v", bList)
	}

	// Revoke validation and ownership.
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/not-a-uuid", nil, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+newUUID(t).String(), nil, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+bList.Data[0].ID, nil, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	if w := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(bSession.RefreshToken)); w.Code != http.StatusOK {
		t.Fatalf("foreign revoke invalidated B session: status=%d", w.Code)
	}

	// Revoke the second session of user A.
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+session2ID, nil, withBearer(session1.AccessToken))
	if w.Code != http.StatusNoContent {
		t.Fatalf("revoke session status = %d, body=%s", w.Code, w.Body.String())
	}
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session2Cookie.Value))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil,
		withBearer(session1.AccessToken), withRefreshCookie(session1.RefreshToken))
	list = decodeSessionList(t, w)
	if len(list.Data) != 1 || list.Data[0].ID != session1ID || !list.Data[0].Current {
		t.Errorf("sessions after revoke = %+v", list)
	}
	// Revoking an already revoked session returns 404.
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+session2ID, nil, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

	// /auth/me behavior.
	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	for _, header := range []string{"Bearer not-a-token", "Basic abc", "Bearer", "garbage"} {
		w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withHeader("Authorization", header))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	}
	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(session1.AccessToken))
	if w.Code != http.StatusOK {
		t.Fatalf("me status = %d, body=%s", w.Code, w.Body.String())
	}
	var user map[string]any
	m3DecodeData(t, w, &user)
	if user["email"] != "sessions@example.com" || user["role"] != "customer" || user["emailVerified"] != true {
		t.Errorf("me payload = %v", user)
	}
	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(bSession.AccessToken))
	if w.Code != http.StatusOK {
		t.Fatalf("other me status = %d, body=%s", w.Code, w.Body.String())
	}
	var otherUser map[string]any
	m3DecodeData(t, w, &otherUser)
	if otherUser["email"] != "other@example.com" {
		t.Errorf("other user me payload = %v", otherUser)
	}

	// An expired session row cannot be revoked and logs out of the list.
	mustExec(t, app.pool, `UPDATE refresh_tokens SET expires_at = now() - interval '1 minute' WHERE id = $1`, session1ID)
	w = app.do(t, http.MethodDelete, "/api/v1/auth/sessions/"+session1ID, nil, withBearer(session1.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	w = app.do(t, http.MethodGet, "/api/v1/auth/sessions", nil, withBearer(session1.AccessToken))
	list = decodeSessionList(t, w)
	if len(list.Data) != 0 || list.Meta.Count != 0 {
		t.Errorf("sessions with only expired token = %+v", list)
	}
}
