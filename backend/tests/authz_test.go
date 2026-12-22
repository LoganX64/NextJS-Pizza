package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/docs"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// T12.2 authorization matrix. Protected operations are derived from the
// embedded OpenAPI contract, checked against the live Gin route table, and then
// exercised route-by-route. Any new protected operation that is not added to
// the matrix fails the test.

type m12OpenAPIOperation struct {
	OperationID string                `yaml:"operationId"`
	Security    []map[string][]string `yaml:"security"`
	Tags        []string              `yaml:"tags"`
}

type m12OpenAPISpec struct {
	Paths      map[string]map[string]m12OpenAPIOperation `yaml:"paths"`
	Components struct {
		Schemas map[string]any `yaml:"schemas"`
	} `yaml:"components"`
}

type m12ProtectedOp struct {
	Method   string
	Template string
}

type m12MatrixCase struct {
	// Body and Headers are sent with the concrete authenticated request.
	Body    any
	Headers map[string]string
	// WantStatus is the expected status for the unrelated authenticated
	// customer (other-user matrix leg). Admin routes use 403 instead.
	WantStatus int
	// Resource marks routes that take an owner-scoped resource id. For these
	// the other-user leg must return 404 rather than the owner's data.
	Resource bool
}

const m12OrderPlaceholder = "{idOrNumber}"

var m12Placeholders = []m12ProtectedOp{
	{Method: http.MethodPost, Template: "/api/v1/cart"},
	{Method: http.MethodPatch, Template: "/api/v1/cart"},
	{Method: http.MethodGet, Template: "/api/v1/cart/items"},
}

var m12GinParamRE = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func normalizeGinRoutePath(path string) string {
	return m12GinParamRE.ReplaceAllString(path, `{$1}`)
}

func parseM12Spec(t *testing.T) (m12OpenAPISpec, []m12ProtectedOp, []m12ProtectedOp) {
	t.Helper()
	var spec m12OpenAPISpec
	if err := yaml.Unmarshal(docs.OpenAPISpec, &spec); err != nil {
		t.Fatalf("parse embedded openapi.yaml: %v", err)
	}
	var all, protected []m12ProtectedOp
	for path, item := range spec.Paths {
		for method, op := range item {
			switch method {
			case "get", "post", "put", "patch", "delete":
			default:
				continue
			}
			entry := m12ProtectedOp{Method: strings.ToUpper(method), Template: path}
			all = append(all, entry)
			if opHasBearer(op.Security) {
				protected = append(protected, entry)
			}
		}
	}
	return spec, all, protected
}

func opHasBearer(security []map[string][]string) bool {
	for _, requirement := range security {
		if _, ok := requirement["bearerAuth"]; ok {
			return true
		}
	}
	return false
}

func isAdminPath(template string) bool {
	return strings.HasPrefix(template, "/api/v1/admin/")
}

func m12MatrixCases() map[m12MatrixCaseKey]m12MatrixCase {
	body := func(v any) any { return v }
	cases := map[m12MatrixCaseKey]m12MatrixCase{}
	add := func(method, template string, c m12MatrixCase) {
		key := m12MatrixCaseKey{Method: method, Template: template}
		if _, dup := cases[key]; dup {
			panic("duplicate m12 matrix case: " + method + " " + template)
		}
		cases[key] = c
	}
	// --- Auth -------------------------------------------------------------
	add(http.MethodPost, "/api/v1/auth/logout", m12MatrixCase{WantStatus: http.StatusNoContent})
	add(http.MethodGet, "/api/v1/auth/me", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodPost, "/api/v1/auth/change-password", m12MatrixCase{
		Body:       body(map[string]any{"currentPassword": "", "newPassword": ""}),
		WantStatus: http.StatusBadRequest,
	})
	add(http.MethodGet, "/api/v1/auth/sessions", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodDelete, "/api/v1/auth/sessions/{sessionId}", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})

	// --- Users ------------------------------------------------------------
	add(http.MethodGet, "/api/v1/users/me", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodPatch, "/api/v1/users/me", m12MatrixCase{
		Body:       body(map[string]any{"fullName": "Other Matrix User"}),
		WantStatus: http.StatusOK,
	})
	add(http.MethodDelete, "/api/v1/users/me", m12MatrixCase{
		Body:       body(map[string]any{}),
		WantStatus: http.StatusBadRequest,
	})
	add(http.MethodPatch, "/api/v1/users/me/preferences", m12MatrixCase{
		Body:       body(map[string]any{"language": "english", "notificationsEnabled": true}),
		WantStatus: http.StatusOK,
	})

	// --- Addresses --------------------------------------------------------
	add(http.MethodGet, "/api/v1/addresses", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodPost, "/api/v1/addresses", m12MatrixCase{
		Body:       body(m4AddrMinimalInput()),
		WantStatus: http.StatusCreated,
	})
	add(http.MethodGet, "/api/v1/addresses/{id}", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})
	add(http.MethodPatch, "/api/v1/addresses/{id}", m12MatrixCase{
		Body:       body(map[string]any{"label": "Taken"}),
		WantStatus: http.StatusNotFound,
		Resource:   true,
	})
	add(http.MethodDelete, "/api/v1/addresses/{id}", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})
	add(http.MethodPut, "/api/v1/addresses/{id}/default", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})

	// --- Cart -------------------------------------------------------------
	add(http.MethodGet, "/api/v1/cart", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodDelete, "/api/v1/cart", m12MatrixCase{WantStatus: http.StatusNoContent})
	add(http.MethodPost, "/api/v1/cart/items", m12MatrixCase{
		Body:       body(map[string]any{"productId": "pepsi", "quantity": 1}),
		WantStatus: http.StatusOK,
	})
	add(http.MethodPatch, "/api/v1/cart/items/{itemId}", m12MatrixCase{
		Body:       body(map[string]any{"quantity": 2}),
		WantStatus: http.StatusNotFound,
		Resource:   true,
	})
	add(http.MethodDelete, "/api/v1/cart/items/{itemId}", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})

	// --- Orders -----------------------------------------------------------
	add(http.MethodPost, "/api/v1/orders", m12MatrixCase{
		Body:       body(m7BaseCheckoutBody()),
		Headers:    map[string]string{"Idempotency-Key": uuid.NewString()},
		WantStatus: http.StatusCreated,
	})
	add(http.MethodGet, "/api/v1/orders", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodGet, "/api/v1/orders/active", m12MatrixCase{WantStatus: http.StatusOK})
	add(http.MethodGet, "/api/v1/orders/{idOrNumber}", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})
	add(http.MethodGet, "/api/v1/orders/{idOrNumber}/tracking", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})
	add(http.MethodPost, "/api/v1/orders/{idOrNumber}/cancel", m12MatrixCase{
		Body:       body(map[string]any{}),
		WantStatus: http.StatusNotFound,
		Resource:   true,
	})
	add(http.MethodPost, "/api/v1/orders/{idOrNumber}/reorder", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})

	// --- Payments ---------------------------------------------------------
	add(http.MethodGet, "/api/v1/orders/{idOrNumber}/payments", m12MatrixCase{WantStatus: http.StatusNotFound, Resource: true})
	add(http.MethodPost, "/api/v1/orders/{idOrNumber}/payments", m12MatrixCase{
		Body:       body(map[string]any{"provider": "mock"}),
		WantStatus: http.StatusNotFound,
		Resource:   true,
	})
	add(http.MethodPost, "/api/v1/orders/{idOrNumber}/payments/verify", m12MatrixCase{
		Body: body(map[string]any{
			"providerOrderId":   "mock_order_foreign",
			"providerPaymentId": "mock_pay_foreign",
			"signature":         "mock",
		}),
		WantStatus: http.StatusNotFound,
		Resource:   true,
	})

	// --- Admin ------------------------------------------------------------
	// Admin routes only exercise the anonymous 401 and wrong-role (customer)
	// 403 legs, because RequireRole rejects before request binding.
	for _, route := range [][2]string{
		{http.MethodGet, "/api/v1/admin/categories"},
		{http.MethodPost, "/api/v1/admin/categories"},
		{http.MethodPatch, "/api/v1/admin/categories/{id}"},
		{http.MethodDelete, "/api/v1/admin/categories/{id}"},
		{http.MethodPut, "/api/v1/admin/categories/{id}/products"},
		{http.MethodGet, "/api/v1/admin/products"},
		{http.MethodPost, "/api/v1/admin/products"},
		{http.MethodGet, "/api/v1/admin/products/{id}"},
		{http.MethodPatch, "/api/v1/admin/products/{id}"},
		{http.MethodDelete, "/api/v1/admin/products/{id}"},
		{http.MethodPatch, "/api/v1/admin/products/{id}/availability"},
		{http.MethodPut, "/api/v1/admin/products/{id}/toppings"},
		{http.MethodGet, "/api/v1/admin/toppings"},
		{http.MethodPost, "/api/v1/admin/toppings"},
		{http.MethodPatch, "/api/v1/admin/toppings/{id}"},
		{http.MethodDelete, "/api/v1/admin/toppings/{id}"},
		{http.MethodGet, "/api/v1/admin/pricing-options"},
		{http.MethodPut, "/api/v1/admin/pricing-options"},
		{http.MethodGet, "/api/v1/admin/settings"},
		{http.MethodPatch, "/api/v1/admin/settings"},
		{http.MethodPut, "/api/v1/admin/settings/opening-hours"},
		{http.MethodGet, "/api/v1/admin/dashboard/stats"},
		{http.MethodGet, "/api/v1/admin/orders"},
		{http.MethodGet, "/api/v1/admin/orders/{id}"},
		{http.MethodPatch, "/api/v1/admin/orders/{id}/status"},
		{http.MethodPatch, "/api/v1/admin/orders/{id}/payment-status"},
		{http.MethodPost, "/api/v1/admin/orders/{id}/refunds"},
		{http.MethodGet, "/api/v1/admin/payments"},
		{http.MethodGet, "/api/v1/admin/refunds"},
		{http.MethodGet, "/api/v1/admin/users"},
		{http.MethodGet, "/api/v1/admin/users/{id}"},
		{http.MethodPatch, "/api/v1/admin/users/{id}"},
		{http.MethodGet, "/api/v1/admin/contact-messages"},
		{http.MethodGet, "/api/v1/admin/contact-messages/{id}"},
		{http.MethodPatch, "/api/v1/admin/contact-messages/{id}"},
		{http.MethodPost, "/api/v1/admin/contact-messages/{id}/reply"},
		{http.MethodGet, "/api/v1/admin/audit-logs"},
	} {
		add(route[0], route[1], m12MatrixCase{})
	}
	return cases
}

type m12MatrixCaseKey struct {
	Method   string
	Template string
}

type m12Fixtures struct {
	OwnerID       uuid.UUID
	OwnerEmail    string
	OwnerToken    string
	OtherEmail    string
	OtherToken    string
	AdminToken    string
	AddressID     string
	SessionID     string
	CartItemID    string
	OrderID       string
	OrderNumber   string
	AdminRandomID string
}

func (f m12Fixtures) concretePath(template string) string {
	if isAdminPath(template) {
		return strings.ReplaceAll(template, "{id}", f.AdminRandomID)
	}
	path := strings.ReplaceAll(template, "{sessionId}", f.SessionID)
	path = strings.ReplaceAll(path, "{itemId}", f.CartItemID)
	path = strings.ReplaceAll(path, m12OrderPlaceholder, f.OrderID)
	path = strings.ReplaceAll(path, "{id}", f.AddressID)
	return path
}

func TestM12AuthorizationMatrixAndRouteDrift(t *testing.T) {
	app := newM6AppWithConfig(t, func(cfg *config.Config) {
		cfg.RateLimitEnabled = false
	})
	ownerID, ownerToken := m7NewUser(t, app, "m12-owner@example.com")
	_, otherToken := m7NewUser(t, app, "m12-other@example.com")
	adminToken := m7AdminToken(t, app)

	// Owner (user B) fixtures used for the other-user ownership matrix leg.
	addressID := m7InsertAddress(t, app, ownerID, m7DefaultAddressFixture())

	var sessionID string
	if err := app.pool.QueryRow(context.Background(), `
		SELECT id::text FROM refresh_tokens
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now()
		ORDER BY created_at ASC LIMIT 1`, ownerID).Scan(&sessionID); err != nil {
		t.Fatalf("lookup owner refresh session: %v", err)
	}

	checkout, _, _ := m7CheckoutOK(t, app, ownerToken, m7BaseCheckoutBody())
	if checkout.Order.Status != "pending_payment" {
		t.Fatalf("owner checkout status = %q, want pending_payment", checkout.Order.Status)
	}

	// Create an owner cart line after checkout so it cannot be consumed/cleared
	// by the checkout operation.
	w := m7Do(t, app, http.MethodPost, "/api/v1/cart/items", ownerToken, map[string]any{"productId": "pepsi", "quantity": 1})
	if w.Code != http.StatusOK {
		t.Fatalf("owner cart add: status = %d, body=%q", w.Code, w.Body.String())
	}
	var cartItemID string
	if err := app.pool.QueryRow(context.Background(), `
		SELECT ci.id::text FROM cart_items ci
		JOIN carts c ON c.id = ci.cart_id
		WHERE c.user_id = $1
		ORDER BY ci.created_at DESC LIMIT 1`, ownerID).Scan(&cartItemID); err != nil {
		t.Fatalf("lookup owner cart item: %v", err)
	}

	fx := m12Fixtures{
		OwnerID:       ownerID,
		OwnerEmail:    "m12-owner@example.com",
		OwnerToken:    ownerToken,
		OtherEmail:    "m12-other@example.com",
		OtherToken:    otherToken,
		AdminToken:    adminToken,
		AddressID:     addressID.String(),
		SessionID:     sessionID,
		CartItemID:    cartItemID,
		OrderID:       checkout.Order.ID,
		OrderNumber:   checkout.Order.OrderNumber,
		AdminRandomID: uuid.NewString(),
	}

	spec, allOps, protectedOps := parseM12Spec(t)
	if len(allOps) != 88 {
		t.Errorf("OpenAPI operation count = %d, want 88", len(allOps))
	}
	if len(spec.Paths) != 68 {
		t.Errorf("OpenAPI path count = %d, want 68", len(spec.Paths))
	}
	if len(spec.Components.Schemas) != 132 {
		t.Errorf("OpenAPI schema count = %d, want 132", len(spec.Components.Schemas))
	}
	if len(protectedOps) != 67 {
		t.Fatalf("OpenAPI bearer-protected operations = %d, want 67", len(protectedOps))
	}

	// --- Route table drift check -----------------------------------------
	unimplemented := map[m12MatrixCaseKey]bool{
		{Method: http.MethodPost, Template: "/api/v1/auth/oauth/{provider}"}: true, // T12.7 optional, documented only
	}
	expectedRoutes := map[m12MatrixCaseKey]bool{}
	for _, op := range allOps {
		key := m12MatrixCaseKey{Method: op.Method, Template: op.Template}
		if unimplemented[key] {
			continue
		}
		expectedRoutes[key] = true
	}
	for _, op := range m12Placeholders {
		expectedRoutes[m12MatrixCaseKey{Method: op.Method, Template: op.Template}] = true
	}

	actualRoutes := map[m12MatrixCaseKey]bool{}
	for _, route := range app.server.Engine().Routes() {
		path := normalizeGinRoutePath(route.Path)
		if path == "/docs" || strings.HasPrefix(path, "/docs/") || path == "/redoc" || path == "/metrics" {
			continue
		}
		key := m12MatrixCaseKey{Method: route.Method, Template: path}
		if actualRoutes[key] {
			t.Errorf("duplicate Gin route %s %s", route.Method, path)
		}
		actualRoutes[key] = true
	}
	for key := range expectedRoutes {
		if !actualRoutes[key] {
			t.Errorf("documented route missing from Gin router: %s %s", key.Method, key.Template)
		}
	}
	for key := range actualRoutes {
		if !expectedRoutes[key] {
			t.Errorf("undocumented Gin route (not in OpenAPI or protected placeholders): %s %s", key.Method, key.Template)
		}
	}
	for key := range unimplemented {
		if actualRoutes[key] {
			t.Errorf("optional future route should not be registered: %s %s", key.Method, key.Template)
		}
	}
	// The optional social OAuth placeholder must stay absent (404) in MVP.
	oauthW := app.do(t, http.MethodPost, "/api/v1/auth/oauth/google", map[string]any{"idToken": "x"})
	m7ExpectError(t, "POST /api/v1/auth/oauth/google", oauthW, http.StatusNotFound, response.CodeNotFound, "route not found")

	// Every protected OpenAPI operation plus the protected placeholders must
	// match a concrete matrix case, so a newly added protected route cannot
	// silently skip coverage.
	cases := m12MatrixCases()
	for _, op := range protectedOps {
		key := m12MatrixCaseKey{Method: op.Method, Template: op.Template}
		if _, ok := cases[key]; !ok {
			t.Errorf("protected operation missing from authorization matrix: %s %s", op.Method, op.Template)
		}
	}
	for _, op := range m12Placeholders {
		key := m12MatrixCaseKey{Method: op.Method, Template: op.Template}
		if _, ok := cases[key]; ok {
			t.Errorf("placeholder %s %s should be handled separately from OpenAPI operations", op.Method, op.Template)
		}
	}

	adminOps := 0
	customerOps := 0
	for _, op := range protectedOps {
		key := m12MatrixCaseKey{Method: op.Method, Template: op.Template}
		specCase, ok := cases[key]
		if !ok {
			continue
		}
		path := fx.concretePath(op.Template)
		labelBase := op.Method + " " + op.Template

		// 1. Unauthenticated: every protected route rejects anonymous callers.
		w := m12Request(t, app, op.Method, path, specCase.Body, specCase.Headers)
		m7ExpectError(t, "anonymous "+labelBase, w, http.StatusUnauthorized,
			response.CodeUnauthenticated, "missing or invalid authorization header")

		if isAdminPath(op.Template) {
			adminOps++
			// 2. Wrong role: a valid customer token is forbidden on every admin route.
			w = m12Request(t, app, op.Method, path, specCase.Body, specCase.Headers, withBearer(fx.OtherToken))
			m7ExpectError(t, "customer-on-admin "+labelBase, w, http.StatusForbidden,
				response.CodeForbidden, "insufficient permissions")
			continue
		}

		customerOps++
		// 2. Other-user / authorized customer leg.
		w = m12Request(t, app, op.Method, path, specCase.Body, specCase.Headers, withBearer(fx.OtherToken))
		if specCase.Resource {
			m7ExpectError(t, "other-user "+labelBase, w, http.StatusNotFound, response.CodeNotFound, "")
			continue
		}
		if w.Code != specCase.WantStatus {
			t.Errorf("authenticated customer %s: status = %d, want %d (body=%q)", labelBase, w.Code, specCase.WantStatus, w.Body.String())
		}
		m7AssertNoStore(t, "authenticated customer "+labelBase, w)
		m12AssertIsolation(t, labelBase, w, fx)
	}
	if adminOps != 37 {
		t.Errorf("admin matrix operations = %d, want 37", adminOps)
	}
	if customerOps != 30 {
		t.Errorf("customer matrix operations = %d, want 30", customerOps)
	}

	// 3. Protected placeholders: anonymous -> 401, authenticated -> the
	// placeholder 404 (never the public NoRoute fallthrough).
	for _, op := range m12Placeholders {
		labelBase := op.Method + " " + op.Template
		w := m12Request(t, app, op.Method, op.Template, nil, nil)
		m7ExpectError(t, "anonymous placeholder "+labelBase, w, http.StatusUnauthorized,
			response.CodeUnauthenticated, "missing or invalid authorization header")
		w = m12Request(t, app, op.Method, op.Template, nil, nil, withBearer(fx.OtherToken))
		m7ExpectError(t, "authenticated placeholder "+labelBase, w, http.StatusNotFound,
			response.CodeNotFound, "route not found")
		w = m12Request(t, app, op.Method, op.Template, nil, nil, withBearer(fx.AdminToken))
		m7ExpectError(t, "admin placeholder "+labelBase, w, http.StatusNotFound,
			response.CodeNotFound, "route not found")
	}

	// 4. Rejected cross-user writes must not have mutated the owner's data.
	m12AssertOwnerFixturesIntact(t, app, ownerID, addressID, sessionID, cartItemID, checkout.Order.ID)

	// 5. A different customer token authenticates as its own user and never
	// receives the owner's profile.
	w = m7Do(t, app, http.MethodGet, "/api/v1/auth/me", fx.OtherToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /auth/me as other user: status = %d, body=%q", w.Code, w.Body.String())
	}
	var meEnv struct {
		Data struct {
			Email string `json:"email"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &meEnv); err != nil {
		t.Fatalf("decode /auth/me: %v", err)
	}
	if meEnv.Data.Email != fx.OtherEmail {
		t.Errorf("GET /auth/me email = %q, want caller %q (owner is %q)", meEnv.Data.Email, fx.OtherEmail, fx.OwnerEmail)
	}
}

func m12Request(t *testing.T, app *m3App, method, path string, body any, headers map[string]string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	all := append([]m3Opt(nil), opts...)
	for key, value := range headers {
		all = append(all, withHeader(key, value))
	}
	return app.do(t, method, path, body, all...)
}

func m12AssertIsolation(t *testing.T, label string, w *httptest.ResponseRecorder, fx m12Fixtures) {
	t.Helper()
	if w.Code >= 200 && w.Code < 300 && w.Body.Len() == 0 {
		return
	}
	body := w.Body.String()
	// Collection GETs must not leak the owner's resources to another customer.
	if strings.HasPrefix(label, "GET /api/v1/addresses") || strings.HasPrefix(label, "GET /api/v1/orders") ||
		strings.HasPrefix(label, "GET /api/v1/cart") {
		for _, leak := range []string{fx.OwnerEmail, fx.AddressID, fx.CartItemID, fx.OrderID, fx.OrderNumber} {
			if leak != "" && strings.Contains(body, leak) {
				t.Errorf("%s leaked owner fixture %q: %s", label, leak, body)
			}
		}
	}
}

func m12AssertOwnerFixturesIntact(t *testing.T, app *m3App, ownerID uuid.UUID, addressID uuid.UUID, sessionID, cartItemID, orderID string) {
	t.Helper()
	var addressActive bool
	if err := app.pool.QueryRow(context.Background(), `SELECT deleted_at IS NULL FROM addresses WHERE id = $1 AND user_id = $2`, addressID, ownerID).Scan(&addressActive); err != nil {
		t.Fatalf("owner address missing: %v", err)
	}
	if !addressActive {
		t.Error("other-user address matrix requests deleted the owner's address")
	}
	var sessionActive bool
	if err := app.pool.QueryRow(context.Background(), `SELECT revoked_at IS NULL FROM refresh_tokens WHERE id = $1 AND user_id = $2`, sessionID, ownerID).Scan(&sessionActive); err != nil {
		t.Fatalf("owner session missing: %v", err)
	}
	if !sessionActive {
		t.Error("other-user session matrix request revoked the owner's session")
	}
	var cartItemCount int
	if err := app.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM cart_items WHERE id = $1`, cartItemID).Scan(&cartItemCount); err != nil {
		t.Fatalf("count owner cart item: %v", err)
	}
	if cartItemCount != 1 {
		t.Error("other-user cart matrix request removed the owner's cart item")
	}
	var orderStatus string
	if err := app.pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1 AND user_id = $2`, orderID, ownerID).Scan(&orderStatus); err != nil {
		t.Fatalf("owner order missing: %v", err)
	}
	if orderStatus != "pending_payment" {
		t.Errorf("other-user order matrix request changed owner order status to %q", orderStatus)
	}
}
