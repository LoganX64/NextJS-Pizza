package cart

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Service implements the authenticated server cart. Prices and availability
// are always recomputed from one pricing snapshot per request.
type Service struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	q      *sqlc.Queries
	load   func(context.Context) (*pricing.Snapshot, error)
}

// NewService wires the cart service. A nil logger falls back to
// slog.Default; a nil database pool is an error. Configuration is accepted for
// symmetry with the other services and may be nil.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool) (*Service, error) {
	if pool == nil {
		return nil, errors.New("cart: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		cfg:    cfg,
		logger: logger,
		pool:   pool,
		q:      sqlc.New(pool),
	}
	s.load = func(ctx context.Context) (*pricing.Snapshot, error) {
		return pricing.LoadSnapshot(ctx, pool)
	}
	return s, nil
}

// Get returns the caller's cart with prices recomputed from the current
// snapshot. It never creates a cart: an absent cart returns id null with empty
// arrays and snapshot totals.
func (s *Service) Get(ctx context.Context, userID uuid.UUID) (Cart, error) {
	snapshot, err := s.loadSnapshot(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "get_load_snapshot", err)
	}
	cartRow, err := s.q.GetCartByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.buildCart(ctx, s.q, snapshot, nil)
		}
		return Cart{}, s.internalError(ctx, "get_cart", err)
	}
	return s.buildCart(ctx, s.q, snapshot, &cartRow)
}

// AddItem validates one requested line, creates the cart on first write, merges
// identical customizations, enforces line/quantity limits and returns the
// recomputed cart. Validation and unavailable-line failures never create a
// cart row.
func (s *Service) AddItem(ctx context.Context, userID uuid.UUID, req CartAddRequest) (Cart, error) {
	quantity := quantityForAdd(req.Quantity)

	snapshot, err := s.loadSnapshot(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "add_load_snapshot", err)
	}
	line, err := snapshot.EvaluateLine("", pricing.LineInput{
		ProductID:  req.ProductID,
		Size:       req.Size,
		Crust:      req.Crust,
		ToppingIDs: req.ToppingIDs,
		Quantity:   quantity,
	})
	if err != nil {
		if validationErr, ok := pricing.AsValidationError(err); ok {
			return Cart{}, validationError(validationErr.Details...)
		}
		return Cart{}, s.internalError(ctx, "add_evaluate_line", err)
	}
	if !line.IsAvailable {
		reason := pricing.UnavailableProduct
		if line.UnavailableReason != nil {
			reason = *line.UnavailableReason
		}
		return Cart{}, productUnavailableError(reason)
	}

	toppingUUIDs, err := toppingUUIDsFromLine(line)
	if err != nil {
		return Cart{}, s.internalError(ctx, "add_parse_toppings", err)
	}
	sortedToppings := sortedUniqueUUIDs(toppingUUIDs)
	key := CustomizationKey(line.ProductUUID(), line.Size, line.Crust, sortedToppings)
	toppingJSON, err := marshalToppingIDs(sortedToppings)
	if err != nil {
		return Cart{}, s.internalError(ctx, "add_encode_toppings", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "add_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return Cart{}, err
	}

	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, s.internalError(ctx, "add_get_cart", err)
		}
		cartRow, err = qtx.EnsureCart(ctx, sqlc.EnsureCartParams{
			ID:     newUUID(),
			UserID: userID,
		})
		if err != nil {
			return Cart{}, s.internalError(ctx, "add_ensure_cart", err)
		}
	} else {
		existing, lookupErr := qtx.GetCartItemByCustomizationKey(ctx, sqlc.GetCartItemByCustomizationKeyParams{
			CartID:           cartRow.ID,
			CustomizationKey: key,
		})
		switch {
		case lookupErr == nil:
			merged := int(existing.Quantity) + quantity
			if merged > pricing.MaxQuantity {
				return Cart{}, fieldValidationError("quantity", "must be between 1 and 20")
			}
			if _, err := qtx.UpdateCartItem(ctx, sqlc.UpdateCartItemParams{
				ID:             existing.ID,
				CartID:         cartRow.ID,
				SizeSlug:       textValue(line.Size),
				CrustSlug:      textValue(line.Crust),
				Quantity:       int32(merged),
				ToppingIds:     toppingJSON,
				UnitPricePaise: line.UnitPricePaise,
			}); err != nil {
				return Cart{}, s.internalError(ctx, "add_update_item", err)
			}
			if err := replaceCartItemToppings(ctx, qtx, existing.ID, sortedToppings); err != nil {
				return Cart{}, s.internalError(ctx, "add_update_toppings", err)
			}
			return s.finishCartWrite(ctx, tx, qtx, snapshot, cartRow.ID, "add")
		case errors.Is(lookupErr, pgx.ErrNoRows):
			count, countErr := qtx.CountCartItems(ctx, cartRow.ID)
			if countErr != nil {
				return Cart{}, s.internalError(ctx, "add_count_items", countErr)
			}
			if count >= MaxCartLines {
				return Cart{}, cartFullError()
			}
		default:
			return Cart{}, s.internalError(ctx, "add_lookup_item", lookupErr)
		}
	}

	itemID := newUUID()
	if _, err := qtx.InsertCartItem(ctx, sqlc.InsertCartItemParams{
		ID:               itemID,
		CartID:           cartRow.ID,
		ProductID:        line.ProductUUID(),
		SizeSlug:         textValue(line.Size),
		CrustSlug:        textValue(line.Crust),
		Quantity:         int32(quantity),
		ToppingIds:       toppingJSON,
		UnitPricePaise:   line.UnitPricePaise,
		CustomizationKey: key,
	}); err != nil {
		return Cart{}, s.internalError(ctx, "add_insert_item", err)
	}
	if err := insertCartItemToppings(ctx, qtx, itemID, sortedToppings); err != nil {
		return Cart{}, s.internalError(ctx, "add_insert_toppings", err)
	}
	return s.finishCartWrite(ctx, tx, qtx, snapshot, cartRow.ID, "add")
}

// UpdateItem changes one owned line's quantity. Quantity 0 removes the line.
// Quantity 1..20 refreshes the persisted unit price from the current snapshot
// even when the line is unavailable, retaining it with warnings.
func (s *Service) UpdateItem(ctx context.Context, userID, itemID uuid.UUID, req CartUpdateRequest) (Cart, error) {
	quantity, err := validateUpdateQuantity(req.Quantity)
	if err != nil {
		return Cart{}, err
	}

	snapshot, err := s.loadSnapshot(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_load_snapshot", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return Cart{}, err
	}

	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, cartItemNotFoundError()
		}
		return Cart{}, s.internalError(ctx, "update_get_cart", err)
	}
	row, err := qtx.GetCartItemByIDForCart(ctx, sqlc.GetCartItemByIDForCartParams{
		ID:     itemID,
		CartID: cartRow.ID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, cartItemNotFoundError()
		}
		return Cart{}, s.internalError(ctx, "update_get_item", err)
	}

	if quantity == 0 {
		deleted, err := qtx.DeleteCartItem(ctx, sqlc.DeleteCartItemParams{
			ID:     row.ID,
			CartID: cartRow.ID,
		})
		if err != nil {
			return Cart{}, s.internalError(ctx, "update_delete_item", err)
		}
		if deleted != 1 {
			return Cart{}, cartItemNotFoundError()
		}
		return s.finishCartWrite(ctx, tx, qtx, snapshot, cartRow.ID, "update")
	}

	toppingByItem, err := s.loadToppingsByItem(ctx, qtx, cartRow.ID)
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_list_toppings", err)
	}
	toppingIDs, ok := toppingByItem[row.ID]
	if !ok {
		toppingIDs, err = decodeToppingIDs(row.ToppingIds)
		if err != nil {
			return Cart{}, s.internalError(ctx, "update_decode_toppings", err)
		}
	}
	line, err := snapshot.EvaluateLine("", pricing.LineInput{
		ProductID:  row.ProductID.String(),
		Size:       textPointer(row.SizeSlug),
		Crust:      textPointer(row.CrustSlug),
		ToppingIDs: toppingIDs,
		Quantity:   quantity,
	})
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_evaluate_line", err)
	}
	lineToppingUUIDs, err := toppingUUIDsFromLine(line)
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_parse_toppings", err)
	}
	toppingJSON, err := marshalToppingIDs(lineToppingUUIDs)
	if err != nil {
		return Cart{}, s.internalError(ctx, "update_encode_toppings", err)
	}
	if _, err := qtx.UpdateCartItem(ctx, sqlc.UpdateCartItemParams{
		ID:             row.ID,
		CartID:         cartRow.ID,
		SizeSlug:       textValue(line.Size),
		CrustSlug:      textValue(line.Crust),
		Quantity:       int32(quantity),
		ToppingIds:     toppingJSON,
		UnitPricePaise: line.UnitPricePaise,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, cartItemNotFoundError()
		}
		return Cart{}, s.internalError(ctx, "update_item", err)
	}
	return s.finishCartWrite(ctx, tx, qtx, snapshot, cartRow.ID, "update")
}

// RemoveItem deletes one line owned by the caller's cart and returns the
// recomputed cart. Foreign, malformed and unknown item IDs all map to the same
// 404 envelope.
func (s *Service) RemoveItem(ctx context.Context, userID, itemID uuid.UUID) (Cart, error) {
	snapshot, err := s.loadSnapshot(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "remove_load_snapshot", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "remove_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return Cart{}, err
	}

	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, cartItemNotFoundError()
		}
		return Cart{}, s.internalError(ctx, "remove_get_cart", err)
	}
	deleted, err := qtx.DeleteCartItem(ctx, sqlc.DeleteCartItemParams{
		ID:     itemID,
		CartID: cartRow.ID,
	})
	if err != nil {
		return Cart{}, s.internalError(ctx, "remove_delete_item", err)
	}
	if deleted != 1 {
		return Cart{}, cartItemNotFoundError()
	}
	return s.finishCartWrite(ctx, tx, qtx, snapshot, cartRow.ID, "remove")
}

// Clear deletes every line from the caller's cart, keeping the cart row. It is
// idempotent and never creates a cart.
func (s *Service) Clear(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "clear_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return err
	}
	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "clear_get_cart", err)
	}
	if err := qtx.DeleteCartItemsByCart(ctx, cartRow.ID); err != nil {
		return s.internalError(ctx, "clear_delete_items", err)
	}
	if err := qtx.TouchCart(ctx, cartRow.ID); err != nil {
		return s.internalError(ctx, "clear_touch_cart", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "clear_commit", err)
	}
	return nil
}

// finishCartWrite touches the cart, rebuilds its DTO inside the transaction and
// commits. The caller must hold the user lock.
func (s *Service) finishCartWrite(ctx context.Context, tx pgx.Tx, qtx *sqlc.Queries, snapshot *pricing.Snapshot, cartID uuid.UUID, scope string) (Cart, error) {
	if err := qtx.TouchCart(ctx, cartID); err != nil {
		return Cart{}, s.internalError(ctx, scope+"_touch_cart", err)
	}
	cartRow, err := qtx.GetCartByID(ctx, cartID)
	if err != nil {
		return Cart{}, s.internalError(ctx, scope+"_get_cart", err)
	}
	result, err := s.buildCart(ctx, qtx, snapshot, &cartRow)
	if err != nil {
		return Cart{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Cart{}, s.internalError(ctx, scope+"_commit", err)
	}
	return result, nil
}

func (s *Service) loadSnapshot(ctx context.Context) (*pricing.Snapshot, error) {
	if s.load != nil {
		return s.load(ctx)
	}
	return pricing.LoadSnapshot(ctx, s.pool)
}

// lockUser serializes every cart write for a user by locking the user row.
func (s *Service) lockUser(ctx context.Context, q *sqlc.Queries, userID uuid.UUID) error {
	if _, err := q.LockUserByID(ctx, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthenticatedError("authentication required")
		}
		return s.internalError(ctx, "lock_user", err)
	}
	return nil
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII never reaches the logs or the response.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "cart operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "cart operation failed", "scope", scope)
	}
	return &HTTPError{Status: 500, Code: response.CodeInternalError, Message: "internal server error"}
}

// buildCart evaluates every persisted line against one snapshot and computes
// totals and warnings. A nil cart row represents an absent cart and returns an
// empty cart without touching the database.
func (s *Service) buildCart(ctx context.Context, q *sqlc.Queries, snapshot *pricing.Snapshot, cartRow *sqlc.Cart) (Cart, error) {
	if cartRow == nil {
		quote, err := snapshot.Quote(nil)
		if err != nil {
			return Cart{}, s.internalError(ctx, "cart_quote_empty", err)
		}
		return cartFromQuote(nil, make([]CartItem, 0), make([]CartWarning, 0), 0, quote, time.Now().UTC().Format(time.RFC3339)), nil
	}

	rows, err := q.ListCartItemsByCart(ctx, cartRow.ID)
	if err != nil {
		return Cart{}, s.internalError(ctx, "list_cart_items", err)
	}
	toppingByItem, err := s.loadToppingsByItem(ctx, q, cartRow.ID)
	if err != nil {
		return Cart{}, s.internalError(ctx, "list_cart_toppings", err)
	}

	inputs := make([]pricing.LineInput, 0, len(rows))
	for _, row := range rows {
		toppingIDs, ok := toppingByItem[row.ID]
		if !ok {
			toppingIDs, err = decodeToppingIDs(row.ToppingIds)
			if err != nil {
				return Cart{}, s.internalError(ctx, "decode_cart_toppings", err)
			}
		}
		inputs = append(inputs, pricing.LineInput{
			ProductID:  row.ProductID.String(),
			Size:       textPointer(row.SizeSlug),
			Crust:      textPointer(row.CrustSlug),
			ToppingIDs: toppingIDs,
			Quantity:   int(row.Quantity),
		})
	}

	quote, err := snapshot.Quote(inputs)
	if err != nil {
		if _, ok := pricing.AsValidationError(err); ok {
			return Cart{}, s.internalError(ctx, "cart_quote_validation", err)
		}
		return Cart{}, s.internalError(ctx, "cart_quote", err)
	}
	if len(quote.Lines) != len(rows) {
		return Cart{}, s.internalError(ctx, "cart_quote_length", errors.New("quote line count mismatch"))
	}

	items := make([]CartItem, 0, len(rows))
	warnings := make([]CartWarning, 0)
	itemCount := 0
	for i, row := range rows {
		line := quote.Lines[i]
		items = append(items, cartItemFromLine(row, line))
		itemCount += int(row.Quantity)
		if !line.IsAvailable && line.UnavailableReason != nil {
			warnings = append(warnings, CartWarning{
				Code:    string(*line.UnavailableReason),
				ItemID:  row.ID.String(),
				Message: line.UnavailableReason.Message(),
			})
		}
	}
	return cartFromQuote(cartRow, items, warnings, itemCount, quote, formatTime(cartRow.UpdatedAt)), nil
}

func (s *Service) loadToppingsByItem(ctx context.Context, q *sqlc.Queries, cartID uuid.UUID) (map[uuid.UUID][]string, error) {
	rows, err := q.ListCartItemToppingsByCart(ctx, cartID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]string)
	for _, row := range rows {
		out[row.CartItemID] = append(out[row.CartItemID], row.ID.String())
	}
	return out, nil
}

func cartFromQuote(cartRow *sqlc.Cart, items []CartItem, warnings []CartWarning, itemCount int, quote pricing.Quote, updatedAt string) Cart {
	var id *string
	if cartRow != nil {
		value := cartRow.ID.String()
		id = &value
	}
	return Cart{
		ID:                         id,
		Items:                      items,
		ItemCount:                  itemCount,
		SubtotalPaise:              quote.SubtotalPaise,
		DeliveryFeePaise:           quote.DeliveryFeePaise,
		DiscountPaise:              quote.DiscountPaise,
		TaxPaise:                   quote.TaxPaise,
		TotalPaise:                 quote.TotalPaise,
		Currency:                   quote.Currency,
		FreeDeliveryThresholdPaise: quote.FreeDeliveryThresholdPaise,
		AmountToFreeDeliveryPaise:  quote.AmountToFreeDeliveryPaise,
		MinOrderPaise:              quote.MinOrderPaise,
		AmountToMinOrderPaise:      quote.AmountToMinOrderPaise,
		Warnings:                   warnings,
		EstimatedDeliveryMinutes:   quote.EstimatedDeliveryMinutes,
		UpdatedAt:                  updatedAt,
	}
}

func cartItemFromLine(row sqlc.CartItem, line pricing.Line) CartItem {
	toppings := make([]Topping, 0, len(line.Toppings))
	for _, topping := range line.Toppings {
		toppings = append(toppings, Topping{
			ID:         topping.ID,
			Slug:       topping.Slug,
			Name:       topping.Name,
			PricePaise: topping.PricePaise,
			IsVeg:      topping.IsVeg,
		})
	}
	var reason *string
	if line.UnavailableReason != nil {
		value := string(*line.UnavailableReason)
		reason = &value
	}
	return CartItem{
		ID:                row.ID.String(),
		CustomizationKey:  row.CustomizationKey,
		ProductID:         line.ProductID,
		ProductSlug:       line.ProductSlug,
		Name:              line.Name,
		ImageURL:          line.ImageURL,
		CategoryType:      line.CategoryType,
		Size:              line.Size,
		Crust:             line.Crust,
		Toppings:          toppings,
		Quantity:          line.Quantity,
		UnitPricePaise:    line.UnitPricePaise,
		LineTotalPaise:    line.LineTotalPaise,
		IsAvailable:       line.IsAvailable,
		UnavailableReason: reason,
	}
}

func replaceCartItemToppings(ctx context.Context, q *sqlc.Queries, cartItemID uuid.UUID, toppingIDs []uuid.UUID) error {
	if err := q.DeleteCartItemToppings(ctx, cartItemID); err != nil {
		return err
	}
	return insertCartItemToppings(ctx, q, cartItemID, toppingIDs)
}

func insertCartItemToppings(ctx context.Context, q *sqlc.Queries, cartItemID uuid.UUID, toppingIDs []uuid.UUID) error {
	for _, toppingID := range toppingIDs {
		if err := q.InsertCartItemTopping(ctx, sqlc.InsertCartItemToppingParams{
			CartItemID: cartItemID,
			ToppingID:  toppingID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func marshalToppingIDs(ids []uuid.UUID) ([]byte, error) {
	sorted := sortedUniqueUUIDs(ids)
	values := make([]string, 0, len(sorted))
	for _, id := range sorted {
		values = append(values, id.String())
	}
	return json.Marshal(values)
}

func decodeToppingIDs(raw []byte) ([]string, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return []string{}, nil
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func formatTime(v pgtype.Timestamptz) string {
	if !v.Valid {
		return time.Now().UTC().Format(time.RFC3339)
	}
	return v.Time.UTC().Format(time.RFC3339)
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
