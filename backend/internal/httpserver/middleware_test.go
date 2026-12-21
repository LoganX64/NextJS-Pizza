package httpserver_test

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/testutil"
)

type testSyncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *testSyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *testSyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type testApp struct {
	server *httpserver.Server
	logs   *testSyncBuffer
	cfg    *config.Config
}

func newTestApp(t *testing.T, mutate func(*config.Config)) *testApp {
	t.Helper()
	cfg := testutil.TestConfig(t)
	if mutate != nil {
		mutate(cfg)
	}
	var buf testSyncBuffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server, err := httpserver.New(cfg, logger, nil, nil)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(server.Close)
	return &testApp{server: server, logs: &buf, cfg: cfg}
}

func (a *testApp) do(method, target string, setup func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if setup != nil {
		setup(req)
	}
	w := httptest.NewRecorder()
	a.server.Handler().ServeHTTP(w, req)
	return w
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) response.ErrorResponse {
	t.Helper()
	var body response.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error envelope: %v (body=%q)", err, w.Body.String())
	}
	return body
}

func logEntries(t *testing.T, buf *testSyncBuffer) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line is not JSON: %v (%s)", err, line)
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestHealthzAndSecurityHeaders(t *testing.T) {
	app := newTestApp(t, nil)
	w := app.do(http.MethodGet, "/healthz", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if strings.TrimSpace(w.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("body = %s", w.Body.String())
	}
	requestID := w.Header().Get(response.RequestIDHeader)
	if _, err := uuid.Parse(requestID); err != nil {
		t.Fatalf("X-Request-ID = %q is not a UUID: %v", requestID, err)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; frame-ancestors 'none'" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := w.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS should not be sent in development, got %q", got)
	}

	second := app.do(http.MethodGet, "/healthz", nil)
	if second.Header().Get(response.RequestIDHeader) == requestID {
		t.Errorf("request IDs should be unique")
	}
}

func TestNotFoundAndMethodNotAllowedEnvelopes(t *testing.T) {
	app := newTestApp(t, nil)

	w := app.do(http.MethodGet, "/does-not-exist", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("404 status = %d", w.Code)
	}
	body := decodeError(t, w)
	if body.Error.Code != response.CodeNotFound || body.Error.RequestID == "" {
		t.Fatalf("unexpected 404 envelope: %+v", body)
	}
	if body.Error.RequestID != w.Header().Get(response.RequestIDHeader) {
		t.Errorf("requestId mismatch: body=%q header=%q", body.Error.RequestID, w.Header().Get(response.RequestIDHeader))
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("404 response missing security headers")
	}

	w = app.do(http.MethodPost, "/healthz", nil)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("405 status = %d", w.Code)
	}
	body = decodeError(t, w)
	if body.Error.Code != response.CodeMethodNotAllowed || body.Error.RequestID == "" {
		t.Fatalf("unexpected 405 envelope: %+v", body)
	}
}

func TestAccessLogIsStructuredAndRedactsSensitiveRequestData(t *testing.T) {
	app := newTestApp(t, nil)
	app.server.Engine().GET("/probe", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": "ok"})
	})

	w := app.do(http.MethodGet, "/probe?token=super-secret-query", func(r *http.Request) {
		r.RemoteAddr = "192.0.2.1:4567"
		r.Header.Set("Authorization", "Bearer super-secret-token")
		r.Header.Set("Cookie", "refresh_token=super-secret-cookie")
		r.Header.Set("X-Request-ID", "client-supplied-id")
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	raw := app.logs.String()
	lowered := strings.ToLower(raw)
	for _, forbidden := range []string{
		"super-secret", "authorization", "cookie", "bearer", "refresh_token",
		"client-supplied-id", "super-secret-query", "token=",
	} {
		if strings.Contains(lowered, forbidden) {
			t.Errorf("access log leaked %q: %s", forbidden, raw)
		}
	}

	entries := logEntries(t, app.logs)
	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d: %s", len(entries), raw)
	}
	entry := entries[0]
	if entry["msg"] != "http request" || entry["method"] != "GET" || entry["path"] != "/probe" {
		t.Fatalf("unexpected log entry: %v", entry)
	}
	if entry["status"] != float64(http.StatusOK) {
		t.Fatalf("status = %v", entry["status"])
	}
	if entry["client_ip"] != "192.0.2.1" {
		t.Fatalf("client_ip = %v", entry["client_ip"])
	}
	if entry["request_id"] != w.Header().Get(response.RequestIDHeader) {
		t.Fatalf("request_id = %v, header = %q", entry["request_id"], w.Header().Get(response.RequestIDHeader))
	}
	if _, ok := entry["latency_ms"]; !ok {
		t.Fatal("missing latency_ms")
	}
}

func TestRecoveryReturnsInternalErrorEnvelope(t *testing.T) {
	app := newTestApp(t, nil)
	app.server.Engine().GET("/panic", func(_ *gin.Context) {
		panic("boom")
	})

	w := app.do(http.MethodGet, "/panic", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	body := decodeError(t, w)
	if body.Error.Code != response.CodeInternalError || body.Error.RequestID == "" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("recovery response missing security headers")
	}

	entries := logEntries(t, app.logs)
	var sawPanic, sawAccess bool
	for _, entry := range entries {
		if entry["msg"] == "panic recovered" {
			sawPanic = true
			if !strings.Contains(entry["stack"].(string), "panic") && !strings.Contains(entry["stack"].(string), "goroutine") {
				t.Errorf("panic log missing stack: %v", entry["stack"])
			}
		}
		if entry["msg"] == "http request" && entry["status"] == float64(http.StatusInternalServerError) {
			sawAccess = true
		}
	}
	if !sawPanic || !sawAccess {
		t.Fatalf("expected panic and access log entries: %s", app.logs.String())
	}
}

func TestCORSExactOriginAndPreflight(t *testing.T) {
	app := newTestApp(t, nil)

	w := app.do(http.MethodGet, "/healthz", func(r *http.Request) {
		r.Header.Set("Origin", "http://localhost:3000")
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("ACAO = %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("ACAC = %q", got)
	}
	if got := strings.Join(w.Header().Values("Vary"), ","); !strings.Contains(got, "Origin") {
		t.Fatalf("Vary = %q, want Origin", got)
	}

	w = app.do(http.MethodOptions, "/healthz", func(r *http.Request) {
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Access-Control-Request-Method", "POST")
		r.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
	})
	if w.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Errorf("preflight ACAO = %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("preflight methods = %q", w.Header().Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight headers = %q", w.Header().Get("Access-Control-Allow-Headers"))
	}
	if w.Header().Get("Access-Control-Max-Age") == "" {
		t.Error("preflight missing Max-Age")
	}

	w = app.do(http.MethodGet, "/healthz", func(r *http.Request) {
		r.Header.Set("Origin", "https://evil.example")
	})
	if w.Code != http.StatusOK {
		t.Fatalf("disallowed simple request status = %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin received ACAO %q", got)
	}
	if got := strings.Join(w.Header().Values("Vary"), ","); !strings.Contains(got, "Origin") {
		t.Fatalf("Vary = %q, want Origin even for disallowed origins", got)
	}

	w = app.do(http.MethodOptions, "/healthz", func(r *http.Request) {
		r.Header.Set("Origin", "https://evil.example")
		r.Header.Set("Access-Control-Request-Method", "POST")
	})
	if w.Code != http.StatusForbidden {
		t.Fatalf("disallowed preflight status = %d, want 403", w.Code)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("disallowed preflight received ACAO")
	}
	if body := decodeError(t, w); body.Error.Code != response.CodeForbidden {
		t.Errorf("preflight error code = %q", body.Error.Code)
	}
}

func TestCORSRejectsWildcardAtStartup(t *testing.T) {
	cfg := testutil.TestConfig(t)
	cfg.CORSAllowedOrigins = []string{"*"}
	server, err := httpserver.New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), nil, nil)
	if err == nil || server != nil {
		t.Fatal("expected New to reject wildcard CORS origin")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "wildcard") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSecurityHeadersHSTSHttpsOnlyInProduction(t *testing.T) {
	prodApp := newTestApp(t, func(cfg *config.Config) {
		cfg.AppEnv = config.EnvProduction
	})

	// Production behind a TLS-terminating proxy.
	w := prodApp.do(http.MethodGet, "/healthz", func(r *http.Request) {
		r.Header.Set("X-Forwarded-Proto", "https")
	})
	if got := w.Header().Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=") {
		t.Fatalf("production https HSTS = %q", got)
	}

	// Production over direct TLS.
	w = prodApp.do(http.MethodGet, "/healthz", func(r *http.Request) {
		r.TLS = &tls.ConnectionState{}
	})
	if got := w.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("production direct TLS should send HSTS")
	}

	// Production over plain HTTP: no HSTS.
	w = prodApp.do(http.MethodGet, "/healthz", nil)
	if got := w.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("production plain HTTP should not send HSTS, got %q", got)
	}

	// Development even with XFP https: no HSTS.
	devApp := newTestApp(t, nil)
	w = devApp.do(http.MethodGet, "/healthz", func(r *http.Request) {
		r.Header.Set("X-Forwarded-Proto", "https")
	})
	if got := w.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("development should not send HSTS, got %q", got)
	}
}

func TestCacheControlNoStoreOnPrivateRoutes(t *testing.T) {
	app := newTestApp(t, nil)
	for _, path := range []string{
		"/api/v1/auth/login",
		"/api/v1/users/me",
		"/api/v1/addresses",
		"/api/v1/users/me/preferences",
		"/api/v1/addresses/abc",
		"/api/v1/payments/verify",
		"/api/v1/contact",
		"/api/v1/admin/orders",
	} {
		app.server.Engine().GET(path, func(c *gin.Context) { c.Status(http.StatusOK) })
	}
	app.server.Engine().GET("/api/v1/menu/products", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, path := range []string{
		"/api/v1/auth/login",
		"/api/v1/users/me",
		"/api/v1/addresses",
		"/api/v1/users/me/preferences",
		"/api/v1/addresses/abc",
		"/api/v1/payments/verify",
		"/api/v1/contact",
		"/api/v1/admin/orders",
	} {
		w := app.do(http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d", path, w.Code)
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", path, got)
		}
	}

	w := app.do(http.MethodGet, "/api/v1/menu/products", nil)
	if got := w.Header().Get("Cache-Control"); strings.Contains(got, "no-store") {
		t.Errorf("public route must not be forced to no-store, got %q", got)
	}
}

func TestBodyLimit(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		cfg.HTTPMaxBodyBytes = 16
	})
	app.server.Engine().POST("/echo", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				response.Error(c, http.StatusRequestEntityTooLarge, response.CodePayloadTooLarge, "request body too large")
				return
			}
			response.Error(c, http.StatusBadRequest, response.CodeValidationError, "cannot read body")
			return
		}
		c.JSON(http.StatusOK, gin.H{"length": len(body)})
	})

	tooLarge := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(strings.Repeat("a", 20)))
	tooLarge.RemoteAddr = "192.0.2.1:1234"
	w := httptest.NewRecorder()
	app.server.Handler().ServeHTTP(w, tooLarge)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("declared oversized body status = %d, want 413", w.Code)
	}
	if body := decodeError(t, w); body.Error.Code != response.CodePayloadTooLarge {
		t.Fatalf("error code = %q", body.Error.Code)
	}

	// Streamed/unknown length body still goes through MaxBytesReader.
	streamed := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(strings.Repeat("a", 20)))
	streamed.ContentLength = -1
	streamed.RemoteAddr = "192.0.2.1:1234"
	w = httptest.NewRecorder()
	app.server.Handler().ServeHTTP(w, streamed)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("streamed oversized body status = %d, want 413", w.Code)
	}

	small := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader("hello"))
	small.RemoteAddr = "192.0.2.1:1234"
	w = httptest.NewRecorder()
	app.server.Handler().ServeHTTP(w, small)
	if w.Code != http.StatusOK {
		t.Fatalf("small body status = %d, want 200", w.Code)
	}
}

func TestTrustedProxiesClientIP(t *testing.T) {
	trusted := newTestApp(t, func(cfg *config.Config) {
		cfg.TrustedProxies = []string{"10.0.0.0/8"}
	})
	trusted.server.Engine().GET("/ip", func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})

	w := trusted.do(http.MethodGet, "/ip", func(r *http.Request) {
		r.RemoteAddr = "10.1.2.3:4567"
		r.Header.Set("X-Forwarded-For", "203.0.113.5")
	})
	if w.Body.String() != "203.0.113.5" {
		t.Fatalf("trusted proxy client IP = %q, want 203.0.113.5", w.Body.String())
	}

	w = trusted.do(http.MethodGet, "/ip", func(r *http.Request) {
		r.RemoteAddr = "10.1.2.3:4567"
		r.Header.Set("X-Forwarded-For", "203.0.113.5, 10.2.3.4")
	})
	if w.Body.String() != "203.0.113.5" {
		t.Fatalf("chained XFF client IP = %q, want 203.0.113.5", w.Body.String())
	}

	w = trusted.do(http.MethodGet, "/ip", func(r *http.Request) {
		r.RemoteAddr = "198.51.100.7:4567"
		r.Header.Set("X-Forwarded-For", "203.0.113.5")
	})
	if w.Body.String() != "198.51.100.7" {
		t.Fatalf("untrusted peer client IP = %q, want direct peer 198.51.100.7", w.Body.String())
	}

	direct := newTestApp(t, nil)
	direct.server.Engine().GET("/ip", func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})
	w = direct.do(http.MethodGet, "/ip", func(r *http.Request) {
		r.RemoteAddr = "10.1.2.3:4567"
		r.Header.Set("X-Forwarded-For", "203.0.113.5")
	})
	if w.Body.String() != "10.1.2.3" {
		t.Fatalf("empty trusted proxies should use direct peer, got %q", w.Body.String())
	}
}

func TestRequestTimeoutCancelsHandlerContext(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		cfg.HTTPWriteTimeout = 30 * time.Millisecond
	})
	app.server.Engine().GET("/slow", func(c *gin.Context) {
		<-c.Request.Context().Done()
		c.JSON(http.StatusGatewayTimeout, gin.H{"reason": c.Request.Context().Err().Error()})
	})

	started := time.Now()
	w := app.do(http.MethodGet, "/slow", nil)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("request timeout took too long: %v", elapsed)
	}
	if w.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", w.Code)
	}
}
