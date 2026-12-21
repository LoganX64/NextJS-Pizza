package tests

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

// --- Seed parity helpers -----------------------------------------------------

func m11PtrEqual[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func m11Int32PtrEqual(got *int, want *int32) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return int64(*got) == int64(*want)
}

func m11AssertValidUUID(t *testing.T, label, raw string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(raw)
	if err != nil {
		t.Errorf("%s: id %q is not a UUID: %v", label, raw, err)
	}
	return parsed
}

func m11AssertCatalogCategoryFields(t *testing.T, label, slug, name string, imageURL *string, sortOrder int, kind string, isActive bool, want seed.Category) {
	t.Helper()
	if slug != want.Slug || name != want.Name || !m11PtrEqual(imageURL, want.ImageURL) ||
		sortOrder != int(want.SortOrder) || kind != want.Kind || isActive != true {
		t.Errorf("%s = slug %q name %q image %v sort %d kind %q active %t, want %q/%q/%v/%d/%q/true",
			label, slug, name, imageURL, sortOrder, kind, isActive,
			want.Slug, want.Name, want.ImageURL, want.SortOrder, want.Kind)
	}
}

func m11AssertCatalogProductFields(t *testing.T, label string, got m5Product, want seed.Product) {
	t.Helper()
	m11AssertValidUUID(t, label, got.ID)
	if got.Slug != want.Slug || got.Name != want.Name || got.Description != want.Description ||
		got.ImageURL != want.ImageURL || got.CategoryType != want.CategoryType {
		t.Errorf("%s identity = %q/%q/%q/%q/%q, want %q/%q/%q/%q/%q",
			label, got.Slug, got.Name, got.Description, got.ImageURL, got.CategoryType,
			want.Slug, want.Name, want.Description, want.ImageURL, want.CategoryType)
	}
	if got.BasePricePaise != want.BasePricePaise {
		t.Errorf("%s basePricePaise = %d, want %d", label, got.BasePricePaise, want.BasePricePaise)
	}
	if !m11PtrEqual(got.IsVeg, want.IsVeg) {
		t.Errorf("%s isVeg = %v, want %v", label, got.IsVeg, want.IsVeg)
	}
	if !m11PtrEqual(got.Shape, want.Shape) {
		t.Errorf("%s shape = %v, want %v", label, got.Shape, want.Shape)
	}
	if got.IsAvailable != want.IsAvailable || got.IsPopular != want.IsPopular || got.IsRecommended != want.IsRecommended {
		t.Errorf("%s flags available/popular/recommended = %t/%t/%t, want %t/%t/%t",
			label, got.IsAvailable, got.IsPopular, got.IsRecommended,
			want.IsAvailable, want.IsPopular, want.IsRecommended)
	}
	if !m11Int32PtrEqual(got.PopularRank, want.PopularRank) || !m11PtrEqual(got.PopularTag, want.PopularTag) {
		t.Errorf("%s popularRank/popularTag = %v/%v, want %v/%v",
			label, got.PopularRank, got.PopularTag, want.PopularRank, want.PopularTag)
	}
	if !m11Int32PtrEqual(got.RecommendationRank, want.RecommendationRank) {
		t.Errorf("%s recommendationRank = %v, want %v", label, got.RecommendationRank, want.RecommendationRank)
	}
	if got.SortOrder != int(want.SortOrder) {
		t.Errorf("%s sortOrder = %d, want %d", label, got.SortOrder, want.SortOrder)
	}
}

func m11AssertCatalogSettings(t *testing.T, label string, s m11Settings, want seed.Restaurant) {
	t.Helper()
	if s.Name != want.Name || s.Tagline != want.Tagline || s.Description != want.Description ||
		s.Phone != want.Phone || s.Email != want.Email {
		t.Errorf("%s identity = %q/%q/%q/%q/%q, want %q/%q/%q/%q/%q",
			label, s.Name, s.Tagline, s.Description, s.Phone, s.Email,
			want.Name, want.Tagline, want.Description, want.Phone, want.Email)
	}
	if s.AddressLine1 != want.AddressLine1 || s.AddressLine2 != nil ||
		s.City != want.City || s.State != want.State || s.PostalCode != want.PostalCode || s.Country != want.Country {
		t.Errorf("%s address = %q/%v/%q/%q/%q/%q, want %q/nil/%q/%q/%q/%q",
			label, s.AddressLine1, s.AddressLine2, s.City, s.State, s.PostalCode, s.Country,
			want.AddressLine1, want.City, want.State, want.PostalCode, want.Country)
	}
	if s.Latitude != nil || s.Longitude != nil {
		t.Errorf("%s latitude/longitude = %v/%v, want null/null", label, s.Latitude, s.Longitude)
	}
	if s.Currency != want.Currency || s.Timezone != want.Timezone {
		t.Errorf("%s currency/timezone = %q/%q, want %q/%q", label, s.Currency, s.Timezone, want.Currency, want.Timezone)
	}
	if s.DeliveryFeePaise != want.DeliveryFeePaise ||
		!m11PtrEqual(s.FreeDeliveryThresholdPaise, want.FreeDeliveryThresholdPaise) ||
		s.MinOrderPaise != want.MinOrderPaise ||
		s.EstimatedDeliveryMinutes != int(want.EstimatedDeliveryMinutes) ||
		s.IsAcceptingOrders != want.IsAcceptingOrders || !s.TaxInclusive || !want.TaxInclusive {
		t.Errorf("%s delivery settings = fee %d threshold %v min %d eta %d accepting %t tax %t, want %d/%v/%d/%d/%t/%t",
			label, s.DeliveryFeePaise, s.FreeDeliveryThresholdPaise, s.MinOrderPaise, s.EstimatedDeliveryMinutes,
			s.IsAcceptingOrders, s.TaxInclusive, want.DeliveryFeePaise, want.FreeDeliveryThresholdPaise,
			want.MinOrderPaise, want.EstimatedDeliveryMinutes, want.IsAcceptingOrders, want.TaxInclusive)
	}
	if !reflect.DeepEqual(s.SocialLinks, want.SocialLinks) {
		t.Errorf("%s socialLinks = %v, want %v", label, s.SocialLinks, want.SocialLinks)
	}
}

func m11SeedDayLabel(day int) string {
	labels := [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	if day < 0 || day >= len(labels) {
		return ""
	}
	return labels[day]
}

func m11AssertCatalogHours(t *testing.T, label string, got []m5OpeningHour, want []seed.OpeningHour) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: opening hours len = %d, want %d", label, len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.DayOfWeek != int(w.DayOfWeek) || g.DayLabel != m11SeedDayLabel(int(w.DayOfWeek)) || g.IsClosed != w.IsClosed {
			t.Errorf("%s: openingHours[%d] = day %d label %q closed %t, want day %d label %q closed %t",
				label, i, g.DayOfWeek, g.DayLabel, g.IsClosed, w.DayOfWeek, m11SeedDayLabel(int(w.DayOfWeek)), w.IsClosed)
		}
		if !m11PtrEqual(g.OpensAt, w.OpensAt) || !m11PtrEqual(g.ClosesAt, w.ClosesAt) {
			t.Errorf("%s: openingHours[%d] times = %v-%v, want %v-%v",
				label, i, g.OpensAt, g.ClosesAt, w.OpensAt, w.ClosesAt)
		}
	}
}

func m11AssertCatalogOption(t *testing.T, label, slug, labelText string, priceDelta int64, gotSortOrder int, gotActive bool, wantSlug, wantLabel string, wantDelta int64, wantSort int32) {
	t.Helper()
	if slug != wantSlug || labelText != wantLabel || priceDelta != wantDelta || gotSortOrder != int(wantSort) || !gotActive {
		t.Errorf("%s = %q/%q/%d/sort %d/active %t, want %q/%q/%d/sort %d/active true",
			label, slug, labelText, priceDelta, gotSortOrder, gotActive, wantSlug, wantLabel, wantDelta, wantSort)
	}
}

// --- Seed parity test --------------------------------------------------------

func TestM11SeedParityAdminPublicAndSQL(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("seed.ParseCatalog: %v", err)
	}
	versionBefore := m11CatalogVersion(t, app)
	if versionBefore != 1 {
		t.Fatalf("catalog_version after seed = %d, want 1", versionBefore)
	}

	productBySlug := make(map[string]seed.Product, len(catalog.Products))
	for _, p := range catalog.Products {
		productBySlug[p.Slug] = p
	}
	toppingBySlug := make(map[string]seed.Topping, len(catalog.Toppings))
	for _, top := range catalog.Toppings {
		toppingBySlug[top.Slug] = top
	}

	t.Run("admin categories", func(t *testing.T) {
		items := m11ListCategoriesOK(t, app, token)
		if len(items) != len(catalog.Categories) || len(items) != 7 {
			t.Fatalf("admin categories = %d, want %d", len(items), len(catalog.Categories))
		}
		catalogBySlug := make(map[string]seed.Category, len(catalog.Categories))
		for _, c := range catalog.Categories {
			catalogBySlug[c.Slug] = c
		}
		wantCounts := map[string]int{
			"all": 26, "classic": 6, "veg": 10, "non-veg": 6,
			"special": 6, "beverages": 6, "desserts": 4,
		}
		prevSort := -1
		for i, cat := range items {
			m11AssertValidUUID(t, "admin category "+cat.Slug, cat.ID)
			want, ok := catalogBySlug[cat.Slug]
			if !ok {
				t.Errorf("admin category %q not in catalog.json", cat.Slug)
				continue
			}
			m11AssertCatalogCategoryFields(t, "admin category "+cat.Slug, cat.Slug, cat.Name, cat.ImageURL, cat.SortOrder, cat.Kind, cat.IsActive, want)
			if wantCount := wantCounts[cat.Slug]; cat.ProductCount != wantCount {
				t.Errorf("admin category %q productCount = %d, want %d", cat.Slug, cat.ProductCount, wantCount)
			}
			if cat.SortOrder < prevSort {
				t.Errorf("admin categories not sorted by sortOrder at %d (%q=%d, prev=%d)", i, cat.Slug, cat.SortOrder, prevSort)
			}
			prevSort = cat.SortOrder
		}
	})

	t.Run("admin products", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?limit=100", nil)
		items, meta := m11ListProducts(t, "GET admin products seeded", w)
		if meta.Page != 1 || meta.Limit != 100 || meta.Total != len(catalog.Products) || meta.TotalPages != 1 {
			t.Errorf("admin products meta = %+v, want total %d", meta, len(catalog.Products))
		}
		if len(items) != len(catalog.Products) {
			t.Fatalf("admin products len = %d, want %d", len(items), len(catalog.Products))
		}
		seen := make(map[string]bool, len(items))
		for _, item := range items {
			want, ok := productBySlug[item.Slug]
			if !ok {
				t.Errorf("admin product %q not in catalog.json", item.Slug)
				continue
			}
			if seen[item.Slug] {
				t.Errorf("admin product %q appears more than once", item.Slug)
			}
			seen[item.Slug] = true
			m11AssertCatalogProductFields(t, "admin product "+item.Slug, item, want)
		}
		for _, p := range catalog.Products {
			if !seen[p.Slug] {
				t.Errorf("admin products missing catalog product %q", p.Slug)
			}
		}
	})

	t.Run("admin toppings pricing options and settings", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodGet, m11ToppingsPath, nil)
		toppings, count := m11ListToppings(t, "GET admin toppings seeded", w)
		if count != len(catalog.Toppings) || len(toppings) != len(catalog.Toppings) {
			t.Fatalf("admin toppings = %d (meta %d), want %d", len(toppings), count, len(catalog.Toppings))
		}
		for i, got := range toppings {
			m11AssertValidUUID(t, "admin topping "+got.Slug, got.ID)
			want, ok := toppingBySlug[got.Slug]
			if !ok {
				t.Errorf("admin topping %q not in catalog.json", got.Slug)
				continue
			}
			if got.Slug != want.Slug || got.Name != want.Name || !m11PtrEqual(got.ImageURL, want.ImageURL) ||
				got.PricePaise != want.PricePaise || !m11PtrEqual(got.IsVeg, want.IsVeg) ||
				!got.IsAvailable || got.SortOrder != int(want.SortOrder) {
				t.Errorf("admin topping[%d] %q = %+v, want %+v", i, got.Slug, got, want)
			}
		}

		w = m11Do(t, app, token, http.MethodGet, m11PricingOptionsPath, nil)
		opts, _ := m11DecodePricingOptions(t, "GET admin pricing-options seeded", w, http.StatusOK)
		if len(opts.Sizes) != len(catalog.Sizes) || len(opts.Crusts) != len(catalog.Crusts) {
			t.Fatalf("admin options sizes/crusts = %d/%d, want %d/%d",
				len(opts.Sizes), len(opts.Crusts), len(catalog.Sizes), len(catalog.Crusts))
		}
		for i, got := range opts.Sizes {
			m11AssertValidUUID(t, "admin size "+got.Slug, got.ID)
			want := catalog.Sizes[i]
			m11AssertCatalogOption(t, "admin size["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}
		for i, got := range opts.Crusts {
			m11AssertValidUUID(t, "admin crust "+got.Slug, got.ID)
			want := catalog.Crusts[i]
			m11AssertCatalogOption(t, "admin crust["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}

		settings := m11GetSettingsOK(t, app, token)
		m11AssertCatalogSettings(t, "admin seeded settings", settings, catalog.Restaurant)
		m11AssertCatalogHours(t, "admin seeded opening hours", settings.OpeningHours, catalog.OpeningHours)
	})

	t.Run("public categories products toppings detail and config", func(t *testing.T) {
		publicCats := m5FetchCategories(t, app)
		if len(publicCats) != len(catalog.Categories) {
			t.Fatalf("public categories = %d, want %d", len(publicCats), len(catalog.Categories))
		}
		wantCats := append([]seed.Category(nil), catalog.Categories...)
		// Catalog categories are already in sort_order order; verify with explicit sort.
		for i, cat := range publicCats {
			m11AssertValidUUID(t, "public category "+cat.Slug, cat.ID)
			var want seed.Category
			found := false
			for _, c := range wantCats {
				if c.Slug == cat.Slug {
					want = c
					found = true
					break
				}
			}
			if !found {
				t.Errorf("public category %q not in catalog.json", cat.Slug)
				continue
			}
			m11AssertCatalogCategoryFields(t, "public category["+m6IntString(i)+"]", cat.Slug, cat.Name, cat.ImageURL, cat.SortOrder, cat.Kind, cat.IsActive, want)
			if i > 0 && cat.SortOrder < publicCats[i-1].SortOrder {
				t.Errorf("public categories not sorted by sortOrder at %d", i)
			}
		}

		list := m5FetchProducts(t, app, url.Values{"limit": {"100"}})
		if list.Meta.Total != len(catalog.Products) || len(list.Products) != len(catalog.Products) {
			t.Fatalf("public products total/len = %d/%d, want %d", list.Meta.Total, len(list.Products), len(catalog.Products))
		}
		seen := make(map[string]bool, len(list.Products))
		for _, item := range list.Products {
			want, ok := productBySlug[item.Slug]
			if !ok {
				t.Errorf("public product %q not in catalog.json", item.Slug)
				continue
			}
			if seen[item.Slug] {
				t.Errorf("public product %q appears more than once", item.Slug)
			}
			seen[item.Slug] = true
			m11AssertCatalogProductFields(t, "public product "+item.Slug, item, want)
		}
		for _, p := range catalog.Products {
			if !seen[p.Slug] {
				t.Errorf("public products missing %q", p.Slug)
			}
		}

		publicToppings := m5FetchToppings(t, app)
		if len(publicToppings) != len(catalog.Toppings) {
			t.Fatalf("public toppings = %d, want %d", len(publicToppings), len(catalog.Toppings))
		}
		for i, got := range publicToppings {
			m11AssertValidUUID(t, "public topping "+got.Slug, got.ID)
			want, ok := toppingBySlug[got.Slug]
			if !ok {
				t.Errorf("public topping %q not in catalog.json", got.Slug)
				continue
			}
			if got.Slug != want.Slug || got.Name != want.Name || !m11PtrEqual(got.ImageURL, want.ImageURL) ||
				got.PricePaise != want.PricePaise || !m11PtrEqual(got.IsVeg, want.IsVeg) ||
				!got.IsAvailable || got.SortOrder != int(want.SortOrder) {
				t.Errorf("public topping[%d] %q = %+v, want %+v", i, got.Slug, got, want)
			}
		}

		detail, _ := m5FetchProductDetail(t, app, "margherita")
		wantMargherita := productBySlug["margherita"]
		m11AssertCatalogProductFields(t, "public margherita detail product", detail.m5Product, wantMargherita)
		if len(detail.Customization.Sizes) != len(catalog.Sizes) || len(detail.Customization.Crusts) != len(catalog.Crusts) {
			t.Fatalf("margherita customization sizes/crusts = %d/%d, want %d/%d",
				len(detail.Customization.Sizes), len(detail.Customization.Crusts), len(catalog.Sizes), len(catalog.Crusts))
		}
		for i, got := range detail.Customization.Sizes {
			want := catalog.Sizes[i]
			m11AssertCatalogOption(t, "margherita size["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}
		for i, got := range detail.Customization.Crusts {
			want := catalog.Crusts[i]
			m11AssertCatalogOption(t, "margherita crust["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}
		if len(detail.Customization.Toppings) != len(catalog.Toppings) {
			t.Fatalf("margherita toppings = %d, want all %d seeded toppings", len(detail.Customization.Toppings), len(catalog.Toppings))
		}
		wantToppingIDs := make([]string, 0, len(detail.Customization.Toppings))
		for i, got := range detail.Customization.Toppings {
			want := catalog.Toppings[i]
			if got.Slug != want.Slug || got.Name != want.Name || !m11PtrEqual(got.ImageURL, want.ImageURL) ||
				got.PricePaise != want.PricePaise || !m11PtrEqual(got.IsVeg, want.IsVeg) ||
				!got.IsAvailable || got.SortOrder != int(want.SortOrder) {
				t.Errorf("margherita topping[%d] = %+v, want %+v", i, got, want)
			}
			wantToppingIDs = append(wantToppingIDs, got.ID)
		}
		m5AssertStringsEqual(t, "margherita allowedToppingIds", detail.AllowedToppingID, wantToppingIDs)

		opts, _ := m5FetchOptions(t, app)
		if len(opts.Sizes) != len(catalog.Sizes) || len(opts.Crusts) != len(catalog.Crusts) {
			t.Fatalf("public options sizes/crusts = %d/%d, want %d/%d",
				len(opts.Sizes), len(opts.Crusts), len(catalog.Sizes), len(catalog.Crusts))
		}
		for i, got := range opts.Sizes {
			want := catalog.Sizes[i]
			m11AssertCatalogOption(t, "public size["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}
		for i, got := range opts.Crusts {
			want := catalog.Crusts[i]
			m11AssertCatalogOption(t, "public crust["+m6IntString(i)+"]", got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive,
				want.Slug, want.Label, want.PriceDeltaPaise, want.SortOrder)
		}

		cfg, _ := m5FetchSiteConfig(t, app)
		wantRestaurant := catalog.Restaurant
		r := cfg.Restaurant
		if r.Name != wantRestaurant.Name || r.Tagline != wantRestaurant.Tagline || r.Description != wantRestaurant.Description ||
			r.Phone != wantRestaurant.Phone || r.Email != wantRestaurant.Email || r.AddressLine1 != wantRestaurant.AddressLine1 ||
			r.AddressLine2 != nil || r.City != wantRestaurant.City || r.State != wantRestaurant.State ||
			r.PostalCode != wantRestaurant.PostalCode || r.Country != wantRestaurant.Country ||
			r.Latitude != nil || r.Longitude != nil || r.Currency != wantRestaurant.Currency || r.Timezone != wantRestaurant.Timezone {
			t.Errorf("public site config restaurant = %+v, want catalog restaurant %+v", r, wantRestaurant)
		}
		if cfg.Currency != wantRestaurant.Currency || cfg.DeliveryFeePaise != wantRestaurant.DeliveryFeePaise ||
			!m11PtrEqual(cfg.FreeDeliveryThresholdPaise, wantRestaurant.FreeDeliveryThresholdPaise) ||
			cfg.MinOrderPaise != wantRestaurant.MinOrderPaise ||
			cfg.EstimatedDeliveryMinutes != int(wantRestaurant.EstimatedDeliveryMinutes) ||
			cfg.IsAcceptingOrders != wantRestaurant.IsAcceptingOrders ||
			!reflect.DeepEqual(cfg.SocialLinks, wantRestaurant.SocialLinks) {
			t.Errorf("public site config delivery/social = %+v, want catalog restaurant %+v", cfg, wantRestaurant)
		}
		m11AssertCatalogHours(t, "public seeded opening hours", cfg.OpeningHours, catalog.OpeningHours)
	})

	t.Run("SQL curated membership order", func(t *testing.T) {
		for _, cat := range catalog.Categories {
			if cat.Kind != "curated" {
				if got := queryInt(t, app.pool, `SELECT count(*) FROM product_categories pc JOIN categories c ON c.id = pc.category_id WHERE c.slug = $1`, cat.Slug); got != 0 {
					t.Errorf("dynamic category %q has %d membership rows, want 0", cat.Slug, got)
				}
				continue
			}
			rows, err := app.pool.Query(context.Background(), `
				SELECT p.slug, pc.sort_order
				FROM product_categories pc
				JOIN products p ON p.id = pc.product_id
				JOIN categories c ON c.id = pc.category_id
				WHERE c.slug = $1
				ORDER BY pc.sort_order ASC`, cat.Slug)
			if err != nil {
				t.Fatalf("query membership %q: %v", cat.Slug, err)
			}
			type membership struct {
				slug string
				sort int
			}
			var got []membership
			for rows.Next() {
				var m membership
				if err := rows.Scan(&m.slug, &m.sort); err != nil {
					rows.Close()
					t.Fatalf("scan membership %q: %v", cat.Slug, err)
				}
				got = append(got, m)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				t.Fatalf("iterate membership %q: %v", cat.Slug, err)
			}
			rows.Close()
			if len(got) != len(cat.ProductSlugs) {
				t.Errorf("curated category %q membership = %d, want %d", cat.Slug, len(got), len(cat.ProductSlugs))
				continue
			}
			for i, wantSlug := range cat.ProductSlugs {
				if got[i].slug != wantSlug || got[i].sort != i {
					t.Errorf("curated category %q membership[%d] = (%q, sort %d), want (%q, sort %d)",
						cat.Slug, i, got[i].slug, got[i].sort, wantSlug, i)
				}
			}
		}
	})

	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after parity reads = %d, want %d", got, versionBefore)
	}
}

// --- Seed idempotency test ---------------------------------------------------

type m11SeedState struct {
	RestaurantID   uuid.UUID
	CatalogVersion int64
	CategoryIDs    map[string]uuid.UUID
	ProductIDs     map[string]uuid.UUID
	ToppingIDs     map[string]uuid.UUID
	SizeIDs        map[string]uuid.UUID
	CrustIDs       map[string]uuid.UUID
	OpeningHourIDs map[int]uuid.UUID
	AdminID        uuid.UUID
	AdminHash      string
	Counts         map[string]int64
}

func m11UUIDSlugMap(t *testing.T, app *m3App, query string) map[string]uuid.UUID {
	t.Helper()
	rows, err := app.pool.Query(context.Background(), query)
	if err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	defer rows.Close()
	out := make(map[string]uuid.UUID)
	for rows.Next() {
		var id uuid.UUID
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			t.Fatalf("scan %q: %v", query, err)
		}
		out[slug] = id
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate %q: %v", query, err)
	}
	return out
}

func m11CaptureSeedState(t *testing.T, app *m3App) m11SeedState {
	t.Helper()
	ctx := context.Background()
	state := m11SeedState{
		CategoryIDs: m11UUIDSlugMap(t, app, `SELECT id, slug FROM categories ORDER BY slug`),
		ProductIDs:  m11UUIDSlugMap(t, app, `SELECT id, slug FROM products ORDER BY slug`),
		ToppingIDs:  m11UUIDSlugMap(t, app, `SELECT id, slug FROM toppings ORDER BY slug`),
		SizeIDs:     m11UUIDSlugMap(t, app, `SELECT id, slug FROM sizes ORDER BY slug`),
		CrustIDs:    m11UUIDSlugMap(t, app, `SELECT id, slug FROM crusts ORDER BY slug`),
		OpeningHourIDs: func() map[int]uuid.UUID {
			rows, err := app.pool.Query(ctx, `SELECT id, day_of_week FROM opening_hours ORDER BY day_of_week`)
			if err != nil {
				t.Fatalf("query opening_hours ids: %v", err)
			}
			defer rows.Close()
			out := make(map[int]uuid.UUID)
			for rows.Next() {
				var id uuid.UUID
				var day int16
				if err := rows.Scan(&id, &day); err != nil {
					t.Fatalf("scan opening_hours id: %v", err)
				}
				out[int(day)] = id
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("iterate opening_hours ids: %v", err)
			}
			return out
		}(),
		Counts: make(map[string]int64),
	}
	if err := app.pool.QueryRow(ctx, `SELECT id, catalog_version FROM restaurants ORDER BY created_at ASC, id ASC LIMIT 1`).
		Scan(&state.RestaurantID, &state.CatalogVersion); err != nil {
		t.Fatalf("lookup seed restaurant: %v", err)
	}
	if err := app.pool.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE role = 'admin' ORDER BY created_at ASC, id ASC LIMIT 1`).
		Scan(&state.AdminID, &state.AdminHash); err != nil {
		t.Fatalf("lookup seed admin: %v", err)
	}
	for _, table := range []string{
		"restaurants", "categories", "products", "toppings", "sizes", "crusts", "opening_hours",
		"product_categories", "product_toppings", "users", "audit_logs",
	} {
		state.Counts[table] = m11CountRows(t, app, `SELECT count(*) FROM `+table)
	}
	return state
}

func TestM11SeedIdempotency(t *testing.T) {
	app := newM3App(t, nil)
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("seed.ParseCatalog: %v", err)
	}

	first, err := seed.Run(ctx, app.pool, app.cfg, logger)
	if err != nil {
		t.Fatalf("first seed.Run: %v", err)
	}
	if len(catalog.Products) != 26 || len(catalog.Categories) != 7 || len(catalog.Toppings) != 3 ||
		len(catalog.Sizes) != 3 || len(catalog.Crusts) != 2 || len(catalog.OpeningHours) != 7 {
		t.Fatalf("unexpected catalog.json shape: products=%d categories=%d toppings=%d sizes=%d crusts=%d hours=%d",
			len(catalog.Products), len(catalog.Categories), len(catalog.Toppings),
			len(catalog.Sizes), len(catalog.Crusts), len(catalog.OpeningHours))
	}
	if first.RestaurantID == uuid.Nil || first.CatalogVersion != 1 || !first.AdminCreated {
		t.Errorf("first seed result = %+v, want restaurant id, catalog_version 1, admin created", first)
	}
	if first.Products != 26 || first.Categories != 7 || first.Toppings != 3 || first.Sizes != 3 ||
		first.Crusts != 2 || first.OpeningHours != 7 {
		t.Errorf("first seed counts = %+v, want 26/7/3/3/2/7", first)
	}
	before := m11CaptureSeedState(t, app)
	if before.CatalogVersion != 1 {
		t.Fatalf("catalog_version after first seed = %d, want 1", before.CatalogVersion)
	}
	if before.Counts["products"] != 26 || before.Counts["categories"] != 7 || before.Counts["toppings"] != 3 ||
		before.Counts["sizes"] != 3 || before.Counts["crusts"] != 2 || before.Counts["opening_hours"] != 7 ||
		before.Counts["product_categories"] != 12 || before.Counts["product_toppings"] != 0 ||
		before.Counts["users"] != 1 || before.Counts["audit_logs"] != 0 || before.Counts["restaurants"] != 1 {
		t.Errorf("row counts after first seed = %v", before.Counts)
	}

	second, err := seed.Run(ctx, app.pool, app.cfg, logger)
	if err != nil {
		t.Fatalf("second seed.Run: %v", err)
	}
	if second.AdminCreated {
		t.Errorf("second seed AdminCreated = true, want false (existing admin preserved)")
	}
	if second.RestaurantID != first.RestaurantID || second.CatalogVersion != first.CatalogVersion {
		t.Errorf("second seed restaurant/version = %s/%d, want %s/%d",
			second.RestaurantID, second.CatalogVersion, first.RestaurantID, first.CatalogVersion)
	}
	if second.Products != first.Products || second.Categories != first.Categories || second.Toppings != first.Toppings ||
		second.Sizes != first.Sizes || second.Crusts != first.Crusts || second.OpeningHours != first.OpeningHours {
		t.Errorf("second seed counts = %+v, want unchanged from %+v", second, first)
	}
	after := m11CaptureSeedState(t, app)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("seed state changed after second run:\nbefore=%+v\nafter=%+v", before, after)
	}
	if after.CatalogVersion != 1 {
		t.Errorf("catalog_version after second seed = %d, want 1", after.CatalogVersion)
	}
	if after.Counts["audit_logs"] != 0 {
		t.Errorf("audit_logs after second seed = %d, want 0", after.Counts["audit_logs"])
	}

	// The second run leaves the seeded data readable through the admin and
	// public surfaces without any version bump.
	token := m11AdminToken(t, app)
	settings := m11GetSettingsOK(t, app, token)
	m11AssertSeedSettings(t, "settings after second seed", settings)
	if got := len(m11ListCategoriesOK(t, app, token)); got != 7 {
		t.Errorf("admin categories after second seed = %d, want 7", got)
	}
	if got := m11CatalogVersion(t, app); got != 1 {
		t.Errorf("catalog_version after reading post-second-seed state = %d, want 1", got)
	}
}

// --- Empty-database bootstrap via admin API ----------------------------------

func m11SmokeCategoryBody(slug, name string, sortOrder int) map[string]any {
	body := m11CategoryCreateBody(slug, name)
	body["sortOrder"] = sortOrder
	return body
}

func m11SmokeProductBody(slug, name, description, categoryType string, price int64, extra map[string]any) map[string]any {
	body := map[string]any{
		"slug":           slug,
		"name":           name,
		"description":    description,
		"imageUrl":       "/icons/images/menu/" + slug + ".png",
		"categoryType":   categoryType,
		"basePricePaise": price,
		"isAvailable":    true,
		"isPopular":      false,
		"isRecommended":  false,
		"sortOrder":      10,
	}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func m11SmokeCreateProduct(t *testing.T, app *m3App, token string, body map[string]any) m5Product {
	t.Helper()
	w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, body)
	product, _ := m11DecodeProduct(t, "bootstrap create product "+body["slug"].(string), w, http.StatusCreated)
	return product
}

func m11SmokeExpectedHours(opensAt, closesAt string) []m5OpeningHour {
	hours := make([]m5OpeningHour, 0, 7)
	for day := 0; day < 7; day++ {
		open, close := opensAt, closesAt
		hours = append(hours, m5OpeningHour{
			DayOfWeek: day,
			DayLabel:  m11SeedDayLabel(day),
			OpensAt:   &open,
			ClosesAt:  &close,
		})
	}
	return hours
}

func m11AssertSmokePricingOptions(t *testing.T, label string, opts m5Customization) {
	t.Helper()
	wantSizes := []struct {
		slug, label string
		delta       int64
		sortOrder   int
	}{
		{"small", "Small", 0, 0},
		{"medium", "Medium", 12000, 1},
		{"large", "Large", 24000, 2},
	}
	wantCrusts := []struct {
		slug, label string
		delta       int64
		sortOrder   int
	}{
		{"thin", "Thin Crust", 0, 0},
		{"thick", "Thick Crust", 6000, 1},
	}
	if len(opts.Sizes) != len(wantSizes) {
		t.Errorf("%s: sizes len = %d, want %d", label, len(opts.Sizes), len(wantSizes))
	} else {
		for i, want := range wantSizes {
			got := opts.Sizes[i]
			m11AssertValidUUID(t, label+" size "+got.Slug, got.ID)
			if got.Slug != want.slug || got.Label != want.label || got.PriceDeltaPaise != want.delta ||
				got.SortOrder != want.sortOrder || !got.IsActive {
				t.Errorf("%s: sizes[%d] = %+v, want %+v", label, i, got, want)
			}
		}
	}
	if len(opts.Crusts) != len(wantCrusts) {
		t.Errorf("%s: crusts len = %d, want %d", label, len(opts.Crusts), len(wantCrusts))
	} else {
		for i, want := range wantCrusts {
			got := opts.Crusts[i]
			m11AssertValidUUID(t, label+" crust "+got.Slug, got.ID)
			if got.Slug != want.slug || got.Label != want.label || got.PriceDeltaPaise != want.delta ||
				got.SortOrder != want.sortOrder || !got.IsActive {
				t.Errorf("%s: crusts[%d] = %+v, want %+v", label, i, got, want)
			}
		}
	}
}

func TestM11EmptyDBBootstrapViaAdminAPI(t *testing.T) {
	app := newM3App(t, nil)

	// Bootstrap only the rows admin endpoints cannot create: the restaurant,
	// built-in dynamic categories, fixed sizes/crusts and the admin user.
	restaurantID := newUUID(t)
	m5Exec(t, app, `
		INSERT INTO restaurants (id, name, phone, email, address_line1, city, state, postal_code)
		VALUES ($1, 'Bootstrap Bistro', '+91 9999 000 000', 'owner@bootstrap.test', '1 Bootstrap Way', 'Pune', 'Maharashtra', '411001')`,
		restaurantID)

	for _, cat := range []struct {
		slug, name string
		sortOrder  int
	}{
		{"all", "All", 0},
		{"veg", "Veg Pizza", 2},
		{"non-veg", "Non-Veg", 3},
		{"beverages", "Beverages", 5},
		{"desserts", "Desserts", 6},
	} {
		m5Exec(t, app, `
			INSERT INTO categories (id, slug, name, image_url, sort_order, kind)
			VALUES ($1, $2, $3, $4, $5, 'dynamic')`,
			newUUID(t), cat.slug, cat.name, "/icons/category/"+cat.slug+".png", cat.sortOrder)
	}
	for _, size := range []struct {
		slug, label string
		delta       int64
		sortOrder   int
	}{
		{"small", "Small", 0, 0},
		{"medium", "Medium", 10000, 1},
		{"large", "Large", 20000, 2},
	} {
		m5Exec(t, app, `
			INSERT INTO sizes (id, slug, label, price_delta_paise, sort_order)
			VALUES ($1, $2, $3, $4, $5)`,
			newUUID(t), size.slug, size.label, size.delta, size.sortOrder)
	}
	for _, crust := range []struct {
		slug, label string
		delta       int64
		sortOrder   int
	}{
		{"thin", "Thin", 0, 0},
		{"thick", "Thick", 5000, 1},
	} {
		m5Exec(t, app, `
			INSERT INTO crusts (id, slug, label, price_delta_paise, sort_order)
			VALUES ($1, $2, $3, $4, $5)`,
			newUUID(t), crust.slug, crust.label, crust.delta, crust.sortOrder)
	}
	adminHash, err := auth.HashPassword(app.cfg.AdminPassword)
	if err != nil {
		t.Fatalf("auth.HashPassword: %v", err)
	}
	m5Exec(t, app, `
		INSERT INTO users (id, email, password_hash, full_name, role, email_verified_at)
		VALUES ($1, $2, $3, 'Bootstrap Admin', 'admin', now())`,
		newUUID(t), app.cfg.AdminEmail, adminHash)

	if got := m11CatalogVersion(t, app); got != 1 {
		t.Fatalf("bootstrap catalog_version = %d, want 1", got)
	}
	token := m11AdminToken(t, app)

	// Admin API creates two curated categories, sorted into the built-in grid.
	w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, m11SmokeCategoryBody("classic", "Classic", 1))
	classic, _ := m11DecodeCategory(t, "bootstrap create classic", w, http.StatusCreated)
	if classic.ID == "" || classic.Slug != "classic" || classic.Name != "Classic" || classic.SortOrder != 1 ||
		classic.Kind != "curated" || !classic.IsActive || classic.ProductCount != 0 {
		t.Errorf("created classic category = %+v", classic)
	}
	w = m11Do(t, app, token, http.MethodPost, m11CategoriesPath, m11SmokeCategoryBody("special", "Special", 4))
	special, _ := m11DecodeCategory(t, "bootstrap create special", w, http.StatusCreated)
	if special.ID == "" || special.Slug != "special" || special.Name != "Special" || special.SortOrder != 4 ||
		special.Kind != "curated" || !special.IsActive || special.ProductCount != 0 {
		t.Errorf("created special category = %+v", special)
	}

	// Admin API creates the toppings.
	cheeseBody := map[string]any{
		"slug": "cheese", "name": "Cheese", "imageUrl": "/icons/toppings/cheese.png",
		"pricePaise": 5000, "isVeg": true, "isAvailable": true, "sortOrder": 0,
	}
	w = m11Do(t, app, token, http.MethodPost, m11ToppingsPath, cheeseBody)
	cheese, _ := m11DecodeTopping(t, "bootstrap create cheese topping", w, http.StatusCreated)
	herbsBody := map[string]any{
		"slug": "herbs", "name": "Herbs", "imageUrl": "/icons/toppings/herbs.png",
		"pricePaise": 4000, "isVeg": true, "isAvailable": true, "sortOrder": 1,
	}
	w = m11Do(t, app, token, http.MethodPost, m11ToppingsPath, herbsBody)
	herbs, _ := m11DecodeTopping(t, "bootstrap create herbs topping", w, http.StatusCreated)
	if cheese.ID == "" || herbs.ID == "" || cheese.Slug != "cheese" || herbs.Slug != "herbs" {
		t.Fatalf("created toppings = cheese %+v herbs %+v", cheese, herbs)
	}

	// Admin API creates four products covering all category types and diets.
	margherita := m11SmokeCreateProduct(t, app, token, m11SmokeProductBody(
		"api-margherita", "Bootstrap Margherita", "Classic cheese and tomato", "pizza", 29900,
		map[string]any{
			"isVeg": true, "isPopular": true, "popularRank": 1, "popularTag": "Bestseller",
			"categoryIds": []string{classic.ID}, "sortOrder": 1,
		}))
	if margherita.Shape == nil || *margherita.Shape != "round" || margherita.IsVeg == nil || !*margherita.IsVeg ||
		margherita.PopularRank == nil || *margherita.PopularRank != 1 || margherita.PopularTag == nil || *margherita.PopularTag != "Bestseller" {
		t.Errorf("created margherita = %+v, want round veg popular rank 1 Bestseller", margherita)
	}
	pepperoni := m11SmokeCreateProduct(t, app, token, m11SmokeProductBody(
		"api-pepperoni", "Bootstrap Pepperoni", "Spicy pepperoni and cheese", "pizza", 39900,
		map[string]any{"isVeg": false, "shape": "square", "isPopular": true, "popularRank": 2, "sortOrder": 2}))
	if pepperoni.Shape == nil || *pepperoni.Shape != "square" || pepperoni.IsVeg == nil || *pepperoni.IsVeg ||
		pepperoni.PopularRank == nil || *pepperoni.PopularRank != 2 {
		t.Errorf("created pepperoni = %+v, want square non-veg popular rank 2", pepperoni)
	}
	cola := m11SmokeCreateProduct(t, app, token, m11SmokeProductBody(
		"api-cola", "Bootstrap Cola", "Chilled cola", "beverage", 6000,
		map[string]any{"sortOrder": 3}))
	if cola.Shape != nil || cola.IsVeg != nil {
		t.Errorf("created cola shape/isVeg = %v/%v, want null/null", cola.Shape, cola.IsVeg)
	}
	brownie := m11SmokeCreateProduct(t, app, token, m11SmokeProductBody(
		"api-brownie", "Bootstrap Brownie", "Warm chocolate brownie", "dessert", 9000,
		map[string]any{"isVeg": true, "sortOrder": 4}))
	if brownie.Shape != nil || brownie.IsVeg == nil || !*brownie.IsVeg {
		t.Errorf("created brownie shape/isVeg = %v/%v, want null/true", brownie.Shape, brownie.IsVeg)
	}

	// Margherita gets an explicit topping allow-list; pepperoni keeps the
	// default (all available toppings).
	w = m11Do(t, app, token, http.MethodPut, m11ProductsPath+"/"+margherita.ID+"/toppings", map[string]any{
		"toppingIds": []string{cheese.ID},
	})
	m11DecodeMessageOK(t, "bootstrap margherita allow-list", w, "product toppings updated")

	// Curated membership: special = [margherita, pepperoni]; classic already
	// has margherita from creation.
	w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+special.ID+"/products", map[string]any{
		"productIds": []string{margherita.ID, pepperoni.ID},
	})
	specialAfter, _ := m11DecodeCategory(t, "bootstrap special membership", w, http.StatusOK)
	if specialAfter.ProductCount != 2 {
		t.Errorf("special category productCount after membership = %d, want 2", specialAfter.ProductCount)
	}

	// Pricing options replacement through the admin API.
	w = m11Do(t, app, token, http.MethodPut, m11PricingOptionsPath, m11PricingOptionsBody())
	updatedOptions, _ := m11DecodePricingOptions(t, "bootstrap PUT pricing options", w, http.StatusOK)
	m11AssertSmokePricingOptions(t, "PUT pricing options", updatedOptions)

	// Settings PATCH: trims text, normalizes email, updates fees/threshold/ETA.
	w = m11Do(t, app, token, http.MethodPatch, m11SettingsPath, map[string]any{
		"name":                       "  Bootstrap Bistro Prime  ",
		"tagline":                    "  Wood fired  ",
		"description":                "  Born in tests  ",
		"phone":                      "  +91 98765 43210  ",
		"email":                      "  Owner@Bootstrap.TEST  ",
		"addressLine1":               "2 Bootstrap Way",
		"city":                       "Mumbai",
		"state":                      "Maharashtra",
		"postalCode":                 "400001",
		"country":                    "IN",
		"timezone":                   "Asia/Kolkata",
		"deliveryFeePaise":           5900,
		"freeDeliveryThresholdPaise": 59900,
		"minOrderPaise":              15000,
		"estimatedDeliveryMinutes":   60,
		"isAcceptingOrders":          true,
		"taxInclusive":               true,
		"socialLinks":                map[string]string{"instagram": "https://instagram.com/bootstrap"},
	})
	patched, _ := m11DecodeSettings(t, "bootstrap PATCH settings", w, http.StatusOK)
	if patched.Name != "Bootstrap Bistro Prime" || patched.Tagline != "Wood fired" || patched.Description != "Born in tests" ||
		patched.Phone != "+91 98765 43210" || patched.Email != "owner@bootstrap.test" {
		t.Errorf("patched identity = %q/%q/%q/%q/%q", patched.Name, patched.Tagline, patched.Description, patched.Phone, patched.Email)
	}
	if patched.AddressLine1 != "2 Bootstrap Way" || patched.AddressLine2 != nil || patched.City != "Mumbai" ||
		patched.State != "Maharashtra" || patched.PostalCode != "400001" || patched.Country != "IN" ||
		patched.Latitude != nil || patched.Longitude != nil || patched.Currency != "INR" || patched.Timezone != "Asia/Kolkata" {
		t.Errorf("patched address/geo = %+v", patched.m5Restaurant)
	}
	if patched.DeliveryFeePaise != 5900 || patched.FreeDeliveryThresholdPaise == nil || *patched.FreeDeliveryThresholdPaise != 59900 ||
		patched.MinOrderPaise != 15000 || patched.EstimatedDeliveryMinutes != 60 || !patched.IsAcceptingOrders || !patched.TaxInclusive ||
		len(patched.SocialLinks) != 1 || patched.SocialLinks["instagram"] != "https://instagram.com/bootstrap" {
		t.Errorf("patched delivery/social = %+v", patched)
	}
	if len(patched.OpeningHours) != 0 {
		t.Errorf("openingHours before first PUT = %v, want empty", patched.OpeningHours)
	}

	if got := m11CatalogVersion(t, app); got != 13 {
		t.Errorf("catalog_version after 12 admin writes = %d, want 13", got)
	}

	// A catalog ETag fetched just before the opening-hours write becomes stale.
	etagBefore := m5AssertCacheHeaders(t, "GET /menu/products before opening-hours PUT", m5GetOK(t, app, "/api/v1/menu/products"))

	expectedHours := m11SmokeExpectedHours("11:00", "23:00")
	w = m11Do(t, app, token, http.MethodPut, m11OpeningHoursPath, m11HoursBody("11:00", "23:00"))
	hoursResponse, _ := m11DecodeSettings(t, "bootstrap PUT opening hours", w, http.StatusOK)
	m11AssertOpeningHoursEqual(t, "opening-hours PUT response", hoursResponse.OpeningHours, expectedHours)
	for _, hour := range hoursResponse.OpeningHours {
		if hour.IsClosed {
			t.Errorf("bootstrap openingHours day %d unexpectedly closed", hour.DayOfWeek)
		}
	}

	// 13 admin writes (2 categories, 2 toppings, 4 products, allow-list,
	// membership, pricing options, settings, opening hours) bump version once each.
	wantVersion := int64(1 + 13)
	if got := m11CatalogVersion(t, app); got != wantVersion {
		t.Errorf("catalog_version after all 13 bootstrap writes = %d, want %d", got, wantVersion)
	}

	w = m5Get(t, app, "/api/v1/menu/products", withHeader("If-None-Match", etagBefore))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /menu/products with stale ETag after opening-hours PUT: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newETag := m5AssertCacheHeaders(t, "GET /menu/products after opening-hours PUT", w)
	if newETag == etagBefore {
		t.Errorf("GET /menu/products ETag after opening-hours PUT = %q, want different from %q", newETag, etagBefore)
	}
	m5Assert304(t, "GET /menu/products fresh ETag after opening-hours PUT",
		m5Get(t, app, "/api/v1/menu/products", withHeader("If-None-Match", newETag)), newETag)

	// Final admin projections.
	adminCategories := m11ListCategoriesOK(t, app, token)
	if len(adminCategories) != 7 {
		t.Fatalf("final admin categories len = %d, want 7", len(adminCategories))
	}
	type wantCategory struct {
		name         string
		sortOrder    int
		kind         string
		productCount int
	}
	wantCategories := map[string]wantCategory{
		"all":       {"All", 0, "dynamic", 4},
		"classic":   {"Classic", 1, "curated", 1},
		"veg":       {"Veg Pizza", 2, "dynamic", 1},
		"non-veg":   {"Non-Veg", 3, "dynamic", 1},
		"special":   {"Special", 4, "curated", 2},
		"beverages": {"Beverages", 5, "dynamic", 1},
		"desserts":  {"Desserts", 6, "dynamic", 1},
	}
	prevSort := -1
	for i, cat := range adminCategories {
		want, ok := wantCategories[cat.Slug]
		if !ok {
			t.Errorf("unexpected final admin category %q", cat.Slug)
			continue
		}
		if cat.Name != want.name || cat.SortOrder != want.sortOrder || cat.Kind != want.kind ||
			cat.ProductCount != want.productCount || !cat.IsActive {
			t.Errorf("final admin category[%d] %q = %+v, want %+v", i, cat.Slug, cat, want)
		}
		if cat.SortOrder < prevSort {
			t.Errorf("final admin categories not sorted by sortOrder at %d", i)
		}
		prevSort = cat.SortOrder
	}

	w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?limit=100", nil)
	adminProducts, adminMeta := m11ListProducts(t, "GET final admin products", w)
	if adminMeta.Total != 4 || len(adminProducts) != 4 {
		t.Fatalf("final admin products total/len = %d/%d, want 4", adminMeta.Total, len(adminProducts))
	}
	m5AssertSlugSetEqual(t, "final admin product slugs", m5ProductSlugs(adminProducts), []string{"api-margherita", "api-pepperoni", "api-cola", "api-brownie"})
	adminBySlug := make(map[string]m5Product, len(adminProducts))
	for _, p := range adminProducts {
		adminBySlug[p.Slug] = p
	}
	if got := adminBySlug["api-margherita"]; got.Shape == nil || *got.Shape != "round" || got.IsVeg == nil || !*got.IsVeg {
		t.Errorf("final admin margherita = %+v, want round/veg", got)
	}
	if got := adminBySlug["api-pepperoni"]; got.Shape == nil || *got.Shape != "square" || got.IsVeg == nil || *got.IsVeg {
		t.Errorf("final admin pepperoni = %+v, want square/non-veg", got)
	}
	if got := adminBySlug["api-cola"]; got.Shape != nil || got.IsVeg != nil {
		t.Errorf("final admin cola = %+v, want null shape/isVeg", got)
	}
	if got := adminBySlug["api-brownie"]; got.Shape != nil || got.IsVeg == nil || !*got.IsVeg {
		t.Errorf("final admin brownie = %+v, want null shape/veg", got)
	}

	w = m11Do(t, app, token, http.MethodGet, m11ToppingsPath, nil)
	adminToppings, toppingCount := m11ListToppings(t, "GET final admin toppings", w)
	if toppingCount != 2 || len(adminToppings) != 2 || adminToppings[0].Slug != "cheese" || adminToppings[1].Slug != "herbs" {
		t.Fatalf("final admin toppings = %d %+v, want cheese then herbs", toppingCount, adminToppings)
	}
	if adminToppings[0].PricePaise != 5000 || adminToppings[1].PricePaise != 4000 ||
		adminToppings[0].SortOrder != 0 || adminToppings[1].SortOrder != 1 {
		t.Errorf("final admin topping pricing/order = %+v", adminToppings)
	}

	w = m11Do(t, app, token, http.MethodGet, m11PricingOptionsPath, nil)
	adminOptions, _ := m11DecodePricingOptions(t, "GET final admin pricing options", w, http.StatusOK)
	m11AssertSmokePricingOptions(t, "GET final admin pricing options", adminOptions)

	adminSettings := m11GetSettingsOK(t, app, token)
	if adminSettings.Name != "Bootstrap Bistro Prime" || adminSettings.DeliveryFeePaise != 5900 ||
		adminSettings.FreeDeliveryThresholdPaise == nil || *adminSettings.FreeDeliveryThresholdPaise != 59900 ||
		adminSettings.MinOrderPaise != 15000 || adminSettings.EstimatedDeliveryMinutes != 60 {
		t.Errorf("final admin settings = %+v", adminSettings)
	}
	m11AssertOpeningHoursEqual(t, "final admin opening hours", adminSettings.OpeningHours, expectedHours)

	// Final public projections.
	publicCategories := m5FetchCategories(t, app)
	wantCategoryOrder := []string{"all", "classic", "veg", "non-veg", "special", "beverages", "desserts"}
	if len(publicCategories) != len(wantCategoryOrder) {
		t.Fatalf("final public categories len = %d, want %d", len(publicCategories), len(wantCategoryOrder))
	}
	for i, cat := range publicCategories {
		if cat.Slug != wantCategoryOrder[i] {
			t.Errorf("final public category[%d] = %q, want %q", i, cat.Slug, wantCategoryOrder[i])
		}
		want, ok := wantCategories[cat.Slug]
		if !ok || cat.Name != want.name || cat.SortOrder != want.sortOrder || cat.Kind != want.kind || !cat.IsActive {
			t.Errorf("final public category %q = %+v, want %+v", cat.Slug, cat, want)
		}
	}

	publicList := m5FetchProducts(t, app, url.Values{"limit": {"100"}})
	if publicList.Meta.Total != 4 || len(publicList.Products) != 4 {
		t.Fatalf("final public products total/len = %d/%d, want 4", publicList.Meta.Total, len(publicList.Products))
	}
	m5AssertSlugSetEqual(t, "final public product slugs", m5ProductSlugs(publicList.Products), []string{"api-margherita", "api-pepperoni", "api-cola", "api-brownie"})
	publicMargherita := m5FindProduct(t, publicList.Products, "api-margherita")
	if publicMargherita.Shape == nil || *publicMargherita.Shape != "round" || publicMargherita.IsVeg == nil || !*publicMargherita.IsVeg {
		t.Errorf("public margherita = %+v, want round/veg", publicMargherita)
	}
	publicCola := m5FindProduct(t, publicList.Products, "api-cola")
	if publicCola.Shape != nil || publicCola.IsVeg != nil {
		t.Errorf("public cola = %+v, want null shape/isVeg", publicCola)
	}

	categoryFilters := []struct {
		slug string
		want []string
	}{
		{"all", []string{"api-margherita", "api-pepperoni", "api-cola", "api-brownie"}},
		{"classic", []string{"api-margherita"}},
		{"veg", []string{"api-margherita"}},
		{"non-veg", []string{"api-pepperoni"}},
		{"special", []string{"api-margherita", "api-pepperoni"}},
		{"beverages", []string{"api-cola"}},
		{"desserts", []string{"api-brownie"}},
	}
	for _, tc := range categoryFilters {
		label := "public /menu/products?category=" + tc.slug
		res := m5FetchProducts(t, app, url.Values{"category": {tc.slug}, "limit": {"100"}})
		if res.Meta.Total != len(tc.want) || len(res.Products) != len(tc.want) {
			t.Errorf("%s total/len = %d/%d, want %d", label, res.Meta.Total, len(res.Products), len(tc.want))
		}
		m5AssertSlugSetEqual(t, label, m5ProductSlugs(res.Products), tc.want)
	}
	dietFilters := []struct {
		diet string
		want []string
	}{
		{"veg", []string{"api-margherita", "api-brownie"}},
		{"non-veg", []string{"api-pepperoni"}},
	}
	for _, tc := range dietFilters {
		label := "public /menu/products?diet=" + tc.diet
		res := m5FetchProducts(t, app, url.Values{"diet": {tc.diet}, "limit": {"100"}})
		if res.Meta.Total != len(tc.want) || len(res.Products) != len(tc.want) {
			t.Errorf("%s total/len = %d/%d, want %d", label, res.Meta.Total, len(res.Products), len(tc.want))
		}
		m5AssertSlugSetEqual(t, label, m5ProductSlugs(res.Products), tc.want)
	}

	margheritaDetail, _ := m5FetchProductDetail(t, app, "api-margherita")
	if margheritaDetail.Shape == nil || *margheritaDetail.Shape != "round" || margheritaDetail.IsVeg == nil || !*margheritaDetail.IsVeg {
		t.Errorf("margherita detail shape/isVeg = %v/%v, want round/true", margheritaDetail.Shape, margheritaDetail.IsVeg)
	}
	m11AssertSmokePricingOptions(t, "public margherita detail customization", margheritaDetail.Customization)
	if len(margheritaDetail.Customization.Toppings) != 1 || margheritaDetail.Customization.Toppings[0].Slug != "cheese" {
		t.Errorf("margherita detail toppings = %+v, want only cheese", margheritaDetail.Customization.Toppings)
	}
	m5AssertStringsEqual(t, "margherita detail allowedToppingIds", margheritaDetail.AllowedToppingID, []string{cheese.ID})

	pepperoniDetail, _ := m5FetchProductDetail(t, app, "api-pepperoni")
	if pepperoniDetail.Shape == nil || *pepperoniDetail.Shape != "square" || pepperoniDetail.IsVeg == nil || *pepperoniDetail.IsVeg {
		t.Errorf("pepperoni detail shape/isVeg = %v/%v, want square/false", pepperoniDetail.Shape, pepperoniDetail.IsVeg)
	}
	if len(pepperoniDetail.Customization.Toppings) != 2 {
		t.Errorf("pepperoni detail toppings = %+v, want all 2 available toppings (default allow-list)", pepperoniDetail.Customization.Toppings)
	} else if pepperoniDetail.Customization.Toppings[0].Slug != "cheese" || pepperoniDetail.Customization.Toppings[1].Slug != "herbs" {
		t.Errorf("pepperoni detail topping slugs = %q/%q, want cheese/herbs",
			pepperoniDetail.Customization.Toppings[0].Slug, pepperoniDetail.Customization.Toppings[1].Slug)
	}
	m5AssertStringsEqual(t, "pepperoni detail allowedToppingIds", pepperoniDetail.AllowedToppingID, []string{cheese.ID, herbs.ID})

	publicOptions, _ := m5FetchOptions(t, app)
	m11AssertSmokePricingOptions(t, "public /menu/options after bootstrap", publicOptions)

	cfg, _ := m5FetchSiteConfig(t, app)
	if cfg.Restaurant.Name != "Bootstrap Bistro Prime" || cfg.Restaurant.Tagline != "Wood fired" ||
		cfg.Restaurant.Description != "Born in tests" || cfg.Restaurant.Phone != "+91 98765 43210" ||
		cfg.Restaurant.Email != "owner@bootstrap.test" || cfg.Restaurant.AddressLine1 != "2 Bootstrap Way" ||
		cfg.Restaurant.AddressLine2 != nil || cfg.Restaurant.City != "Mumbai" || cfg.Restaurant.State != "Maharashtra" ||
		cfg.Restaurant.PostalCode != "400001" || cfg.Restaurant.Country != "IN" ||
		cfg.Restaurant.Latitude != nil || cfg.Restaurant.Longitude != nil || cfg.Restaurant.Currency != "INR" ||
		cfg.Restaurant.Timezone != "Asia/Kolkata" {
		t.Errorf("public site config restaurant after bootstrap = %+v", cfg.Restaurant)
	}
	if cfg.Currency != "INR" || cfg.DeliveryFeePaise != 5900 ||
		cfg.FreeDeliveryThresholdPaise == nil || *cfg.FreeDeliveryThresholdPaise != 59900 ||
		cfg.MinOrderPaise != 15000 || cfg.EstimatedDeliveryMinutes != 60 || !cfg.IsAcceptingOrders ||
		len(cfg.SocialLinks) != 1 || cfg.SocialLinks["instagram"] != "https://instagram.com/bootstrap" {
		t.Errorf("public site config delivery/social after bootstrap = %+v", cfg)
	}
	m11AssertOpeningHoursEqual(t, "public site config opening hours after bootstrap", cfg.OpeningHours, expectedHours)

	quote, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem(cola.ID, 1)))
	threshold := int64(59900)
	m6AssertSummary(t, "bootstrap quote for cola", quote, m6Summary{
		Subtotal:   6000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      11900,
		Currency:   "INR",
		Threshold:  &threshold,
		AmountFree: 53900,
		MinOrder:   15000,
		AmountMin:  9000,
		ETA:        60,
	})

	// Audit: one row per admin write, all attributed to the bootstrap admin.
	adminID := m11AdminUserID(t, app)
	wantAudits := map[string]int{
		"category.create":          2,
		"category.products.update": 1,
		"topping.create":           2,
		"product.create":           4,
		"product.toppings.update":  1,
		"pricing_options.update":   1,
		"settings.update":          1,
		"opening_hours.update":     1,
	}
	totalAudits := 0
	for action, wantCount := range wantAudits {
		rows := m11AuditRows(t, app, action)
		if len(rows) != wantCount {
			t.Errorf("audit %s rows = %d, want %d", action, len(rows), wantCount)
		}
		totalAudits += len(rows)
		for _, row := range rows {
			if row.ActorUserID == nil || *row.ActorUserID != adminID {
				t.Errorf("audit %s actor = %v, want %s", action, row.ActorUserID, adminID)
			}
		}
		switch action {
		case "settings.update":
			if len(rows) == 1 {
				row := rows[0]
				if row.EntityType == nil || *row.EntityType != "restaurant" || row.EntityID == nil || *row.EntityID != restaurantID.String() {
					t.Errorf("settings.update entity = %v/%v, want restaurant/%s", row.EntityType, row.EntityID, restaurantID)
				}
				if got, ok := row.Metadata["catalogVersion"].(float64); !ok || int64(got) != 13 {
					t.Errorf("settings.update metadata catalogVersion = %v, want 13", row.Metadata["catalogVersion"])
				}
			}
		case "opening_hours.update":
			if len(rows) == 1 {
				row := rows[0]
				if row.EntityType == nil || *row.EntityType != "restaurant" || row.EntityID == nil || *row.EntityID != restaurantID.String() {
					t.Errorf("opening_hours.update entity = %v/%v, want restaurant/%s", row.EntityType, row.EntityID, restaurantID)
				}
				if got, ok := row.Metadata["catalogVersion"].(float64); !ok || int64(got) != wantVersion {
					t.Errorf("opening_hours.update metadata catalogVersion = %v, want %d", row.Metadata["catalogVersion"], wantVersion)
				}
			}
		}
	}
	if totalAudits != 13 {
		t.Errorf("bootstrap audit rows = %d, want 13", totalAudits)
	}
	if got := m11CountRows(t, app, `SELECT count(*) FROM audit_logs`); got != 13 {
		t.Errorf("audit_logs table rows = %d, want 13", got)
	}
	if got := m11CatalogVersion(t, app); got != wantVersion {
		t.Errorf("catalog_version after reading bootstrap state = %d, want %d", got, wantVersion)
	}
}
