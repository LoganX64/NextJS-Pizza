package smoke

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeAPI struct {
	t   *testing.T
	srv *httptest.Server

	mu           sync.Mutex
	requests     []recordedRequest
	tokens       map[string]string // token -> role
	nextToken    int
	tamper       func(method, path string, w http.ResponseWriter, r *http.Request) bool
	failLogin    bool
	failReady    bool
	failHealth   bool
	failProducts bool
	failVerify   bool
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Auth   string
	Body   map[string]any
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{
		t:      t,
		tokens: map[string]string{},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAPI) requestsSnapshot() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedRequest(nil), f.requests...)
}

func (f *fakeAPI) issueToken(role string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextToken++
	token := "tok-" + role + "-" + string(rune('a'+f.nextToken))
	f.tokens[token] = role
	return token
}

func (f *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if f.tamper != nil && f.tamper(r.Method, r.URL.Path, w, r) {
		return
	}
	var body map[string]any
	if r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				f.t.Errorf("smoke sent invalid JSON to %s %s: %v (%q)", r.Method, r.URL.Path, err, string(raw))
			}
		}
	}
	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{
		Method: r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.RawQuery,
		Auth:   r.Header.Get("Authorization"),
		Body:   body,
	})
	f.mu.Unlock()

	auth := r.Header.Get("Authorization")
	role := ""
	if strings.HasPrefix(auth, "Bearer ") {
		f.mu.Lock()
		role = f.tokens[strings.TrimPrefix(auth, "Bearer ")]
		f.mu.Unlock()
	}
	requireRole := func(want string) bool {
		if role != want {
			f.t.Errorf("%s %s called with role %q, want %q", r.Method, r.URL.Path, role, want)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": map[string]any{"code": "UNAUTHENTICATED", "message": "missing or invalid authorization header"},
			})
			return false
		}
		return true
	}

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/healthz":
		if f.failHealth {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})

	case r.Method == http.MethodGet && r.URL.Path == "/readyz":
		if f.failReady {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready", "db": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ready", "db": "up", "migrations": "up_to_date"})

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/site/config":
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"currency":          "INR",
			"isAcceptingOrders": true,
			"restaurant":        map[string]any{"name": "Pizzaiolo"},
		}})

	// Product detail and quote are wrapped in the standard data envelope.

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/menu/products":
		if f.failProducts {
			writeJSON(w, http.StatusOK, map[string]any{"data": []any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": []any{
			map[string]any{
				"id": "prod-margherita", "slug": "margherita", "name": "Margherita",
				"categoryType": "pizza", "basePricePaise": 29900, "isAvailable": true,
			},
			map[string]any{
				"id": "prod-pepsi", "slug": "pepsi", "name": "Pepsi",
				"categoryType": "beverage", "basePricePaise": 6000, "isAvailable": true,
			},
		}})

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/menu/products/margherita":
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"id": "prod-margherita", "slug": "margherita", "name": "Margherita",
			"categoryType": "pizza",
			"customization": map[string]any{
				"sizes":  []any{map[string]any{"slug": "regular"}},
				"crusts": []any{map[string]any{"slug": "hand-tossed"}},
			},
		}})

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/pricing/quote":
		items, _ := body["items"].([]any)
		if len(items) == 0 {
			f.t.Errorf("quote request missing items")
		} else {
			item, _ := items[0].(map[string]any)
			if item["productId"] != "margherita" || item["size"] != "regular" || item["crust"] != "hand-tossed" {
				f.t.Errorf("quote item = %#v", item)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"subtotalPaise": 29900, "deliveryFeePaise": 0, "totalPaise": 29900, "currency": "INR",
			"items": []any{map[string]any{"isAvailable": true}},
		}})

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/login":
		if f.failLogin {
			// Echo credentials in the message to prove the runner redacts them.
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{
				"code":    "INVALID_CREDENTIALS",
				"message": "bad credentials for " + asString(body["email"]) + " / " + asString(body["password"]),
			}})
			return
		}
		email := asString(body["email"])
		switch email {
		case "admin@pizzaiolo.local":
			token := f.issueToken("admin")
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
				"user":        map[string]any{"id": "admin-1", "email": email, "role": "admin"},
				"accessToken": token, "tokenType": "Bearer", "expiresIn": 900,
			}})
		case "smoke@pizzaiolo.local":
			token := f.issueToken("smoke")
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
				"user":        map[string]any{"id": "user-smoke", "email": email, "role": "customer"},
				"accessToken": token, "tokenType": "Bearer", "expiresIn": 900,
			}})
		default:
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{
				"code": "INVALID_CREDENTIALS", "message": "invalid email or password",
			}})
		}

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/dashboard/stats":
		if requireRole("admin") {
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"range": "today"}})
		}

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/orders":
		if requireRole("admin") {
			writeJSON(w, http.StatusOK, map[string]any{"data": []any{}, "meta": map[string]any{"page": 1, "limit": 1, "total": 0, "totalPages": 0}})
		}

	case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/cart":
		if requireRole("smoke") {
			w.WriteHeader(http.StatusNoContent)
		}

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/cart/items":
		if requireRole("smoke") {
			if asString(body["productId"]) != "margherita" || asString(body["size"]) != "regular" || asString(body["crust"]) != "hand-tossed" || body["quantity"] != float64(1) {
				f.t.Errorf("cart add body = %#v", body)
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"items": []any{}}})
		}

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orders":
		if !requireRole("smoke") {
			return
		}
		if asString(r.Header.Get("Idempotency-Key")) == "" {
			f.t.Errorf("checkout missing Idempotency-Key")
		}
		addr, _ := body["deliveryAddress"].(map[string]any)
		if asString(addr["city"]) != "New Delhi" || asString(addr["state"]) != "Delhi" || asString(addr["postalCode"]) != "110001" {
			f.t.Errorf("checkout address = %#v", addr)
		}
		if asString(body["paymentMethod"]) != "online" {
			f.t.Errorf("checkout paymentMethod = %v", body["paymentMethod"])
		}
		if _, ok := body["items"].([]any); !ok {
			f.t.Errorf("checkout items missing: %#v", body)
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{
			"order": map[string]any{
				"id": "order-1", "orderNumber": "PZ-20261222-0001", "status": "pending_payment",
				"paymentStatus": "pending", "totalPaise": 29900, "currency": "INR",
			},
			"payment": map[string]any{"id": "pay-1", "status": "pending"},
		}})

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orders/order-1/payments":
		if !requireRole("smoke") {
			return
		}
		if asString(r.Header.Get("Idempotency-Key")) == "" {
			f.t.Errorf("payment intent missing Idempotency-Key")
		}
		if asString(body["provider"]) != "mock" {
			f.t.Errorf("payment intent provider = %v", body["provider"])
		}
		writeJSON(w, http.StatusCreated, map[string]any{"data": map[string]any{
			"paymentId": "pay-1", "provider": "mock", "providerOrderId": "mock_order_1",
			"amountPaise": 29900, "currency": "INR", "publicKeyId": "mock_public_key",
		}})

	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orders/order-1/payments/verify":
		if !requireRole("smoke") {
			return
		}
		if asString(body["providerOrderId"]) != "mock_order_1" {
			f.t.Errorf("verify providerOrderId = %v", body["providerOrderId"])
		}
		if asString(body["providerPaymentId"]) == "" || asString(body["signature"]) == "" {
			f.t.Errorf("verify body = %#v", body)
		}
		status, payStatus := "placed", "paid"
		if f.failVerify {
			status, payStatus = "pending_payment", "pending"
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
			"order": map[string]any{
				"id": "order-1", "orderNumber": "PZ-20261222-0001", "status": status,
				"paymentStatus": payStatus, "totalPaise": 29900, "currency": "INR",
			},
			"payment": map[string]any{"id": "pay-1", "status": payStatus},
		}})

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/orders/order-1/tracking":
		if requireRole("smoke") {
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
				"orderNumber": "PZ-20261222-0001", "status": "placed",
			}})
		}

	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/orders/order-1":
		if requireRole("smoke") {
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
				"id": "order-1", "orderNumber": "PZ-20261222-0001", "status": "placed",
				"paymentStatus": "paid", "totalPaise": 29900, "currency": "INR",
			}})
		}

	default:
		f.t.Errorf("unexpected smoke request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "NOT_FOUND", "message": "route not found"}})
	}
}

func TestConfigFromEnv(t *testing.T) {
	base := map[string]string{
		"SMOKE_BASE_URL": " https://api.example.test ",
		"ADMIN_EMAIL":    " admin@pizzaiolo.local ",
		"ADMIN_PASSWORD": "admin-secret",
		"SMOKE_EMAIL":    " smoke@pizzaiolo.local ",
		"SMOKE_PASSWORD": "smoke-secret",
	}
	cfg, err := ConfigFromEnv(func(k string) string { return base[k] })
	if err != nil {
		t.Fatalf("ConfigFromEnv: %v", err)
	}
	if cfg.BaseURL != "https://api.example.test" || cfg.AdminEmail != "admin@pizzaiolo.local" || cfg.SmokeEmail != "smoke@pizzaiolo.local" {
		t.Errorf("config not trimmed: %+v", cfg)
	}

	defaults := map[string]string{
		"ADMIN_EMAIL": "admin@pizzaiolo.local", "ADMIN_PASSWORD": "x",
		"SMOKE_EMAIL": "smoke@pizzaiolo.local", "SMOKE_PASSWORD": "y",
	}
	cfg, err = ConfigFromEnv(func(k string) string { return defaults[k] })
	if err != nil {
		t.Fatalf("ConfigFromEnv defaults: %v", err)
	}
	if cfg.BaseURL != "http://localhost:8080" {
		t.Errorf("default BaseURL = %q", cfg.BaseURL)
	}

	cfg = Config{
		BaseURL: "ftp://bad", AdminEmail: "a", AdminPassword: "b", SmokeEmail: "c", SmokePassword: "d",
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "absolute http(s) URL") {
		t.Errorf("invalid scheme error = %v", err)
	}
	cfg = Config{BaseURL: "http://localhost:8080"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "ADMIN_EMAIL, ADMIN_PASSWORD, SMOKE_EMAIL, SMOKE_PASSWORD") {
		t.Errorf("missing env error = %v", err)
	}
}

func TestRunnerSuccessAndRedaction(t *testing.T) {
	api := newFakeAPI(t)
	cfg := Config{
		BaseURL:       api.srv.URL,
		AdminEmail:    "admin@pizzaiolo.local",
		AdminPassword: "Admin-Super-Secret-1",
		SmokeEmail:    "smoke@pizzaiolo.local",
		SmokePassword: "Smoke-Super-Secret-1",
	}
	var out strings.Builder
	runner, err := New(cfg, &out, &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := runner.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v\noutput:\n%s", err, out.String())
	}
	output := out.String()
	if !strings.Contains(output, "Smoke test passed (17 checks).") {
		t.Errorf("output missing pass summary:\n%s", output)
	}

	// Every secret, token and email must be redacted from output.
	for _, secret := range []string{
		cfg.AdminEmail, cfg.AdminPassword, cfg.SmokeEmail, cfg.SmokePassword,
		"tok-admin-", "tok-smoke-",
	} {
		if strings.Contains(output, secret) {
			t.Errorf("smoke output leaked %q:\n%s", secret, output)
		}
	}

	reqs := api.requestsSnapshot()
	if len(reqs) != 17 {
		t.Fatalf("request count = %d, want 17", len(reqs))
	}
	// Walk the expected order of calls and check key request details.
	wantSequence := []struct{ method, path, authRole string }{
		{"GET", "/healthz", ""},
		{"GET", "/readyz", ""},
		{"GET", "/api/v1/site/config", ""},
		{"GET", "/api/v1/menu/products", ""},
		{"GET", "/api/v1/menu/products/margherita", ""},
		{"POST", "/api/v1/pricing/quote", ""},
		{"POST", "/api/v1/auth/login", ""},
		{"GET", "/api/v1/admin/dashboard/stats", "admin"},
		{"GET", "/api/v1/admin/orders", "admin"},
		{"POST", "/api/v1/auth/login", ""},
		{"DELETE", "/api/v1/cart", "smoke"},
		{"POST", "/api/v1/cart/items", "smoke"},
		{"POST", "/api/v1/orders", "smoke"},
		{"POST", "/api/v1/orders/order-1/payments", "smoke"},
		{"POST", "/api/v1/orders/order-1/payments/verify", "smoke"},
		{"GET", "/api/v1/orders/order-1/tracking", "smoke"},
		{"GET", "/api/v1/orders/order-1", "smoke"},
	}
	for i, want := range wantSequence {
		got := reqs[i]
		if got.Method != want.method || got.Path != want.path {
			t.Errorf("request[%d] = %s %s, want %s %s", i, got.Method, got.Path, want.method, want.path)
		}
		if want.authRole == "" {
			if got.Auth != "" {
				t.Errorf("request[%d] %s %s sent unexpected Authorization header", i, got.Method, got.Path)
			}
		} else if !strings.HasPrefix(got.Auth, "Bearer tok-"+want.authRole+"-") {
			t.Errorf("request[%d] %s %s auth = %q, want %s token", i, got.Method, got.Path, got.Auth, want.authRole)
		}
		if got.Path == "/api/v1/menu/products" && got.Query != "availableOnly=true&limit=100" {
			t.Errorf("products query = %q", got.Query)
		}
		if got.Path == "/api/v1/admin/dashboard/stats" && got.Query != "range=today" {
			t.Errorf("dashboard query = %q", got.Query)
		}
		if got.Path == "/api/v1/admin/orders" && got.Query != "page=1&limit=1" {
			t.Errorf("admin orders query = %q", got.Query)
		}
	}
}

func TestRunnerFailuresAndSecretRedaction(t *testing.T) {
	cfg := Config{
		BaseURL:       "http://placeholder",
		AdminEmail:    "admin@pizzaiolo.local",
		AdminPassword: "Admin-Super-Secret-1",
		SmokeEmail:    "smoke@pizzaiolo.local",
		SmokePassword: "Smoke-Super-Secret-1",
	}
	tests := []struct {
		name    string
		prepare func(*fakeAPI)
		wantErr string
		leak    string
	}{
		{
			name:    "healthz failure",
			prepare: func(f *fakeAPI) { f.failHealth = true },
			wantErr: "GET /healthz: status 503, want 200",
		},
		{
			name:    "readyz failure",
			prepare: func(f *fakeAPI) { f.failReady = true },
			wantErr: "GET /readyz: status 503, want 200",
		},
		{
			name:    "no products",
			prepare: func(f *fakeAPI) { f.failProducts = true },
			wantErr: "returned no products",
		},
		{
			name:    "login failure redacts credentials",
			prepare: func(f *fakeAPI) { f.failLogin = true },
			wantErr: "admin login failed",
			leak:    "Admin-Super-Secret-1",
		},
		{
			name:    "verify does not place order",
			prepare: func(f *fakeAPI) { f.failVerify = true },
			wantErr: "status=\"pending_payment\" paymentStatus=\"pending\", want placed/paid",
		},
		{
			name: "token leaked in error response is redacted",
			prepare: func(f *fakeAPI) {
				f.tamper = func(method, path string, w http.ResponseWriter, r *http.Request) bool {
					if method == http.MethodGet && path == "/api/v1/admin/dashboard/stats" {
						// Echo the auth token (and therefore the email/password from login body).
						writeJSON(w, http.StatusInternalServerError, map[string]any{"error": map[string]any{
							"code": "INTERNAL_ERROR", "message": "failed for " + r.Header.Get("Authorization") + " smoke@pizzaiolo.local",
						}})
						return true
					}
					return false
				}
			},
			wantErr: "admin dashboard",
			leak:    "smoke@pizzaiolo.local",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := newFakeAPI(t)
			tc.prepare(api)
			local := cfg
			local.BaseURL = api.srv.URL
			var out strings.Builder
			runner, err := New(local, &out, &http.Client{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			err = runner.Run(context.Background())
			if err == nil {
				t.Fatalf("Run succeeded, want error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want containing %q", err.Error(), tc.wantErr)
			}
			if tc.leak != "" && strings.Contains(err.Error(), tc.leak) {
				t.Errorf("error leaked %q: %q", tc.leak, err.Error())
			}
			for _, secret := range []string{local.AdminPassword, local.SmokePassword, local.AdminEmail, local.SmokeEmail} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error leaked secret %q: %q", secret, err.Error())
				}
			}
			if strings.Contains(err.Error(), "Bearer tok-") || strings.Contains(err.Error(), "tok-admin-") || strings.Contains(err.Error(), "tok-smoke-") {
				t.Errorf("error leaked bearer token: %q", err.Error())
			}
		})
	}
}

func TestRunnerNetworkFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	base := srv.URL
	srv.Close()

	cfg := Config{
		BaseURL:    base,
		AdminEmail: "admin@pizzaiolo.local", AdminPassword: "Admin-Password-Net-1",
		SmokeEmail: "smoke@pizzaiolo.local", SmokePassword: "Smoke-Password-Net-1",
	}
	var out strings.Builder
	runner, err := New(cfg, &out, &http.Client{Timeout: 2 * time.Second})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	err = runner.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Fatalf("network error = %v", err)
	}
	for _, secret := range []string{"Admin-Password-Net-1", "Smoke-Password-Net-1", "admin@pizzaiolo.local", "smoke@pizzaiolo.local"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("network error leaked secret %q: %v", secret, err)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
