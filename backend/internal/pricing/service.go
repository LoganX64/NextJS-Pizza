package pricing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// snapshotLoader loads a coherent snapshot for one quote evaluation.
type snapshotLoader func(ctx context.Context) (*Snapshot, error)

// Service loads pricing snapshots from PostgreSQL and applies the quote
// endpoint's HTTP error policy. Cart can reuse LoadSnapshot and the pure
// Snapshot methods without going through Service.Quote.
type Service struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	load   snapshotLoader
}

// NewService wires the pricing service. A nil logger falls back to
// slog.Default. The config and database pool are required.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool) (*Service, error) {
	if cfg == nil {
		return nil, errors.New("pricing: config is required")
	}
	if pool == nil {
		return nil, errors.New("pricing: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{cfg: cfg, logger: logger, pool: pool}
	s.load = func(ctx context.Context) (*Snapshot, error) {
		return LoadSnapshot(ctx, s.pool)
	}
	return s, nil
}

// LoadSnapshot reads one consistent snapshot of the restaurant pricing
// configuration, every product including soft-deleted rows, all size/crust
// rows including inactive ones, all toppings including unavailable ones and the
// product_toppings allow-lists. The queries run in a single read-only
// repeatable-read transaction so the snapshot is coherent across tables.
func (s *Service) LoadSnapshot(ctx context.Context) (*Snapshot, error) {
	if s == nil {
		return nil, errors.New("pricing: service is nil")
	}
	loader := s.load
	if loader == nil && s.pool != nil {
		loader = func(ctx context.Context) (*Snapshot, error) {
			return LoadSnapshot(ctx, s.pool)
		}
	}
	if loader == nil {
		return nil, errors.New("pricing: snapshot loader is not configured")
	}
	return loader(ctx)
}

// Quote validates and prices quote items for POST /api/v1/pricing/quote.
//
// Policy:
//   - fewer than 1 or more than MaxQuoteItems items -> 400 VALIDATION_ERROR
//     with detail field "items";
//   - any per-line validation issue (unknown refs, missing/forbidden options,
//     quantity out of range, topping count/allow-list violations) -> 400
//     VALIDATION_ERROR with every detail aggregated, taking precedence over
//     availability;
//   - any line whose product is unavailable or soft-deleted -> 409
//     PRODUCT_UNAVAILABLE with one detail per affected line index
//     ("items[i]", "product is unavailable"). The engine still computes those
//     lines, but the quote endpoint refuses to return them as a valid quote;
//   - unavailable toppings or inactive size/crust options do not fail the
//     request: the line is returned in the 200 quote with isAvailable=false and
//     unavailableReason (TOPPING_UNAVAILABLE / OPTION_UNAVAILABLE) and is
//     excluded from totals.
func (s *Service) Quote(ctx context.Context, items []LineInput) (Quote, error) {
	if len(items) < 1 || len(items) > MaxQuoteItems {
		return Quote{}, validationError(response.Detail{
			Field: "items",
			Issue: fmt.Sprintf("must contain between 1 and %d items", MaxQuoteItems),
		})
	}

	snapshot, err := s.LoadSnapshot(ctx)
	if err != nil {
		return Quote{}, s.internalError(ctx, "load_snapshot", err)
	}

	quote, err := snapshot.Quote(items)
	if err != nil {
		if validationErr, ok := AsValidationError(err); ok {
			return Quote{}, validationError(validationErr.Details...)
		}
		return Quote{}, s.internalError(ctx, "evaluate_quote", err)
	}

	var unavailable []response.Detail
	for i, line := range quote.Lines {
		if line.UnavailableReason != nil && *line.UnavailableReason == UnavailableProduct {
			unavailable = append(unavailable, response.Detail{
				Field: fmt.Sprintf("items[%d]", i),
				Issue: "product is unavailable",
			})
		}
	}
	if len(unavailable) > 0 {
		return Quote{}, &HTTPError{
			Status:  http.StatusConflict,
			Code:    response.CodeProductUnavailable,
			Message: "one or more products are unavailable",
			Details: unavailable,
		}
	}
	return quote, nil
}

// LoadSnapshot is the package-level snapshot loader used by Service and
// available to other packages (for example cart) that share the same pool.
func LoadSnapshot(ctx context.Context, pool *pgxpool.Pool) (*Snapshot, error) {
	if pool == nil {
		return nil, errors.New("pricing: database pool is required")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	snapshot, err := LoadSnapshotFromQueries(ctx, sqlc.New(tx))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// LoadSnapshotFromQueries loads a pricing snapshot using an existing sqlc
// handle (for example, inside an active checkout transaction).
func LoadSnapshotFromQueries(ctx context.Context, q *sqlc.Queries) (*Snapshot, error) {
	if q == nil {
		return nil, errors.New("pricing: queries are required")
	}

	restaurant, err := q.GetRestaurant(ctx)
	if err != nil {
		return nil, err
	}
	productRows, err := q.ListAllProductsIncludingDeleted(ctx)
	if err != nil {
		return nil, err
	}
	sizeRows, err := q.ListAllSizes(ctx)
	if err != nil {
		return nil, err
	}
	crustRows, err := q.ListAllCrusts(ctx)
	if err != nil {
		return nil, err
	}
	toppingRows, err := q.ListAllToppings(ctx)
	if err != nil {
		return nil, err
	}
	allowedRows, err := q.ListAllProductToppings(ctx)
	if err != nil {
		return nil, err
	}

	cfg := RestaurantConfig{
		Currency:                 restaurant.Currency,
		DeliveryFeePaise:         restaurant.DeliveryFeePaise,
		MinOrderPaise:            restaurant.MinOrderPaise,
		EstimatedDeliveryMinutes: int(restaurant.EstimatedDeliveryMinutes),
	}
	if restaurant.FreeDeliveryThresholdPaise.Valid {
		threshold := restaurant.FreeDeliveryThresholdPaise.Int64
		cfg.FreeDeliveryThresholdPaise = &threshold
	}

	products := make([]Product, 0, len(productRows))
	for _, row := range productRows {
		products = append(products, Product{
			ID:             row.ID,
			Slug:           row.Slug,
			Name:           row.Name,
			ImageURL:       row.ImageUrl,
			CategoryType:   row.CategoryType,
			BasePricePaise: row.BasePricePaise,
			IsAvailable:    row.IsAvailable,
			Deleted:        row.DeletedAt.Valid,
		})
	}

	sizes := make([]Size, 0, len(sizeRows))
	for _, row := range sizeRows {
		sizes = append(sizes, Size{
			Slug:            row.Slug,
			Label:           row.Label,
			PriceDeltaPaise: row.PriceDeltaPaise,
			IsActive:        row.IsActive,
		})
	}

	crusts := make([]Crust, 0, len(crustRows))
	for _, row := range crustRows {
		crusts = append(crusts, Crust{
			Slug:            row.Slug,
			Label:           row.Label,
			PriceDeltaPaise: row.PriceDeltaPaise,
			IsActive:        row.IsActive,
		})
	}

	toppings := make([]Topping, 0, len(toppingRows))
	for _, row := range toppingRows {
		var isVeg *bool
		if row.IsVeg.Valid {
			value := row.IsVeg.Bool
			isVeg = &value
		}
		toppings = append(toppings, Topping{
			ID:          row.ID,
			Slug:        row.Slug,
			Name:        row.Name,
			PricePaise:  row.PricePaise,
			IsVeg:       isVeg,
			IsAvailable: row.IsAvailable,
		})
	}

	allowed := make(map[uuid.UUID][]uuid.UUID)
	for _, row := range allowedRows {
		allowed[row.ProductID] = append(allowed[row.ProductID], row.ToppingID)
	}

	return NewSnapshot(cfg, products, sizes, crusts, toppings, allowed), nil
}

func (s *Service) log() *slog.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII and raw driver errors never reach the logs or the
// response.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.log()
	if err != nil {
		logger.ErrorContext(ctx, "pricing operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "pricing operation failed", "scope", scope)
	}
	return &HTTPError{Status: http.StatusInternalServerError, Code: response.CodeInternalError, Message: "internal server error"}
}
