package tests

import (
	"testing"

	"github.com/google/uuid"
)

func TestM5MenuToppingsSeeded(t *testing.T) {
	app := newM5App(t)
	toppings := m5FetchToppings(t, app) // exact keys + meta.count asserted in helper

	want := []struct {
		slug, name, image string
		isVeg             bool
	}{
		{"chicken", "Chicken", "/icons/images/menu/toppings/chicken.png", false},
		{"jalapeno", "Jalapeño", "/icons/images/menu/toppings/jelapeno.png", true},
		{"cheese", "Cheese", "/icons/images/menu/toppings/cheese.png", true},
	}
	if len(toppings) != len(want) {
		t.Fatalf("toppings length = %d, want 3", len(toppings))
	}
	for i, w := range want {
		got := toppings[i]
		if got.Slug != w.slug || got.Name != w.name || got.PricePaise != 5000 || got.SortOrder != i || !got.IsAvailable {
			t.Errorf("toppings[%d] = %s/%q/%d sort%d available%t, want %s/%q/5000 sort%d available=true",
				i, got.Slug, got.Name, got.PricePaise, got.SortOrder, got.IsAvailable, w.slug, w.name, i)
		}
		if got.IsVeg == nil || *got.IsVeg != w.isVeg {
			t.Errorf("toppings[%d] (%s) isVeg = %v, want %t", i, w.slug, got.IsVeg, w.isVeg)
		}
		if got.ImageURL == nil || *got.ImageURL != w.image {
			t.Errorf("toppings[%d] (%s) imageUrl = %v, want %q", i, w.slug, got.ImageURL, w.image)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("toppings[%d] (%s) id %q is not a UUID: %v", i, w.slug, got.ID, err)
		}
	}
}

func TestM5MenuToppingsUnavailableOmitted(t *testing.T) {
	app := newM5App(t)
	m5Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'jalapeno'`)
	m5BumpCatalogVersion(t, app)

	toppings := m5FetchToppings(t, app)
	m5AssertStringsEqual(t, "toppings with jalapeno unavailable", m5ToppingSlugs(toppings), []string{"chicken", "cheese"})
}

func TestM5MenuOptionsSeeded(t *testing.T) {
	app := newM5App(t)
	options, _ := m5FetchOptions(t, app) // exact keys, no-meta envelope asserted in helper

	wantSizes := []struct {
		slug, label string
		delta       int64
	}{
		{"small", "Small", 0},
		{"medium", "Medium", 10000},
		{"large", "Large", 20000},
	}
	if len(options.Sizes) != len(wantSizes) {
		t.Fatalf("options sizes length = %d, want 3", len(options.Sizes))
	}
	for i, want := range wantSizes {
		got := options.Sizes[i]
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
	if len(options.Crusts) != len(wantCrusts) {
		t.Fatalf("options crusts length = %d, want 2", len(options.Crusts))
	}
	for i, want := range wantCrusts {
		got := options.Crusts[i]
		if got.Slug != want.slug || got.Label != want.label || got.PriceDeltaPaise != want.delta || got.SortOrder != i || !got.IsActive {
			t.Errorf("crusts[%d] = %s/%s/%d sort%d active%t, want %s/%s/%d sort%d active=true",
				i, got.Slug, got.Label, got.PriceDeltaPaise, got.SortOrder, got.IsActive, want.slug, want.label, want.delta, i)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("crusts[%d] id %q is not a UUID: %v", i, got.ID, err)
		}
	}
}

func TestM5MenuOptionsInactiveOmitted(t *testing.T) {
	app := newM5App(t)

	m5Exec(t, app, `UPDATE sizes SET is_active = false WHERE slug = 'large'`)
	m5BumpCatalogVersion(t, app)
	options, _ := m5FetchOptions(t, app)
	sizeSlugs := make([]string, 0, len(options.Sizes))
	for _, size := range options.Sizes {
		sizeSlugs = append(sizeSlugs, size.Slug)
	}
	m5AssertStringsEqual(t, "options sizes with large inactive", sizeSlugs, []string{"small", "medium"})

	m5Exec(t, app, `UPDATE crusts SET is_active = false WHERE slug = 'thick'`)
	m5BumpCatalogVersion(t, app)
	options, _ = m5FetchOptions(t, app)
	crustSlugs := make([]string, 0, len(options.Crusts))
	for _, crust := range options.Crusts {
		crustSlugs = append(crustSlugs, crust.Slug)
	}
	m5AssertStringsEqual(t, "options crusts with thick inactive", crustSlugs, []string{"thin"})
	// Sizes remain as deactivated above.
	if len(options.Sizes) != 2 {
		t.Errorf("options sizes after crust change = %d, want 2", len(options.Sizes))
	}
}
