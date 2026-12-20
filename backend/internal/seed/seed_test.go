package seed

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }
func int32Ptr(v int32) *int32 { return &v }

// validCatalog returns a minimal catalog that passes every validation rule.
// Each test mutates the fresh copy to isolate a single failure.
func validCatalog() *Catalog {
	hours := make([]OpeningHour, 7)
	for day := 0; day < 7; day++ {
		hours[day] = OpeningHour{
			DayOfWeek: int16(day),
			OpensAt:   strPtr("11:00"),
			ClosesAt:  strPtr("23:00"),
		}
	}
	return &Catalog{
		Restaurant: Restaurant{
			Slug:     "pizzaiolo-new-delhi",
			Name:     "Pizzaiolo",
			Timezone: "Asia/Kolkata",
		},
		OpeningHours: hours,
		Sizes:        []Size{{Slug: "small", Label: "Small"}},
		Crusts:       []Crust{{Slug: "thin", Label: "Thin"}},
		Toppings:     []Topping{{Slug: "cheese", Name: "Cheese", PricePaise: 5000}},
		Categories:   []Category{{Slug: "all", Name: "All", Kind: "dynamic"}},
		Products: []Product{{
			Slug:           "margherita",
			Name:           "Margherita Pizza",
			ImageURL:       "/img/margherita.png",
			CategoryType:   "pizza",
			BasePricePaise: 29900,
			IsVeg:          boolPtr(true),
			Shape:          strPtr("round"),
			IsPopular:      true,
			PopularRank:    int32Ptr(1),
			PopularTag:     strPtr("Bestseller"),
		}},
	}
}

func parseCatalogJSON(t *testing.T, catalog *Catalog) (*Catalog, error) {
	t.Helper()
	raw, err := json.Marshal(catalog)
	if err != nil {
		t.Fatalf("marshal catalog: %v", err)
	}
	return ParseCatalog(raw)
}

func TestParseCatalogValidCases(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Catalog)
	}{
		{"minimal", func(*Catalog) {}},
		{"closed day", func(c *Catalog) {
			c.OpeningHours[0].IsClosed = true
			c.OpeningHours[0].OpensAt = nil
			c.OpeningHours[0].ClosesAt = nil
		}},
		{"overnight close", func(c *Catalog) {
			c.OpeningHours[5].ClosesAt = strPtr("00:00")
		}},
		{"non-pizza without shape", func(c *Catalog) {
			c.Products = append(c.Products, Product{
				Slug:           "pepsi",
				Name:           "Pepsi",
				ImageURL:       "/img/pepsi.png",
				CategoryType:   "beverage",
				BasePricePaise: 6000,
			})
			c.Products = append(c.Products, Product{
				Slug:           "sundae",
				Name:           "Sundae",
				ImageURL:       "/img/sundae.png",
				CategoryType:   "dessert",
				BasePricePaise: 14900,
				IsVeg:          boolPtr(true),
			})
		}},
		{"square pizza", func(c *Catalog) {
			c.Products[0].Shape = strPtr("square")
		}},
		{"recommended product", func(c *Catalog) {
			c.Products[0].IsRecommended = true
			c.Products[0].RecommendationRank = int32Ptr(1)
		}},
		{"curated category", func(c *Catalog) {
			c.Categories = append(c.Categories, Category{
				Slug:         "classic",
				Name:         "Classic",
				Kind:         "curated",
				ProductSlugs: []string{"margherita"},
			})
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			catalog := validCatalog()
			tc.mutate(catalog)
			parsed, err := parseCatalogJSON(t, catalog)
			if err != nil {
				t.Fatalf("ParseCatalog: %v", err)
			}
			if len(parsed.Products) != len(catalog.Products) {
				t.Fatalf("products = %d, want %d", len(parsed.Products), len(catalog.Products))
			}
		})
	}
}

func TestParseCatalogRejectsInvalidCatalogs(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Catalog)
		want   string
	}{
		{"missing restaurant slug", func(c *Catalog) { c.Restaurant.Slug = "" }, "restaurant slug and name are required"},
		{"missing restaurant name", func(c *Catalog) { c.Restaurant.Name = " " }, "restaurant slug and name are required"},
		{"missing restaurant timezone", func(c *Catalog) { c.Restaurant.Timezone = "" }, "restaurant timezone is required"},
		{"no products", func(c *Catalog) { c.Products = nil }, "at least one product is required"},
		{"no categories", func(c *Catalog) { c.Categories = nil }, "at least one category is required"},
		{"no sizes", func(c *Catalog) { c.Sizes = nil }, "sizes, crusts and toppings are required"},
		{"no crusts", func(c *Catalog) { c.Crusts = nil }, "sizes, crusts and toppings are required"},
		{"no toppings", func(c *Catalog) { c.Toppings = nil }, "sizes, crusts and toppings are required"},
		{"six opening hours", func(c *Catalog) { c.OpeningHours = c.OpeningHours[:6] }, "openingHours must have 7 entries"},
		{"opening hour day negative", func(c *Catalog) { c.OpeningHours[0].DayOfWeek = -1 }, "dayOfWeek -1 out of range"},
		{"opening hour day seven", func(c *Catalog) { c.OpeningHours[6].DayOfWeek = 7 }, "dayOfWeek 7 out of range"},
		{"duplicate opening hour day", func(c *Catalog) { c.OpeningHours[1].DayOfWeek = 0 }, "duplicates day 0"},
		{"closed day with times", func(c *Catalog) { c.OpeningHours[0].IsClosed = true }, "is closed but has times"},
		{"open day missing opens", func(c *Catalog) { c.OpeningHours[0].OpensAt = nil }, "is open but is missing times"},
		{"open day missing closes", func(c *Catalog) { c.OpeningHours[0].ClosesAt = nil }, "is open but is missing times"},
		{"open equals close", func(c *Catalog) { c.OpeningHours[0].ClosesAt = strPtr("11:00") }, "equal open and close times"},
		{"invalid opens time", func(c *Catalog) { c.OpeningHours[0].OpensAt = strPtr("9:00") }, "opensAt"},
		{"invalid closes time", func(c *Catalog) { c.OpeningHours[0].ClosesAt = strPtr("25:00") }, "closesAt"},
		{"duplicate category slug", func(c *Catalog) {
			c.Categories = append(c.Categories, Category{Slug: "all", Name: "Again", Kind: "dynamic"})
		}, "duplicate category slug"},
		{"empty category slug", func(c *Catalog) { c.Categories[0].Slug = "" }, "category slug must not be empty"},
		{"duplicate product slug", func(c *Catalog) {
			c.Products = append(c.Products, Product{
				Slug: "margherita", Name: "Again", ImageURL: "/x.png", CategoryType: "beverage",
			})
		}, "duplicate product slug"},
		{"empty product slug", func(c *Catalog) { c.Products[0].Slug = "" }, "product slug must not be empty"},
		{"product missing name", func(c *Catalog) { c.Products[0].Name = " " }, "missing slug, name or imageUrl"},
		{"product missing image", func(c *Catalog) { c.Products[0].ImageURL = "" }, "missing slug, name or imageUrl"},
		{"negative base price", func(c *Catalog) { c.Products[0].BasePricePaise = -1 }, "negative basePricePaise"},
		{"pizza missing isVeg", func(c *Catalog) { c.Products[0].IsVeg = nil }, "requires isVeg and shape"},
		{"pizza missing shape", func(c *Catalog) { c.Products[0].Shape = nil }, "requires isVeg and shape"},
		{"pizza invalid shape", func(c *Catalog) { c.Products[0].Shape = strPtr("triangle") }, `invalid shape "triangle"`},
		{"non-pizza with shape", func(c *Catalog) {
			c.Products = append(c.Products, Product{
				Slug: "pepsi", Name: "Pepsi", ImageURL: "/p.png", CategoryType: "beverage", Shape: strPtr("round"),
			})
		}, "must not have shape"},
		{"invalid category type", func(c *Catalog) { c.Products[0].CategoryType = "salad" }, `invalid categoryType "salad"`},
		{"popular missing rank", func(c *Catalog) { c.Products[0].PopularRank = nil }, "requires popularRank >= 1"},
		{"popular rank zero", func(c *Catalog) { c.Products[0].PopularRank = int32Ptr(0) }, "requires popularRank >= 1"},
		{"non-popular with rank", func(c *Catalog) { c.Products[0].IsPopular = false }, "must not have popularRank"},
		{"duplicate popular rank", func(c *Catalog) {
			c.Products = append(c.Products, Product{
				Slug: "pepperoni", Name: "Pepperoni", ImageURL: "/p.png", CategoryType: "pizza",
				IsVeg: boolPtr(false), Shape: strPtr("round"), IsPopular: true, PopularRank: int32Ptr(1),
			})
		}, "duplicate popularRank 1"},
		{"recommended missing rank", func(c *Catalog) {
			c.Products[0].IsRecommended = true
		}, "requires recommendationRank >= 1"},
		{"recommended rank zero", func(c *Catalog) {
			c.Products[0].IsRecommended = true
			c.Products[0].RecommendationRank = int32Ptr(0)
		}, "requires recommendationRank >= 1"},
		{"non-recommended with rank", func(c *Catalog) {
			c.Products[0].RecommendationRank = int32Ptr(1)
		}, "must not have recommendationRank"},
		{"duplicate recommendation rank", func(c *Catalog) {
			c.Products[0].IsRecommended = true
			c.Products[0].RecommendationRank = int32Ptr(1)
			c.Products = append(c.Products, Product{
				Slug: "pepperoni", Name: "Pepperoni", ImageURL: "/p.png", CategoryType: "pizza",
				IsVeg: boolPtr(false), Shape: strPtr("round"), IsRecommended: true, RecommendationRank: int32Ptr(1),
			})
		}, "duplicate recommendationRank 1"},
		{"duplicate size slug", func(c *Catalog) {
			c.Sizes = append(c.Sizes, Size{Slug: "small", Label: "Again"})
		}, "duplicate size slug"},
		{"duplicate crust slug", func(c *Catalog) {
			c.Crusts = append(c.Crusts, Crust{Slug: "thin", Label: "Again"})
		}, "duplicate crust slug"},
		{"duplicate topping slug", func(c *Catalog) {
			c.Toppings = append(c.Toppings, Topping{Slug: "cheese", Name: "Again"})
		}, "duplicate topping slug"},
		{"dynamic category with product slugs", func(c *Catalog) {
			c.Categories[0].ProductSlugs = []string{"margherita"}
		}, "dynamic category \"all\" must not have productSlugs"},
		{"curated category unknown product", func(c *Catalog) {
			c.Categories = append(c.Categories, Category{
				Slug: "classic", Name: "Classic", Kind: "curated", ProductSlugs: []string{"missing"},
			})
		}, "references unknown product \"missing\""},
		{"category invalid kind", func(c *Catalog) { c.Categories[0].Kind = "custom" }, `invalid kind "custom"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			catalog := validCatalog()
			tc.mutate(catalog)
			_, err := parseCatalogJSON(t, catalog)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestParseCatalogRejectsMalformedJSON(t *testing.T) {
	valid, err := json.Marshal(validCatalog())
	if err != nil {
		t.Fatalf("marshal valid catalog: %v", err)
	}

	cases := []struct {
		name   string
		raw    string
		prefix string
	}{
		{"malformed", `{"restaurant":`, "decode catalog"},
		{"unknown top-level field", `{"restaurant":{},"unknown":true}`, `unknown field "unknown"`},
		{"trailing content", string(valid) + `{}`, "unexpected trailing content"},
		{"null catalog", `null`, "restaurant slug and name are required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseCatalog([]byte(tc.raw))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.prefix)
			}
			if !strings.Contains(err.Error(), tc.prefix) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.prefix)
			}
		})
	}
}

func TestParseCatalogEmbeddedMenuExport(t *testing.T) {
	catalog, err := ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("ParseCatalog(embedded): %v", err)
	}

	if catalog.Source != "client-ui/src/data/menu.ts" {
		t.Errorf("source = %q", catalog.Source)
	}
	if got, want := len(catalog.Products), 26; got != want {
		t.Fatalf("products = %d, want %d (16 pizzas + 6 beverages + 4 desserts)", got, want)
	}
	var pizzas, beverages, desserts int
	for _, p := range catalog.Products {
		switch p.CategoryType {
		case "pizza":
			pizzas++
		case "beverage":
			beverages++
		case "dessert":
			desserts++
		}
		if !p.IsAvailable {
			t.Errorf("product %q is not available", p.Slug)
		}
		if p.Slug == "garlic-bread" || p.Slug == "coke" {
			t.Errorf("unexpected non-menu product %q in seed catalog", p.Slug)
		}
	}
	if pizzas != 16 || beverages != 6 || desserts != 4 {
		t.Errorf("category types = pizzas:%d beverages:%d desserts:%d, want 16/6/4", pizzas, beverages, desserts)
	}
	if got := len(catalog.Categories); got != 7 {
		t.Errorf("categories = %d, want 7", got)
	}
	if got := len(catalog.Toppings); got != 3 {
		t.Errorf("toppings = %d, want 3", got)
	}
	if got := len(catalog.Sizes); got != 3 {
		t.Errorf("sizes = %d, want 3", got)
	}
	if got := len(catalog.Crusts); got != 2 {
		t.Errorf("crusts = %d, want 2", got)
	}
	if got := len(catalog.OpeningHours); got != 7 {
		t.Errorf("openingHours = %d, want 7", got)
	}
	if catalog.Restaurant.Timezone != "Asia/Kolkata" || catalog.Restaurant.Currency != "INR" {
		t.Errorf("restaurant timezone/currency = %q/%q, want Asia/Kolkata/INR", catalog.Restaurant.Timezone, catalog.Restaurant.Currency)
	}

	wantToppings := []string{"Chicken", "Jalapeño", "Cheese"}
	for i, want := range wantToppings {
		if catalog.Toppings[i].Name != want {
			t.Errorf("topping[%d].name = %q, want %q", i, catalog.Toppings[i].Name, want)
		}
	}

	prices := map[string]int64{
		"margherita": 29900, "pepperoni": 39900, "farmhouse": 34900, "veggie-supreme": 37900,
		"bbq-chicken": 44900, "chicken-tikka": 45900, "paneer-tikka": 42900, "four-cheese": 49900,
		"hawaiian": 39900, "mexican-fiesta": 41900, "sicilian": 36900, "marinara": 27900,
		"diavola": 45900, "pesto-chicken": 48900, "corn-cheese": 32900, "mushroom-delight": 35900,
		"pepsi": 6000, "lemonade": 8000, "iced-tea": 9000, "orange-juice": 10000,
		"chocolate-shake": 12000, "sparkling-water": 7000, "chocolate-sundae": 14900,
		"chocolate-lava-cake": 16900, "fruit-tart": 17900, "strawberry-cheesecake": 19900,
	}
	if len(prices) != len(catalog.Products) {
		t.Fatalf("expected price table has %d entries, catalog has %d products", len(prices), len(catalog.Products))
	}
	for _, p := range catalog.Products {
		want, ok := prices[p.Slug]
		if !ok {
			t.Errorf("unexpected product slug %q", p.Slug)
			continue
		}
		if p.BasePricePaise != want {
			t.Errorf("product %q basePricePaise = %d, want %d", p.Slug, p.BasePricePaise, want)
		}
	}

	var classic, special []string
	for _, c := range catalog.Categories {
		switch c.Slug {
		case "classic":
			classic = c.ProductSlugs
		case "special":
			special = c.ProductSlugs
		}
	}
	if len(classic) != 6 || len(special) != 6 {
		t.Errorf("curated memberships classic=%d special=%d, want 6/6", len(classic), len(special))
	}
}
