package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestGeneralAPIRateLimitPerIP(t *testing.T) {
	app := newM6AppWithConfig(t, func(cfg *config.Config) {
		cfg.RateLimitEnabled = true
		cfg.RateLimitRPM = 3
	})

	doIP := func(path, remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remoteAddr
		w := httptest.NewRecorder()
		app.server.Handler().ServeHTTP(w, req)
		return w
	}

	for i := 0; i < 3; i++ {
		w := doIP("/api/v1/site/config", "198.51.100.10:1234")
		if w.Code != http.StatusOK {
			t.Fatalf("request #%d status = %d, want 200 (body=%q)", i+1, w.Code, w.Body.String())
		}
	}

	// 4th request from same IP on another /api/v1 route is rejected with 429.
	w := doIP("/api/v1/menu/categories", "198.51.100.10:5678")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request status = %d, want 429 (body=%q)", w.Code, w.Body.String())
	}
	var env response.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode 429 body: %v", err)
	}
	if env.Error.Code != response.CodeRateLimited {
		t.Errorf("429 code = %q, want %q", env.Error.Code, response.CodeRateLimited)
	}
	if retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || retryAfter < 1 {
		t.Errorf("Retry-After = %q, want integer >= 1", w.Header().Get("Retry-After"))
	}

	// Infrastructure probes are exempt from the general API rate limit.
	if probe := doIP("/healthz", "198.51.100.10:9999"); probe.Code != http.StatusOK {
		t.Errorf("/healthz status = %d, want 200 even when API IP limit exhausted", probe.Code)
	}
	if probe := doIP("/readyz", "198.51.100.10:9999"); probe.Code != http.StatusOK {
		t.Errorf("/readyz status = %d, want 200 even when API IP limit exhausted", probe.Code)
	}

	// A different client IP has an independent bucket.
	other := doIP("/api/v1/site/config", "198.51.100.11:1234")
	if other.Code != http.StatusOK {
		t.Fatalf("other IP status = %d, want 200", other.Code)
	}
	if got := other.Header().Get("X-RateLimit-Limit"); got != "3" {
		t.Errorf("other IP X-RateLimit-Limit = %q, want 3", got)
	}
	if got := other.Header().Get("X-RateLimit-Remaining"); got != "2" {
		t.Errorf("other IP X-RateLimit-Remaining = %q, want 2", got)
	}
}
