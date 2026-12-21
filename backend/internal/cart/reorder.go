package cart

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// OrderLineInput is one historical order line replayed into the cart by
// Reorder. References are resolved against the current pricing snapshot:
// ProductRef accepts a product UUID or slug, Size/Crust accept option slugs and
// ToppingRefs accept topping UUIDs or slugs.
type OrderLineInput struct {
	OrderItemID uuid.UUID
	ProductRef  string
	Size        *string
	Crust       *string
	ToppingRefs []string
	Quantity    int
}

// reorderLine is one evaluated, currently available order line ready to merge
// into the cart.
type reorderLine struct {
	line        pricing.Line
	toppingIDs  []uuid.UUID
	toppingJSON []byte
	key         string
}

// Reorder rebuilds the caller's cart from historical order lines using current
// prices, options and availability from one pricing snapshot (D56).
//
// Lines that fail validation or are currently unavailable are skipped and
// reported as warnings keyed by the original order item ID. When no line is
// available at all it returns 409 CONFLICT without creating or modifying any
// cart rows. Available lines merge into existing identical customizations with
// the merged quantity capped at 20, and new lines obey the 50-line cart cap
// (returning 409 CONFLICT and rolling back the whole reorder when full).
func (s *Service) Reorder(ctx context.Context, userID uuid.UUID, lines []OrderLineInput) (Cart, error) {
	snapshot, err := s.loadSnapshot(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "reorder_load_snapshot", err)
	}

	available := make([]reorderLine, 0, len(lines))
	warnings := make([]CartWarning, 0)
	for _, input := range lines {
		quantity := input.Quantity
		if quantity < pricing.MinQuantity {
			quantity = pricing.MinQuantity
		}
		if quantity > pricing.MaxQuantity {
			quantity = pricing.MaxQuantity
		}
		line, evalErr := snapshot.EvaluateLine("", pricing.LineInput{
			ProductID:  input.ProductRef,
			Size:       input.Size,
			Crust:      input.Crust,
			ToppingIDs: input.ToppingRefs,
			Quantity:   quantity,
		})
		if evalErr != nil {
			code := reorderValidationCode(evalErr)
			warnings = append(warnings, CartWarning{
				Code:    string(code),
				ItemID:  input.OrderItemID.String(),
				Message: code.Message(),
			})
			continue
		}
		if !line.IsAvailable {
			code := pricing.UnavailableProduct
			if line.UnavailableReason != nil {
				code = *line.UnavailableReason
			}
			warnings = append(warnings, CartWarning{
				Code:    string(code),
				ItemID:  input.OrderItemID.String(),
				Message: code.Message(),
			})
			continue
		}
		toppingIDs, parseErr := toppingUUIDsFromLine(line)
		if parseErr != nil {
			return Cart{}, s.internalError(ctx, "reorder_parse_toppings", parseErr)
		}
		sorted := sortedUniqueUUIDs(toppingIDs)
		toppingJSON, marshalErr := marshalToppingIDs(sorted)
		if marshalErr != nil {
			return Cart{}, s.internalError(ctx, "reorder_encode_toppings", marshalErr)
		}
		available = append(available, reorderLine{
			line:        line,
			toppingIDs:  sorted,
			toppingJSON: toppingJSON,
			key:         CustomizationKey(line.ProductUUID(), line.Size, line.Crust, sorted),
		})
	}
	if len(available) == 0 {
		return Cart{}, &HTTPError{
			Status:  409,
			Code:    response.CodeConflict,
			Message: "no items from this order are currently available",
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Cart{}, s.internalError(ctx, "reorder_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return Cart{}, err
	}

	cartRow, err := qtx.GetCartByUserID(ctx, userID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return Cart{}, s.internalError(ctx, "reorder_get_cart", err)
		}
		cartRow, err = qtx.EnsureCart(ctx, sqlc.EnsureCartParams{
			ID:     newUUID(),
			UserID: userID,
		})
		if err != nil {
			return Cart{}, s.internalError(ctx, "reorder_ensure_cart", err)
		}
	}

	for _, item := range available {
		existing, lookupErr := qtx.GetCartItemByCustomizationKey(ctx, sqlc.GetCartItemByCustomizationKeyParams{
			CartID:           cartRow.ID,
			CustomizationKey: item.key,
		})
		switch {
		case lookupErr == nil:
			merged := int(existing.Quantity) + item.line.Quantity
			if merged > pricing.MaxQuantity {
				merged = pricing.MaxQuantity
			}
			if _, err := qtx.UpdateCartItem(ctx, sqlc.UpdateCartItemParams{
				ID:             existing.ID,
				CartID:         cartRow.ID,
				SizeSlug:       textValue(item.line.Size),
				CrustSlug:      textValue(item.line.Crust),
				Quantity:       int32(merged),
				ToppingIds:     item.toppingJSON,
				UnitPricePaise: item.line.UnitPricePaise,
			}); err != nil {
				return Cart{}, s.internalError(ctx, "reorder_update_item", err)
			}
			if err := replaceCartItemToppings(ctx, qtx, existing.ID, item.toppingIDs); err != nil {
				return Cart{}, s.internalError(ctx, "reorder_update_toppings", err)
			}
		case errors.Is(lookupErr, pgx.ErrNoRows):
			count, countErr := qtx.CountCartItems(ctx, cartRow.ID)
			if countErr != nil {
				return Cart{}, s.internalError(ctx, "reorder_count_items", countErr)
			}
			if count >= MaxCartLines {
				return Cart{}, cartFullError()
			}
			itemID := newUUID()
			if _, err := qtx.InsertCartItem(ctx, sqlc.InsertCartItemParams{
				ID:               itemID,
				CartID:           cartRow.ID,
				ProductID:        item.line.ProductUUID(),
				SizeSlug:         textValue(item.line.Size),
				CrustSlug:        textValue(item.line.Crust),
				Quantity:         int32(item.line.Quantity),
				ToppingIds:       item.toppingJSON,
				UnitPricePaise:   item.line.UnitPricePaise,
				CustomizationKey: item.key,
			}); err != nil {
				return Cart{}, s.internalError(ctx, "reorder_insert_item", err)
			}
			if err := insertCartItemToppings(ctx, qtx, itemID, item.toppingIDs); err != nil {
				return Cart{}, s.internalError(ctx, "reorder_insert_toppings", err)
			}
		default:
			return Cart{}, s.internalError(ctx, "reorder_lookup_item", lookupErr)
		}
	}

	if err := qtx.TouchCart(ctx, cartRow.ID); err != nil {
		return Cart{}, s.internalError(ctx, "reorder_touch_cart", err)
	}
	updatedCart, err := qtx.GetCartByID(ctx, cartRow.ID)
	if err != nil {
		return Cart{}, s.internalError(ctx, "reorder_get_updated_cart", err)
	}
	result, err := s.buildCart(ctx, qtx, snapshot, &updatedCart)
	if err != nil {
		return Cart{}, err
	}
	result.Warnings = append(result.Warnings, warnings...)
	if result.Warnings == nil {
		result.Warnings = make([]CartWarning, 0)
	}
	if err := tx.Commit(ctx); err != nil {
		return Cart{}, s.internalError(ctx, "reorder_commit", err)
	}
	return result, nil
}

// reorderValidationCode maps a line validation failure to the closest warning
// code: product issues win, then toppings, then option (size/crust) issues.
func reorderValidationCode(err error) pricing.UnavailableCode {
	validationErr, ok := pricing.AsValidationError(err)
	if !ok {
		return pricing.UnavailableProduct
	}
	productInvalid, toppingInvalid, optionInvalid := false, false, false
	for _, detail := range validationErr.Details {
		field := strings.TrimSpace(detail.Field)
		switch {
		case field == "productId" || strings.HasPrefix(field, "productId.") || strings.HasPrefix(field, "productId["):
			productInvalid = true
		case field == "toppingIds" || strings.HasPrefix(field, "toppingIds.") || strings.HasPrefix(field, "toppingIds["):
			toppingInvalid = true
		case field == "size" || field == "crust":
			optionInvalid = true
		}
	}
	switch {
	case productInvalid:
		return pricing.UnavailableProduct
	case toppingInvalid:
		return pricing.UnavailableTopping
	case optionInvalid:
		return pricing.UnavailableOption
	default:
		return pricing.UnavailableProduct
	}
}
