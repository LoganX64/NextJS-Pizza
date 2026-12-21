package cart

import (
	"encoding/json"
	"errors"
	"sort"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func cartTestSortedKeys(t *testing.T, raw []byte) []string {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("unmarshal object: %v (raw=%s)", err, raw)
	}
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cartTestAssertKeys(t *testing.T, label string, raw []byte, want ...string) {
	t.Helper()
	got := cartTestSortedKeys(t, raw)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if len(got) != len(wantSorted) {
		t.Fatalf("%s keys = %v, want %v", label, got, wantSorted)
	}
	for i := range got {
		if got[i] != wantSorted[i] {
			t.Fatalf("%s keys = %v, want %v", label, got, wantSorted)
		}
	}
}

func TestCustomizationKeyDeterministic(t *testing.T) {
	productID := uuid.MustParse("0192a000-0000-7000-8000-000000000001")
	cheese := uuid.MustParse("0192a000-0000-7000-8000-0000000000aa")
	chicken := uuid.MustParse("0192a000-0000-7000-8000-0000000000bb")
	small := "small"
	thin := "thin"

	base := CustomizationKey(productID, &small, &thin, []uuid.UUID{cheese, chicken})
	reordered := CustomizationKey(productID, &small, &thin, []uuid.UUID{chicken, cheese, chicken})
	if base != reordered {
		t.Errorf("key is not order/dedupe independent: %q != %q", base, reordered)
	}
	wantSuffix := cheese.String() + "," + chicken.String()
	if chicken.String() < cheese.String() {
		wantSuffix = chicken.String() + "," + cheese.String()
	}
	want := productID.String() + "|small|thin|" + wantSuffix
	if base != want {
		t.Errorf("key = %q, want %q", base, want)
	}

	otherSize := "medium"
	if other := CustomizationKey(productID, &otherSize, &thin, []uuid.UUID{cheese, chicken}); other == base {
		t.Errorf("size change produced identical key %q", other)
	}
	if other := CustomizationKey(productID, &small, &thin, []uuid.UUID{cheese}); other == base {
		t.Errorf("topping change produced identical key %q", other)
	}

	blank := "   "
	emptyKey := CustomizationKey(productID, nil, nil, nil)
	blankKey := CustomizationKey(productID, &blank, &blank, []uuid.UUID{})
	if emptyKey != blankKey {
		t.Errorf("nil/blank segments differ: %q != %q", emptyKey, blankKey)
	}
	if emptyKey != productID.String()+"|||" {
		t.Errorf("empty key = %q, want %q", emptyKey, productID.String()+"|||")
	}
}

func TestQuantityDefaultAndUpdateValidation(t *testing.T) {
	if got := quantityForAdd(nil); got != 1 {
		t.Errorf("quantityForAdd(nil) = %d, want 1", got)
	}
	zero, twenty, other := 0, 20, 7
	if got := quantityForAdd(&zero); got != 0 {
		t.Errorf("quantityForAdd(0) = %d, want 0 passed through for engine validation", got)
	}
	if got := quantityForAdd(&twenty); got != 20 {
		t.Errorf("quantityForAdd(20) = %d, want 20", got)
	}
	if got := quantityForAdd(&other); got != 7 {
		t.Errorf("quantityForAdd(7) = %d, want 7", got)
	}

	assertUpdateInvalid := func(label string, input *int, wantIssue string) {
		t.Helper()
		_, err := validateUpdateQuantity(input)
		if err == nil {
			t.Fatalf("%s: expected error", label)
		}
		var httpErr *HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("%s: error type = %T, want *HTTPError", label, err)
		}
		if httpErr.Status != 400 || httpErr.Code != response.CodeValidationError {
			t.Errorf("%s: status/code = %d/%s, want 400/%s", label, httpErr.Status, httpErr.Code, response.CodeValidationError)
		}
		if len(httpErr.Details) != 1 || httpErr.Details[0].Field != "quantity" || httpErr.Details[0].Issue != wantIssue {
			t.Errorf("%s: details = %+v, want quantity|%s", label, httpErr.Details, wantIssue)
		}
	}
	assertUpdateInvalid("missing quantity", nil, "is required")
	negative := -1
	assertUpdateInvalid("negative quantity", &negative, "must be between 0 and 20")
	tooLarge := 21
	assertUpdateInvalid("quantity 21", &tooLarge, "must be between 0 and 20")

	for _, valid := range []int{0, 1, 20} {
		value := valid
		got, err := validateUpdateQuantity(&value)
		if err != nil || got != valid {
			t.Errorf("validateUpdateQuantity(%d) = %d, %v; want %d, nil", valid, got, err, valid)
		}
	}
}

func TestDTOKeySetsAndEmptyArrays(t *testing.T) {
	emptyCart := Cart{
		Items:    []CartItem{},
		Warnings: []CartWarning{},
	}
	raw, err := json.Marshal(emptyCart)
	if err != nil {
		t.Fatalf("marshal empty cart: %v", err)
	}
	cartTestAssertKeys(t, "Cart", raw,
		"id", "items", "itemCount", "subtotalPaise", "deliveryFeePaise",
		"discountPaise", "taxPaise", "totalPaise", "currency",
		"freeDeliveryThresholdPaise", "amountToFreeDeliveryPaise",
		"minOrderPaise", "amountToMinOrderPaise", "warnings",
		"estimatedDeliveryMinutes", "updatedAt",
	)
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("unmarshal cart: %v", err)
	}
	if string(obj["id"]) != "null" {
		t.Errorf("empty cart id = %s, want null", obj["id"])
	}
	if string(obj["items"]) != "[]" {
		t.Errorf("empty cart items = %s, want []", obj["items"])
	}
	if string(obj["warnings"]) != "[]" {
		t.Errorf("empty cart warnings = %s, want []", obj["warnings"])
	}
	if string(obj["freeDeliveryThresholdPaise"]) != "null" {
		t.Errorf("empty cart threshold = %s, want null", obj["freeDeliveryThresholdPaise"])
	}

	toppingID := uuid.NewString()
	toppingSlug := "cheese"
	isVeg := true
	item := CartItem{
		ID:               uuid.NewString(),
		CustomizationKey: "key",
		ProductID:        uuid.NewString(),
		Toppings: []Topping{{
			ID:         &toppingID,
			Slug:       &toppingSlug,
			Name:       "Cheese",
			PricePaise: 5000,
			IsVeg:      &isVeg,
		}},
	}
	rawItem, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal item: %v", err)
	}
	cartTestAssertKeys(t, "CartItem", rawItem,
		"id", "customizationKey", "productId", "productSlug", "name",
		"imageUrl", "categoryType", "size", "crust", "toppings", "quantity",
		"unitPricePaise", "lineTotalPaise", "isAvailable", "unavailableReason",
	)
	var itemObj map[string]json.RawMessage
	if err := json.Unmarshal(rawItem, &itemObj); err != nil {
		t.Fatalf("unmarshal item: %v", err)
	}
	if string(itemObj["unavailableReason"]) != "null" || string(itemObj["size"]) != "null" || string(itemObj["crust"]) != "null" {
		t.Errorf("nullable item fields = size:%s crust:%s reason:%s, want null",
			itemObj["size"], itemObj["crust"], itemObj["unavailableReason"])
	}
	var toppings []json.RawMessage
	if err := json.Unmarshal(itemObj["toppings"], &toppings); err != nil || len(toppings) != 1 {
		t.Fatalf("item toppings decode: %v %s", err, itemObj["toppings"])
	}
	cartTestAssertKeys(t, "Topping", toppings[0], "id", "slug", "name", "pricePaise", "isVeg")

	warningCart := Cart{
		Items: []CartItem{},
		Warnings: []CartWarning{{
			Code:    string(pricing.UnavailableProduct),
			ItemID:  uuid.NewString(),
			Message: pricing.UnavailableProduct.Message(),
		}},
	}
	rawWarning, err := json.Marshal(warningCart)
	if err != nil {
		t.Fatalf("marshal warning cart: %v", err)
	}
	if err := json.Unmarshal(rawWarning, &obj); err != nil {
		t.Fatalf("unmarshal warning cart: %v", err)
	}
	var warnings []json.RawMessage
	if err := json.Unmarshal(obj["warnings"], &warnings); err != nil || len(warnings) != 1 {
		t.Fatalf("warnings decode: %v %s", err, obj["warnings"])
	}
	cartTestAssertKeys(t, "CartWarning", warnings[0], "code", "itemId", "message")
}
