// Package seed implements the idempotent catalog and bootstrap-admin seeder
// behind cmd/seed (plan.md T2.7, decisions D22-D27, D93).
package seed

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

const (
	// DemoCustomerEmail identifies the seeded demo customer and is unique.
	DemoCustomerEmail = "demo@pizzaiolo.local"
	demoCustomerName  = "Demo Customer"
	smokeCustomerName = "Smoke Test Customer"
	adminFullName     = "Pizzaiolo Admin"
)

// Catalog mirrors seeds/catalog.json (exported from client-ui/src/data/menu.ts).
type Catalog struct {
	Source       string        `json:"source"`
	Restaurant   Restaurant    `json:"restaurant"`
	OpeningHours []OpeningHour `json:"openingHours"`
	Sizes        []Size        `json:"sizes"`
	Crusts       []Crust       `json:"crusts"`
	Toppings     []Topping     `json:"toppings"`
	Categories   []Category    `json:"categories"`
	Products     []Product     `json:"products"`
}

// Restaurant is the single seeded restaurant and its storefront settings.
type Restaurant struct {
	Slug                       string            `json:"slug"`
	Name                       string            `json:"name"`
	Tagline                    string            `json:"tagline"`
	Description                string            `json:"description"`
	Phone                      string            `json:"phone"`
	Email                      string            `json:"email"`
	AddressLine1               string            `json:"addressLine1"`
	City                       string            `json:"city"`
	State                      string            `json:"state"`
	PostalCode                 string            `json:"postalCode"`
	Country                    string            `json:"country"`
	Currency                   string            `json:"currency"`
	Timezone                   string            `json:"timezone"`
	DeliveryFeePaise           int64             `json:"deliveryFeePaise"`
	FreeDeliveryThresholdPaise *int64            `json:"freeDeliveryThresholdPaise"`
	MinOrderPaise              int64             `json:"minOrderPaise"`
	EstimatedDeliveryMinutes   int32             `json:"estimatedDeliveryMinutes"`
	IsAcceptingOrders          bool              `json:"isAcceptingOrders"`
	TaxInclusive               bool              `json:"taxInclusive"`
	SocialLinks                map[string]string `json:"socialLinks"`
}

// OpeningHour is one weekly opening-hours row (0 = Sunday .. 6 = Saturday).
type OpeningHour struct {
	DayOfWeek int16   `json:"dayOfWeek"`
	IsClosed  bool    `json:"isClosed"`
	OpensAt   *string `json:"opensAt"`
	ClosesAt  *string `json:"closesAt"`
}

// Size is a fixed pizza size option.
type Size struct {
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int32  `json:"sortOrder"`
}

// Crust is a fixed pizza crust option.
type Crust struct {
	Slug            string `json:"slug"`
	Label           string `json:"label"`
	PriceDeltaPaise int64  `json:"priceDeltaPaise"`
	SortOrder       int32  `json:"sortOrder"`
}

// Topping is a seeded pizza topping. LegacyID is seed metadata only (D8).
type Topping struct {
	Slug       string  `json:"slug"`
	LegacyID   string  `json:"legacyId,omitempty"`
	Name       string  `json:"name"`
	ImageURL   *string `json:"imageUrl"`
	PricePaise int64   `json:"pricePaise"`
	IsVeg      *bool   `json:"isVeg"`
	SortOrder  int32   `json:"sortOrder"`
}

// Category is a dynamic or curated menu category.
type Category struct {
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	ImageURL     *string  `json:"imageUrl"`
	SortOrder    int32    `json:"sortOrder"`
	Kind         string   `json:"kind"`
	ProductSlugs []string `json:"productSlugs"`
}

// Product is a seeded menu product. Prices are integer paise (menu.ts × 100).
type Product struct {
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
	PopularRank        *int32  `json:"popularRank"`
	PopularTag         *string `json:"popularTag"`
	IsRecommended      bool    `json:"isRecommended"`
	RecommendationRank *int32  `json:"recommendationRank"`
	SortOrder          int32   `json:"sortOrder"`
}

// Result summarizes what a seed run created or found.
type Result struct {
	RestaurantID      uuid.UUID
	CatalogVersion    int64
	Products          int
	Categories        int
	Toppings          int
	Sizes             int
	Crusts            int
	OpeningHours      int
	AdminCreated      bool
	SmokeEnsured      bool
	DemoCustomerID    uuid.UUID
	DemoOrdersCreated int
	DemoOrdersSkipped int
}

// ParseCatalog decodes and validates the catalog JSON.
func ParseCatalog(data []byte) (*Catalog, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var catalog Catalog
	if err := dec.Decode(&catalog); err != nil {
		return nil, fmt.Errorf("decode catalog: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode catalog: unexpected trailing content")
	}
	if err := catalog.validate(); err != nil {
		return nil, fmt.Errorf("invalid catalog: %w", err)
	}
	return &catalog, nil
}

func (c *Catalog) validate() error {
	if strings.TrimSpace(c.Restaurant.Slug) == "" || strings.TrimSpace(c.Restaurant.Name) == "" {
		return errors.New("restaurant slug and name are required")
	}
	if strings.TrimSpace(c.Restaurant.Timezone) == "" {
		return errors.New("restaurant timezone is required")
	}
	if len(c.Products) == 0 {
		return errors.New("at least one product is required")
	}
	if len(c.Categories) == 0 {
		return errors.New("at least one category is required")
	}
	if len(c.Sizes) == 0 || len(c.Crusts) == 0 || len(c.Toppings) == 0 {
		return errors.New("sizes, crusts and toppings are required")
	}
	if len(c.OpeningHours) != 7 {
		return fmt.Errorf("openingHours must have 7 entries, got %d", len(c.OpeningHours))
	}

	days := map[int16]bool{}
	for _, h := range c.OpeningHours {
		if h.DayOfWeek < 0 || h.DayOfWeek > 6 {
			return fmt.Errorf("openingHours dayOfWeek %d out of range", h.DayOfWeek)
		}
		if days[h.DayOfWeek] {
			return fmt.Errorf("openingHours duplicates day %d", h.DayOfWeek)
		}
		days[h.DayOfWeek] = true
		if h.IsClosed {
			if h.OpensAt != nil || h.ClosesAt != nil {
				return fmt.Errorf("openingHours day %d is closed but has times", h.DayOfWeek)
			}
			continue
		}
		if h.OpensAt == nil || h.ClosesAt == nil {
			return fmt.Errorf("openingHours day %d is open but is missing times", h.DayOfWeek)
		}
		opens, err := parseTimeOfDay(*h.OpensAt)
		if err != nil {
			return fmt.Errorf("openingHours day %d opensAt: %w", h.DayOfWeek, err)
		}
		closes, err := parseTimeOfDay(*h.ClosesAt)
		if err != nil {
			return fmt.Errorf("openingHours day %d closesAt: %w", h.DayOfWeek, err)
		}
		if opens == closes {
			return fmt.Errorf("openingHours day %d has equal open and close times", h.DayOfWeek)
		}
	}

	if err := checkUnique("category slug", len(c.Categories), func(i int) string { return c.Categories[i].Slug }); err != nil {
		return err
	}
	if err := checkUnique("product slug", len(c.Products), func(i int) string { return c.Products[i].Slug }); err != nil {
		return err
	}
	if err := checkUnique("size slug", len(c.Sizes), func(i int) string { return c.Sizes[i].Slug }); err != nil {
		return err
	}
	if err := checkUnique("crust slug", len(c.Crusts), func(i int) string { return c.Crusts[i].Slug }); err != nil {
		return err
	}
	if err := checkUnique("topping slug", len(c.Toppings), func(i int) string { return c.Toppings[i].Slug }); err != nil {
		return err
	}

	products := make(map[string]Product, len(c.Products))
	popularRanks := map[int32]bool{}
	recommendationRanks := map[int32]bool{}
	for _, p := range c.Products {
		products[p.Slug] = p
		if strings.TrimSpace(p.Slug) == "" || strings.TrimSpace(p.Name) == "" || p.ImageURL == "" {
			return fmt.Errorf("product %q is missing slug, name or imageUrl", p.Slug)
		}
		if p.BasePricePaise < 0 {
			return fmt.Errorf("product %q has negative basePricePaise", p.Slug)
		}
		switch p.CategoryType {
		case "pizza":
			if p.IsVeg == nil || p.Shape == nil {
				return fmt.Errorf("pizza %q requires isVeg and shape", p.Slug)
			}
			if *p.Shape != "round" && *p.Shape != "square" {
				return fmt.Errorf("pizza %q has invalid shape %q", p.Slug, *p.Shape)
			}
		case "beverage", "side", "dessert":
			if p.Shape != nil {
				return fmt.Errorf("non-pizza %q must not have shape", p.Slug)
			}
		default:
			return fmt.Errorf("product %q has invalid categoryType %q", p.Slug, p.CategoryType)
		}
		if p.IsPopular {
			if p.PopularRank == nil || *p.PopularRank < 1 {
				return fmt.Errorf("popular product %q requires popularRank >= 1", p.Slug)
			}
			if popularRanks[*p.PopularRank] {
				return fmt.Errorf("duplicate popularRank %d", *p.PopularRank)
			}
			popularRanks[*p.PopularRank] = true
		} else if p.PopularRank != nil {
			return fmt.Errorf("non-popular product %q must not have popularRank", p.Slug)
		}
		if p.IsRecommended {
			if p.RecommendationRank == nil || *p.RecommendationRank < 1 {
				return fmt.Errorf("recommended product %q requires recommendationRank >= 1", p.Slug)
			}
			if recommendationRanks[*p.RecommendationRank] {
				return fmt.Errorf("duplicate recommendationRank %d", *p.RecommendationRank)
			}
			recommendationRanks[*p.RecommendationRank] = true
		} else if p.RecommendationRank != nil {
			return fmt.Errorf("non-recommended product %q must not have recommendationRank", p.Slug)
		}
	}

	for _, cat := range c.Categories {
		switch cat.Kind {
		case "dynamic":
			if len(cat.ProductSlugs) > 0 {
				return fmt.Errorf("dynamic category %q must not have productSlugs", cat.Slug)
			}
		case "curated":
			for _, slug := range cat.ProductSlugs {
				if _, ok := products[slug]; !ok {
					return fmt.Errorf("category %q references unknown product %q", cat.Slug, slug)
				}
			}
		default:
			return fmt.Errorf("category %q has invalid kind %q", cat.Slug, cat.Kind)
		}
	}
	return nil
}

func checkUnique(label string, n int, key func(int) string) error {
	seen := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		k := key(i)
		if k == "" {
			return fmt.Errorf("%s must not be empty", label)
		}
		if seen[k] {
			return fmt.Errorf("duplicate %s %q", label, k)
		}
		seen[k] = true
	}
	return nil
}

func parseTimeOfDay(raw string) (pgtype.Time, error) {
	if len(raw) != 5 || raw[2] != ':' {
		return pgtype.Time{}, fmt.Errorf("time %q must be HH:MM", raw)
	}
	for i := 0; i < len(raw); i++ {
		if i == 2 {
			continue
		}
		if raw[i] < '0' || raw[i] > '9' {
			return pgtype.Time{}, fmt.Errorf("time %q must be HH:MM", raw)
		}
	}
	t, err := time.Parse("15:04", raw)
	if err != nil {
		return pgtype.Time{}, fmt.Errorf("time %q must be HH:MM: %w", raw, err)
	}
	micros := (int64(t.Hour())*3600 + int64(t.Minute())*60) * 1_000_000
	return pgtype.Time{Microseconds: micros, Valid: true}, nil
}

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate UUID v7: %w", err)
	}
	return id, nil
}

// Run seeds the catalog and configured accounts transactionally and
// idempotently. Re-running updates catalog rows in place (stable IDs by slug)
// and never overwrites an existing admin password or role.
func Run(ctx context.Context, pool *pgxpool.Pool, cfg *config.Config, logger *slog.Logger) (*Result, error) {
	if pool == nil {
		return nil, errors.New("seed: nil database pool")
	}
	if cfg == nil {
		return nil, errors.New("seed: nil config")
	}
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.AppEnv == config.EnvProduction {
		if cfg.SeedDemoData {
			return nil, errors.New("seed: demo data is not allowed when APP_ENV=production")
		}
		if cfg.SmokeEmail != "" || cfg.SmokePassword != "" {
			return nil, errors.New("seed: smoke customer is not allowed when APP_ENV=production")
		}
	}
	if (cfg.SmokeEmail == "") != (cfg.SmokePassword == "") {
		return nil, errors.New("seed: SMOKE_EMAIL and SMOKE_PASSWORD must be set together")
	}
	if strings.TrimSpace(cfg.AdminEmail) == "" || cfg.AdminPassword == "" {
		return nil, errors.New("seed: ADMIN_EMAIL and ADMIN_PASSWORD are required")
	}

	catalog, err := ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		return nil, err
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin seed transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	result, err := seedTx(ctx, tx, cfg, catalog, logger)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit seed transaction: %w", err)
	}
	logger.Info("seed complete",
		"products", result.Products,
		"categories", result.Categories,
		"toppings", result.Toppings,
		"sizes", result.Sizes,
		"crusts", result.Crusts,
		"openingHours", result.OpeningHours,
		"catalogVersion", result.CatalogVersion,
		"adminCreated", result.AdminCreated,
		"smokeEnsured", result.SmokeEnsured,
		"demoOrdersCreated", result.DemoOrdersCreated,
		"demoOrdersSkipped", result.DemoOrdersSkipped,
	)
	return result, nil
}

func seedTx(ctx context.Context, tx pgx.Tx, cfg *config.Config, catalog *Catalog, logger *slog.Logger) (*Result, error) {
	q := sqlc.New(tx)
	result := &Result{
		Products:     len(catalog.Products),
		Categories:   len(catalog.Categories),
		Toppings:     len(catalog.Toppings),
		Sizes:        len(catalog.Sizes),
		Crusts:       len(catalog.Crusts),
		OpeningHours: len(catalog.OpeningHours),
	}

	restaurant, err := seedRestaurant(ctx, q, catalog.Restaurant)
	if err != nil {
		return nil, err
	}
	result.RestaurantID = restaurant.ID
	result.CatalogVersion = restaurant.CatalogVersion

	for _, h := range catalog.OpeningHours {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		params := sqlc.SeedUpsertOpeningHourParams{
			ID:           id,
			RestaurantID: restaurant.ID,
			DayOfWeek:    h.DayOfWeek,
			IsClosed:     h.IsClosed,
		}
		if !h.IsClosed {
			opens, err := parseTimeOfDay(*h.OpensAt)
			if err != nil {
				return nil, err
			}
			closes, err := parseTimeOfDay(*h.ClosesAt)
			if err != nil {
				return nil, err
			}
			params.OpensAt = opens
			params.ClosesAt = closes
		}
		if err := q.SeedUpsertOpeningHour(ctx, params); err != nil {
			return nil, fmt.Errorf("seed opening hours day %d: %w", h.DayOfWeek, err)
		}
	}

	for _, s := range catalog.Sizes {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		if err := q.SeedUpsertSize(ctx, sqlc.SeedUpsertSizeParams{
			ID:              id,
			Slug:            s.Slug,
			Label:           s.Label,
			PriceDeltaPaise: s.PriceDeltaPaise,
			SortOrder:       s.SortOrder,
			IsActive:        true,
		}); err != nil {
			return nil, fmt.Errorf("seed size %q: %w", s.Slug, err)
		}
	}

	for _, c := range catalog.Crusts {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		if err := q.SeedUpsertCrust(ctx, sqlc.SeedUpsertCrustParams{
			ID:              id,
			Slug:            c.Slug,
			Label:           c.Label,
			PriceDeltaPaise: c.PriceDeltaPaise,
			SortOrder:       c.SortOrder,
			IsActive:        true,
		}); err != nil {
			return nil, fmt.Errorf("seed crust %q: %w", c.Slug, err)
		}
	}

	categoryIDs := make(map[string]uuid.UUID, len(catalog.Categories))
	for _, c := range catalog.Categories {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		categoryID, err := q.SeedUpsertCategory(ctx, sqlc.SeedUpsertCategoryParams{
			ID:        id,
			Slug:      c.Slug,
			Name:      c.Name,
			ImageUrl:  nullableText(c.ImageURL),
			SortOrder: c.SortOrder,
			IsActive:  true,
			Kind:      c.Kind,
		})
		if err != nil {
			return nil, fmt.Errorf("seed category %q: %w", c.Slug, err)
		}
		categoryIDs[c.Slug] = categoryID
	}

	productIDs := make(map[string]uuid.UUID, len(catalog.Products))
	for _, p := range catalog.Products {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		productID, err := q.SeedUpsertProduct(ctx, sqlc.SeedUpsertProductParams{
			ID:                 id,
			Slug:               p.Slug,
			Name:               p.Name,
			Description:        p.Description,
			ImageUrl:           p.ImageURL,
			CategoryType:       p.CategoryType,
			BasePricePaise:     p.BasePricePaise,
			IsVeg:              nullableBool(p.IsVeg),
			Shape:              nullableText(p.Shape),
			IsAvailable:        p.IsAvailable,
			IsPopular:          p.IsPopular,
			PopularRank:        nullableInt4(p.PopularRank),
			PopularTag:         nullableText(p.PopularTag),
			IsRecommended:      p.IsRecommended,
			RecommendationRank: nullableInt4(p.RecommendationRank),
			SortOrder:          p.SortOrder,
		})
		if err != nil {
			return nil, fmt.Errorf("seed product %q: %w", p.Slug, err)
		}
		productIDs[p.Slug] = productID
	}

	for _, c := range catalog.Categories {
		categoryID := categoryIDs[c.Slug]
		if err := q.SeedClearCategoryProducts(ctx, categoryID); err != nil {
			return nil, fmt.Errorf("clear category %q products: %w", c.Slug, err)
		}
		for i, slug := range c.ProductSlugs {
			productID, ok := productIDs[slug]
			if !ok {
				return nil, fmt.Errorf("category %q references unknown product %q", c.Slug, slug)
			}
			if err := q.SeedAddCategoryProduct(ctx, sqlc.SeedAddCategoryProductParams{
				ProductID:  productID,
				CategoryID: categoryID,
				SortOrder:  int32(i),
			}); err != nil {
				return nil, fmt.Errorf("seed category %q product %q: %w", c.Slug, slug, err)
			}
		}
	}

	for _, t := range catalog.Toppings {
		id, err := newID()
		if err != nil {
			return nil, err
		}
		if err := q.SeedUpsertTopping(ctx, sqlc.SeedUpsertToppingParams{
			ID:          id,
			Slug:        t.Slug,
			Name:        t.Name,
			ImageUrl:    nullableText(t.ImageURL),
			PricePaise:  t.PricePaise,
			IsVeg:       nullableBool(t.IsVeg),
			IsAvailable: true,
			SortOrder:   t.SortOrder,
		}); err != nil {
			return nil, fmt.Errorf("seed topping %q: %w", t.Slug, err)
		}
	}

	now := time.Now().UTC()
	adminCreated, err := seedAdmin(ctx, q, cfg, now, logger)
	if err != nil {
		return nil, err
	}
	result.AdminCreated = adminCreated

	if cfg.SmokeEmail != "" {
		if err := seedSmokeCustomer(ctx, q, cfg, now, logger); err != nil {
			return nil, err
		}
		result.SmokeEnsured = true
	}

	if cfg.SeedDemoData {
		demoCustomerID, created, skipped, err := seedDemoData(ctx, q, catalog, productIDs, now)
		if err != nil {
			return nil, err
		}
		result.DemoCustomerID = demoCustomerID
		result.DemoOrdersCreated = created
		result.DemoOrdersSkipped = skipped
	}

	return result, nil
}

func seedRestaurant(ctx context.Context, q *sqlc.Queries, r Restaurant) (sqlc.SeedUpsertRestaurantRow, error) {
	id, err := newID()
	if err != nil {
		return sqlc.SeedUpsertRestaurantRow{}, err
	}
	social := r.SocialLinks
	if social == nil {
		social = map[string]string{}
	}
	socialJSON, err := json.Marshal(social)
	if err != nil {
		return sqlc.SeedUpsertRestaurantRow{}, fmt.Errorf("marshal social links: %w", err)
	}
	var threshold pgtype.Int8
	if r.FreeDeliveryThresholdPaise != nil {
		threshold = pgtype.Int8{Int64: *r.FreeDeliveryThresholdPaise, Valid: true}
	}
	row, err := q.SeedUpsertRestaurant(ctx, sqlc.SeedUpsertRestaurantParams{
		ID:                         id,
		Slug:                       r.Slug,
		Name:                       r.Name,
		Tagline:                    r.Tagline,
		Description:                r.Description,
		Phone:                      r.Phone,
		Email:                      r.Email,
		AddressLine1:               r.AddressLine1,
		City:                       r.City,
		State:                      r.State,
		PostalCode:                 r.PostalCode,
		Country:                    r.Country,
		Currency:                   r.Currency,
		Timezone:                   r.Timezone,
		DeliveryFeePaise:           r.DeliveryFeePaise,
		FreeDeliveryThresholdPaise: threshold,
		MinOrderPaise:              r.MinOrderPaise,
		EstimatedDeliveryMinutes:   r.EstimatedDeliveryMinutes,
		IsAcceptingOrders:          r.IsAcceptingOrders,
		TaxInclusive:               r.TaxInclusive,
		SocialLinks:                socialJSON,
	})
	if err != nil {
		return sqlc.SeedUpsertRestaurantRow{}, fmt.Errorf("seed restaurant %q: %w", r.Slug, err)
	}
	return row, nil
}

func seedAdmin(ctx context.Context, q *sqlc.Queries, cfg *config.Config, now time.Time, logger *slog.Logger) (bool, error) {
	existing, err := q.GetUserByEmail(ctx, cfg.AdminEmail)
	if err == nil {
		logger.Warn("admin user already exists; leaving role and password unchanged", "user_id", existing.ID.String())
		return false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("look up admin user: %w", err)
	}
	hash, err := auth.HashPassword(cfg.AdminPassword)
	if err != nil {
		return false, fmt.Errorf("hash admin password: %w", err)
	}
	id, err := newID()
	if err != nil {
		return false, err
	}
	if _, err := q.CreateUser(ctx, newUserParams(id, cfg.AdminEmail, hash, adminFullName, "admin", now)); err != nil {
		return false, fmt.Errorf("create admin user: %w", err)
	}
	logger.Info("admin user created", "user_id", id.String())
	return true, nil
}

func seedSmokeCustomer(ctx context.Context, q *sqlc.Queries, cfg *config.Config, now time.Time, logger *slog.Logger) error {
	hash, err := auth.HashPassword(cfg.SmokePassword)
	if err != nil {
		return fmt.Errorf("hash smoke customer password: %w", err)
	}
	existing, err := q.GetUserByEmail(ctx, cfg.SmokeEmail)
	if err == nil {
		if _, err := q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: existing.ID, PasswordHash: hash}); err != nil {
			return fmt.Errorf("update smoke customer password: %w", err)
		}
		if _, err := q.SetUserEmailVerified(ctx, existing.ID); err != nil {
			return fmt.Errorf("verify smoke customer email: %w", err)
		}
		logger.Info("smoke customer ensured", "user_id", existing.ID.String())
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("look up smoke customer: %w", err)
	}
	id, err := newID()
	if err != nil {
		return err
	}
	if _, err := q.CreateUser(ctx, newUserParams(id, cfg.SmokeEmail, hash, smokeCustomerName, "customer", now)); err != nil {
		return fmt.Errorf("create smoke customer: %w", err)
	}
	logger.Info("smoke customer created", "user_id", id.String())
	return nil
}

func newUserParams(id uuid.UUID, email, passwordHash, fullName, role string, now time.Time) sqlc.CreateUserParams {
	return sqlc.CreateUserParams{
		ID:                   id,
		Email:                email,
		PasswordHash:         passwordHash,
		FullName:             fullName,
		AvatarKey:            "neutral-default",
		Role:                 role,
		EmailVerifiedAt:      pgtype.Timestamptz{Time: now, Valid: true},
		IsBlocked:            false,
		Language:             "english",
		NotificationsEnabled: true,
	}
}

func nullableText(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func nullableBool(v *bool) pgtype.Bool {
	if v == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *v, Valid: true}
}

func nullableInt4(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}

// --- Demo customer and orders ------------------------------------------------

type demoOrderLine struct {
	productSlug  string
	sizeSlug     string
	crustSlug    string
	toppingSlugs []string
	quantity     int32
}

type demoOrderSpec struct {
	orderNumber string
	status      string
	placedAt    time.Time
	confirmedAt time.Time
	deliveredAt time.Time // zero unless delivered
	lines       []demoOrderLine
}

type toppingSnapshot struct {
	ID         uuid.UUID `json:"id"`
	Slug       string    `json:"slug"`
	Name       string    `json:"name"`
	PricePaise int64     `json:"pricePaise"`
	IsVeg      *bool     `json:"isVeg"`
}

type addressSnapshot struct {
	RecipientName string  `json:"recipientName"`
	Phone         string  `json:"phone"`
	Line1         string  `json:"line1"`
	Line2         *string `json:"line2"`
	City          string  `json:"city"`
	State         string  `json:"state"`
	PostalCode    string  `json:"postalCode"`
	Country       string  `json:"country"`
}

func seedDemoData(ctx context.Context, q *sqlc.Queries, catalog *Catalog, productIDs map[string]uuid.UUID, now time.Time) (uuid.UUID, int, int, error) {
	demoUserID, err := ensureDemoCustomer(ctx, q, now)
	if err != nil {
		return uuid.Nil, 0, 0, err
	}

	toppingsBySlug := make(map[string]sqlc.Topping, len(catalog.Toppings))
	for _, t := range catalog.Toppings {
		row, err := q.GetToppingBySlug(ctx, t.Slug)
		if err != nil {
			return uuid.Nil, 0, 0, fmt.Errorf("load seeded topping %q: %w", t.Slug, err)
		}
		toppingsBySlug[t.Slug] = row
	}

	products := make(map[string]Product, len(catalog.Products))
	for _, p := range catalog.Products {
		products[p.Slug] = p
	}
	sizes := make(map[string]Size, len(catalog.Sizes))
	for _, s := range catalog.Sizes {
		sizes[s.Slug] = s
	}
	crusts := make(map[string]Crust, len(catalog.Crusts))
	for _, c := range catalog.Crusts {
		crusts[c.Slug] = c
	}

	addressJSON, err := json.Marshal(addressSnapshot{
		RecipientName: demoCustomerName,
		Phone:         catalog.Restaurant.Phone,
		Line1:         catalog.Restaurant.AddressLine1,
		City:          catalog.Restaurant.City,
		State:         catalog.Restaurant.State,
		PostalCode:    catalog.Restaurant.PostalCode,
		Country:       catalog.Restaurant.Country,
	})
	if err != nil {
		return uuid.Nil, 0, 0, fmt.Errorf("marshal demo address snapshot: %w", err)
	}

	ist := time.FixedZone("IST", 5*3600+30*60)
	specs := []demoOrderSpec{
		{
			orderNumber: "PZ20261125-001",
			status:      "delivered",
			placedAt:    time.Date(2026, 11, 25, 13, 12, 0, 0, ist),
			confirmedAt: time.Date(2026, 11, 25, 13, 17, 0, 0, ist),
			deliveredAt: time.Date(2026, 11, 25, 14, 5, 0, 0, ist),
			lines: []demoOrderLine{{
				productSlug: "pepperoni",
				sizeSlug:    "small",
				crustSlug:   "thin",
				quantity:    1,
			}},
		},
		{
			orderNumber: "PZ20261128-002",
			status:      "delivered",
			placedAt:    time.Date(2026, 11, 28, 19, 20, 0, 0, ist),
			confirmedAt: time.Date(2026, 11, 28, 19, 25, 0, 0, ist),
			deliveredAt: time.Date(2026, 11, 28, 20, 15, 0, 0, ist),
			lines: []demoOrderLine{{
				productSlug: "margherita",
				sizeSlug:    "large",
				crustSlug:   "thin",
				quantity:    1,
			}},
		},
		{
			orderNumber: "PZ20261201-001",
			status:      "out_for_delivery",
			placedAt:    time.Date(2026, 12, 1, 12, 45, 0, 0, ist),
			confirmedAt: time.Date(2026, 12, 1, 12, 50, 0, 0, ist),
			lines: []demoOrderLine{
				{
					productSlug:  "farmhouse",
					sizeSlug:     "medium",
					crustSlug:    "thin",
					toppingSlugs: []string{"cheese"},
					quantity:     1,
				},
				{
					productSlug: "pepsi",
					quantity:    1,
				},
			},
		},
	}

	created := 0
	skipped := 0
	for _, spec := range specs {
		_, err := q.GetOrderByNumber(ctx, spec.orderNumber)
		if err == nil {
			skipped++
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return demoUserID, created, skipped, fmt.Errorf("look up demo order %q: %w", spec.orderNumber, err)
		}

		built := make([]sqlc.CreateOrderItemParams, 0, len(spec.lines))
		var subtotal int64
		for _, line := range spec.lines {
			product, ok := products[line.productSlug]
			if !ok {
				return demoUserID, created, skipped, fmt.Errorf("demo order %q references unknown product %q", spec.orderNumber, line.productSlug)
			}
			if !product.IsAvailable {
				return demoUserID, created, skipped, fmt.Errorf("demo order %q references unavailable product %q", spec.orderNumber, line.productSlug)
			}

			var sizeRow *Size
			var crustRow *Crust
			var sizeDelta, crustDelta int64
			snaps := make([]toppingSnapshot, 0, len(line.toppingSlugs))
			var toppingTotal int64

			if product.CategoryType == "pizza" {
				s, ok := sizes[line.sizeSlug]
				if !ok {
					return demoUserID, created, skipped, fmt.Errorf("demo order %q references unknown size %q", spec.orderNumber, line.sizeSlug)
				}
				c, ok := crusts[line.crustSlug]
				if !ok {
					return demoUserID, created, skipped, fmt.Errorf("demo order %q references unknown crust %q", spec.orderNumber, line.crustSlug)
				}
				sizeRow, crustRow = &s, &c
				sizeDelta, crustDelta = s.PriceDeltaPaise, c.PriceDeltaPaise
				for _, slug := range line.toppingSlugs {
					t, ok := toppingsBySlug[slug]
					if !ok {
						return demoUserID, created, skipped, fmt.Errorf("demo order %q references unknown topping %q", spec.orderNumber, slug)
					}
					if !t.IsAvailable {
						return demoUserID, created, skipped, fmt.Errorf("demo order %q references unavailable topping %q", spec.orderNumber, slug)
					}
					snaps = append(snaps, toppingSnapshot{
						ID:         t.ID,
						Slug:       t.Slug,
						Name:       t.Name,
						PricePaise: t.PricePaise,
						IsVeg:      boolPtrFromPg(t.IsVeg),
					})
					toppingTotal += t.PricePaise
				}
			} else if line.sizeSlug != "" || line.crustSlug != "" || len(line.toppingSlugs) > 0 {
				return demoUserID, created, skipped, fmt.Errorf("demo order %q non-pizza line %q must not have size, crust or toppings", spec.orderNumber, line.productSlug)
			}

			unitPrice := product.BasePricePaise + sizeDelta + crustDelta + toppingTotal
			lineTotal := unitPrice * int64(line.quantity)
			subtotal += lineTotal

			toppingsJSON, err := json.Marshal(snaps)
			if err != nil {
				return demoUserID, created, skipped, fmt.Errorf("marshal toppings snapshot: %w", err)
			}
			item := sqlc.CreateOrderItemParams{
				ProductID:        uuid.NullUUID{UUID: productIDs[line.productSlug], Valid: true},
				ProductSlug:      product.Slug,
				NameSnapshot:     product.Name,
				ImageSnapshot:    product.ImageURL,
				CategorySnapshot: product.CategoryType,
				IsVegSnapshot:    nullableBool(product.IsVeg),
				BasePricePaise:   product.BasePricePaise,
				ToppingsSnapshot: toppingsJSON,
				UnitPricePaise:   unitPrice,
				Quantity:         line.quantity,
				LineTotalPaise:   lineTotal,
			}
			if sizeRow != nil {
				item.SizeSlug = pgtype.Text{String: sizeRow.Slug, Valid: true}
				item.SizeLabel = pgtype.Text{String: sizeRow.Label, Valid: true}
				item.SizeDeltaPaise = sizeRow.PriceDeltaPaise
			}
			if crustRow != nil {
				item.CrustSlug = pgtype.Text{String: crustRow.Slug, Valid: true}
				item.CrustLabel = pgtype.Text{String: crustRow.Label, Valid: true}
				item.CrustDeltaPaise = crustRow.PriceDeltaPaise
			}
			built = append(built, item)
		}

		var deliveryFee int64
		if catalog.Restaurant.FreeDeliveryThresholdPaise == nil || subtotal < *catalog.Restaurant.FreeDeliveryThresholdPaise {
			deliveryFee = catalog.Restaurant.DeliveryFeePaise
		}
		total := subtotal + deliveryFee

		orderID, err := newID()
		if err != nil {
			return demoUserID, created, skipped, err
		}
		placedAt := pgtype.Timestamptz{Time: spec.placedAt, Valid: true}
		confirmedAt := pgtype.Timestamptz{Time: spec.confirmedAt, Valid: true}
		estimatedDeliveryAt := pgtype.Timestamptz{
			Time:  spec.placedAt.Add(time.Duration(catalog.Restaurant.EstimatedDeliveryMinutes) * time.Minute),
			Valid: true,
		}
		var deliveredAt pgtype.Timestamptz
		if !spec.deliveredAt.IsZero() {
			deliveredAt = pgtype.Timestamptz{Time: spec.deliveredAt, Valid: true}
		}

		if _, err := q.CreateOrder(ctx, sqlc.CreateOrderParams{
			ID:                  orderID,
			OrderNumber:         spec.orderNumber,
			UserID:              demoUserID,
			Status:              spec.status,
			PaymentStatus:       "paid",
			PaymentMethod:       "online",
			AddressSnapshot:     addressJSON,
			SubtotalPaise:       subtotal,
			DeliveryFeePaise:    deliveryFee,
			DiscountPaise:       0,
			TaxPaise:            0,
			TotalPaise:          total,
			Currency:            catalog.Restaurant.Currency,
			PlacedAt:            placedAt,
			ConfirmedAt:         confirmedAt,
			EstimatedDeliveryAt: estimatedDeliveryAt,
			DeliveredAt:         deliveredAt,
		}); err != nil {
			return demoUserID, created, skipped, fmt.Errorf("create demo order %q: %w", spec.orderNumber, err)
		}

		for i := range built {
			itemID, err := newID()
			if err != nil {
				return demoUserID, created, skipped, err
			}
			built[i].ID = itemID
			built[i].OrderID = orderID
			if _, err := q.CreateOrderItem(ctx, built[i]); err != nil {
				return demoUserID, created, skipped, fmt.Errorf("create demo order %q item: %w", spec.orderNumber, err)
			}
		}

		history := []struct {
			from string
			to   string
		}{
			{"", "placed"},
			{"placed", "confirmed"},
			{"confirmed", "preparing"},
			{"preparing", "out_for_delivery"},
		}
		if spec.status == "delivered" {
			history = append(history, struct {
				from string
				to   string
			}{"out_for_delivery", "delivered"})
		}
		for _, h := range history {
			historyID, err := newID()
			if err != nil {
				return demoUserID, created, skipped, err
			}
			from := pgtype.Text{}
			if h.from != "" {
				from = pgtype.Text{String: h.from, Valid: true}
			}
			if _, err := q.AddOrderStatusHistory(ctx, sqlc.AddOrderStatusHistoryParams{
				ID:         historyID,
				OrderID:    orderID,
				FromStatus: from,
				ToStatus:   h.to,
			}); err != nil {
				return demoUserID, created, skipped, fmt.Errorf("create demo order %q status history: %w", spec.orderNumber, err)
			}
		}

		paymentID, err := newID()
		if err != nil {
			return demoUserID, created, skipped, err
		}
		providerPaymentID, err := newID()
		if err != nil {
			return demoUserID, created, skipped, err
		}
		rawResponse := []byte(fmt.Sprintf(`{"seeded":true,"orderNumber":%q}`, spec.orderNumber))
		if _, err := q.CreatePayment(ctx, sqlc.CreatePaymentParams{
			ID:                paymentID,
			OrderID:           orderID,
			Provider:          "mock",
			ProviderOrderID:   pgtype.Text{String: "mock_order_" + paymentID.String(), Valid: true},
			ProviderPaymentID: pgtype.Text{String: "mock_pay_" + providerPaymentID.String(), Valid: true},
			ProviderSignature: pgtype.Text{String: "seeded", Valid: true},
			AmountPaise:       total,
			Currency:          catalog.Restaurant.Currency,
			Status:            "captured",
			Method:            pgtype.Text{String: "online", Valid: true},
			RawResponse:       rawResponse,
		}); err != nil {
			return demoUserID, created, skipped, fmt.Errorf("create demo order %q payment: %w", spec.orderNumber, err)
		}
		created++
	}
	return demoUserID, created, skipped, nil
}

func ensureDemoCustomer(ctx context.Context, q *sqlc.Queries, now time.Time) (uuid.UUID, error) {
	existing, err := q.GetUserByEmail(ctx, DemoCustomerEmail)
	if err == nil {
		if _, err := q.SetUserEmailVerified(ctx, existing.ID); err != nil {
			return uuid.Nil, fmt.Errorf("verify demo customer email: %w", err)
		}
		return existing.ID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("look up demo customer: %w", err)
	}
	randomPassword, err := randomSecret()
	if err != nil {
		return uuid.Nil, err
	}
	hash, err := auth.HashPassword(randomPassword)
	if err != nil {
		return uuid.Nil, fmt.Errorf("hash demo customer password: %w", err)
	}
	id, err := newID()
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := q.CreateUser(ctx, newUserParams(id, DemoCustomerEmail, hash, demoCustomerName, "customer", now)); err != nil {
		return uuid.Nil, fmt.Errorf("create demo customer: %w", err)
	}
	return id, nil
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func boolPtrFromPg(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Bool
	return &b
}
