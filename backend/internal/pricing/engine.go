// Package pricing is the authoritative pricing engine for quotes, carts and
// orders. Money is always integer paise: no floating point arithmetic and no
// client-supplied prices are accepted anywhere.
//
// The package has three layers:
//
//   - A pure, deterministic engine (Snapshot, Quote, EvaluateLine) that works
//     only on an immutable snapshot of restaurant configuration, products,
//     options, toppings and allow-lists. It performs no I/O and can be unit
//     tested without a database.
//   - A Service that loads one coherent snapshot per request from PostgreSQL
//     and applies the quote endpoint's error policy (400 validation before
//     409 product unavailability).
//   - An unauthenticated HTTP handler for POST /api/v1/pricing/quote.
//
// Known-but-unavailable products, options and toppings are not validation
// errors. The engine still prices them from the current snapshot but marks the
// line IsAvailable=false with an UnavailableReason code and excludes the line
// from subtotal/totals. This lets the cart retain unavailable lines with
// warnings (D49) while the quote endpoint decides to answer 409
// PRODUCT_UNAVAILABLE for unavailable products.
package pricing

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Limits shared by quote and cart validation (D50).
const (
	// MaxQuoteItems is the maximum number of lines accepted in one quote request.
	MaxQuoteItems = 50
	// MaxToppings is the maximum number of distinct toppings allowed on a pizza
	// line after duplicate references are removed.
	MaxToppings = 10
	// MinQuantity and MaxQuantity bound each line's quantity.
	MinQuantity = 1
	MaxQuantity = 20
)

// categoryTypePizza is the only product category that accepts size, crust and
// toppings.
const categoryTypePizza = "pizza"

// UnavailableCode explains why a line cannot be ordered. The same codes are
// used as cart warning codes.
type UnavailableCode string

// Unavailable line/warning codes.
const (
	UnavailableProduct UnavailableCode = "PRODUCT_UNAVAILABLE"
	UnavailableTopping UnavailableCode = "TOPPING_UNAVAILABLE"
	UnavailableOption  UnavailableCode = "OPTION_UNAVAILABLE"
)

// Message returns a human-readable explanation suitable for cart warnings.
func (c UnavailableCode) Message() string {
	switch c {
	case UnavailableProduct:
		return "This product is currently unavailable."
	case UnavailableTopping:
		return "One or more selected toppings are currently unavailable."
	case UnavailableOption:
		return "One or more selected options are currently unavailable."
	default:
		return "This item is currently unavailable."
	}
}

// ValidationError aggregates every field-level validation issue found while
// validating a quote or cart line. Details use the API Detail shape so callers
// can forward them into a 400 VALIDATION_ERROR envelope.
type ValidationError struct {
	Details []response.Detail
}

// Error implements error. Details never contain user input beyond field paths.
func (e *ValidationError) Error() string {
	if e == nil || len(e.Details) == 0 {
		return "pricing: validation failed"
	}
	return fmt.Sprintf("pricing: validation failed with %d issue(s)", len(e.Details))
}

// RestaurantConfig is the pricing-relevant restaurant configuration snapshot.
type RestaurantConfig struct {
	Currency                   string
	DeliveryFeePaise           int64
	FreeDeliveryThresholdPaise *int64
	MinOrderPaise              int64
	EstimatedDeliveryMinutes   int
}

// Product is a product snapshot. Soft-deleted products are included so callers
// can tell a known-but-unavailable product apart from an unknown reference;
// a product is purchasable only when IsAvailable && !Deleted.
type Product struct {
	ID             uuid.UUID
	Slug           string
	Name           string
	ImageURL       string
	CategoryType   string
	BasePricePaise int64
	IsAvailable    bool
	Deleted        bool
}

// Purchasable reports whether the product is both available and not
// soft-deleted.
func (p Product) Purchasable() bool {
	return p.IsAvailable && !p.Deleted
}

// Size is a pizza size snapshot. Inactive sizes remain in the snapshot so a
// line using one can be marked unavailable with OPTION_UNAVAILABLE.
type Size struct {
	Slug            string
	Label           string
	PriceDeltaPaise int64
	IsActive        bool
}

// Crust is a pizza crust snapshot. Inactive crusts remain in the snapshot so a
// line using one can be marked unavailable with OPTION_UNAVAILABLE.
type Crust struct {
	Slug            string
	Label           string
	PriceDeltaPaise int64
	IsActive        bool
}

// Topping is a topping snapshot. Unavailable toppings remain in the snapshot so
// a line using one can be marked unavailable with TOPPING_UNAVAILABLE.
type Topping struct {
	ID          uuid.UUID
	Slug        string
	Name        string
	PricePaise  int64
	IsVeg       *bool
	IsAvailable bool
}

// Snapshot is an immutable, consistent view of everything the pricing engine
// needs for one evaluation. Build it with NewSnapshot (unit tests) or load it
// with LoadSnapshot / Service.LoadSnapshot (database). A Snapshot is safe for
// concurrent reads and must not be mutated after construction.
type Snapshot struct {
	cfg      RestaurantConfig
	products []Product
	sizes    []Size
	crusts   []Crust
	toppings []Topping

	productBySlug map[string]int
	productByID   map[uuid.UUID]int
	sizeBySlug    map[string]int
	crustBySlug   map[string]int
	toppingBySlug map[string]int
	toppingByID   map[uuid.UUID]int

	// allowed maps a product ID to the set of topping IDs explicitly allowed
	// for it. A product without an entry (or with an empty list) allows every
	// topping, matching the product_toppings contract (D82).
	allowed map[uuid.UUID]map[uuid.UUID]struct{}
}

// NewSnapshot builds an indexed snapshot from raw rows. The slices are copied
// into lookup indexes; callers must not mutate them afterwards. allowed is the
// product_toppings allow-list; products without entries allow every topping.
func NewSnapshot(
	cfg RestaurantConfig,
	products []Product,
	sizes []Size,
	crusts []Crust,
	toppings []Topping,
	allowed map[uuid.UUID][]uuid.UUID,
) *Snapshot {
	s := &Snapshot{
		cfg:           cfg,
		products:      products,
		sizes:         sizes,
		crusts:        crusts,
		toppings:      toppings,
		productBySlug: make(map[string]int, len(products)),
		productByID:   make(map[uuid.UUID]int, len(products)),
		sizeBySlug:    make(map[string]int, len(sizes)),
		crustBySlug:   make(map[string]int, len(crusts)),
		toppingBySlug: make(map[string]int, len(toppings)),
		toppingByID:   make(map[uuid.UUID]int, len(toppings)),
		allowed:       make(map[uuid.UUID]map[uuid.UUID]struct{}, len(allowed)),
	}
	for i := range products {
		p := products[i]
		if _, exists := s.productBySlug[p.Slug]; !exists {
			s.productBySlug[p.Slug] = i
		}
		if _, exists := s.productByID[p.ID]; !exists {
			s.productByID[p.ID] = i
		}
	}
	for i := range sizes {
		if _, exists := s.sizeBySlug[sizes[i].Slug]; !exists {
			s.sizeBySlug[sizes[i].Slug] = i
		}
	}
	for i := range crusts {
		if _, exists := s.crustBySlug[crusts[i].Slug]; !exists {
			s.crustBySlug[crusts[i].Slug] = i
		}
	}
	for i := range toppings {
		t := toppings[i]
		if _, exists := s.toppingBySlug[t.Slug]; !exists {
			s.toppingBySlug[t.Slug] = i
		}
		if _, exists := s.toppingByID[t.ID]; !exists {
			s.toppingByID[t.ID] = i
		}
	}
	for productID, toppingIDs := range allowed {
		if len(toppingIDs) == 0 {
			continue
		}
		set := make(map[uuid.UUID]struct{}, len(toppingIDs))
		for _, toppingID := range toppingIDs {
			set[toppingID] = struct{}{}
		}
		s.allowed[productID] = set
	}
	return s
}

// Config returns the restaurant configuration captured in the snapshot.
func (s *Snapshot) Config() RestaurantConfig {
	if s == nil {
		return RestaurantConfig{}
	}
	return s.cfg
}

// ResolveProduct looks up a product by slug or UUID (UUIDs are matched
// case-insensitively). Surrounding whitespace is ignored. Soft-deleted and
// unavailable products still resolve so callers can distinguish them from
// unknown references.
func (s *Snapshot) ResolveProduct(ref string) (Product, bool) {
	if s == nil {
		return Product{}, false
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Product{}, false
	}
	if i, ok := s.productBySlug[ref]; ok {
		return s.products[i], true
	}
	if id, err := uuid.Parse(ref); err == nil {
		if i, ok := s.productByID[id]; ok {
			return s.products[i], true
		}
	}
	return Product{}, false
}

// ResolveTopping looks up a topping by slug or UUID (UUIDs are matched
// case-insensitively). Surrounding whitespace is ignored. Unavailable toppings
// still resolve.
func (s *Snapshot) ResolveTopping(ref string) (Topping, bool) {
	if s == nil {
		return Topping{}, false
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return Topping{}, false
	}
	if i, ok := s.toppingBySlug[ref]; ok {
		return s.toppings[i], true
	}
	if id, err := uuid.Parse(ref); err == nil {
		if i, ok := s.toppingByID[id]; ok {
			return s.toppings[i], true
		}
	}
	return Topping{}, false
}

// ResolveSize looks up a pizza size by slug. Inactive sizes still resolve.
func (s *Snapshot) ResolveSize(slug string) (Size, bool) {
	if s == nil {
		return Size{}, false
	}
	if i, ok := s.sizeBySlug[strings.TrimSpace(slug)]; ok {
		return s.sizes[i], true
	}
	return Size{}, false
}

// ResolveCrust looks up a pizza crust by slug. Inactive crusts still resolve.
func (s *Snapshot) ResolveCrust(slug string) (Crust, bool) {
	if s == nil {
		return Crust{}, false
	}
	if i, ok := s.crustBySlug[strings.TrimSpace(slug)]; ok {
		return s.crusts[i], true
	}
	return Crust{}, false
}

// AllowedTopping reports whether the product's product_toppings allow-list
// permits the topping. When a product has no allow-list rows every topping is
// permitted (D82). Availability is checked separately.
func (s *Snapshot) AllowedTopping(productID, toppingID uuid.UUID) bool {
	if s == nil {
		return false
	}
	set, restricted := s.allowed[productID]
	if !restricted {
		return true
	}
	_, ok := set[toppingID]
	return ok
}

// LineInput is one unresolved quote or cart line. ProductID and ToppingIDs
// accept canonical UUIDs (case-insensitive) or slugs; Size and Crust are option
// slugs. Size/Crust nil means the field was omitted or null. Whitespace around
// references is ignored.
type LineInput struct {
	ProductID  string
	Size       *string
	Crust      *string
	ToppingIDs []string
	Quantity   int
}

// ToppingSnapshot is one topping frozen into a quoted line.
type ToppingSnapshot struct {
	ID         *string `json:"id"`
	Slug       *string `json:"slug"`
	Name       string  `json:"name"`
	PricePaise int64   `json:"pricePaise"`
	IsVeg      *bool   `json:"isVeg"`
}

// Line is one priced quote/cart line. Toppings is always a non-null array
// (empty for non-pizzas). Unavailable lines still carry the current
// UnitPricePaise/LineTotalPaise but are excluded from quote totals.
type Line struct {
	ProductID         string            `json:"productId"`
	ProductSlug       string            `json:"productSlug"`
	Name              string            `json:"name"`
	ImageURL          string            `json:"imageUrl"`
	CategoryType      string            `json:"categoryType"`
	Size              *string           `json:"size"`
	Crust             *string           `json:"crust"`
	Toppings          []ToppingSnapshot `json:"toppings"`
	Quantity          int               `json:"quantity"`
	UnitPricePaise    int64             `json:"unitPricePaise"`
	LineTotalPaise    int64             `json:"lineTotalPaise"`
	IsAvailable       bool              `json:"isAvailable"`
	UnavailableReason *UnavailableCode  `json:"unavailableReason"`
}

// ProductUUID returns the canonical product UUID of the line. It is valid for
// every line produced by the engine.
func (l Line) ProductUUID() uuid.UUID {
	id, _ := uuid.Parse(l.ProductID)
	return id
}

// ToppingIDs returns the canonical, deduplicated topping UUID strings of the
// line in display order. It returns an empty non-nil slice for non-pizzas.
func (l Line) ToppingIDs() []string {
	ids := make([]string, 0, len(l.Toppings))
	for _, topping := range l.Toppings {
		if topping.ID != nil {
			ids = append(ids, *topping.ID)
		}
	}
	return ids
}

// Quote is the authoritative priced result: every line plus the order totals.
// Lines is always a non-null array. DiscountPaise and TaxPaise are always 0 in
// the current contract.
type Quote struct {
	Lines                      []Line `json:"lines"`
	SubtotalPaise              int64  `json:"subtotalPaise"`
	DeliveryFeePaise           int64  `json:"deliveryFeePaise"`
	DiscountPaise              int64  `json:"discountPaise"`
	TaxPaise                   int64  `json:"taxPaise"`
	TotalPaise                 int64  `json:"totalPaise"`
	Currency                   string `json:"currency"`
	FreeDeliveryThresholdPaise *int64 `json:"freeDeliveryThresholdPaise"`
	AmountToFreeDeliveryPaise  int64  `json:"amountToFreeDeliveryPaise"`
	MinOrderPaise              int64  `json:"minOrderPaise"`
	AmountToMinOrderPaise      int64  `json:"amountToMinOrderPaise"`
	EstimatedDeliveryMinutes   int    `json:"estimatedDeliveryMinutes"`
}

// resolvedLine holds the canonical snapshot rows for a validated line.
type resolvedLine struct {
	product  Product
	size     *Size
	crust    *Crust
	toppings []Topping
}

func joinField(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func isBlank(v *string) bool {
	return v == nil || strings.TrimSpace(*v) == ""
}

// resolveLine validates one line input against the snapshot and resolves its
// references. Detail fields are rooted at prefix (for example "items[0]" for
// quote requests or "" for cart lines). Unavailability is not a validation
// issue and is handled by buildLine.
func (s *Snapshot) resolveLine(prefix string, item LineInput) (resolvedLine, []response.Detail) {
	var res resolvedLine
	var details []response.Detail

	field := func(name string) string { return joinField(prefix, name) }

	if s == nil {
		return resolvedLine{}, []response.Detail{{Field: field("productId"), Issue: "must be an existing product"}}
	}

	product, ok := s.ResolveProduct(item.ProductID)
	switch {
	case strings.TrimSpace(item.ProductID) == "":
		details = append(details, response.Detail{Field: field("productId"), Issue: "is required"})
	case !ok:
		details = append(details, response.Detail{Field: field("productId"), Issue: "must be an existing product"})
	default:
		res.product = product
		if product.CategoryType == categoryTypePizza {
			switch {
			case isBlank(item.Size):
				details = append(details, response.Detail{Field: field("size"), Issue: "is required for pizzas"})
			default:
				if size, found := s.ResolveSize(*item.Size); found {
					res.size = &size
				} else {
					details = append(details, response.Detail{Field: field("size"), Issue: "must be an existing size"})
				}
			}
			switch {
			case isBlank(item.Crust):
				details = append(details, response.Detail{Field: field("crust"), Issue: "is required for pizzas"})
			default:
				if crust, found := s.ResolveCrust(*item.Crust); found {
					res.crust = &crust
				} else {
					details = append(details, response.Detail{Field: field("crust"), Issue: "must be an existing crust"})
				}
			}

			seen := make(map[uuid.UUID]struct{}, len(item.ToppingIDs))
			distinct := 0
			toppings := make([]Topping, 0, len(item.ToppingIDs))
			for j, raw := range item.ToppingIDs {
				topping, found := s.ResolveTopping(raw)
				if !found {
					details = append(details, response.Detail{
						Field: fmt.Sprintf("%s[%d]", field("toppingIds"), j),
						Issue: "must be an existing topping",
					})
					continue
				}
				if _, dup := seen[topping.ID]; dup {
					continue
				}
				seen[topping.ID] = struct{}{}
				distinct++
				if !s.AllowedTopping(product.ID, topping.ID) {
					details = append(details, response.Detail{
						Field: fmt.Sprintf("%s[%d]", field("toppingIds"), j),
						Issue: "topping is not available for this product",
					})
					continue
				}
				toppings = append(toppings, topping)
			}
			if distinct > MaxToppings {
				details = append(details, response.Detail{
					Field: field("toppingIds"),
					Issue: "must contain at most 10 distinct toppings",
				})
			}
			res.toppings = toppings
		} else {
			if item.Size != nil {
				details = append(details, response.Detail{Field: field("size"), Issue: "must be omitted for non-pizza items"})
			}
			if item.Crust != nil {
				details = append(details, response.Detail{Field: field("crust"), Issue: "must be omitted for non-pizza items"})
			}
			if len(item.ToppingIDs) > 0 {
				details = append(details, response.Detail{Field: field("toppingIds"), Issue: "toppings are only allowed on pizzas"})
			}
		}
	}

	if item.Quantity < MinQuantity || item.Quantity > MaxQuantity {
		details = append(details, response.Detail{
			Field: field("quantity"),
			Issue: fmt.Sprintf("must be between %d and %d", MinQuantity, MaxQuantity),
		})
	}

	if len(details) > 0 {
		return resolvedLine{}, details
	}
	return res, nil
}

// ValidateLine validates one line input and returns every validation detail
// rooted at prefix (e.g. "items[0]" -> "items[0].productId"; "" -> "productId").
// It returns nil when the line is valid. Known-but-unavailable products,
// options and toppings are not validation errors.
func (s *Snapshot) ValidateLine(prefix string, item LineInput) []response.Detail {
	_, details := s.resolveLine(prefix, item)
	return details
}

// EvaluateLine validates and prices one line for cart add/update flows. Detail
// fields are rooted at prefix (pass "" for bare field names such as
// "productId"). Validation problems are returned as *ValidationError;
// unavailability is reported on the returned line via IsAvailable and
// UnavailableReason instead of an error, so callers never have to force a 409.
func (s *Snapshot) EvaluateLine(prefix string, item LineInput) (Line, error) {
	res, details := s.resolveLine(prefix, item)
	if len(details) > 0 {
		return Line{}, &ValidationError{Details: details}
	}
	return buildLine(res, item), nil
}

// buildLine computes a priced line from a validated resolution. It computes
// prices even for unavailable lines (from current snapshot values) and marks
// availability with a deterministic priority: product, then topping, then
// option.
func buildLine(res resolvedLine, item LineInput) Line {
	line := Line{
		ProductID:    res.product.ID.String(),
		ProductSlug:  res.product.Slug,
		Name:         res.product.Name,
		ImageURL:     res.product.ImageURL,
		CategoryType: res.product.CategoryType,
		Toppings:     make([]ToppingSnapshot, 0, len(res.toppings)),
		Quantity:     item.Quantity,
	}

	unitPrice := res.product.BasePricePaise
	productUnavailable := !res.product.Purchasable()
	toppingUnavailable := false
	optionUnavailable := false

	if res.product.CategoryType == categoryTypePizza {
		if res.size != nil {
			slug := res.size.Slug
			line.Size = &slug
			unitPrice += res.size.PriceDeltaPaise
			if !res.size.IsActive {
				optionUnavailable = true
			}
		}
		if res.crust != nil {
			slug := res.crust.Slug
			line.Crust = &slug
			unitPrice += res.crust.PriceDeltaPaise
			if !res.crust.IsActive {
				optionUnavailable = true
			}
		}
		for _, topping := range res.toppings {
			id := topping.ID.String()
			slug := topping.Slug
			line.Toppings = append(line.Toppings, ToppingSnapshot{
				ID:         &id,
				Slug:       &slug,
				Name:       topping.Name,
				PricePaise: topping.PricePaise,
				IsVeg:      topping.IsVeg,
			})
			unitPrice += topping.PricePaise
			if !topping.IsAvailable {
				toppingUnavailable = true
			}
		}
	}

	line.UnitPricePaise = unitPrice
	line.LineTotalPaise = unitPrice * int64(item.Quantity)

	var reason UnavailableCode
	switch {
	case productUnavailable:
		reason = UnavailableProduct
	case toppingUnavailable:
		reason = UnavailableTopping
	case optionUnavailable:
		reason = UnavailableOption
	}
	if reason != "" {
		line.IsAvailable = false
		line.UnavailableReason = &reason
	} else {
		line.IsAvailable = true
	}
	return line
}

// Quote validates and prices every input line, then computes order totals
// against the snapshot's restaurant configuration.
//
// Validation issues across all lines are aggregated into a single
// *ValidationError (400). Known-but-unavailable products, options and toppings
// are priced from the snapshot and returned on their line with IsAvailable
// false and an UnavailableReason; unavailable lines are excluded from
// subtotal, delivery fee and total. A subtotal below the restaurant minimum is
// never an error: the shortfall is exposed as AmountToMinOrderPaise (D52).
// Calling Quote with zero items is valid for the pure engine and returns zero
// totals; the quote endpoint enforces the 1-50 line limit (MaxQuoteItems).
func (s *Snapshot) Quote(items []LineInput) (Quote, error) {
	lines := make([]Line, 0, len(items))
	var details []response.Detail
	for i, item := range items {
		prefix := fmt.Sprintf("items[%d]", i)
		res, lineDetails := s.resolveLine(prefix, item)
		if len(lineDetails) > 0 {
			details = append(details, lineDetails...)
			continue
		}
		lines = append(lines, buildLine(res, item))
	}
	if len(details) > 0 {
		return Quote{}, &ValidationError{Details: details}
	}
	return s.summarize(lines), nil
}

// summarize computes the order totals for already-priced lines. Unavailable
// lines are excluded from the subtotal. Delivery is free when there are no
// available lines (subtotal 0) or when the configured threshold exists and the
// subtotal reaches it.
func (s *Snapshot) summarize(lines []Line) Quote {
	cfg := s.cfg

	var subtotal int64
	for _, line := range lines {
		if line.IsAvailable {
			subtotal += line.LineTotalPaise
		}
	}

	thresholdReached := cfg.FreeDeliveryThresholdPaise != nil && subtotal >= *cfg.FreeDeliveryThresholdPaise
	var deliveryFee int64
	if subtotal > 0 && !thresholdReached {
		deliveryFee = cfg.DeliveryFeePaise
	}

	var amountToFree int64
	var threshold *int64
	if cfg.FreeDeliveryThresholdPaise != nil {
		value := *cfg.FreeDeliveryThresholdPaise
		threshold = &value
		if value > subtotal {
			amountToFree = value - subtotal
		}
	}

	var amountToMin int64
	if cfg.MinOrderPaise > subtotal {
		amountToMin = cfg.MinOrderPaise - subtotal
	}

	const discount, tax int64 = 0, 0
	return Quote{
		Lines:                      lines,
		SubtotalPaise:              subtotal,
		DeliveryFeePaise:           deliveryFee,
		DiscountPaise:              discount,
		TaxPaise:                   tax,
		TotalPaise:                 subtotal + deliveryFee - discount + tax,
		Currency:                   cfg.Currency,
		FreeDeliveryThresholdPaise: threshold,
		AmountToFreeDeliveryPaise:  amountToFree,
		MinOrderPaise:              cfg.MinOrderPaise,
		AmountToMinOrderPaise:      amountToMin,
		EstimatedDeliveryMinutes:   cfg.EstimatedDeliveryMinutes,
	}
}

// AsValidationError extracts a *ValidationError from err when present.
func AsValidationError(err error) (*ValidationError, bool) {
	var validationErr *ValidationError
	if errors.As(err, &validationErr) {
		return validationErr, true
	}
	return nil, false
}
