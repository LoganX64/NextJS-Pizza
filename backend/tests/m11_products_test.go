package tests

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM11AdminProductsListFiltersAndPagination(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)

	t.Run("defaults and pagination", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodGet, m11ProductsPath, nil)
		items, meta := m11ListProducts(t, "GET "+m11ProductsPath, w)
		if meta != (m5PageMeta{Page: 1, Limit: 20, Total: 26, TotalPages: 2}) {
			t.Errorf("default meta = %+v, want {1 20 26 2}", meta)
		}
		if len(items) != 20 {
			t.Errorf("default products len = %d, want 20", len(items))
		}

		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?page=2&limit=10", nil)
		items, meta = m11ListProducts(t, "GET products page2", w)
		if meta != (m5PageMeta{Page: 2, Limit: 10, Total: 26, TotalPages: 3}) {
			t.Errorf("page2 meta = %+v, want {2 10 26 3}", meta)
		}
		if len(items) != 10 {
			t.Errorf("page2 len = %d, want 10", len(items))
		}

		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?page=3&limit=10", nil)
		items, meta = m11ListProducts(t, "GET products page3", w)
		if meta != (m5PageMeta{Page: 3, Limit: 10, Total: 26, TotalPages: 3}) || len(items) != 6 {
			t.Errorf("page3 meta/len = %+v/%d, want {3 10 26 3}/6", meta, len(items))
		}

		// All pages are disjoint and complete.
		seen := map[string]bool{}
		for page := 1; page <= 2; page++ {
			w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?page="+m6IntString(page)+"&limit=20", nil)
			pageItems, _ := m11ListProducts(t, "GET products full page", w)
			for _, p := range pageItems {
				if seen[p.Slug] {
					t.Errorf("duplicate product %q across pages", p.Slug)
				}
				seen[p.Slug] = true
			}
		}
		if len(seen) != 26 {
			t.Errorf("products across pages = %d, want 26", len(seen))
		}
	})

	t.Run("filters", func(t *testing.T) {
		cases := []struct {
			query string
			total int
		}{
			{"categoryType=pizza", 16},
			{"categoryType=beverage", 6},
			{"categoryType=dessert", 4},
			{"categoryType=side", 0},
			{"diet=veg", 14},
			{"diet=non-veg", 6},
			{"isAvailable=true", 26},
			{"isAvailable=false", 0},
			{"categoryType=pizza&diet=veg", 10},
			{"categoryType=pizza&diet=non-veg", 6},
			{"categoryType=beverage&diet=veg", 0},
			{"q=margherita", 1},
			{"q=PEPPERONI", 1},
			{"q=silco", 0},
			{"q=zzz-no-match", 0},
			{"q=cheese", -1},
			{"includeDeleted=false", 26},
			{"includeDeleted=true", 26},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?"+tc.query, nil)
			items, meta := m11ListProducts(t, "GET products "+tc.query, w)
			if tc.total >= 0 && meta.Total != tc.total {
				t.Errorf("%s total = %d, want %d", tc.query, meta.Total, tc.total)
			}
			if tc.total == 0 && len(items) != 0 {
				t.Errorf("%s returned %d items, want 0", tc.query, len(items))
			}
			if tc.query == "q=margherita" && (len(items) != 1 || items[0].Slug != "margherita") {
				t.Errorf("q=margherita items = %v", items)
			}
			if tc.query == "q=PEPPERONI" && len(items) > 0 && items[0].Slug != "pepperoni" {
				t.Errorf("q=PEPPERONI first slug = %q, want pepperoni", items[0].Slug)
			}
		}
	})

	t.Run("query validation", func(t *testing.T) {
		cases := []struct {
			query   string
			details []string
		}{
			{"q=" + strings.Repeat("a", 121), []string{"q|must be at most 120 characters"}},
			{"categoryType=combo", []string{"categoryType|must be one of pizza, beverage, side, dessert"}},
			{"diet=vegan", []string{"diet|must be one of veg, non-veg"}},
			{"isAvailable=maybe", []string{"isAvailable|must be a boolean"}},
			{"includeDeleted=maybe", []string{"includeDeleted|must be a boolean"}},
			{"page=0", []string{"page|must be at least 1"}},
			{"page=abc", []string{"page|must be an integer"}},
			{"limit=0", []string{"limit|must be between 1 and 100"}},
			{"limit=101", []string{"limit|must be between 1 and 100"}},
			{"limit=abc", []string{"limit|must be an integer"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?"+tc.query, nil)
			m11ExpectValidation(t, "GET products "+tc.query, w, tc.details...)
		}
	})

	t.Run("availability and deleted filters", func(t *testing.T) {
		// Toggle seed product availability through the admin API.
		pepsiID := m5ProductID(t, app, "pepsi").String()
		w := m11Do(t, app, token, http.MethodPatch, m11ProductsPath+"/"+pepsiID+"/availability", map[string]any{"isAvailable": false})
		prod, _ := m11DecodeProduct(t, "disable pepsi", w, http.StatusOK)
		if prod.IsAvailable {
			t.Errorf("pepsi still available after toggle")
		}

		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?isAvailable=true", nil)
		_, meta := m11ListProducts(t, "GET available products", w)
		if meta.Total != 25 {
			t.Errorf("isAvailable=true total = %d, want 25", meta.Total)
		}
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?isAvailable=false", nil)
		items, meta := m11ListProducts(t, "GET unavailable products", w)
		if meta.Total != 1 || len(items) != 1 || items[0].Slug != "pepsi" {
			t.Errorf("isAvailable=false = total %d items %v, want pepsi only", meta.Total, items)
		}
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?categoryType=beverage&isAvailable=false", nil)
		items, meta = m11ListProducts(t, "GET unavailable beverages", w)
		if meta.Total != 1 || len(items) != 1 || items[0].Slug != "pepsi" {
			t.Errorf("unavailable beverages = total %d items %v, want pepsi", meta.Total, items)
		}

		// Soft-deleted product is hidden from the default admin list but visible with includeDeleted=true.
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("m11-list-deleted", nil))
		created, _ := m11DecodeProduct(t, "create deleted temp", w, http.StatusCreated)
		w = m11Do(t, app, token, http.MethodDelete, m11ProductsPath+"/"+created.ID, nil)
		m11ExpectNoContent(t, "delete temp", w)

		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath, nil)
		_, meta = m11ListProducts(t, "GET products default after delete", w)
		if meta.Total != 26 {
			t.Errorf("default admin total after delete = %d, want 26", meta.Total)
		}
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?includeDeleted=true&limit=100", nil)
		all, meta := m11ListProducts(t, "GET products includeDeleted", w)
		if meta.Total != 27 || len(all) != 27 {
			t.Errorf("includeDeleted total/len = %d/%d, want 27/27", meta.Total, len(all))
		}
		m11FindAdminProduct(t, all, "m11-list-deleted")

		// Admin detail still returns a soft-deleted product by ID.
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"/"+created.ID, nil)
		deletedProd, _ := m11DecodeProduct(t, "GET deleted product", w, http.StatusOK)
		if deletedProd.Slug != "m11-list-deleted" {
			t.Errorf("deleted product detail slug = %q", deletedProd.Slug)
		}
	})

	t.Run("detail not found", func(t *testing.T) {
		seeded := m5ProductID(t, app, "margherita").String()
		w := m11Do(t, app, token, http.MethodGet, m11ProductsPath+"/"+seeded, nil)
		prod, _ := m11DecodeProduct(t, "GET seeded product", w, http.StatusOK)
		if prod.Slug != "margherita" || prod.CategoryType != "pizza" || prod.Shape == nil || *prod.Shape != "round" {
			t.Errorf("seeded product = %+v", prod)
		}
		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"/"+id, nil)
			m8ExpectNotFound(t, "GET unknown product "+id, w, "product not found")
		}
	})
}

func TestM11AdminProductCreateValidationAndPersistence(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	classicID := m11CategoryID(t, app, "classic").String()
	vegID := m11CategoryID(t, app, "veg").String()

	t.Run("create validation", func(t *testing.T) {
		cases := []struct {
			name    string
			mutate  func(map[string]any)
			details []string
		}{
			{
				name: "missing required fields",
				mutate: func(b map[string]any) {
					for _, key := range []string{"slug", "name", "description", "imageUrl", "categoryType", "basePricePaise", "isVeg"} {
						delete(b, key)
					}
				},
				details: []string{
					"slug|is required",
					"name|is required",
					"description|is required",
					"imageUrl|must be a non-empty rooted path or absolute http(s) URL",
					"categoryType|is required",
					"basePricePaise|is required",
				},
			},
			{
				name:    "null description",
				mutate:  func(b map[string]any) { b["description"] = nil },
				details: []string{"description|is required"},
			},
			{
				name:    "invalid slug",
				mutate:  func(b map[string]any) { b["slug"] = "Bad Slug" },
				details: []string{"slug|must contain only lowercase letters, digits and hyphens"},
			},
			{
				name:    "blank name",
				mutate:  func(b map[string]any) { b["name"] = "   " },
				details: []string{"name|is required"},
			},
			{
				name:    "long name",
				mutate:  func(b map[string]any) { b["name"] = strings.Repeat("a", 121) },
				details: []string{"name|must be at most 120 characters"},
			},
			{
				name:    "long description",
				mutate:  func(b map[string]any) { b["description"] = strings.Repeat("d", 2001) },
				details: []string{"description|must be at most 2000 characters"},
			},
			{
				name:    "empty image",
				mutate:  func(b map[string]any) { b["imageUrl"] = "" },
				details: []string{"imageUrl|must be a non-empty rooted path or absolute http(s) URL"},
			},
			{
				name:    "protocol relative image",
				mutate:  func(b map[string]any) { b["imageUrl"] = "//evil.example.com/x.png" },
				details: []string{"imageUrl|must be a non-empty rooted path or absolute http(s) URL"},
			},
			{
				name:    "ftp image",
				mutate:  func(b map[string]any) { b["imageUrl"] = "ftp://example.com/x.png" },
				details: []string{"imageUrl|must be a non-empty rooted path or absolute http(s) URL"},
			},
			{
				name:    "relative image without slash",
				mutate:  func(b map[string]any) { b["imageUrl"] = "images/x.png" },
				details: []string{"imageUrl|must be a non-empty rooted path or absolute http(s) URL"},
			},
			{
				name:    "invalid categoryType",
				mutate:  func(b map[string]any) { b["categoryType"] = "combo" },
				details: []string{"categoryType|must be one of pizza, beverage, side, dessert"},
			},
			{
				name:    "null categoryType",
				mutate:  func(b map[string]any) { b["categoryType"] = nil },
				details: []string{"categoryType|is required"},
			},
			{
				name:    "negative price",
				mutate:  func(b map[string]any) { b["basePricePaise"] = -1 },
				details: []string{"basePricePaise|must be at least 0"},
			},
			{
				name:    "null price",
				mutate:  func(b map[string]any) { b["basePricePaise"] = nil },
				details: []string{"basePricePaise|is required"},
			},
			{
				name:    "pizza missing isVeg",
				mutate:  func(b map[string]any) { delete(b, "isVeg") },
				details: []string{"isVeg|is required for pizzas"},
			},
			{
				name:    "pizza null isVeg",
				mutate:  func(b map[string]any) { b["isVeg"] = nil },
				details: []string{"isVeg|is required for pizzas"},
			},
			{
				name:    "pizza invalid shape",
				mutate:  func(b map[string]any) { b["shape"] = "triangle" },
				details: []string{"shape|must be one of round, square"},
			},
			{
				name: "non-pizza shape rejected",
				mutate: func(b map[string]any) {
					b["categoryType"] = "beverage"
					delete(b, "isVeg")
					b["shape"] = "round"
				},
				details: []string{"shape|must be null for non-pizza products"},
			},
			{
				name: "popular rank missing",
				mutate: func(b map[string]any) {
					b["isPopular"] = true
				},
				details: []string{"popularRank|is required when isPopular is true"},
			},
			{
				name: "popular rank zero",
				mutate: func(b map[string]any) {
					b["isPopular"] = true
					b["popularRank"] = 0
				},
				details: []string{"popularRank|must be at least 1"},
			},
			{
				name: "popular rank without flag",
				mutate: func(b map[string]any) {
					b["isPopular"] = false
					b["popularRank"] = 1
				},
				details: []string{"popularRank|must be null when isPopular is false"},
			},
			{
				name: "popular tag too long",
				mutate: func(b map[string]any) {
					b["isPopular"] = true
					b["popularRank"] = 701
					b["popularTag"] = strings.Repeat("t", 41)
				},
				details: []string{"popularTag|must be at most 40 characters"},
			},
			{
				name: "recommendation rank missing",
				mutate: func(b map[string]any) {
					b["isRecommended"] = true
				},
				details: []string{"recommendationRank|is required when isRecommended is true"},
			},
			{
				name: "recommendation rank zero",
				mutate: func(b map[string]any) {
					b["isRecommended"] = true
					b["recommendationRank"] = 0
				},
				details: []string{"recommendationRank|must be at least 1"},
			},
			{
				name: "recommendation rank without flag",
				mutate: func(b map[string]any) {
					b["isRecommended"] = false
					b["recommendationRank"] = 1
				},
				details: []string{"recommendationRank|must be null when isRecommended is false"},
			},
			{
				name:    "categoryIds invalid uuid",
				mutate:  func(b map[string]any) { b["categoryIds"] = []string{"nope"} },
				details: []string{"categoryIds|contains an invalid id"},
			},
			{
				name:    "categoryIds duplicate",
				mutate:  func(b map[string]any) { b["categoryIds"] = []string{classicID, classicID} },
				details: []string{"categoryIds|contains duplicate ids"},
			},
			{
				name:    "categoryIds unknown",
				mutate:  func(b map[string]any) { b["categoryIds"] = []string{uuid.NewString()} },
				details: []string{"categoryIds|contains an unknown category"},
			},
			{
				name:    "categoryIds dynamic",
				mutate:  func(b map[string]any) { b["categoryIds"] = []string{vegID} },
				details: []string{"categoryIds|must reference curated categories only"},
			},
		}
		for _, tc := range cases {
			body := m11ProductCreateBody("valid-slug", nil)
			tc.mutate(body)
			w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, body)
			env := m11ExpectError(t, tc.name, w, http.StatusBadRequest, response.CodeValidationError, "validation failed")
			m11AssertDetailsContain(t, tc.name, env, tc.details...)
		}

		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, `{"slug":"x","unknown":true}`)
		m11ExpectInvalidBody(t, "unknown field", w)
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, `[1,2]`)
		m11ExpectInvalidBody(t, "non-object", w)
	})

	var createdID string
	t.Run("create pizza defaults and persistence", func(t *testing.T) {
		beforeProducts := m11CountRows(t, app, `SELECT COUNT(*) FROM products`)
		versionBefore := m11CatalogVersion(t, app)
		body := map[string]any{
			"slug":           "m11-test-pizza",
			"name":           "  Test Pizza  ",
			"description":    "A test pizza",
			"imageUrl":       "https://cdn.example.com/test-pizza.png",
			"categoryType":   "pizza",
			"basePricePaise": 0,
			"isVeg":          true,
			"categoryIds":    []string{classicID},
		}
		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, body)
		prod, raw := m11DecodeProduct(t, "create pizza", w, http.StatusCreated)
		createdID = prod.ID
		if prod.Slug != "m11-test-pizza" || prod.Name != "Test Pizza" || prod.BasePricePaise != 0 {
			t.Errorf("created product = %+v", prod)
		}
		if prod.Shape == nil || *prod.Shape != "round" {
			t.Errorf("pizza default shape = %v, want round", prod.Shape)
		}
		if prod.IsVeg == nil || !*prod.IsVeg {
			t.Errorf("pizza isVeg = %v, want true", prod.IsVeg)
		}
		if !prod.IsAvailable || prod.IsPopular || prod.IsRecommended || prod.PopularRank != nil || prod.RecommendationRank != nil || prod.PopularTag != nil || prod.SortOrder != 0 {
			t.Errorf("pizza default flags = %+v", prod)
		}
		for _, key := range []string{"popularRank", "popularTag", "recommendationRank"} {
			if string(raw[key]) != "null" {
				t.Errorf("created product raw %s = %s, want null", key, raw[key])
			}
		}
		if got := m11CountRows(t, app, `SELECT COUNT(*) FROM products`); got != beforeProducts+1 {
			t.Errorf("products count = %d, want %d", got, beforeProducts+1)
		}
		if got := m11CountRows(t, app, `SELECT COUNT(*) FROM product_categories WHERE product_id = $1 AND category_id = $2`, createdID, classicID); got != 1 {
			t.Errorf("created product category membership count = %d, want 1", got)
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after create = %d, want %d", got, versionBefore+1)
		}

		rows := m11AuditRows(t, app, "product.create")
		if len(rows) == 0 {
			t.Fatalf("missing product.create audit rows")
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID || last.EntityType == nil || *last.EntityType != "product" || last.EntityID == nil || *last.EntityID != prod.ID {
			t.Errorf("product.create audit row = %+v", last)
		}
		if last.Metadata["slug"] != "m11-test-pizza" || last.Metadata["categoryType"] != "pizza" {
			t.Errorf("product.create metadata = %v", last.Metadata)
		}

		// Public detail immediately includes the new product.
		detail, _ := m5FetchProductDetail(t, app, "m11-test-pizza")
		if detail.ID != prod.ID || detail.Name != "Test Pizza" || detail.Shape == nil || *detail.Shape != "round" || detail.CategoryType != "pizza" {
			t.Errorf("public detail of created product = %+v", detail)
		}
		if len(detail.Customization.Sizes) != 3 || len(detail.Customization.Crusts) != 2 {
			t.Errorf("public detail customization sizes/crusts = %d/%d, want 3/2", len(detail.Customization.Sizes), len(detail.Customization.Crusts))
		}
		classicList := m5FetchProducts(t, app, mapQuery("category", "classic"))
		found := false
		for _, slug := range m5ProductSlugs(classicList.Products) {
			if slug == "m11-test-pizza" {
				found = true
			}
		}
		if !found {
			t.Errorf("created product missing from public classic listing")
		}
	})

	t.Run("duplicate slug conflict", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("margherita", nil))
		m11ExpectError(t, "duplicate seed slug", w, http.StatusConflict, response.CodeConflict, "product slug already exists")
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("m11-test-pizza", nil))
		m11ExpectError(t, "duplicate new slug", w, http.StatusConflict, response.CodeConflict, "product slug already exists")
	})

	t.Run("unique popular and recommendation ranks", func(t *testing.T) {
		makeRanked := func(slug string, popularRank, recommendationRank int) map[string]any {
			body := m11ProductCreateBody(slug, nil)
			body["isPopular"] = true
			body["popularRank"] = popularRank
			body["popularTag"] = "  Bestseller  "
			body["isRecommended"] = true
			body["recommendationRank"] = recommendationRank
			return body
		}
		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, makeRanked("ranked-a", 801, 801))
		rankedA, _ := m11DecodeProduct(t, "create ranked a", w, http.StatusCreated)
		if rankedA.PopularRank == nil || *rankedA.PopularRank != 801 || rankedA.RecommendationRank == nil || *rankedA.RecommendationRank != 801 {
			t.Errorf("ranked a ranks = %v/%v", rankedA.PopularRank, rankedA.RecommendationRank)
		}
		if rankedA.PopularTag == nil || *rankedA.PopularTag != "Bestseller" {
			t.Errorf("ranked a popularTag = %v, want trimmed Bestseller", rankedA.PopularTag)
		}

		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, makeRanked("ranked-b", 801, 802))
		m11ExpectValidation(t, "duplicate popular rank", w, "popularRank|must be unique among popular products")
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, makeRanked("ranked-c", 802, 801))
		m11ExpectValidation(t, "duplicate recommendation rank", w, "recommendationRank|must be unique among recommended products")

		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, makeRanked("ranked-d", 802, 802))
		_, _ = m11DecodeProduct(t, "create ranked d", w, http.StatusCreated)
	})

	t.Run("create non-pizza and side", func(t *testing.T) {
		beverage := map[string]any{
			"slug":           "m11-test-beverage",
			"name":           "Test Cola",
			"description":    "Cold drink",
			"imageUrl":       "/icons/drink.png",
			"categoryType":   "beverage",
			"basePricePaise": 5000,
		}
		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, beverage)
		prod, raw := m11DecodeProduct(t, "create beverage", w, http.StatusCreated)
		if prod.CategoryType != "beverage" || prod.Shape != nil || prod.IsVeg != nil || !prod.IsAvailable {
			t.Errorf("created beverage = %+v", prod)
		}
		if string(raw["shape"]) != "null" || string(raw["isVeg"]) != "null" {
			t.Errorf("beverage raw shape/isVeg = %s/%s, want null/null", raw["shape"], raw["isVeg"])
		}
		detail, _ := m5FetchProductDetail(t, app, "m11-test-beverage")
		if detail.CategoryType != "beverage" || detail.Shape != nil || detail.IsVeg != nil {
			t.Errorf("public beverage detail = %+v", detail)
		}

		side := map[string]any{
			"slug":           "m11-test-side",
			"name":           "Garlic Bread",
			"description":    "Side item",
			"imageUrl":       "https://cdn.example.com/side.png",
			"categoryType":   "side",
			"basePricePaise": 9900,
			"isAvailable":    false,
		}
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, side)
		sideProd, _ := m11DecodeProduct(t, "create side", w, http.StatusCreated)
		if sideProd.IsAvailable || sideProd.Shape != nil || sideProd.IsVeg != nil {
			t.Errorf("created side = %+v", sideProd)
		}
		// Unavailable products stay resolvable publicly.
		sideDetail, _ := m5FetchProductDetail(t, app, "m11-test-side")
		if sideDetail.IsAvailable {
			t.Errorf("unavailable side detail isAvailable = true")
		}
	})

	t.Run("create square pizza and curated memberships", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, m11CategoryCreateBody("m11-curated", "M11 Curated"))
		cat, _ := m11DecodeCategory(t, "create curated", w, http.StatusCreated)

		body := m11ProductCreateBody("m11-square-pizza", []string{classicID, cat.ID})
		body["shape"] = "square"
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, body)
		prod, raw := m11DecodeProduct(t, "create square pizza", w, http.StatusCreated)
		if prod.Shape == nil || *prod.Shape != "square" {
			t.Errorf("square pizza shape = %v", prod.Shape)
		}
		if string(raw["shape"]) != `"square"` {
			t.Errorf("square pizza raw shape = %s", raw["shape"])
		}
		// Membership order follows categoryIds array order starting at 0.
		rows, err := app.pool.Query(t.Context(), `
			SELECT category_id, sort_order FROM product_categories
			WHERE product_id = $1 ORDER BY sort_order ASC`, prod.ID)
		if err != nil {
			t.Fatalf("query product categories: %v", err)
		}
		defer rows.Close()
		var gotIDs []string
		var gotSorts []int
		for rows.Next() {
			var id uuid.UUID
			var sortOrder int
			if err := rows.Scan(&id, &sortOrder); err != nil {
				t.Fatalf("scan product categories: %v", err)
			}
			gotIDs = append(gotIDs, id.String())
			gotSorts = append(gotSorts, sortOrder)
		}
		m5AssertStringsEqual(t, "product category ids", gotIDs, []string{classicID, cat.ID})
		if !reflect.DeepEqual(gotSorts, []int{0, 1}) {
			t.Errorf("product category sort orders = %v, want [0 1]", gotSorts)
		}
	})
}

func TestM11AdminProductUpdateAvailabilityDeleteAndSnapshots(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	classicID := m11CategoryID(t, app, "classic").String()
	vegID := m11CategoryID(t, app, "veg").String()

	tempBody := m11ProductCreateBody("m11-update-temp", []string{classicID})
	tempBody["isPopular"] = true
	tempBody["popularRank"] = 811
	tempBody["popularTag"] = "Hot"
	tempBody["isRecommended"] = true
	tempBody["recommendationRank"] = 811
	w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, tempBody)
	temp, _ := m11DecodeProduct(t, "create update temp", w, http.StatusCreated)
	tempID := temp.ID

	t.Run("update validation", func(t *testing.T) {
		path := m11ProductsPath + "/" + tempID
		cases := []struct {
			name    string
			path    string
			body    any
			details []string
		}{
			{"empty patch", path, map[string]any{}, []string{"body|at least one field is required"}},
			{"null slug", path, map[string]any{"slug": nil}, []string{"slug|must be a string"}},
			{"null name", path, map[string]any{"name": nil}, []string{"name|must be a string"}},
			{"null description", path, map[string]any{"description": nil}, []string{"description|must be a string"}},
			{"null imageUrl", path, map[string]any{"imageUrl": nil}, []string{"imageUrl|must be a string"}},
			{"null categoryType", path, map[string]any{"categoryType": nil}, []string{"categoryType|must be a string"}},
			{"null basePricePaise", path, map[string]any{"basePricePaise": nil}, []string{"basePricePaise|must be an integer"}},
			{"null isAvailable", path, map[string]any{"isAvailable": nil}, []string{"isAvailable|must be a boolean"}},
			{"null isPopular", path, map[string]any{"isPopular": nil}, []string{"isPopular|must be a boolean"}},
			{"null isRecommended", path, map[string]any{"isRecommended": nil}, []string{"isRecommended|must be a boolean"}},
			{"null sortOrder", path, map[string]any{"sortOrder": nil}, []string{"sortOrder|must be an integer"}},
			{"null categoryIds", path, map[string]any{"categoryIds": nil}, []string{"categoryIds|must be an array"}},
			{"invalid slug", path, map[string]any{"slug": "Bad Slug"}, []string{"slug|must contain only lowercase letters, digits and hyphens"}},
			{"blank name", path, map[string]any{"name": "   "}, []string{"name|is required"}},
			{"long name", path, map[string]any{"name": strings.Repeat("a", 121)}, []string{"name|must be at most 120 characters"}},
			{"long description", path, map[string]any{"description": strings.Repeat("d", 2001)}, []string{"description|must be at most 2000 characters"}},
			{"invalid image", path, map[string]any{"imageUrl": "ftp://x/y.png"}, []string{"imageUrl|must be a non-empty rooted path or absolute http(s) URL"}},
			{"invalid categoryType", path, map[string]any{"categoryType": "combo"}, []string{"categoryType|must be one of pizza, beverage, side, dessert"}},
			{"negative price", path, map[string]any{"basePricePaise": -5}, []string{"basePricePaise|must be at least 0"}},
			{"pizza null isVeg", path, map[string]any{"isVeg": nil}, []string{"isVeg|is required for pizzas"}},
			{"invalid shape", path, map[string]any{"shape": "triangle"}, []string{"shape|must be one of round, square"}},
			{"popular rank required", path, map[string]any{"isPopular": true, "popularRank": nil}, []string{"popularRank|is required when isPopular is true"}},
			{"recommendation rank required", path, map[string]any{"isRecommended": true, "recommendationRank": nil}, []string{"recommendationRank|is required when isRecommended is true"}},
			{"categoryIds dynamic", path, map[string]any{"categoryIds": []string{vegID}}, []string{"categoryIds|must reference curated categories only"}},
			{"categoryIds unknown", path, map[string]any{"categoryIds": []string{uuid.NewString()}}, []string{"categoryIds|contains an unknown category"}},
			{"non-pizza shape", m11ProductsPath + "/" + m5ProductID(t, app, "pepsi").String(), map[string]any{"shape": "round"}, []string{"shape|must be null for non-pizza products"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPatch, tc.path, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}
		w := m11Do(t, app, token, http.MethodPatch, path, `{"name":"x","unknown":1}`)
		m11ExpectInvalidBody(t, "unknown field", w)
		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodPatch, m11ProductsPath+"/"+id, map[string]any{"name": "X"})
			m8ExpectNotFound(t, "patch unknown product "+id, w, "product not found")
		}
	})

	t.Run("update business rules", func(t *testing.T) {
		path := m11ProductsPath + "/" + tempID

		w := m11Do(t, app, token, http.MethodPatch, path, map[string]any{"slug": "margherita"})
		m11ExpectError(t, "duplicate slug update", w, http.StatusConflict, response.CodeConflict, "product slug already exists")

		// Turning off the flags auto-nulls their ranks.
		versionBefore := m11CatalogVersion(t, app)
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isPopular": false})
		prod, raw := m11DecodeProduct(t, "disable popular", w, http.StatusOK)
		if prod.IsPopular || prod.PopularRank != nil || string(raw["popularRank"]) != "null" {
			t.Errorf("disabled popular = %+v raw rank %s", prod, raw["popularRank"])
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("version after update = %d, want %d", got, versionBefore+1)
		}
		// Explicit non-null rank with flag false is rejected.
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isPopular": false, "popularRank": 3})
		m11ExpectValidation(t, "rank with flag false", w, "popularRank|must be null when isPopular is false")
		// Turning it back on requires a rank.
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isPopular": true})
		m11ExpectValidation(t, "flag on without rank", w, "popularRank|is required when isPopular is true")
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isPopular": true, "popularRank": 812})
		prod, _ = m11DecodeProduct(t, "re-enable popular", w, http.StatusOK)
		if !prod.IsPopular || prod.PopularRank == nil || *prod.PopularRank != 812 {
			t.Errorf("re-enabled popular = %+v", prod)
		}

		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isRecommended": false})
		prod, _ = m11DecodeProduct(t, "disable recommended", w, http.StatusOK)
		if prod.IsRecommended || prod.RecommendationRank != nil {
			t.Errorf("disabled recommended = %+v", prod)
		}
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isRecommended": false, "recommendationRank": 3})
		m11ExpectValidation(t, "recommendation rank with flag false", w, "recommendationRank|must be null when isRecommended is false")

		// Rank conflicts on update.
		otherBody := m11ProductCreateBody("m11-rank-other", nil)
		otherBody["isPopular"] = true
		otherBody["popularRank"] = 813
		otherBody["isRecommended"] = true
		otherBody["recommendationRank"] = 813
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, otherBody)
		other, _ := m11DecodeProduct(t, "create rank other", w, http.StatusCreated)
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"popularRank": 813})
		m11ExpectValidation(t, "update popular rank conflict", w, "popularRank|must be unique among popular products")
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isRecommended": true, "recommendationRank": 813})
		m11ExpectValidation(t, "update recommendation rank conflict", w, "recommendationRank|must be unique among recommended products")

		// Full successful update.
		versionBefore = m11CatalogVersion(t, app)
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{
			"name":           "  Updated Name  ",
			"description":    "Updated description",
			"imageUrl":       "https://cdn.example.com/updated.png",
			"basePricePaise": 25000,
			"isVeg":          false,
			"shape":          "square",
			"sortOrder":      7,
			"popularTag":     "  Spicy  ",
			"categoryIds":    []string{},
		})
		prod, _ = m11DecodeProduct(t, "full update", w, http.StatusOK)
		if prod.Name != "Updated Name" || prod.Description != "Updated description" || prod.ImageURL != "https://cdn.example.com/updated.png" ||
			prod.BasePricePaise != 25000 || prod.IsVeg == nil || *prod.IsVeg || prod.Shape == nil || *prod.Shape != "square" ||
			prod.SortOrder != 7 || prod.PopularTag == nil || *prod.PopularTag != "Spicy" {
			t.Errorf("updated product = %+v", prod)
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("version after full update = %d, want %d", got, versionBefore+1)
		}
		if got := m11CountRows(t, app, `SELECT COUNT(*) FROM product_categories WHERE product_id = $1`, tempID); got != 0 {
			t.Errorf("categories count after clearing = %d, want 0", got)
		}
		row := m11AuditRows(t, app, "product.update")
		if len(row) == 0 || row[len(row)-1].EntityID == nil || *row[len(row)-1].EntityID != tempID {
			t.Errorf("product.update audit rows = %+v", row)
		}
		detail, _ := m5FetchProductDetail(t, app, "m11-update-temp")
		if detail.Name != "Updated Name" || detail.Shape == nil || *detail.Shape != "square" {
			t.Errorf("public updated detail = %+v", detail)
		}
		if other.Slug != "m11-rank-other" {
			t.Errorf("created rank other slug = %q", other.Slug)
		}
	})

	t.Run("availability toggle", func(t *testing.T) {
		pepsiID := m5ProductID(t, app, "pepsi").String()
		path := m11ProductsPath + "/" + pepsiID + "/availability"

		w := m11Do(t, app, token, http.MethodPatch, path, map[string]any{})
		m11ExpectValidation(t, "missing isAvailable", w, "isAvailable|is required")
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isAvailable": nil})
		m11ExpectValidation(t, "null isAvailable", w, "isAvailable|is required")
		w = m11Do(t, app, token, http.MethodPatch, path, `{"isAvailable":false,"extra":1}`)
		m11ExpectInvalidBody(t, "unknown availability field", w)
		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodPatch, m11ProductsPath+"/"+id+"/availability", map[string]any{"isAvailable": false})
			m8ExpectNotFound(t, "availability unknown "+id, w, "product not found")
		}

		versionBefore := m11CatalogVersion(t, app)
		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isAvailable": false})
		prod, _ := m11DecodeProduct(t, "disable pepsi", w, http.StatusOK)
		if prod.IsAvailable {
			t.Errorf("pepsi isAvailable = true after disabling")
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("version after availability = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "product.availability.update")
		if len(rows) == 0 || rows[len(rows)-1].EntityID == nil || *rows[len(rows)-1].EntityID != pepsiID || rows[len(rows)-1].Metadata["isAvailable"] != false {
			t.Errorf("product.availability.update audit rows = %+v", rows)
		}

		// Public list omits unavailable by default; availableOnly=false shows it.
		def := m5FetchProducts(t, app, mapQuery("availableOnly", "true"))
		for _, p := range def.Products {
			if p.Slug == "pepsi" {
				t.Errorf("unavailable pepsi present in default public listing")
			}
		}
		all := m5FetchProducts(t, app, mapQuery("availableOnly", "false"))
		gotPepsi := m5FindProduct(t, all.Products, "pepsi")
		if gotPepsi.IsAvailable {
			t.Errorf("pepsi isAvailable = true in availableOnly=false")
		}

		// Pricing quote rejects unavailable products with 409.
		w = m6Post(t, app, m6Items(m6SimpleItem("pepsi", 1)))
		env := m3ExpectError(t, w, http.StatusConflict, response.CodeProductUnavailable)
		if env.Error.Message != "one or more products are unavailable" {
			t.Errorf("quote unavailable message = %q", env.Error.Message)
		}
		m6AssertDetails(t, "quote unavailable pepsi", env.Error.Details, "items[0]|product is unavailable")

		w = m11Do(t, app, token, http.MethodPatch, path, map[string]any{"isAvailable": true})
		prod, _ = m11DecodeProduct(t, "re-enable pepsi", w, http.StatusOK)
		if !prod.IsAvailable {
			t.Errorf("pepsi isAvailable = false after re-enabling")
		}
		q, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 1)))
		m6AssertSummary(t, "quote re-enabled pepsi", q, m6SeedSummary(6000, 4900, 10900, 43900))
	})

	t.Run("delete preserves old order snapshot", func(t *testing.T) {
		userID, userToken := m7NewUser(t, app, "m11-snapshot-user@example.com")
		if userID == uuid.Nil {
			t.Fatal("snapshot user id is nil")
		}
		cheeseID := m11ToppingIDString(t, app, "cheese")
		order := m7CreateOrder(t, app, userToken, m7CheckoutBody(
			[]map[string]any{m6PizzaItem("margherita", "small", "thin", []string{cheeseID}, 1)},
			m7InlineAddress(),
		))
		if len(order.Items) != 1 || order.Items[0].ProductSlug != "margherita" {
			t.Fatalf("snapshot order items = %+v", order.Items)
		}
		beforeItems := append([]m7OrderItem(nil), order.Items...)

		margheritaID := m5ProductID(t, app, "margherita").String()
		versionBefore := m11CatalogVersion(t, app)
		w := m11Do(t, app, token, http.MethodDelete, m11ProductsPath+"/"+margheritaID, nil)
		m11ExpectNoContent(t, "delete margherita", w)
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("version after delete = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "product.delete")
		if len(rows) == 0 || rows[len(rows)-1].EntityID == nil || *rows[len(rows)-1].EntityID != margheritaID || rows[len(rows)-1].Metadata["slug"] != "margherita" {
			t.Errorf("product.delete audit rows = %+v", rows)
		}

		// Public detail now 404; public lists omit it.
		w = m5Get(t, app, "/api/v1/menu/products/margherita")
		m3ExpectError(t, w, http.StatusNotFound, "NOT_FOUND")
		list := m5FetchProducts(t, app, mapQuery("category", "classic"))
		for _, slug := range m5ProductSlugs(list.Products) {
			if slug == "margherita" {
				t.Errorf("soft-deleted margherita still returned in classic listing")
			}
		}
		all := m11ListCategoriesOK(t, app, token)
		// 26 seeded + 2 products created by this test (temp, rank other) - margherita.
		if cat := m11FindCategory(t, all, "all"); cat.ProductCount != 27 {
			t.Errorf("all productCount after delete = %d, want 27", cat.ProductCount)
		}
		if cat := m11FindCategory(t, all, "classic"); cat.ProductCount != 5 {
			t.Errorf("classic productCount after delete = %d, want 5", cat.ProductCount)
		}

		// Admin detail by ID still resolves, list hides it unless includeDeleted=true.
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"/"+margheritaID, nil)
		deleted, _ := m11DecodeProduct(t, "admin get deleted", w, http.StatusOK)
		if deleted.Slug != "margherita" {
			t.Errorf("deleted product detail slug = %q", deleted.Slug)
		}
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?q=margherita", nil)
		_, meta := m11ListProducts(t, "list deleted hidden", w)
		if meta.Total != 0 {
			t.Errorf("default admin list q=margherita total = %d, want 0", meta.Total)
		}
		w = m11Do(t, app, token, http.MethodGet, m11ProductsPath+"?q=margherita&includeDeleted=true", nil)
		items, meta := m11ListProducts(t, "list deleted included", w)
		if meta.Total != 1 || len(items) != 1 || items[0].Slug != "margherita" {
			t.Errorf("includeDeleted q=margherita total/items = %d/%v, want 1/margherita", meta.Total, items)
		}

		// Old order still returns the frozen snapshot untouched.
		after := m7OrderGetOK(t, app, userToken, order.ID)
		if !reflect.DeepEqual(beforeItems, after.Items) {
			t.Errorf("order snapshot changed after product delete:\nbefore=%+v\nafter=%+v", beforeItems, after.Items)
		}

		// Mutations and repeat delete on the soft-deleted product are 404.
		for _, tc := range []struct {
			name   string
			method string
			path   string
			body   any
		}{
			{"delete again", http.MethodDelete, m11ProductsPath + "/" + margheritaID, nil},
			{"patch", http.MethodPatch, m11ProductsPath + "/" + margheritaID, map[string]any{"name": "X"}},
			{"availability", http.MethodPatch, m11ProductsPath + "/" + margheritaID + "/availability", map[string]any{"isAvailable": false}},
			{"toppings", http.MethodPut, m11ProductsPath + "/" + margheritaID + "/toppings", map[string]any{"toppingIds": []string{}}},
		} {
			w = m11Do(t, app, token, tc.method, tc.path, tc.body)
			m8ExpectNotFound(t, tc.name, w, "product not found")
		}

		// Soft-deleted slug still occupies uniqueness.
		w = m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("margherita", nil))
		m11ExpectError(t, "recreate deleted slug", w, http.StatusConflict, response.CodeConflict, "product slug already exists")
	})
}
