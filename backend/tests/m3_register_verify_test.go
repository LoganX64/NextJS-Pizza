package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

var otpCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

func TestM3RegisterSuccessAndValidation(t *testing.T) {
	app := newM3App(t, nil)

	w := app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"fullName": "  Asha Rao  ",
		"email":    "  Asha@Example.COM ",
		"password": "Pizza1234",
		"phone":    "9800098998",
		"gender":   "female",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) {
		t.Fatalf("register must not set a refresh cookie")
	}
	if got := w.Header().Values("Set-Cookie"); len(got) != 0 {
		t.Fatalf("register Set-Cookie = %v, want none", got)
	}

	var raw map[string]json.RawMessage
	m3DecodeData(t, w, &raw)
	for _, forbidden := range []string{"accessToken", "refreshToken"} {
		if _, exists := raw[forbidden]; exists {
			t.Errorf("register response must not include %q: %s", forbidden, w.Body.String())
		}
	}

	var data struct {
		User                     map[string]any `json:"user"`
		VerificationRequired     bool           `json:"verificationRequired"`
		ResendAvailableInSeconds int            `json:"resendAvailableInSeconds"`
	}
	m3DecodeData(t, w, &data)
	if !data.VerificationRequired || data.ResendAvailableInSeconds != 60 {
		t.Errorf("register flags = verificationRequired:%t resendAvailableInSeconds:%d", data.VerificationRequired, data.ResendAvailableInSeconds)
	}

	user := data.User
	if user["email"] != "asha@example.com" {
		t.Errorf("user.email = %v, want asha@example.com", user["email"])
	}
	if user["fullName"] != "Asha Rao" {
		t.Errorf("user.fullName = %v, want trimmed Asha Rao", user["fullName"])
	}
	if user["phone"] != "+919800098998" {
		t.Errorf("user.phone = %v, want +919800098998", user["phone"])
	}
	if user["gender"] != "female" {
		t.Errorf("user.gender = %v, want female", user["gender"])
	}
	if user["avatarKey"] != "female-default" {
		t.Errorf("user.avatarKey = %v, want female-default", user["avatarKey"])
	}
	if user["role"] != "customer" {
		t.Errorf("user.role = %v, want customer", user["role"])
	}
	if user["emailVerified"] != false {
		t.Errorf("user.emailVerified = %v, want false", user["emailVerified"])
	}
	if user["language"] != "english" || user["notificationsEnabled"] != true {
		t.Errorf("unexpected defaults: language=%v notificationsEnabled=%v", user["language"], user["notificationsEnabled"])
	}
	if _, ok := user["createdAt"].(string); !ok {
		t.Errorf("user.createdAt = %v, want string", user["createdAt"])
	}
	if _, ok := user["id"].(string); !ok {
		t.Errorf("user.id = %v, want string", user["id"])
	}

	otps := app.notifier.WaitOTPs(t, 1)
	if len(otps) != 1 {
		t.Fatalf("captured OTP calls = %d, want 1", len(otps))
	}
	otp := otps[0]
	if otp.To != "asha@example.com" || otp.FullName != "Asha Rao" || !otpCodePattern.MatchString(otp.Code) || otp.ExpiresIn != 10*time.Minute {
		t.Errorf("unexpected OTP capture: %+v", otp)
	}

	userID := m3UserID(t, app.pool, "asha@example.com")
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE email = 'asha@example.com' AND email_verified_at IS NULL`); n != 1 {
		t.Errorf("unverified user rows = %d, want 1", n)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM email_otp_codes WHERE user_id = $1`, userID); n != 1 {
		t.Fatalf("OTP rows = %d, want 1", n)
	}
	var purpose, codeHash string
	var attempts int
	var expiresAt time.Time
	var consumedAt *time.Time
	if err := app.pool.QueryRow(context.Background(), `
		SELECT purpose, code_hash, attempts, expires_at, consumed_at
		FROM email_otp_codes WHERE user_id = $1`, userID).Scan(&purpose, &codeHash, &attempts, &expiresAt, &consumedAt); err != nil {
		t.Fatalf("read OTP row: %v", err)
	}
	if purpose != "email_verification" {
		t.Errorf("OTP purpose = %q", purpose)
	}
	if codeHash != sha256Hex(otp.Code) {
		t.Errorf("OTP code_hash = %q, want sha256(code)", codeHash)
	}
	if attempts != 0 {
		t.Errorf("OTP attempts = %d, want 0", attempts)
	}
	if consumedAt != nil {
		t.Errorf("new OTP consumed_at = %v, want NULL", consumedAt)
	}
	m3TimeWithin(t, expiresAt, time.Now().Add(10*time.Minute), time.Minute, "OTP expires_at")
	if n := tableCount(t, app.pool, "refresh_tokens"); n != 0 {
		t.Errorf("refresh_tokens after register = %d, want 0", n)
	}

	// Validation errors do not consume the registration rate limit.
	cases := []struct {
		name string
		body any
	}{
		{"bad email", map[string]any{"fullName": "Test User", "email": "not-an-email", "password": "Pizza1234"}},
		{"short password", map[string]any{"fullName": "Test User", "email": "v1@example.com", "password": "shot1"}},
		{"password without digit", map[string]any{"fullName": "Test User", "email": "v2@example.com", "password": "onlyletters"}},
		{"password without letter", map[string]any{"fullName": "Test User", "email": "v3@example.com", "password": "12345678"}},
		{"short full name", map[string]any{"fullName": "A", "email": "v4@example.com", "password": "Pizza1234"}},
		{"missing full name", map[string]any{"email": "v5@example.com", "password": "Pizza1234"}},
		{"invalid phone", map[string]any{"fullName": "Test User", "email": "v6@example.com", "password": "Pizza1234", "phone": "12345"}},
		{"invalid gender", map[string]any{"fullName": "Test User", "email": "v7@example.com", "password": "Pizza1234", "gender": "robot"}},
		{"unknown avatar", map[string]any{"fullName": "Test User", "email": "v8@example.com", "password": "Pizza1234", "avatarKey": "vip"}},
		{"malformed JSON", `{"fullName":`},
		{"trailing JSON", `{"fullName":"Test User","email":"v9@example.com","password":"Pizza1234"}{"x":1}`},
		{"empty body", ` `},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m3ExpectError(t, app.do(t, http.MethodPost, "/api/v1/auth/register", tc.body), http.StatusBadRequest, response.CodeValidationError)
		})
	}

	// One explicit field check: bad email details mention email.
	w = app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"fullName": "Test User", "email": "bad", "password": "short",
	})
	env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	fields := map[string]bool{}
	for _, d := range env.Error.Details {
		fields[d.Field] = true
	}
	if !fields["email"] || !fields["password"] {
		t.Errorf("validation details fields = %v, want email and password", fields)
	}
	if n := tableCount(t, app.pool, "users"); n != 1 {
		t.Errorf("users after validation failures = %d, want 1", n)
	}
}

func TestM3RegisterAvatarDefaults(t *testing.T) {
	app := newM3App(t, nil)
	cases := []struct {
		email     string
		gender    string
		avatarKey string
		want      string
	}{
		{"male@example.com", "male", "", "male-default"},
		{"neutral@example.com", "", "", "neutral-default"},
		{"other@example.com", "other", "", "neutral-default"},
		{"explicit@example.com", "female", "male-default", "male-default"},
	}
	for _, tc := range cases {
		body := map[string]any{"fullName": "Test User", "email": tc.email, "password": "Pizza1234"}
		if tc.gender != "" {
			body["gender"] = tc.gender
		}
		if tc.avatarKey != "" {
			body["avatarKey"] = tc.avatarKey
		}
		w := app.do(t, http.MethodPost, "/api/v1/auth/register", body)
		if w.Code != http.StatusCreated {
			t.Fatalf("register %s: status=%d body=%s", tc.email, w.Code, w.Body.String())
		}
		var data struct {
			User struct {
				AvatarKey string `json:"avatarKey"`
			} `json:"user"`
		}
		m3DecodeData(t, w, &data)
		if data.User.AvatarKey != tc.want {
			t.Errorf("%s avatarKey = %q, want %q", tc.email, data.User.AvatarKey, tc.want)
		}
	}
}

func TestM3RegisterDuplicateEmail(t *testing.T) {
	app := newM3App(t, nil)
	if w := m3Register(t, app, "dup@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("first register status = %d, body=%s", w.Code, w.Body.String())
	}
	for _, email := range []string{"dup@example.com", "  DUP@Example.COM "} {
		w := m3Register(t, app, email, "Pizza1234")
		m3ExpectError(t, w, http.StatusConflict, response.CodeConflict)
	}
	// Existing verified account is also rejected.
	_, code := registerAndGetOTP(t, app, "verified@example.com", "Pizza1234")
	if w := verifyEmail(t, app, "verified@example.com", code); w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	w := m3Register(t, app, "verified@example.com", "Pizza1234")
	m3ExpectError(t, w, http.StatusConflict, response.CodeConflict)
}

func TestM3RegisterRateLimitPerIP(t *testing.T) {
	app := newM3App(t, nil)

	// Invalid input never consumes the limiter.
	for i := 0; i < 3; i++ {
		w := app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]any{
			"fullName": "Test User", "email": "bad-email", "password": "Pizza1234",
		})
		m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	}

	for i := 0; i < 5; i++ {
		w := m3Register(t, app, "rl"+strconv.Itoa(i)+"@example.com", "Pizza1234")
		if w.Code != http.StatusCreated {
			t.Fatalf("register %d status = %d, body=%s", i, w.Code, w.Body.String())
		}
	}
	w := m3Register(t, app, "rl6@example.com", "Pizza1234")
	env := m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if env.Error.Message == "" {
		t.Errorf("429 error message is empty")
	}
	retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Errorf("Retry-After = %q, want integer >= 1", w.Header().Get("Retry-After"))
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE email = 'rl6@example.com'`); n != 0 {
		t.Errorf("rate-limited registration created %d users", n)
	}
	// A different IP is unaffected.
	if w := m3Register(t, app, "rl6@example.com", "Pizza1234", withRemoteIP("203.0.113.55")); w.Code != http.StatusCreated {
		t.Fatalf("registration from different IP status = %d, body=%s", w.Code, w.Body.String())
	}
}

func TestM3VerifyEmailFlow(t *testing.T) {
	app := newM3App(t, nil)
	userID, code := registerAndGetOTP(t, app, "verify@example.com", "Pizza1234")

	started := time.Now()
	w := verifyEmail(t, app, "  VERIFY@Example.COM ", code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	m3DecodeData(t, w, &raw)
	if _, has := raw["refreshToken"]; has {
		t.Errorf("browser verify response must not include refreshToken in JSON")
	}
	var data m3AuthData
	m3DecodeData(t, w, &data)
	if data.User["email"] != "verify@example.com" || data.User["emailVerified"] != true {
		t.Errorf("verified user payload = %v", data.User)
	}
	if data.AccessToken == "" || data.TokenType != "Bearer" || data.ExpiresIn != 900 {
		t.Errorf("unexpected token payload: accessToken=%q tokenType=%q expiresIn=%d", data.AccessToken, data.TokenType, data.ExpiresIn)
	}
	if data.RefreshToken != "" {
		t.Errorf("browser verify JSON refreshToken = %q, want empty", data.RefreshToken)
	}
	cookie := refreshCookie(t, w)
	if cookie.Value == "" || !cookie.HttpOnly || cookie.Path != "/api/v1/auth" || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Errorf("unexpected refresh cookie: %+v", cookie)
	}

	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE id = $1 AND email_verified_at IS NOT NULL`, userID); n != 1 {
		t.Errorf("user email_verified_at not set")
	}
	var consumedAt *time.Time
	if err := app.pool.QueryRow(context.Background(), `SELECT consumed_at FROM email_otp_codes WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1`, userID).Scan(&consumedAt); err != nil {
		t.Fatalf("read OTP consumed_at: %v", err)
	}
	if consumedAt == nil {
		t.Errorf("OTP consumed_at is NULL after verification")
	}

	if n := tableCount(t, app.pool, "refresh_tokens"); n != 1 {
		t.Fatalf("refresh_tokens count = %d, want 1", n)
	}
	var tokenHash, dbUserID, familyID string
	var expiresAt time.Time
	if err := app.pool.QueryRow(context.Background(), `
		SELECT token_hash, user_id::text, family_id::text, expires_at FROM refresh_tokens LIMIT 1`).Scan(&tokenHash, &dbUserID, &familyID, &expiresAt); err != nil {
		t.Fatalf("read refresh token: %v", err)
	}
	if tokenHash != sha256Hex(cookie.Value) {
		t.Errorf("stored refresh token hash does not match cookie value")
	}
	if dbUserID != userID.String() || familyID == "" {
		t.Errorf("refresh token user/family mismatch: user=%s family=%s", dbUserID, familyID)
	}
	m3TimeWithin(t, expiresAt, started.Add(720*time.Hour), 2*time.Minute, "verify-email session expiry")

	// Reusing the consumed code fails.
	w = verifyEmail(t, app, "verify@example.com", code)
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)

	// Native client receives the refresh token in JSON and no cookie.
	app2 := newM3App(t, nil)
	_, nativeCode := registerAndGetOTP(t, app2, "native@example.com", "Pizza1234")
	w = verifyEmail(t, app2, "native@example.com", nativeCode, withHeader("X-Client-Type", "native"))
	if w.Code != http.StatusOK {
		t.Fatalf("native verify status = %d, body=%s", w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) {
		t.Errorf("native verify must not set a refresh cookie")
	}
	var nativeData m3AuthData
	m3DecodeData(t, w, &nativeData)
	if nativeData.RefreshToken == "" {
		t.Errorf("native verify response missing refreshToken")
	}
	if n := queryInt(t, app2.pool, `SELECT count(*) FROM refresh_tokens WHERE token_hash = $1`, sha256Hex(nativeData.RefreshToken)); n != 1 {
		t.Errorf("native refresh token not persisted")
	}
}

func TestM3VerifyEmailAttemptsExpiryAndErrors(t *testing.T) {
	app := newM3App(t, nil)

	// Invalid input shapes.
	cases := []struct {
		name string
		body any
	}{
		{"invalid email", map[string]any{"email": "bad", "code": "123456"}},
		{"short code", map[string]any{"email": "x@example.com", "code": "12345"}},
		{"letters code", map[string]any{"email": "x@example.com", "code": "abcdef"}},
		{"malformed JSON", `{"email":`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodPost, "/api/v1/auth/verify-email", tc.body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		})
	}

	// Unknown email.
	w := verifyEmail(t, app, "nobody@example.com", "123456")
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)

	// Max attempts invalidates the code.
	userID, code := registerAndGetOTP(t, app, "attempts@example.com", "Pizza1234")
	wrong := "000000"
	if wrong == code {
		wrong = "111111"
	}
	for i := 1; i <= 5; i++ {
		w = verifyEmail(t, app, "attempts@example.com", wrong)
		m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)
		var attempts int
		var consumedAt *time.Time
		if err := app.pool.QueryRow(context.Background(), `SELECT attempts, consumed_at FROM email_otp_codes WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1`, userID).Scan(&attempts, &consumedAt); err != nil {
			t.Fatalf("read OTP attempts: %v", err)
		}
		if attempts != i {
			t.Errorf("attempts after %d wrong tries = %d", i, attempts)
		}
		if i == 5 && consumedAt == nil {
			t.Errorf("OTP not consumed after max attempts")
		}
		if i < 5 && consumedAt != nil {
			t.Errorf("OTP consumed too early at attempt %d", i)
		}
	}
	// Correct code no longer works.
	w = verifyEmail(t, app, "attempts@example.com", code)
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)

	// Clear cooldown and resend; the new code works.
	m3DeleteKeys(t, app, "pizzaiolo:rl:auth:otp:cooldown:*")
	before := len(app.notifier.OTPs())
	w = app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "attempts@example.com"})
	if w.Code != http.StatusAccepted {
		t.Fatalf("resend status = %d, body=%s", w.Code, w.Body.String())
	}
	otps := app.notifier.WaitOTPs(t, before+1)
	if len(otps) != before+1 {
		t.Fatalf("resend OTP delta = %d, want 1", len(otps)-before)
	}
	newCode := otps[len(otps)-1].Code
	if newCode == code {
		t.Fatalf("test cannot distinguish old/new code; got same code twice")
	}
	if w := verifyEmail(t, app, "attempts@example.com", newCode); w.Code != http.StatusOK {
		t.Fatalf("verify with resent code status = %d, body=%s", w.Code, w.Body.String())
	}

	// Expired code is rejected and consumed.
	app2 := newM3App(t, nil)
	expiredUser, expiredCode := registerAndGetOTP(t, app2, "expired@example.com", "Pizza1234")
	mustExec(t, app2.pool, `UPDATE email_otp_codes SET expires_at = now() - interval '1 minute' WHERE user_id = $1`, expiredUser)
	w = verifyEmail(t, app2, "expired@example.com", expiredCode)
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)
	var expiredConsumed *time.Time
	if err := app2.pool.QueryRow(context.Background(), `SELECT consumed_at FROM email_otp_codes WHERE user_id = $1`, expiredUser).Scan(&expiredConsumed); err != nil {
		t.Fatalf("read expired OTP: %v", err)
	}
	if expiredConsumed == nil {
		t.Errorf("expired OTP was not consumed")
	}

	// Blocked users cannot verify.
	app3 := newM3App(t, nil)
	blockedID, blockedCode := registerAndGetOTP(t, app3, "blocked-verify@example.com", "Pizza1234")
	mustExec(t, app3.pool, `UPDATE users SET is_blocked = true WHERE id = $1`, blockedID)
	w = verifyEmail(t, app3, "blocked-verify@example.com", blockedCode)
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	if n := queryInt(t, app3.pool, `SELECT count(*) FROM users WHERE id = $1 AND email_verified_at IS NOT NULL`, blockedID); n != 0 {
		t.Errorf("blocked user was verified")
	}
}

func TestM3ResendVerification(t *testing.T) {
	app := newM3App(t, nil)
	if w := m3Register(t, app, "resend@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}
	firstCode := app.notifier.WaitOTPs(t, 1)[0].Code

	// Immediate resend is rate-limited by the 60-second cooldown.
	w := app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "resend@example.com"})
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if w.Header().Get("Retry-After") == "" {
		t.Errorf("429 response missing Retry-After")
	}

	// Generic success for unknown, verified, and blocked accounts without email.
	m3FlushRateLimits(t, app)
	if w := m3Register(t, app, "verified@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("register verified status = %d", w.Code)
	}
	verifiedCode := app.notifier.WaitOTPs(t, 2)[1].Code
	if w := verifyEmail(t, app, "verified@example.com", verifiedCode); w.Code != http.StatusOK {
		t.Fatalf("verify status = %d, body=%s", w.Code, w.Body.String())
	}
	m3FlushRateLimits(t, app)

	if w := m3Register(t, app, "blocked-resend@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("register blocked status = %d", w.Code)
	}
	m3FlushRateLimits(t, app)
	mustExec(t, app.pool, `UPDATE users SET is_blocked = true WHERE email = 'blocked-resend@example.com'`)

	before := len(app.notifier.WaitOTPs(t, 3))
	for _, email := range []string{"unknown-resend@example.com", "verified@example.com", "blocked-resend@example.com"} {
		w := app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": email})
		if w.Code != http.StatusAccepted {
			t.Fatalf("resend %s status = %d, body=%s", email, w.Code, w.Body.String())
		}
		var msg struct {
			Message string `json:"message"`
		}
		m3DecodeData(t, w, &msg)
		if msg.Message != auth.MessageResendVerification {
			t.Errorf("resend message = %q, want %q", msg.Message, auth.MessageResendVerification)
		}
	}
	if got := len(app.notifier.OTPs()); got != before {
		t.Errorf("notifier OTP count changed for unknown/verified/blocked resend: before=%d after=%d", before, got)
	}

	// A new resend code invalidates the older code.
	m3FlushRateLimits(t, app)
	before = len(app.notifier.OTPs())
	w = app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "resend@example.com"})
	if w.Code != http.StatusAccepted {
		t.Fatalf("resend status = %d, body=%s", w.Code, w.Body.String())
	}
	if got := len(app.notifier.WaitOTPs(t, before+1)); got != before+1 {
		t.Fatalf("resend OTP delta = %d, want 1", got-before)
	}
	secondCode := app.notifier.LastOTP(t).Code
	resendUser := m3UserID(t, app.pool, "resend@example.com")
	var activeCount int64
	if err := app.pool.QueryRow(context.Background(), `SELECT count(*) FROM email_otp_codes WHERE user_id = $1 AND consumed_at IS NULL`, resendUser).Scan(&activeCount); err != nil {
		t.Fatalf("count active OTPs: %v", err)
	}
	if activeCount != 1 {
		t.Errorf("active OTP rows = %d, want 1", activeCount)
	}
	if firstCode != secondCode {
		w = verifyEmail(t, app, "resend@example.com", firstCode)
		m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)
	}
	if w := verifyEmail(t, app, "resend@example.com", secondCode); w.Code != http.StatusOK {
		t.Fatalf("verify with new code status = %d, body=%s", w.Code, w.Body.String())
	}

	// Invalid email shape is validated before rate limiting.
	w = app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "bad"})
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
}

func TestM3ResendHourlyCapAndCooldownTiming(t *testing.T) {
	app := newM3App(t, func(cfg *config.Config) {
		cfg.OTPResendCooldown = 30 * time.Millisecond
	})
	if w := m3Register(t, app, "cap@example.com", "Pizza1234"); w.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body=%s", w.Code, w.Body.String())
	}
	for i := 1; i <= 5; i++ {
		time.Sleep(40 * time.Millisecond)
		w := app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "cap@example.com"})
		if w.Code != http.StatusAccepted {
			t.Fatalf("resend %d status = %d, body=%s", i, w.Code, w.Body.String())
		}
	}
	time.Sleep(40 * time.Millisecond)
	w := app.do(t, http.MethodPost, "/api/v1/auth/resend-verification", map[string]any{"email": "cap@example.com"})
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if got := len(app.notifier.WaitOTPs(t, 6)); got != 6 {
		t.Errorf("OTP emails = %d, want 6 (1 register + 5 resends)", got)
	}
}

func TestM3VerifyEmailRateLimitPerIP(t *testing.T) {
	app := newM3App(t, nil)
	for i := 0; i < 10; i++ {
		w := verifyEmail(t, app, "unknown@example.com", "123456")
		m3ExpectError(t, w, http.StatusBadRequest, response.CodeInvalidCode)
	}
	w := verifyEmail(t, app, "unknown@example.com", "123456")
	m3ExpectError(t, w, http.StatusTooManyRequests, response.CodeRateLimited)
	if _, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil {
		t.Errorf("Retry-After = %q, want integer", w.Header().Get("Retry-After"))
	}
	if w := verifyEmail(t, app, "unknown@example.com", "123456", withRemoteIP("203.0.113.9")); w.Code != http.StatusBadRequest {
		t.Fatalf("verify from different IP status = %d, want 400 (body=%s)", w.Code, w.Body.String())
	}
	// Register validation still works and strings import sanity.
	if !strings.Contains(m3DecodeError(t, app.do(t, http.MethodPost, "/api/v1/auth/register", `{}`)).Error.Message, "validation") {
		t.Errorf("unexpected validation message")
	}
}
