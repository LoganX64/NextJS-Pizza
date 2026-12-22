package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestM5ProductDetailMargherita(t *testing.T) {
	app := newM5App(t)
	detail, _ := m5FetchProductDetail(t, app, "margherita") // exact key sets asserted in helper

	if detail.Slug != "margherita" || detail.CategoryType != "pizza" {
		t.Errorf("detail slug/category = %q/%q", detail.Slug, detail.CategoryType)
	}
	if detail.Shape == nil || *detail.Shape != "round" {
		t.Errorf("margherita shape = %v, want round", detail.Shape)
	}
	if detail.IsVeg == nil || !*detail.IsVeg {
		t.Errorf("margherita isVeg = %v, want true", detail.IsVeg)
	}
	if detail.BasePricePaise != 29900 {
		t.Errorf("margherita basePricePaise = %d, want 29900", detail.BasePricePaise)
	}
	if !detail.IsPopular || detail.PopularRank == nil || *detail.PopularRank != 1 ||
		detail.PopularTag == nil || *detail.PopularTag != "Bestseller" || !detail.IsAvailable {
		t.Errorf("margherita flags = popular%t rank%v tag%v available%t, want true/1/Bestseller/true",
			detail.IsPopular, detail.PopularRank, detail.PopularTag, detail.IsAvailable)
	}
	if _, err := uuid.Parse(detail.ID); err != nil {
		t.Errorf("margherita id %q is not a UUID: %v", detail.ID, err)
	}

	wantSizes := []struct {
		slug, label string
		delta       int64
	}{
		{"small", "Small", 0},
		{"medium", "Medium", 10000},
		{"large", "Large", 20000},
	}
	if len(detail.Customization.Sizes) != len(wantSizes) {
		t.Fatalf("sizes length = %d, want 3", len(detail.Customization.Sizes))
	}
	for i, want := range wantSizes {
		got := detail.Customization.Sizes[i]
		if got.Slug != want.slug || got.Label != want.label || got.PriceDeltaPaise != want.delta || got.SortOrder != i || !got.IsActive {
			t.Errorf("sizes[%d] = %s/%s/%d sort%d active%t, want %s/%s/%d sort%d active=true",
				i, got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive, want.slug, want.label, want.delta, i)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("sizes[%d] id %q is not a UUID: %v", i, got.ID, err)
		}
	}

	wantCrusts := []struct {
		slug, label string
		delta       int64
	}{
		{"thin", "Thin", 0},
		{"thick", "Thick", 5000},
	}
	if len(detail.Customization.Crusts) != len(wantCrusts) {
		t.Fatalf("crusts length = %d, want 2", len(detail.Customization.Crusts))
	}
	for i, want := range wantCrusts {
		got := detail.Customization.Crusts[i]
		if got.Slug != want.slug || got.Label != want.label || got.PriceDeltaPaise != want.delta || got.SortOrder != i || !got.IsActive {
			t.Errorf("crusts[%d] = %s/%s/%d sort%d active%t, want %s/%s/%d sort%d active=true",
				i, got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive, want.slug, want.label, want.delta, i)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("crusts[%d] id %q is not a UUID: %v", i, got.ID, err)
		}
	}

	wantToppings := []struct {
		slug, name string
		isVeg      bool
	}{
		{"chicken", "Chicken", false},
		{"jalapeno", "Jalapeño", true},
		{"cheese", "Cheese", true},
	}
	if len(detail.Customization.Toppings) != len(wantToppings) {
		t.Fatalf("toppings length = %d, want 3", len(detail.Customization.Toppings))
	}
	if len(detail.AllowedToppingID) != len(wantToppings) {
		t.Fatalf("allowedToppingIds length = %d, want 3", len(detail.AllowedToppingID))
	}
	for i, want := range wantToppings {
		got := detail.Customization.Toppings[i]
		if got.Slug != want.slug || got.Name != want.name || got.PricePaise != 5000 || got.SortOrder != i || !got.IsAvailable {
			t.Errorf("toppings[%d] = %s/%q/%d sort%d available%t, want %s/%q/5000 sort%d available=true",
				i, got.Slug, got.Name, got.PricePaise, got.SortOrder, got.IsAvailable, want.slug, want.name, i)
		}
		if got.IsVeg == nil || *got.IsVeg != want.isVeg {
			t.Errorf("toppings[%d] (%s) isVeg = %v, want %t", i, want.slug, got.IsVeg, want.isVeg)
		}
		if got.ImageURL == nil || *got.ImageURL == "" {
			t.Errorf("toppings[%d] (%s) imageUrl must be a non-empty string", i, want.slug)
		}
		if detail.AllowedToppingID[i] != got.ID {
			t.Errorf("allowedToppingIds[%d] = %q, want toppings[%d].id %q (same order)", i, detail.AllowedToppingID[i], i, got.ID)
		}
		if _, err := uuid.Parse(detail.AllowedToppingID[i]); err != nil {
			t.Errorf("allowedToppingIds[%d] %q is not a UUID: %v", i, detail.AllowedToppingID[i], err)
		}
	}
}

func TestM5ProductDetailBeverageEmptyCustomization(t *testing.T) {
	app := newM5App(t)
	for _, slug := range []string{"pepsi", "chocolate-sundae"} {
		detail, obj := m5FetchProductDetail(t, app, slug)
		if slug == "pepsi" {
			if detail.CategoryType != "beverage" || detail.IsVeg != nil || detail.Shape != nil {
				t.Errorf("pepsi category/isVeg/shape = %q/%v/%v, want beverage/null/null", detail.CategoryType, detail.IsVeg, detail.Shape)
			}
		}
		if len(detail.Customization.Sizes) != 0 || len(detail.Customization.Crusts) != 0 || len(detail.Customization.Toppings) != 0 {
			t.Errorf("%s customization must be empty, got sizes%d crusts%d toppings%d",
				slug, len(detail.Customization.Sizes), len(detail.Customization.Crusts), len(detail.Customization.Toppings))
		}
		if len(detail.AllowedToppingID) != 0 {
			t.Errorf("%s allowedToppingIds = %v, want []", slug, detail.AllowedToppingID)
		}
		// Raw arrays must be literal [] (non-null) for the customization fields.
		customObj := m5JSONObject(t, slug+" customization raw", obj["customization"])
		for _, key := range []string{"sizes", "crusts", "toppings"} {
			m5AssertEmptyJSONArray(t, slug+" customization."+key, customObj[key])
		}
		m5AssertEmptyJSONArray(t, slug+" allowedToppingIds", obj["allowedToppingIds"])
	}
}

func TestM5ProductDetailUnavailableStill200(t *testing.T) {
	app := newM5App(t)
	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'sicilian'`)
	m5BumpCatalogVersion(t, app)

	detail, _ := m5FetchProductDetail(t, app, "sicilian")
	if detail.IsAvailable {
		t.Errorf("sicilian isAvailable = true, want false (but still 200)")
	}
	if detail.Slug != "sicilian" || detail.Shape == nil || *detail.Shape != "square" {
		t.Errorf("sicilian detail slug/shape = %q/%v, want sicilian/square", detail.Slug, detail.Shape)
	}
}

func TestM5ProductDetailNotFound(t *testing.T) {
	app := newM5App(t)

	w := m5Get(t, app, "/api/v1/menu/products/no-such-product")
	m3ExpectError(t, w, http.StatusNotFound, "NOT_FOUND")

	// Soft-deleted products are also 404 (only unavailable ones stay 200).
	m5Exec(t, app, `UPDATE products SET deleted_at = now() WHERE slug = 'marinara'`)
	m5BumpCatalogVersion(t, app)
	w = m5Get(t, app, "/api/v1/menu/products/marinara")
	m3ExpectError(t, w, http.StatusNotFound, "NOT_FOUND")
}

func TestM5ProductDetailToppingAllowList(t *testing.T) {
	app := newM5App(t)
	productID := m5ProductID(t, app, "margherita")
	chickenID := m5ToppingID(t, app, "chicken")
	cheeseID := m5ToppingID(t, app, "cheese")

	// Baseline: no product_toppings rows means all available toppings.
	detail, _ := m5FetchProductDetail(t, app, "margherita")
	if got := m5ToppingSlugs(detail.Customization.Toppings); strings.Join(got, ",") != "chicken,jalapeno,cheese" {
		t.Fatalf("baseline toppings = %v, want [chicken jalapeno cheese]", got)
	}

	// Inserting a cheese-only allow-list restricts toppings and allowed IDs.
	m5Exec(t, app, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, productID, cheeseID)
	m5BumpCatalogVersion(t, app)
	detail, _ = m5FetchProductDetail(t, app, "margherita")
	if got := m5ToppingSlugs(detail.Customization.Toppings); strings.Join(got, ",") != "cheese" {
		t.Fatalf("allowlist [cheese] toppings = %v, want [cheese]", got)
	}
	if len(detail.AllowedToppingID) != 1 || detail.AllowedToppingID[0] != cheeseID.String() {
		t.Fatalf("allowlist [cheese] allowedToppingIds = %v, want [%s]", detail.AllowedToppingID, cheeseID)
	}

	// Adding chicken to the allow-list shows both (in sort order), until now:
	// making an allowlisted topping unavailable omits it from both lists.
	m5Exec(t, app, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, productID, chickenID)
	m5Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'chicken'`)
	m5BumpCatalogVersion(t, app)
	detail, _ = m5FetchProductDetail(t, app, "margherita")
	if got := m5ToppingSlugs(detail.Customization.Toppings); strings.Join(got, ",") != "cheese" {
		t.Fatalf("allowlist with unavailable chicken toppings = %v, want [cheese]", got)
	}
	if len(detail.AllowedToppingID) != 1 || detail.AllowedToppingID[0] != cheeseID.String() {
		t.Fatalf("allowlist with unavailable chicken allowedToppingIds = %v, want [%s]", detail.AllowedToppingID, cheeseID)
	}

	// Deleting the allow-list rows (and re-enabling chicken) restores all 3.
	m5Exec(t, app, `DELETE FROM product_toppings WHERE product_id = $1`, productID)
	m5Exec(t, app, `UPDATE toppings SET is_available = true WHERE slug = 'chicken'`)
	m5BumpCatalogVersion(t, app)
	detail, _ = m5FetchProductDetail(t, app, "margherita")
	if got := m5ToppingSlugs(detail.Customization.Toppings); strings.Join(got, ",") != "chicken,jalapeno,cheese" {
		t.Fatalf("restored toppings = %v, want [chicken jalapeno cheese]", got)
	}
	if len(detail.AllowedToppingID) != 3 {
		t.Fatalf("restored allowedToppingIds length = %d, want 3", len(detail.AllowedToppingID))
	}
	for i, topping := range detail.Customization.Toppings {
		if detail.AllowedToppingID[i] != topping.ID {
			t.Errorf("restored allowedToppingIds[%d] = %q, want %q", i, detail.AllowedToppingID[i], topping.ID)
		}
	}
}
