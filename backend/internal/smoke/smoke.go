// Package smoke implements the post-deploy smoke test runner behind
// cmd/smoke (plan.md T12.5, decision D93). It exercises the public catalog,
// admin reads, and a full mock-paid order flow against a running API.
package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	defaultBaseURL = "http://localhost:8080"
	maxResponseLen = 4 << 20
	redacted       = "[REDACTED]"
)

// Config carries the smoke runner settings and credentials. Passwords are
// only used for login requests and are redacted from all output.
type Config struct {
	BaseURL       string
	AdminEmail    string
	AdminPassword string
	SmokeEmail    string
	SmokePassword string
}

// ConfigFromEnv builds and validates a Config from environment variables.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	cfg := Config{
		BaseURL:       strings.TrimSpace(getenv("SMOKE_BASE_URL")),
		AdminEmail:    strings.TrimSpace(getenv("ADMIN_EMAIL")),
		AdminPassword: strings.TrimSpace(getenv("ADMIN_PASSWORD")),
		SmokeEmail:    strings.TrimSpace(getenv("SMOKE_EMAIL")),
		SmokePassword: strings.TrimSpace(getenv("SMOKE_PASSWORD")),
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks required smoke configuration.
func (c Config) Validate() error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return errors.New("SMOKE_BASE_URL is required")
	}
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("SMOKE_BASE_URL must be an absolute http(s) URL")
	}
	var missing []string
	if strings.TrimSpace(c.AdminEmail) == "" {
		missing = append(missing, "ADMIN_EMAIL")
	}
	if strings.TrimSpace(c.AdminPassword) == "" {
		missing = append(missing, "ADMIN_PASSWORD")
	}
	if strings.TrimSpace(c.SmokeEmail) == "" {
		missing = append(missing, "SMOKE_EMAIL")
	}
	if strings.TrimSpace(c.SmokePassword) == "" {
		missing = append(missing, "SMOKE_PASSWORD")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

type redactor struct {
	mu      sync.Mutex
	secrets []string
}

func (r *redactor) add(values ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, v := range values {
		if v == "" {
			continue
		}
		found := false
		for _, existing := range r.secrets {
			if existing == v {
				found = true
				break
			}
		}
		if !found {
			r.secrets = append(r.secrets, v)
		}
	}
	sort.SliceStable(r.secrets, func(i, j int) bool {
		return len(r.secrets[i]) > len(r.secrets[j])
	})
}

func (r *redactor) redact(s string) string {
	r.mu.Lock()
	secrets := append([]string(nil), r.secrets...)
	r.mu.Unlock()
	for _, secret := range secrets {
		s = strings.ReplaceAll(s, secret, redacted)
	}
	return s
}

// Runner executes smoke checks against a running API.
type Runner struct {
	baseURL  string
	cfg      Config
	client   *http.Client
	out      io.Writer
	redactor *redactor
	checks   int
}

// New builds a Runner. The client may be nil (a default 30s-timeout client is
// used); out may be nil (output is discarded).
func New(cfg Config, out io.Writer, client *http.Client) (*Runner, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if out == nil {
		out = io.Discard
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	r := &Runner{
		baseURL:  strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		cfg:      cfg,
		client:   client,
		out:      out,
		redactor: &redactor{},
	}
	r.redactor.add(
		strings.TrimSpace(cfg.AdminPassword),
		strings.TrimSpace(cfg.SmokePassword),
		strings.TrimSpace(cfg.AdminEmail),
		strings.TrimSpace(cfg.SmokeEmail),
	)
	return r, nil
}

func (r *Runner) printf(format string, args ...any) {
	msg := r.redactor.redact(fmt.Sprintf(format, args...))
	_, _ = io.WriteString(r.out, msg+"\n")
}

func (r *Runner) errorf(format string, args ...any) error {
	return errors.New(r.redactor.redact(fmt.Sprintf(format, args...)))
}

type apiEnvelope[T any] struct {
	Data T               `json:"data"`
	Meta json.RawMessage `json:"meta"`
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type loginData struct {
	AccessToken string `json:"accessToken"`
	User        struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Role  string `json:"role"`
	} `json:"user"`
}

type optionDTO struct {
	Slug string `json:"slug"`
}

type productSummary struct {
	ID             string `json:"id"`
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	CategoryType   string `json:"categoryType"`
	BasePricePaise int64  `json:"basePricePaise"`
	IsAvailable    bool   `json:"isAvailable"`
}

type productDetail struct {
	ID            string `json:"id"`
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	CategoryType  string `json:"categoryType"`
	Customization struct {
		Sizes  []optionDTO `json:"sizes"`
		Crusts []optionDTO `json:"crusts"`
	} `json:"customization"`
}

type quoteData struct {
	SubtotalPaise    int64  `json:"subtotalPaise"`
	DeliveryFeePaise int64  `json:"deliveryFeePaise"`
	TotalPaise       int64  `json:"totalPaise"`
	Currency         string `json:"currency"`
	Lines            []struct {
		IsAvailable bool `json:"isAvailable"`
	} `json:"lines"`
}

type orderDTO struct {
	ID            string `json:"id"`
	OrderNumber   string `json:"orderNumber"`
	Status        string `json:"status"`
	PaymentStatus string `json:"paymentStatus"`
	TotalPaise    int64  `json:"totalPaise"`
	Currency      string `json:"currency"`
}

type checkoutData struct {
	Order   orderDTO `json:"order"`
	Payment struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"payment"`
}

type intentData struct {
	PaymentID       string `json:"paymentId"`
	Provider        string `json:"provider"`
	ProviderOrderID string `json:"providerOrderId"`
	AmountPaise     int64  `json:"amountPaise"`
	Currency        string `json:"currency"`
}

type verifyData struct {
	Order   orderDTO `json:"order"`
	Payment struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"payment"`
}

type trackingData struct {
	OrderNumber string `json:"orderNumber"`
	Status      string `json:"status"`
}

type quoteItem struct {
	ProductID  string   `json:"productId"`
	Size       string   `json:"size,omitempty"`
	Crust      string   `json:"crust,omitempty"`
	ToppingIDs []string `json:"toppingIds,omitempty"`
	Quantity   int      `json:"quantity"`
}

// Run executes every smoke check in order and stops at the first failure.
func (r *Runner) Run(ctx context.Context) error {
	r.checks = 0

	// 1-2. Container probes.
	if err := r.checkProbe(ctx, "/healthz", "ok"); err != nil {
		return err
	}
	if err := r.checkReadyz(ctx); err != nil {
		return err
	}

	// 3. Public site config.
	var siteEnv apiEnvelope[struct {
		Currency   string `json:"currency"`
		Restaurant struct {
			Name string `json:"name"`
		} `json:"restaurant"`
		IsAcceptingOrders bool `json:"isAcceptingOrders"`
	}]
	if err := r.getJSON(ctx, "/api/v1/site/config", "", nil, &siteEnv, http.StatusOK); err != nil {
		return err
	}
	site := siteEnv.Data
	if site.Currency != "INR" || strings.TrimSpace(site.Restaurant.Name) == "" {
		return r.errorf("/api/v1/site/config returned unexpected site config (currency=%q, restaurant=%q)", site.Currency, site.Restaurant.Name)
	}
	if !site.IsAcceptingOrders {
		return r.errorf("/api/v1/site/config: restaurant is not accepting orders")
	}
	r.ok("GET /api/v1/site/config")
	r.checks++

	// 4. Public menu list and product detail.
	var products apiEnvelope[[]productSummary]
	if err := r.getJSON(ctx, "/api/v1/menu/products?availableOnly=true&limit=100", "", nil, &products, http.StatusOK); err != nil {
		return err
	}
	if len(products.Data) == 0 {
		return r.errorf("/api/v1/menu/products returned no products")
	}
	var product productSummary
	for _, p := range products.Data {
		if !p.IsAvailable {
			continue
		}
		if p.CategoryType == "pizza" {
			product = p
			break
		}
		if product.Slug == "" {
			product = p
		}
	}
	if product.Slug == "" {
		return r.errorf("/api/v1/menu/products returned no available products")
	}
	r.ok("GET /api/v1/menu/products (%d available products)", len(products.Data))
	r.checks++

	var detailEnv apiEnvelope[productDetail]
	if err := r.getJSON(ctx, "/api/v1/menu/products/"+url.PathEscape(product.Slug), "", nil, &detailEnv, http.StatusOK); err != nil {
		return err
	}
	detail := detailEnv.Data
	if detail.Slug != product.Slug {
		return r.errorf("/api/v1/menu/products/%s returned slug %q", product.Slug, detail.Slug)
	}
	item := quoteItem{ProductID: detail.Slug, Quantity: 1}
	if detail.CategoryType == "pizza" {
		if len(detail.Customization.Sizes) == 0 || len(detail.Customization.Crusts) == 0 {
			return r.errorf("/api/v1/menu/products/%s: pizza detail missing sizes/crusts", detail.Slug)
		}
		item.Size = detail.Customization.Sizes[0].Slug
		item.Crust = detail.Customization.Crusts[0].Slug
	}
	r.ok("GET /api/v1/menu/products/%s", detail.Slug)
	r.checks++

	// 5. Authoritative quote.
	var quoteEnv apiEnvelope[quoteData]
	quoteBody := map[string]any{"items": []quoteItem{item}}
	if err := r.getJSON(ctx, "/api/v1/pricing/quote", "", quoteBody, &quoteEnv, http.StatusOK); err != nil {
		return err
	}
	quote := quoteEnv.Data
	if quote.Currency != "INR" || quote.TotalPaise <= 0 || quote.SubtotalPaise <= 0 {
		return r.errorf("/api/v1/pricing/quote returned unexpected totals (currency=%q subtotal=%d total=%d)", quote.Currency, quote.SubtotalPaise, quote.TotalPaise)
	}
	if len(quote.Lines) == 0 || !quote.Lines[0].IsAvailable {
		return r.errorf("/api/v1/pricing/quote returned an unavailable line for %s", detail.Slug)
	}
	r.ok("POST /api/v1/pricing/quote (total=%d paise)", quote.TotalPaise)
	r.checks++

	// 6. Admin login, dashboard and orders read.
	adminToken, err := r.login(ctx, r.cfg.AdminEmail, r.cfg.AdminPassword)
	if err != nil {
		return r.errorf("admin login failed: %v", err)
	}
	r.ok("POST /api/v1/auth/login (admin)")
	r.checks++

	if err := r.getJSON(ctx, "/api/v1/admin/dashboard/stats?range=today", adminToken, nil, new(json.RawMessage), http.StatusOK); err != nil {
		return r.errorf("admin dashboard: %v", err)
	}
	r.ok("GET /api/v1/admin/dashboard/stats")
	r.checks++

	var adminOrders apiEnvelope[[]json.RawMessage]
	if err := r.getJSON(ctx, "/api/v1/admin/orders?page=1&limit=1", adminToken, nil, &adminOrders, http.StatusOK); err != nil {
		return r.errorf("admin orders: %v", err)
	}
	r.ok("GET /api/v1/admin/orders")
	r.checks++

	// 7. Smoke customer login and cart preparation.
	customerToken, err := r.login(ctx, r.cfg.SmokeEmail, r.cfg.SmokePassword)
	if err != nil {
		return r.errorf("smoke customer login failed (ensure SMOKE_EMAIL/SMOKE_PASSWORD were seeded): %v", err)
	}
	r.ok("POST /api/v1/auth/login (smoke customer)")
	r.checks++

	// Clear any leftover cart lines from earlier runs, then add one item.
	if err := r.do(ctx, http.MethodDelete, "/api/v1/cart", customerToken, nil, nil, http.StatusNoContent, nil); err != nil {
		return r.errorf("clear cart: %v", err)
	}
	r.ok("DELETE /api/v1/cart")
	r.checks++

	addBody := map[string]any{
		"productId": item.ProductID,
		"quantity":  1,
	}
	if item.Size != "" {
		addBody["size"] = item.Size
	}
	if item.Crust != "" {
		addBody["crust"] = item.Crust
	}
	if err := r.do(ctx, http.MethodPost, "/api/v1/cart/items", customerToken, addBody, nil, http.StatusOK, nil); err != nil {
		return r.errorf("add cart item: %v", err)
	}
	r.ok("POST /api/v1/cart/items")
	r.checks++

	// 8. Checkout with a Delhi inline address (idempotent per-run key).
	checkoutBody := map[string]any{
		"items": []quoteItem{item},
		"deliveryAddress": map[string]any{
			"recipientName": "Smoke Test Customer",
			"phone":         "+919876543210",
			"line1":         "42 Connaught Place",
			"line2":         "Smoke test order",
			"city":          "New Delhi",
			"state":         "Delhi",
			"postalCode":    "110001",
		},
		"paymentMethod": "online",
	}
	var checkout apiEnvelope[checkoutData]
	if err := r.do(ctx, http.MethodPost, "/api/v1/orders", customerToken, checkoutBody, map[string]string{
		"Idempotency-Key": uuid.NewString(),
	}, http.StatusCreated, &checkout); err != nil {
		return r.errorf("checkout: %v", err)
	}
	orderID := checkout.Data.Order.ID
	if orderID == "" || checkout.Data.Order.OrderNumber == "" {
		return r.errorf("checkout returned an incomplete order (id=%q number=%q)", orderID, checkout.Data.Order.OrderNumber)
	}
	if checkout.Data.Order.Status != "pending_payment" {
		return r.errorf("checkout order status = %q, want pending_payment", checkout.Data.Order.Status)
	}
	r.ok("POST /api/v1/orders (%s)", checkout.Data.Order.OrderNumber)
	r.checks++

	// 9. Mock payment intent.
	var intent apiEnvelope[intentData]
	if err := r.do(ctx, http.MethodPost, "/api/v1/orders/"+url.PathEscape(orderID)+"/payments", customerToken, map[string]any{
		"provider": "mock",
	}, map[string]string{"Idempotency-Key": uuid.NewString()}, http.StatusCreated, &intent); err != nil {
		return r.errorf("create payment intent: %v", err)
	}
	if intent.Data.ProviderOrderID == "" || intent.Data.PaymentID == "" {
		return r.errorf("payment intent missing providerOrderId/paymentId")
	}
	r.ok("POST /api/v1/orders/{id}/payments")
	r.checks++

	// 10. Verify payment -> order placed.
	var verify apiEnvelope[verifyData]
	if err := r.do(ctx, http.MethodPost, "/api/v1/orders/"+url.PathEscape(orderID)+"/payments/verify", customerToken, map[string]any{
		"providerOrderId":   intent.Data.ProviderOrderID,
		"providerPaymentId": "mock_pay_" + uuid.NewString(),
		"signature":         "mock",
	}, nil, http.StatusOK, &verify); err != nil {
		return r.errorf("verify payment: %v", err)
	}
	if verify.Data.Order.Status != "placed" || verify.Data.Order.PaymentStatus != "paid" {
		return r.errorf("verify payment returned order status=%q paymentStatus=%q, want placed/paid", verify.Data.Order.Status, verify.Data.Order.PaymentStatus)
	}
	r.ok("POST /api/v1/orders/{id}/payments/verify")
	r.checks++

	// 11. Tracking and detail confirm placement.
	var tracking apiEnvelope[trackingData]
	if err := r.getJSON(ctx, "/api/v1/orders/"+url.PathEscape(orderID)+"/tracking", customerToken, nil, &tracking, http.StatusOK); err != nil {
		return r.errorf("order tracking: %v", err)
	}
	if tracking.Data.Status != "placed" || tracking.Data.OrderNumber != checkout.Data.Order.OrderNumber {
		return r.errorf("tracking returned orderNumber=%q status=%q, want %q/placed", tracking.Data.OrderNumber, tracking.Data.Status, checkout.Data.Order.OrderNumber)
	}
	r.ok("GET /api/v1/orders/{id}/tracking (placed)")
	r.checks++

	var detailOrder apiEnvelope[orderDTO]
	if err := r.getJSON(ctx, "/api/v1/orders/"+url.PathEscape(orderID), customerToken, nil, &detailOrder, http.StatusOK); err != nil {
		return r.errorf("order detail: %v", err)
	}
	if detailOrder.Data.Status != "placed" || detailOrder.Data.OrderNumber != checkout.Data.Order.OrderNumber {
		return r.errorf("order detail returned orderNumber=%q status=%q, want %q/placed", detailOrder.Data.OrderNumber, detailOrder.Data.Status, checkout.Data.Order.OrderNumber)
	}
	r.ok("GET /api/v1/orders/{id} (placed)")
	r.checks++

	r.printf("Smoke test passed (%d checks).", r.checks)
	return nil
}

func (r *Runner) ok(format string, args ...any) {
	r.printf("[ok] "+format, args...)
}

func (r *Runner) checkProbe(ctx context.Context, path, wantStatus string) error {
	var body struct {
		Status string `json:"status"`
	}
	if err := r.getJSON(ctx, path, "", nil, &body, http.StatusOK); err != nil {
		return err
	}
	if body.Status != wantStatus {
		return r.errorf("%s status = %q, want %q", path, body.Status, wantStatus)
	}
	r.ok("GET %s", path)
	r.checks++
	return nil
}

func (r *Runner) checkReadyz(ctx context.Context) error {
	var body struct {
		Status string `json:"status"`
		DB     string `json:"db"`
	}
	if err := r.getJSON(ctx, "/readyz", "", nil, &body, http.StatusOK); err != nil {
		return err
	}
	if body.Status != "ready" || body.DB != "up" {
		return r.errorf("/readyz returned status=%q db=%q, want ready/up", body.Status, body.DB)
	}
	r.ok("GET /readyz")
	r.checks++
	return nil
}

func (r *Runner) login(ctx context.Context, email, password string) (string, error) {
	var resp apiEnvelope[loginData]
	if err := r.do(ctx, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"email":      email,
		"password":   password,
		"rememberMe": false,
	}, nil, http.StatusOK, &resp); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.Data.AccessToken) == "" {
		return "", errors.New("login response missing accessToken")
	}
	r.redactor.add(resp.Data.AccessToken)
	return resp.Data.AccessToken, nil
}

func (r *Runner) getJSON(ctx context.Context, path, token string, payload any, out any, wantStatus int) error {
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPost
	}
	return r.do(ctx, method, path, token, payload, nil, wantStatus, out)
}

func (r *Runner) do(ctx context.Context, method, path, token string, payload any, headers map[string]string, wantStatus int, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return r.errorf("encode %s %s body: %v", method, path, err)
		}
		bodyReader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.baseURL+path, bodyReader)
	if err != nil {
		return r.errorf("build %s %s request: %v", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return r.errorf("%s %s: request failed: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseLen))
	if err != nil {
		return r.errorf("%s %s: read response: %v", method, path, err)
	}
	if resp.StatusCode != wantStatus {
		return r.errorf("%s %s: status %d, want %d%s", method, path, resp.StatusCode, wantStatus, r.describeErrorBody(raw))
	}
	if out == nil {
		return nil
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return r.errorf("%s %s: expected JSON response body", method, path)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return r.errorf("%s %s: decode response JSON: %v", method, path, err)
	}
	return nil
}

func (r *Runner) describeErrorBody(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	var env errorEnvelope
	if err := json.Unmarshal(trimmed, &env); err == nil && env.Error.Code != "" {
		return r.redactor.redact(fmt.Sprintf(" (%s: %s)", env.Error.Code, env.Error.Message))
	}
	if len(trimmed) > 300 {
		trimmed = trimmed[:300]
	}
	return " (body: " + r.redactor.redact(string(trimmed)) + ")"
}
