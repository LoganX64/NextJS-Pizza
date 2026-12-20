package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
)

var wantMenuPrices = map[string]int64{
	"margherita":            29900,
	"pepperoni":             39900,
	"farmhouse":             34900,
	"veggie-supreme":        37900,
	"bbq-chicken":           44900,
	"chicken-tikka":         45900,
	"paneer-tikka":          42900,
	"four-cheese":           49900,
	"hawaiian":              39900,
	"mexican-fiesta":        41900,
	"sicilian":              36900,
	"marinara":              27900,
	"diavola":               45900,
	"pesto-chicken":         48900,
	"corn-cheese":           32900,
	"mushroom-delight":      35900,
	"pepsi":                 6000,
	"lemonade":              8000,
	"iced-tea":              9000,
	"orange-juice":          10000,
	"chocolate-shake":       12000,
	"sparkling-water":       7000,
	"chocolate-sundae":      14900,
	"chocolate-lava-cake":   16900,
	"fruit-tart":            17900,
	"strawberry-cheesecake": 19900,
}

func formatTimeOfDay(t *testing.T, v pgtype.Time) string {
	t.Helper()
	if !v.Valid {
		t.Fatalf("unexpected NULL time of day")
	}
	seconds := v.Microseconds / 1_000_000
	return fmt.Sprintf("%02d:%02d", seconds/3600, (seconds%3600)/60)
}

// assertSeededCatalog verifies the seeded menu rows against the exported
// catalog and menu.ts prices (paise = menu.ts × 100).
func assertSeededCatalog(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	q *sqlc.Queries,
	catalog *seed.Catalog,
) (map[string]sqlc.Product, map[string]sqlc.Topping, sqlc.Restaurant) {
	t.Helper()

	// Products.
	products, err := q.ListCatalogProducts(ctx)
	if err != nil {
		t.Fatalf("ListCatalogProducts: %v", err)
	}
	if got, want := len(products), 26; got != want {
		t.Fatalf("seeded products = %d, want %d", got, want)
	}
	dbProducts := make(map[string]sqlc.Product, len(products))
	catalogProducts := make(map[string]seed.Product, len(catalog.Products))
	for _, cp := range catalog.Products {
		catalogProducts[cp.Slug] = cp
	}
	for _, p := range products {
		dbProducts[p.Slug] = p
		cp, ok := catalogProducts[p.Slug]
		if !ok {
			t.Errorf("seeded product %q is not in catalog.json", p.Slug)
			continue
		}
		if p.ID.Version() != 7 {
			t.Errorf("product %q id %s is not UUID v7", p.Slug, p.ID)
		}
		if p.BasePricePaise != cp.BasePricePaise {
			t.Errorf("product %q price = %d, catalog has %d", p.Slug, p.BasePricePaise, cp.BasePricePaise)
		}
		if want := wantMenuPrices[p.Slug]; p.BasePricePaise != want {
			t.Errorf("product %q price = %d, want menu.ts×100 = %d", p.Slug, p.BasePricePaise, want)
		}
		if p.Name != cp.Name || p.Description != cp.Description || p.ImageUrl != cp.ImageURL || p.CategoryType != cp.CategoryType {
			t.Errorf("product %q text/category fields differ from catalog.json", p.Slug)
		}
		if p.IsAvailable != cp.IsAvailable || p.IsPopular != cp.IsPopular || p.IsRecommended != cp.IsRecommended {
			t.Errorf("product %q flags differ from catalog.json", p.Slug)
		}
		if !matchBoolPtr(p.IsVeg, cp.IsVeg) {
			t.Errorf("product %q isVeg = %+v, want %v", p.Slug, p.IsVeg, cp.IsVeg)
		}
		if !matchTextPtr(p.Shape, cp.Shape) {
			t.Errorf("product %q shape = %+v, want %v", p.Slug, p.Shape, cp.Shape)
		}
		if !matchInt32Ptr(p.PopularRank, cp.PopularRank) || !matchTextPtr(p.PopularTag, cp.PopularTag) {
			t.Errorf("product %q popular rank/tag differs from catalog.json", p.Slug)
		}
		if !matchInt32Ptr(p.RecommendationRank, cp.RecommendationRank) {
			t.Errorf("product %q recommendation rank differs from catalog.json", p.Slug)
		}
		if p.DeletedAt.Valid {
			t.Errorf("product %q should not be soft-deleted after seed", p.Slug)
		}
	}
	if len(dbProducts) != len(wantMenuPrices) {
		t.Errorf("distinct seeded product slugs = %d, want %d", len(dbProducts), len(wantMenuPrices))
	}
	for slug := range wantMenuPrices {
		if _, ok := dbProducts[slug]; !ok {
			t.Errorf("menu.ts product %q missing from seeded products", slug)
		}
	}
	for _, forbidden := range []string{"garlic-bread", "coke"} {
		if _, ok := dbProducts[forbidden]; ok {
			t.Errorf("legacy non-menu product %q must not be seeded", forbidden)
		}
	}

	// Categories and curated memberships.
	categories, err := q.ListActiveCategories(ctx)
	if err != nil {
		t.Fatalf("ListActiveCategories: %v", err)
	}
	expectedCategories := []struct{ slug, name, kind string }{
		{"all", "All", "dynamic"},
		{"classic", "Classic", "curated"},
		{"veg", "Veg Pizza", "dynamic"},
		{"non-veg", "Non-Veg", "dynamic"},
		{"special", "Special", "curated"},
		{"beverages", "Beverages", "dynamic"},
		{"desserts", "Desserts", "dynamic"},
	}
	if len(categories) != len(expectedCategories) {
		t.Fatalf("active categories = %d, want %d", len(categories), len(expectedCategories))
	}
	catBySlug := make(map[string]sqlc.Category, len(categories))
	for i, want := range expectedCategories {
		c := categories[i]
		catBySlug[c.Slug] = c
		if c.Slug != want.slug || c.Name != want.name || c.Kind != want.kind || !c.IsActive {
			t.Errorf("category[%d] = %s/%s/%s active=%t, want %s/%s/%s active=true",
				i, c.Slug, c.Name, c.Kind, c.IsActive, want.slug, want.name, want.kind)
		}
		if c.ID.Version() != 7 {
			t.Errorf("category %q id %s is not UUID v7", c.Slug, c.ID)
		}
		if !c.ImageUrl.Valid || c.ImageUrl.String == "" {
			t.Errorf("category %q missing image_url", c.Slug)
		}
	}
	curated := map[string][]string{
		"classic": {"margherita", "pepperoni", "farmhouse", "four-cheese", "hawaiian", "sicilian"},
		"special": {"margherita", "pepperoni", "bbq-chicken", "paneer-tikka", "veggie-supreme", "pesto-chicken"},
	}
	for slug, wantSlugs := range curated {
		rows, err := q.ListProductsByCuratedCategory(ctx, catBySlug[slug].ID)
		if err != nil {
			t.Fatalf("ListProductsByCuratedCategory(%q): %v", slug, err)
		}
		got := make([]string, 0, len(rows))
		for _, p := range rows {
			got = append(got, p.Slug)
		}
		if strings.Join(got, ",") != strings.Join(wantSlugs, ",") {
			t.Errorf("category %q products = %v, want %v", slug, got, wantSlugs)
		}
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM product_categories`); got != 12 {
		t.Errorf("product_categories = %d, want 12", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM product_categories pc JOIN categories c ON c.id = pc.category_id WHERE c.kind = 'dynamic'`); got != 0 {
		t.Errorf("dynamic category memberships = %d, want 0", got)
	}

	// Sizes and crusts.
	sizes, err := q.ListActiveSizes(ctx)
	if err != nil {
		t.Fatalf("ListActiveSizes: %v", err)
	}
	wantSizes := []struct {
		slug, label string
		delta       int64
	}{
		{"small", "Small", 0},
		{"medium", "Medium", 10000},
		{"large", "Large", 20000},
	}
	if len(sizes) != len(wantSizes) {
		t.Fatalf("active sizes = %d, want %d", len(sizes), len(wantSizes))
	}
	for i, want := range wantSizes {
		s := sizes[i]
		if s.Slug != want.slug || s.Label != want.label || s.PriceDeltaPaise != want.delta || !s.IsActive {
			t.Errorf("size[%d] = %s/%s/%d active=%t, want %s/%s/%d active=true", i, s.Slug, s.Label, s.PriceDeltaPaise, s.IsActive, want.slug, want.label, want.delta)
		}
	}

	crusts, err := q.ListActiveCrusts(ctx)
	if err != nil {
		t.Fatalf("ListActiveCrusts: %v", err)
	}
	wantCrusts := []struct {
		slug, label string
		delta       int64
	}{
		{"thin", "Thin", 0},
		{"thick", "Thick", 5000},
	}
	if len(crusts) != len(wantCrusts) {
		t.Fatalf("active crusts = %d, want %d", len(crusts), len(wantCrusts))
	}
	for i, want := range wantCrusts {
		c := crusts[i]
		if c.Slug != want.slug || c.Label != want.label || c.PriceDeltaPaise != want.delta || !c.IsActive {
			t.Errorf("crust[%d] = %s/%s/%d active=%t, want %s/%s/%d active=true", i, c.Slug, c.Label, c.PriceDeltaPaise, c.IsActive, want.slug, want.label, want.delta)
		}
	}

	// Toppings; no product_toppings allow-list rows are seeded (empty = all).
	toppings, err := q.ListAvailableToppings(ctx)
	if err != nil {
		t.Fatalf("ListAvailableToppings: %v", err)
	}
	wantToppings := []struct {
		slug, name string
		isVeg      bool
	}{
		{"chicken", "Chicken", false},
		{"jalapeno", "Jalapeño", true},
		{"cheese", "Cheese", true},
	}
	if len(toppings) != len(wantToppings) {
		t.Fatalf("available toppings = %d, want %d", len(toppings), len(wantToppings))
	}
	toppingBySlug := make(map[string]sqlc.Topping, len(toppings))
	for i, want := range wantToppings {
		tp := toppings[i]
		toppingBySlug[tp.Slug] = tp
		if tp.Slug != want.slug || tp.Name != want.name || tp.PricePaise != 5000 || !tp.IsAvailable || !tp.IsVeg.Valid || tp.IsVeg.Bool != want.isVeg {
			t.Errorf("topping[%d] = %s/%q/%d veg=%+v available=%t, want %s/%q/5000 veg=%t available=true",
				i, tp.Slug, tp.Name, tp.PricePaise, tp.IsVeg, tp.IsAvailable, want.slug, want.name, want.isVeg)
		}
		if !tp.ImageUrl.Valid || tp.ImageUrl.String == "" || tp.ID.Version() != 7 {
			t.Errorf("topping %q missing image or non-v7 id", tp.Slug)
		}
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM product_toppings`); got != 0 {
		t.Errorf("product_toppings rows = %d, want 0", got)
	}
	pepperoni := dbProducts["pepperoni"]
	if got := queryInt(t, pool, `SELECT count(*) FROM product_toppings WHERE product_id = $1`, pepperoni.ID); got != 0 {
		t.Errorf("product_toppings rows for pizza = %d, want 0", got)
	}

	// Restaurant and opening hours.
	restaurant, err := q.GetRestaurant(ctx)
	if err != nil {
		t.Fatalf("GetRestaurant: %v", err)
	}
	if restaurant.ID.Version() != 7 {
		t.Errorf("restaurant id %s is not UUID v7", restaurant.ID)
	}
	if restaurant.Slug != "pizzaiolo-new-delhi" || restaurant.Name != "Pizzaiolo" || restaurant.Tagline == "" || restaurant.Description == "" {
		t.Errorf("unexpected restaurant identity: %+v", restaurant)
	}
	if restaurant.Phone != "+91 9800 098 998" || restaurant.Email != "hello@pizzaiolo.com" ||
		restaurant.AddressLine1 != "12 Silco Street, Sector 21" || restaurant.City != "New Delhi" ||
		restaurant.State != "New Delhi" || restaurant.PostalCode != "110001" {
		t.Errorf("unexpected restaurant contact/address: phone=%q email=%q line1=%q city=%q state=%q pin=%q",
			restaurant.Phone, restaurant.Email, restaurant.AddressLine1, restaurant.City, restaurant.State, restaurant.PostalCode)
	}
	if restaurant.Country != "IN" || restaurant.Currency != "INR" || restaurant.Timezone != "Asia/Kolkata" {
		t.Errorf("restaurant country/currency/timezone = %q/%q/%q", restaurant.Country, restaurant.Currency, restaurant.Timezone)
	}
	if restaurant.DeliveryFeePaise != 4900 || !restaurant.FreeDeliveryThresholdPaise.Valid || restaurant.FreeDeliveryThresholdPaise.Int64 != 49900 ||
		restaurant.MinOrderPaise != 0 || restaurant.EstimatedDeliveryMinutes != 45 || !restaurant.IsAcceptingOrders || !restaurant.TaxInclusive {
		t.Errorf("unexpected restaurant delivery/settings: fee=%d threshold=%+v min=%d eta=%d accepting=%t taxInclusive=%t",
			restaurant.DeliveryFeePaise, restaurant.FreeDeliveryThresholdPaise, restaurant.MinOrderPaise,
			restaurant.EstimatedDeliveryMinutes, restaurant.IsAcceptingOrders, restaurant.TaxInclusive)
	}
	if restaurant.CatalogVersion != 1 {
		t.Errorf("restaurant catalog_version = %d, want 1", restaurant.CatalogVersion)
	}
	var socials map[string]string
	if err := json.Unmarshal(restaurant.SocialLinks, &socials); err != nil {
		t.Errorf("unmarshal social_links: %v", err)
	}
	for _, network := range []string{"instagram", "facebook", "youtube"} {
		if socials[network] != "#" {
			t.Errorf("social link %q = %q, want #", network, socials[network])
		}
	}
	bySlug, err := q.GetRestaurantBySlug(ctx, "pizzaiolo-new-delhi")
	if err != nil || bySlug.ID != restaurant.ID {
		t.Errorf("GetRestaurantBySlug = %v, %v", bySlug.ID, err)
	}

	hours, err := q.ListOpeningHours(ctx, restaurant.ID)
	if err != nil {
		t.Fatalf("ListOpeningHours: %v", err)
	}
	wantHours := []string{
		"12:00-22:00", // Sunday
		"11:00-23:00", // Monday
		"11:00-23:00", // Tuesday
		"11:00-23:00", // Wednesday
		"11:00-23:00", // Thursday
		"11:00-00:00", // Friday
		"11:00-00:00", // Saturday
	}
	if len(hours) != len(wantHours) {
		t.Fatalf("opening hours = %d, want %d", len(hours), len(wantHours))
	}
	for i, h := range hours {
		if int(h.DayOfWeek) != i {
			t.Errorf("opening hour[%d] day_of_week = %d", i, h.DayOfWeek)
		}
		if h.IsClosed {
			t.Errorf("opening hour day %d should be open", i)
		}
		got := formatTimeOfDay(t, h.OpensAt) + "-" + formatTimeOfDay(t, h.ClosesAt)
		if got != wantHours[i] {
			t.Errorf("opening hour day %d = %s, want %s", i, got, wantHours[i])
		}
	}

	return dbProducts, toppingBySlug, restaurant
}
