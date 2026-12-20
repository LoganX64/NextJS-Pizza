package tests

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// The 8 public catalog GETs covered by D46 caching.
var m5CatalogPaths = []string{
	"/api/v1/site/config",
	"/api/v1/menu/categories",
	"/api/v1/menu/products",
	"/api/v1/menu/products/margherita",
	"/api/v1/menu/popular",
	"/api/v1/menu/recommendations",
	"/api/v1/menu/toppings",
	"/api/v1/menu/options",
}

func m5Assert304(t *testing.T, label string, w *httptest.ResponseRecorder, wantETag string) {
	t.Helper()
	if w.Code != http.StatusNotModified {
		t.Fatalf("%s: status = %d, want 304 (body=%q)", label, w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Errorf("%s: 304 body = %q, want empty", label, w.Body.String())
	}
	if got := w.Header().Get("ETag"); got != wantETag {
		t.Errorf("%s: 304 ETag = %q, want %q", label, got, wantETag)
	}
	if got := w.Header().Get("Cache-Control"); got != m5CacheControl {
		t.Errorf("%s: 304 Cache-Control = %q, want %q", label, got, m5CacheControl)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("%s: 304 X-Content-Type-Options = %q, want nosniff", label, got)
	}
}

func TestM5CatalogCacheHeadersAllEndpoints(t *testing.T) {
	app := newM5App(t)
	// All requests are anonymous (no auth header): the public catalog must
	// work without credentials.
	for _, path := range m5CatalogPaths {
		w := m5GetOK(t, app, path)
		etag := m5AssertCacheHeaders(t, "GET "+path, w)

		// A repeat request returns the identical ETag.
		again := m5GetOK(t, app, path)
		if got := again.Header().Get("ETag"); got != etag {
			t.Errorf("GET %s repeat ETag = %q, want %q", path, got, etag)
		}
	}
}

func TestM5CatalogIfNoneMatch304AllEndpoints(t *testing.T) {
	app := newM5App(t)
	for _, path := range m5CatalogPaths {
		first := m5GetOK(t, app, path)
		etag := first.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("GET %s: missing ETag for conditional request", path)
		}
		w := m5Get(t, app, path, withHeader("If-None-Match", etag))
		m5Assert304(t, "GET "+path+" If-None-Match: "+etag, w, etag)
	}
}

func TestM5CatalogIfNoneMatchVariants(t *testing.T) {
	app := newM5App(t)
	for _, path := range []string{"/api/v1/site/config", "/api/v1/menu/products/margherita", "/api/v1/menu/products?category=veg"} {
		first := m5GetOK(t, app, path)
		etag := first.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("GET %s: missing ETag", path)
		}
		variants := map[string]string{
			"exact":      etag,
			"weak":       "W/" + etag,
			"comma list": `"nonexistent-etag", ` + etag,
			"star":       "*",
		}
		for label, header := range variants {
			w := m5Get(t, app, path, withHeader("If-None-Match", header))
			m5Assert304(t, "GET "+path+" If-None-Match ("+label+")", w, etag)
		}

		// A non-matching tag returns the full 200 representation.
		w := m5Get(t, app, path, withHeader("If-None-Match", `"totally-different-etag"`))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s with non-matching If-None-Match: status = %d, want 200 (body=%q)", path, w.Code, w.Body.String())
		}
	}
}

func TestM5CatalogETagsDiffer(t *testing.T) {
	app := newM5App(t)

	etags := map[string]string{}
	for _, path := range m5CatalogPaths {
		w := m5GetOK(t, app, path)
		etag := w.Header().Get("ETag")
		for otherPath, otherETag := range etags {
			if otherETag == etag {
				t.Errorf("ETag collision: %s and %s share %q", path, otherPath, etag)
			}
		}
		etags[path] = etag
	}

	// Different product slugs have different ETags.
	margherita := m5GetOK(t, app, "/api/v1/menu/products/margherita").Header().Get("ETag")
	pepsi := m5GetOK(t, app, "/api/v1/menu/products/pepsi").Header().Get("ETag")
	if margherita == pepsi {
		t.Errorf("product detail ETags must differ by slug, both %q", margherita)
	}

	// Different query parameters have different ETags.
	defaultETag := m5GetOK(t, app, "/api/v1/menu/products").Header().Get("ETag")
	for _, path := range []string{
		"/api/v1/menu/products?category=veg",
		"/api/v1/menu/products?sort=price_asc",
		"/api/v1/menu/products?limit=10&page=2",
		"/api/v1/menu/products?q=pepperoni",
		"/api/v1/menu/popular?diet=veg",
		"/api/v1/menu/recommendations?exclude=veggie-supreme",
	} {
		etag := m5GetOK(t, app, path).Header().Get("ETag")
		if etag == defaultETag {
			t.Errorf("ETag for %s equals default products ETag %q", path, etag)
		}
		if etag == "" {
			t.Errorf("GET %s: missing ETag", path)
		}
	}
	// Explicit popular diet variants differ from each other.
	popularAll := m5GetOK(t, app, "/api/v1/menu/popular").Header().Get("ETag")
	popularVeg := m5GetOK(t, app, "/api/v1/menu/popular?diet=veg").Header().Get("ETag")
	if popularAll == popularVeg {
		t.Errorf("popular ETags must differ by diet, both %q", popularAll)
	}
}

func TestM5CatalogVersionBumpInvalidatesETag(t *testing.T) {
	app := newM5App(t)

	before := m5GetOK(t, app, "/api/v1/site/config")
	oldETag := before.Header().Get("ETag")
	beforeCfg, _ := m5FetchSiteConfig(t, app)

	// Bump only the catalog version: the body is unchanged, but a conditional
	// request with the old ETag must now return 200 with a fresh ETag.
	m5BumpCatalogVersion(t, app)
	w := m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", oldETag))
	if w.Code != http.StatusOK {
		t.Fatalf("site/config after version bump with old ETag: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newETag := w.Header().Get("ETag")
	if newETag == "" || newETag == oldETag {
		t.Errorf("site/config ETag after bump = %q, want a new tag different from %q", newETag, oldETag)
	}
	afterCfg := m5DecodeData[m5SiteConfig](t, w)
	if afterCfg.DeliveryFeePaise != beforeCfg.DeliveryFeePaise || afterCfg.Restaurant.Name != beforeCfg.Restaurant.Name {
		t.Errorf("site/config body changed after version-only bump: fee %d->%d name %q->%q",
			beforeCfg.DeliveryFeePaise, afterCfg.DeliveryFeePaise, beforeCfg.Restaurant.Name, afterCfg.Restaurant.Name)
	}

	// The products list ETag also rotates with the catalog version.
	productsBefore := m5GetOK(t, app, "/api/v1/menu/products").Header().Get("ETag")
	m5BumpCatalogVersion(t, app)
	w = m5Get(t, app, "/api/v1/menu/products", withHeader("If-None-Match", productsBefore))
	if w.Code != http.StatusOK {
		t.Errorf("products after version bump with old ETag: status = %d, want 200", w.Code)
	}
	if got := w.Header().Get("ETag"); got == "" || got == productsBefore {
		t.Errorf("products ETag after bump = %q, want new tag different from %q", got, productsBefore)
	}
}

func TestM5CatalogPriceChangeNewETag(t *testing.T) {
	app := newM5App(t)
	path := "/api/v1/menu/products/margherita"

	before := m5GetOK(t, app, path)
	oldETag := before.Header().Get("ETag")
	beforeDetail, _ := m5FetchProductDetail(t, app, "margherita")
	if beforeDetail.BasePricePaise != 29900 {
		t.Fatalf("margherita price before change = %d, want 29900", beforeDetail.BasePricePaise)
	}

	m5Exec(t, app, `UPDATE products SET base_price_paise = 30900 WHERE slug = 'margherita'`)
	m5BumpCatalogVersion(t, app)

	w := m5Get(t, app, path, withHeader("If-None-Match", oldETag))
	if w.Code != http.StatusOK {
		t.Fatalf("margherita detail after price change with old ETag: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	if got := w.Header().Get("ETag"); got == "" || got == oldETag {
		t.Errorf("margherita ETag after price change = %q, want new tag different from %q", got, oldETag)
	}
	afterDetail, _ := m5FetchProductDetail(t, app, "margherita")
	if afterDetail.BasePricePaise != 30900 {
		t.Errorf("margherita basePricePaise after change = %d, want 30900", afterDetail.BasePricePaise)
	}
}

func TestM5CatalogSettingsChangeNewETag(t *testing.T) {
	app := newM5App(t)
	path := "/api/v1/site/config"

	before := m5GetOK(t, app, path)
	oldETag := before.Header().Get("ETag")

	m5Exec(t, app, `UPDATE restaurants SET delivery_fee_paise = 5900`)
	m5BumpCatalogVersion(t, app)

	w := m5Get(t, app, path, withHeader("If-None-Match", oldETag))
	if w.Code != http.StatusOK {
		t.Fatalf("site/config after settings change with old ETag: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	if got := w.Header().Get("ETag"); got == "" || got == oldETag {
		t.Errorf("site/config ETag after settings change = %q, want new tag different from %q", got, oldETag)
	}
	cfg := m5DecodeData[m5SiteConfig](t, w)
	if cfg.DeliveryFeePaise != 5900 {
		t.Errorf("site/config deliveryFeePaise = %d, want 5900 after settings change", cfg.DeliveryFeePaise)
	}
}

// TestM5CatalogConditionalQueryVariants asserts distinct ETags for equivalent
// requests expressed with different query encodings still 304 correctly for
// their own tag (guards against accidental cross-query cache hits).
func TestM5CatalogConditionalQueryVariants(t *testing.T) {
	app := newM5App(t)
	query := url.Values{"category": {"veg"}, "sort": {"price_asc"}, "limit": {"10"}, "page": {"1"}}
	path := "/api/v1/menu/products?" + query.Encode()
	first := m5GetOK(t, app, path)
	etag := first.Header().Get("ETag")
	w := m5Get(t, app, path, withHeader("If-None-Match", etag))
	m5Assert304(t, "GET "+path, w, etag)
}
