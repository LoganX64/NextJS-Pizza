package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM11AdminToppingsCRUDAndPublicVisibility(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)

	t.Run("seeded list", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		w := m11Do(t, app, token, http.MethodGet, m11ToppingsPath, nil)
		items, count := m11ListToppings(t, "GET "+m11ToppingsPath, w)
		if count != 3 || len(items) != 3 {
			t.Fatalf("GET %s returned count=%d len=%d, want 3/3", m11ToppingsPath, count, len(items))
		}
		wants := []struct {
			slug   string
			price  int64
			isVeg  bool
			sortAt int
		}{
			{"chicken", 5000, false, 0},
			{"jalapeno", 5000, true, 1},
			{"cheese", 5000, true, 2},
		}
		for i, want := range wants {
			item := items[i]
			if item.ID == "" || item.Slug != want.slug || item.Name == "" || item.PricePaise != want.price ||
				item.IsVeg == nil || *item.IsVeg != want.isVeg || !item.IsAvailable || item.SortOrder != want.sortAt {
				t.Errorf("admin toppings[%d] = %+v, want slug=%q price=%d isVeg=%t sort=%d available=true", i, item, want.slug, want.price, want.isVeg, want.sortAt)
			}
			if _, err := uuid.Parse(item.ID); err != nil {
				t.Errorf("admin toppings[%d].id = %q, not UUID: %v", i, item.ID, err)
			}
			if item.ImageURL == nil || *item.ImageURL == "" {
				t.Errorf("admin toppings[%d].imageUrl = %v, want non-empty", i, item.ImageURL)
			}
		}
		public := m5FetchToppings(t, app)
		m5AssertStringsEqual(t, "public seeded toppings", m5ToppingSlugs(public), []string{"chicken", "jalapeno", "cheese"})
		if got := m11CatalogVersion(t, app); got != versionBefore {
			t.Errorf("catalog_version after topping reads = %d, want %d", got, versionBefore)
		}
	})

	t.Run("create validation", func(t *testing.T) {
		cases := []struct {
			name    string
			body    any
			details []string
		}{
			{"empty body", map[string]any{}, []string{"slug|is required", "name|is required", "pricePaise|is required"}},
			{"bad slug", map[string]any{"slug": "Bad Slug", "name": "X", "pricePaise": 100}, []string{"slug|must contain only lowercase letters, digits and hyphens"}},
			{"blank name", map[string]any{"slug": "ok", "name": "   ", "pricePaise": 100}, []string{"name|is required"}},
			{"long name", map[string]any{"slug": "ok", "name": strings.Repeat("a", 121), "pricePaise": 100}, []string{"name|must be at most 120 characters"}},
			{"invalid image url", map[string]any{"slug": "ok", "name": "X", "imageUrl": "ftp://example.com/x.png", "pricePaise": 100}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
			{"protocol-relative image", map[string]any{"slug": "ok", "name": "X", "imageUrl": "//example.com/x.png", "pricePaise": 100}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
			{"negative price", map[string]any{"slug": "ok", "name": "X", "pricePaise": -1}, []string{"pricePaise|must be at least 0"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPost, m11ToppingsPath, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}
		w := m11Do(t, app, token, http.MethodPost, m11ToppingsPath, `{"slug":"ok","name":"X","pricePaise":1,"extra":true}`)
		m11ExpectInvalidBody(t, "unknown topping field", w)
		w = m11Do(t, app, token, http.MethodPost, m11ToppingsPath, `{not json`)
		m11ExpectInvalidBody(t, "malformed topping json", w)
	})

	t.Run("duplicate slug conflict", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodPost, m11ToppingsPath, m11ToppingCreateBody("cheese", "Duplicate"))
		m11ExpectError(t, "duplicate cheese topping", w, http.StatusConflict, response.CodeConflict, "topping slug already exists")
	})

	var olivesID string
	t.Run("create full payload", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "topping.create"))
		body := map[string]any{
			"slug":        "m11-olives",
			"name":        "  Black Olives  ",
			"imageUrl":    "https://cdn.example.com/olives.png",
			"pricePaise":  3500,
			"isVeg":       true,
			"isAvailable": false,
			"sortOrder":   7,
		}
		w := m11Do(t, app, token, http.MethodPost, m11ToppingsPath, body)
		created, raw := m11DecodeTopping(t, "create olives", w, http.StatusCreated)
		if _, err := uuid.Parse(created.ID); err != nil {
			t.Errorf("created topping id = %q, not UUID: %v", created.ID, err)
		}
		if created.Slug != "m11-olives" || created.Name != "Black Olives" || created.PricePaise != 3500 ||
			created.IsVeg == nil || !*created.IsVeg || created.IsAvailable || created.SortOrder != 7 {
			t.Errorf("created topping = %+v", created)
		}
		if created.ImageURL == nil || *created.ImageURL != "https://cdn.example.com/olives.png" {
			t.Errorf("created topping imageUrl = %v", created.ImageURL)
		}
		if string(raw["imageUrl"]) != `"https://cdn.example.com/olives.png"` {
			t.Errorf("created topping raw imageUrl = %s", raw["imageUrl"])
		}
		olivesID = created.ID
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after topping create = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "topping.create")
		if len(rows) != auditBefore+1 {
			t.Fatalf("topping.create audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID {
			t.Errorf("topping.create actor = %v, want %s", last.ActorUserID, adminID)
		}
		if last.EntityType == nil || *last.EntityType != "topping" || last.EntityID == nil || *last.EntityID != created.ID {
			t.Errorf("topping.create entity = %v/%v, want topping/%s", last.EntityType, last.EntityID, created.ID)
		}
		if last.Metadata["slug"] != "m11-olives" {
			t.Errorf("topping.create metadata = %v", last.Metadata)
		}

		// Admin list shows unavailable toppings; public endpoints omit them.
		items, count := m11ListToppings(t, "GET admin toppings after create", m11Do(t, app, token, http.MethodGet, m11ToppingsPath, nil))
		if count != 4 || len(items) != 4 {
			t.Errorf("admin toppings after create = count %d len %d, want 4/4", count, len(items))
		}
		m5AssertStringsEqual(t, "public toppings after unavailable create", m5ToppingSlugs(m5FetchToppings(t, app)), []string{"chicken", "jalapeno", "cheese"})
	})

	t.Run("create defaults", func(t *testing.T) {
		body := map[string]any{"slug": "m11-herbs", "name": "Herbs", "pricePaise": 0}
		w := m11Do(t, app, token, http.MethodPost, m11ToppingsPath, body)
		created, raw := m11DecodeTopping(t, "create herbs defaults", w, http.StatusCreated)
		if created.Slug != "m11-herbs" || created.Name != "Herbs" || created.PricePaise != 0 ||
			created.IsVeg != nil || created.ImageURL != nil || !created.IsAvailable || created.SortOrder != 0 {
			t.Errorf("default topping = %+v", created)
		}
		if string(raw["imageUrl"]) != "null" || string(raw["isVeg"]) != "null" {
			t.Errorf("default topping raw imageUrl/isVeg = %s/%s, want null/null", raw["imageUrl"], raw["isVeg"])
		}
	})

	t.Run("update validation", func(t *testing.T) {
		path := m11ToppingsPath + "/" + olivesID
		cases := []struct {
			name    string
			path    string
			body    any
			details []string
		}{
			{"empty patch", path, map[string]any{}, []string{"body|at least one field is required"}},
			{"null slug", path, map[string]any{"slug": nil}, []string{"slug|must be a string"}},
			{"null name", path, map[string]any{"name": nil}, []string{"name|must be a string"}},
			{"null price", path, map[string]any{"pricePaise": nil}, []string{"pricePaise|must be an integer"}},
			{"null availability", path, map[string]any{"isAvailable": nil}, []string{"isAvailable|must be a boolean"}},
			{"null sort order", path, map[string]any{"sortOrder": nil}, []string{"sortOrder|must be an integer"}},
			{"bad slug", path, map[string]any{"slug": "Bad Slug"}, []string{"slug|must contain only lowercase letters, digits and hyphens"}},
			{"blank name", path, map[string]any{"name": "   "}, []string{"name|must not be empty"}},
			{"long name", path, map[string]any{"name": strings.Repeat("a", 121)}, []string{"name|must be at most 120 characters"}},
			{"invalid image", path, map[string]any{"imageUrl": "ftp://x/y.png"}, []string{"imageUrl|must be a rooted path or absolute http(s) URL"}},
			{"negative price", path, map[string]any{"pricePaise": -5}, []string{"pricePaise|must be at least 0"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPatch, tc.path, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}
		w := m11Do(t, app, token, http.MethodPatch, path, `{"name":"X","extra":1}`)
		m11ExpectInvalidBody(t, "unknown update topping field", w)
		w = m11Do(t, app, token, http.MethodPatch, path, `{not json`)
		m11ExpectInvalidBody(t, "malformed update topping json", w)

		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodPatch, m11ToppingsPath+"/"+id, map[string]any{"name": "X"})
			m8ExpectNotFound(t, "PATCH unknown topping "+id, w, "topping not found")
		}
	})

	t.Run("update success and conflict", func(t *testing.T) {
		path := m11ToppingsPath + "/" + olivesID
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "topping.update"))
		body := map[string]any{
			"slug":        "m11-kalamata",
			"name":        "  Kalamata Olives  ",
			"imageUrl":    "https://cdn.example.com/kalamata.png",
			"pricePaise":  4200,
			"isVeg":       false,
			"isAvailable": true,
			"sortOrder":   5,
		}
		w := m11Do(t, app, token, http.MethodPatch, path, body)
		updated, _ := m11DecodeTopping(t, "update olives", w, http.StatusOK)
		if updated.ID != olivesID || updated.Slug != "m11-kalamata" || updated.Name != "Kalamata Olives" ||
			updated.PricePaise != 4200 || updated.IsVeg == nil || *updated.IsVeg || !updated.IsAvailable ||
			updated.SortOrder != 5 || updated.ImageURL == nil || *updated.ImageURL != "https://cdn.example.com/kalamata.png" {
			t.Errorf("updated topping = %+v", updated)
		}
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after topping update = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "topping.update")
		if len(rows) != auditBefore+1 {
			t.Fatalf("topping.update audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID {
			t.Errorf("topping.update actor = %v, want %s", last.ActorUserID, adminID)
		}
		if last.EntityType == nil || *last.EntityType != "topping" || last.EntityID == nil || *last.EntityID != olivesID {
			t.Errorf("topping.update entity = %v/%v, want topping/%s", last.EntityType, last.EntityID, olivesID)
		}
		if last.Metadata["slug"] != "m11-kalamata" {
			t.Errorf("topping.update metadata = %v", last.Metadata)
		}

		public := m5FetchToppings(t, app)
		m5AssertStringsEqual(t, "public toppings after available update", m5ToppingSlugs(public),
			[]string{"chicken", "m11-herbs", "jalapeno", "cheese", "m11-kalamata"})
	})

	t.Run("null clears nullable fields", func(t *testing.T) {
		path := m11ToppingsPath + "/" + olivesID
		w := m11Do(t, app, token, http.MethodPatch, path, map[string]any{"imageUrl": nil, "isVeg": nil})
		cleared, _ := m11DecodeTopping(t, "clear nullable topping fields", w, http.StatusOK)
		if cleared.ImageURL != nil || cleared.IsVeg != nil {
			t.Errorf("cleared topping imageUrl/isVeg = %v/%v, want nil/nil", cleared.ImageURL, cleared.IsVeg)
		}
		if cleared.PricePaise != 4200 || cleared.Name != "Kalamata Olives" || cleared.Slug != "m11-kalamata" {
			t.Errorf("cleared topping changed non-null fields: %+v", cleared)
		}
	})

	t.Run("delete soft-disables idempotently", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "topping.delete"))
		w := m11Do(t, app, token, http.MethodDelete, m11ToppingsPath+"/"+olivesID, nil)
		m11ExpectNoContent(t, "delete topping", w)
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after topping delete = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "topping.delete")
		if len(rows) != auditBefore+1 {
			t.Fatalf("topping.delete audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID {
			t.Errorf("topping.delete actor = %v, want %s", last.ActorUserID, adminID)
		}
		if last.EntityType == nil || *last.EntityType != "topping" || last.EntityID == nil || *last.EntityID != olivesID {
			t.Errorf("topping.delete entity = %v/%v, want topping/%s", last.EntityType, last.EntityID, olivesID)
		}
		if last.Metadata["slug"] != "m11-kalamata" {
			t.Errorf("topping.delete metadata = %v", last.Metadata)
		}

		if n := m11CountRows(t, app, `SELECT count(*) FROM toppings WHERE slug = $1 AND is_available = false`, "m11-kalamata"); n != 1 {
			t.Errorf("soft-disabled topping rows = %d, want 1 row retained with is_available=false", n)
		}
		items, _ := m11ListToppings(t, "GET admin toppings after delete", m11Do(t, app, token, http.MethodGet, m11ToppingsPath, nil))
		var found bool
		for _, item := range items {
			if item.Slug == "m11-kalamata" {
				found = true
				if item.IsAvailable {
					t.Errorf("deleted topping still isAvailable in admin list")
				}
			}
		}
		if !found {
			t.Errorf("soft-disabled topping missing from admin list")
		}
		m5AssertStringsEqual(t, "public toppings after delete", m5ToppingSlugs(m5FetchToppings(t, app)),
			[]string{"chicken", "m11-herbs", "jalapeno", "cheese"})

		// Repeated delete is idempotent.
		w = m11Do(t, app, token, http.MethodDelete, m11ToppingsPath+"/"+olivesID, nil)
		m11ExpectNoContent(t, "repeat delete topping", w)
		if n := m11CountRows(t, app, `SELECT count(*) FROM toppings WHERE slug = $1`, "m11-kalamata"); n != 1 {
			t.Errorf("topping rows after repeated delete = %d, want 1", n)
		}

		for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
			w = m11Do(t, app, token, http.MethodDelete, m11ToppingsPath+"/"+id, nil)
			m8ExpectNotFound(t, "DELETE unknown topping "+id, w, "topping not found")
		}
	})

	t.Run("public product detail omits deleted seed topping", func(t *testing.T) {
		cheeseID := m11ToppingIDString(t, app, "cheese")
		w := m11Do(t, app, token, http.MethodDelete, m11ToppingsPath+"/"+cheeseID, nil)
		m11ExpectNoContent(t, "delete cheese", w)

		detail, _ := m5FetchProductDetail(t, app, "margherita")
		m5AssertStringsEqual(t, "margherita toppings after cheese delete", m5ToppingSlugs(detail.Customization.Toppings), []string{"chicken", "m11-herbs", "jalapeno"})
		m5AssertStringsEqual(t, "margherita allowed topping ids after cheese delete", detail.AllowedToppingID, []string{
			m11ToppingIDString(t, app, "chicken"),
			m11ToppingIDString(t, app, "m11-herbs"),
			m11ToppingIDString(t, app, "jalapeno"),
		})
		m5AssertStringsEqual(t, "public toppings after cheese delete", m5ToppingSlugs(m5FetchToppings(t, app)), []string{"chicken", "m11-herbs", "jalapeno"})
	})
}

func TestM11AdminProductToppingsAllowList(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)

	margheritaID := m5ProductID(t, app, "margherita")
	margheritaIDStr := margheritaID.String()
	pepsiIDStr := m5ProductID(t, app, "pepsi").String()
	chickenID := m11ToppingIDString(t, app, "chicken")
	jalapenoID := m11ToppingIDString(t, app, "jalapeno")
	cheeseID := m11ToppingIDString(t, app, "cheese")

	// Create and soft-delete a product so the allow-list route can be checked
	// against deleted product IDs.
	w := m11Do(t, app, token, http.MethodPost, m11ProductsPath, m11ProductCreateBody("m11-allowlist-deleted", nil))
	deletedProd, _ := m11DecodeProduct(t, "create temp allowlist product", w, http.StatusCreated)
	w = m11Do(t, app, token, http.MethodDelete, m11ProductsPath+"/"+deletedProd.ID, nil)
	m11ExpectNoContent(t, "delete temp allowlist product", w)

	path := m11ProductsPath + "/" + margheritaIDStr + "/toppings"

	t.Run("validation and state errors", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "product.toppings.update"))

		cases := []struct {
			name    string
			path    string
			body    any
			details []string
		}{
			{"missing topping ids", path, map[string]any{}, []string{"toppingIds|is required"}},
			{"null topping ids", path, map[string]any{"toppingIds": nil}, []string{"toppingIds|is required"}},
			{"slug instead of uuid", path, map[string]any{"toppingIds": []string{"cheese"}}, []string{"toppingIds|contains an invalid id"}},
			{"malformed uuid", path, map[string]any{"toppingIds": []string{"not-a-uuid"}}, []string{"toppingIds|contains an invalid id"}},
			{"unknown topping", path, map[string]any{"toppingIds": []string{uuid.NewString()}}, []string{"toppingIds|contains an unknown topping"}},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPut, tc.path, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}

		w := m11Do(t, app, token, http.MethodPut, path, `{"toppingIds":["x"],"extra":true}`)
		m11ExpectInvalidBody(t, "unknown allowlist field", w)
		w = m11Do(t, app, token, http.MethodPut, path, `{not json`)
		m11ExpectInvalidBody(t, "malformed allowlist body", w)

		// Shape validation happens before the pizza-only state check.
		w = m11Do(t, app, token, http.MethodPut, m11ProductsPath+"/"+pepsiIDStr+"/toppings", map[string]any{})
		m11ExpectValidation(t, "non-pizza missing toppingIds precedence", w, "toppingIds|is required")
		w = m11Do(t, app, token, http.MethodPut, m11ProductsPath+"/"+pepsiIDStr+"/toppings", map[string]any{"toppingIds": []string{cheeseID}})
		m8ExpectInvalidState(t, "non-pizza allow-list", w, "toppings allow-list is only editable for pizzas")
		w = m11Do(t, app, token, http.MethodPut, m11ProductsPath+"/"+pepsiIDStr+"/toppings", map[string]any{"toppingIds": []string{}})
		m8ExpectInvalidState(t, "non-pizza empty allow-list", w, "toppings allow-list is only editable for pizzas")

		for _, id := range []string{uuid.NewString(), "not-a-uuid", deletedProd.ID} {
			w = m11Do(t, app, token, http.MethodPut, m11ProductsPath+"/"+id+"/toppings", map[string]any{"toppingIds": []string{cheeseID}})
			m8ExpectNotFound(t, "allow-list unknown/deleted product "+id, w, "product not found")
		}

		if got := m11CatalogVersion(t, app); got != versionBefore {
			t.Errorf("catalog_version after failed allow-list writes = %d, want %d", got, versionBefore)
		}
		if rows := m11AuditRows(t, app, "product.toppings.update"); len(rows) != auditBefore {
			t.Errorf("product.toppings.update audit rows after failures = %d, want %d", len(rows), auditBefore)
		}
	})

	t.Run("restrict dedupe and clear", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "product.toppings.update"))

		// Requested order [cheese, chicken, cheese] dedupes to {cheese, chicken};
		// public detail orders allowed toppings by sort_order, name, id.
		w := m11Do(t, app, token, http.MethodPut, path, map[string]any{"toppingIds": []string{cheeseID, chickenID, cheeseID}})
		m11DecodeMessageOK(t, "restrict toppings", w, "product toppings updated")
		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after allow-list restrict = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "product.toppings.update")
		if len(rows) != auditBefore+1 {
			t.Fatalf("product.toppings.update audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID {
			t.Errorf("allow-list audit actor = %v, want %s", last.ActorUserID, adminID)
		}
		if last.EntityType == nil || *last.EntityType != "product" || last.EntityID == nil || *last.EntityID != margheritaIDStr {
			t.Errorf("allow-list audit entity = %v/%v, want product/%s", last.EntityType, last.EntityID, margheritaIDStr)
		}
		if last.Metadata["toppingCount"] != float64(2) {
			t.Errorf("allow-list audit metadata = %v, want toppingCount 2", last.Metadata)
		}
		if n := m11CountRows(t, app, `SELECT count(*) FROM product_toppings WHERE product_id = $1`, margheritaID); n != 2 {
			t.Errorf("product_toppings rows after restrict = %d, want 2 deduped rows", n)
		}

		detail, _ := m5FetchProductDetail(t, app, "margherita")
		m5AssertStringsEqual(t, "restricted detail topping slugs", m5ToppingSlugs(detail.Customization.Toppings), []string{"chicken", "cheese"})
		m5AssertStringsEqual(t, "restricted detail allowedToppingIds", detail.AllowedToppingID, []string{chickenID, cheeseID})

		// Replace with a single topping.
		w = m11Do(t, app, token, http.MethodPut, path, map[string]any{"toppingIds": []string{cheeseID}})
		m11DecodeMessageOK(t, "replace single topping", w, "product toppings updated")
		detail, _ = m5FetchProductDetail(t, app, "margherita")
		m5AssertStringsEqual(t, "single detail topping slugs", m5ToppingSlugs(detail.Customization.Toppings), []string{"cheese"})
		m5AssertStringsEqual(t, "single detail allowedToppingIds", detail.AllowedToppingID, []string{cheeseID})

		// Empty array clears the allow-list so all available toppings apply.
		w = m11Do(t, app, token, http.MethodPut, path, map[string]any{"toppingIds": []string{}})
		m11DecodeMessageOK(t, "clear toppings", w, "product toppings updated")
		if n := m11CountRows(t, app, `SELECT count(*) FROM product_toppings WHERE product_id = $1`, margheritaID); n != 0 {
			t.Errorf("product_toppings rows after clear = %d, want 0", n)
		}
		detail, _ = m5FetchProductDetail(t, app, "margherita")
		m5AssertStringsEqual(t, "cleared detail topping slugs", m5ToppingSlugs(detail.Customization.Toppings), []string{"chicken", "jalapeno", "cheese"})
		m5AssertStringsEqual(t, "cleared detail allowedToppingIds", detail.AllowedToppingID, []string{chickenID, jalapenoID, cheeseID})

		if got := m11CatalogVersion(t, app); got != versionBefore+3 {
			t.Errorf("catalog_version after three allow-list writes = %d, want %d", got, versionBefore+3)
		}
		if rows := m11AuditRows(t, app, "product.toppings.update"); len(rows) != auditBefore+3 {
			t.Errorf("product.toppings.update audit rows = %d, want %d", len(rows), auditBefore+3)
		}
	})
}

func TestM11DeletedToppingCartCheckoutAndOrderSnapshot(t *testing.T) {
	app := m11NewApp(t)
	adminToken := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	_, userToken := m7NewUser(t, app, "m11-topping-cart@example.com")

	cheeseID := m11ToppingIDString(t, app, "cheese")
	chickenID := m11ToppingIDString(t, app, "chicken")
	jalapenoID := m11ToppingIDString(t, app, "jalapeno")

	// Build a cart with an available pepsi line and a margherita line using
	// cheese as a topping.
	_, _ = m6CartAddOK(t, app, userToken, map[string]any{"productId": "pepsi", "quantity": 1})
	cart, _ := m6CartAddOK(t, app, userToken, map[string]any{
		"productId":  "margherita",
		"size":       "small",
		"crust":      "thin",
		"toppingIds": []string{"cheese"},
		"quantity":   1,
	})
	m6CartAssertTotals(t, "initial cart", cart, m6CartSeedTotals(2, 40900, 4900, 45800, 9000))
	pizzaItem := m6CartItemBySlug(t, "initial cart", cart, "margherita")
	pepsiItem := m6CartItemBySlug(t, "initial cart", cart, "pepsi")
	if !pizzaItem.IsAvailable || pizzaItem.UnavailableReason != nil || len(cart.Warnings) != 0 {
		t.Fatalf("initial pizza line/warnings = %+v / %+v, want available without warnings", pizzaItem, cart.Warnings)
	}
	if len(pizzaItem.Toppings) != 1 || pizzaItem.Toppings[0].Slug == nil || *pizzaItem.Toppings[0].Slug != "cheese" {
		t.Fatalf("initial pizza toppings = %+v, want cheese snapshot", pizzaItem.Toppings)
	}

	// Create an order snapshot that includes cheese before it is disabled.
	order := m7CreateOrder(t, app, userToken, m7CheckoutBody([]map[string]any{
		m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1),
	}, m7InlineAddress()))
	if len(order.Items) != 1 || len(order.Items[0].Toppings) != 1 {
		t.Fatalf("order snapshot items = %+v, want one margherita with cheese", order.Items)
	}
	snapTopping := order.Items[0].Toppings[0]
	if snapTopping.ID == nil || *snapTopping.ID != cheeseID || snapTopping.Slug == nil || *snapTopping.Slug != "cheese" || snapTopping.PricePaise != 5000 {
		t.Fatalf("order topping snapshot = %+v, want cheese %s at 5000", snapTopping, cheeseID)
	}
	if order.SubtotalPaise != 34900 || order.DeliveryFeePaise != 4900 || order.TotalPaise != 39800 {
		t.Errorf("order totals = subtotal %d fee %d total %d, want 34900/4900/39800", order.SubtotalPaise, order.DeliveryFeePaise, order.TotalPaise)
	}

	// Admin soft-disables cheese.
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "topping.delete"))
	w := m11Do(t, app, adminToken, http.MethodDelete, m11ToppingsPath+"/"+cheeseID, nil)
	m11ExpectNoContent(t, "delete cheese", w)
	if got := m11CatalogVersion(t, app); got != versionBefore+1 {
		t.Errorf("catalog_version after cheese delete = %d, want %d", got, versionBefore+1)
	}
	rows := m11AuditRows(t, app, "topping.delete")
	if len(rows) != auditBefore+1 {
		t.Fatalf("topping.delete audit rows = %d, want %d", len(rows), auditBefore+1)
	}
	if last := rows[len(rows)-1]; last.ActorUserID == nil || *last.ActorUserID != adminID {
		t.Errorf("topping.delete actor = %v, want %s", last.ActorUserID, adminID)
	}

	// Existing cart line is retained, reported as unavailable and excluded
	// from totals; the pepsi line still contributes.
	repriced, _ := m6CartGetOK(t, app, userToken)
	if len(repriced.Items) != 2 {
		t.Fatalf("cart items after cheese delete = %d, want 2 retained lines", len(repriced.Items))
	}
	pizzaLine := m6CartItemBySlug(t, "repriced cart", repriced, "margherita")
	pepsiLine := m6CartItemBySlug(t, "repriced cart", repriced, "pepsi")
	if pizzaLine.ID != pizzaItem.ID || pepsiLine.ID != pepsiItem.ID {
		t.Errorf("cart item ids changed: pizza %s->%s pepsi %s->%s", pizzaItem.ID, pizzaLine.ID, pepsiItem.ID, pepsiLine.ID)
	}
	m6AssertBool(t, "pizza isAvailable", pizzaLine.IsAvailable, false)
	m6AssertStringPtr(t, "pizza unavailableReason", pizzaLine.UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
	m6AssertInt(t, "pizza quantity", pizzaLine.Quantity, 1)
	m6AssertInt64(t, "pizza unitPricePaise", pizzaLine.UnitPricePaise, 34900)
	m6AssertInt64(t, "pizza lineTotalPaise", pizzaLine.LineTotalPaise, 34900)
	if len(pizzaLine.Toppings) != 1 || pizzaLine.Toppings[0].Slug == nil || *pizzaLine.Toppings[0].Slug != "cheese" {
		t.Errorf("unavailable pizza toppings = %+v, want retained cheese snapshot", pizzaLine.Toppings)
	}
	m6AssertBool(t, "pepsi isAvailable", pepsiLine.IsAvailable, true)
	m6AssertStringPtr(t, "pepsi unavailableReason", pepsiLine.UnavailableReason, nil)
	if len(repriced.Warnings) != 1 {
		t.Fatalf("cart warnings = %+v, want 1 topping warning", repriced.Warnings)
	}
	m6CartAssertWarning(t, "topping warning", repriced.Warnings[0],
		"TOPPING_UNAVAILABLE", pizzaLine.ID, "One or more selected toppings are currently unavailable.")
	m6CartAssertTotals(t, "cart without cheese", repriced, m6CartSeedTotals(2, 6000, 4900, 10900, 43900))

	// Checkout rejects the unavailable topping line without creating an order.
	countsBefore := m7CountRows(t, app)
	w = m7CheckoutDo(t, app, userToken, m7CheckoutBody([]map[string]any{
		m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1),
	}, m7InlineAddress()))
	env := m11ExpectError(t, "checkout unavailable topping", w, http.StatusConflict, response.CodeProductUnavailable,
		"One or more selected toppings are currently unavailable.")
	m6AssertDetails(t, "checkout unavailable topping", env.Error.Details,
		"items[0]|One or more selected toppings are currently unavailable.")
	m7AssertCountsEqual(t, "checkout unavailable topping", m7CountRows(t, app), countsBefore)

	// The existing order's snapshot is untouched.
	after := m7OrderGetOK(t, app, userToken, order.ID)
	if len(after.Items) != 1 || len(after.Items[0].Toppings) != 1 {
		t.Fatalf("order after topping delete items = %+v, want one item with one topping", after.Items)
	}
	afterTopping := after.Items[0].Toppings[0]
	if afterTopping.ID == nil || *afterTopping.ID != cheeseID || afterTopping.Slug == nil || *afterTopping.Slug != "cheese" || afterTopping.PricePaise != 5000 {
		t.Errorf("order snapshot topping after delete = %+v, want unchanged cheese %s at 5000", afterTopping, cheeseID)
	}
	if after.OrderNumber != order.OrderNumber || after.SubtotalPaise != order.SubtotalPaise || after.TotalPaise != order.TotalPaise {
		t.Errorf("order summary after topping delete = %s/%d/%d, want %s/%d/%d",
			after.OrderNumber, after.SubtotalPaise, after.TotalPaise, order.OrderNumber, order.SubtotalPaise, order.TotalPaise)
	}

	// Public detail omits the disabled topping; admin can still reference it in
	// an allow-list but public detail only exposes available allowed toppings.
	detail, _ := m5FetchProductDetail(t, app, "margherita")
	m5AssertStringsEqual(t, "public detail toppings after delete", m5ToppingSlugs(detail.Customization.Toppings), []string{"chicken", "jalapeno"})
	m5AssertStringsEqual(t, "public detail allowed ids after delete", detail.AllowedToppingID, []string{chickenID, jalapenoID})

	allowPath := m11ProductsPath + "/" + m11ProductIDString(t, app, "margherita") + "/toppings"
	w = m11Do(t, app, adminToken, http.MethodPut, allowPath, map[string]any{"toppingIds": []string{cheeseID, chickenID}})
	m11DecodeMessageOK(t, "allow disabled topping", w, "product toppings updated")

	detail, _ = m5FetchProductDetail(t, app, "margherita")
	m5AssertStringsEqual(t, "detail toppings with disabled allowed topping", m5ToppingSlugs(detail.Customization.Toppings), []string{"chicken"})
	m5AssertStringsEqual(t, "detail allowed ids with disabled allowed topping", detail.AllowedToppingID, []string{chickenID})

	// Quote reflects the same unavailability and excludes the topping line.
	quote, _ := m6QuoteOK(t, app, m6Items(
		m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1),
		m6SimpleItem("pepsi", 1),
	))
	m6AssertSummary(t, "quote with unavailable topping", quote, m6SeedSummary(6000, 4900, 10900, 43900))
	if len(quote.Lines) != 2 {
		t.Fatalf("quote lines = %d, want 2", len(quote.Lines))
	}
	m6AssertBool(t, "quote pizza isAvailable", quote.Lines[0].IsAvailable, false)
	m6AssertStringPtr(t, "quote pizza unavailableReason", quote.Lines[0].UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
	m6AssertBool(t, "quote pepsi isAvailable", quote.Lines[1].IsAvailable, true)
}

func TestM11AdminPricingOptionsValidationAndPublicEffects(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	restaurantID := m11RestaurantID(t, app).String()

	t.Run("seeded admin and public options", func(t *testing.T) {
		w := m11Do(t, app, token, http.MethodGet, m11PricingOptionsPath, nil)
		opts, _ := m11DecodePricingOptions(t, "GET admin pricing options", w, http.StatusOK)
		assertOptions := func(label string, got m5Customization) {
			t.Helper()
			type wantOption struct {
				slug   string
				label  string
				delta  int64
				sortAt int
			}
			wantSizes := []wantOption{
				{"small", "Small", 0, 0},
				{"medium", "Medium", 10000, 1},
				{"large", "Large", 20000, 2},
			}
			if len(got.Sizes) != len(wantSizes) {
				t.Fatalf("%s sizes = %d, want %d", label, len(got.Sizes), len(wantSizes))
			}
			for i, want := range wantSizes {
				item := got.Sizes[i]
				if item.Slug != want.slug || item.Label != want.label || item.PriceDeltaPaise != want.delta || item.SortOrder != want.sortAt || !item.IsActive || item.ID == "" {
					t.Errorf("%s sizes[%d] = %+v, want %+v active=true", label, i, item, want)
				}
			}
			wantCrusts := []wantOption{
				{"thin", "Thin", 0, 0},
				{"thick", "Thick", 5000, 1},
			}
			if len(got.Crusts) != len(wantCrusts) {
				t.Fatalf("%s crusts = %d, want %d", label, len(got.Crusts), len(wantCrusts))
			}
			for i, want := range wantCrusts {
				item := got.Crusts[i]
				if item.Slug != want.slug || item.Label != want.label || item.PriceDeltaPaise != want.delta || item.SortOrder != want.sortAt || !item.IsActive || item.ID == "" {
					t.Errorf("%s crusts[%d] = %+v, want %+v active=true", label, i, item, want)
				}
			}
		}
		assertOptions("admin defaults", opts)
		public, _ := m5FetchOptions(t, app)
		assertOptions("public defaults", public)
	})

	t.Run("update validation", func(t *testing.T) {
		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "pricing_options.update"))

		mutate := func(fn func(body map[string]any)) map[string]any {
			body := m11PricingOptionsBody()
			fn(body)
			return body
		}
		sizeAt := func(body map[string]any, i int) map[string]any {
			return body["sizes"].([]map[string]any)[i]
		}
		crustAt := func(body map[string]any, i int) map[string]any {
			return body["crusts"].([]map[string]any)[i]
		}

		cases := []struct {
			name    string
			body    any
			details []string
		}{
			{
				"empty body",
				map[string]any{},
				[]string{
					"sizes|must contain small, medium, large exactly once",
					"crusts|must contain thin, thick exactly once",
					"sizes|must include small",
					"sizes|must include medium",
					"sizes|must include large",
					"crusts|must include thin",
					"crusts|must include thick",
				},
			},
			{
				"null arrays",
				map[string]any{"sizes": nil, "crusts": nil},
				[]string{
					"sizes|must contain small, medium, large exactly once",
					"crusts|must contain thin, thick exactly once",
					"sizes|must include small",
					"sizes|must include medium",
					"sizes|must include large",
					"crusts|must include thin",
					"crusts|must include thick",
				},
			},
			{
				"missing size",
				mutate(func(body map[string]any) {
					body["sizes"] = []map[string]any{sizeAt(body, 0)}
				}),
				[]string{
					"sizes|must contain small, medium, large exactly once",
					"sizes|must include medium",
					"sizes|must include large",
				},
			},
			{
				"extra size",
				mutate(func(body map[string]any) {
					body["sizes"] = append(body["sizes"].([]map[string]any), map[string]any{
						"slug": "xl", "label": "XL", "priceDeltaPaise": 30000, "sortOrder": 3, "isActive": true,
					})
				}),
				[]string{
					"sizes|must contain small, medium, large exactly once",
					"sizes[3].slug|must be one of small, medium, large",
				},
			},
			{
				"unknown size slug",
				mutate(func(body map[string]any) {
					sizeAt(body, 0)["slug"] = "tiny"
				}),
				[]string{
					"sizes[0].slug|must be one of small, medium, large",
					"sizes|must include small",
				},
			},
			{
				"duplicate size slug",
				mutate(func(body map[string]any) {
					sizeAt(body, 1)["slug"] = "small"
				}),
				[]string{
					"sizes[1].slug|must be unique",
					"sizes|must include medium",
				},
			},
			{
				"unknown crust slug",
				mutate(func(body map[string]any) {
					crustAt(body, 1)["slug"] = "stuffed"
				}),
				[]string{
					"crusts[1].slug|must be one of thin, thick",
					"crusts|must include thick",
				},
			},
			{
				"duplicate crust slug",
				mutate(func(body map[string]any) {
					crustAt(body, 1)["slug"] = "thin"
				}),
				[]string{
					"crusts[1].slug|must be unique",
					"crusts|must include thick",
				},
			},
			{
				"blank size label",
				mutate(func(body map[string]any) {
					sizeAt(body, 0)["label"] = "   "
				}),
				[]string{"sizes[0].label|is required"},
			},
			{
				"blank crust label",
				mutate(func(body map[string]any) {
					crustAt(body, 1)["label"] = ""
				}),
				[]string{"crusts[1].label|is required"},
			},
			{
				"missing size delta",
				mutate(func(body map[string]any) {
					delete(sizeAt(body, 0), "priceDeltaPaise")
				}),
				[]string{"sizes[0].priceDeltaPaise|is required"},
			},
			{
				"missing crust delta",
				mutate(func(body map[string]any) {
					delete(crustAt(body, 0), "priceDeltaPaise")
				}),
				[]string{"crusts[0].priceDeltaPaise|is required"},
			},
			{
				"negative size delta",
				mutate(func(body map[string]any) {
					sizeAt(body, 0)["priceDeltaPaise"] = -1
				}),
				[]string{"sizes[0].priceDeltaPaise|must be at least 0"},
			},
			{
				"negative crust delta",
				mutate(func(body map[string]any) {
					crustAt(body, 1)["priceDeltaPaise"] = -100
				}),
				[]string{"crusts[1].priceDeltaPaise|must be at least 0"},
			},
			{
				"inactive size",
				mutate(func(body map[string]any) {
					sizeAt(body, 1)["isActive"] = false
				}),
				[]string{"sizes[1].isActive|must remain active"},
			},
			{
				"inactive crust",
				mutate(func(body map[string]any) {
					crustAt(body, 0)["isActive"] = false
				}),
				[]string{"crusts[0].isActive|must remain active"},
			},
			{
				"multiple problems",
				mutate(func(body map[string]any) {
					sizeAt(body, 0)["label"] = " "
					sizeAt(body, 2)["priceDeltaPaise"] = -1
					crustAt(body, 1)["isActive"] = false
				}),
				[]string{
					"sizes[0].label|is required",
					"sizes[2].priceDeltaPaise|must be at least 0",
					"crusts[1].isActive|must remain active",
				},
			},
		}
		for _, tc := range cases {
			w := m11Do(t, app, token, http.MethodPut, m11PricingOptionsPath, tc.body)
			m11ExpectValidation(t, tc.name, w, tc.details...)
		}

		for _, raw := range []string{
			`{"sizes":"x","crusts":[]}`,
			`{"sizes":[],"crusts":[],"extra":true}`,
			`{not json`,
		} {
			w := m11Do(t, app, token, http.MethodPut, m11PricingOptionsPath, raw)
			m11ExpectInvalidBody(t, "invalid pricing options body "+raw, w)
		}

		if got := m11CatalogVersion(t, app); got != versionBefore {
			t.Errorf("catalog_version after failed pricing option writes = %d, want %d", got, versionBefore)
		}
		if rows := m11AuditRows(t, app, "pricing_options.update"); len(rows) != auditBefore {
			t.Errorf("pricing_options.update audit rows after failures = %d, want %d", len(rows), auditBefore)
		}
	})

	t.Run("valid replacement updates public surfaces", func(t *testing.T) {
		// Capture ETags/version before the write.
		w := m5GetOK(t, app, "/api/v1/menu/options")
		oldOptionsETag := m5AssertCacheHeaders(t, "GET options before", w)
		w = m5GetOK(t, app, "/api/v1/site/config")
		oldConfigETag := m5AssertCacheHeaders(t, "GET site config before", w)

		versionBefore := m11CatalogVersion(t, app)
		auditBefore := len(m11AuditRows(t, app, "pricing_options.update"))
		body := map[string]any{
			"sizes": []map[string]any{
				{"slug": "small", "label": "Personal", "priceDeltaPaise": 0, "sortOrder": 2, "isActive": true},
				{"slug": "medium", "label": "Regular", "priceDeltaPaise": 12000, "sortOrder": 0, "isActive": true},
				{"slug": "large", "label": "Family", "priceDeltaPaise": 24000, "sortOrder": 1, "isActive": true},
			},
			"crusts": []map[string]any{
				{"slug": "thin", "label": "Crispy", "priceDeltaPaise": 1000, "sortOrder": 1, "isActive": true},
				{"slug": "thick", "label": "Classic", "priceDeltaPaise": 6000, "sortOrder": 0, "isActive": true},
			},
		}
		w = m11Do(t, app, token, http.MethodPut, m11PricingOptionsPath, body)
		updated, _ := m11DecodePricingOptions(t, "PUT pricing options", w, http.StatusOK)

		wantSizes := []m5SizeOption{
			{Slug: "medium", Label: "Regular", PriceDeltaPaise: 12000, SortOrder: 0, IsActive: true},
			{Slug: "large", Label: "Family", PriceDeltaPaise: 24000, SortOrder: 1, IsActive: true},
			{Slug: "small", Label: "Personal", PriceDeltaPaise: 0, SortOrder: 2, IsActive: true},
		}
		if len(updated.Sizes) != len(wantSizes) {
			t.Fatalf("updated sizes = %d, want %d", len(updated.Sizes), len(wantSizes))
		}
		for i, want := range wantSizes {
			got := updated.Sizes[i]
			if got.Slug != want.Slug || got.Label != want.Label || got.PriceDeltaPaise != want.PriceDeltaPaise || got.SortOrder != want.SortOrder || got.IsActive != want.IsActive || got.ID == "" {
				t.Errorf("updated sizes[%d] = %+v, want %+v", i, got, want)
			}
		}
		wantCrusts := []m5CrustOption{
			{Slug: "thick", Label: "Classic", PriceDeltaPaise: 6000, SortOrder: 0, IsActive: true},
			{Slug: "thin", Label: "Crispy", PriceDeltaPaise: 1000, SortOrder: 1, IsActive: true},
		}
		if len(updated.Crusts) != len(wantCrusts) {
			t.Fatalf("updated crusts = %d, want %d", len(updated.Crusts), len(wantCrusts))
		}
		for i, want := range wantCrusts {
			got := updated.Crusts[i]
			if got.Slug != want.Slug || got.Label != want.Label || got.PriceDeltaPaise != want.PriceDeltaPaise || got.SortOrder != want.SortOrder || got.IsActive != want.IsActive || got.ID == "" {
				t.Errorf("updated crusts[%d] = %+v, want %+v", i, got, want)
			}
		}

		if got := m11CatalogVersion(t, app); got != versionBefore+1 {
			t.Errorf("catalog_version after pricing options update = %d, want %d", got, versionBefore+1)
		}
		rows := m11AuditRows(t, app, "pricing_options.update")
		if len(rows) != auditBefore+1 {
			t.Fatalf("pricing_options.update audit rows = %d, want %d", len(rows), auditBefore+1)
		}
		last := rows[len(rows)-1]
		if last.ActorUserID == nil || *last.ActorUserID != adminID {
			t.Errorf("pricing_options.update actor = %v, want %s", last.ActorUserID, adminID)
		}
		if last.EntityType == nil || *last.EntityType != "restaurant" || last.EntityID == nil || *last.EntityID != restaurantID {
			t.Errorf("pricing_options.update entity = %v/%v, want restaurant/%s", last.EntityType, last.EntityID, restaurantID)
		}
		if last.Metadata["sizes"] != float64(3) || last.Metadata["crusts"] != float64(2) {
			t.Errorf("pricing_options.update metadata = %v, want sizes=3 crusts=2", last.Metadata)
		}

		// Admin GET reflects the persisted replacement.
		w = m11Do(t, app, token, http.MethodGet, m11PricingOptionsPath, nil)
		adminGet, _ := m11DecodePricingOptions(t, "GET admin options after update", w, http.StatusOK)
		if len(adminGet.Sizes) != 3 || adminGet.Sizes[0].Slug != "medium" || adminGet.Sizes[1].Slug != "large" || adminGet.Sizes[2].Slug != "small" {
			t.Errorf("admin GET sizes after update = %+v", adminGet.Sizes)
		}
		if len(adminGet.Crusts) != 2 || adminGet.Crusts[0].Slug != "thick" || adminGet.Crusts[1].Slug != "thin" {
			t.Errorf("admin GET crusts after update = %+v", adminGet.Crusts)
		}

		// Public /menu/options reflects labels, deltas and sort order immediately.
		public, _ := m5FetchOptions(t, app)
		if len(public.Sizes) != 3 || public.Sizes[0].Slug != "medium" || public.Sizes[0].Label != "Regular" || public.Sizes[0].PriceDeltaPaise != 12000 ||
			public.Sizes[1].Slug != "large" || public.Sizes[2].Slug != "small" || public.Sizes[2].Label != "Personal" {
			t.Errorf("public options sizes after update = %+v", public.Sizes)
		}
		if len(public.Crusts) != 2 || public.Crusts[0].Slug != "thick" || public.Crusts[0].Label != "Classic" ||
			public.Crusts[0].PriceDeltaPaise != 6000 || public.Crusts[1].Slug != "thin" || public.Crusts[1].Label != "Crispy" {
			t.Errorf("public options crusts after update = %+v", public.Crusts)
		}
		for _, size := range public.Sizes {
			if !size.IsActive {
				t.Errorf("public size %q inactive after replacement", size.Slug)
			}
		}
		for _, crust := range public.Crusts {
			if !crust.IsActive {
				t.Errorf("public crust %q inactive after replacement", crust.Slug)
			}
		}

		// Public product detail exposes the same options.
		detail, _ := m5FetchProductDetail(t, app, "margherita")
		if len(detail.Customization.Sizes) != 3 || detail.Customization.Sizes[0].Slug != "medium" || detail.Customization.Sizes[0].Label != "Regular" {
			t.Errorf("detail sizes after update = %+v", detail.Customization.Sizes)
		}
		if len(detail.Customization.Crusts) != 2 || detail.Customization.Crusts[0].Slug != "thick" || detail.Customization.Crusts[1].Slug != "thin" {
			t.Errorf("detail crusts after update = %+v", detail.Customization.Crusts)
		}

		// Quote uses the updated deltas: margherita 29900 + medium 12000 + thick 6000.
		quote, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "medium", "thick", nil, 1)))
		m6AssertSummary(t, "quote after option update", quote, m6SeedSummary(47900, 4900, 52800, 2000))
		m6AssertInt64(t, "quote size delta line", quote.Lines[0].UnitPricePaise, 47900)

		// ETags rotated because catalog_version bumped.
		w = m5Get(t, app, "/api/v1/menu/options", withHeader("If-None-Match", oldOptionsETag))
		if w.Code != http.StatusOK {
			t.Fatalf("GET options with stale ETag status = %d, want 200 (body=%q)", w.Code, w.Body.String())
		}
		newOptionsETag := m5AssertCacheHeaders(t, "GET options after update", w)
		if newOptionsETag == oldOptionsETag {
			t.Errorf("options ETag stayed %q after update", newOptionsETag)
		}
		w = m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", oldConfigETag))
		if w.Code != http.StatusOK {
			t.Fatalf("GET site config with stale ETag status = %d, want 200 (body=%q)", w.Code, w.Body.String())
		}
		newConfigETag := m5AssertCacheHeaders(t, "GET site config after update", w)
		if newConfigETag == oldConfigETag {
			t.Errorf("site config ETag stayed %q after update", newConfigETag)
		}
	})
}
