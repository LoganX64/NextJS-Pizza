package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM11AdminRBACAndRetiredUploadsRoute(t *testing.T) {
	app := m11NewApp(t)
	customerToken := m11CustomerToken(t, app, "m11-rbac-customer@example.com")
	adminToken := m11AdminToken(t, app)

	id := uuid.NewString()
	routes := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"list categories", http.MethodGet, m11CategoriesPath, nil},
		{"create category", http.MethodPost, m11CategoriesPath, m11CategoryCreateBody("rbac-new", "RBAC New")},
		{"update category", http.MethodPatch, m11CategoriesPath + "/" + id, map[string]any{"name": "Updated"}},
		{"delete category", http.MethodDelete, m11CategoriesPath + "/" + id, nil},
		{"set category products", http.MethodPut, m11CategoriesPath + "/" + id + "/products", map[string]any{"productIds": []string{}}},
		{"list products", http.MethodGet, m11ProductsPath, nil},
		{"create product", http.MethodPost, m11ProductsPath, m11ProductCreateBody("rbac-product", nil)},
		{"get product", http.MethodGet, m11ProductsPath + "/" + id, nil},
		{"update product", http.MethodPatch, m11ProductsPath + "/" + id, map[string]any{"name": "Updated"}},
		{"delete product", http.MethodDelete, m11ProductsPath + "/" + id, nil},
		{"update product availability", http.MethodPatch, m11ProductsPath + "/" + id + "/availability", map[string]any{"isAvailable": false}},
		{"set product toppings", http.MethodPut, m11ProductsPath + "/" + id + "/toppings", map[string]any{"toppingIds": []string{}}},
		{"list toppings", http.MethodGet, m11ToppingsPath, nil},
		{"create topping", http.MethodPost, m11ToppingsPath, m11ToppingCreateBody("rbac-topping", "RBAC Topping")},
		{"update topping", http.MethodPatch, m11ToppingsPath + "/" + id, map[string]any{"name": "Updated"}},
		{"delete topping", http.MethodDelete, m11ToppingsPath + "/" + id, nil},
		{"get pricing options", http.MethodGet, m11PricingOptionsPath, nil},
		{"update pricing options", http.MethodPut, m11PricingOptionsPath, m11PricingOptionsBody()},
		{"get settings", http.MethodGet, m11SettingsPath, nil},
		{"update settings", http.MethodPatch, m11SettingsPath, map[string]any{"tagline": "Updated"}},
		{"update opening hours", http.MethodPut, m11OpeningHoursPath, m11HoursBody("10:00", "22:00")},
	}
	if len(routes) != 21 {
		t.Fatalf("routes table has %d entries, want 21", len(routes))
	}

	auditBefore := m11CountRows(t, app, `SELECT COUNT(*) FROM audit_logs`)
	versionBefore := m11CatalogVersion(t, app)
	productsBefore := m11CountRows(t, app, `SELECT COUNT(*) FROM products`)
	categoriesBefore := m11CountRows(t, app, `SELECT COUNT(*) FROM categories`)
	toppingsBefore := m11CountRows(t, app, `SELECT COUNT(*) FROM toppings`)

	callers := []struct {
		name    string
		opts    []m3Opt
		status  int
		code    string
		message string
	}{
		{"anonymous", nil, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header"},
		{"invalid token", []m3Opt{withBearer("not-a-jwt")}, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token"},
		{"customer", []m3Opt{withBearer(customerToken)}, http.StatusForbidden, response.CodeForbidden, "insufficient permissions"},
	}
	for _, route := range routes {
		for _, caller := range callers {
			label := caller.name + " " + route.method + " " + route.path
			w := app.do(t, route.method, route.path, route.body, caller.opts...)
			m7ExpectError(t, label, w, caller.status, caller.code, caller.message)
		}
	}

	// Rejected writes must not mutate data, bump the version or write audits.
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM audit_logs`); got != auditBefore {
		t.Errorf("audit_logs count after rejected RBAC requests = %d, want %d", got, auditBefore)
	}
	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after rejected RBAC requests = %d, want %d", got, versionBefore)
	}
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM products`); got != productsBefore {
		t.Errorf("products count after rejected RBAC requests = %d, want %d", got, productsBefore)
	}
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM categories`); got != categoriesBefore {
		t.Errorf("categories count after rejected RBAC requests = %d, want %d", got, categoriesBefore)
	}
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM toppings`); got != toppingsBefore {
		t.Errorf("toppings count after rejected RBAC requests = %d, want %d", got, toppingsBefore)
	}

	// Admin reads succeed with no-store headers.
	adminGets := []string{
		m11CategoriesPath,
		m11ProductsPath,
		m11ProductsPath + "/" + m5ProductID(t, app, "margherita").String(),
		m11ToppingsPath,
		m11PricingOptionsPath,
		m11SettingsPath,
	}
	for _, path := range adminGets {
		w := m11Do(t, app, adminToken, http.MethodGet, path, nil)
		if w.Code != http.StatusOK {
			t.Errorf("admin GET %s: status = %d, want 200 (body=%q)", path, w.Code, w.Body.String())
		}
		m7AssertNoStore(t, "admin GET "+path, w)
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("admin GET %s Cache-Control = %q, want no-store", path, got)
		}
	}

	// Uploads are retired: the route must not exist at all (#81).
	for _, tc := range []struct {
		name   string
		opts   []m3Opt
		method string
	}{
		{"anonymous", nil, http.MethodPost},
		{"customer", []m3Opt{withBearer(customerToken)}, http.MethodPost},
		{"admin", []m3Opt{withBearer(adminToken)}, http.MethodPost},
		{"admin GET", []m3Opt{withBearer(adminToken)}, http.MethodGet},
	} {
		var w *httptest.ResponseRecorder
		if tc.method == http.MethodGet {
			w = app.do(t, tc.method, m11UploadsPath, nil, tc.opts...)
		} else {
			w = app.do(t, tc.method, m11UploadsPath, map[string]any{"filename": "x.png"}, tc.opts...)
		}
		m8ExpectNotFound(t, "uploads "+tc.name, w, "route not found")
	}

	// No upload-related tables or audit actions exist.
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM audit_logs WHERE action LIKE '%upload%'`); got != 0 {
		t.Errorf("upload audit rows = %d, want 0", got)
	}
}
