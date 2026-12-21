package pricing

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- deterministic fixture ---------------------------------------------------

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }
func int64Ptr(v int64) *int64 { return &v }

var (
	idMargherita  = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	idPepperoni   = uuid.MustParse("00000000-0000-4000-8000-000000000002")
	idSoldOut     = uuid.MustParse("00000000-0000-4000-8000-000000000003")
	idDeleted     = uuid.MustParse("00000000-0000-4000-8000-000000000004")
	idRestricted  = uuid.MustParse("00000000-0000-4000-8000-000000000005")
	idPepsi       = uuid.MustParse("00000000-0000-4000-8000-000000000006")
	idGarlicBread = uuid.MustParse("00000000-0000-4000-8000-000000000007")
	idSundae      = uuid.MustParse("00000000-0000-4000-8000-000000000008")
	idFreeSample  = uuid.MustParse("00000000-0000-4000-8000-000000000009")
	idAt49899     = uuid.MustParse("00000000-0000-4000-8000-000000000010")
	idAt49900     = uuid.MustParse("00000000-0000-4000-8000-000000000011")
	idAt49901     = uuid.MustParse("00000000-0000-4000-8000-000000000012")
	idCheeseTop   = uuid.MustParse("00000000-0000-4000-8000-000000000101")
	idChickenTop  = uuid.MustParse("00000000-0000-4000-8000-000000000102")
	idJalapenoTop = uuid.MustParse("00000000-0000-4000-8000-000000000103")
	idSoldOutTop  = uuid.MustParse("00000000-0000-4000-8000-000000000104")
)

func extraToppingID(i int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-%012d", 200+i))
}

func defaultTestConfig() RestaurantConfig {
	return RestaurantConfig{
		Currency:                   "INR",
		DeliveryFeePaise:           4900,
		FreeDeliveryThresholdPaise: int64Ptr(49900),
		MinOrderPaise:              0,
		EstimatedDeliveryMinutes:   45,
	}
}

func testProducts() []Product {
	return []Product{
		{ID: idMargherita, Slug: "margherita", Name: "Margherita Pizza", ImageURL: "/images/margherita.png", CategoryType: "pizza", BasePricePaise: 29900, IsAvailable: true},
		{ID: idPepperoni, Slug: "pepperoni", Name: "Pepperoni Pizza", ImageURL: "/images/pepperoni.png", CategoryType: "pizza", BasePricePaise: 39900, IsAvailable: true},
		{ID: idSoldOut, Slug: "soldout-pizza", Name: "Sold Out Pizza", ImageURL: "/images/soldout.png", CategoryType: "pizza", BasePricePaise: 29900, IsAvailable: false},
		{ID: idDeleted, Slug: "deleted-pizza", Name: "Deleted Pizza", ImageURL: "/images/deleted.png", CategoryType: "pizza", BasePricePaise: 29900, IsAvailable: true, Deleted: true},
		{ID: idRestricted, Slug: "restricted-pizza", Name: "Restricted Pizza", ImageURL: "/images/restricted.png", CategoryType: "pizza", BasePricePaise: 29900, IsAvailable: true},
		{ID: idPepsi, Slug: "pepsi", Name: "Pepsi", ImageURL: "/images/pepsi.png", CategoryType: "beverage", BasePricePaise: 6000, IsAvailable: true},
		{ID: idGarlicBread, Slug: "garlic-bread", Name: "Garlic Bread", ImageURL: "/images/garlic-bread.png", CategoryType: "side", BasePricePaise: 9900, IsAvailable: true},
		{ID: idSundae, Slug: "chocolate-sundae", Name: "Chocolate Sundae", ImageURL: "/images/sundae.png", CategoryType: "dessert", BasePricePaise: 14900, IsAvailable: true},
		{ID: idFreeSample, Slug: "free-sample", Name: "Free Sample", ImageURL: "/images/free.png", CategoryType: "beverage", BasePricePaise: 0, IsAvailable: true},
		{ID: idAt49899, Slug: "at-49899", Name: "At 49899", ImageURL: "/images/at49899.png", CategoryType: "beverage", BasePricePaise: 49899, IsAvailable: true},
		{ID: idAt49900, Slug: "at-49900", Name: "At 49900", ImageURL: "/images/at49900.png", CategoryType: "beverage", BasePricePaise: 49900, IsAvailable: true},
		{ID: idAt49901, Slug: "at-49901", Name: "At 49901", ImageURL: "/images/at49901.png", CategoryType: "beverage", BasePricePaise: 49901, IsAvailable: true},
	}
}

func testSizes() []Size {
	return []Size{
		{Slug: "small", Label: "Small", PriceDeltaPaise: 0, IsActive: true},
		{Slug: "medium", Label: "Medium", PriceDeltaPaise: 10000, IsActive: true},
		{Slug: "large", Label: "Large", PriceDeltaPaise: 20000, IsActive: true},
	}
}

func testCrusts() []Crust {
	return []Crust{
		{Slug: "thin", Label: "Thin", PriceDeltaPaise: 0, IsActive: true},
		{Slug: "thick", Label: "Thick", PriceDeltaPaise: 5000, IsActive: true},
	}
}

func testToppings() []Topping {
	toppings := []Topping{
		{ID: idCheeseTop, Slug: "cheese", Name: "Cheese", PricePaise: 5000, IsVeg: boolPtr(true), IsAvailable: true},
		{ID: idChickenTop, Slug: "chicken", Name: "Chicken", PricePaise: 5000, IsVeg: boolPtr(false), IsAvailable: true},
		{ID: idJalapenoTop, Slug: "jalapeno", Name: "Jalapeno", PricePaise: 5000, IsVeg: boolPtr(true), IsAvailable: true},
		{ID: idSoldOutTop, Slug: "soldout-topping", Name: "Sold Out Topping", PricePaise: 7000, IsVeg: boolPtr(true), IsAvailable: false},
	}
	for i := 1; i <= 12; i++ {
		toppings = append(toppings, Topping{
			ID:          extraToppingID(i),
			Slug:        fmt.Sprintf("extra-%d", i),
			Name:        fmt.Sprintf("Extra %d", i),
			PricePaise:  1000,
			IsVeg:       boolPtr(true),
			IsAvailable: true,
		})
	}
	return toppings
}

func testAllowed() map[uuid.UUID][]uuid.UUID {
	return map[uuid.UUID][]uuid.UUID{
		idRestricted: {idChickenTop, idCheeseTop},
	}
}

func newTestSnapshot() *Snapshot {
	return NewSnapshot(defaultTestConfig(), testProducts(), testSizes(), testCrusts(), testToppings(), testAllowed())
}

func newTestSnapshotWithConfig(mutate func(*RestaurantConfig)) *Snapshot {
	cfg := defaultTestConfig()
	mutate(&cfg)
	return NewSnapshot(cfg, testProducts(), testSizes(), testCrusts(), testToppings(), testAllowed())
}

func newTestSnapshotWith(mutate func(products *[]Product, sizes *[]Size, crusts *[]Crust, toppings *[]Topping)) *Snapshot {
	products := testProducts()
	sizes := testSizes()
	crusts := testCrusts()
	toppings := testToppings()
	mutate(&products, &sizes, &crusts, &toppings)
	return NewSnapshot(defaultTestConfig(), products, sizes, crusts, toppings, testAllowed())
}

// pizzaInput builds a pizza LineInput. Empty size/crust become nil (omitted).
func pizzaInput(productID, size, crust string, toppings []string, quantity int) LineInput {
	in := LineInput{ProductID: productID, ToppingIDs: toppings, Quantity: quantity}
	if size != "" {
		in.Size = strPtr(size)
	}
	if crust != "" {
		in.Crust = strPtr(crust)
	}
	return in
}

// simpleInput builds a non-pizza LineInput (size/crust omitted).
func simpleInput(productID string, quantity int) LineInput {
	return LineInput{ProductID: productID, Quantity: quantity}
}

func mustQuote(t *testing.T, snap *Snapshot, items ...LineInput) Quote {
	t.Helper()
	quote, err := snap.Quote(items)
	if err != nil {
		t.Fatalf("Quote(%d items) returned error: %v", len(items), err)
	}
	return quote
}

func wantValidationError(t *testing.T, err error, want []response.Detail) *ValidationError {
	t.Helper()
	verr, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("error = %v (%T), want *ValidationError", err, err)
	}
	if !slices.Equal(verr.Details, want) {
		t.Errorf("details = %+v, want %+v", verr.Details, want)
	}
	return verr
}

// --- small helpers -----------------------------------------------------------

func TestUnavailableCodeMessage(t *testing.T) {
	cases := map[UnavailableCode]string{
		UnavailableProduct:                "This product is currently unavailable.",
		UnavailableTopping:                "One or more selected toppings are currently unavailable.",
		UnavailableOption:                 "One or more selected options are currently unavailable.",
		UnavailableCode("SOMETHING_ELSE"): "This item is currently unavailable.",
	}
	for code, want := range cases {
		if got := code.Message(); got != want {
			t.Errorf("%q.Message() = %q, want %q", code, got, want)
		}
	}
}

func TestValidationErrorError(t *testing.T) {
	var nilErr *ValidationError
	if got := nilErr.Error(); got != "pricing: validation failed" {
		t.Errorf("nil ValidationError.Error() = %q", got)
	}
	empty := &ValidationError{}
	if got := empty.Error(); got != "pricing: validation failed" {
		t.Errorf("empty ValidationError.Error() = %q", got)
	}
	verr := &ValidationError{Details: []response.Detail{{Field: "items[0].size", Issue: "is required for pizzas"}}}
	if got := verr.Error(); got != "pricing: validation failed with 1 issue(s)" {
		t.Errorf("ValidationError.Error() = %q", got)
	}
}

func TestAsValidationError(t *testing.T) {
	if _, ok := AsValidationError(fmt.Errorf("other")); ok {
		t.Errorf("AsValidationError(other) = true, want false")
	}
	verr := &ValidationError{Details: []response.Detail{{Field: "quantity", Issue: "bad"}}}
	got, ok := AsValidationError(fmt.Errorf("wrapped: %w", verr))
	if !ok || got != verr {
		t.Errorf("AsValidationError(wrapped) = (%v, %v), want original error", got, ok)
	}
}

func TestProductPurchasable(t *testing.T) {
	if !(Product{IsAvailable: true}).Purchasable() {
		t.Errorf("available, not deleted product should be purchasable")
	}
	if (Product{IsAvailable: false}).Purchasable() {
		t.Errorf("unavailable product should not be purchasable")
	}
	if (Product{IsAvailable: true, Deleted: true}).Purchasable() {
		t.Errorf("soft-deleted product should not be purchasable")
	}
	if (Product{}).Purchasable() {
		t.Errorf("zero-value product should not be purchasable")
	}
}

// --- snapshot resolution -----------------------------------------------------

func TestSnapshotResolution(t *testing.T) {
	snap := newTestSnapshot()

	// Product by slug and by UUID (case-insensitive, whitespace tolerated).
	if p, ok := snap.ResolveProduct("margherita"); !ok || p.ID != idMargherita {
		t.Errorf("ResolveProduct(slug) = (%v, %v)", p, ok)
	}
	if p, ok := snap.ResolveProduct("  MARGHERITA  "); ok {
		t.Errorf("ResolveProduct(slug) must be case-sensitive, got %v", p)
	}
	if p, ok := snap.ResolveProduct(" 00000000-0000-4000-8000-000000000001 "); !ok || p.Slug != "margherita" {
		t.Errorf("ResolveProduct(uuid) = (%v, %v)", p, ok)
	}
	upper := "00000000-0000-4000-8000-00000000000A"
	// Unknown uppercase UUID with valid syntax.
	if _, ok := snap.ResolveProduct(upper); ok {
		t.Errorf("ResolveProduct(unknown uuid) = true, want false")
	}
	if p, ok := snap.ResolveProduct("00000000-0000-4000-8000-00000000000a"); ok {
		t.Errorf("ResolveProduct(unknown uuid) = %v, want false", p)
	}
	if _, ok := snap.ResolveProduct("does-not-exist"); ok {
		t.Errorf("ResolveProduct(unknown slug) = true, want false")
	}
	if _, ok := snap.ResolveProduct("   "); ok {
		t.Errorf("ResolveProduct(blank) = true, want false")
	}
	// Soft-deleted and unavailable products must resolve so callers can tell them
	// apart from unknown references.
	if p, ok := snap.ResolveProduct("soldout-pizza"); !ok || p.Purchasable() {
		t.Errorf("ResolveProduct(soldout-pizza) = (%v, %v), want resolved but not purchasable", p, ok)
	}
	if p, ok := snap.ResolveProduct("deleted-pizza"); !ok || !p.Deleted || p.Purchasable() {
		t.Errorf("ResolveProduct(deleted-pizza) = (%v, %v), want resolved deleted", p, ok)
	}
	// Uppercase UUID reference resolves (uuid.Parse is case-insensitive).
	if p, ok := snap.ResolveProduct("00000000-0000-4000-8000-000000000001"); !ok || p.ID != idMargherita {
		t.Errorf("ResolveProduct(uuid) = (%v, %v)", p, ok)
	}
	if p, ok := snap.ResolveProduct(uuidMustUpper(idMargherita)); !ok || p.ID != idMargherita {
		t.Errorf("ResolveProduct(upper uuid) = (%v, %v)", p, ok)
	}

	// Topping by slug and by UUID.
	if top, ok := snap.ResolveTopping("cheese"); !ok || top.ID != idCheeseTop {
		t.Errorf("ResolveTopping(slug) = (%v, %v)", top, ok)
	}
	if top, ok := snap.ResolveTopping(uuidMustUpper(idChickenTop)); !ok || top.Slug != "chicken" {
		t.Errorf("ResolveTopping(upper uuid) = (%v, %v)", top, ok)
	}
	if _, ok := snap.ResolveTopping("00000000-0000-4000-8000-0000000000ff"); ok {
		t.Errorf("ResolveTopping(unknown uuid) = true, want false")
	}
	if _, ok := snap.ResolveTopping("nope"); ok {
		t.Errorf("ResolveTopping(unknown slug) = true, want false")
	}
	if _, ok := snap.ResolveTopping(""); ok {
		t.Errorf("ResolveTopping(blank) = true, want false")
	}
	// Unavailable toppings resolve.
	if top, ok := snap.ResolveTopping("soldout-topping"); !ok || top.IsAvailable {
		t.Errorf("ResolveTopping(soldout-topping) = (%v, %v), want resolved unavailable", top, ok)
	}

	// Sizes / crusts by slug.
	if size, ok := snap.ResolveSize("medium"); !ok || size.PriceDeltaPaise != 10000 {
		t.Errorf("ResolveSize(medium) = (%v, %v)", size, ok)
	}
	if _, ok := snap.ResolveSize("jumbo"); ok {
		t.Errorf("ResolveSize(jumbo) = true, want false")
	}
	if crust, ok := snap.ResolveCrust(" thick "); !ok || crust.PriceDeltaPaise != 5000 {
		t.Errorf("ResolveCrust(thick) = (%v, %v)", crust, ok)
	}
	if _, ok := snap.ResolveCrust("stuffed"); ok {
		t.Errorf("ResolveCrust(stuffed) = true, want false")
	}
}

func uuidMustUpper(id uuid.UUID) string {
	s := id.String()
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'f' {
			c -= 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}

func TestSnapshotInactiveOptionsResolve(t *testing.T) {
	snap := newTestSnapshotWith(func(_ *[]Product, sizes *[]Size, crusts *[]Crust, _ *[]Topping) {
		for i := range *sizes {
			if (*sizes)[i].Slug == "large" {
				(*sizes)[i].IsActive = false
			}
		}
		for i := range *crusts {
			if (*crusts)[i].Slug == "thick" {
				(*crusts)[i].IsActive = false
			}
		}
	})
	if size, ok := snap.ResolveSize("large"); !ok || size.IsActive {
		t.Errorf("ResolveSize(large) = (%v, %v), want resolved inactive", size, ok)
	}
	if crust, ok := snap.ResolveCrust("thick"); !ok || crust.IsActive {
		t.Errorf("ResolveCrust(thick) = (%v, %v), want resolved inactive", crust, ok)
	}
}

func TestSnapshotAllowedTopping(t *testing.T) {
	snap := newTestSnapshot()

	if !snap.AllowedTopping(idMargherita, idJalapenoTop) {
		t.Errorf("unrestricted product should allow every topping")
	}
	if !snap.AllowedTopping(idRestricted, idChickenTop) || !snap.AllowedTopping(idRestricted, idCheeseTop) {
		t.Errorf("restricted product should allow listed toppings")
	}
	if snap.AllowedTopping(idRestricted, idJalapenoTop) {
		t.Errorf("restricted product should reject non-listed topping")
	}

	// Empty allow-list entries mean "all toppings allowed" (D82).
	emptySnap := NewSnapshot(defaultTestConfig(), testProducts(), testSizes(), testCrusts(), testToppings(), map[uuid.UUID][]uuid.UUID{
		idMargherita: {},
	})
	if !emptySnap.AllowedTopping(idMargherita, idJalapenoTop) {
		t.Errorf("empty allow-list must not restrict toppings")
	}
}

func TestSnapshotConfigAndNilSafety(t *testing.T) {
	snap := newTestSnapshot()
	cfg := snap.Config()
	if cfg.Currency != "INR" || cfg.DeliveryFeePaise != 4900 || cfg.MinOrderPaise != 0 || cfg.EstimatedDeliveryMinutes != 45 {
		t.Errorf("Config() = %+v", cfg)
	}
	if cfg.FreeDeliveryThresholdPaise == nil || *cfg.FreeDeliveryThresholdPaise != 49900 {
		t.Errorf("Config().FreeDeliveryThresholdPaise = %v", cfg.FreeDeliveryThresholdPaise)
	}

	var nilSnap *Snapshot
	if got := nilSnap.Config(); got != (RestaurantConfig{}) {
		t.Errorf("nil Config() = %+v", got)
	}
	if _, ok := nilSnap.ResolveProduct("margherita"); ok {
		t.Errorf("nil ResolveProduct = true")
	}
	if _, ok := nilSnap.ResolveTopping("cheese"); ok {
		t.Errorf("nil ResolveTopping = true")
	}
	if _, ok := nilSnap.ResolveSize("small"); ok {
		t.Errorf("nil ResolveSize = true")
	}
	if _, ok := nilSnap.ResolveCrust("thin"); ok {
		t.Errorf("nil ResolveCrust = true")
	}
	if nilSnap.AllowedTopping(idMargherita, idCheeseTop) {
		t.Errorf("nil AllowedTopping = true")
	}
	if _, err := nilSnap.EvaluateLine("", simpleInput("pepsi", 1)); err == nil {
		t.Errorf("nil EvaluateLine returned nil error")
	}
	// nil snapshot quotes cannot resolve products: each item reports productId.
	_, err := nilSnap.Quote([]LineInput{simpleInput("pepsi", 1)})
	_ = wantValidationError(t, err, []response.Detail{{Field: "items[0].productId", Issue: "must be an existing product"}})
}

func TestNewSnapshotIgnoresDuplicateRows(t *testing.T) {
	products := append(testProducts(), Product{ID: uuid.New(), Slug: "margherita", Name: "Duplicate", CategoryType: "pizza", BasePricePaise: 1, IsAvailable: true})
	sizes := append(testSizes(), Size{Slug: "small", Label: "Dup", PriceDeltaPaise: 999, IsActive: true})
	crusts := append(testCrusts(), Crust{Slug: "thin", Label: "Dup", PriceDeltaPaise: 999, IsActive: true})
	toppings := append(testToppings(), Topping{ID: uuid.New(), Slug: "cheese", Name: "Dup", PricePaise: 1, IsAvailable: true})
	snap := NewSnapshot(defaultTestConfig(), products, sizes, crusts, toppings, nil)
	if p, ok := snap.ResolveProduct("margherita"); !ok || p.BasePricePaise != 29900 {
		t.Errorf("duplicate slug should keep first product, got %+v", p)
	}
	if s, ok := snap.ResolveSize("small"); !ok || s.PriceDeltaPaise != 0 {
		t.Errorf("duplicate size slug should keep first size, got %+v", s)
	}
	if c, ok := snap.ResolveCrust("thin"); !ok || c.PriceDeltaPaise != 0 {
		t.Errorf("duplicate crust slug should keep first crust, got %+v", c)
	}
	if tp, ok := snap.ResolveTopping("cheese"); !ok || tp.ID != idCheeseTop {
		t.Errorf("duplicate topping slug should keep first topping, got %+v", tp)
	}
}

// --- line pricing ------------------------------------------------------------

func TestQuotePricing(t *testing.T) {
	snap := newTestSnapshot()

	cases := []struct {
		name           string
		items          []LineInput
		wantUnits      []int64
		wantLineTotals []int64
		wantSubtotal   int64
		wantDelivery   int64
		wantTotal      int64
		wantToFree     int64
	}{
		{
			name:           "single pizza small thin",
			items:          []LineInput{pizzaInput("margherita", "small", "thin", nil, 1)},
			wantUnits:      []int64{29900},
			wantLineTotals: []int64{29900},
			wantSubtotal:   29900,
			wantDelivery:   4900,
			wantTotal:      34800,
			wantToFree:     20000,
		},
		{
			name:           "pizza medium thin with cheese",
			items:          []LineInput{pizzaInput("margherita", "medium", "thin", []string{"cheese"}, 1)},
			wantUnits:      []int64{44900},
			wantLineTotals: []int64{44900},
			wantSubtotal:   44900,
			wantDelivery:   4900,
			wantTotal:      49800,
			wantToFree:     5000,
		},
		{
			name:           "pizza large thick with all three toppings",
			items:          []LineInput{pizzaInput("margherita", "large", "thick", []string{"cheese", "chicken", "jalapeno"}, 1)},
			wantUnits:      []int64{69900},
			wantLineTotals: []int64{69900},
			wantSubtotal:   69900,
			wantDelivery:   0,
			wantTotal:      69900,
			wantToFree:     0,
		},
		{
			name: "pizza and beverage multi-line above threshold",
			items: []LineInput{
				pizzaInput("margherita", "medium", "thin", []string{"cheese"}, 1),
				simpleInput("pepsi", 2),
			},
			wantUnits:      []int64{44900, 6000},
			wantLineTotals: []int64{44900, 12000},
			wantSubtotal:   56900,
			wantDelivery:   0,
			wantTotal:      56900,
			wantToFree:     0,
		},
		{
			name:           "beverage only below threshold",
			items:          []LineInput{simpleInput("pepsi", 2)},
			wantUnits:      []int64{6000},
			wantLineTotals: []int64{12000},
			wantSubtotal:   12000,
			wantDelivery:   4900,
			wantTotal:      16900,
			wantToFree:     37900,
		},
		{
			name:           "one paise below threshold",
			items:          []LineInput{simpleInput("at-49899", 1)},
			wantUnits:      []int64{49899},
			wantLineTotals: []int64{49899},
			wantSubtotal:   49899,
			wantDelivery:   4900,
			wantTotal:      54799,
			wantToFree:     1,
		},
		{
			name:           "exactly at threshold",
			items:          []LineInput{simpleInput("at-49900", 1)},
			wantUnits:      []int64{49900},
			wantLineTotals: []int64{49900},
			wantSubtotal:   49900,
			wantDelivery:   0,
			wantTotal:      49900,
			wantToFree:     0,
		},
		{
			name:           "one paise above threshold",
			items:          []LineInput{simpleInput("at-49901", 1)},
			wantUnits:      []int64{49901},
			wantLineTotals: []int64{49901},
			wantSubtotal:   49901,
			wantDelivery:   0,
			wantTotal:      49901,
			wantToFree:     0,
		},
		{
			name:           "zero subtotal waives delivery",
			items:          []LineInput{simpleInput("free-sample", 1)},
			wantUnits:      []int64{0},
			wantLineTotals: []int64{0},
			wantSubtotal:   0,
			wantDelivery:   0,
			wantTotal:      0,
			wantToFree:     49900,
		},
		{
			name:           "pizza quantity multiplies line total",
			items:          []LineInput{pizzaInput("margherita", "small", "thin", nil, 2)},
			wantUnits:      []int64{29900},
			wantLineTotals: []int64{59800},
			wantSubtotal:   59800,
			wantDelivery:   0,
			wantTotal:      59800,
			wantToFree:     0,
		},
		{
			name:           "max quantity 20",
			items:          []LineInput{simpleInput("pepsi", 20)},
			wantUnits:      []int64{6000},
			wantLineTotals: []int64{120000},
			wantSubtotal:   120000,
			wantDelivery:   0,
			wantTotal:      120000,
			wantToFree:     0,
		},
		{
			name:           "side sells at base price",
			items:          []LineInput{simpleInput("garlic-bread", 1)},
			wantUnits:      []int64{9900},
			wantLineTotals: []int64{9900},
			wantSubtotal:   9900,
			wantDelivery:   4900,
			wantTotal:      14800,
			wantToFree:     40000,
		},
		{
			name:           "dessert sells at base price",
			items:          []LineInput{simpleInput("chocolate-sundae", 1)},
			wantUnits:      []int64{14900},
			wantLineTotals: []int64{14900},
			wantSubtotal:   14900,
			wantDelivery:   4900,
			wantTotal:      19800,
			wantToFree:     35000,
		},
		{
			name:           "uppercase product uuid and topping slug",
			items:          []LineInput{pizzaInput(uuidMustUpper(idMargherita), "medium", "thick", []string{"cheese"}, 1)},
			wantUnits:      []int64{49900},
			wantLineTotals: []int64{49900},
			wantSubtotal:   49900,
			wantDelivery:   0,
			wantTotal:      49900,
			wantToFree:     0,
		},
		{
			name:           "zero items yields zero totals",
			items:          nil,
			wantUnits:      nil,
			wantLineTotals: nil,
			wantSubtotal:   0,
			wantDelivery:   0,
			wantTotal:      0,
			wantToFree:     49900,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quote := mustQuote(t, snap, tc.items...)
			if len(quote.Lines) != len(tc.wantUnits) {
				t.Fatalf("lines = %d, want %d", len(quote.Lines), len(tc.wantUnits))
			}
			for i, line := range quote.Lines {
				if line.UnitPricePaise != tc.wantUnits[i] {
					t.Errorf("lines[%d].UnitPricePaise = %d, want %d", i, line.UnitPricePaise, tc.wantUnits[i])
				}
				if line.LineTotalPaise != tc.wantLineTotals[i] {
					t.Errorf("lines[%d].LineTotalPaise = %d, want %d", i, line.LineTotalPaise, tc.wantLineTotals[i])
				}
				if !line.IsAvailable || line.UnavailableReason != nil {
					t.Errorf("lines[%d] availability = (%t, %v), want available", i, line.IsAvailable, line.UnavailableReason)
				}
			}
			if quote.SubtotalPaise != tc.wantSubtotal {
				t.Errorf("SubtotalPaise = %d, want %d", quote.SubtotalPaise, tc.wantSubtotal)
			}
			if quote.DeliveryFeePaise != tc.wantDelivery {
				t.Errorf("DeliveryFeePaise = %d, want %d", quote.DeliveryFeePaise, tc.wantDelivery)
			}
			if quote.DiscountPaise != 0 || quote.TaxPaise != 0 {
				t.Errorf("discount/tax = %d/%d, want 0/0", quote.DiscountPaise, quote.TaxPaise)
			}
			if quote.TotalPaise != tc.wantTotal {
				t.Errorf("TotalPaise = %d, want %d", quote.TotalPaise, tc.wantTotal)
			}
			if quote.AmountToFreeDeliveryPaise != tc.wantToFree {
				t.Errorf("AmountToFreeDeliveryPaise = %d, want %d", quote.AmountToFreeDeliveryPaise, tc.wantToFree)
			}
			if quote.FreeDeliveryThresholdPaise == nil || *quote.FreeDeliveryThresholdPaise != 49900 {
				t.Errorf("FreeDeliveryThresholdPaise = %v, want 49900", quote.FreeDeliveryThresholdPaise)
			}
			if quote.MinOrderPaise != 0 || quote.AmountToMinOrderPaise != 0 {
				t.Errorf("min order = %d/%d, want 0/0", quote.MinOrderPaise, quote.AmountToMinOrderPaise)
			}
			if quote.Currency != "INR" {
				t.Errorf("Currency = %q, want INR", quote.Currency)
			}
			if quote.EstimatedDeliveryMinutes != 45 {
				t.Errorf("EstimatedDeliveryMinutes = %d, want 45", quote.EstimatedDeliveryMinutes)
			}
		})
	}
}

func TestQuoteLineShape(t *testing.T) {
	snap := newTestSnapshot()
	quote := mustQuote(t, snap,
		pizzaInput("margherita", "medium", "thin", []string{"cheese"}, 1),
		simpleInput("pepsi", 2),
	)

	pizza := quote.Lines[0]
	if pizza.ProductID != idMargherita.String() || pizza.ProductSlug != "margherita" || pizza.Name != "Margherita Pizza" ||
		pizza.ImageURL != "/images/margherita.png" || pizza.CategoryType != "pizza" {
		t.Errorf("pizza identity fields = %+v", pizza)
	}
	if pizza.Size == nil || *pizza.Size != "medium" {
		t.Errorf("pizza.Size = %v, want medium", pizza.Size)
	}
	if pizza.Crust == nil || *pizza.Crust != "thin" {
		t.Errorf("pizza.Crust = %v, want thin", pizza.Crust)
	}
	if len(pizza.Toppings) != 1 {
		t.Fatalf("pizza.Toppings = %d, want 1", len(pizza.Toppings))
	}
	top := pizza.Toppings[0]
	if top.ID == nil || *top.ID != idCheeseTop.String() || top.Slug == nil || *top.Slug != "cheese" ||
		top.Name != "Cheese" || top.PricePaise != 5000 || top.IsVeg == nil || !*top.IsVeg {
		t.Errorf("topping snapshot = %+v", top)
	}
	if pizza.Quantity != 1 || pizza.UnitPricePaise != 44900 || pizza.LineTotalPaise != 44900 {
		t.Errorf("pizza price fields = %+v", pizza)
	}
	if !pizza.IsAvailable || pizza.UnavailableReason != nil {
		t.Errorf("pizza availability = (%t, %v)", pizza.IsAvailable, pizza.UnavailableReason)
	}

	drink := quote.Lines[1]
	if drink.Size != nil || drink.Crust != nil {
		t.Errorf("beverage size/crust = (%v, %v), want nil/nil", drink.Size, drink.Crust)
	}
	if drink.Toppings == nil || len(drink.Toppings) != 0 {
		t.Errorf("beverage toppings = %#v, want non-nil empty slice", drink.Toppings)
	}
	if drink.Quantity != 2 || drink.UnitPricePaise != 6000 || drink.LineTotalPaise != 12000 {
		t.Errorf("beverage price fields = %+v", drink)
	}
	if drink.CategoryType != "beverage" || drink.ProductSlug != "pepsi" || drink.Name != "Pepsi" {
		t.Errorf("beverage identity fields = %+v", drink)
	}
}

func TestQuoteDeliversToppingsInFirstOccurrenceOrder(t *testing.T) {
	snap := newTestSnapshot()
	quote := mustQuote(t, snap,
		pizzaInput("margherita", "small", "thin", []string{uuidMustUpper(idChickenTop), "cheese", "chicken", uuidMustUpper(idCheeseTop), "jalapeno"}, 1),
	)
	line := quote.Lines[0]
	if len(line.Toppings) != 3 {
		t.Fatalf("toppings = %d, want 3 deduplicated", len(line.Toppings))
	}
	wantSlugs := []string{"chicken", "cheese", "jalapeno"}
	for i, slug := range wantSlugs {
		if line.Toppings[i].Slug == nil || *line.Toppings[i].Slug != slug {
			t.Errorf("toppings[%d] = %v, want %q", i, line.Toppings[i].Slug, slug)
		}
	}
	if line.UnitPricePaise != 29900+15000 {
		t.Errorf("unitPrice = %d, want 44900 (toppings counted once)", line.UnitPricePaise)
	}
}

func TestQuoteNilToppingIsVeg(t *testing.T) {
	snap := newTestSnapshotWith(func(_ *[]Product, _ *[]Size, _ *[]Crust, toppings *[]Topping) {
		for i := range *toppings {
			if (*toppings)[i].Slug == "cheese" {
				(*toppings)[i].IsVeg = nil
			}
		}
	})
	quote := mustQuote(t, snap, pizzaInput("margherita", "small", "thin", []string{"cheese"}, 1))
	if len(quote.Lines) != 1 || len(quote.Lines[0].Toppings) != 1 {
		t.Fatalf("unexpected lines: %+v", quote.Lines)
	}
	if quote.Lines[0].Toppings[0].IsVeg != nil {
		t.Errorf("IsVeg = %v, want nil", *quote.Lines[0].Toppings[0].IsVeg)
	}
}

// --- threshold / delivery / min order config variants ------------------------

func TestQuoteThresholdNil(t *testing.T) {
	snap := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.FreeDeliveryThresholdPaise = nil
	})
	quote := mustQuote(t, snap, simpleInput("pepsi", 1))
	if quote.SubtotalPaise != 6000 || quote.DeliveryFeePaise != 4900 || quote.TotalPaise != 10900 {
		t.Errorf("totals = %d/%d/%d, want 6000/4900/10900", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
	}
	if quote.FreeDeliveryThresholdPaise != nil {
		t.Errorf("FreeDeliveryThresholdPaise = %v, want nil", *quote.FreeDeliveryThresholdPaise)
	}
	if quote.AmountToFreeDeliveryPaise != 0 {
		t.Errorf("AmountToFreeDeliveryPaise = %d, want 0", quote.AmountToFreeDeliveryPaise)
	}

	// With no threshold even a huge subtotal pays the delivery fee.
	big := mustQuote(t, snap, simpleInput("at-49901", 20))
	if big.SubtotalPaise != 998020 || big.DeliveryFeePaise != 4900 || big.TotalPaise != 1002920 {
		t.Errorf("big totals = %d/%d/%d", big.SubtotalPaise, big.DeliveryFeePaise, big.TotalPaise)
	}
	if big.AmountToFreeDeliveryPaise != 0 {
		t.Errorf("big AmountToFreeDeliveryPaise = %d, want 0", big.AmountToFreeDeliveryPaise)
	}
}

func TestQuoteCustomDeliveryFeeAndZeroThreshold(t *testing.T) {
	snap := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.DeliveryFeePaise = 7500
		cfg.FreeDeliveryThresholdPaise = int64Ptr(20000)
	})
	below := mustQuote(t, snap, simpleInput("pepsi", 1))
	if below.DeliveryFeePaise != 7500 || below.TotalPaise != 13500 || below.AmountToFreeDeliveryPaise != 14000 {
		t.Errorf("below threshold = %+v", below)
	}
	at := mustQuote(t, snap, simpleInput("at-49900", 1))
	if at.DeliveryFeePaise != 0 || at.TotalPaise != 49900 || at.AmountToFreeDeliveryPaise != 0 {
		t.Errorf("above threshold = %+v", at)
	}

	zeroThreshold := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.DeliveryFeePaise = 7500
		cfg.FreeDeliveryThresholdPaise = int64Ptr(0)
	})
	quote := mustQuote(t, zeroThreshold, simpleInput("pepsi", 1))
	if quote.DeliveryFeePaise != 0 || quote.TotalPaise != 6000 || quote.AmountToFreeDeliveryPaise != 0 {
		t.Errorf("zero threshold = %+v", quote)
	}
}

func TestQuoteMinOrderShortfall(t *testing.T) {
	snap := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.MinOrderPaise = 49900
	})

	cases := []struct {
		name         string
		items        []LineInput
		wantSubtotal int64
		wantShort    int64
	}{
		{"below minimum", []LineInput{simpleInput("at-49899", 1)}, 49899, 1},
		{"exactly at minimum", []LineInput{simpleInput("at-49900", 1)}, 49900, 0},
		{"above minimum", []LineInput{simpleInput("at-49901", 1)}, 49901, 0},
		{"far below minimum", []LineInput{simpleInput("pepsi", 1)}, 6000, 43900},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quote := mustQuote(t, snap, tc.items...)
			if quote.SubtotalPaise != tc.wantSubtotal {
				t.Errorf("SubtotalPaise = %d, want %d", quote.SubtotalPaise, tc.wantSubtotal)
			}
			if quote.MinOrderPaise != 49900 {
				t.Errorf("MinOrderPaise = %d, want 49900", quote.MinOrderPaise)
			}
			if quote.AmountToMinOrderPaise != tc.wantShort {
				t.Errorf("AmountToMinOrderPaise = %d, want %d", quote.AmountToMinOrderPaise, tc.wantShort)
			}
		})
	}
}

func TestQuoteZeroDeliveryFeeConfig(t *testing.T) {
	snap := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.DeliveryFeePaise = 0
	})
	quote := mustQuote(t, snap, simpleInput("pepsi", 1))
	if quote.DeliveryFeePaise != 0 || quote.TotalPaise != 6000 {
		t.Errorf("totals = %d/%d, want 0/6000", quote.DeliveryFeePaise, quote.TotalPaise)
	}
}

func TestQuoteThresholdPointerIsCopied(t *testing.T) {
	snap := newTestSnapshot()
	quote := mustQuote(t, snap, simpleInput("pepsi", 1))
	if quote.FreeDeliveryThresholdPaise == nil {
		t.Fatalf("threshold is nil")
	}
	*quote.FreeDeliveryThresholdPaise = 1
	if got := *snap.Config().FreeDeliveryThresholdPaise; got != 49900 {
		t.Errorf("mutating quote threshold changed snapshot config: %d", got)
	}
}

// --- validation --------------------------------------------------------------

func TestQuoteValidation(t *testing.T) {
	snap := newTestSnapshot()
	unknownID := uuid.MustParse("00000000-0000-4000-8000-0000000000ff")

	cases := []struct {
		name  string
		items []LineInput
		want  []response.Detail
	}{
		{
			name:  "missing productId",
			items: []LineInput{{Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].productId", Issue: "is required"}},
		},
		{
			name:  "blank productId",
			items: []LineInput{{ProductID: "   ", Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].productId", Issue: "is required"}},
		},
		{
			name:  "unknown product slug",
			items: []LineInput{simpleInput("unknown-product", 1)},
			want:  []response.Detail{{Field: "items[0].productId", Issue: "must be an existing product"}},
		},
		{
			name:  "unknown product uuid",
			items: []LineInput{simpleInput(uuidMustUpper(unknownID), 1)},
			want:  []response.Detail{{Field: "items[0].productId", Issue: "must be an existing product"}},
		},
		{
			name:  "pizza missing size",
			items: []LineInput{pizzaInput("margherita", "", "thin", nil, 1)},
			want:  []response.Detail{{Field: "items[0].size", Issue: "is required for pizzas"}},
		},
		{
			name:  "pizza blank size",
			items: []LineInput{{ProductID: "margherita", Size: strPtr("  "), Crust: strPtr("thin"), Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].size", Issue: "is required for pizzas"}},
		},
		{
			name:  "pizza missing crust",
			items: []LineInput{pizzaInput("margherita", "small", "", nil, 1)},
			want:  []response.Detail{{Field: "items[0].crust", Issue: "is required for pizzas"}},
		},
		{
			name:  "pizza missing size and crust",
			items: []LineInput{{ProductID: "margherita", Quantity: 1}},
			want: []response.Detail{
				{Field: "items[0].size", Issue: "is required for pizzas"},
				{Field: "items[0].crust", Issue: "is required for pizzas"},
			},
		},
		{
			name:  "unknown size",
			items: []LineInput{pizzaInput("margherita", "jumbo", "thin", nil, 1)},
			want:  []response.Detail{{Field: "items[0].size", Issue: "must be an existing size"}},
		},
		{
			name:  "unknown crust",
			items: []LineInput{pizzaInput("margherita", "small", "stuffed", nil, 1)},
			want:  []response.Detail{{Field: "items[0].crust", Issue: "must be an existing crust"}},
		},
		{
			name:  "beverage forbids size",
			items: []LineInput{{ProductID: "pepsi", Size: strPtr("small"), Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].size", Issue: "must be omitted for non-pizza items"}},
		},
		{
			name:  "beverage forbids crust",
			items: []LineInput{{ProductID: "pepsi", Crust: strPtr("thin"), Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].crust", Issue: "must be omitted for non-pizza items"}},
		},
		{
			name:  "dessert forbids empty-string size",
			items: []LineInput{{ProductID: "chocolate-sundae", Size: strPtr(""), Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].size", Issue: "must be omitted for non-pizza items"}},
		},
		{
			name:  "beverage forbids toppings",
			items: []LineInput{{ProductID: "pepsi", ToppingIDs: []string{"cheese"}, Quantity: 1}},
			want:  []response.Detail{{Field: "items[0].toppingIds", Issue: "toppings are only allowed on pizzas"}},
		},
		{
			name:  "beverage forbids size crust and toppings",
			items: []LineInput{{ProductID: "pepsi", Size: strPtr("small"), Crust: strPtr("thin"), ToppingIDs: []string{"cheese"}, Quantity: 1}},
			want: []response.Detail{
				{Field: "items[0].size", Issue: "must be omitted for non-pizza items"},
				{Field: "items[0].crust", Issue: "must be omitted for non-pizza items"},
				{Field: "items[0].toppingIds", Issue: "toppings are only allowed on pizzas"},
			},
		},
		{
			name:  "unknown topping slug",
			items: []LineInput{pizzaInput("margherita", "small", "thin", []string{"cheese", "paneer"}, 1)},
			want:  []response.Detail{{Field: "items[0].toppingIds[1]", Issue: "must be an existing topping"}},
		},
		{
			name:  "unknown topping uuid",
			items: []LineInput{pizzaInput("margherita", "small", "thin", []string{uuidMustUpper(unknownID)}, 1)},
			want:  []response.Detail{{Field: "items[0].toppingIds[0]", Issue: "must be an existing topping"}},
		},
		{
			name:  "blank topping reference",
			items: []LineInput{pizzaInput("margherita", "small", "thin", []string{"  "}, 1)},
			want:  []response.Detail{{Field: "items[0].toppingIds[0]", Issue: "must be an existing topping"}},
		},
		{
			name:  "topping not in allow-list",
			items: []LineInput{pizzaInput("restricted-pizza", "small", "thin", []string{"chicken", "jalapeno"}, 1)},
			want:  []response.Detail{{Field: "items[0].toppingIds[1]", Issue: "topping is not available for this product"}},
		},
		{
			name:  "quantity zero",
			items: []LineInput{pizzaInput("margherita", "small", "thin", nil, 0)},
			want:  []response.Detail{{Field: "items[0].quantity", Issue: "must be between 1 and 20"}},
		},
		{
			name:  "quantity negative",
			items: []LineInput{pizzaInput("margherita", "small", "thin", nil, -3)},
			want:  []response.Detail{{Field: "items[0].quantity", Issue: "must be between 1 and 20"}},
		},
		{
			name:  "quantity twenty one",
			items: []LineInput{pizzaInput("margherita", "small", "thin", nil, 21)},
			want:  []response.Detail{{Field: "items[0].quantity", Issue: "must be between 1 and 20"}},
		},
		{
			name: "multiple problems on one line in deterministic order",
			items: []LineInput{{
				ProductID: "beverage-unknown",
				Quantity:  0,
			}},
			want: []response.Detail{
				{Field: "items[0].productId", Issue: "must be an existing product"},
				{Field: "items[0].quantity", Issue: "must be between 1 and 20"},
			},
		},
		{
			name: "pizza with unknown size crust topping and quantity",
			items: []LineInput{{
				ProductID:  "margherita",
				Size:       strPtr("jumbo"),
				Crust:      strPtr("stuffed"),
				ToppingIDs: []string{"nope"},
				Quantity:   21,
			}},
			want: []response.Detail{
				{Field: "items[0].size", Issue: "must be an existing size"},
				{Field: "items[0].crust", Issue: "must be an existing crust"},
				{Field: "items[0].toppingIds[0]", Issue: "must be an existing topping"},
				{Field: "items[0].quantity", Issue: "must be between 1 and 20"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quote, err := snap.Quote(tc.items)
			if err == nil {
				t.Fatalf("Quote returned nil error, quote=%+v", quote)
			}
			if quote.Lines != nil || quote.SubtotalPaise != 0 || quote.TotalPaise != 0 {
				t.Errorf("failed quote must be zero value, got %+v", quote)
			}
			verr := wantValidationError(t, err, tc.want)
			if len(verr.Details) != len(tc.want) {
				t.Errorf("detail count = %d, want %d", len(verr.Details), len(tc.want))
			}
		})
	}
}

func TestQuoteValidationAggregatesAcrossItems(t *testing.T) {
	snap := newTestSnapshot()
	_, err := snap.Quote([]LineInput{
		{ProductID: "unknown", Quantity: 0},
		pizzaInput("margherita", "small", "thin", nil, 1),
		{ProductID: "pepsi", Size: strPtr("small"), Quantity: 21},
	})
	_ = wantValidationError(t, err, []response.Detail{
		{Field: "items[0].productId", Issue: "must be an existing product"},
		{Field: "items[0].quantity", Issue: "must be between 1 and 20"},
		{Field: "items[2].size", Issue: "must be omitted for non-pizza items"},
		{Field: "items[2].quantity", Issue: "must be between 1 and 20"},
	})
}

func TestQuoteAllowsMaxTenDistinctToppings(t *testing.T) {
	snap := newTestSnapshot()
	ids := make([]string, 0, MaxToppings)
	ids = append(ids, "cheese", "chicken", "jalapeno")
	for i := 1; i <= 7; i++ {
		ids = append(ids, fmt.Sprintf("extra-%d", i))
	}
	if len(ids) != 10 {
		t.Fatalf("fixture built %d toppings, want 10", len(ids))
	}
	quote := mustQuote(t, snap, pizzaInput("margherita", "small", "thin", ids, 1))
	if len(quote.Lines) != 1 || len(quote.Lines[0].Toppings) != 10 {
		t.Fatalf("toppings = %d, want 10", len(quote.Lines[0].Toppings))
	}
	// 29900 base + 3*5000 + 7*1000 = 51900.
	if quote.Lines[0].UnitPricePaise != 51900 {
		t.Errorf("unitPrice = %d, want 51900", quote.Lines[0].UnitPricePaise)
	}
}

func TestQuoteRejectsElevenDistinctToppings(t *testing.T) {
	snap := newTestSnapshot()
	ids := make([]string, 0, 11)
	ids = append(ids, "cheese", "chicken", "jalapeno")
	for i := 1; i <= 8; i++ {
		ids = append(ids, fmt.Sprintf("extra-%d", i))
	}
	if len(ids) != 11 {
		t.Fatalf("fixture built %d toppings, want 11", len(ids))
	}
	_, err := snap.Quote([]LineInput{pizzaInput("margherita", "small", "thin", ids, 1)})
	_ = wantValidationError(t, err, []response.Detail{
		{Field: "items[0].toppingIds", Issue: "must contain at most 10 distinct toppings"},
	})
}

func TestQuoteDedupesBeforeToppingLimit(t *testing.T) {
	snap := newTestSnapshot()
	// 11 references but only 10 distinct toppings (cheese appears twice via UUID
	// and slug): allowed, and deduped before pricing.
	ids := []string{"cheese", uuidMustUpper(idCheeseTop), "chicken", "jalapeno"}
	for i := 1; i <= 7; i++ {
		ids = append(ids, fmt.Sprintf("extra-%d", i))
	}
	if len(ids) != 11 {
		t.Fatalf("fixture built %d refs, want 11", len(ids))
	}
	quote := mustQuote(t, snap, pizzaInput("margherita", "small", "thin", ids, 1))
	line := quote.Lines[0]
	if len(line.Toppings) != 10 {
		t.Fatalf("toppings = %d, want 10 distinct", len(line.Toppings))
	}
	if line.UnitPricePaise != 51900 {
		t.Errorf("unitPrice = %d, want 51900 (deduped cheese billed once)", line.UnitPricePaise)
	}
	if line.Toppings[0].ID == nil || *line.Toppings[0].ID != idCheeseTop.String() {
		t.Errorf("first topping = %+v, want canonical cheese", line.Toppings[0])
	}
}

// --- availability ------------------------------------------------------------

func TestQuoteUnavailableStates(t *testing.T) {
	snap := newTestSnapshotWith(func(_ *[]Product, sizes *[]Size, crusts *[]Crust, toppings *[]Topping) {
		for i := range *sizes {
			if (*sizes)[i].Slug == "large" {
				(*sizes)[i].IsActive = false
			}
		}
		for i := range *crusts {
			if (*crusts)[i].Slug == "thick" {
				(*crusts)[i].IsActive = false
			}
		}
		for i := range *toppings {
			if (*toppings)[i].Slug == "soldout-topping" {
				(*toppings)[i].IsAvailable = false
			}
		}
	})

	t.Run("unavailable product is priced but excluded", func(t *testing.T) {
		quote := mustQuote(t, snap, pizzaInput("soldout-pizza", "small", "thin", []string{"cheese"}, 2))
		line := quote.Lines[0]
		if line.IsAvailable {
			t.Fatalf("line should be unavailable")
		}
		if line.UnavailableReason == nil || *line.UnavailableReason != UnavailableProduct {
			t.Fatalf("reason = %v, want PRODUCT_UNAVAILABLE", line.UnavailableReason)
		}
		if line.UnitPricePaise != 29900+5000 || line.LineTotalPaise != 69800 {
			t.Errorf("unavailable product price = %d/%d, want 34900/69800", line.UnitPricePaise, line.LineTotalPaise)
		}
		if quote.SubtotalPaise != 0 || quote.DeliveryFeePaise != 0 || quote.TotalPaise != 0 {
			t.Errorf("totals = %d/%d/%d, want 0/0/0", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
		}
		if quote.AmountToFreeDeliveryPaise != 49900 || quote.AmountToMinOrderPaise != 0 {
			t.Errorf("amounts = %d/%d, want 49900/0", quote.AmountToFreeDeliveryPaise, quote.AmountToMinOrderPaise)
		}
	})

	t.Run("soft-deleted product is unavailable", func(t *testing.T) {
		quote := mustQuote(t, snap, pizzaInput("deleted-pizza", "medium", "thin", nil, 1))
		line := quote.Lines[0]
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableProduct {
			t.Errorf("deleted product line = %+v, want PRODUCT_UNAVAILABLE", line)
		}
		if line.UnitPricePaise != 39900 || line.LineTotalPaise != 39900 {
			t.Errorf("deleted product price = %d/%d, want 39900/39900", line.UnitPricePaise, line.LineTotalPaise)
		}
		if quote.SubtotalPaise != 0 || quote.TotalPaise != 0 {
			t.Errorf("totals = %d/%d, want 0/0", quote.SubtotalPaise, quote.TotalPaise)
		}
	})

	t.Run("inactive size marks line unavailable with OPTION_UNAVAILABLE", func(t *testing.T) {
		quote := mustQuote(t, snap, pizzaInput("margherita", "large", "thin", nil, 1))
		line := quote.Lines[0]
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableOption {
			t.Fatalf("line availability = (%t, %v), want OPTION_UNAVAILABLE", line.IsAvailable, line.UnavailableReason)
		}
		if line.UnitPricePaise != 29900+20000 || line.LineTotalPaise != 49900 {
			t.Errorf("price = %d/%d, want 49900/49900", line.UnitPricePaise, line.LineTotalPaise)
		}
		if line.Size == nil || *line.Size != "large" {
			t.Errorf("size = %v, want large", line.Size)
		}
		if quote.SubtotalPaise != 0 || quote.DeliveryFeePaise != 0 || quote.TotalPaise != 0 {
			t.Errorf("totals = %d/%d/%d, want 0/0/0", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
		}
	})

	t.Run("inactive crust marks line unavailable with OPTION_UNAVAILABLE", func(t *testing.T) {
		quote := mustQuote(t, snap, pizzaInput("margherita", "small", "thick", nil, 1))
		line := quote.Lines[0]
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableOption {
			t.Fatalf("line availability = (%t, %v), want OPTION_UNAVAILABLE", line.IsAvailable, line.UnavailableReason)
		}
		if line.UnitPricePaise != 29900+5000 {
			t.Errorf("unitPrice = %d, want 34900", line.UnitPricePaise)
		}
	})

	t.Run("unavailable topping marks line unavailable with TOPPING_UNAVAILABLE", func(t *testing.T) {
		quote := mustQuote(t, snap, pizzaInput("margherita", "small", "thin", []string{"cheese", "soldout-topping"}, 1))
		line := quote.Lines[0]
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableTopping {
			t.Fatalf("line availability = (%t, %v), want TOPPING_UNAVAILABLE", line.IsAvailable, line.UnavailableReason)
		}
		// Price still reflects current snapshot values including the topping.
		if line.UnitPricePaise != 29900+5000+7000 {
			t.Errorf("unitPrice = %d, want 41900", line.UnitPricePaise)
		}
		if len(line.Toppings) != 2 || line.Toppings[1].Slug == nil || *line.Toppings[1].Slug != "soldout-topping" {
			t.Errorf("toppings = %+v, want unavailable topping included in snapshot", line.Toppings)
		}
		if quote.SubtotalPaise != 0 || quote.TotalPaise != 0 || quote.DeliveryFeePaise != 0 {
			t.Errorf("totals = %d/%d/%d, want 0/0/0", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
		}
	})

	t.Run("unavailable lines excluded while available lines still total", func(t *testing.T) {
		quote := mustQuote(t, snap,
			pizzaInput("margherita", "large", "thin", nil, 1),  // OPTION_UNAVAILABLE, 49900
			simpleInput("pepsi", 2),                            // 12000
			pizzaInput("margherita", "small", "thick", nil, 1), // OPTION_UNAVAILABLE, 34900
		)
		if quote.SubtotalPaise != 12000 {
			t.Errorf("SubtotalPaise = %d, want 12000", quote.SubtotalPaise)
		}
		if quote.DeliveryFeePaise != 4900 || quote.TotalPaise != 16900 {
			t.Errorf("delivery/total = %d/%d, want 4900/16900", quote.DeliveryFeePaise, quote.TotalPaise)
		}
		if quote.AmountToFreeDeliveryPaise != 37900 {
			t.Errorf("AmountToFreeDeliveryPaise = %d, want 37900", quote.AmountToFreeDeliveryPaise)
		}
		if quote.Lines[0].IsAvailable || !quote.Lines[1].IsAvailable || quote.Lines[2].IsAvailable {
			t.Errorf("availability flags = %t/%t/%t, want false/true/false", quote.Lines[0].IsAvailable, quote.Lines[1].IsAvailable, quote.Lines[2].IsAvailable)
		}
	})

	t.Run("reason priority is product then topping then option", func(t *testing.T) {
		// Topping unavailable + inactive option -> TOPPING_UNAVAILABLE.
		quote := mustQuote(t, snap, pizzaInput("margherita", "large", "thin", []string{"soldout-topping"}, 1))
		if quote.Lines[0].UnavailableReason == nil || *quote.Lines[0].UnavailableReason != UnavailableTopping {
			t.Errorf("reason = %v, want TOPPING_UNAVAILABLE over OPTION_UNAVAILABLE", quote.Lines[0].UnavailableReason)
		}

		// Unavailable product + unavailable topping + inactive option -> PRODUCT_UNAVAILABLE.
		combined := newTestSnapshotWith(func(_ *[]Product, sizes *[]Size, _ *[]Crust, toppings *[]Topping) {
			for i := range *sizes {
				if (*sizes)[i].Slug == "large" {
					(*sizes)[i].IsActive = false
				}
			}
			for i := range *toppings {
				if (*toppings)[i].Slug == "soldout-topping" {
					(*toppings)[i].IsAvailable = false
				}
			}
		})
		quote = mustQuote(t, combined, pizzaInput("soldout-pizza", "large", "thin", []string{"soldout-topping"}, 1))
		if quote.Lines[0].UnavailableReason == nil || *quote.Lines[0].UnavailableReason != UnavailableProduct {
			t.Errorf("reason = %v, want PRODUCT_UNAVAILABLE", quote.Lines[0].UnavailableReason)
		}
	})

	t.Run("validation errors still take precedence over unavailability", func(t *testing.T) {
		_, err := snap.Quote([]LineInput{pizzaInput("soldout-pizza", "jumbo", "thin", nil, 1)})
		_ = wantValidationError(t, err, []response.Detail{{Field: "items[0].size", Issue: "must be an existing size"}})
	})
}

// --- cart-facing EvaluateLine ------------------------------------------------

func TestEvaluateLineForCart(t *testing.T) {
	snap := newTestSnapshot()

	t.Run("valid line returns canonical resolved line", func(t *testing.T) {
		line, err := snap.EvaluateLine("", LineInput{
			ProductID:  uuidMustUpper(idMargherita),
			Size:       strPtr("medium"),
			Crust:      strPtr("thick"),
			ToppingIDs: []string{uuidMustUpper(idCheeseTop), "cheese", "chicken"},
			Quantity:   2,
		})
		if err != nil {
			t.Fatalf("EvaluateLine error: %v", err)
		}
		if line.ProductID != idMargherita.String() || line.ProductUUID() != idMargherita {
			t.Errorf("ProductID = %q / %v", line.ProductID, line.ProductUUID())
		}
		if line.ProductSlug != "margherita" || line.Size == nil || *line.Size != "medium" || line.Crust == nil || *line.Crust != "thick" {
			t.Errorf("line refs = %+v", line)
		}
		wantToppings := []string{idCheeseTop.String(), idChickenTop.String()}
		if got := line.ToppingIDs(); !slices.Equal(got, wantToppings) {
			t.Errorf("ToppingIDs() = %v, want %v", got, wantToppings)
		}
		// 29900 + 10000 + 5000 + 5000 + 5000 = 54900 per unit, x2.
		if line.UnitPricePaise != 54900 || line.LineTotalPaise != 109800 {
			t.Errorf("price = %d/%d, want 54900/109800", line.UnitPricePaise, line.LineTotalPaise)
		}
		if !line.IsAvailable || line.UnavailableReason != nil {
			t.Errorf("availability = (%t, %v), want available", line.IsAvailable, line.UnavailableReason)
		}
	})

	t.Run("soft-deleted product stays a retained unavailable line", func(t *testing.T) {
		line, err := snap.EvaluateLine("", LineInput{ProductID: idDeleted.String(), Size: strPtr("small"), Crust: strPtr("thin"), Quantity: 1})
		if err != nil {
			t.Fatalf("EvaluateLine(deleted product) error: %v", err)
		}
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableProduct {
			t.Errorf("deleted product line = (%t, %v), want PRODUCT_UNAVAILABLE", line.IsAvailable, line.UnavailableReason)
		}
		if line.ProductSlug != "deleted-pizza" || line.UnitPricePaise != 29900 {
			t.Errorf("deleted product line fields = %+v", line)
		}
	})

	t.Run("unavailable option keeps line with code", func(t *testing.T) {
		inactive := newTestSnapshotWith(func(_ *[]Product, sizes *[]Size, _ *[]Crust, _ *[]Topping) {
			for i := range *sizes {
				if (*sizes)[i].Slug == "large" {
					(*sizes)[i].IsActive = false
				}
			}
		})
		line, err := inactive.EvaluateLine("", LineInput{ProductID: "margherita", Size: strPtr("large"), Crust: strPtr("thin"), Quantity: 1})
		if err != nil {
			t.Fatalf("EvaluateLine error: %v", err)
		}
		if line.IsAvailable || line.UnavailableReason == nil || *line.UnavailableReason != UnavailableOption {
			t.Errorf("line = (%t, %v), want OPTION_UNAVAILABLE", line.IsAvailable, line.UnavailableReason)
		}
	})

	t.Run("empty product ref is a validation error with bare field name", func(t *testing.T) {
		_, err := snap.EvaluateLine("", LineInput{Quantity: 1})
		_ = wantValidationError(t, err, []response.Detail{{Field: "productId", Issue: "is required"}})
	})

	t.Run("prefix roots detail fields", func(t *testing.T) {
		_, err := snap.EvaluateLine("items[3]", LineInput{ProductID: "pepsi", Size: strPtr("small"), Quantity: 1})
		_ = wantValidationError(t, err, []response.Detail{{Field: "items[3].size", Issue: "must be omitted for non-pizza items"}})
	})

	t.Run("unknown product is a validation error", func(t *testing.T) {
		_, err := snap.EvaluateLine("", simpleInput("ghost", 1))
		_ = wantValidationError(t, err, []response.Detail{{Field: "productId", Issue: "must be an existing product"}})
	})

	t.Run("ValidateLine returns details without pricing", func(t *testing.T) {
		if details := snap.ValidateLine("", pizzaInput("margherita", "small", "thin", []string{"cheese"}, 1)); len(details) != 0 {
			t.Errorf("valid line details = %+v, want none", details)
		}
		details := snap.ValidateLine("items[1]", pizzaInput("margherita", "jumbo", "thin", nil, 1))
		want := []response.Detail{{Field: "items[1].size", Issue: "must be an existing size"}}
		if !slices.Equal(details, want) {
			t.Errorf("ValidateLine details = %+v, want %+v", details, want)
		}
	})
}

func TestLineHelpers(t *testing.T) {
	line := Line{
		ProductID: idMargherita.String(),
		Toppings: []ToppingSnapshot{
			{ID: strPtr(idCheeseTop.String())},
			{ID: nil},
			{ID: strPtr(idChickenTop.String())},
		},
	}
	if line.ProductUUID() != idMargherita {
		t.Errorf("ProductUUID() = %v", line.ProductUUID())
	}
	if got := line.ToppingIDs(); !slices.Equal(got, []string{idCheeseTop.String(), idChickenTop.String()}) {
		t.Errorf("ToppingIDs() = %v", got)
	}

	empty := Line{}
	if got := empty.ToppingIDs(); got == nil || len(got) != 0 {
		t.Errorf("empty ToppingIDs() = %#v, want non-nil empty slice", got)
	}
	if empty.ProductUUID() != uuid.Nil {
		t.Errorf("empty ProductUUID() = %v, want Nil", empty.ProductUUID())
	}
}

// --- JSON contract of engine types -------------------------------------------

func TestQuoteJSONShape(t *testing.T) {
	snap := newTestSnapshot()
	quote := mustQuote(t, snap,
		pizzaInput("margherita", "small", "thin", nil, 1),
		simpleInput("pepsi", 1),
	)
	raw, err := json.Marshal(quote)
	if err != nil {
		t.Fatalf("json.Marshal(quote): %v", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatalf("json.Unmarshal(quote): %v", err)
	}
	wantQuoteKeys := []string{
		"lines", "subtotalPaise", "deliveryFeePaise", "discountPaise", "taxPaise", "totalPaise",
		"currency", "freeDeliveryThresholdPaise", "amountToFreeDeliveryPaise",
		"minOrderPaise", "amountToMinOrderPaise", "estimatedDeliveryMinutes",
	}
	if len(top) != len(wantQuoteKeys) {
		t.Errorf("quote keys = %d (%v), want %d", len(top), top, len(wantQuoteKeys))
	}
	for _, key := range wantQuoteKeys {
		if _, ok := top[key]; !ok {
			t.Errorf("quote JSON missing key %q", key)
		}
	}
	if _, ok := top["isAcceptingOrders"]; ok {
		t.Errorf("quote JSON must not contain isAcceptingOrders")
	}

	var lines []map[string]json.RawMessage
	if err := json.Unmarshal(top["lines"], &lines); err != nil {
		t.Fatalf("decode lines: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	wantLineKeys := []string{
		"productId", "productSlug", "name", "imageUrl", "categoryType", "size", "crust",
		"toppings", "quantity", "unitPricePaise", "lineTotalPaise", "isAvailable", "unavailableReason",
	}
	for i, line := range lines {
		if len(line) != len(wantLineKeys) {
			t.Errorf("lines[%d] keys = %d (%v), want %d", i, len(line), line, len(wantLineKeys))
		}
		for _, key := range wantLineKeys {
			if _, ok := line[key]; !ok {
				t.Errorf("lines[%d] JSON missing key %q", i, key)
			}
		}
	}
	if got := string(lines[0]["size"]); got != `"small"` {
		t.Errorf("lines[0].size = %s, want \"small\"", got)
	}
	if got := string(lines[0]["toppings"]); got != "[]" {
		t.Errorf("lines[0].toppings = %s, want [] (non-null)", got)
	}
	if got := string(lines[0]["unavailableReason"]); got != "null" {
		t.Errorf("lines[0].unavailableReason = %s, want null", got)
	}
	if got := string(lines[1]["size"]); got != "null" {
		t.Errorf("lines[1].size = %s, want null", got)
	}
	if got := string(lines[1]["crust"]); got != "null" {
		t.Errorf("lines[1].crust = %s, want null", got)
	}
	if got := string(lines[1]["toppings"]); got != "[]" {
		t.Errorf("lines[1].toppings = %s, want []", got)
	}

	// Null threshold must serialize as JSON null, and empty lines as [].
	noThreshold := newTestSnapshotWithConfig(func(cfg *RestaurantConfig) {
		cfg.FreeDeliveryThresholdPaise = nil
	})
	emptyQuote, err := noThreshold.Quote(nil)
	if err != nil {
		t.Fatalf("Quote(nil): %v", err)
	}
	emptyRaw, err := json.Marshal(emptyQuote)
	if err != nil {
		t.Fatalf("json.Marshal(emptyQuote): %v", err)
	}
	var emptyTop map[string]json.RawMessage
	if err := json.Unmarshal(emptyRaw, &emptyTop); err != nil {
		t.Fatalf("json.Unmarshal(emptyQuote): %v", err)
	}
	if got := string(emptyTop["lines"]); got != "[]" {
		t.Errorf("empty quote lines = %s, want []", got)
	}
	if got := string(emptyTop["freeDeliveryThresholdPaise"]); got != "null" {
		t.Errorf("nil threshold = %s, want null", got)
	}
	if got := string(emptyTop["amountToFreeDeliveryPaise"]); got != "0" {
		t.Errorf("nil threshold amountToFreeDeliveryPaise = %s, want 0", got)
	}

	// ToppingSnapshot JSON keys.
	topJSON, err := json.Marshal(ToppingSnapshot{
		ID:         strPtr(idCheeseTop.String()),
		Slug:       strPtr("cheese"),
		Name:       "Cheese",
		PricePaise: 5000,
		IsVeg:      boolPtr(true),
	})
	if err != nil {
		t.Fatalf("json.Marshal(topping): %v", err)
	}
	var topObj map[string]json.RawMessage
	if err := json.Unmarshal(topJSON, &topObj); err != nil {
		t.Fatalf("json.Unmarshal(topping): %v", err)
	}
	wantTopKeys := []string{"id", "slug", "name", "pricePaise", "isVeg"}
	if len(topObj) != len(wantTopKeys) {
		t.Errorf("topping keys = %d (%v), want %d", len(topObj), topObj, len(wantTopKeys))
	}
	for _, key := range wantTopKeys {
		if _, ok := topObj[key]; !ok {
			t.Errorf("topping JSON missing key %q", key)
		}
	}

	// Unavailable line JSON carries isAvailable=false and the reason code.
	unavailableLine := Line{
		ProductID:   idMargherita.String(),
		ProductSlug: "margherita",
		Toppings:    []ToppingSnapshot{},
		IsAvailable: false,
	}
	reason := UnavailableOption
	unavailableLine.UnavailableReason = &reason
	lineRaw, err := json.Marshal(unavailableLine)
	if err != nil {
		t.Fatalf("json.Marshal(line): %v", err)
	}
	var lineObj map[string]json.RawMessage
	if err := json.Unmarshal(lineRaw, &lineObj); err != nil {
		t.Fatalf("json.Unmarshal(line): %v", err)
	}
	if got := string(lineObj["unavailableReason"]); got != `"OPTION_UNAVAILABLE"` {
		t.Errorf("unavailableReason JSON = %s, want \"OPTION_UNAVAILABLE\"", got)
	}
	if got := string(lineObj["isAvailable"]); got != "false" {
		t.Errorf("isAvailable JSON = %s, want false", got)
	}
}
