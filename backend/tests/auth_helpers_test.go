package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/testutil"
)

type capturedOTP struct {
	To        string
	FullName  string
	Code      string
	ExpiresIn time.Duration
}

type capturedReset struct {
	To        string
	FullName  string
	Link      string
	ExpiresIn time.Duration
}

type capturedMessage struct {
	Template  string
	To        string
	FullName  string
	Subject   string
	Text      string
	HTML      string
	Order     notify.OrderEmailData
	Refund    notify.RefundEmailData
	Contact   notify.ContactEmailData
	OrderSet  bool
	RefundSet bool
}

// syncBuffer is a goroutine-safe bytes.Buffer for capturing slog output while
// the async notification worker is running.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureNotifier records emails delivered by the async notification worker.
type captureNotifier struct {
	mu       sync.Mutex
	otps     []capturedOTP
	resets   []capturedReset
	messages []capturedMessage
	failures map[string]error
}

var _ notify.Notifier = (*captureNotifier)(nil)

// Fail makes subsequent sends for template return err without recording.
func (n *captureNotifier) Fail(template string, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.failures == nil {
		n.failures = make(map[string]error)
	}
	n.failures[template] = err
}

func (n *captureNotifier) failureLocked(template string) error {
	if n.failures == nil {
		return nil
	}
	return n.failures[template]
}

func (n *captureNotifier) SendVerificationOTP(_ context.Context, to, fullName, code string, expiresIn time.Duration) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.failureLocked(notify.TemplateVerificationOTP); err != nil {
		return err
	}
	n.otps = append(n.otps, capturedOTP{To: to, FullName: fullName, Code: code, ExpiresIn: expiresIn})
	n.messages = append(n.messages, capturedMessage{
		Template: notify.TemplateVerificationOTP,
		To:       to,
		FullName: fullName,
	})
	return nil
}

func (n *captureNotifier) SendPasswordReset(_ context.Context, to, fullName, link string, expiresIn time.Duration) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.failureLocked(notify.TemplatePasswordReset); err != nil {
		return err
	}
	n.resets = append(n.resets, capturedReset{To: to, FullName: fullName, Link: link, ExpiresIn: expiresIn})
	n.messages = append(n.messages, capturedMessage{
		Template: notify.TemplatePasswordReset,
		To:       to,
		FullName: fullName,
		Text:     link,
	})
	return nil
}

func (n *captureNotifier) SendOrderPlaced(_ context.Context, to, fullName string, data notify.OrderEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateOrderPlaced,
		To:       to,
		FullName: fullName,
		Order:    data,
		OrderSet: true,
	})
}

func (n *captureNotifier) SendOrderOutForDelivery(_ context.Context, to, fullName string, data notify.OrderEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateOrderOutForDelivery,
		To:       to,
		FullName: fullName,
		Order:    data,
		OrderSet: true,
	})
}

func (n *captureNotifier) SendOrderDelivered(_ context.Context, to, fullName string, data notify.OrderEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateOrderDelivered,
		To:       to,
		FullName: fullName,
		Order:    data,
		OrderSet: true,
	})
}

func (n *captureNotifier) SendOrderCancelled(_ context.Context, to, fullName string, data notify.OrderEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateOrderCancelled,
		To:       to,
		FullName: fullName,
		Order:    data,
		OrderSet: true,
	})
}

func (n *captureNotifier) SendRefundProcessed(_ context.Context, to, fullName string, data notify.RefundEmailData) error {
	return n.recordMessage(capturedMessage{
		Template:  notify.TemplateRefundProcessed,
		To:        to,
		FullName:  fullName,
		Refund:    data,
		RefundSet: true,
	})
}

func (n *captureNotifier) SendContactAck(_ context.Context, to, name string, data notify.ContactEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateContactAck,
		To:       to,
		FullName: name,
		Contact:  data,
	})
}

func (n *captureNotifier) SendContactReply(_ context.Context, to, name string, data notify.ContactEmailData) error {
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateContactReply,
		To:       to,
		FullName: name,
		Contact:  data,
	})
}

func (n *captureNotifier) SendOptionalUpdate(_ context.Context, to, fullName string, notificationsEnabled bool, subject, body string) error {
	if !notificationsEnabled {
		return nil
	}
	return n.recordMessage(capturedMessage{
		Template: notify.TemplateOptionalUpdate,
		To:       to,
		FullName: fullName,
		Subject:  subject,
		Text:     body,
	})
}

func (n *captureNotifier) recordMessage(msg capturedMessage) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.failureLocked(msg.Template); err != nil {
		return err
	}
	n.messages = append(n.messages, msg)
	return nil
}

func (n *captureNotifier) OTPs() []capturedOTP {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]capturedOTP(nil), n.otps...)
}

func (n *captureNotifier) WaitOTPs(t *testing.T, want int) []capturedOTP {
	t.Helper()
	waitForCapture(t, fmt.Sprintf("%d verification OTPs", want), func() bool {
		return len(n.OTPs()) >= want
	})
	return n.OTPs()
}

func (n *captureNotifier) LastOTP(t *testing.T) capturedOTP {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.otps) == 0 {
		t.Fatalf("no verification OTP was captured")
	}
	return n.otps[len(n.otps)-1]
}

func (n *captureNotifier) Resets() []capturedReset {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]capturedReset(nil), n.resets...)
}

func (n *captureNotifier) WaitResets(t *testing.T, want int) []capturedReset {
	t.Helper()
	waitForCapture(t, fmt.Sprintf("%d password resets", want), func() bool {
		return len(n.Resets()) >= want
	})
	return n.Resets()
}

func (n *captureNotifier) LastReset(t *testing.T) capturedReset {
	t.Helper()
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.resets) == 0 {
		t.Fatalf("no password reset was captured")
	}
	return n.resets[len(n.resets)-1]
}

func (n *captureNotifier) Messages() []capturedMessage {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]capturedMessage(nil), n.messages...)
}

func (n *captureNotifier) MessagesByTemplate(template string) []capturedMessage {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []capturedMessage
	for _, msg := range n.messages {
		if msg.Template == template {
			out = append(out, msg)
		}
	}
	return out
}

func (n *captureNotifier) WaitMessages(t *testing.T, want int) []capturedMessage {
	t.Helper()
	waitForCapture(t, fmt.Sprintf("%d messages", want), func() bool {
		return len(n.Messages()) >= want
	})
	return n.Messages()
}

func (n *captureNotifier) WaitTemplate(t *testing.T, template string, want int) []capturedMessage {
	t.Helper()
	waitForCapture(t, fmt.Sprintf("%d %s messages", want, template), func() bool {
		return len(n.MessagesByTemplate(template)) >= want
	})
	return n.MessagesByTemplate(template)
}

func waitForCapture(t *testing.T, label string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", label)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

type m3App struct {
	server   *httpserver.Server
	cfg      *config.Config
	pool     *pgxpool.Pool
	rdb      *redis.Client
	notifier *captureNotifier
	logs     *syncBuffer
}

func newM3App(t *testing.T, mutate func(*config.Config), opts ...httpserver.Option) *m3App {
	t.Helper()
	cfg := testutil.TestConfig(t)
	if mutate != nil {
		mutate(cfg)
	}
	pool := testutil.NewPool(t, cfg)
	testutil.ResetAndMigrate(t, cfg, pool)
	rdb := testutil.NewTestRedis(t, cfg)
	testutil.FlushRedis(t, rdb)

	var buf syncBuffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	notifier := &captureNotifier{}
	allOpts := append([]httpserver.Option{httpserver.WithNotifier(notifier)}, opts...)
	server, err := httpserver.New(cfg, logger, pool, rdb, allOpts...)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(server.Close)
	return &m3App{
		server:   server,
		cfg:      cfg,
		pool:     pool,
		rdb:      rdb,
		notifier: notifier,
		logs:     &buf,
	}
}

type m3Opt func(*http.Request)

func withHeader(key, value string) m3Opt {
	return func(r *http.Request) {
		r.Header.Set(key, value)
	}
}

func withBearer(token string) m3Opt {
	return withHeader("Authorization", "Bearer "+token)
}

func withCookieValue(name, value string) m3Opt {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
}

func withRefreshCookie(token string) m3Opt {
	return withCookieValue("refresh_token", token)
}

func withRemoteIP(ip string) m3Opt {
	return func(r *http.Request) {
		r.RemoteAddr = ip + ":43210"
	}
}

func withUserAgent(ua string) m3Opt {
	return withHeader("User-Agent", ua)
}

// do performs an HTTP request. body may be nil, a string/[]byte of raw JSON, or
// any value that is JSON-encoded.
func (a *m3App) do(t *testing.T, method, path string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	hasBody := false
	switch v := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(v)
		hasBody = true
	case []byte:
		reader = bytes.NewReader(v)
		hasBody = true
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
		hasBody = true
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "198.51.100.10:43210"
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		if opt != nil {
			opt(req)
		}
	}
	w := httptest.NewRecorder()
	a.server.Handler().ServeHTTP(w, req)
	return w
}

func m3DecodeData(t *testing.T, w *httptest.ResponseRecorder, dst any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode data envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	if dst == nil {
		return
	}
	if err := json.Unmarshal(env.Data, dst); err != nil {
		t.Fatalf("decode data payload: %v (body=%q)", err, w.Body.String())
	}
}

func m3DecodeError(t *testing.T, w *httptest.ResponseRecorder) response.ErrorResponse {
	t.Helper()
	var env response.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	return env
}

func m3ExpectError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) response.ErrorResponse {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d (body=%q)", w.Code, status, w.Body.String())
	}
	env := m3DecodeError(t, w)
	if env.Error.Code != code {
		t.Fatalf("error code = %q, want %q (body=%q)", env.Error.Code, code, w.Body.String())
	}
	if env.Error.RequestID == "" {
		t.Errorf("error envelope is missing requestId")
	}
	return env
}

// refreshCookie returns the refresh_token cookie set by a response.
func refreshCookie(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "refresh_token" {
			return cookie
		}
	}
	t.Fatalf("response has no refresh_token cookie (Set-Cookie=%v)", w.Header().Values("Set-Cookie"))
	return nil
}

func hasRefreshCookie(w *httptest.ResponseRecorder) bool {
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "refresh_token" {
			return true
		}
	}
	return false
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

type m3AuthData struct {
	User         map[string]any `json:"user"`
	AccessToken  string         `json:"accessToken"`
	RefreshToken string         `json:"refreshToken"`
	TokenType    string         `json:"tokenType"`
	ExpiresIn    int            `json:"expiresIn"`
}

func m3Register(t *testing.T, app *m3App, email, password string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"fullName": "Test Customer",
		"email":    email,
		"password": password,
	}, opts...)
}

// registerAndGetOTP registers a user and returns their ID and captured OTP.
func registerAndGetOTP(t *testing.T, app *m3App, email, password string) (uuid.UUID, string) {
	t.Helper()
	before := len(app.notifier.OTPs())
	w := m3Register(t, app, email, password)
	if w.Code != http.StatusCreated {
		t.Fatalf("register %s: status=%d body=%s", email, w.Code, w.Body.String())
	}
	if hasRefreshCookie(w) {
		t.Fatalf("register must not set a refresh cookie")
	}
	otps := app.notifier.WaitOTPs(t, before+1)
	if len(otps) != before+1 {
		t.Fatalf("register notifier OTP count delta = %d, want 1", len(otps)-before)
	}
	otp := otps[len(otps)-1]
	if otp.To != strings.ToLower(strings.TrimSpace(email)) {
		t.Fatalf("OTP recipient = %q, want %q", otp.To, strings.ToLower(strings.TrimSpace(email)))
	}
	userID := m3UserID(t, app.pool, email)
	return userID, otp.Code
}

func verifyEmail(t *testing.T, app *m3App, email, code string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/auth/verify-email", map[string]any{
		"email": email,
		"code":  code,
	}, opts...)
}

// registerAndVerify completes registration and email verification and returns
// the resulting session.
func registerAndVerify(t *testing.T, app *m3App, email, password string) m3AuthData {
	t.Helper()
	_, code := registerAndGetOTP(t, app, email, password)
	w := verifyEmail(t, app, email, code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify-email %s: status=%d body=%s", email, w.Code, w.Body.String())
	}
	var data m3AuthData
	m3DecodeData(t, w, &data)
	data.RefreshToken = refreshCookie(t, w).Value
	return data
}

func m3Login(t *testing.T, app *m3App, email, password string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"email":    email,
		"password": password,
	}, opts...)
}

func m3UserID(t *testing.T, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, strings.ToLower(strings.TrimSpace(email))).Scan(&id); err != nil {
		t.Fatalf("lookup user %q: %v", email, err)
	}
	return id
}

func m3FlushRateLimits(t *testing.T, app *m3App) {
	t.Helper()
	ctx := context.Background()
	keys, err := app.rdb.Keys(ctx, "pizzaiolo:rl:*").Result()
	if err != nil {
		t.Fatalf("list rate limit keys: %v", err)
	}
	if len(keys) > 0 {
		if err := app.rdb.Del(ctx, keys...).Err(); err != nil {
			t.Fatalf("delete rate limit keys: %v", err)
		}
	}
}

func m3DeleteKeys(t *testing.T, app *m3App, pattern string) {
	t.Helper()
	ctx := context.Background()
	keys, err := app.rdb.Keys(ctx, pattern).Result()
	if err != nil {
		t.Fatalf("list keys %q: %v", pattern, err)
	}
	if len(keys) > 0 {
		if err := app.rdb.Del(ctx, keys...).Err(); err != nil {
			t.Fatalf("delete keys %q: %v", pattern, err)
		}
	}
}

// m3TimeWithin asserts that got is within tolerance of want.
func m3TimeWithin(t *testing.T, got, want time.Time, tolerance time.Duration, label string) {
	t.Helper()
	diff := got.Sub(want)
	if diff < 0 {
		diff = -diff
	}
	if diff > tolerance {
		t.Fatalf("%s = %s, want within %s of %s (diff=%s)", label, got.UTC().Format(time.RFC3339), tolerance, want.UTC().Format(time.RFC3339), diff)
	}
}
