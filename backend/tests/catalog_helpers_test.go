package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

// m5CacheControl is the exact Cache-Control header required on every public
// catalog read by D46.
const m5CacheControl = "public, max-age=60, stale-while-revalidate=300"

// newM5App resets and migrates the test database, builds the server, then seeds
// the full catalog. Each test gets its own clean database.
func newM5App(t *testing.T) *m3App {
	t.Helper()
	app := newM3App(t, nil)
	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("seed.ParseCatalog: %v", err)
	}
	if len(catalog.Products) != 26 || len(catalog.Categories) != 7 {
		t.Fatalf("unexpected seed catalog shape: %d products, %d categories", len(catalog.Products), len(catalog.Categories))
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if _, err := seed.Run(context.Background(), app.pool, app.cfg, logger); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}
	return app
}

// --- DB helpers ------------------------------------------------------------

func m5Exec(t *testing.T, app *m3App, query string, args ...any) {
	t.Helper()
	if _, err := app.pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("exec failed: %v\nSQL: %s", err, query)
	}
}

func m5BumpCatalogVersion(t *testing.T, app *m3App) {
	t.Helper()
	m5Exec(t, app, `UPDATE restaurants SET catalog_version = catalog_version + 1`)
}

func m5ProductID(t *testing.T, app *m3App, slug string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := app.pool.QueryRow(context.Background(), `SELECT id FROM products WHERE slug = $1`, slug).Scan(&id); err != nil {
		t.Fatalf("lookup product %q: %v", slug, err)
	}
	return id
}

func m5ToppingID(t *testing.T, app *m3App, slug string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := app.pool.QueryRow(context.Background(), `SELECT id FROM toppings WHERE slug = $1`, slug).Scan(&id); err != nil {
		t.Fatalf("lookup topping %q: %v", slug, err)
	}
	return id
}

// --- HTTP helpers ----------------------------------------------------------

func m5Get(t *testing.T, app *m3App, path string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodGet, path, nil, opts...)
}

func m5GetOK(t *testing.T, app *m3App, path string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	w := m5Get(t, app, path, opts...)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want 200 (body=%q)", path, w.Code, w.Body.String())
	}
	return w
}

// m5Path builds a path with query parameters.
func m5Path(path string, query url.Values) string {
	if len(query) == 0 {
		return path
	}
	return path + "?" + query.Encode()
}

// --- Envelope and key-set helpers -----------------------------------------

func m5DecodeEnvelope(t *testing.T, w *httptest.ResponseRecorder) (m5Envelope, map[string]json.RawMessage) {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &top); err != nil {
		t.Fatalf("decode response envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	var env m5Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	return env, top
}

func m5AssertExactKeys(t *testing.T, label string, obj map[string]json.RawMessage, want ...string) {
	t.Helper()
	wantSet := make(map[string]struct{}, len(want))
	for _, key := range want {
		wantSet[key] = struct{}{}
		if _, ok := obj[key]; !ok {
			t.Errorf("%s: missing key %q (keys=%v)", label, key, m5SortedKeys(obj))
		}
	}
	for key := range obj {
		if _, ok := wantSet[key]; !ok {
			t.Errorf("%s: unexpected key %q (keys=%v)", label, key, m5SortedKeys(obj))
		}
	}
}

func m5SortedKeys(obj map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func m5JSONObject(t *testing.T, label string, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		t.Fatalf("%s: expected JSON object, got null", label)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		t.Fatalf("%s: decode object: %v (raw=%s)", label, err, string(trimmed))
	}
	return obj
}

func m5JSONArray(t *testing.T, label string, raw json.RawMessage) []json.RawMessage {
	t.Helper()
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		t.Fatalf("%s: expected JSON array, got null", label)
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(trimmed, &arr); err != nil {
		t.Fatalf("%s: decode array: %v (raw=%s)", label, err, string(trimmed))
	}
	if arr == nil {
		// Defensive: an empty JSON array should decode to a non-nil slice.
		arr = []json.RawMessage{}
	}
	return arr
}

// m5AssertEmptyJSONArray asserts the raw value is the literal JSON array [].
func m5AssertEmptyJSONArray(t *testing.T, label string, raw json.RawMessage) {
	t.Helper()
	if got := string(bytes.TrimSpace(raw)); got != "[]" {
		t.Errorf("%s = %s, want []", label, got)
	}
}

func m5Unmarshal[T any](t *testing.T, raw json.RawMessage, label string) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: decode: %v (raw=%s)", label, err, string(raw))
	}
	return out
}

func m5DecodeData[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	env, _ := m5DecodeEnvelope(t, w)
	return m5Unmarshal[T](t, env.Data, "data")
}

func m5DecodeMeta[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	return m5Unmarshal[T](t, raw, "meta")
}

// --- Decoded DTOs ----------------------------------------------------------

type m5Envelope struct {
	Data json.RawMessage `json:"data"`
	Meta json.RawMessage `json:"meta"`
}

var (
	m5SiteConfigKeys    = []string{"restaurant", "openingHours", "currency", "deliveryFeePaise", "freeDeliveryThresholdPaise", "minOrderPaise", "estimatedDeliveryMinutes", "isAcceptingOrders", "isOpenNow", "socialLinks"}
	m5RestaurantKeys    = []string{"name", "tagline", "description", "phone", "email", "addressLine1", "addressLine2", "city", "state", "postalCode", "country", "latitude", "longitude", "currency", "timezone"}
	m5OpeningHourKeys   = []string{"dayOfWeek", "dayLabel", "opensAt", "closesAt", "isClosed"}
	m5CategoryKeys      = []string{"id", "slug", "name", "imageUrl", "sortOrder", "kind", "isActive"}
	m5ProductKeys       = []string{"id", "slug", "name", "description", "imageUrl", "categoryType", "basePricePaise", "isVeg", "shape", "isAvailable", "isPopular", "popularRank", "popularTag", "isRecommended", "recommendationRank", "sortOrder"}
	m5DetailExtraKeys   = []string{"customization", "allowedToppingIds"}
	m5CustomizationKeys = []string{"sizes", "crusts", "toppings"}
	m5OptionKeys        = []string{"id", "slug", "label", "priceDeltaPaise", "sortOrder", "isActive"}
	m5ToppingKeys       = []string{"id", "slug", "name", "imageUrl", "pricePaise", "isVeg", "isAvailable", "sortOrder"}
	m5PopularItemKeys   = []string{"rank", "tag", "product"}
	m5PageMetaKeys      = []string{"page", "limit", "total", "totalPages"}
	m5CountMetaKeys     = []string{"count"}
)

type m5Restaurant struct {
	Name         string   `json:"name"`
	Tagline      string   `json:"tagline"`
	Description  string   `json:"description"`
	Phone        string   `json:"phone"`
	Email        string   `json:"email"`
	AddressLine1 string   `json:"addressLine1"`
	AddressLine2 *string  `json:"addressLine2"`
	City         string   `json:"city"`
	State        string   `json:"state"`
	PostalCode   string   `json:"postalCode"`
	Country      string   `json:"country"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	Currency     string   `json:"currency"`
	Timezone     string   `json:"timezone"`
}

type m5OpeningHour struct {
	DayOfWeek int     `json:"dayOfWeek"`
	DayLabel  string  `json:"dayLabel"`
	OpensAt   *string `json:"opensAt"`
	ClosesAt  *string `json:"closesAt"`
	IsClosed  bool    `json:"isClosed"`
}

type m5SiteConfig struct {
	Restaurant                 m5Restaurant      `json:"restaurant"`
	OpeningHours               []m5OpeningHour   `json:"openingHours"`
	Currency                   string            `json:"currency"`
	DeliveryFeePaise           int64             `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise *int64            `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              int64             `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   int               `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          bool              `json:"isAcceptingOrders"`
	IsOpenNow                  bool              `json:"isOpenNow"`
	SocialLinks                map[string]string `json:"socialLinks"`
}

type m5Category struct {
	ID        string  `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	ImageURL  *string `json:"imageUrl"`
	SortOrder int     `json:"sortOrder"`
	Kind      string  `json:"kind"`
	IsActive  bool    `json:"isActive"`
}

type m5Product struct {
	ID                 string  `json:"id"`
	Slug               string  `json:"slug"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	ImageURL           string  `json:"imageUrl"`
	CategoryType       string  `json:"categoryType"`
	BasePricePaise     int64   `json:"basePricePaise"`
	IsVeg              *bool   `json:"isVeg"`
	Shape              *string `json:"shape"`
	IsAvailable        bool    `json:"isAvailable"`
	IsPopular          bool    `json:"isPopular"`
	PopularRank        *int    `json:"popularRank"`
	PopularTag         *string `json:"popularTag"`
	IsRecommended      bool    `json:"isRecommended"`
	RecommendationRank *int    `json:"recommendationRank"`
	SortOrder          int     `json:"sortOrder"`
}

type m5SizeOption struct {
	ID              string `json:"id"`
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int    `json:"sortOrder"`
	IsActive        bool   `json:"isActive"`
}

type m5CrustOption struct {
	ID              string `json:"id"`
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int    `json:"sortOrder"`
	IsActive        bool   `json:"isActive"`
}

type m5Topping struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	ImageURL    *string `json:"imageUrl"`
	PricePaise  int64   `json:"pricePaise"`
	IsVeg       *bool   `json:"isVeg"`
	IsAvailable bool    `json:"isAvailable"`
	SortOrder   int     `json:"sortOrder"`
}

type m5Customization struct {
	Sizes    []m5SizeOption  `json:"sizes"`
	Crusts   []m5CrustOption `json:"crusts"`
	Toppings []m5Topping     `json:"toppings"`
}

type m5ProductDetail struct {
	m5Product
	Customization    m5Customization `json:"customization"`
	AllowedToppingID []string        `json:"allowedToppingIds"`
}

type m5PopularItem struct {
	Rank    int       `json:"rank"`
	Tag     string    `json:"tag"`
	Product m5Product `json:"product"`
}

type m5PageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

type m5CountMeta struct {
	Count int `json:"count"`
}

// --- Product list decoding -------------------------------------------------

type m5ProductListResult struct {
	Products []m5Product
	RawItems []json.RawMessage
	Meta     m5PageMeta
	MetaRaw  map[string]json.RawMessage
	DataRaw  json.RawMessage
}

// m5FetchProducts requests GET /api/v1/menu/products with the given query and
// checks the envelope, meta keys and per-product key sets.
func m5FetchProducts(t *testing.T, app *m3App, query url.Values, opts ...m3Opt) m5ProductListResult {
	t.Helper()
	path := m5Path("/api/v1/menu/products", query)
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data", "meta")

	metaRaw := m5JSONObject(t, "GET "+path+" meta", env.Meta)
	m5AssertExactKeys(t, "GET "+path+" meta", metaRaw, m5PageMetaKeys...)

	items := m5JSONArray(t, "GET "+path+" data", env.Data)
	products := make([]m5Product, 0, len(items))
	for i, raw := range items {
		label := fmt.Sprintf("GET %s data[%d]", path, i)
		obj := m5JSONObject(t, label, raw)
		m5AssertExactKeys(t, label, obj, m5ProductKeys...)
		products = append(products, m5Unmarshal[m5Product](t, raw, label))
	}
	return m5ProductListResult{
		Products: products,
		RawItems: items,
		Meta:     m5DecodeMeta[m5PageMeta](t, env.Meta),
		MetaRaw:  metaRaw,
		DataRaw:  env.Data,
	}
}

func m5ProductSlugs(products []m5Product) []string {
	slugs := make([]string, 0, len(products))
	for _, p := range products {
		slugs = append(slugs, p.Slug)
	}
	return slugs
}

func m5FindProduct(t *testing.T, products []m5Product, slug string) m5Product {
	t.Helper()
	for _, p := range products {
		if p.Slug == slug {
			return p
		}
	}
	t.Fatalf("product %q not found in response", slug)
	return m5Product{}
}

func m5AssertStringsEqual(t *testing.T, label string, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

// --- Product detail decoding ----------------------------------------------

// m5FetchProductDetail requests GET /api/v1/menu/products/{slug} and checks
// every golden key set (detail, customization, sizes, crusts, toppings).
func m5FetchProductDetail(t *testing.T, app *m3App, slug string, opts ...m3Opt) (m5ProductDetail, map[string]json.RawMessage) {
	t.Helper()
	path := "/api/v1/menu/products/" + slug
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data")

	raw := bytes.TrimSpace(env.Data)
	obj := m5JSONObject(t, "GET "+path+" data", raw)
	m5AssertExactKeys(t, "GET "+path+" data", obj, append(append([]string{}, m5ProductKeys...), m5DetailExtraKeys...)...)

	customRaw := m5JSONObject(t, "GET "+path+" customization", obj["customization"])
	m5AssertExactKeys(t, "GET "+path+" customization", customRaw, m5CustomizationKeys...)

	for i, rawSize := range m5JSONArray(t, "GET "+path+" sizes", customRaw["sizes"]) {
		label := fmt.Sprintf("GET %s sizes[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawSize), m5OptionKeys...)
	}
	for i, rawCrust := range m5JSONArray(t, "GET "+path+" crusts", customRaw["crusts"]) {
		label := fmt.Sprintf("GET %s crusts[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawCrust), m5OptionKeys...)
	}
	for i, rawTopping := range m5JSONArray(t, "GET "+path+" toppings", customRaw["toppings"]) {
		label := fmt.Sprintf("GET %s toppings[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawTopping), m5ToppingKeys...)
	}
	m5JSONArray(t, "GET "+path+" allowedToppingIds", obj["allowedToppingIds"])

	detail := m5Unmarshal[m5ProductDetail](t, raw, "GET "+path+" data")
	return detail, obj
}

// --- Header assertions -----------------------------------------------------

// m5AssertCacheHeaders asserts the D46 headers on a 200 catalog response and
// returns the ETag.
func m5AssertCacheHeaders(t *testing.T, label string, w *httptest.ResponseRecorder) string {
	t.Helper()
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Errorf("%s: missing ETag header", label)
	} else {
		if strings.HasPrefix(etag, "W/") {
			t.Errorf("%s: ETag %q must be a strong ETag", label, etag)
		}
		if len(etag) < 3 || !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
			t.Errorf("%s: ETag %q must be a quoted strong tag", label, etag)
		}
	}
	if got := w.Header().Get("Cache-Control"); got != m5CacheControl {
		t.Errorf("%s: Cache-Control = %q, want %q", label, got, m5CacheControl)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", label, got)
	}
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("%s: X-Frame-Options = %q, want DENY", label, got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Errorf("%s: Referrer-Policy = %q, want no-referrer", label, got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; frame-ancestors 'none'" {
		t.Errorf("%s: Content-Security-Policy = %q, want default-src policy", label, got)
	}
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("%s: Content-Type = %q, want application/json", label, got)
	}
	return etag
}

// --- Time helpers ----------------------------------------------------------

func m5Kolkata(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("time.LoadLocation(Asia/Kolkata): %v", err)
	}
	return loc
}

func m5ISTMinutes(now time.Time, loc *time.Location) int {
	local := now.In(loc)
	return local.Hour()*60 + local.Minute()
}

func m5HM(minutes int) string {
	minutes %= 1440
	if minutes < 0 {
		minutes += 1440
	}
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// --- Additional fetch helpers ------------------------------------------------

func m5AssertSlugSetEqual(t *testing.T, label string, got, want []string) {
	t.Helper()
	gotSorted := append([]string(nil), got...)
	wantSorted := append([]string(nil), want...)
	sort.Strings(gotSorted)
	sort.Strings(wantSorted)
	if strings.Join(gotSorted, ",") != strings.Join(wantSorted, ",") {
		t.Errorf("%s (sorted) = %v, want %v", label, gotSorted, wantSorted)
	}
}

func m5FetchSiteConfig(t *testing.T, app *m3App, opts ...m3Opt) (m5SiteConfig, map[string]json.RawMessage) {
	t.Helper()
	path := "/api/v1/site/config"
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data")
	obj := m5JSONObject(t, "GET "+path+" data", env.Data)
	m5AssertExactKeys(t, "GET "+path+" data", obj, m5SiteConfigKeys...)
	m5AssertExactKeys(t, "GET "+path+" restaurant", m5JSONObject(t, "GET "+path+" restaurant", obj["restaurant"]), m5RestaurantKeys...)
	for i, rawHour := range m5JSONArray(t, "GET "+path+" openingHours", obj["openingHours"]) {
		label := fmt.Sprintf("GET %s openingHours[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawHour), m5OpeningHourKeys...)
	}
	return m5Unmarshal[m5SiteConfig](t, env.Data, "GET "+path+" data"), obj
}

func m5FetchCategories(t *testing.T, app *m3App, opts ...m3Opt) []m5Category {
	t.Helper()
	path := "/api/v1/menu/categories"
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, "GET "+path+" meta", m5JSONObject(t, "GET "+path+" meta", env.Meta), m5CountMetaKeys...)
	items := m5JSONArray(t, "GET "+path+" data", env.Data)
	categories := make([]m5Category, 0, len(items))
	for i, raw := range items {
		label := fmt.Sprintf("GET %s data[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, raw), m5CategoryKeys...)
		categories = append(categories, m5Unmarshal[m5Category](t, raw, label))
	}
	if got := m5DecodeMeta[m5CountMeta](t, env.Meta); got.Count != len(categories) {
		t.Errorf("GET %s meta.count = %d, want %d", path, got.Count, len(categories))
	}
	return categories
}

func m5FetchPopular(t *testing.T, app *m3App, query url.Values, opts ...m3Opt) []m5PopularItem {
	t.Helper()
	path := m5Path("/api/v1/menu/popular", query)
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, "GET "+path+" meta", m5JSONObject(t, "GET "+path+" meta", env.Meta), m5CountMetaKeys...)
	items := m5JSONArray(t, "GET "+path+" data", env.Data)
	popular := make([]m5PopularItem, 0, len(items))
	for i, raw := range items {
		label := fmt.Sprintf("GET %s data[%d]", path, i)
		obj := m5JSONObject(t, label, raw)
		m5AssertExactKeys(t, label, obj, m5PopularItemKeys...)
		m5AssertExactKeys(t, label+" product", m5JSONObject(t, label+" product", obj["product"]), m5ProductKeys...)
		popular = append(popular, m5Unmarshal[m5PopularItem](t, raw, label))
	}
	if got := m5DecodeMeta[m5CountMeta](t, env.Meta); got.Count != len(popular) {
		t.Errorf("GET %s meta.count = %d, want %d", path, got.Count, len(popular))
	}
	return popular
}

func m5PopularSlugs(items []m5PopularItem) []string {
	slugs := make([]string, 0, len(items))
	for _, item := range items {
		slugs = append(slugs, item.Product.Slug)
	}
	return slugs
}

func m5FetchRecommendations(t *testing.T, app *m3App, query url.Values, opts ...m3Opt) ([]m5Product, json.RawMessage) {
	t.Helper()
	path := m5Path("/api/v1/menu/recommendations", query)
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, "GET "+path+" meta", m5JSONObject(t, "GET "+path+" meta", env.Meta), m5CountMetaKeys...)
	items := m5JSONArray(t, "GET "+path+" data", env.Data)
	products := make([]m5Product, 0, len(items))
	for i, raw := range items {
		label := fmt.Sprintf("GET %s data[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, raw), m5ProductKeys...)
		products = append(products, m5Unmarshal[m5Product](t, raw, label))
	}
	if got := m5DecodeMeta[m5CountMeta](t, env.Meta); got.Count != len(products) {
		t.Errorf("GET %s meta.count = %d, want %d", path, got.Count, len(products))
	}
	return products, env.Data
}

func m5FetchToppings(t *testing.T, app *m3App, opts ...m3Opt) []m5Topping {
	t.Helper()
	path := "/api/v1/menu/toppings"
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data", "meta")
	m5AssertExactKeys(t, "GET "+path+" meta", m5JSONObject(t, "GET "+path+" meta", env.Meta), m5CountMetaKeys...)
	items := m5JSONArray(t, "GET "+path+" data", env.Data)
	toppings := make([]m5Topping, 0, len(items))
	for i, raw := range items {
		label := fmt.Sprintf("GET %s data[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, raw), m5ToppingKeys...)
		toppings = append(toppings, m5Unmarshal[m5Topping](t, raw, label))
	}
	if got := m5DecodeMeta[m5CountMeta](t, env.Meta); got.Count != len(toppings) {
		t.Errorf("GET %s meta.count = %d, want %d", path, got.Count, len(toppings))
	}
	return toppings
}

func m5ToppingSlugs(toppings []m5Topping) []string {
	slugs := make([]string, 0, len(toppings))
	for _, topping := range toppings {
		slugs = append(slugs, topping.Slug)
	}
	return slugs
}

func m5FetchOptions(t *testing.T, app *m3App, opts ...m3Opt) (m5Customization, map[string]json.RawMessage) {
	t.Helper()
	path := "/api/v1/menu/options"
	w := m5GetOK(t, app, path, opts...)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET "+path+" envelope", top, "data")
	obj := m5JSONObject(t, "GET "+path+" data", env.Data)
	m5AssertExactKeys(t, "GET "+path+" data", obj, "sizes", "crusts")
	for i, rawSize := range m5JSONArray(t, "GET "+path+" sizes", obj["sizes"]) {
		label := fmt.Sprintf("GET %s sizes[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawSize), m5OptionKeys...)
	}
	for i, rawCrust := range m5JSONArray(t, "GET "+path+" crusts", obj["crusts"]) {
		label := fmt.Sprintf("GET %s crusts[%d]", path, i)
		m5AssertExactKeys(t, label, m5JSONObject(t, label, rawCrust), m5OptionKeys...)
	}
	var decoded struct {
		Sizes  []m5SizeOption  `json:"sizes"`
		Crusts []m5CrustOption `json:"crusts"`
	}
	if err := json.Unmarshal(env.Data, &decoded); err != nil {
		t.Fatalf("GET %s data: decode: %v (body=%q)", path, err, w.Body.String())
	}
	return m5Customization{Sizes: decoded.Sizes, Crusts: decoded.Crusts}, obj
}
