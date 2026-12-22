package tests

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM11AdminCategoriesListSeeded(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	versionBefore := m11CatalogVersion(t, app)

	items := m11ListCategoriesOK(t, app, token)
	if len(items) != 7 {
		t.Fatalf("GET %s returned %d categories, want 7", m11CategoriesPath, len(items))
	}

	type want struct {
		sortOrder    int
		kind         string
		productCount int
	}
	expected := map[string]want{
		"all":       {0, "dynamic", 26},
		"classic":   {1, "curated", 6},
		"veg":       {2, "dynamic", 10},
		"non-veg":   {3, "dynamic", 6},
		"special":   {4, "curated", 6},
		"beverages": {5, "dynamic", 6},
		"desserts":  {6, "dynamic", 4},
	}
	for slug, want := range expected {
		cat := m11FindCategory(t, items, slug)
		if cat.ID == "" {
			t.Errorf("category %q has empty id", slug)
		}
		if cat.SortOrder != want.sortOrder || cat.Kind != want.kind || cat.ProductCount != want.productCount {
			t.Errorf("category %q = sortOrder %d kind %q count %d, want %+v", slug, cat.SortOrder, cat.Kind, cat.ProductCount, want)
		}
		if cat.Name == "" || !cat.IsActive {
			t.Errorf("category %q = name %q active %t, want non-empty active", slug, cat.Name, cat.IsActive)
		}
	}
	for _, cat := range items {
		if _, ok := expected[cat.Slug]; !ok {
			t.Errorf("unexpected seeded category %q", cat.Slug)
		}
	}

	// Ordering is sort_order, name, id.
	prev := -1
	for i, cat := range items {
		if cat.SortOrder < prev {
			t.Errorf("categories not sorted by sortOrder at %d (%q sort=%d)", i, cat.Slug, cat.SortOrder)
		}
		prev = cat.SortOrder
	}

	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after read = %d, want %d", got, versionBefore)
	}
}

func TestM11AdminCategoryCreateUpdateValidationAndDynamicRules(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)

	t.Run("create validation", func(t *testing.T) {
		cases := []struct {
			name    string
			body    any
			details []string
		}{
			{"empty body", map[string]any{}, []string{"slug|is required", "name|is required", "kind|must be curated"}},
			{"bad slug", map[string]any{"slug": "Bad Slug", "name": "X", "kind": "curated"}, []string{"slug|must contain only lowercase letters, digits and hyphens"}},
			{"reserved dynamic slug", map[string]any{"slug": "all", "name": "X", "kind": "curated"}, []string{"slug|is reserved for a built-in dynamic category"}},
			{"reserved non-veg slug", map[string]any{"slug": "non-veg", "name": "X", "kind": "curated"}, []string{"slug|is reserved for a built-in dynamic category"}},
			{"blank name", map[string]any{"slug": "ok", "name": "   ", "kind": "curated"}, []string{"name|is required"}},
			{"long name", map[string]any{"slug": "ok", "name": strings.Repeat("a", 121), "kind": "curated"}, []string{"name|must be at most 120 characters"}},
			{"dynamic kind", map[string]any{"slug": "ok", "name": "X", "kind": "dynamic"}, []string{"kind|must be curated"}},
			{"invalid image url", map[string]any{"slug": "ok", "name": "X", "kind": "curated", "imageUrl": "ftp://example.com/x.png"}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
			{"protocol-relative image", map[string]any{"slug": "ok", "name": "X", "kind": "curated", "imageUrl": "//example.com/x.png"}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}

		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, `{"slug":"ok","name":"X","kind":"curated","extra":1}`)
		m11ExpectInvalidBody(t, "unknown field", w)
		w = m11Do(t, app, token, http.MethodPost, m11CategoriesPath, `{not json`)
		m11ExpectInvalidBody(t, "malformed json", w)
	})

	t.Run("duplicate slug conflict", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, m11CategoryCreateBody("classic", "Duplicate"))
		m11ExpectError(t, "duplicate classic", w, http.StatusConflict, response.CodeConflict, "category slug already exists")
	})

	var createdID string
	t.Run("create curated category", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "category.create"))
		body := map[string]any{
			"slug":      "new-curated",
			"name":      "  New Curated  ",
			"imageUrl":  "https://cdn.example.com/category.png",
			"sortOrder": 9,
			"kind":      "curated",
			"isActive":  true,
		}
		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, body)
		cat, raw := m11DecodeCategory(t, "create category", w, http.StatusCreated)
		if cat.Slug != "new-curated" || cat.Name != "New Curated" || cat.Kind != "curated" || cat.SortOrder != 9 || !cat.IsActive || cat.ProductCount != 0 {
			t.Errorf("created category = %+v", cat)
		}
		if string(raw["imageUrl"]) != `"https://cdn.example.com/category.png"` {
			t.Errorf("created imageUrl raw = %s", raw["imageUrl"])
		}
		createdID = cat.ID
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after create = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "category.create")
		if len(rows) != auditBefore+1 {
			t.Fatalf("category.create audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		row := rows[len(rows)-1]
		if row.ActorUserID == nil || *row.ActorUserID != adminID {
			t.Errorf("audit actor = %v, want admin %s", row.ActorUserID, adminID)
		}
		if row.EntityType == nil || *row.EntityType != "category" || row.EntityID == nil || *row.EntityID != cat.ID {
			t.Errorf("audit entity = %v/%v, want category/%s", row.EntityType, row.EntityID, cat.ID)
		}
		if row.Metadata["slug"] != "new-curated" || row.Metadata["kind"] != "curated" {
			t.Errorf("audit metadata = %v", row.Metadata)
		}

		items := m11ListCategoriesOK(t, app, token)
		if len(items) != 8 {
			t.Errorf("admin categories after create = %d, want 8", len(items))
		}
		m11FindCategory(t, items, "new-curated")
	})

	t.Run("create defaults", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, map[string]any{
			"slug": "defaults-curated",
			"name": "Defaults",
			"kind": "curated",
		})
		cat, raw := m11DecodeCategory(t, "create defaults", w, http.StatusCreated)
		if cat.SortOrder != 0 || !cat.IsActive || cat.ImageURL != nil || cat.ProductCount != 0 {
			t.Errorf("defaults category = %+v", cat)
		}
		if string(raw["imageUrl"]) != "null" {
			t.Errorf("default imageUrl raw = %s, want null", raw["imageUrl"])
		}
	})

	t.Run("update validation", func(t *testing.T) {
		cases := []struct {
			name    string
			path    string
			body    any
			details []string
		}{
			{"empty patch", m11CategoriesPath + "/" + createdID, map[string]any{}, []string{"body|at least one field is required"}},
			{"null slug", m11CategoriesPath + "/" + createdID, map[string]any{"slug": nil}, []string{"slug|must be a string"}},
			{"bad slug", m11CategoriesPath + "/" + createdID, map[string]any{"slug": "Bad Slug"}, []string{"slug|must contain only lowercase letters, digits and hyphens"}},
			{"reserved slug", m11CategoriesPath + "/" + createdID, map[string]any{"slug": "veg"}, []string{"slug|is reserved for a built-in dynamic category"}},
			{"null name", m11CategoriesPath + "/" + createdID, map[string]any{"name": nil}, []string{"name|must be a string"}},
			{"blank name", m11CategoriesPath + "/" + createdID, map[string]any{"name": "   "}, []string{"name|must not be empty"}},
			{"long name", m11CategoriesPath + "/" + createdID, map[string]any{"name": strings.Repeat("a", 121)}, []string{"name|must be at most 120 characters"}},
			{"invalid image", m11CategoriesPath + "/" + createdID, map[string]any{"imageUrl": "ftp://x/y.png"}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
			{"null sortOrder", m11CategoriesPath + "/" + createdID, map[string]any{"sortOrder": nil}, []string{"sortOrder|must be an integer"}},
			{"null isActive", m11CategoriesPath + "/" + createdID, map[string]any{"isActive": nil}, []string{"isActive|must be a boolean"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPatch, tc.path, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}
		w := m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+createdID, map[string]any{"kind": "curated"})
		m11ExpectInvalidBody(t, "kind is not part of update schema", w)

		// Unknown or malformed IDs are 404.
		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+id, map[string]any{"name": "X"})
			m8ExpectNotFound(t, "patch unknown "+id, w, "category not found")
		}
	})

	t.Run("update curated category and conflict", func(t *testing.T) {
		// Create a second curated category for duplicate slug testing.
		w := m11Do(t, app, token, http.MethodPost, m11CategoriesPath, m11CategoryCreateBody("second-curated", "Second"))
		second, _ := m11DecodeCategory(t, "create second", w, http.StatusCreated)

		versionBefore := m11CatalogVersion(t, app)
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+createdID, map[string]any{
			"slug":      "renamed-curated",
			"name":      "  Renamed  ",
			"imageUrl":  "/icons/renamed.png",
			"sortOrder": 42,
			"isActive":  false,
		})
		cat, raw := m11DecodeCategory(t, "update curated", w, http.StatusOK)
		if cat.Slug != "renamed-curated" || cat.Name != "Renamed" || cat.SortOrder != 42 || cat.IsActive {
			t.Errorf("updated category = %+v", cat)
		}
		if string(raw["imageUrl"]) != `"/icons/renamed.png"` {
			t.Errorf("updated imageUrl = %s", raw["imageUrl"])
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after update = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "category.update")
		if len(rows) == 0 || rows[len(rows)-1].EntityID == nil || *rows[len(rows)-1].EntityID != createdID {
			t.Errorf("category.update audit rows = %+v", rows)
		}

		// Clearing imageUrl via null.
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+createdID, map[string]any{"imageUrl": nil})
		_, raw = m11DecodeCategory(t, "clear image", w, http.StatusOK)
		if string(raw["imageUrl"]) != "null" {
			t.Errorf("cleared imageUrl raw = %s, want null", raw["imageUrl"])
		}

		// Update to a slug that already exists -> 409.
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+second.ID, map[string]any{"slug": "renamed-curated"})
		m11ExpectError(t, "duplicate update slug", w, http.StatusConflict, response.CodeConflict, "category slug already exists")
	})

	t.Run("dynamic category rules", func(t *testing.T) {
		vegID := m11CategoryID(t, app, "veg").String()
		// Same slug is a no-op and must be allowed.
		w := m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+vegID, map[string]any{"slug": "veg"})
		cat, _ := m11DecodeCategory(t, "dynamic same slug", w, http.StatusOK)
		if cat.Slug != "veg" {
			t.Errorf("same-slug update slug = %q, want veg", cat.Slug)
		}
		// Renaming a built-in dynamic category is blocked.
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+vegID, map[string]any{"slug": "veg-renamed"})
		m11ExpectValidation(t, "rename dynamic", w, "slug|built-in dynamic categories cannot be renamed")

		// Name, sortOrder and isActive stay editable.
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+vegID, map[string]any{
			"name":      "Veggie Picks",
			"sortOrder": 12,
			"isActive":  false,
		})
		cat, _ = m11DecodeCategory(t, "edit dynamic fields", w, http.StatusOK)
		if cat.Name != "Veggie Picks" || cat.SortOrder != 12 || cat.IsActive {
			t.Errorf("edited dynamic category = %+v", cat)
		}
		public := m5FetchCategories(t, app)
		for _, c := range public {
			if c.Slug == "veg" {
				t.Errorf("inactive dynamic category veg still public")
			}
		}
		w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+vegID, map[string]any{"isActive": true})
		cat, _ = m11DecodeCategory(t, "reactivate dynamic", w, http.StatusOK)
		if !cat.IsActive || cat.Name != "Veggie Picks" || cat.SortOrder != 12 {
			t.Errorf("reactivated dynamic category = %+v", cat)
		}
		public = m5FetchCategories(t, app)
		found := false
		for _, c := range public {
			if c.Slug == "veg" {
				found = true
			}
		}
		if !found {
			t.Errorf("reactivated dynamic category veg missing from public categories")
		}
	})
}

func TestM11AdminCategoryDeleteSoftDeactivates(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	specialID := m11CategoryID(t, app, "special").String()

	memberCountBefore := m11CountRows(t, app, `SELECT COUNT(*) FROM product_categories pc JOIN categories c ON c.id = pc.category_id WHERE c.slug = 'special'`)
	if memberCountBefore != 6 {
		t.Fatalf("seeded special membership count = %d, want 6", memberCountBefore)
	}

	versionBefore := m11CatalogVersion(t, app)
	w := m11Do(t, app, token, http.MethodDelete, m11CategoriesPath+"/"+specialID, nil)
	m11ExpectNoContent(t, "delete special", w)
	if got := m11CatalogVersion(t, app); got != versionBefore+1 {
		t.Errorf("catalog_version after delete = %d, want %d", got, versionBefore+1)
	}
	rows := m11AuditRows(t, app, "category.delete")
	if len(rows) == 0 || rows[len(rows)-1].EntityID == nil || *rows[len(rows)-1].EntityID != specialID {
		t.Errorf("category.delete audit rows = %+v", rows)
	}

	// Row remains and is inactive; memberships are preserved.
	items := m11ListCategoriesOK(t, app, token)
	special := m11FindCategory(t, items, "special")
	if special.IsActive {
		t.Errorf("deleted special category is still active")
	}
	if got := m11CountRows(t, app, `SELECT COUNT(*) FROM product_categories pc JOIN categories c ON c.id = pc.category_id WHERE c.slug = 'special'`); got != memberCountBefore {
		t.Errorf("membership count after delete = %d, want %d", got, memberCountBefore)
	}
	for _, c := range m5FetchCategories(t, app) {
		if c.Slug == "special" {
			t.Errorf("inactive category special still returned by public categories")
		}
	}
	w = m5Get(t, app, "/api/v1/menu/products?category=special")
	env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	m6AssertDetails(t, "inactive category products", env.Error.Details, "category|must be an existing active category")

	// Deleting again is idempotent.
	w = m11Do(t, app, token, http.MethodDelete, m11CategoriesPath+"/"+specialID, nil)
	m11ExpectNoContent(t, "delete special again", w)

	// Reactivation restores public visibility and memberships.
	w = m11Do(t, app, token, http.MethodPatch, m11CategoriesPath+"/"+specialID, map[string]any{"isActive": true})
	cat, _ := m11DecodeCategory(t, "reactivate special", w, http.StatusOK)
	if !cat.IsActive || cat.ProductCount != 6 {
		t.Errorf("reactivated special = %+v", cat)
	}
	list := m5FetchProducts(t, app, mapQuery("category", "special"))
	if list.Meta.Total != 6 {
		t.Errorf("public special products after reactivation = %d, want 6", list.Meta.Total)
	}

	// Unknown / malformed IDs -> 404.
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		w = m11Do(t, app, token, http.MethodDelete, m11CategoriesPath+"/"+id, nil)
		m8ExpectNotFound(t, "delete unknown "+id, w, "category not found")
	}

	// DELETE also soft-deactivates dynamic categories and the public filter then rejects them.
	dessertsID := m11CategoryID(t, app, "desserts").String()
	w = m11Do(t, app, token, http.MethodDelete, m11CategoriesPath+"/"+dessertsID, nil)
	m11ExpectNoContent(t, "delete dynamic desserts", w)
	w = m5Get(t, app, "/api/v1/menu/products?category=desserts")
	env = m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	m6AssertDetails(t, "inactive dynamic category", env.Error.Details, "category|must be an existing active category")
}

func TestM11AdminCategoryProductsMembership(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)

	classicID := m11CategoryID(t, app, "classic").String()
	vegID := m11CategoryID(t, app, "veg").String()
	margheritaID := m11ProductIDString(t, app, "margherita")
	farmhouseID := m11ProductIDString(t, app, "farmhouse")

	t.Run("validation", func(t *testing.T) {
		path := m11CategoriesPath + "/" + classicID + "/products"
		cases := []struct {
			name    string
			path    string
			body    any
			details []string
		}{
			{"missing productIds", path, map[string]any{}, []string{"productIds|is required"}},
			{"null productIds", path, map[string]any{"productIds": nil}, []string{"productIds|is required"}},
			{"bad uuid", path, map[string]any{"productIds": []string{"not-a-uuid"}}, []string{"productIds|contains an invalid id"}},
			{"duplicate ids", path, map[string]any{"productIds": []string{margheritaID, margheritaID}}, []string{"productIds|contains duplicate ids"}},
			{"unknown id", path, map[string]any{"productIds": []string{uuid.NewString()}}, []string{"productIds|contains an unknown or deleted product"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPut, tc.path, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}

		w := m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+classicID+"/products", `{"productIds":["x"],"extra":true}`)
		m11ExpectInvalidBody(t, "unknown membership field", w)

		// Dynamic category is INVALID_STATE after shape validation.
		w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+vegID+"/products", map[string]any{"productIds": []string{margheritaID}})
		m8ExpectInvalidState(t, "dynamic membership", w, "category membership is only editable for curated categories")
		w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+vegID+"/products", map[string]any{})
		m11ExpectValidation(t, "dynamic missing productIds precedence", w, "productIds|is required")

		// Unknown or malformed category IDs -> 404 after validation.
		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+id+"/products", map[string]any{"productIds": []string{margheritaID}})
			m8ExpectNotFound(t, "membership unknown category "+id, w, "category not found")
		}
	})

	t.Run("deleted product rejected", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("membership-deleted", nil))
		prod, _ := m11DecodeProduct(t, "create temp product", w, http.StatusCreated)
		w = m11Do(t, app, token, http.MethodDelete, m11ProductsPath+"/"+prod.ID, nil)
		m11ExpectNoContent(t, "delete temp product", w)

		w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+classicID+"/products", map[string]any{"productIds": []string{prod.ID}})
		m11ExpectValidation(t, "deleted product membership", w, "productIds|contains an unknown or deleted product")
	})

	t.Run("replace changes public curated listing and etags", func(t *testing.T) {
		// Baseline public listing for classic.
		w := m5GetOK(t, app, "/api/v1/menu/products?category=classic")
		oldETag := m5AssertCacheHeaders(t, "GET classic before", w)

		versionBefore := m11CatalogVersion(t, app)
		w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+classicID+"/products", map[string]any{
			"productIds": []string{farmhouseID, margheritaID},
		})
		cat, _ := m11DecodeCategory(t, "replace classic", w, http.StatusOK)
		if cat.ProductCount != 2 {
			t.Errorf("updated category productCount = %d, want 2", cat.ProductCount)
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after membership = %d, want %d", got, versionBefore+1)
		}

		// sort_order is assigned from 0 in request array order.
		rows, err := app.pool.Query(context.Background(), `
			SELECT p.slug, pc.sort_order
			FROM product_categories pc
			JOIN products p ON p.id = pc.product_id
			WHERE pc.category_id = $1
			ORDER BY pc.sort_order ASC`, m11CategoryID(t, app, "classic"))
		if err != nil {
			t.Fatalf("query membership: %v", err)
		}
		defer rows.Close()
		var gotSlugs []string
		var gotSorts []int
		for rows.Next() {
			var slug string
			var sortOrder int
			if err := rows.Scan(&slug, &sortOrder); err != nil {
				t.Fatalf("scan membership: %v", err)
			}
			gotSlugs = append(gotSlugs, slug)
			gotSorts = append(gotSorts, sortOrder)
		}
		m5AssertStringsEqual(t, "membership slugs", gotSlugs, []string{"farmhouse", "margherita"})
		if len(gotSorts) != 2 || gotSorts[0] != 0 || gotSorts[1] != 1 {
			t.Errorf("membership sort orders = %v, want [0 1]", gotSorts)
		}

		// Public curated listing changes immediately and cache/ETag is invalidated.
		// Default sort=popular orders these by popular rank (margherita 1, farmhouse 3).
		list := m5FetchProducts(t, app, mapQuery("category", "classic"))
		m5AssertStringsEqual(t, "public classic after replace", m5ProductSlugs(list.Products), []string{"margherita", "farmhouse"})

		w = m5Get(t, app, "/api/v1/menu/products?category=classic", withHeader("If-None-Match", oldETag))
		if w.Code != http.StatusOK {
			t.Fatalf("GET classic with stale ETag status = %d, want 200 (body=%q)", w.Code, w.Body.String())
		}
		newETag := m5AssertCacheHeaders(t, "GET classic after", w)
		if newETag == oldETag {
			t.Errorf("ETag after membership change stayed %q", newETag)
		}
		w = m5Get(t, app, "/api/v1/menu/products?category=classic", withHeader("If-None-Match", newETag))
		m5Assert304(t, "GET classic fresh ETag", w, newETag)

		// Admin list reflects the new count and audit was written.
		items := m11ListCategoriesOK(t, app, token)
		if cat := m11FindCategory(t, items, "classic"); cat.ProductCount != 2 {
			t.Errorf("admin classic productCount = %d, want 2", cat.ProductCount)
		}
		auditRows := m11AuditRows(t, app, "category.products.update")
		if len(auditRows) == 0 {
			t.Fatalf("missing category.products.update audit rows")
		}
		last := auditRows[len(auditRows)-1]
		if last.EntityID == nil || *last.EntityID != classicID || last.Metadata["productCount"] != float64(2) {
			t.Errorf("category.products.update audit = %+v", last)
		}
	})

	t.Run("empty array clears membership", func(t *testing.T) {
		w := m5GetOK(t, app, "/api/v1/menu/products?category=classic")
		oldETag := m5AssertCacheHeaders(t, "GET classic before clear", w)

		w = m11Do(t, app, token, http.MethodPut, m11CategoriesPath+"/"+classicID+"/products", map[string]any{"productIds": []string{}})
		cat, _ := m11DecodeCategory(t, "clear classic", w, http.StatusOK)
		if cat.ProductCount != 0 {
			t.Errorf("cleared category productCount = %d, want 0", cat.ProductCount)
		}
		list := m5FetchProducts(t, app, mapQuery("category", "classic"))
		if list.Meta.Total != 0 || len(list.Products) != 0 {
			t.Errorf("public classic after clear = total %d len %d, want 0/0", list.Meta.Total, len(list.Products))
		}
		m5AssertEmptyJSONArray(t, "cleared classic data", list.DataRaw)

		w = m5Get(t, app, "/api/v1/menu/products?category=classic", withHeader("If-None-Match", oldETag))
		if w.Code != http.StatusOK {
			t.Fatalf("GET classic after clear stale ETag status = %d, want 200", w.Code)
		}
		newETag := m5AssertCacheHeaders(t, "GET classic after clear", w)
		if newETag == oldETag {
			t.Errorf("ETag after clear stayed %q", newETag)
		}
	})

	t.Run("dynamic category endpoints stay intact", func(t *testing.T) {
		for slug, wantTotal := range map[string]int{"all": 26, "veg": 10, "non-veg": 6, "beverages": 6, "desserts": 4} {
			list := m5FetchProducts(t, app, mapQuery("category", slug))
			if list.Meta.Total != wantTotal {
				t.Errorf("category=%s total = %d, want %d", slug, list.Meta.Total, wantTotal)
			}
		}
	})
}

func mapQuery(key, value string) url.Values {
	return url.Values{key: {value}}
}
