// Package catalog implements the public catalog read APIs (M5): menu
// categories, products, product detail, popular items, recommendations,
// toppings, pricing options and the site configuration.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Option customizes optional service dependencies.
type Option func(*Service)

// WithClock overrides the clock used to compute isOpenNow. It exists for
// unit tests; production uses time.Now.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.clock = now
		}
	}
}

// Service implements the public catalog read queries.
type Service struct {
	cfg    *config.Config
	logger *slog.Logger
	q      *sqlc.Queries
	clock  func() time.Time
}

// NewService wires the catalog service. A nil logger falls back to
// slog.Default. The config and database pool are required.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, opts ...Option) (*Service, error) {
	if cfg == nil {
		return nil, errors.New("catalog: config is required")
	}
	if pool == nil {
		return nil, errors.New("catalog: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		cfg:    cfg,
		logger: logger,
		q:      sqlc.New(pool),
		clock:  time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.clock == nil {
		s.clock = time.Now
	}
	return s, nil
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// SiteConfig returns the public site configuration plus the restaurant
// catalog_version that drives ETag invalidation (D46).
func (s *Service) SiteConfig(ctx context.Context) (SiteConfig, int64, error) {
	row, err := s.q.GetRestaurant(ctx)
	if err != nil {
		return SiteConfig{}, 0, s.internalError(ctx, "get_restaurant", err)
	}
	hourRows, err := s.q.ListOpeningHours(ctx, row.ID)
	if err != nil {
		return SiteConfig{}, 0, s.internalError(ctx, "list_opening_hours", err)
	}
	sort.Slice(hourRows, func(i, j int) bool { return hourRows[i].DayOfWeek < hourRows[j].DayOfWeek })

	loc, err := time.LoadLocation(row.Timezone)
	if err != nil {
		return SiteConfig{}, 0, s.internalError(ctx, "restaurant_timezone", err)
	}

	socialLinks := map[string]string{}
	if len(row.SocialLinks) > 0 {
		if err := json.Unmarshal(row.SocialLinks, &socialLinks); err != nil {
			return SiteConfig{}, 0, s.internalError(ctx, "social_links", err)
		}
		if socialLinks == nil {
			socialLinks = map[string]string{}
		}
	}

	hours := make([]OpeningHour, 0, len(hourRows))
	for _, hourRow := range hourRows {
		hours = append(hours, openingHourDTO(hourRow))
	}

	cfg := SiteConfig{
		Restaurant:                 restaurantDTO(row),
		OpeningHours:               hours,
		Currency:                   row.Currency,
		DeliveryFeePaise:           row.DeliveryFeePaise,
		FreeDeliveryThresholdPaise: int8Pointer(row.FreeDeliveryThresholdPaise),
		MinOrderPaise:              row.MinOrderPaise,
		EstimatedDeliveryMinutes:   int(row.EstimatedDeliveryMinutes),
		IsAcceptingOrders:          row.IsAcceptingOrders,
		IsOpenNow:                  isOpenNow(s.now(), loc, buildSchedule(hourRows)),
		SocialLinks:                socialLinks,
	}
	return cfg, row.CatalogVersion, nil
}

// Categories returns the active menu categories in display order.
func (s *Service) Categories(ctx context.Context) ([]Category, int64, error) {
	rows, err := s.q.ListActiveCategories(ctx)
	if err != nil {
		return nil, 0, s.internalError(ctx, "list_categories", err)
	}
	dtos := make([]Category, 0, len(rows))
	for _, row := range rows {
		dtos = append(dtos, categoryDTO(row))
	}
	version, err := s.catalogVersion(ctx)
	if err != nil {
		return nil, 0, err
	}
	return dtos, version, nil
}

// Products resolves the category, applies the diet/search/availability
// filters, sorts deterministically and paginates (D42, D44).
func (s *Service) Products(ctx context.Context, params ProductListParams) (ProductPage, int64, error) {
	rows, err := s.resolveCategoryProducts(ctx, params.Category)
	if err != nil {
		return ProductPage{}, 0, err
	}

	needle := strings.ToLower(params.Query)
	filtered := make([]sqlc.Product, 0, len(rows))
	for _, row := range rows {
		if !matchesDiet(row, params.Diet) {
			continue
		}
		if params.HasQuery && !matchesQuery(row, needle) {
			continue
		}
		if params.AvailableOnly && !row.IsAvailable {
			continue
		}
		filtered = append(filtered, row)
	}

	sortProducts(filtered, params.Sort)

	total := len(filtered)
	totalPages := 0
	if total > 0 {
		totalPages = (total + params.Limit - 1) / params.Limit
	}
	start := (params.Page - 1) * params.Limit
	pageRows := make([]sqlc.Product, 0)
	if start < total {
		end := start + params.Limit
		if end > total {
			end = total
		}
		pageRows = filtered[start:end]
	}
	dtos := make([]Product, 0, len(pageRows))
	for _, row := range pageRows {
		dtos = append(dtos, productDTO(row))
	}

	version, err := s.catalogVersion(ctx)
	if err != nil {
		return ProductPage{}, 0, err
	}
	return ProductPage{
		Products:   dtos,
		Page:       params.Page,
		Limit:      params.Limit,
		Total:      total,
		TotalPages: totalPages,
	}, version, nil
}

// resolveCategoryProducts applies the built-in dynamic category semantics or
// loads a curated category's memberships. The slug must name an existing
// active category.
func (s *Service) resolveCategoryProducts(ctx context.Context, slug string) ([]sqlc.Product, error) {
	category, err := s.q.GetCategoryBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fieldValidationError("category", "must be an existing active category")
		}
		return nil, s.internalError(ctx, "get_category_by_slug", err)
	}
	if !category.IsActive {
		return nil, fieldValidationError("category", "must be an existing active category")
	}

	switch slug {
	case categoryAll:
		rows, err := s.q.ListCatalogProducts(ctx)
		if err != nil {
			return nil, s.internalError(ctx, "list_catalog_products", err)
		}
		return rows, nil
	case categoryVeg:
		rows, err := s.q.ListCatalogProducts(ctx)
		if err != nil {
			return nil, s.internalError(ctx, "list_catalog_products", err)
		}
		return filterProducts(rows, func(p sqlc.Product) bool {
			return p.CategoryType == "pizza" && p.IsVeg.Valid && p.IsVeg.Bool
		}), nil
	case categoryNonVeg:
		rows, err := s.q.ListCatalogProducts(ctx)
		if err != nil {
			return nil, s.internalError(ctx, "list_catalog_products", err)
		}
		return filterProducts(rows, func(p sqlc.Product) bool {
			return p.CategoryType == "pizza" && p.IsVeg.Valid && !p.IsVeg.Bool
		}), nil
	case categoryBeverages:
		rows, err := s.q.ListCatalogProducts(ctx)
		if err != nil {
			return nil, s.internalError(ctx, "list_catalog_products", err)
		}
		return filterProducts(rows, func(p sqlc.Product) bool { return p.CategoryType == "beverage" }), nil
	case categoryDesserts:
		rows, err := s.q.ListCatalogProducts(ctx)
		if err != nil {
			return nil, s.internalError(ctx, "list_catalog_products", err)
		}
		return filterProducts(rows, func(p sqlc.Product) bool { return p.CategoryType == "dessert" }), nil
	default:
		rows, err := s.q.ListProductsByCuratedCategory(ctx, category.ID)
		if err != nil {
			return nil, s.internalError(ctx, "list_products_by_category", err)
		}
		return rows, nil
	}
}

func filterProducts(rows []sqlc.Product, keep func(sqlc.Product) bool) []sqlc.Product {
	out := make([]sqlc.Product, 0, len(rows))
	for _, row := range rows {
		if keep(row) {
			out = append(out, row)
		}
	}
	return out
}

func matchesDiet(row sqlc.Product, diet string) bool {
	switch diet {
	case dietVeg:
		return row.IsVeg.Valid && row.IsVeg.Bool
	case dietNonVeg:
		return row.IsVeg.Valid && !row.IsVeg.Bool
	default:
		return true
	}
}

func matchesQuery(row sqlc.Product, needleLower string) bool {
	return strings.Contains(strings.ToLower(row.Name), needleLower) ||
		strings.Contains(strings.ToLower(row.Description), needleLower)
}

// ProductDetail returns one product by slug with its customization options.
// Unavailable products still resolve (D43); unknown or soft-deleted slugs 404.
func (s *Service) ProductDetail(ctx context.Context, slug string) (ProductDetail, int64, error) {
	row, err := s.q.GetProductBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProductDetail{}, 0, productNotFoundError()
		}
		return ProductDetail{}, 0, s.internalError(ctx, "get_product_by_slug", err)
	}

	detail := ProductDetail{
		Product:           productDTO(row),
		Customization:     emptyCustomization(),
		AllowedToppingIDs: []string{},
	}

	if row.CategoryType == "pizza" {
		sizeRows, err := s.q.ListActiveSizes(ctx)
		if err != nil {
			return ProductDetail{}, 0, s.internalError(ctx, "list_active_sizes", err)
		}
		sort.Slice(sizeRows, func(i, j int) bool {
			if sizeRows[i].SortOrder != sizeRows[j].SortOrder {
				return sizeRows[i].SortOrder < sizeRows[j].SortOrder
			}
			return sizeRows[i].ID.String() < sizeRows[j].ID.String()
		})
		detail.Customization.Sizes = sizeOptionDTOs(sizeRows)

		crustRows, err := s.q.ListActiveCrusts(ctx)
		if err != nil {
			return ProductDetail{}, 0, s.internalError(ctx, "list_active_crusts", err)
		}
		sort.Slice(crustRows, func(i, j int) bool {
			if crustRows[i].SortOrder != crustRows[j].SortOrder {
				return crustRows[i].SortOrder < crustRows[j].SortOrder
			}
			return crustRows[i].ID.String() < crustRows[j].ID.String()
		})
		detail.Customization.Crusts = crustOptionDTOs(crustRows)

		// No product_toppings rows means every available topping is allowed
		// (D25/D82); otherwise the allow-list restricts the set.
		allowlist, err := s.q.ListProductToppingIDs(ctx, row.ID)
		if err != nil {
			return ProductDetail{}, 0, s.internalError(ctx, "list_product_topping_ids", err)
		}
		var toppingRows []sqlc.Topping
		if len(allowlist) == 0 {
			toppingRows, err = s.q.ListAvailableToppings(ctx)
		} else {
			toppingRows, err = s.q.ListProductAvailableToppings(ctx, row.ID)
		}
		if err != nil {
			return ProductDetail{}, 0, s.internalError(ctx, "list_product_toppings", err)
		}
		sortToppings(toppingRows)
		detail.Customization.Toppings = toppingDTOs(toppingRows)
		detail.AllowedToppingIDs = make([]string, 0, len(toppingRows))
		for _, topping := range toppingRows {
			detail.AllowedToppingIDs = append(detail.AllowedToppingIDs, topping.ID.String())
		}
	}

	version, err := s.catalogVersion(ctx)
	if err != nil {
		return ProductDetail{}, 0, err
	}
	return detail, version, nil
}

// Popular returns the ranked available popular products, optionally filtered
// by diet.
func (s *Service) Popular(ctx context.Context, diet string) ([]PopularItem, int64, error) {
	rows, err := s.q.ListCatalogProducts(ctx)
	if err != nil {
		return nil, 0, s.internalError(ctx, "list_catalog_products", err)
	}
	candidates := filterProducts(rows, func(p sqlc.Product) bool {
		if !p.IsAvailable || !p.IsPopular {
			return false
		}
		switch diet {
		case dietVeg:
			return p.IsVeg.Valid && p.IsVeg.Bool
		case dietNonVeg:
			return p.IsVeg.Valid && !p.IsVeg.Bool
		default:
			return true
		}
	})
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if ra, rb := popularRankOrMax(a), popularRankOrMax(b); ra != rb {
			return ra < rb
		}
		return compareBySortOrderThenName(a, b) < 0
	})

	items := make([]PopularItem, 0, len(candidates))
	for _, row := range candidates {
		tag := ""
		if row.PopularTag.Valid {
			tag = row.PopularTag.String
		}
		rank := 0
		if row.PopularRank.Valid {
			rank = int(row.PopularRank.Int32)
		}
		items = append(items, PopularItem{Rank: rank, Tag: tag, Product: productDTO(row)})
	}

	version, err := s.catalogVersion(ctx)
	if err != nil {
		return nil, 0, err
	}
	return items, version, nil
}

// Recommendations returns the deterministic recommended set (D45): popular
// items first by rank, then the rest by category type and sort order.
// Exclusions match either the product slug (exact) or its UUID
// (case-insensitive).
func (s *Service) Recommendations(ctx context.Context, exclude []string, limit int) ([]Product, int64, error) {
	rows, err := s.q.ListCatalogProducts(ctx)
	if err != nil {
		return nil, 0, s.internalError(ctx, "list_catalog_products", err)
	}
	candidates := make([]sqlc.Product, 0, len(rows))
	for _, row := range rows {
		if !row.IsAvailable || !row.IsRecommended {
			continue
		}
		if isExcluded(row, exclude) {
			continue
		}
		candidates = append(candidates, row)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return compareRecommendations(candidates[i], candidates[j]) < 0
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	dtos := make([]Product, 0, len(candidates))
	for _, row := range candidates {
		dtos = append(dtos, productDTO(row))
	}

	version, err := s.catalogVersion(ctx)
	if err != nil {
		return nil, 0, err
	}
	return dtos, version, nil
}

func isExcluded(row sqlc.Product, exclude []string) bool {
	for _, token := range exclude {
		if token == row.Slug {
			return true
		}
		if strings.EqualFold(token, row.ID.String()) {
			return true
		}
	}
	return false
}

func compareRecommendations(a, b sqlc.Product) int {
	if a.IsPopular != b.IsPopular {
		if a.IsPopular {
			return -1
		}
		return 1
	}
	if a.IsPopular && b.IsPopular {
		if ra, rb := popularRankOrMax(a), popularRankOrMax(b); ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
	}
	if a.CategoryType != b.CategoryType {
		if a.CategoryType < b.CategoryType {
			return -1
		}
		return 1
	}
	return compareBySortOrderThenName(a, b)
}

// Toppings returns every available topping in display order.
func (s *Service) Toppings(ctx context.Context) ([]Topping, int64, error) {
	rows, err := s.q.ListAvailableToppings(ctx)
	if err != nil {
		return nil, 0, s.internalError(ctx, "list_available_toppings", err)
	}
	sortToppings(rows)
	dtos := toppingDTOs(rows)
	version, err := s.catalogVersion(ctx)
	if err != nil {
		return nil, 0, err
	}
	return dtos, version, nil
}

// Options returns the global active size and crust pricing options.
func (s *Service) Options(ctx context.Context) (PricingOptions, int64, error) {
	sizeRows, err := s.q.ListActiveSizes(ctx)
	if err != nil {
		return PricingOptions{}, 0, s.internalError(ctx, "list_active_sizes", err)
	}
	sort.Slice(sizeRows, func(i, j int) bool {
		if sizeRows[i].SortOrder != sizeRows[j].SortOrder {
			return sizeRows[i].SortOrder < sizeRows[j].SortOrder
		}
		return sizeRows[i].ID.String() < sizeRows[j].ID.String()
	})
	crustRows, err := s.q.ListActiveCrusts(ctx)
	if err != nil {
		return PricingOptions{}, 0, s.internalError(ctx, "list_active_crusts", err)
	}
	sort.Slice(crustRows, func(i, j int) bool {
		if crustRows[i].SortOrder != crustRows[j].SortOrder {
			return crustRows[i].SortOrder < crustRows[j].SortOrder
		}
		return crustRows[i].ID.String() < crustRows[j].ID.String()
	})

	options := PricingOptions{
		Sizes:  sizeOptionDTOs(sizeRows),
		Crusts: crustOptionDTOs(crustRows),
	}
	version, err := s.catalogVersion(ctx)
	if err != nil {
		return PricingOptions{}, 0, err
	}
	return options, version, nil
}

func (s *Service) catalogVersion(ctx context.Context) (int64, error) {
	row, err := s.q.GetRestaurant(ctx)
	if err != nil {
		return 0, s.internalError(ctx, "catalog_version", err)
	}
	return row.CatalogVersion, nil
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII never reaches the logs.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "catalog operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "catalog operation failed", "scope", scope)
	}
	return &HTTPError{Status: 500, Code: response.CodeInternalError, Message: "internal server error"}
}

func sortToppings(rows []sqlc.Topping) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder < rows[j].SortOrder
		}
		if rows[i].Name != rows[j].Name {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].ID.String() < rows[j].ID.String()
	})
}

func sortProducts(rows []sqlc.Product, sortKey string) {
	switch sortKey {
	case sortPriceAsc:
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.BasePricePaise != b.BasePricePaise {
				return a.BasePricePaise < b.BasePricePaise
			}
			return compareProductNames(a, b) < 0
		})
	case sortPriceDesc:
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.BasePricePaise != b.BasePricePaise {
				return a.BasePricePaise > b.BasePricePaise
			}
			return compareProductNames(a, b) < 0
		})
	case sortName:
		sort.SliceStable(rows, func(i, j int) bool {
			return compareProductNames(rows[i], rows[j]) < 0
		})
	default: // sortPopular
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.IsPopular != b.IsPopular {
				return a.IsPopular
			}
			if a.IsPopular && b.IsPopular {
				if ra, rb := popularRankOrMax(a), popularRankOrMax(b); ra != rb {
					return ra < rb
				}
			}
			return compareBySortOrderThenName(a, b) < 0
		})
	}
}

func compareBySortOrderThenName(a, b sqlc.Product) int {
	if a.SortOrder != b.SortOrder {
		if a.SortOrder < b.SortOrder {
			return -1
		}
		return 1
	}
	return compareProductNames(a, b)
}

func compareProductNames(a, b sqlc.Product) int {
	if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
		return c
	}
	if c := strings.Compare(a.Name, b.Name); c != 0 {
		return c
	}
	return strings.Compare(a.ID.String(), b.ID.String())
}

func popularRankOrMax(p sqlc.Product) int {
	if p.PopularRank.Valid {
		return int(p.PopularRank.Int32)
	}
	return int(^uint(0) >> 1)
}
