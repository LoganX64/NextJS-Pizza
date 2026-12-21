package cart

import (
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
)

// MaxCartLines is the maximum number of distinct lines in one cart (D50).
const MaxCartLines = 50

// CustomizationKey builds the deterministic dedupe key of a cart line:
// productUUID|size|crust|comma-sorted-topping-uuids. Nil or empty size/crust
// and an empty topping list produce empty segments. Duplicate topping UUIDs
// are removed and the remaining canonical UUID strings are sorted.
func CustomizationKey(productID uuid.UUID, size, crust *string, toppingIDs []uuid.UUID) string {
	sizeSegment := ""
	if size != nil {
		sizeSegment = strings.TrimSpace(*size)
	}
	crustSegment := ""
	if crust != nil {
		crustSegment = strings.TrimSpace(*crust)
	}

	sorted := sortedUniqueUUIDs(toppingIDs)
	toppings := make([]string, 0, len(sorted))
	for _, id := range sorted {
		toppings = append(toppings, id.String())
	}
	return productID.String() + "|" + sizeSegment + "|" + crustSegment + "|" + strings.Join(toppings, ",")
}

// sortedUniqueUUIDs removes duplicates and sorts UUIDs by canonical string.
func sortedUniqueUUIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	return out
}

// quantityForAdd applies the default quantity of 1 when the request omitted it.
// Explicit values are passed through for engine validation.
func quantityForAdd(quantity *int) int {
	if quantity == nil {
		return pricing.MinQuantity
	}
	return *quantity
}

// validateUpdateQuantity requires a quantity and bounds it to 0..20, where 0
// removes the line.
func validateUpdateQuantity(quantity *int) (int, error) {
	if quantity == nil {
		return 0, fieldValidationError("quantity", "is required")
	}
	if *quantity < 0 || *quantity > pricing.MaxQuantity {
		return 0, fieldValidationError("quantity", "must be between 0 and 20")
	}
	return *quantity, nil
}

// toppingUUIDsFromLine converts the canonical topping IDs of an evaluated
// engine line into UUIDs.
func toppingUUIDsFromLine(line pricing.Line) ([]uuid.UUID, error) {
	ids := line.ToppingIDs()
	out := make([]uuid.UUID, 0, len(ids))
	for _, raw := range ids {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}
