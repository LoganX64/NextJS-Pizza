package httpserver_test

import (
	"crypto/tls"
	"net/http"
	"strings"
	"testing"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestMetricsDisabledByDefault(t *testing.T) {
	app := newTestApp(t, nil)
	w := app.do(http.MethodGet, "/metrics", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("/metrics disabled status = %d, want 404", w.Code)
	}
	if body := decodeError(t, w); body.Error.Code != response.CodeNotFound {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestMetricsEnabledPrometheusTextAndCounter(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		cfg.MetricsEnabled = true
	})
	if w := app.do(http.MethodGet, "/healthz", nil); w.Code != http.StatusOK {
		t.Fatalf("/healthz status = %d", w.Code)
	}
	w := app.do(http.MethodGet, "/metrics", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; frame-ancestors 'none'" {
		t.Errorf("CSP = %q", got)
	}
	body := w.Body.String()
	for _, want := range []string{
		"# HELP pizzaiolo_http_requests_total",
		"# TYPE pizzaiolo_http_requests_total counter",
		`pizzaiolo_http_requests_total{method="GET",route="/healthz",status="200"} 1`,
		"pizzaiolo_http_requests_in_flight 1",
		"pizzaiolo_process_start_time_seconds",
		"pizzaiolo_go_goroutines",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "pprof") {
		t.Errorf("/metrics body must not expose pprof: %s", body)
	}

	// Another request increments the counter.
	app.do(http.MethodGet, "/healthz", nil)
	w = app.do(http.MethodGet, "/metrics", nil)
	if !strings.Contains(w.Body.String(), `pizzaiolo_http_requests_total{method="GET",route="/healthz",status="200"} 2`) {
		t.Errorf("counter did not increment:\n%s", w.Body.String())
	}

	// No profiling endpoints are mounted even when metrics are enabled.
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/goroutine", "/debug/pprof/cmdline"} {
		if w := app.do(http.MethodGet, path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, w.Code)
		}
	}
}

func TestMetricsTokenAuth(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		cfg.MetricsEnabled = true
		cfg.MetricsToken = "super-secret-metrics-token"
	})

	for name, setup := range map[string]func(*http.Request){
		"missing":      func(*http.Request) {},
		"wrong token":  func(r *http.Request) { r.Header.Set("Authorization", "Bearer wrong-token") },
		"wrong scheme": func(r *http.Request) { r.Header.Set("Authorization", "Basic super-secret-metrics-token") },
		"empty bearer": func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") },
	} {
		w := app.do(http.MethodGet, "/metrics", setup)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want 401", name, w.Code)
		}
		if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, "Bearer") {
			t.Errorf("%s WWW-Authenticate = %q", name, got)
		}
		if body := decodeError(t, w); body.Error.Code != response.CodeUnauthenticated {
			t.Errorf("%s error code = %q", name, body.Error.Code)
		}
		if strings.Contains(w.Body.String(), "super-secret") {
			t.Errorf("%s response leaked token", name)
		}
	}

	w := app.do(http.MethodGet, "/metrics", func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer super-secret-metrics-token")
	})
	if w.Code != http.StatusOK {
		t.Fatalf("authorized /metrics status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "pizzaiolo_http_requests_total") {
		t.Errorf("authorized /metrics body unexpected: %s", w.Body.String())
	}
}

func TestProductionDocsAndMetricsSecurityHeaders(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config) {
		cfg.AppEnv = config.EnvProduction
		cfg.MetricsEnabled = true
	})
	w := app.do(http.MethodGet, "/metrics", func(r *http.Request) {
		r.TLS = &tls.ConnectionState{}
	})
	if w.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Strict-Transport-Security"), "max-age=") {
		t.Errorf("production HTTPS response missing HSTS: %q", w.Header().Get("Strict-Transport-Security"))
	}
}
