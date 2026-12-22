package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- M11 admin endpoint paths ----------------------------------------------

const (
	m11CategoriesPath     = "/api/v1/admin/categories"
	m11ProductsPath       = "/api/v1/admin/products"
	m11ToppingsPath       = "/api/v1/admin/toppings"
	m11PricingOptionsPath = "/api/v1/admin/pricing-options"
	m11SettingsPath       = "/api/v1/admin/settings"
	m11OpeningHoursPath   = "/api/v1/admin/settings/opening-hours"
	m11UploadsPath        = "/api/v1/admin/uploads"
)

// --- Admin DTOs -------------------------------------------------------------

type m11Category struct {
	m5Category
	ProductCount int `json:"productCount"`
}

type m11Settings struct {
	m5Restaurant
	OpeningHours               []m5OpeningHour   `json:"openingHours"`
	DeliveryFeePaise           int64             `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise *int64            `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              int64             `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   int               `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          bool              `json:"isAcceptingOrders"`
	TaxInclusive               bool              `json:"taxInclusive"`
	SocialLinks                map[string]string `json:"socialLinks"`
}

var (
	m11CategoryKeys = []string{"id", "slug", "name", "imageUrl", "sortOrder", "kind", "isActive", "productCount"}
	m11SettingsKeys = []string{
		"name", "tagline", "description", "phone", "email", "addressLine1", "addressLine2",
		"city", "state", "postalCode", "country", "latitude", "longitude", "currency", "timezone",
		"openingHours", "deliveryFeePaise", "freeDeliveryThresholdPaise", "minOrderPaise",
		"estimatedDeliveryMinutes", "isAcceptingOrders", "taxInclusive", "socialLinks",
	}
	m11PricingOptionsKeys = []string{"sizes", "crusts"}
)

// --- App / auth helpers -----------------------------------------------------

func m11NewApp(t *testing.T) *m3App {
	t.Helper()
	return newM5App(t)
}

func m11AdminToken(t *testing.T, app *m3App) string {
	t.Helper()
	return m7AdminToken(t, app)
}

func m11AdminUserID(t *testing.T, app *m3App) uuid.UUID {
	t.Helper()
	return m3UserID(t, app.pool, app.cfg.AdminEmail)
}

func m11AuditRows(t *testing.T, app *m3App, action string) []m8AuditRow {
	t.Helper()
	return m8AuditRows(t, app, action)
}

func m11CustomerToken(t *testing.T, app *m3App, email string) string {
	t.Helper()
	_, token := m7NewUser(t, app, email)
	return token
}

// --- HTTP helpers -----------------------------------------------------------

func m11Do(t *testing.T, app *m3App, adminToken, method, path string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, method, path, adminToken, body, opts...)
}

func m11ExpectError(t *testing.T, label string, w *httptest.ResponseRecorder, status int, code, message string) response.ErrorResponse {
	t.Helper()
	return m7ExpectError(t, label, w, status, code, message)
}

func m11ExpectValidation(t *testing.T, label string, w *httptest.ResponseRecorder, details ...string) response.ErrorResponse {
	t.Helper()
	return m7ExpectValidationError(t, label, w, details...)
}

// m11AssertDetailsContain checks that every expected field|issue detail is
// present without requiring an exact full match.
func m11AssertDetailsContain(t *testing.T, label string, env response.ErrorResponse, want ...string) {
	t.Helper()
	got := m6DetailStrings(env.Error.Details)
	gotSet := make(map[string]struct{}, len(got))
	for _, g := range got {
		gotSet[g] = struct{}{}
	}
	for _, w := range want {
		if _, ok := gotSet[w]; !ok {
			t.Errorf("%s: details %v missing %q", label, got, w)
		}
	}
}

func m11ExpectInvalidBody(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	m7ExpectInvalidBody(t, label, w)
}

func m11ExpectNoContent(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusNoContent {
		t.Fatalf("%s: status = %d, want 204 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	if strings.TrimSpace(w.Body.String()) != "" {
		t.Errorf("%s: 204 body = %q, want empty", label, w.Body.String())
	}
}

func m11DecodeMessageOK(t *testing.T, label string, w *httptest.ResponseRecorder, message string) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, "message")
	var data struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("%s: decode message: %v", label, err)
	}
	if data.Message != message {
		t.Errorf("%s: message = %q, want %q", label, data.Message, message)
	}
}

// --- Response decoding ------------------------------------------------------

func m11DecodeData[T any](t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s: decode envelope: %v (body=%q)", label, err, w.Body.String())
	}
	if len(env.Data) == 0 {
		t.Fatalf("%s: missing data field (body=%q)", label, w.Body.String())
	}
	var out T
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("%s: decode data: %v (body=%q)", label, err, w.Body.String())
	}
	return out
}

func m11DecodeCategory(t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) (m11Category, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m11CategoryKeys...)
	return m5Unmarshal[m11Category](t, env.Data, label+" data"), obj
}

func m11ListCategories(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m11Category, int) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, label+" meta", m5JSONObject(t, label+" meta", env.Meta), "count")
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m11Category, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := label + " data[" + m6IntString(i) + "]"
		obj := m5JSONObject(t, itemLabel, raw)
		m5AssertExactKeys(t, itemLabel, obj, m11CategoryKeys...)
		items = append(items, m5Unmarshal[m11Category](t, raw, itemLabel))
	}
	meta := m5DecodeMeta[m5CountMeta](t, env.Meta)
	return items, meta.Count
}

func m11FindCategory(t *testing.T, items []m11Category, slug string) m11Category {
	t.Helper()
	for _, item := range items {
		if item.Slug == slug {
			return item
		}
	}
	t.Fatalf("category %q not found in admin list", slug)
	return m11Category{}
}

func m11ListCategoriesOK(t *testing.T, app *m3App, token string) []m11Category {
	t.Helper()
	w := m11Do(t, app, token, http.MethodGet, m11CategoriesPath, nil)
	items, count := m11ListCategories(t, "GET "+m11CategoriesPath, w)
	if count != len(items) {
		t.Errorf("GET %s meta.count = %d, want %d", m11CategoriesPath, count, len(items))
	}
	return items
}

func m11DecodeProduct(t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) (m5Product, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m5ProductKeys...)
	return m5Unmarshal[m5Product](t, env.Data, label+" data"), obj
}

func m11ListProducts(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m5Product, m5PageMeta) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, label+" meta", m5JSONObject(t, label+" meta", env.Meta), m5PageMetaKeys...)
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m5Product, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := label + " data[" + m6IntString(i) + "]"
		m5AssertExactKeys(t, itemLabel, m5JSONObject(t, itemLabel, raw), m5ProductKeys...)
		items = append(items, m5Unmarshal[m5Product](t, raw, itemLabel))
	}
	return items, m5DecodeMeta[m5PageMeta](t, env.Meta)
}

func m11FindAdminProduct(t *testing.T, items []m5Product, slug string) m5Product {
	t.Helper()
	for _, item := range items {
		if item.Slug == slug {
			return item
		}
	}
	t.Fatalf("product %q not found in admin list", slug)
	return m5Product{}
}

func m11DecodeTopping(t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) (m5Topping, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m5ToppingKeys...)
	return m5Unmarshal[m5Topping](t, env.Data, label+" data"), obj
}

func m11ListToppings(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m5Topping, int) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, label+" meta", m5JSONObject(t, label+" meta", env.Meta), "count")
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m5Topping, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := label + " data[" + m6IntString(i) + "]"
		m5AssertExactKeys(t, itemLabel, m5JSONObject(t, itemLabel, raw), m5ToppingKeys...)
		items = append(items, m5Unmarshal[m5Topping](t, raw, itemLabel))
	}
	meta := m5DecodeMeta[m5CountMeta](t, env.Meta)
	return items, meta.Count
}

func m11DecodePricingOptions(t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) (m5Customization, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m11PricingOptionsKeys...)
	for i, raw := range m5JSONArray(t, label+" data.sizes", obj["sizes"]) {
		sizeLabel := label + " data.sizes[" + m6IntString(i) + "]"
		m5AssertExactKeys(t, sizeLabel, m5JSONObject(t, sizeLabel, raw), m5OptionKeys...)
	}
	for i, raw := range m5JSONArray(t, label+" data.crusts", obj["crusts"]) {
		crustLabel := label + " data.crusts[" + m6IntString(i) + "]"
		m5AssertExactKeys(t, crustLabel, m5JSONObject(t, crustLabel, raw), m5OptionKeys...)
	}
	var opts m5Customization
	if err := json.Unmarshal(env.Data, &opts); err != nil {
		t.Fatalf("%s: decode data: %v (body=%q)", label, err, w.Body.String())
	}
	return opts, obj
}

func m11DecodeSettings(t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) (m11Settings, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m11SettingsKeys...)
	for i, raw := range m5JSONArray(t, label+" data.openingHours", obj["openingHours"]) {
		hourLabel := label + " data.openingHours[" + m6IntString(i) + "]"
		m5AssertExactKeys(t, hourLabel, m5JSONObject(t, hourLabel, raw), m5OpeningHourKeys...)
	}
	var out m11Settings
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("%s: decode data: %v (body=%q)", label, err, w.Body.String())
	}
	return out, obj
}

func m11GetSettingsOK(t *testing.T, app *m3App, token string) m11Settings {
	t.Helper()
	w := m11Do(t, app, token, http.MethodGet, m11SettingsPath, nil)
	settings, _ := m11DecodeSettings(t, "GET "+m11SettingsPath, w, http.StatusOK)
	return settings
}

// --- DB helpers -------------------------------------------------------------

func m11RestaurantID(t *testing.T, app *m3App) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := app.pool.QueryRow(context.Background(), `SELECT id FROM restaurants ORDER BY created_at ASC, id ASC LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("lookup restaurant id: %v", err)
	}
	return id
}

func m11CatalogVersion(t *testing.T, app *m3App) int64 {
	t.Helper()
	var v int64
	if err := app.pool.QueryRow(context.Background(), `SELECT catalog_version FROM restaurants LIMIT 1`).Scan(&v); err != nil {
		t.Fatalf("lookup catalog_version: %v", err)
	}
	return v
}

func m11CountRows(t *testing.T, app *m3App, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := app.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count query failed: %v\nSQL: %s", err, query)
	}
	return n
}

func m11CategoryID(t *testing.T, app *m3App, slug string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := app.pool.QueryRow(context.Background(), `SELECT id FROM categories WHERE slug = $1`, slug).Scan(&id); err != nil {
		t.Fatalf("lookup category %q: %v", slug, err)
	}
	return id
}

func m11ProductIDString(t *testing.T, app *m3App, slug string) string {
	t.Helper()
	return m5ProductID(t, app, slug).String()
}

func m11ToppingIDString(t *testing.T, app *m3App, slug string) string {
	t.Helper()
	return m5ToppingID(t, app, slug).String()
}

func m11QueryStringPath(path string, query url.Values) string {
	return m5Path(path, query)
}

func m6IntString(n int) string {
	return strconv.Itoa(n)
}

// m11CategoryCreateBody builds a valid curated-category create request.
func m11CategoryCreateBody(slug, name string) map[string]any {
	return map[string]any{
		"slug":      slug,
		"name":      name,
		"imageUrl":  "/icons/category/" + slug + ".png",
		"sortOrder": 10,
		"kind":      "curated",
		"isActive":  true,
	}
}

// m11ProductCreateBody builds a valid pizza create request.
func m11ProductCreateBody(slug string, categoryIDs []string) map[string]any {
	body := map[string]any{
		"slug":           slug,
		"name":           "Test " + slug,
		"description":    "A test product description",
		"imageUrl":       "/icons/images/menu/test.png",
		"categoryType":   "pizza",
		"basePricePaise": 19900,
		"isVeg":          true,
		"isAvailable":    true,
		"isPopular":      false,
		"isRecommended":  false,
		"sortOrder":      99,
	}
	if categoryIDs != nil {
		body["categoryIds"] = categoryIDs
	}
	return body
}

// m11ToppingCreateBody builds a valid topping create request.
func m11ToppingCreateBody(slug, name string) map[string]any {
	return map[string]any{
		"slug":        slug,
		"name":        name,
		"imageUrl":    "/icons/toppings/" + slug + ".png",
		"pricePaise":  4500,
		"isVeg":       true,
		"isAvailable": true,
		"sortOrder":   10,
	}
}

// m11PricingOptionsBody builds a valid pricing-options replacement.
func m11PricingOptionsBody() map[string]any {
	size := func(slug, label string, delta int, sortOrder int) map[string]any {
		return map[string]any{
			"slug":            slug,
			"label":           label,
			"priceDeltaPaise": delta,
			"sortOrder":       sortOrder,
			"isActive":        true,
		}
	}
	return map[string]any{
		"sizes": []map[string]any{
			size("small", "Small", 0, 0),
			size("medium", "Medium", 12000, 1),
			size("large", "Large", 24000, 2),
		},
		"crusts": []map[string]any{
			{"slug": "thin", "label": "Thin Crust", "priceDeltaPaise": 0, "sortOrder": 0, "isActive": true},
			{"slug": "thick", "label": "Thick Crust", "priceDeltaPaise": 6000, "sortOrder": 1, "isActive": true},
		},
	}
}

// m11HoursBody returns the seven-day hours request with all days open.
func m11HoursBody(opensAt, closesAt string) map[string]any {
	hours := make([]map[string]any, 0, 7)
	for day := 0; day < 7; day++ {
		hours = append(hours, map[string]any{
			"dayOfWeek": day,
			"isClosed":  false,
			"opensAt":   opensAt,
			"closesAt":  closesAt,
		})
	}
	return map[string]any{"hours": hours}
}
