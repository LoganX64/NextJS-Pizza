package catalog

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// Product is the public product representation used by menu lists, popular
// items and recommendations.
type Product struct {
	ID                 string  `json:"id"`
	Slug               string  `json:"slug"`
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	ImageURL           string  `json:"imageUrl"`
	CategoryType       string  `json:"categoryType"`
	BasePricePaise     int64   `json:"basePricePaise"`
	IsVeg              *bool   `json:"isVeg"`
	Shape              *string `json:"shape"`
	IsAvailable        bool    `json:"isAvailable"`
	IsPopular          bool    `json:"isPopular"`
	PopularRank        *int    `json:"popularRank"`
	PopularTag         *string `json:"popularTag"`
	IsRecommended      bool    `json:"isRecommended"`
	RecommendationRank *int    `json:"recommendationRank"`
	SortOrder          int     `json:"sortOrder"`
}

// Category is a public menu category/tab.
type Category struct {
	ID        string  `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	ImageURL  *string `json:"imageUrl"`
	SortOrder int     `json:"sortOrder"`
	Kind      string  `json:"kind"`
	IsActive  bool    `json:"isActive"`
}

// SizeOption is a global pizza size.
type SizeOption struct {
	ID              string `json:"id"`
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int    `json:"sortOrder"`
	IsActive        bool   `json:"isActive"`
}

// CrustOption is a global pizza crust.
type CrustOption struct {
	ID              string `json:"id"`
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int    `json:"sortOrder"`
	IsActive        bool   `json:"isActive"`
}

// Topping is a pizza topping.
type Topping struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	ImageURL    *string `json:"imageUrl"`
	PricePaise  int64   `json:"pricePaise"`
	IsVeg       *bool   `json:"isVeg"`
	IsAvailable bool    `json:"isAvailable"`
	SortOrder   int     `json:"sortOrder"`
}

// Customization holds the options available for a pizza product. Every array
// is always present and non-null.
type Customization struct {
	Sizes    []SizeOption  `json:"sizes"`
	Crusts   []CrustOption `json:"crusts"`
	Toppings []Topping     `json:"toppings"`
}

// ProductDetail is a product plus its customization options and allowed
// topping IDs.
type ProductDetail struct {
	Product
	Customization     Customization `json:"customization"`
	AllowedToppingIDs []string      `json:"allowedToppingIds"`
}

// PopularItem is a ranked popular product with its display tag.
type PopularItem struct {
	Rank    int     `json:"rank"`
	Tag     string  `json:"tag"`
	Product Product `json:"product"`
}

// PricingOptions is the public global size/crust option set.
type PricingOptions struct {
	Sizes  []SizeOption  `json:"sizes"`
	Crusts []CrustOption `json:"crusts"`
}

// RestaurantInfo is the public restaurant identity and location block.
type RestaurantInfo struct {
	Name         string   `json:"name"`
	Tagline      string   `json:"tagline"`
	Description  string   `json:"description"`
	Phone        string   `json:"phone"`
	Email        string   `json:"email"`
	AddressLine1 string   `json:"addressLine1"`
	AddressLine2 *string  `json:"addressLine2"`
	City         string   `json:"city"`
	State        string   `json:"state"`
	PostalCode   string   `json:"postalCode"`
	Country      string   `json:"country"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	Currency     string   `json:"currency"`
	Timezone     string   `json:"timezone"`
}

// OpeningHour is one weekly opening-hours entry. Day 0 is Sunday.
type OpeningHour struct {
	DayOfWeek int     `json:"dayOfWeek"`
	DayLabel  string  `json:"dayLabel"`
	OpensAt   *string `json:"opensAt"`
	ClosesAt  *string `json:"closesAt"`
	IsClosed  bool    `json:"isClosed"`
}

// SiteConfig is the public restaurant configuration payload.
type SiteConfig struct {
	Restaurant                 RestaurantInfo    `json:"restaurant"`
	OpeningHours               []OpeningHour     `json:"openingHours"`
	Currency                   string            `json:"currency"`
	DeliveryFeePaise           int64             `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise *int64            `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              int64             `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   int               `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          bool              `json:"isAcceptingOrders"`
	IsOpenNow                  bool              `json:"isOpenNow"`
	SocialLinks                map[string]string `json:"socialLinks"`
}

func productDTO(row sqlc.Product) Product {
	return Product{
		ID:                 row.ID.String(),
		Slug:               row.Slug,
		Name:               row.Name,
		Description:        row.Description,
		ImageURL:           row.ImageUrl,
		CategoryType:       row.CategoryType,
		BasePricePaise:     row.BasePricePaise,
		IsVeg:              boolPointer(row.IsVeg),
		Shape:              textPointer(row.Shape),
		IsAvailable:        row.IsAvailable,
		IsPopular:          row.IsPopular,
		PopularRank:        int4Pointer(row.PopularRank),
		PopularTag:         textPointer(row.PopularTag),
		IsRecommended:      row.IsRecommended,
		RecommendationRank: int4Pointer(row.RecommendationRank),
		SortOrder:          int(row.SortOrder),
	}
}

func categoryDTO(row sqlc.Category) Category {
	return Category{
		ID:        row.ID.String(),
		Slug:      row.Slug,
		Name:      row.Name,
		ImageURL:  textPointer(row.ImageUrl),
		SortOrder: int(row.SortOrder),
		Kind:      row.Kind,
		IsActive:  row.IsActive,
	}
}

func sizeOptionDTO(row sqlc.Size) SizeOption {
	return SizeOption{
		ID:              row.ID.String(),
		Slug:            row.Slug,
		Label:           row.Label,
		PriceDeltaPaise: row.PriceDeltaPaise,
		SortOrder:       int(row.SortOrder),
		IsActive:        row.IsActive,
	}
}

func crustOptionDTO(row sqlc.Crust) CrustOption {
	return CrustOption{
		ID:              row.ID.String(),
		Slug:            row.Slug,
		Label:           row.Label,
		PriceDeltaPaise: row.PriceDeltaPaise,
		SortOrder:       int(row.SortOrder),
		IsActive:        row.IsActive,
	}
}

func toppingDTO(row sqlc.Topping) Topping {
	return Topping{
		ID:          row.ID.String(),
		Slug:        row.Slug,
		Name:        row.Name,
		ImageURL:    textPointer(row.ImageUrl),
		PricePaise:  row.PricePaise,
		IsVeg:       boolPointer(row.IsVeg),
		IsAvailable: row.IsAvailable,
		SortOrder:   int(row.SortOrder),
	}
}

func sizeOptionDTOs(rows []sqlc.Size) []SizeOption {
	options := make([]SizeOption, 0, len(rows))
	for _, row := range rows {
		options = append(options, sizeOptionDTO(row))
	}
	return options
}

func crustOptionDTOs(rows []sqlc.Crust) []CrustOption {
	options := make([]CrustOption, 0, len(rows))
	for _, row := range rows {
		options = append(options, crustOptionDTO(row))
	}
	return options
}

func toppingDTOs(rows []sqlc.Topping) []Topping {
	toppings := make([]Topping, 0, len(rows))
	for _, row := range rows {
		toppings = append(toppings, toppingDTO(row))
	}
	return toppings
}

func emptyCustomization() Customization {
	return Customization{
		Sizes:    []SizeOption{},
		Crusts:   []CrustOption{},
		Toppings: []Topping{},
	}
}

func restaurantDTO(row sqlc.Restaurant) RestaurantInfo {
	return RestaurantInfo{
		Name:         row.Name,
		Tagline:      row.Tagline,
		Description:  row.Description,
		Phone:        row.Phone,
		Email:        row.Email,
		AddressLine1: row.AddressLine1,
		AddressLine2: textPointer(row.AddressLine2),
		City:         row.City,
		State:        row.State,
		PostalCode:   row.PostalCode,
		Country:      row.Country,
		Latitude:     numericPointer(row.Latitude),
		Longitude:    numericPointer(row.Longitude),
		Currency:     row.Currency,
		Timezone:     row.Timezone,
	}
}

func boolPointer(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Bool
	return &b
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func int4Pointer(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func int8Pointer(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

// numericPointer converts a NUMERIC value to a *float64, or nil when the
// column is NULL/invalid.
func numericPointer(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}
