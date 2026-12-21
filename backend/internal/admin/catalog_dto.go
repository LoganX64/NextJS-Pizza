package admin

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/catalog"
)

// --- Admin response DTOs ----------------------------------------------------

// AdminCategory is a category plus the product count shown in the admin
// catalog list.
type AdminCategory struct {
	catalog.Category
	ProductCount int `json:"productCount"`
}

// AdminSettings is the admin restaurant/settings payload (RestaurantSettings
// in the API contract).
type AdminSettings struct {
	catalog.RestaurantInfo
	OpeningHours               []catalog.OpeningHour `json:"openingHours"`
	DeliveryFeePaise           int64                 `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise *int64                `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              int64                 `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   int                   `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          bool                  `json:"isAcceptingOrders"`
	TaxInclusive               bool                  `json:"taxInclusive"`
	SocialLinks                map[string]string     `json:"socialLinks"`
}

// --- Category requests ------------------------------------------------------

// CategoryCreateRequest is the strict body of POST /api/v1/admin/categories.
type CategoryCreateRequest struct {
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	ImageURL  *string `json:"imageUrl"`
	SortOrder *int    `json:"sortOrder"`
	Kind      string  `json:"kind"`
	IsActive  *bool   `json:"isActive"`
}

// CategoryUpdateRequest is the strict partial body of PATCH
// /api/v1/admin/categories/{id}.
type CategoryUpdateRequest struct {
	Slug      optionalField[string] `json:"slug"`
	Name      optionalField[string] `json:"name"`
	ImageURL  optionalField[string] `json:"imageUrl"`
	SortOrder optionalField[int]    `json:"sortOrder"`
	IsActive  optionalField[bool]   `json:"isActive"`
}

// CategoryProductsRequest is the strict body of
// PUT /api/v1/admin/categories/{id}/products.
type CategoryProductsRequest struct {
	ProductIDs *[]string `json:"productIds"`
}

// --- Product requests -------------------------------------------------------

// ProductCreateRequest is the strict body of POST /api/v1/admin/products.
type ProductCreateRequest struct {
	Slug               string   `json:"slug"`
	Name               string   `json:"name"`
	Description        *string  `json:"description"`
	ImageURL           string   `json:"imageUrl"`
	CategoryType       string   `json:"categoryType"`
	BasePricePaise     *int64   `json:"basePricePaise"`
	IsVeg              *bool    `json:"isVeg"`
	Shape              *string  `json:"shape"`
	IsAvailable        *bool    `json:"isAvailable"`
	IsPopular          *bool    `json:"isPopular"`
	PopularRank        *int     `json:"popularRank"`
	PopularTag         *string  `json:"popularTag"`
	IsRecommended      *bool    `json:"isRecommended"`
	RecommendationRank *int     `json:"recommendationRank"`
	SortOrder          *int     `json:"sortOrder"`
	CategoryIDs        []string `json:"categoryIds"`
}

// ProductUpdateRequest is the strict partial body of PATCH
// /api/v1/admin/products/{id}.
type ProductUpdateRequest struct {
	Slug               optionalField[string]   `json:"slug"`
	Name               optionalField[string]   `json:"name"`
	Description        optionalField[string]   `json:"description"`
	ImageURL           optionalField[string]   `json:"imageUrl"`
	CategoryType       optionalField[string]   `json:"categoryType"`
	BasePricePaise     optionalField[int64]    `json:"basePricePaise"`
	IsVeg              optionalField[bool]     `json:"isVeg"`
	Shape              optionalField[string]   `json:"shape"`
	IsAvailable        optionalField[bool]     `json:"isAvailable"`
	IsPopular          optionalField[bool]     `json:"isPopular"`
	PopularRank        optionalField[int]      `json:"popularRank"`
	PopularTag         optionalField[string]   `json:"popularTag"`
	IsRecommended      optionalField[bool]     `json:"isRecommended"`
	RecommendationRank optionalField[int]      `json:"recommendationRank"`
	SortOrder          optionalField[int]      `json:"sortOrder"`
	CategoryIDs        optionalField[[]string] `json:"categoryIds"`
}

// ProductAvailabilityRequest is the strict body of PATCH
// /api/v1/admin/products/{id}/availability.
type ProductAvailabilityRequest struct {
	IsAvailable *bool `json:"isAvailable"`
}

// ProductToppingsRequest is the strict body of
// PUT /api/v1/admin/products/{id}/toppings.
type ProductToppingsRequest struct {
	ToppingIDs *[]string `json:"toppingIds"`
}

// --- Topping requests -------------------------------------------------------

// ToppingCreateRequest is the strict body of POST /api/v1/admin/toppings.
type ToppingCreateRequest struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	ImageURL    *string `json:"imageUrl"`
	PricePaise  *int64  `json:"pricePaise"`
	IsVeg       *bool   `json:"isVeg"`
	IsAvailable *bool   `json:"isAvailable"`
	SortOrder   *int    `json:"sortOrder"`
}

// ToppingUpdateRequest is the strict partial body of PATCH
// /api/v1/admin/toppings/{id}.
type ToppingUpdateRequest struct {
	Slug        optionalField[string] `json:"slug"`
	Name        optionalField[string] `json:"name"`
	ImageURL    optionalField[string] `json:"imageUrl"`
	PricePaise  optionalField[int64]  `json:"pricePaise"`
	IsVeg       optionalField[bool]   `json:"isVeg"`
	IsAvailable optionalField[bool]   `json:"isAvailable"`
	SortOrder   optionalField[int]    `json:"sortOrder"`
}

// --- Pricing-option requests ------------------------------------------------

// PricingOptionInput is one fixed core size/crust option.
type PricingOptionInput struct {
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise *int64 `json:"priceDeltaPaise"`
	SortOrder       *int   `json:"sortOrder"`
	IsActive        *bool  `json:"isActive"`
}

// PricingOptionsUpdateRequest is the strict body of
// PUT /api/v1/admin/pricing-options.
type PricingOptionsUpdateRequest struct {
	Sizes  []PricingOptionInput `json:"sizes"`
	Crusts []PricingOptionInput `json:"crusts"`
}

// --- Settings & opening-hours requests --------------------------------------

// SettingsUpdateRequest is the strict partial body of PATCH
// /api/v1/admin/settings.
type SettingsUpdateRequest struct {
	Name                       optionalField[string]            `json:"name"`
	Tagline                    optionalField[string]            `json:"tagline"`
	Description                optionalField[string]            `json:"description"`
	Phone                      optionalField[string]            `json:"phone"`
	Email                      optionalField[string]            `json:"email"`
	AddressLine1               optionalField[string]            `json:"addressLine1"`
	AddressLine2               optionalField[string]            `json:"addressLine2"`
	City                       optionalField[string]            `json:"city"`
	State                      optionalField[string]            `json:"state"`
	PostalCode                 optionalField[string]            `json:"postalCode"`
	Country                    optionalField[string]            `json:"country"`
	Latitude                   optionalField[float64]           `json:"latitude"`
	Longitude                  optionalField[float64]           `json:"longitude"`
	Timezone                   optionalField[string]            `json:"timezone"`
	DeliveryFeePaise           optionalField[int64]             `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise optionalField[int64]             `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              optionalField[int64]             `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   optionalField[int]               `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          optionalField[bool]              `json:"isAcceptingOrders"`
	TaxInclusive               optionalField[bool]              `json:"taxInclusive"`
	SocialLinks                optionalField[map[string]string] `json:"socialLinks"`
}

// hasAny reports whether at least one settings field was supplied.
func (r SettingsUpdateRequest) hasAny() bool {
	return r.Name.Set || r.Tagline.Set || r.Description.Set || r.Phone.Set ||
		r.Email.Set || r.AddressLine1.Set || r.AddressLine2.Set || r.City.Set ||
		r.State.Set || r.PostalCode.Set || r.Country.Set || r.Latitude.Set ||
		r.Longitude.Set || r.Timezone.Set || r.DeliveryFeePaise.Set ||
		r.FreeDeliveryThresholdPaise.Set || r.MinOrderPaise.Set ||
		r.EstimatedDeliveryMinutes.Set || r.IsAcceptingOrders.Set ||
		r.TaxInclusive.Set || r.SocialLinks.Set
}

// OpeningHoursUpdateRequest is the strict body of
// PUT /api/v1/admin/settings/opening-hours.
type OpeningHoursUpdateRequest struct {
	Hours []OpeningHourInput `json:"hours"`
}

// OpeningHourInput is one day in a full weekly opening-hours replacement.
type OpeningHourInput struct {
	DayOfWeek *int    `json:"dayOfWeek"`
	OpensAt   *string `json:"opensAt"`
	ClosesAt  *string `json:"closesAt"`
	IsClosed  *bool   `json:"isClosed"`
}

// --- Mapping helpers --------------------------------------------------------

func categoryDTO(row sqlc.Category) catalog.Category {
	return catalog.Category{
		ID:        row.ID.String(),
		Slug:      row.Slug,
		Name:      row.Name,
		ImageURL:  textPointer(row.ImageUrl),
		SortOrder: int(row.SortOrder),
		Kind:      row.Kind,
		IsActive:  row.IsActive,
	}
}

func adminCategoryRowDTO(id, slug, name string, imageURL pgtype.Text, sortOrder int32, isActive bool, kind string, productCount int64) AdminCategory {
	return AdminCategory{
		Category: catalog.Category{
			ID:        id,
			Slug:      slug,
			Name:      name,
			ImageURL:  textPointer(imageURL),
			SortOrder: int(sortOrder),
			Kind:      kind,
			IsActive:  isActive,
		},
		ProductCount: int(productCount),
	}
}

func productDTO(row sqlc.Product) catalog.Product {
	return catalog.Product{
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

func toppingDTO(row sqlc.Topping) catalog.Topping {
	return catalog.Topping{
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

func sizeOptionDTO(row sqlc.Size) catalog.SizeOption {
	return catalog.SizeOption{
		ID:              row.ID.String(),
		Slug:            row.Slug,
		Label:           row.Label,
		PriceDeltaPaise: row.PriceDeltaPaise,
		SortOrder:       int(row.SortOrder),
		IsActive:        row.IsActive,
	}
}

func crustOptionDTO(row sqlc.Crust) catalog.CrustOption {
	return catalog.CrustOption{
		ID:              row.ID.String(),
		Slug:            row.Slug,
		Label:           row.Label,
		PriceDeltaPaise: row.PriceDeltaPaise,
		SortOrder:       int(row.SortOrder),
		IsActive:        row.IsActive,
	}
}

func boolPointer(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	value := v.Bool
	return &value
}

func int4Pointer(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	value := int(v.Int32)
	return &value
}

func int8Pointer(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	value := v.Int64
	return &value
}

func numericPointer(v pgtype.Numeric) *float64 {
	if !v.Valid {
		return nil
	}
	f, err := v.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	value := f.Float64
	return &value
}
