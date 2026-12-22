package tests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestM5MenuPopularAllAndDiets(t *testing.T) {
	app := newM5App(t)

	type wantItem struct {
		rank int
		tag  string
		slug string
	}
	wantAll := []wantItem{
		{1, "Bestseller", "margherita"},
		{2, "Bestseller", "pepperoni"},
		{3, "Veg favourite", "farmhouse"}, //nolint:misspell // seeded tag uses British spelling
		{4, "Chef's pick", "four-cheese"},
		{5, "Smoky favourite", "bbq-chicken"}, //nolint:misspell // seeded tag uses British spelling
		{6, "Chef's pick", "paneer-tikka"},
	}

	assertPopular := func(label string, items []m5PopularItem, want []wantItem) {
		t.Helper()
		if len(items) != len(want) {
			t.Fatalf("%s length = %d, want %d (slugs=%v)", label, len(items), len(want), m5PopularSlugs(items))
		}
		for i, w := range want {
			got := items[i]
			if got.Rank != w.rank || got.Tag != w.tag || got.Product.Slug != w.slug {
				t.Errorf("%s[%d] = rank%d tag%q slug%q, want rank%d tag%q slug%q", label, i, got.Rank, got.Tag, got.Product.Slug, w.rank, w.tag, w.slug)
			}
			if got.Product.PopularRank == nil || *got.Product.PopularRank != w.rank {
				t.Errorf("%s[%d] (%s) product.popularRank = %v, want %d", label, i, w.slug, got.Product.PopularRank, w.rank)
			}
			if got.Product.PopularTag == nil || *got.Product.PopularTag != w.tag {
				t.Errorf("%s[%d] (%s) product.popularTag = %v, want %q", label, i, w.slug, got.Product.PopularTag, w.tag)
			}
			if !got.Product.IsPopular || !got.Product.IsAvailable {
				t.Errorf("%s[%d] (%s) isPopular/isAvailable = %t/%t, want true/true", label, i, w.slug, got.Product.IsPopular, got.Product.IsAvailable)
			}
		}
	}

	assertPopular("popular default (no diet)", m5FetchPopular(t, app, url.Values{}), wantAll)
	assertPopular("popular diet=all", m5FetchPopular(t, app, url.Values{"diet": {"all"}}), wantAll)
	assertPopular("popular diet=veg", m5FetchPopular(t, app, url.Values{"diet": {"veg"}}), []wantItem{
		{1, "Bestseller", "margherita"},
		{3, "Veg favourite", "farmhouse"}, //nolint:misspell // seeded tag uses British spelling
		{4, "Chef's pick", "four-cheese"},
		{6, "Chef's pick", "paneer-tikka"},
	})
	assertPopular("popular diet=non-veg", m5FetchPopular(t, app, url.Values{"diet": {"non-veg"}}), []wantItem{
		{2, "Bestseller", "pepperoni"},
		{5, "Smoky favourite", "bbq-chicken"}, //nolint:misspell // seeded tag uses British spelling
	})
}

func TestM5MenuPopularUnavailableAndDeletedSkipped(t *testing.T) {
	app := newM5App(t)

	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepperoni'`)
	m5BumpCatalogVersion(t, app)
	items := m5FetchPopular(t, app, url.Values{"diet": {"all"}})
	m5AssertStringsEqual(t, "popular slugs with pepperoni unavailable", m5PopularSlugs(items),
		[]string{"margherita", "farmhouse", "four-cheese", "bbq-chicken", "paneer-tikka"})

	m5Exec(t, app, `UPDATE products SET deleted_at = now() WHERE slug = 'farmhouse'`)
	m5BumpCatalogVersion(t, app)
	items = m5FetchPopular(t, app, url.Values{"diet": {"all"}})
	m5AssertStringsEqual(t, "popular slugs with farmhouse deleted", m5PopularSlugs(items),
		[]string{"margherita", "four-cheese", "bbq-chicken", "paneer-tikka"})
}

func TestM5MenuPopularInvalidDiet(t *testing.T) {
	app := newM5App(t)
	for _, diet := range []string{"vegan", "VEG", "nonveg"} {
		path := "/api/v1/menu/popular?" + url.Values{"diet": {diet}}.Encode()
		w := m5Get(t, app, path)
		m3ExpectError(t, w, http.StatusBadRequest, "VALIDATION_ERROR")
	}
}

var m5WantRecommendations = []string{"farmhouse", "four-cheese", "bbq-chicken", "veggie-supreme", "hawaiian", "mexican-fiesta"}

func TestM5MenuRecommendationsDefaultOrderAndDeterministic(t *testing.T) {
	app := newM5App(t)

	first, firstRaw := m5FetchRecommendations(t, app, url.Values{})
	m5AssertStringsEqual(t, "recommendations default slugs", m5ProductSlugs(first), m5WantRecommendations)
	for _, product := range first {
		if !product.IsRecommended || !product.IsAvailable {
			t.Errorf("recommendation %q isRecommended/isAvailable = %t/%t, want true/true", product.Slug, product.IsRecommended, product.IsAvailable)
		}
	}

	// Repeated calls are byte-identical (deterministic ordering).
	second, secondRaw := m5FetchRecommendations(t, app, url.Values{})
	m5AssertStringsEqual(t, "recommendations second call slugs", m5ProductSlugs(second), m5WantRecommendations)
	if string(firstRaw) != string(secondRaw) {
		t.Errorf("repeated recommendations differ:\nfirst:  %s\nsecond: %s", firstRaw, secondRaw)
	}
}

func TestM5MenuRecommendationsExclude(t *testing.T) {
	app := newM5App(t)
	withoutTwo := []string{"farmhouse", "four-cheese", "hawaiian", "mexican-fiesta"}

	// Comma-separated slugs.
	products, _ := m5FetchRecommendations(t, app, url.Values{"exclude": {"veggie-supreme,bbq-chicken"}})
	m5AssertStringsEqual(t, "exclude=veggie-supreme,bbq-chicken", m5ProductSlugs(products), withoutTwo)

	// Repeated exclude parameters behave identically.
	products, _ = m5FetchRecommendations(t, app, url.Values{
		"exclude": {"veggie-supreme", "bbq-chicken"},
	})
	m5AssertStringsEqual(t, "repeated exclude params", m5ProductSlugs(products), withoutTwo)

	// Whitespace trimmed, empty segments ignored.
	products, _ = m5FetchRecommendations(t, app, url.Values{"exclude": {" veggie-supreme , ,bbq-chicken "}})
	m5AssertStringsEqual(t, "exclude with spaces/empties", m5ProductSlugs(products), withoutTwo)

	// Unknown slugs are ignored.
	products, _ = m5FetchRecommendations(t, app, url.Values{"exclude": {"no-such-slug,also-unknown"}})
	m5AssertStringsEqual(t, "exclude unknown slugs", m5ProductSlugs(products), m5WantRecommendations)

	// Exclusion by UUID, case-insensitive (upper-case hex).
	farmhouseID := m5ProductID(t, app, "farmhouse")
	products, _ = m5FetchRecommendations(t, app, url.Values{"exclude": {strings.ToUpper(farmhouseID.String())}})
	m5AssertStringsEqual(t, "exclude farmhouse by uppercase UUID", m5ProductSlugs(products),
		[]string{"four-cheese", "bbq-chicken", "veggie-supreme", "hawaiian", "mexican-fiesta"})

	// Excluding every candidate yields a non-null empty array with count 0.
	all := strings.Join(m5WantRecommendations, ",")
	products, raw := m5FetchRecommendations(t, app, url.Values{"exclude": {all}})
	if len(products) != 0 {
		t.Errorf("exclude-all recommendations = %v, want []", m5ProductSlugs(products))
	}
	m5AssertEmptyJSONArray(t, "exclude-all data", raw)
}

func TestM5MenuRecommendationsLimit(t *testing.T) {
	app := newM5App(t)

	one, _ := m5FetchRecommendations(t, app, url.Values{"limit": {"1"}})
	m5AssertStringsEqual(t, "recommendations limit=1", m5ProductSlugs(one), []string{"farmhouse"})

	three, _ := m5FetchRecommendations(t, app, url.Values{"limit": {"3"}})
	m5AssertStringsEqual(t, "recommendations limit=3", m5ProductSlugs(three), m5WantRecommendations[:3])

	// limit=12 is the maximum allowed; only 6 seeded candidates exist.
	twelve, _ := m5FetchRecommendations(t, app, url.Values{"limit": {"12"}})
	m5AssertStringsEqual(t, "recommendations limit=12", m5ProductSlugs(twelve), m5WantRecommendations)

	for _, bad := range []string{"0", "13", "abc", "-1"} {
		path := "/api/v1/menu/recommendations?" + url.Values{"limit": {bad}}.Encode()
		w := m5Get(t, app, path)
		m3ExpectError(t, w, http.StatusBadRequest, "VALIDATION_ERROR")
	}
}

func TestM5MenuRecommendationsUnavailableAndDeletedOmitted(t *testing.T) {
	app := newM5App(t)

	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'four-cheese'`)
	m5BumpCatalogVersion(t, app)
	products, _ := m5FetchRecommendations(t, app, url.Values{})
	m5AssertStringsEqual(t, "recommendations with four-cheese unavailable", m5ProductSlugs(products),
		[]string{"farmhouse", "bbq-chicken", "veggie-supreme", "hawaiian", "mexican-fiesta"})

	m5Exec(t, app, `UPDATE products SET deleted_at = now() WHERE slug = 'bbq-chicken'`)
	m5BumpCatalogVersion(t, app)
	products, _ = m5FetchRecommendations(t, app, url.Values{})
	m5AssertStringsEqual(t, "recommendations with bbq-chicken deleted", m5ProductSlugs(products),
		[]string{"farmhouse", "veggie-supreme", "hawaiian", "mexican-fiesta"})
}
