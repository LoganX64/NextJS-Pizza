package tests

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestM5MenuCategoriesSeeded(t *testing.T) {
	app := newM5App(t)
	categories := m5FetchCategories(t, app) // exact keys + meta.count asserted in helper

	want := []struct {
		slug, name, kind, image string
	}{
		{"all", "All", "dynamic", "/icons/category/all.png"},
		{"classic", "Classic", "curated", "/icons/category/classic.png"},
		{"veg", "Veg Pizza", "dynamic", "/icons/category/veg.png"},
		{"non-veg", "Non-Veg", "dynamic", "/icons/category/non-veg.png"},
		{"special", "Special", "curated", "/icons/category/special.png"},
		{"beverages", "Beverages", "dynamic", "/icons/orange-juice.png"},
		{"desserts", "Desserts", "dynamic", "/icons/cheesecake.png"},
	}
	if len(categories) != len(want) {
		t.Fatalf("categories length = %d, want 7", len(categories))
	}
	for i, w := range want {
		got := categories[i]
		if got.Slug != w.slug || got.Name != w.name || got.Kind != w.kind || got.SortOrder != i || !got.IsActive {
			t.Errorf("categories[%d] = slug=%q name=%q kind=%q sortOrder=%d isActive=%t, want %q/%q/%q/%d/true",
				i, got.Slug, got.Name, got.Kind, got.SortOrder, got.IsActive, w.slug, w.name, w.kind, i)
		}
		if got.ImageURL == nil || *got.ImageURL != w.image {
			t.Errorf("categories[%d] (%s) imageUrl = %v, want %q", i, w.slug, got.ImageURL, w.image)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("categories[%d] (%s) id %q is not a UUID: %v", i, w.slug, got.ID, err)
		}
	}
}

func TestM5MenuCategoriesInactiveOmitted(t *testing.T) {
	app := newM5App(t)
	m5Exec(t, app, `UPDATE categories SET is_active = false WHERE slug = 'desserts'`)
	m5BumpCatalogVersion(t, app)

	categories := m5FetchCategories(t, app)
	slugs := make([]string, 0, len(categories))
	for _, category := range categories {
		slugs = append(slugs, category.Slug)
		if category.Slug == "desserts" {
			t.Errorf("inactive category desserts must be omitted")
		}
	}
	m5AssertStringsEqual(t, "active category slugs after deactivating desserts", slugs,
		[]string{"all", "classic", "veg", "non-veg", "special", "beverages"})
}

func TestM5MenuProductsDefaultsAndKeys(t *testing.T) {
	app := newM5App(t)
	result := m5FetchProducts(t, app, url.Values{}) // envelope/meta/per-product exact keys in helper

	if got, want := result.Meta, (m5PageMeta{Page: 1, Limit: 50, Total: 26, TotalPages: 1}); got != want {
		t.Errorf("default meta = %+v, want %+v", got, want)
	}
	if len(result.Products) != 26 {
		t.Fatalf("default products length = %d, want 26", len(result.Products))
	}

	// Nullable fields must be present with null (exact-key helper already
	// asserts presence; here assert the null/value semantics).
	pepsi := m5FindProduct(t, result.Products, "pepsi")
	if pepsi.IsVeg != nil || pepsi.Shape != nil || pepsi.PopularRank != nil || pepsi.PopularTag != nil || pepsi.RecommendationRank != nil {
		t.Errorf("pepsi nullable fields must be null: isVeg=%v shape=%v popularRank=%v popularTag=%v recRank=%v",
			pepsi.IsVeg, pepsi.Shape, pepsi.PopularRank, pepsi.PopularTag, pepsi.RecommendationRank)
	}
	if pepsi.CategoryType != "beverage" || pepsi.BasePricePaise != 6000 {
		t.Errorf("pepsi categoryType/price = %q/%d, want beverage/6000", pepsi.CategoryType, pepsi.BasePricePaise)
	}

	margherita := m5FindProduct(t, result.Products, "margherita")
	if margherita.IsVeg == nil || !*margherita.IsVeg || margherita.Shape == nil || *margherita.Shape != "round" {
		t.Errorf("margherita isVeg/shape = %v/%v, want true/round", margherita.IsVeg, margherita.Shape)
	}
	if !margherita.IsPopular || margherita.PopularRank == nil || *margherita.PopularRank != 1 ||
		margherita.PopularTag == nil || *margherita.PopularTag != "Bestseller" {
		t.Errorf("margherita popular fields = %t/%v/%v, want true/1/Bestseller", margherita.IsPopular, margherita.PopularRank, margherita.PopularTag)
	}
	if margherita.BasePricePaise != 29900 || margherita.CategoryType != "pizza" || !margherita.IsAvailable {
		t.Errorf("margherita price/category/available = %d/%q/%t, want 29900/pizza/true", margherita.BasePricePaise, margherita.CategoryType, margherita.IsAvailable)
	}
	for _, product := range result.Products {
		if _, err := uuid.Parse(product.ID); err != nil {
			t.Errorf("product %q id %q is not a UUID: %v", product.Slug, product.ID, err)
		}
	}
}

func TestM5MenuProductsCategoryCounts(t *testing.T) {
	app := newM5App(t)
	cases := []struct {
		category string
		want     []string
	}{
		{"all", []string{"margherita", "pepperoni", "farmhouse", "veggie-supreme", "bbq-chicken", "chicken-tikka", "paneer-tikka", "four-cheese", "hawaiian", "mexican-fiesta", "sicilian", "marinara", "diavola", "pesto-chicken", "corn-cheese", "mushroom-delight", "pepsi", "lemonade", "iced-tea", "orange-juice", "chocolate-shake", "sparkling-water", "chocolate-sundae", "chocolate-lava-cake", "fruit-tart", "strawberry-cheesecake"}},
		{"classic", []string{"margherita", "pepperoni", "farmhouse", "four-cheese", "hawaiian", "sicilian"}},
		{"special", []string{"margherita", "pepperoni", "bbq-chicken", "paneer-tikka", "veggie-supreme", "pesto-chicken"}},
		{"veg", []string{"margherita", "farmhouse", "veggie-supreme", "paneer-tikka", "four-cheese", "sicilian", "marinara", "corn-cheese", "mushroom-delight", "mexican-fiesta"}},
		{"non-veg", []string{"pepperoni", "bbq-chicken", "chicken-tikka", "hawaiian", "diavola", "pesto-chicken"}},
		{"beverages", []string{"pepsi", "lemonade", "iced-tea", "orange-juice", "chocolate-shake", "sparkling-water"}},
		{"desserts", []string{"chocolate-sundae", "chocolate-lava-cake", "fruit-tart", "strawberry-cheesecake"}},
	}
	for _, tc := range cases {
		result := m5FetchProducts(t, app, url.Values{"category": {tc.category}})
		label := fmt.Sprintf("category=%s", tc.category)
		if result.Meta.Total != len(tc.want) || result.Meta.Page != 1 || result.Meta.Limit != 50 || result.Meta.TotalPages != 1 {
			t.Errorf("%s meta = %+v, want page1 limit50 total%d totalPages1", label, result.Meta, len(tc.want))
		}
		if len(result.Products) != len(tc.want) {
			t.Errorf("%s products length = %d, want %d (%v)", label, len(result.Products), len(tc.want), m5ProductSlugs(result.Products))
			continue
		}
		m5AssertSlugSetEqual(t, label+" slugs", m5ProductSlugs(result.Products), tc.want)
	}
}

func TestM5MenuProductsSortPopular(t *testing.T) {
	app := newM5App(t)
	result := m5FetchProducts(t, app, url.Values{"sort": {"popular"}})
	want := []string{
		// Popular first, by popularRank asc.
		"margherita", "pepperoni", "farmhouse", "four-cheese", "bbq-chicken", "paneer-tikka",
		// Then non-popular by sortOrder asc.
		"veggie-supreme", "chicken-tikka", "hawaiian", "mexican-fiesta", "sicilian", "marinara",
		"diavola", "pesto-chicken", "corn-cheese", "mushroom-delight", "pepsi", "lemonade",
		"iced-tea", "orange-juice", "chocolate-shake", "sparkling-water", "chocolate-sundae",
		"chocolate-lava-cake", "fruit-tart", "strawberry-cheesecake",
	}
	m5AssertStringsEqual(t, "sort=popular slugs", m5ProductSlugs(result.Products), want)
}

func TestM5MenuProductsSortPriceAsc(t *testing.T) {
	app := newM5App(t)
	result := m5FetchProducts(t, app, url.Values{"sort": {"price_asc"}})
	want := []string{
		"pepsi", "sparkling-water", "lemonade", "iced-tea", "orange-juice", "chocolate-shake",
		"chocolate-sundae", "chocolate-lava-cake", "fruit-tart", "strawberry-cheesecake",
		"marinara", "margherita", "corn-cheese", "farmhouse", "mushroom-delight", "sicilian",
		"veggie-supreme", "hawaiian", "pepperoni", // 39900 tie broken by name asc
		"mexican-fiesta", "paneer-tikka", "bbq-chicken", "chicken-tikka", "diavola", // 45900 tie by name
		"pesto-chicken", "four-cheese",
	}
	m5AssertStringsEqual(t, "sort=price_asc slugs", m5ProductSlugs(result.Products), want)

	firstPrices := []int64{6000, 7000, 8000, 9000, 10000, 12000, 14900}
	for i, wantPrice := range firstPrices {
		if got := result.Products[i].BasePricePaise; got != wantPrice {
			t.Errorf("price_asc[%d] (%s) price = %d, want %d", i, result.Products[i].Slug, got, wantPrice)
		}
	}
	for i := 1; i < len(result.Products); i++ {
		if result.Products[i].BasePricePaise < result.Products[i-1].BasePricePaise {
			t.Errorf("price_asc not non-decreasing at %d: %s(%d) after %s(%d)", i,
				result.Products[i].Slug, result.Products[i].BasePricePaise,
				result.Products[i-1].Slug, result.Products[i-1].BasePricePaise)
		}
	}
}

func TestM5MenuProductsSortPriceDesc(t *testing.T) {
	app := newM5App(t)
	result := m5FetchProducts(t, app, url.Values{"sort": {"price_desc"}})
	if len(result.Products) != 26 {
		t.Fatalf("price_desc products = %d, want 26", len(result.Products))
	}
	// Highest prices first; equal prices keep name-asc tiebreak.
	wantFirst := []string{"four-cheese", "pesto-chicken", "chicken-tikka", "diavola", "bbq-chicken"}
	m5AssertStringsEqual(t, "price_desc first slugs", m5ProductSlugs(result.Products)[:len(wantFirst)], wantFirst)
	if last := result.Products[len(result.Products)-1]; last.Slug != "pepsi" || last.BasePricePaise != 6000 {
		t.Errorf("price_desc last = %s(%d), want pepsi(6000)", last.Slug, last.BasePricePaise)
	}
	for i := 1; i < len(result.Products); i++ {
		if result.Products[i].BasePricePaise > result.Products[i-1].BasePricePaise {
			t.Errorf("price_desc not non-increasing at %d: %s(%d) after %s(%d)", i,
				result.Products[i].Slug, result.Products[i].BasePricePaise,
				result.Products[i-1].Slug, result.Products[i-1].BasePricePaise)
		}
	}
}

func TestM5MenuProductsSortName(t *testing.T) {
	app := newM5App(t)
	result := m5FetchProducts(t, app, url.Values{"sort": {"name"}})
	want := []string{
		"bbq-chicken", "chicken-tikka", "chocolate-lava-cake", "chocolate-shake", "chocolate-sundae",
		"corn-cheese", "diavola", "farmhouse", "four-cheese", "fruit-tart", "hawaiian", "iced-tea",
		"lemonade", "margherita", "marinara", "mexican-fiesta", "mushroom-delight", "orange-juice",
		"paneer-tikka", "pepperoni", "pepsi", "pesto-chicken", "sicilian", "sparkling-water",
		"strawberry-cheesecake", "veggie-supreme",
	}
	m5AssertStringsEqual(t, "sort=name slugs (case-insensitive)", m5ProductSlugs(result.Products), want)
}

func TestM5MenuProductsDietFilters(t *testing.T) {
	app := newM5App(t)

	veg := m5FetchProducts(t, app, url.Values{"diet": {"veg"}})
	if veg.Meta.Total != 14 || len(veg.Products) != 14 {
		t.Errorf("diet=veg total/len = %d/%d, want 14", veg.Meta.Total, len(veg.Products))
	}
	m5AssertSlugSetEqual(t, "diet=veg slugs", m5ProductSlugs(veg.Products), []string{
		"margherita", "farmhouse", "veggie-supreme", "paneer-tikka", "four-cheese", "sicilian",
		"marinara", "corn-cheese", "mushroom-delight", "mexican-fiesta",
		"chocolate-sundae", "chocolate-lava-cake", "fruit-tart", "strawberry-cheesecake",
	})
	for _, product := range veg.Products {
		if product.IsVeg == nil || !*product.IsVeg {
			t.Errorf("diet=veg returned non-veg/null product %q", product.Slug)
		}
	}

	nonVeg := m5FetchProducts(t, app, url.Values{"diet": {"non-veg"}})
	if nonVeg.Meta.Total != 6 || len(nonVeg.Products) != 6 {
		t.Errorf("diet=non-veg total/len = %d/%d, want 6", nonVeg.Meta.Total, len(nonVeg.Products))
	}
	m5AssertSlugSetEqual(t, "diet=non-veg slugs", m5ProductSlugs(nonVeg.Products),
		[]string{"pepperoni", "bbq-chicken", "chicken-tikka", "hawaiian", "diavola", "pesto-chicken"})

	empty := m5FetchProducts(t, app, url.Values{"category": {"veg"}, "diet": {"non-veg"}})
	if len(empty.Products) != 0 || empty.Meta != (m5PageMeta{Page: 1, Limit: 50, Total: 0, TotalPages: 0}) {
		t.Errorf("category=veg&diet=non-veg = len%d meta%+v, want empty {1 50 0 0}", len(empty.Products), empty.Meta)
	}
	m5AssertEmptyJSONArray(t, "category=veg&diet=non-veg data", empty.DataRaw)
}

func TestM5MenuProductsSearch(t *testing.T) {
	app := newM5App(t)

	pepperoni := m5FetchProducts(t, app, url.Values{"q": {"pepperoni"}})
	m5AssertStringsEqual(t, "q=pepperoni slugs", m5ProductSlugs(pepperoni.Products), []string{"pepperoni"})

	// Uppercase query must match descriptions case-insensitively.
	mozzarella := m5FetchProducts(t, app, url.Values{"q": {"MOZZARELLA"}})
	m5AssertSlugSetEqual(t, "q=MOZZARELLA slugs", m5ProductSlugs(mozzarella.Products), []string{
		"margherita", "pepperoni", "bbq-chicken", "four-cheese", "hawaiian",
		"diavola", "pesto-chicken", "corn-cheese", "mushroom-delight",
	})

	// Surrounding whitespace is trimmed before matching.
	trimmed := m5FetchProducts(t, app, url.Values{"q": {"  pepperoni  "}})
	m5AssertStringsEqual(t, "q='  pepperoni  ' slugs", m5ProductSlugs(trimmed.Products), []string{"pepperoni"})

	// Exactly 120 characters is valid (and simply matches nothing).
	longOK := m5FetchProducts(t, app, url.Values{"q": {strings.Repeat("a", 120)}})
	if longOK.Meta.Total != 0 || len(longOK.Products) != 0 {
		t.Errorf("q=120 chars total/len = %d/%d, want 0", longOK.Meta.Total, len(longOK.Products))
	}
}

func TestM5MenuProductsSearchValidation(t *testing.T) {
	app := newM5App(t)
	cases := map[string]string{
		"1-char q":      "x",
		"whitespace q":  "   ",
		"121-char q":    strings.Repeat("a", 121),
		"padded 1-char": "  x  ",
	}
	for label, q := range cases {
		path := "/api/v1/menu/products?" + url.Values{"q": {q}}.Encode()
		w := m5Get(t, app, path)
		m3ExpectError(t, w, 400, "VALIDATION_ERROR")
		_ = label
	}
}

func TestM5MenuProductsAvailabilityFilter(t *testing.T) {
	app := newM5App(t)
	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'marinara'`)
	m5BumpCatalogVersion(t, app)

	def := m5FetchProducts(t, app, url.Values{})
	if def.Meta.Total != 25 {
		t.Errorf("default (availableOnly=true) total = %d, want 25", def.Meta.Total)
	}
	for _, product := range def.Products {
		if product.Slug == "marinara" || !product.IsAvailable {
			t.Errorf("default list must omit unavailable marinara, found %q available=%t", product.Slug, product.IsAvailable)
		}
	}

	explicit := m5FetchProducts(t, app, url.Values{"availableOnly": {"true"}})
	if explicit.Meta.Total != 25 {
		t.Errorf("availableOnly=true total = %d, want 25", explicit.Meta.Total)
	}

	all := m5FetchProducts(t, app, url.Values{"availableOnly": {"false"}})
	if all.Meta.Total != 26 {
		t.Fatalf("availableOnly=false total = %d, want 26", all.Meta.Total)
	}
	marinara := m5FindProduct(t, all.Products, "marinara")
	if marinara.IsAvailable {
		t.Errorf("marinara isAvailable = true, want false in availableOnly=false list")
	}

	w := m5Get(t, app, "/api/v1/menu/products?availableOnly=not-a-bool")
	m3ExpectError(t, w, 400, "VALIDATION_ERROR")
}

func TestM5MenuProductsValidation(t *testing.T) {
	app := newM5App(t)
	invalid := []struct {
		label string
		query url.Values
	}{
		{"unknown category", url.Values{"category": {"no-such-category"}}},
		{"invalid diet", url.Values{"diet": {"vegan"}}},
		{"diet=all not allowed on products", url.Values{"diet": {"all"}}},
		{"invalid sort", url.Values{"sort": {"cheapest"}}},
		{"page=0", url.Values{"page": {"0"}}},
		{"page=-1", url.Values{"page": {"-1"}}},
		{"page=abc", url.Values{"page": {"abc"}}},
		{"limit=0", url.Values{"limit": {"0"}}},
		{"limit=101", url.Values{"limit": {"101"}}},
		{"limit=abc", url.Values{"limit": {"abc"}}},
		{"availableOnly invalid", url.Values{"availableOnly": {"maybe"}}},
	}
	for _, tc := range invalid {
		path := "/api/v1/menu/products?" + tc.query.Encode()
		w := m5Get(t, app, path)
		env := m3ExpectError(t, w, 400, "VALIDATION_ERROR")
		if env.Error.Code == "" {
			t.Errorf("%s: empty error code", tc.label)
		}
	}

	// An inactive category slug is invalid too.
	m5Exec(t, app, `UPDATE categories SET is_active = false WHERE slug = 'desserts'`)
	m5BumpCatalogVersion(t, app)
	w := m5Get(t, app, "/api/v1/menu/products?category=desserts")
	m3ExpectError(t, w, 400, "VALIDATION_ERROR")

	// Boundary values limit=1 and limit=100 are valid.
	one := m5FetchProducts(t, app, url.Values{"limit": {"1"}})
	if one.Meta.Limit != 1 || len(one.Products) != 1 {
		t.Errorf("limit=1 meta/len = %+v/%d, want limit1 with 1 product", one.Meta, len(one.Products))
	}
}

func TestM5MenuProductsPagination(t *testing.T) {
	app := newM5App(t)

	page2 := m5FetchProducts(t, app, url.Values{"limit": {"10"}, "page": {"2"}})
	if page2.Meta != (m5PageMeta{Page: 2, Limit: 10, Total: 26, TotalPages: 3}) {
		t.Errorf("limit=10&page=2 meta = %+v, want {2 10 26 3}", page2.Meta)
	}
	if len(page2.Products) != 10 {
		t.Errorf("limit=10&page=2 items = %d, want 10", len(page2.Products))
	}

	page3 := m5FetchProducts(t, app, url.Values{"limit": {"10"}, "page": {"3"}})
	if len(page3.Products) != 6 || page3.Meta != (m5PageMeta{Page: 3, Limit: 10, Total: 26, TotalPages: 3}) {
		t.Errorf("limit=10&page=3 len/meta = %d/%+v, want 6/{3 10 26 3}", len(page3.Products), page3.Meta)
	}

	// Pages must not overlap.
	seen := map[string]bool{}
	for _, product := range append(append([]m5Product{}, page2.Products...), page3.Products...) {
		if seen[product.Slug] {
			t.Errorf("product %q appears on more than one page", product.Slug)
		}
		seen[product.Slug] = true
	}

	beyond := m5FetchProducts(t, app, url.Values{"limit": {"10"}, "page": {"99"}})
	if len(beyond.Products) != 0 || beyond.Meta != (m5PageMeta{Page: 99, Limit: 10, Total: 26, TotalPages: 3}) {
		t.Errorf("page=99 len/meta = %d/%+v, want 0/{99 10 26 3}", len(beyond.Products), beyond.Meta)
	}
	m5AssertEmptyJSONArray(t, "page=99 data", beyond.DataRaw)
}
