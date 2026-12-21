package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

const m6CartPath = "/api/v1/cart"

// --- DTOs and golden key sets ----------------------------------------------

type m6Cart struct {
	ID                         *string         `json:"id"`
	Items                      []m6CartItem    `json:"items"`
	ItemCount                  int             `json:"itemCount"`
	SubtotalPaise              int64           `json:"subtotalPaise"`
	DeliveryFeePaise           int64           `json:"deliveryFeePaise"`
	DiscountPaise              int64           `json:"discountPaise"`
	TaxPaise                   int64           `json:"taxPaise"`
	TotalPaise                 int64           `json:"totalPaise"`
	Currency                   string          `json:"currency"`
	FreeDeliveryThresholdPaise *int64          `json:"freeDeliveryThresholdPaise"`
	AmountToFreeDeliveryPaise  int64           `json:"amountToFreeDeliveryPaise"`
	MinOrderPaise              int64           `json:"minOrderPaise"`
	AmountToMinOrderPaise      int64           `json:"amountToMinOrderPaise"`
	Warnings                   []m6CartWarning `json:"warnings"`
	EstimatedDeliveryMinutes   int             `json:"estimatedDeliveryMinutes"`
	UpdatedAt                  string          `json:"updatedAt"`
}

type m6CartItem struct {
	ID                string      `json:"id"`
	CustomizationKey  string      `json:"customizationKey"`
	ProductID         string      `json:"productId"`
	ProductSlug       string      `json:"productSlug"`
	Name              string      `json:"name"`
	ImageURL          string      `json:"imageUrl"`
	CategoryType      string      `json:"categoryType"`
	Size              *string     `json:"size"`
	Crust             *string     `json:"crust"`
	Toppings          []m6Topping `json:"toppings"`
	Quantity          int         `json:"quantity"`
	UnitPricePaise    int64       `json:"unitPricePaise"`
	LineTotalPaise    int64       `json:"lineTotalPaise"`
	IsAvailable       bool        `json:"isAvailable"`
	UnavailableReason *string     `json:"unavailableReason"`
}

type m6CartWarning struct {
	Code    string `json:"code"`
	ItemID  string `json:"itemId"`
	Message string `json:"message"`
}

var (
	m6CartKeys = []string{
		"id",
		"items",
		"itemCount",
		"subtotalPaise",
		"deliveryFeePaise",
		"discountPaise",
		"taxPaise",
		"totalPaise",
		"currency",
		"freeDeliveryThresholdPaise",
		"amountToFreeDeliveryPaise",
		"minOrderPaise",
		"amountToMinOrderPaise",
		"warnings",
		"estimatedDeliveryMinutes",
		"updatedAt",
	}
	m6CartItemKeys = []string{
		"id",
		"customizationKey",
		"productId",
		"productSlug",
		"name",
		"imageUrl",
		"categoryType",
		"size",
		"crust",
		"toppings",
		"quantity",
		"unitPricePaise",
		"lineTotalPaise",
		"isAvailable",
		"unavailableReason",
	}
	m6CartWarningKeys = []string{"code", "itemId", "message"}
)

// --- App helper -------------------------------------------------------------

// newM6AppWithConfig builds a migrated, Redis-flushed server with the full
// seeded catalog and an optional configuration mutation.
func newM6AppWithConfig(t *testing.T, mutate func(*config.Config)) *m3App {
	t.Helper()
	app := newM3App(t, mutate)
	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("seed.ParseCatalog: %v", err)
	}
	if len(catalog.Products) != 26 || len(catalog.Categories) != 7 {
		t.Fatalf("unexpected seed catalog shape: %d products, %d categories", len(catalog.Products), len(catalog.Categories))
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if _, err := seed.Run(context.Background(), app.pool, app.cfg, logger); err != nil {
		t.Fatalf("seed.Run: %v", err)
	}
	return app
}

// --- HTTP helpers -----------------------------------------------------------

func m6CartDo(t *testing.T, app *m3App, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var opts []m3Opt
	if token != "" {
		opts = append(opts, withBearer(token))
	}
	return app.do(t, method, path, body, opts...)
}

func m6CartJSONBody(t *testing.T, body any) []byte {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal cart body: %v", err)
	}
	return raw
}

func m6CartAssertNoStore(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s Cache-Control = %q, want no-store", label, got)
	}
}

// m6CartDecodeOK asserts the 200 envelope, exact Cart/CartItem/Topping/Warning
// key sets and non-null arrays, then returns the decoded cart and raw object.
func m6CartDecodeOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")

	rawCart := m6JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", rawCart, m6CartKeys...)

	rawItems := m5JSONArray(t, label+" data.items", rawCart["items"])
	for i, rawItem := range rawItems {
		itemLabel := fmt.Sprintf("%s data.items[%d]", label, i)
		itemRaw := m5JSONObject(t, itemLabel, rawItem)
		m5AssertExactKeys(t, itemLabel, itemRaw, m6CartItemKeys...)
		rawToppings := m5JSONArray(t, itemLabel+".toppings", itemRaw["toppings"])
		for j, rawTopping := range rawToppings {
			toppingLabel := fmt.Sprintf("%s.toppings[%d]", itemLabel, j)
			m5AssertExactKeys(t, toppingLabel, m5JSONObject(t, toppingLabel, rawTopping), m6ToppingKeys...)
		}
	}
	rawWarnings := m5JSONArray(t, label+" data.warnings", rawCart["warnings"])
	for i, rawWarning := range rawWarnings {
		warningLabel := fmt.Sprintf("%s data.warnings[%d]", label, i)
		m5AssertExactKeys(t, warningLabel, m5JSONObject(t, warningLabel, rawWarning), m6CartWarningKeys...)
	}

	cart := m5Unmarshal[m6Cart](t, env.Data, label+" data")
	if cart.Items == nil {
		t.Errorf("%s data.items decoded to nil slice", label)
	}
	for i, item := range cart.Items {
		if item.Toppings == nil {
			t.Errorf("%s data.items[%d].toppings decoded to nil slice", label, i)
		}
	}
	if cart.Warnings == nil {
		t.Errorf("%s data.warnings decoded to nil slice", label)
	}
	return cart, rawCart
}

func m6CartGetOK(t *testing.T, app *m3App, token string) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	w := m6CartDo(t, app, http.MethodGet, m6CartPath, token, nil)
	return m6CartDecodeOK(t, "GET /api/v1/cart", w)
}

func m6CartAddOK(t *testing.T, app *m3App, token string, body any) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", token, body)
	return m6CartDecodeOK(t, "POST /api/v1/cart/items", w)
}

func m6CartPatchOK(t *testing.T, app *m3App, token, itemID string, body any) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	w := m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+itemID, token, body)
	return m6CartDecodeOK(t, "PATCH /api/v1/cart/items/:itemId", w)
}

func m6CartDeleteItemOK(t *testing.T, app *m3App, token, itemID string) (m6Cart, map[string]json.RawMessage) {
	t.Helper()
	w := m6CartDo(t, app, http.MethodDelete, m6CartPath+"/items/"+itemID, token, nil)
	return m6CartDecodeOK(t, "DELETE /api/v1/cart/items/:itemId", w)
}

func m6CartExpectError(t *testing.T, label string, w *httptest.ResponseRecorder, status int, code, message string) response.ErrorResponse {
	t.Helper()
	env := m3ExpectError(t, w, status, code)
	if message != "" && env.Error.Message != message {
		t.Errorf("%s: error message = %q, want %q (body=%q)", label, env.Error.Message, message, w.Body.String())
	}
	return env
}

func m6CartExpectValidation(t *testing.T, label string, w *httptest.ResponseRecorder, wantDetails ...string) response.ErrorResponse {
	t.Helper()
	env := m6CartExpectError(t, label, w, http.StatusBadRequest, response.CodeValidationError, "validation failed")
	m6AssertDetails(t, label, env.Error.Details, wantDetails...)
	return env
}

func m6CartExpectInvalidBody(t *testing.T, label string, w *httptest.ResponseRecorder) response.ErrorResponse {
	t.Helper()
	env := m6CartExpectError(t, label, w, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
	if len(env.Error.Details) != 0 {
		t.Errorf("%s: details = %v, want none", label, m6DetailStrings(env.Error.Details))
	}
	return env
}

// --- Assertion helpers ------------------------------------------------------

type m6CartTotals struct {
	ItemCount  int
	Subtotal   int64
	Fee        int64
	Discount   int64
	Tax        int64
	Total      int64
	Currency   string
	Threshold  *int64
	AmountFree int64
	MinOrder   int64
	AmountMin  int64
	ETA        int
}

func m6CartSeedTotals(itemCount int, subtotal, fee, total, amountFree int64) m6CartTotals {
	return m6CartTotals{
		ItemCount:  itemCount,
		Subtotal:   subtotal,
		Fee:        fee,
		Discount:   0,
		Tax:        0,
		Total:      total,
		Currency:   "INR",
		Threshold:  m6Int64Ptr(49900),
		AmountFree: amountFree,
		MinOrder:   0,
		AmountMin:  0,
		ETA:        45,
	}
}

func m6CartAssertTotals(t *testing.T, label string, cart m6Cart, want m6CartTotals) {
	t.Helper()
	m6AssertInt(t, label+".itemCount", cart.ItemCount, want.ItemCount)
	m6AssertInt64(t, label+".subtotalPaise", cart.SubtotalPaise, want.Subtotal)
	m6AssertInt64(t, label+".deliveryFeePaise", cart.DeliveryFeePaise, want.Fee)
	m6AssertInt64(t, label+".discountPaise", cart.DiscountPaise, want.Discount)
	m6AssertInt64(t, label+".taxPaise", cart.TaxPaise, want.Tax)
	m6AssertInt64(t, label+".totalPaise", cart.TotalPaise, want.Total)
	m6AssertString(t, label+".currency", cart.Currency, want.Currency)
	switch {
	case cart.FreeDeliveryThresholdPaise == nil && want.Threshold == nil:
	case cart.FreeDeliveryThresholdPaise == nil:
		t.Errorf("%s.freeDeliveryThresholdPaise = null, want %d", label, *want.Threshold)
	case want.Threshold == nil:
		t.Errorf("%s.freeDeliveryThresholdPaise = %d, want null", label, *cart.FreeDeliveryThresholdPaise)
	case *cart.FreeDeliveryThresholdPaise != *want.Threshold:
		t.Errorf("%s.freeDeliveryThresholdPaise = %d, want %d", label, *cart.FreeDeliveryThresholdPaise, *want.Threshold)
	}
	m6AssertInt64(t, label+".amountToFreeDeliveryPaise", cart.AmountToFreeDeliveryPaise, want.AmountFree)
	m6AssertInt64(t, label+".minOrderPaise", cart.MinOrderPaise, want.MinOrder)
	m6AssertInt64(t, label+".amountToMinOrderPaise", cart.AmountToMinOrderPaise, want.AmountMin)
	m6AssertInt(t, label+".estimatedDeliveryMinutes", cart.EstimatedDeliveryMinutes, want.ETA)
}

func m6CartAssertUpdatedAtFresh(t *testing.T, label, value string) {
	t.Helper()
	if !strings.HasSuffix(value, "Z") {
		t.Errorf("%s = %q, want UTC RFC3339 with Z suffix", label, value)
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Errorf("%s = %q, want RFC3339: %v", label, value, err)
		return
	}
	m3TimeWithin(t, parsed, time.Now().UTC(), 30*time.Second, label)
}

func m6CartAssertEmpty(t *testing.T, label string, cart m6Cart, raw map[string]json.RawMessage, wantID *string) {
	t.Helper()
	m6AssertStringPtr(t, label+".id", cart.ID, wantID)
	if wantID == nil {
		m6AssertRawJSON(t, label+" raw.id", raw["id"], "null")
	} else {
		m6AssertRawJSON(t, label+" raw.id", raw["id"], fmt.Sprintf("%q", *wantID))
	}
	if len(cart.Items) != 0 || cart.Items == nil {
		t.Errorf("%s.items = %#v, want non-nil empty slice", label, cart.Items)
	}
	if len(cart.Warnings) != 0 || cart.Warnings == nil {
		t.Errorf("%s.warnings = %#v, want non-nil empty slice", label, cart.Warnings)
	}
	m6AssertRawJSON(t, label+" raw.items", raw["items"], "[]")
	m6AssertRawJSON(t, label+" raw.warnings", raw["warnings"], "[]")
}

func m6CartItemBySlug(t *testing.T, label string, cart m6Cart, slug string) m6CartItem {
	t.Helper()
	for _, item := range cart.Items {
		if item.ProductSlug == slug {
			return item
		}
	}
	t.Fatalf("%s: cart has no item with productSlug %q (items=%d)", label, slug, len(cart.Items))
	return m6CartItem{}
}

func m6CartItemByID(t *testing.T, label string, cart m6Cart, itemID string) m6CartItem {
	t.Helper()
	for _, item := range cart.Items {
		if item.ID == itemID {
			return item
		}
	}
	t.Fatalf("%s: cart has no item with id %q (items=%d)", label, itemID, len(cart.Items))
	return m6CartItem{}
}

func m6CartAssertWarning(t *testing.T, label string, got m6CartWarning, code, itemID, message string) {
	t.Helper()
	m6AssertString(t, label+".code", got.Code, code)
	m6AssertString(t, label+".itemId", got.ItemID, itemID)
	m6AssertString(t, label+".message", got.Message, message)
}

func m6CartRawItems(t *testing.T, raw map[string]json.RawMessage) []json.RawMessage {
	t.Helper()
	return m5JSONArray(t, "raw cart.items", raw["items"])
}

func m6CartRawItem(t *testing.T, raw map[string]json.RawMessage, index int) map[string]json.RawMessage {
	t.Helper()
	items := m6CartRawItems(t, raw)
	if index < 0 || index >= len(items) {
		t.Fatalf("raw cart.items[%d] out of range (len=%d)", index, len(items))
	}
	return m5JSONObject(t, fmt.Sprintf("raw cart.items[%d]", index), items[index])
}

func m6CartUUID(t *testing.T, label, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("%s: parse UUID %q: %v", label, raw, err)
	}
	return id
}

func m6CartSortedUUIDStrings(ids ...uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	sort.Strings(out)
	return out
}

func m6CartExpectedKey(productID uuid.UUID, size, crust string, toppingIDs ...uuid.UUID) string {
	sorted := m6CartSortedUUIDStrings(toppingIDs...)
	return productID.String() + "|" + size + "|" + crust + "|" + strings.Join(sorted, ",")
}

func m6CartJoinIDs(ids []string) string {
	out := append([]string(nil), ids...)
	sort.Strings(out)
	return strings.Join(out, ",")
}

// --- DB helpers -------------------------------------------------------------

func m6CartDBItemState(t *testing.T, app *m3App, itemID string) (quantity int, unitPrice int64, key, toppingsJSON string) {
	t.Helper()
	err := app.pool.QueryRow(
		context.Background(),
		`SELECT quantity, unit_price_paise, customization_key, topping_ids::text FROM cart_items WHERE id = $1`,
		m6CartUUID(t, "item id", itemID),
	).Scan(&quantity, &unitPrice, &key, &toppingsJSON)
	if err != nil {
		t.Fatalf("query cart item %s: %v", itemID, err)
	}
	return quantity, unitPrice, key, toppingsJSON
}

func m6CartDBToppingRowIDs(t *testing.T, app *m3App, itemID string) []string {
	t.Helper()
	rows, err := app.pool.Query(
		context.Background(),
		`SELECT topping_id::text FROM cart_item_toppings WHERE cart_item_id = $1`,
		m6CartUUID(t, "item id", itemID),
	)
	if err != nil {
		t.Fatalf("query cart item toppings %s: %v", itemID, err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan cart item topping: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate cart item toppings: %v", err)
	}
	return ids
}

func m6CartAssertPersistedToppings(t *testing.T, label string, app *m3App, itemID string, wantIDs ...uuid.UUID) {
	t.Helper()
	_, _, _, toppingsJSON := m6CartDBItemState(t, app, itemID)
	var stored []string
	if err := json.Unmarshal([]byte(toppingsJSON), &stored); err != nil {
		t.Fatalf("%s: unmarshal topping_ids %q: %v", label, toppingsJSON, err)
	}
	want := m6CartSortedUUIDStrings(wantIDs...)
	if len(stored) != len(want) || strings.Join(stored, ",") != strings.Join(want, ",") {
		t.Errorf("%s: topping_ids = %v, want sorted canonical %v", label, stored, want)
	}
	rows := m6CartDBToppingRowIDs(t, app, itemID)
	if len(rows) != len(want) || m6CartJoinIDs(rows) != strings.Join(want, ",") {
		t.Errorf("%s: cart_item_toppings = %v, want %v", label, rows, want)
	}
}

// --- Concurrency helpers ----------------------------------------------------

type m6CartCall struct {
	Method string
	Path   string
	Token  string
	Body   []byte
}

type m6CartConcurrentResponse struct {
	Status int
	Body   []byte
	Header http.Header
}

func m6CartConcurrently(t *testing.T, app *m3App, calls []m6CartCall) []m6CartConcurrentResponse {
	t.Helper()
	handler := app.server.Handler()
	results := make([]m6CartConcurrentResponse, len(calls))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range calls {
		call := calls[i]
		if call.Method == "" {
			call.Method = http.MethodPost
		}
		wg.Add(1)
		go func(index int, c m6CartCall) {
			defer wg.Done()
			<-start
			var reader io.Reader
			if c.Body != nil {
				reader = bytes.NewReader(c.Body)
			}
			req := httptest.NewRequest(c.Method, c.Path, reader)
			req.RemoteAddr = "198.51.100.10:43210"
			if c.Body != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			if c.Token != "" {
				req.Header.Set("Authorization", "Bearer "+c.Token)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			results[index] = m6CartConcurrentResponse{
				Status: w.Code,
				Body:   append([]byte(nil), w.Body.Bytes()...),
				Header: w.Header().Clone(),
			}
		}(i, call)
	}
	close(start)
	wg.Wait()
	return results
}

func m6CartDecodeResultError(t *testing.T, label string, result m6CartConcurrentResponse) response.ErrorResponse {
	t.Helper()
	var env response.ErrorResponse
	if err := json.Unmarshal(result.Body, &env); err != nil {
		t.Fatalf("%s: decode error envelope: %v (body=%q)", label, err, string(result.Body))
	}
	if env.Error.RequestID == "" {
		t.Errorf("%s: error envelope missing requestId", label)
	}
	return env
}

// --- Tests ------------------------------------------------------------------

func TestM6CartAuthEmptyAndClearNoCart(t *testing.T) {
	app := newM5App(t)

	t.Run("anonymous requests are rejected with no-store", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodGet, m6CartPath, "", nil)
		m6CartExpectError(t, "anonymous GET cart", w, http.StatusUnauthorized, response.CodeUnauthenticated, "")
		m6CartAssertNoStore(t, "anonymous GET cart", w)

		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", "", map[string]any{"productId": "pepsi"})
		m6CartExpectError(t, "anonymous POST cart item", w, http.StatusUnauthorized, response.CodeUnauthenticated, "")
		m6CartAssertNoStore(t, "anonymous POST cart item", w)
	})

	auth := registerAndVerify(t, app, "m6-cart-empty@example.com", "Password123!")
	userID := m3UserID(t, app.pool, "m6-cart-empty@example.com")

	t.Run("empty GET returns absent cart without creating one", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodGet, m6CartPath, auth.AccessToken, nil)
		m6CartAssertNoStore(t, "GET cart", w)
		cart, raw := m6CartDecodeOK(t, "GET /api/v1/cart", w)
		m6CartAssertEmpty(t, "empty cart", cart, raw, nil)
		m6CartAssertTotals(t, "empty cart", cart, m6CartSeedTotals(0, 0, 0, 0, 49900))
		m6CartAssertUpdatedAtFresh(t, "empty cart.updatedAt", cart.UpdatedAt)
		m6AssertRawJSON(t, "empty cart raw.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "49900")
		m6AssertRawJSON(t, "empty cart raw.currency", raw["currency"], `"INR"`)
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 0 {
			t.Fatalf("carts rows after empty GET = %d, want 0", n)
		}

		// A second GET still does not create a cart.
		cart, raw = m6CartGetOK(t, app, auth.AccessToken)
		m6CartAssertEmpty(t, "second empty cart", cart, raw, nil)
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 0 {
			t.Fatalf("carts rows after repeated GET = %d, want 0", n)
		}
	})

	t.Run("DELETE cart without a cart is idempotent 204 and creates nothing", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			w := m6CartDo(t, app, http.MethodDelete, m6CartPath, auth.AccessToken, nil)
			if w.Code != http.StatusNoContent {
				t.Fatalf("DELETE cart #%d status = %d, want 204 (body=%q)", i+1, w.Code, w.Body.String())
			}
			if w.Body.Len() != 0 {
				t.Errorf("DELETE cart #%d body = %q, want empty", i+1, w.Body.String())
			}
			m6CartAssertNoStore(t, "DELETE cart", w)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 0 {
			t.Fatalf("carts rows after empty DELETE = %d, want 0", n)
		}
		cart, raw := m6CartGetOK(t, app, auth.AccessToken)
		m6CartAssertEmpty(t, "cart after empty DELETE", cart, raw, nil)
	})
}

func TestM6CartAddCanonicaliseMergeAndShape(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-add@example.com", "Password123!")

	margheritaID := m5ProductID(t, app, "margherita")
	pepsiID := m5ProductID(t, app, "pepsi")
	sundaeID := m5ProductID(t, app, "chocolate-sundae")
	cheeseID := m5ToppingID(t, app, "cheese")
	chickenID := m5ToppingID(t, app, "chicken")

	pizzaKey := m6CartExpectedKey(margheritaID, "medium", "thin", cheeseID, chickenID)
	pepsiKey := m6CartExpectedKey(pepsiID, "", "")
	sundaeKey := m6CartExpectedKey(sundaeID, "", "")

	t.Run("pizza accepts mixed-case UUID refs, slug toppings, duplicates, defaults quantity", func(t *testing.T) {
		body := map[string]any{
			"productId": strings.ToUpper(margheritaID.String()),
			"size":      "medium",
			"crust":     "thin",
			"toppingIds": []string{
				strings.ToUpper(cheeseID.String()),
				"chicken",
				strings.ToLower(cheeseID.String()),
			},
		}
		cart, raw := m6CartAddOK(t, app, auth.AccessToken, body)
		if cart.ID == nil {
			t.Fatalf("cart.id = null, want created cart UUID")
		}
		m6CartUUID(t, "cart.id", *cart.ID)
		if len(cart.Items) != 1 {
			t.Fatalf("items = %d, want 1", len(cart.Items))
		}
		item := cart.Items[0]
		m6CartUUID(t, "item.id", item.ID)
		m6AssertString(t, "item.customizationKey", item.CustomizationKey, pizzaKey)
		m6AssertString(t, "item.productId", item.ProductID, margheritaID.String())
		m6AssertString(t, "item.productSlug", item.ProductSlug, "margherita")
		m6AssertString(t, "item.name", item.Name, "Margherita Pizza")
		m6AssertString(t, "item.imageUrl", item.ImageURL, "/icons/images/menu/pizza/Isolated%20Margherita%20Pizza%20Delight.png")
		m6AssertString(t, "item.categoryType", item.CategoryType, "pizza")
		m6AssertStringPtr(t, "item.size", item.Size, m6StringPtr("medium"))
		m6AssertStringPtr(t, "item.crust", item.Crust, m6StringPtr("thin"))
		if len(item.Toppings) != 2 {
			t.Fatalf("item.toppings = %d, want 2", len(item.Toppings))
		}
		// DTO topping order follows the topping snapshot join order (sort_order, name, id).
		m6AssertTopping(t, "item.toppings[0]", item.Toppings[0], chickenID.String(), "chicken", "Chicken", 5000, false)
		m6AssertTopping(t, "item.toppings[1]", item.Toppings[1], cheeseID.String(), "cheese", "Cheese", 5000, true)
		m6AssertInt(t, "item.quantity", item.Quantity, 1)
		m6AssertInt64(t, "item.unitPricePaise", item.UnitPricePaise, 49900)
		m6AssertInt64(t, "item.lineTotalPaise", item.LineTotalPaise, 49900)
		m6AssertBool(t, "item.isAvailable", item.IsAvailable, true)
		m6AssertStringPtr(t, "item.unavailableReason", item.UnavailableReason, nil)
		m6CartAssertTotals(t, "pizza cart", cart, m6CartSeedTotals(1, 49900, 0, 49900, 0))
		if len(cart.Warnings) != 0 {
			t.Errorf("warnings = %v, want none", cart.Warnings)
		}
		m6CartAssertUpdatedAtFresh(t, "cart.updatedAt", cart.UpdatedAt)

		rawItem := m6CartRawItem(t, raw, 0)
		m6AssertRawJSON(t, "raw item.size", rawItem["size"], `"medium"`)
		m6AssertRawJSON(t, "raw item.crust", rawItem["crust"], `"thin"`)
		m6AssertRawJSON(t, "raw item.unavailableReason", rawItem["unavailableReason"], "null")

		quantity, unitPrice, key, _ := m6CartDBItemState(t, app, item.ID)
		if quantity != 1 || unitPrice != 49900 || key != pizzaKey {
			t.Errorf("persisted pizza line = qty %d unit %d key %q, want qty 1 unit 49900 key %q", quantity, unitPrice, key, pizzaKey)
		}
		m6CartAssertPersistedToppings(t, "pizza toppings", app, item.ID, cheeseID, chickenID)
	})

	var cart m6Cart
	var raw map[string]json.RawMessage
	var pizzaItemID, pepsiItemID string

	t.Run("beverage explicit nulls and omitted optional toppingIds", func(t *testing.T) {
		body := map[string]any{
			"productId": "pepsi",
			"size":      nil,
			"crust":     nil,
			"quantity":  2,
		}
		cart, raw = m6CartAddOK(t, app, auth.AccessToken, body)
		if len(cart.Items) != 2 {
			t.Fatalf("items = %d, want 2", len(cart.Items))
		}
		pizzaItemID = cart.Items[0].ID
		pepsiItemID = cart.Items[1].ID
		item := cart.Items[1]
		m6AssertString(t, "pepsi.customizationKey", item.CustomizationKey, pepsiKey)
		m6AssertString(t, "pepsi.productId", item.ProductID, pepsiID.String())
		m6AssertString(t, "pepsi.productSlug", item.ProductSlug, "pepsi")
		m6AssertString(t, "pepsi.name", item.Name, "Pepsi")
		m6AssertString(t, "pepsi.imageUrl", item.ImageURL, "/icons/images/menu/beverages/HD%20Cold%20Pepsi%20Soda%20Can%20Transparent%20PNG.png")
		m6AssertString(t, "pepsi.categoryType", item.CategoryType, "beverage")
		m6AssertStringPtr(t, "pepsi.size", item.Size, nil)
		m6AssertStringPtr(t, "pepsi.crust", item.Crust, nil)
		if item.Toppings == nil || len(item.Toppings) != 0 {
			t.Errorf("pepsi.toppings = %#v, want non-nil empty slice", item.Toppings)
		}
		m6AssertInt(t, "pepsi.quantity", item.Quantity, 2)
		m6AssertInt64(t, "pepsi.unitPricePaise", item.UnitPricePaise, 6000)
		m6AssertInt64(t, "pepsi.lineTotalPaise", item.LineTotalPaise, 12000)
		m6AssertBool(t, "pepsi.isAvailable", item.IsAvailable, true)
		m6AssertStringPtr(t, "pepsi.unavailableReason", item.UnavailableReason, nil)
		m6CartAssertTotals(t, "pizza+pepsi", cart, m6CartSeedTotals(3, 61900, 0, 61900, 0))

		rawItem := m6CartRawItem(t, raw, 1)
		m6AssertRawJSON(t, "raw pepsi.size", rawItem["size"], "null")
		m6AssertRawJSON(t, "raw pepsi.crust", rawItem["crust"], "null")
		m6AssertRawJSON(t, "raw pepsi.toppings", rawItem["toppings"], "[]")
		m6AssertRawJSON(t, "raw pepsi.unavailableReason", rawItem["unavailableReason"], "null")

		quantity, unitPrice, key, _ := m6CartDBItemState(t, app, item.ID)
		if quantity != 2 || unitPrice != 6000 || key != pepsiKey {
			t.Errorf("persisted pepsi line = qty %d unit %d key %q, want qty 2 unit 6000 key %q", quantity, unitPrice, key, pepsiKey)
		}
		m6CartAssertPersistedToppings(t, "pepsi toppings", app, item.ID)
	})

	t.Run("dessert accepts productId only, defaults quantity, UUID case canonicalised", func(t *testing.T) {
		cart, raw = m6CartAddOK(t, app, auth.AccessToken, map[string]any{
			"productId": strings.ToUpper(sundaeID.String()),
		})
		if len(cart.Items) != 3 {
			t.Fatalf("items = %d, want 3", len(cart.Items))
		}
		if got := []string{cart.Items[0].ID, cart.Items[1].ID}; got[0] != pizzaItemID || got[1] != pepsiItemID {
			t.Errorf("existing item ids changed/reordered: got %v, want [%s %s]", got, pizzaItemID, pepsiItemID)
		}
		item := cart.Items[2]
		m6AssertString(t, "sundae.customizationKey", item.CustomizationKey, sundaeKey)
		m6AssertString(t, "sundae.productId", item.ProductID, sundaeID.String())
		m6AssertString(t, "sundae.productSlug", item.ProductSlug, "chocolate-sundae")
		m6AssertString(t, "sundae.name", item.Name, "Chocolate Sundae")
		m6AssertString(t, "sundae.imageUrl", item.ImageURL, "/icons/images/menu/desserts/Chocolate%20Sundae%20with%20Cherry%20and%20Wafers.png")
		m6AssertString(t, "sundae.categoryType", item.CategoryType, "dessert")
		m6AssertStringPtr(t, "sundae.size", item.Size, nil)
		m6AssertStringPtr(t, "sundae.crust", item.Crust, nil)
		if item.Toppings == nil || len(item.Toppings) != 0 {
			t.Errorf("sundae.toppings = %#v, want non-nil empty slice", item.Toppings)
		}
		m6AssertInt(t, "sundae.quantity", item.Quantity, 1)
		m6AssertInt64(t, "sundae.unitPricePaise", item.UnitPricePaise, 14900)
		m6AssertInt64(t, "sundae.lineTotalPaise", item.LineTotalPaise, 14900)
		m6CartAssertTotals(t, "pizza+pepsi+sundae", cart, m6CartSeedTotals(4, 76800, 0, 76800, 0))

		quantity, unitPrice, key, _ := m6CartDBItemState(t, app, item.ID)
		if quantity != 1 || unitPrice != 14900 || key != sundaeKey {
			t.Errorf("persisted sundae line = qty %d unit %d key %q, want qty 1 unit 14900 key %q", quantity, unitPrice, key, sundaeKey)
		}
		m6CartAssertPersistedToppings(t, "sundae toppings", app, item.ID)

		rawItem := m6CartRawItem(t, raw, 2)
		m6AssertRawJSON(t, "raw sundae.size", rawItem["size"], "null")
		m6AssertRawJSON(t, "raw sundae.crust", rawItem["crust"], "null")
		m6AssertRawJSON(t, "raw sundae.toppings", rawItem["toppings"], "[]")
	})

	t.Run("reordered duplicate refs merge into the same line and refresh quantity/price", func(t *testing.T) {
		body := map[string]any{
			"productId": strings.ToLower(margheritaID.String()),
			"size":      " medium ",
			"crust":     " thin ",
			"toppingIds": []string{
				"chicken",
				strings.ToUpper(cheeseID.String()),
				"cheese",
			},
			"quantity": 2,
		}
		cart, _ = m6CartAddOK(t, app, auth.AccessToken, body)
		if len(cart.Items) != 3 {
			t.Fatalf("items after merge = %d, want 3 distinct lines", len(cart.Items))
		}
		if cart.Items[0].ID != pizzaItemID {
			t.Errorf("merged pizza line id = %q, want existing %q", cart.Items[0].ID, pizzaItemID)
		}
		item := cart.Items[0]
		m6AssertString(t, "merged.customizationKey", item.CustomizationKey, pizzaKey)
		m6AssertInt(t, "merged.quantity", item.Quantity, 3)
		m6AssertInt64(t, "merged.unitPricePaise", item.UnitPricePaise, 49900)
		m6AssertInt64(t, "merged.lineTotalPaise", item.LineTotalPaise, 149700)
		if len(item.Toppings) != 2 {
			t.Fatalf("merged.toppings = %d, want 2", len(item.Toppings))
		}
		m6CartAssertTotals(t, "merged cart", cart, m6CartSeedTotals(6, 176600, 0, 176600, 0))

		quantity, unitPrice, key, _ := m6CartDBItemState(t, app, item.ID)
		if quantity != 3 || unitPrice != 49900 || key != pizzaKey {
			t.Errorf("persisted merged pizza = qty %d unit %d key %q, want qty 3 unit 49900 key %q", quantity, unitPrice, key, pizzaKey)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items WHERE cart_id = $1`, m6CartUUID(t, "cart id", *cart.ID)); n != 3 {
			t.Errorf("persisted cart_items count = %d, want 3", n)
		}
		m6CartAssertPersistedToppings(t, "merged pizza toppings", app, item.ID, cheeseID, chickenID)
	})
}

func TestM6CartValidationStrictBodiesNoCart(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-validation@example.com", "Password123!")
	userID := m3UserID(t, app.pool, "m6-cart-validation@example.com")

	extraSlugs := make([]string, 0, 8)
	for i := 1; i <= 8; i++ {
		id := uuid.New()
		slug := fmt.Sprintf("extra-%d", i)
		extraSlugs = append(extraSlugs, slug)
		m5Exec(t, app,
			`INSERT INTO toppings (id, slug, name, price_paise, is_veg, sort_order) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, slug, fmt.Sprintf("Extra %d", i), int64(5000), true, 10+i,
		)
	}

	assertNoCart := func(label string) {
		t.Helper()
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 0 {
			t.Fatalf("%s: carts rows = %d, want 0", label, n)
		}
	}

	t.Run("strict bodies reject malformed JSON, unknown fields and client prices", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, `{"productId":`)
		m6CartExpectInvalidBody(t, "malformed JSON", w)
		m6CartAssertNoStore(t, "malformed JSON", w)

		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{
			"productId":      "pepsi",
			"quantity":       1,
			"pricePaise":     1,
			"unitPricePaise": 1,
		})
		m6CartExpectInvalidBody(t, "client price fields", w)

		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{
			"productId": "pepsi",
			"quantity":  "2",
		})
		m6CartExpectInvalidBody(t, "quantity wrong type", w)

		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{
			"productId": "pepsi",
			"quantity":  1,
			"unknown":   true,
		})
		m6CartExpectInvalidBody(t, "unknown field", w)
		assertNoCart("strict body failures")
	})

	t.Run("bare-field validation details", func(t *testing.T) {
		cases := []struct {
			name    string
			body    any
			details []string
		}{
			{
				name:    "missing productId",
				body:    map[string]any{"quantity": 1},
				details: []string{"productId|is required"},
			},
			{
				name:    "unknown productId",
				body:    map[string]any{"productId": "no-such-product", "quantity": 1},
				details: []string{"productId|must be an existing product"},
			},
			{
				name:    "pizza missing size and crust",
				body:    map[string]any{"productId": "margherita", "quantity": 1},
				details: []string{"size|is required for pizzas", "crust|is required for pizzas"},
			},
			{
				name: "pizza explicit null size and crust",
				body: map[string]any{
					"productId": "margherita",
					"size":      nil,
					"crust":     nil,
					"quantity":  1,
				},
				details: []string{"size|is required for pizzas", "crust|is required for pizzas"},
			},
			{
				name: "unknown size and crust",
				body: map[string]any{
					"productId": "margherita",
					"size":      "gigantic",
					"crust":     "stuffed",
					"quantity":  1,
				},
				details: []string{"size|must be an existing size", "crust|must be an existing crust"},
			},
			{
				name: "unknown topping reference positional detail",
				body: map[string]any{
					"productId":  "margherita",
					"size":       "small",
					"crust":      "thin",
					"toppingIds": []string{"cheese", "not-a-topping"},
					"quantity":   1,
				},
				details: []string{"toppingIds[1]|must be an existing topping"},
			},
			{
				name: "non-pizza rejects size crust and toppings",
				body: map[string]any{
					"productId":  "pepsi",
					"size":       "small",
					"crust":      "thin",
					"toppingIds": []string{"cheese"},
					"quantity":   1,
				},
				details: []string{
					"size|must be omitted for non-pizza items",
					"crust|must be omitted for non-pizza items",
					"toppingIds|toppings are only allowed on pizzas",
				},
			},
			{
				name: "quantity zero",
				body: map[string]any{
					"productId": "margherita",
					"size":      "small",
					"crust":     "thin",
					"quantity":  0,
				},
				details: []string{"quantity|must be between 1 and 20"},
			},
			{
				name: "quantity negative",
				body: map[string]any{
					"productId": "margherita",
					"size":      "small",
					"crust":     "thin",
					"quantity":  -1,
				},
				details: []string{"quantity|must be between 1 and 20"},
			},
			{
				name: "quantity twenty one",
				body: map[string]any{
					"productId": "margherita",
					"size":      "small",
					"crust":     "thin",
					"quantity":  21,
				},
				details: []string{"quantity|must be between 1 and 20"},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, tc.body)
				m6CartExpectValidation(t, tc.name, w, tc.details...)
				assertNoCart(tc.name)
			})
		}
	})

	t.Run("more than ten distinct toppings rejected at toppingIds", func(t *testing.T) {
		toppings := []string{"chicken", "jalapeno", "cheese"}
		toppings = append(toppings, extraSlugs...)
		if len(toppings) != 11 {
			t.Fatalf("test setup: toppings = %d, want 11", len(toppings))
		}
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{
			"productId":  "margherita",
			"size":       "small",
			"crust":      "thin",
			"toppingIds": toppings,
			"quantity":   1,
		})
		m6CartExpectValidation(t, "11 distinct toppings", w, "toppingIds|must contain at most 10 distinct toppings")
		assertNoCart("11 distinct toppings")
	})
}

func TestM6CartUnavailableRetentionWarningsAndRejection(t *testing.T) {
	app := newM5App(t)
	alice := registerAndVerify(t, app, "m6-cart-unavailable-a@example.com", "Password123!")
	bob := registerAndVerify(t, app, "m6-cart-unavailable-b@example.com", "Password123!")
	aliceID := m3UserID(t, app.pool, "m6-cart-unavailable-a@example.com")
	bobID := m3UserID(t, app.pool, "m6-cart-unavailable-b@example.com")

	// Build three lines while everything is available.
	mustAdd := func(body any) m6Cart {
		t.Helper()
		cart, _ := m6CartAddOK(t, app, alice.AccessToken, body)
		return cart
	}
	mustAdd(map[string]any{"productId": "pepsi", "quantity": 2})
	mustAdd(map[string]any{
		"productId":  "margherita",
		"size":       "small",
		"crust":      "thin",
		"toppingIds": []string{"cheese"},
		"quantity":   1,
	})
	cart := mustAdd(map[string]any{
		"productId": "four-cheese",
		"size":      "large",
		"crust":     "thick",
		"quantity":  1,
	})
	if len(cart.Items) != 3 {
		t.Fatalf("setup items = %d, want 3", len(cart.Items))
	}
	m6CartAssertTotals(t, "setup cart", cart, m6CartSeedTotals(4, 121800, 0, 121800, 0))
	pepsiItemID := cart.Items[0].ID
	toppingItemID := cart.Items[1].ID
	optionItemID := cart.Items[2].ID

	// Make one line product-unavailable, one topping-unavailable, one
	// option-unavailable, and soft-delete a product for rejection probes.
	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepsi'`)
	m5Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'cheese'`)
	m5Exec(t, app, `UPDATE crusts SET is_active = false WHERE slug = 'thick'`)
	m5Exec(t, app, `UPDATE sizes SET is_active = false WHERE slug = 'large'`)
	m5Exec(t, app, `UPDATE products SET deleted_at = now(), is_available = true WHERE slug = 'chocolate-sundae'`)

	t.Run("existing unavailable lines are retained with warnings and excluded from totals", func(t *testing.T) {
		cart, raw := m6CartGetOK(t, app, alice.AccessToken)
		if len(cart.Items) != 3 {
			t.Fatalf("items = %d, want 3 retained lines", len(cart.Items))
		}
		if cart.Items[0].ID != pepsiItemID || cart.Items[1].ID != toppingItemID || cart.Items[2].ID != optionItemID {
			t.Errorf("item order/ids changed: got [%s %s %s]", cart.Items[0].ID, cart.Items[1].ID, cart.Items[2].ID)
		}

		type lineWant struct {
			slug     string
			reason   string
			message  string
			unit     int64
			line     int64
			quantity int
		}
		wants := []lineWant{
			{slug: "pepsi", reason: "PRODUCT_UNAVAILABLE", message: "This product is currently unavailable.", unit: 6000, line: 12000, quantity: 2},
			{slug: "margherita", reason: "TOPPING_UNAVAILABLE", message: "One or more selected toppings are currently unavailable.", unit: 34900, line: 34900, quantity: 1},
			{slug: "four-cheese", reason: "OPTION_UNAVAILABLE", message: "One or more selected options are currently unavailable.", unit: 74900, line: 74900, quantity: 1},
		}
		for i, want := range wants {
			item := cart.Items[i]
			m6AssertString(t, fmt.Sprintf("items[%d].productSlug", i), item.ProductSlug, want.slug)
			m6AssertBool(t, fmt.Sprintf("items[%d].isAvailable", i), item.IsAvailable, false)
			m6AssertStringPtr(t, fmt.Sprintf("items[%d].unavailableReason", i), item.UnavailableReason, m6StringPtr(want.reason))
			m6AssertInt(t, fmt.Sprintf("items[%d].quantity", i), item.Quantity, want.quantity)
			m6AssertInt64(t, fmt.Sprintf("items[%d].unitPricePaise", i), item.UnitPricePaise, want.unit)
			m6AssertInt64(t, fmt.Sprintf("items[%d].lineTotalPaise", i), item.LineTotalPaise, want.line)
			m6CartAssertWarning(t, fmt.Sprintf("warnings[%d]", i), cart.Warnings[i], want.reason, item.ID, want.message)
			rawItem := m6CartRawItem(t, raw, i)
			m6AssertRawJSON(t, fmt.Sprintf("raw items[%d].unavailableReason", i), rawItem["unavailableReason"], fmt.Sprintf("%q", want.reason))
		}
		if len(cart.Warnings) != 3 {
			t.Fatalf("warnings = %d, want 3", len(cart.Warnings))
		}
		m6CartAssertTotals(t, "all unavailable", cart, m6CartSeedTotals(4, 0, 0, 0, 49900))
	})

	t.Run("available line still contributes while unavailable lines remain warned", func(t *testing.T) {
		cart, _ := m6CartAddOK(t, app, alice.AccessToken, map[string]any{
			"productId": "pepperoni",
			"size":      "small",
			"crust":     "thin",
			"quantity":  1,
		})
		if len(cart.Items) != 4 || len(cart.Warnings) != 3 {
			t.Fatalf("items/warnings = %d/%d, want 4/3", len(cart.Items), len(cart.Warnings))
		}
		m6AssertString(t, "new item productSlug", cart.Items[3].ProductSlug, "pepperoni")
		m6AssertBool(t, "new item isAvailable", cart.Items[3].IsAvailable, true)
		m6CartAssertTotals(t, "available+suspect", cart, m6CartSeedTotals(5, 39900, 4900, 44800, 10000))
	})

	t.Run("PATCH unavailable line succeeds and refreshes persisted current price", func(t *testing.T) {
		m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'pepsi'`, int64(6500))
		cart, _ := m6CartPatchOK(t, app, alice.AccessToken, pepsiItemID, map[string]any{"quantity": 3})
		if len(cart.Items) != 4 || len(cart.Warnings) != 3 {
			t.Fatalf("items/warnings = %d/%d, want 4/3", len(cart.Items), len(cart.Warnings))
		}
		item := m6CartItemByID(t, "patched pepsi", cart, pepsiItemID)
		m6AssertInt(t, "patched quantity", item.Quantity, 3)
		m6AssertInt64(t, "patched unit price", item.UnitPricePaise, 6500)
		m6AssertInt64(t, "patched line total", item.LineTotalPaise, 19500)
		m6AssertBool(t, "patched isAvailable", item.IsAvailable, false)
		m6AssertStringPtr(t, "patched unavailableReason", item.UnavailableReason, m6StringPtr("PRODUCT_UNAVAILABLE"))
		if len(cart.Warnings) != 3 || cart.Warnings[0].Code != "PRODUCT_UNAVAILABLE" || cart.Warnings[0].ItemID != pepsiItemID {
			t.Errorf("warnings = %+v, want product warning for %s", cart.Warnings, pepsiItemID)
		}
		m6CartAssertTotals(t, "patched unavailable", cart, m6CartSeedTotals(6, 39900, 4900, 44800, 10000))

		quantity, unitPrice, _, _ := m6CartDBItemState(t, app, pepsiItemID)
		if quantity != 3 || unitPrice != 6500 {
			t.Errorf("persisted unavailable pepsi = qty %d unit %d, want qty 3 unit 6500", quantity, unitPrice)
		}
	})

	t.Run("DELETE unavailable line removes it, its warning and cascades toppings", func(t *testing.T) {
		cart, _ := m6CartDeleteItemOK(t, app, alice.AccessToken, toppingItemID)
		if len(cart.Items) != 3 || len(cart.Warnings) != 2 {
			t.Fatalf("items/warnings = %d/%d, want 3/2", len(cart.Items), len(cart.Warnings))
		}
		for _, item := range cart.Items {
			if item.ID == toppingItemID {
				t.Errorf("deleted unavailable item %s still present", toppingItemID)
			}
		}
		for _, warning := range cart.Warnings {
			if warning.ItemID == toppingItemID {
				t.Errorf("deleted unavailable item warning still present: %+v", warning)
			}
		}
		if n := len(m6CartDBToppingRowIDs(t, app, toppingItemID)); n != 0 {
			t.Errorf("cascaded topping rows for deleted item = %d, want 0", n)
		}
		m6CartAssertTotals(t, "after deleting unavailable", cart, m6CartSeedTotals(5, 39900, 4900, 44800, 10000))
	})

	t.Run("unavailable/deleted/inactive adds return 409 without creating a cart", func(t *testing.T) {
		cases := []struct {
			name    string
			body    map[string]any
			message string
		}{
			{
				name:    "unavailable product",
				body:    map[string]any{"productId": "pepsi", "quantity": 1},
				message: "This product is currently unavailable.",
			},
			{
				name: "unavailable topping",
				body: map[string]any{
					"productId":  "margherita",
					"size":       "small",
					"crust":      "thin",
					"toppingIds": []string{"cheese"},
					"quantity":   1,
				},
				message: "One or more selected toppings are currently unavailable.",
			},
			{
				name: "inactive crust option",
				body: map[string]any{
					"productId": "hawaiian",
					"size":      "small",
					"crust":     "thick",
					"quantity":  1,
				},
				message: "One or more selected options are currently unavailable.",
			},
			{
				name: "inactive size option",
				body: map[string]any{
					"productId": "hawaiian",
					"size":      "large",
					"crust":     "thin",
					"quantity":  1,
				},
				message: "One or more selected options are currently unavailable.",
			},
			{
				name:    "soft-deleted product",
				body:    map[string]any{"productId": "chocolate-sundae", "quantity": 1},
				message: "This product is currently unavailable.",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", bob.AccessToken, tc.body)
				m6CartExpectError(t, tc.name, w, http.StatusConflict, response.CodeProductUnavailable, tc.message)
				if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, bobID); n != 0 {
					t.Fatalf("%s: carts rows for bob = %d, want 0", tc.name, n)
				}
			})
		}
		// Sanity: alice still has her cart; bob's rejections never touched it.
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, aliceID); n != 1 {
			t.Errorf("alice carts rows = %d, want 1", n)
		}
	})
}

func TestM6CartLivePriceRefreshAndPersistedWrite(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-prices@example.com", "Password123!")
	margheritaID := m5ProductID(t, app, "margherita")
	cheeseID := m5ToppingID(t, app, "cheese")

	cart, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{
		"productId":  "margherita",
		"size":       "small",
		"crust":      "thin",
		"toppingIds": []string{"cheese"},
		"quantity":   2,
	})
	if len(cart.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(cart.Items))
	}
	itemID := cart.Items[0].ID
	m6AssertInt64(t, "initial unit", cart.Items[0].UnitPricePaise, 34900)
	m6CartAssertTotals(t, "initial", cart, m6CartSeedTotals(2, 69800, 0, 69800, 0))

	assertGET := func(label string, wantTotals m6CartTotals) m6Cart {
		t.Helper()
		got, _ := m6CartGetOK(t, app, auth.AccessToken)
		if len(got.Items) != 1 {
			t.Fatalf("%s: items = %d, want 1", label, len(got.Items))
		}
		m6AssertString(t, label+".customizationKey", got.Items[0].CustomizationKey, m6CartExpectedKey(margheritaID, "small", "thin", cheeseID))
		m6CartAssertTotals(t, label, got, wantTotals)
		return got
	}

	m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'margherita'`, int64(31000))
	got := assertGET("after base price", m6CartSeedTotals(2, 72000, 0, 72000, 0))
	m6AssertInt64(t, "after base price unit", got.Items[0].UnitPricePaise, 36000)
	m6AssertInt64(t, "after base price line", got.Items[0].LineTotalPaise, 72000)

	m5Exec(t, app, `UPDATE sizes SET price_delta_paise = $1 WHERE slug = 'small'`, int64(2000))
	got = assertGET("after size delta", m6CartSeedTotals(2, 76000, 0, 76000, 0))
	m6AssertInt64(t, "after size delta unit", got.Items[0].UnitPricePaise, 38000)
	m6AssertInt64(t, "after size delta line", got.Items[0].LineTotalPaise, 76000)

	m5Exec(t, app, `UPDATE crusts SET price_delta_paise = $1 WHERE slug = 'thin'`, int64(1500))
	got = assertGET("after crust delta", m6CartSeedTotals(2, 79000, 0, 79000, 0))
	m6AssertInt64(t, "after crust delta unit", got.Items[0].UnitPricePaise, 39500)

	m5Exec(t, app, `UPDATE toppings SET price_paise = $1 WHERE slug = 'cheese'`, int64(6000))
	got = assertGET("after topping price", m6CartSeedTotals(2, 81000, 0, 81000, 0))
	m6AssertInt64(t, "after topping price unit", got.Items[0].UnitPricePaise, 40500)
	m6AssertInt64(t, "after topping price topping", got.Items[0].Toppings[0].PricePaise, 6000)

	m5Exec(t, app,
		`UPDATE restaurants SET delivery_fee_paise = $1, free_delivery_threshold_paise = $2, min_order_paise = $3, estimated_delivery_minutes = $4`,
		int64(5900), int64(100000), int64(95000), 55,
	)
	got = assertGET("after restaurant config", m6CartTotals{
		ItemCount:  2,
		Subtotal:   81000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      86900,
		Currency:   "INR",
		Threshold:  m6Int64Ptr(100000),
		AmountFree: 19000,
		MinOrder:   95000,
		AmountMin:  14000,
		ETA:        55,
	})
	m6AssertInt64(t, "after restaurant config unit", got.Items[0].UnitPricePaise, 40500)

	// Merge refreshes and persists the unit price from the current snapshot.
	m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'margherita'`, int64(32000))
	merged, raw := m6CartAddOK(t, app, auth.AccessToken, map[string]any{
		"productId":  "margherita",
		"size":       "small",
		"crust":      "thin",
		"toppingIds": []string{"cheese"},
		"quantity":   1,
	})
	if len(merged.Items) != 1 {
		t.Fatalf("merged items = %d, want 1", len(merged.Items))
	}
	if merged.Items[0].ID != itemID {
		t.Errorf("merged item id = %q, want %q", merged.Items[0].ID, itemID)
	}
	m6AssertInt(t, "merged quantity", merged.Items[0].Quantity, 3)
	m6AssertInt64(t, "merged unit", merged.Items[0].UnitPricePaise, 41500)
	m6AssertInt64(t, "merged line", merged.Items[0].LineTotalPaise, 124500)
	m6CartAssertTotals(t, "merged refreshed", merged, m6CartTotals{
		ItemCount:  3,
		Subtotal:   124500,
		Fee:        0,
		Discount:   0,
		Tax:        0,
		Total:      124500,
		Currency:   "INR",
		Threshold:  m6Int64Ptr(100000),
		AmountFree: 0,
		MinOrder:   95000,
		AmountMin:  0,
		ETA:        55,
	})
	m6AssertRawJSON(t, "merged threshold", raw["freeDeliveryThresholdPaise"], "100000")
	quantity, unitPrice, _, _ := m6CartDBItemState(t, app, itemID)
	if quantity != 3 || unitPrice != 41500 {
		t.Errorf("persisted merged item = qty %d unit %d, want qty 3 unit 41500", quantity, unitPrice)
	}

	// PATCH also refreshes and persists the unit price after a topping change.
	m5Exec(t, app, `UPDATE toppings SET price_paise = $1 WHERE slug = 'cheese'`, int64(7000))
	patched, _ := m6CartPatchOK(t, app, auth.AccessToken, itemID, map[string]any{"quantity": 2})
	if len(patched.Items) != 1 {
		t.Fatalf("patched items = %d, want 1", len(patched.Items))
	}
	m6AssertInt64(t, "patched unit", patched.Items[0].UnitPricePaise, 42500)
	m6AssertInt64(t, "patched line", patched.Items[0].LineTotalPaise, 85000)
	m6AssertInt64(t, "patched topping price", patched.Items[0].Toppings[0].PricePaise, 7000)
	m6CartAssertTotals(t, "patched refreshed", patched, m6CartTotals{
		ItemCount:  2,
		Subtotal:   85000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      90900,
		Currency:   "INR",
		Threshold:  m6Int64Ptr(100000),
		AmountFree: 15000,
		MinOrder:   95000,
		AmountMin:  10000,
		ETA:        55,
	})
	quantity, unitPrice, _, _ = m6CartDBItemState(t, app, itemID)
	if quantity != 2 || unitPrice != 42500 {
		t.Errorf("persisted patched item = qty %d unit %d, want qty 2 unit 42500", quantity, unitPrice)
	}
}

func TestM6CartLifecycleUpdateDeleteAndClear(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-lifecycle@example.com", "Password123!")
	userID := m3UserID(t, app.pool, "m6-cart-lifecycle@example.com")

	_, _ = m6CartAddOK(t, app, auth.AccessToken, map[string]any{
		"productId":  "margherita",
		"size":       "small",
		"crust":      "thin",
		"toppingIds": []string{"cheese"},
		"quantity":   1,
	})
	_, _ = m6CartAddOK(t, app, auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 2})
	cart, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{"productId": "chocolate-sundae"})
	if len(cart.Items) != 3 {
		t.Fatalf("setup items = %d, want 3", len(cart.Items))
	}
	cartID := *cart.ID
	pizzaID := cart.Items[0].ID
	pepsiID := cart.Items[1].ID
	sundaeID := cart.Items[2].ID
	m6CartAssertTotals(t, "setup", cart, m6CartSeedTotals(4, 61800, 0, 61800, 0))

	t.Run("PATCH strict validation leaves the line and cart unchanged", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+pizzaID, auth.AccessToken, map[string]any{})
		m6CartExpectValidation(t, "PATCH missing quantity", w, "quantity|is required")

		w = m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+pizzaID, auth.AccessToken, map[string]any{"quantity": 2, "pricePaise": 1})
		m6CartExpectInvalidBody(t, "PATCH unknown/client price field", w)

		for _, qty := range []int{-1, 21} {
			w = m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+pizzaID, auth.AccessToken, map[string]any{"quantity": qty})
			m6CartExpectValidation(t, fmt.Sprintf("PATCH quantity %d", qty), w, "quantity|must be between 0 and 20")
		}
		quantity, _, _, _ := m6CartDBItemState(t, app, pizzaID)
		if quantity != 1 {
			t.Errorf("persisted pizza quantity after invalid PATCH = %d, want 1", quantity)
		}
	})

	t.Run("PATCH updates exact quantities 1..20 and returns refreshed cart", func(t *testing.T) {
		updated, _ := m6CartPatchOK(t, app, auth.AccessToken, pizzaID, map[string]any{"quantity": 20})
		item := m6CartItemByID(t, "pizza qty20", updated, pizzaID)
		m6AssertInt(t, "pizza qty20 quantity", item.Quantity, 20)
		m6AssertInt64(t, "pizza qty20 line", item.LineTotalPaise, 698000)
		m6CartAssertTotals(t, "pizza qty20", updated, m6CartSeedTotals(23, 724900, 0, 724900, 0))

		updated, _ = m6CartPatchOK(t, app, auth.AccessToken, pizzaID, map[string]any{"quantity": 1})
		item = m6CartItemByID(t, "pizza qty1", updated, pizzaID)
		m6AssertInt(t, "pizza qty1 quantity", item.Quantity, 1)
		m6CartAssertTotals(t, "pizza qty1", updated, m6CartSeedTotals(4, 61800, 0, 61800, 0))

		updated, _ = m6CartPatchOK(t, app, auth.AccessToken, pepsiID, map[string]any{"quantity": 20})
		item = m6CartItemByID(t, "pepsi qty20", updated, pepsiID)
		m6AssertInt(t, "pepsi qty20 quantity", item.Quantity, 20)
		m6AssertInt64(t, "pepsi qty20 line", item.LineTotalPaise, 120000)
		m6CartAssertTotals(t, "pepsi qty20", updated, m6CartSeedTotals(22, 169800, 0, 169800, 0))

		updated, _ = m6CartPatchOK(t, app, auth.AccessToken, pepsiID, map[string]any{"quantity": 1})
		item = m6CartItemByID(t, "pepsi qty1", updated, pepsiID)
		m6AssertInt(t, "pepsi qty1 quantity", item.Quantity, 1)
		m6CartAssertTotals(t, "pepsi qty1", updated, m6CartSeedTotals(3, 55800, 0, 55800, 0))
	})

	t.Run("PATCH quantity 0 deletes the line, cascades toppings and keeps the cart", func(t *testing.T) {
		updated, _ := m6CartPatchOK(t, app, auth.AccessToken, pizzaID, map[string]any{"quantity": 0})
		if updated.ID == nil || *updated.ID != cartID {
			t.Errorf("cart id after delete-line = %v, want %s", updated.ID, cartID)
		}
		if len(updated.Items) != 2 {
			t.Fatalf("items after PATCH 0 = %d, want 2", len(updated.Items))
		}
		for _, item := range updated.Items {
			if item.ID == pizzaID {
				t.Errorf("deleted pizza line %s still present", pizzaID)
			}
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items WHERE id = $1`, m6CartUUID(t, "pizza id", pizzaID)); n != 0 {
			t.Errorf("persisted deleted pizza rows = %d, want 0", n)
		}
		if n := len(m6CartDBToppingRowIDs(t, app, pizzaID)); n != 0 {
			t.Errorf("cascaded pizza topping rows = %d, want 0", n)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE id = $1`, m6CartUUID(t, "cart id", cartID)); n != 1 {
			t.Errorf("carts rows after PATCH 0 = %d, want 1", n)
		}
		m6CartAssertTotals(t, "after PATCH 0", updated, m6CartSeedTotals(2, 20900, 4900, 25800, 29000))
	})

	t.Run("DELETE item removes owned line and last-line delete keeps cart row", func(t *testing.T) {
		updated, _ := m6CartDeleteItemOK(t, app, auth.AccessToken, pepsiID)
		if len(updated.Items) != 1 || updated.Items[0].ID != sundaeID {
			t.Fatalf("items after DELETE pepsi = %+v, want only sundae %s", updated.Items, sundaeID)
		}
		m6AssertString(t, "remaining cart id", *updated.ID, cartID)

		updated, raw := m6CartDeleteItemOK(t, app, auth.AccessToken, sundaeID)
		m6CartAssertEmpty(t, "cart after deleting last item", updated, raw, &cartID)
		m6CartAssertTotals(t, "cart after deleting last item", updated, m6CartSeedTotals(0, 0, 0, 0, 49900))
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 1 {
			t.Errorf("carts rows after deleting last item = %d, want 1 (no silent deletion)", n)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items WHERE cart_id = $1`, m6CartUUID(t, "cart id", cartID)); n != 0 {
			t.Errorf("cart_items rows after deleting last item = %d, want 0", n)
		}
	})

	t.Run("DELETE cart keeps existing cart row, is idempotent and clears items/cascades", func(t *testing.T) {
		cartAfter, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{
			"productId":  "margherita",
			"size":       "small",
			"crust":      "thin",
			"toppingIds": []string{"cheese"},
			"quantity":   1,
		})
		if cartAfter.ID == nil || *cartAfter.ID != cartID {
			t.Fatalf("add after clearing returned cart id %v, want existing %s", cartAfter.ID, cartID)
		}
		toppingLineID := cartAfter.Items[0].ID
		_, _ = m6CartAddOK(t, app, auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 1})

		time.Sleep(5 * time.Millisecond)
		before := queryString(t, app.pool, `SELECT updated_at::text FROM carts WHERE id = $1`, m6CartUUID(t, "cart id", cartID))
		w := m6CartDo(t, app, http.MethodDelete, m6CartPath, auth.AccessToken, nil)
		if w.Code != http.StatusNoContent {
			t.Fatalf("DELETE cart status = %d, want 204 (body=%q)", w.Code, w.Body.String())
		}
		if w.Body.Len() != 0 {
			t.Errorf("DELETE cart body = %q, want empty", w.Body.String())
		}
		m6CartAssertNoStore(t, "DELETE cart", w)
		after := queryString(t, app.pool, `SELECT updated_at::text FROM carts WHERE id = $1`, m6CartUUID(t, "cart id", cartID))
		if before == after {
			t.Errorf("carts.updated_at did not change on DELETE /cart (still %s)", before)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE id = $1`, m6CartUUID(t, "cart id", cartID)); n != 1 {
			t.Errorf("carts rows after DELETE /cart = %d, want 1", n)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items WHERE cart_id = $1`, m6CartUUID(t, "cart id", cartID)); n != 0 {
			t.Errorf("cart_items rows after DELETE /cart = %d, want 0", n)
		}
		if n := len(m6CartDBToppingRowIDs(t, app, toppingLineID)); n != 0 {
			t.Errorf("cascaded topping rows after DELETE /cart = %d, want 0", n)
		}

		// Idempotent on an already empty existing cart.
		w = m6CartDo(t, app, http.MethodDelete, m6CartPath, auth.AccessToken, nil)
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Errorf("second DELETE cart = status %d body %q, want 204 empty", w.Code, w.Body.String())
		}

		got, raw := m6CartGetOK(t, app, auth.AccessToken)
		m6CartAssertEmpty(t, "cart after DELETE /cart", got, raw, &cartID)
		m6CartAssertUpdatedAtFresh(t, "cart after DELETE /cart updatedAt", got.UpdatedAt)
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, userID); n != 1 {
			t.Errorf("carts rows after clear+GET = %d, want 1", n)
		}
	})
}

func TestM6CartOwnershipAndNotFound(t *testing.T) {
	app := newM5App(t)
	alice := registerAndVerify(t, app, "m6-cart-owner-a@example.com", "Password123!")
	bob := registerAndVerify(t, app, "m6-cart-owner-b@example.com", "Password123!")
	bobID := m3UserID(t, app.pool, "m6-cart-owner-b@example.com")

	aliceCart, _ := m6CartAddOK(t, app, alice.AccessToken, map[string]any{"productId": "pepsi", "quantity": 1})
	aliceItemID := aliceCart.Items[0].ID
	unknownID := uuid.NewString()

	assertNotFound := func(label string, w *httptest.ResponseRecorder) {
		t.Helper()
		env := m6CartExpectError(t, label, w, http.StatusNotFound, response.CodeNotFound, "cart item not found")
		if len(env.Error.Details) != 0 {
			t.Errorf("%s: details = %v, want none", label, m6DetailStrings(env.Error.Details))
		}
		m6CartAssertNoStore(t, label, w)
		if strings.Contains(w.Body.String(), "Pepsi") || strings.Contains(w.Body.String(), aliceItemID) {
			t.Errorf("%s: error leaks foreign item data: %s", label, w.Body.String())
		}
	}

	t.Run("foreign item with no caller cart is 404 and creates no cart", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+aliceItemID, bob.AccessToken, map[string]any{"quantity": 5})
		assertNotFound("PATCH foreign without cart", w)
		w = m6CartDo(t, app, http.MethodDelete, m6CartPath+"/items/"+aliceItemID, bob.AccessToken, nil)
		assertNotFound("DELETE foreign without cart", w)
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, bobID); n != 0 {
			t.Errorf("bob carts rows = %d, want 0", n)
		}
	})

	// Bob's own cart now exists; foreign/malformed/unknown ids still map to the
	// exact same 404 envelope.
	bobCart, _ := m6CartAddOK(t, app, bob.AccessToken, map[string]any{"productId": "chocolate-sundae", "quantity": 1})
	bobItemID := bobCart.Items[0].ID

	t.Run("foreign malformed and unknown ids share the same 404 envelope", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+aliceItemID, bob.AccessToken, map[string]any{"quantity": 5})
		foreignEnv := m6CartExpectError(t, "PATCH foreign", w, http.StatusNotFound, response.CodeNotFound, "cart item not found")
		m6CartAssertNoStore(t, "PATCH foreign", w)

		w = m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/not-a-uuid", bob.AccessToken, map[string]any{"quantity": 5})
		malformedEnv := m6CartExpectError(t, "PATCH malformed", w, http.StatusNotFound, response.CodeNotFound, "cart item not found")
		if malformedEnv.Error.Message != foreignEnv.Error.Message {
			t.Errorf("malformed message %q != foreign message %q", malformedEnv.Error.Message, foreignEnv.Error.Message)
		}
		m6CartAssertNoStore(t, "PATCH malformed", w)

		w = m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/"+unknownID, bob.AccessToken, map[string]any{"quantity": 5})
		unknownEnv := m6CartExpectError(t, "PATCH unknown", w, http.StatusNotFound, response.CodeNotFound, "cart item not found")
		if unknownEnv.Error.Message != foreignEnv.Error.Message {
			t.Errorf("unknown message %q != foreign message %q", unknownEnv.Error.Message, foreignEnv.Error.Message)
		}
		if len(unknownEnv.Error.Details) != 0 {
			t.Errorf("PATCH unknown details = %v, want none", m6DetailStrings(unknownEnv.Error.Details))
		}

		w = m6CartDo(t, app, http.MethodDelete, m6CartPath+"/items/"+aliceItemID, bob.AccessToken, nil)
		assertNotFound("DELETE foreign", w)
		w = m6CartDo(t, app, http.MethodDelete, m6CartPath+"/items/not-a-uuid", bob.AccessToken, nil)
		assertNotFound("DELETE malformed", w)
		w = m6CartDo(t, app, http.MethodDelete, m6CartPath+"/items/"+unknownID, bob.AccessToken, nil)
		assertNotFound("DELETE unknown", w)

		// Malformed itemId is checked before body decoding, so even a bad body is 404.
		w = m6CartDo(t, app, http.MethodPatch, m6CartPath+"/items/not-a-uuid", bob.AccessToken, "{bad json")
		assertNotFound("PATCH malformed with bad body", w)

		// Neither alice's nor bob's lines changed.
		aliceAfter, _ := m6CartGetOK(t, app, alice.AccessToken)
		if len(aliceAfter.Items) != 1 || aliceAfter.Items[0].ID != aliceItemID || aliceAfter.Items[0].Quantity != 1 {
			t.Errorf("alice cart changed after bob's requests: %+v", aliceAfter.Items)
		}
		bobAfter, _ := m6CartGetOK(t, app, bob.AccessToken)
		if len(bobAfter.Items) != 1 || bobAfter.Items[0].ID != bobItemID || bobAfter.Items[0].Quantity != 1 {
			t.Errorf("bob cart changed after rejected requests: %+v", bobAfter.Items)
		}
	})

	t.Run("owner can still update and remove own line", func(t *testing.T) {
		updated, _ := m6CartPatchOK(t, app, alice.AccessToken, aliceItemID, map[string]any{"quantity": 4})
		m6AssertInt(t, "alice updated quantity", updated.Items[0].Quantity, 4)
		updated, _ = m6CartDeleteItemOK(t, app, alice.AccessToken, aliceItemID)
		if len(updated.Items) != 0 {
			t.Errorf("alice items after removing own line = %d, want 0", len(updated.Items))
		}
	})
}

func TestM6CartDistinctLineLimitAndMergeAtLimit(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-limit@example.com", "Password123!")
	userID := m3UserID(t, app.pool, "m6-cart-limit@example.com")

	pizzaSlugs := []string{
		"margherita", "pepperoni", "farmhouse", "veggie-supreme",
		"bbq-chicken", "chicken-tikka", "paneer-tikka", "four-cheese",
		"hawaiian", "mexican-fiesta", "sicilian", "marinara",
		"diavola", "pesto-chicken", "corn-cheese", "mushroom-delight",
	}
	sizes := []string{"small", "medium", "large"}

	addStatusOK := func(label string, body any) {
		t.Helper()
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
		}
	}

	// 16 pizzas x 3 sizes with thin crust = 48 distinct lines, plus two drinks.
	lines := 0
	for _, slug := range pizzaSlugs {
		for _, size := range sizes {
			addStatusOK(fmt.Sprintf("add %s/%s", slug, size), map[string]any{
				"productId": slug,
				"size":      size,
				"crust":     "thin",
				"quantity":  1,
			})
			lines++
		}
	}
	for _, slug := range []string{"pepsi", "lemonade"} {
		addStatusOK("add "+slug, map[string]any{"productId": slug, "quantity": 1})
		lines++
	}
	if lines != 50 {
		t.Fatalf("test setup: added %d lines, want 50", lines)
	}

	cart, _ := m6CartGetOK(t, app, auth.AccessToken)
	if len(cart.Items) != 50 || cart.ItemCount != 50 {
		t.Fatalf("cart items/count = %d/%d, want 50/50", len(cart.Items), cart.ItemCount)
	}
	for i, item := range cart.Items {
		if i > 0 && item.ID == cart.Items[i-1].ID {
			t.Errorf("duplicate item id at %d", i)
		}
	}

	t.Run("51st distinct new line is rejected with 409 conflict mentioning max 50", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{
			"productId": "iced-tea",
			"quantity":  1,
		})
		env := m6CartExpectError(t, "51st line", w, http.StatusConflict, response.CodeConflict, "cart cannot contain more than 50 distinct items")
		if !strings.Contains(env.Error.Message, "50") {
			t.Errorf("51st line message = %q, want mention of 50", env.Error.Message)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items ci JOIN carts c ON c.id = ci.cart_id WHERE c.user_id = $1`, userID); n != 50 {
			t.Errorf("persisted cart_items after 51st reject = %d, want 50", n)
		}
	})

	t.Run("merging an existing customization at 50 lines is allowed", func(t *testing.T) {
		merged, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{
			"productId": "margherita",
			"size":      "small",
			"crust":     "thin",
			"quantity":  1,
		})
		if len(merged.Items) != 50 {
			t.Fatalf("items after merge at limit = %d, want 50", len(merged.Items))
		}
		if merged.ItemCount != 51 {
			t.Errorf("itemCount after merge at limit = %d, want 51", merged.ItemCount)
		}
		item := m6CartItemBySlug(t, "merged at limit", merged, "margherita")
		m6AssertInt(t, "merged at limit quantity", item.Quantity, 2)
		for _, got := range merged.Items {
			if got.ProductSlug == "iced-tea" {
				t.Errorf("rejected 51st line iced-tea was persisted")
			}
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items ci JOIN carts c ON c.id = ci.cart_id WHERE c.user_id = $1`, userID); n != 50 {
			t.Errorf("persisted cart_items after merge = %d, want 50", n)
		}
	})
}

func TestM6CartMergeQuantityOverLimitAndRefresh(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-qty@example.com", "Password123!")

	cart, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 15})
	itemID := cart.Items[0].ID
	m6AssertInt(t, "initial quantity", cart.Items[0].Quantity, 15)
	m6AssertInt64(t, "initial unit", cart.Items[0].UnitPricePaise, 6000)
	m6CartAssertTotals(t, "initial qty15", cart, m6CartSeedTotals(15, 90000, 0, 90000, 0))

	m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'pepsi'`, int64(6500))
	merged, _ := m6CartAddOK(t, app, auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 5})
	if len(merged.Items) != 1 || merged.Items[0].ID != itemID {
		t.Fatalf("merged item = %+v, want single line %s", merged.Items, itemID)
	}
	m6AssertInt(t, "merged quantity", merged.Items[0].Quantity, 20)
	m6AssertInt64(t, "merged unit refreshed", merged.Items[0].UnitPricePaise, 6500)
	m6AssertInt64(t, "merged line total", merged.Items[0].LineTotalPaise, 130000)
	m6CartAssertTotals(t, "merged qty20", merged, m6CartSeedTotals(20, 130000, 0, 130000, 0))
	quantity, unitPrice, _, _ := m6CartDBItemState(t, app, itemID)
	if quantity != 20 || unitPrice != 6500 {
		t.Errorf("persisted merged line = qty %d unit %d, want qty 20 unit 6500", quantity, unitPrice)
	}

	t.Run("merge beyond 20 returns 400 quantity detail and leaves cart unchanged", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 1})
		m6CartExpectValidation(t, "merged 21", w, "quantity|must be between 1 and 20")
		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 10})
		m6CartExpectValidation(t, "merged 30", w, "quantity|must be between 1 and 20")
		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, map[string]any{"productId": "pepsi", "quantity": 0})
		m6CartExpectValidation(t, "add explicit zero", w, "quantity|must be between 1 and 20")

		quantity, unitPrice, _, _ = m6CartDBItemState(t, app, itemID)
		if quantity != 20 || unitPrice != 6500 {
			t.Errorf("persisted line after failed merges = qty %d unit %d, want qty 20 unit 6500", quantity, unitPrice)
		}
		got, _ := m6CartGetOK(t, app, auth.AccessToken)
		if len(got.Items) != 1 || got.Items[0].Quantity != 20 {
			t.Errorf("cart after failed merges = %+v, want single line with quantity 20", got.Items)
		}
	})
}

func TestM6CartConcurrentSameCustomizationMergesToOneLine(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-concurrent-same@example.com", "Password123!")

	body := m6CartJSONBody(t, map[string]any{"productId": "pepsi", "quantity": 1})
	calls := make([]m6CartCall, 10)
	for i := range calls {
		calls[i] = m6CartCall{
			Method: http.MethodPost,
			Path:   m6CartPath + "/items",
			Token:  auth.AccessToken,
			Body:   body,
		}
	}
	results := m6CartConcurrently(t, app, calls)
	for i, result := range results {
		if result.Status != http.StatusOK {
			t.Fatalf("concurrent add #%d status = %d, want 200 (body=%q)", i, result.Status, string(result.Body))
		}
	}

	cart, _ := m6CartGetOK(t, app, auth.AccessToken)
	if len(cart.Items) != 1 {
		t.Fatalf("items after 10 concurrent identical adds = %d, want 1", len(cart.Items))
	}
	item := cart.Items[0]
	m6AssertInt(t, "concurrent merged quantity", item.Quantity, 10)
	m6AssertInt64(t, "concurrent merged unit", item.UnitPricePaise, 6000)
	m6AssertInt64(t, "concurrent merged line", item.LineTotalPaise, 60000)
	m6CartAssertTotals(t, "concurrent merged cart", cart, m6CartSeedTotals(10, 60000, 0, 60000, 0))

	userID := m3UserID(t, app.pool, "m6-cart-concurrent-same@example.com")
	if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items ci JOIN carts c ON c.id = ci.cart_id WHERE c.user_id = $1`, userID); n != 1 {
		t.Errorf("persisted lines after concurrent merge = %d, want 1", n)
	}
	quantity, unitPrice, _, _ := m6CartDBItemState(t, app, item.ID)
	if quantity != 10 || unitPrice != 6000 {
		t.Errorf("persisted concurrent item = qty %d unit %d, want qty 10 unit 6000", quantity, unitPrice)
	}
}

func TestM6CartConcurrentDistinctAddsNeverExceedLimit(t *testing.T) {
	app := newM5App(t)
	auth := registerAndVerify(t, app, "m6-cart-concurrent-limit@example.com", "Password123!")
	userID := m3UserID(t, app.pool, "m6-cart-concurrent-limit@example.com")

	pizzaSlugs := []string{
		"margherita", "pepperoni", "farmhouse", "veggie-supreme",
		"bbq-chicken", "chicken-tikka", "paneer-tikka", "four-cheese",
		"hawaiian", "mexican-fiesta", "sicilian", "marinara",
		"diavola", "pesto-chicken", "corn-cheese", "mushroom-delight",
	}
	sizes := []string{"small", "medium", "large"}

	addStatusOK := func(label string, body any) {
		t.Helper()
		w := m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", auth.AccessToken, body)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
		}
	}

	// 14 pizzas x 3 sizes = 42, plus three drinks = 45 existing distinct lines.
	setup := 0
	for _, slug := range pizzaSlugs[:14] {
		for _, size := range sizes {
			addStatusOK(fmt.Sprintf("setup %s/%s", slug, size), map[string]any{
				"productId": slug,
				"size":      size,
				"crust":     "thin",
				"quantity":  1,
			})
			setup++
		}
	}
	for _, slug := range []string{"pepsi", "lemonade", "iced-tea"} {
		addStatusOK("setup "+slug, map[string]any{"productId": slug, "quantity": 1})
		setup++
	}
	if setup != 45 {
		t.Fatalf("test setup: %d lines, want 45", setup)
	}

	// Reset the cart rate-limit window so the 10 concurrent calls are not 429s.
	m3FlushRateLimits(t, app)

	var candidateBodies []map[string]any
	for _, slug := range pizzaSlugs[14:] {
		for _, size := range sizes {
			candidateBodies = append(candidateBodies, map[string]any{
				"productId": slug,
				"size":      size,
				"crust":     "thin",
				"quantity":  1,
			})
		}
	}
	for _, slug := range []string{"orange-juice", "chocolate-shake", "sparkling-water", "chocolate-sundae"} {
		candidateBodies = append(candidateBodies, map[string]any{"productId": slug, "quantity": 1})
	}
	if len(candidateBodies) != 10 {
		t.Fatalf("test setup: %d candidate lines, want 10", len(candidateBodies))
	}

	calls := make([]m6CartCall, len(candidateBodies))
	for i, body := range candidateBodies {
		calls[i] = m6CartCall{
			Method: http.MethodPost,
			Path:   m6CartPath + "/items",
			Token:  auth.AccessToken,
			Body:   m6CartJSONBody(t, body),
		}
	}
	results := m6CartConcurrently(t, app, calls)

	successes, conflicts := 0, 0
	for i, result := range results {
		switch result.Status {
		case http.StatusOK:
			successes++
		case http.StatusConflict:
			conflicts++
			env := m6CartDecodeResultError(t, fmt.Sprintf("concurrent conflict #%d", i), result)
			if env.Error.Code != response.CodeConflict {
				t.Errorf("concurrent conflict #%d code = %q, want %q", i, env.Error.Code, response.CodeConflict)
			}
			if !strings.Contains(env.Error.Message, "50") {
				t.Errorf("concurrent conflict #%d message = %q, want mention of 50", i, env.Error.Message)
			}
		default:
			t.Fatalf("concurrent distinct add #%d status = %d, want 200 or 409 (body=%q)", i, result.Status, string(result.Body))
		}
	}
	if successes != 5 || conflicts != 5 {
		t.Fatalf("concurrent distinct outcomes: %d success / %d conflict, want 5/5", successes, conflicts)
	}

	cart, _ := m6CartGetOK(t, app, auth.AccessToken)
	if len(cart.Items) != 50 || cart.ItemCount != 50 {
		t.Fatalf("final cart items/count = %d/%d, want 50/50", len(cart.Items), cart.ItemCount)
	}
	seen := make(map[string]struct{}, len(cart.Items))
	for _, item := range cart.Items {
		if _, dup := seen[item.ID]; dup {
			t.Errorf("duplicate item id %s in final cart", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM cart_items ci JOIN carts c ON c.id = ci.cart_id WHERE c.user_id = $1`, userID); n != 50 {
		t.Errorf("persisted cart_items after concurrent adds = %d, want 50", n)
	}
	if n := queryInt(t, app.pool, `SELECT count(DISTINCT ci.customization_key) FROM cart_items ci JOIN carts c ON c.id = ci.cart_id WHERE c.user_id = $1`, userID); n != 50 {
		t.Errorf("distinct customization keys = %d, want 50", n)
	}
}

func TestM6CartPerUserRateLimit(t *testing.T) {
	app := newM6AppWithConfig(t, func(cfg *config.Config) {
		cfg.RateLimitEnabled = true
		cfg.RateLimitCartUserRPM = 3
	})
	alice := registerAndVerify(t, app, "m6-cart-rl-a@example.com", "Password123!")
	bob := registerAndVerify(t, app, "m6-cart-rl-b@example.com", "Password123!")
	aliceID := m3UserID(t, app.pool, "m6-cart-rl-a@example.com")

	// Three cart requests within the window succeed for alice.
	for i := 0; i < 3; i++ {
		w := m6CartDo(t, app, http.MethodGet, m6CartPath, alice.AccessToken, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("alice cart GET #%d status = %d, want 200 (body=%q)", i+1, w.Code, w.Body.String())
		}
	}

	t.Run("fourth request for the same user is 429 with Retry-After and no-store", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodGet, m6CartPath, alice.AccessToken, nil)
		env := m6CartExpectError(t, "alice 4th cart request", w, http.StatusTooManyRequests, response.CodeRateLimited, "too many requests, please try again later")
		if len(env.Error.Details) != 0 {
			t.Errorf("429 details = %v, want none", m6DetailStrings(env.Error.Details))
		}
		m6CartAssertNoStore(t, "alice 429", w)
		retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After"))
		if err != nil || retryAfter < 1 {
			t.Errorf("Retry-After = %q, want integer >= 1", w.Header().Get("Retry-After"))
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, aliceID); n != 0 {
			t.Errorf("alice carts rows after GETs = %d, want 0", n)
		}

		// The limiter also protects cart writes before the handler runs.
		w = m6CartDo(t, app, http.MethodPost, m6CartPath+"/items", alice.AccessToken, map[string]any{"productId": "pepsi", "quantity": 1})
		m6CartExpectError(t, "alice limited POST", w, http.StatusTooManyRequests, response.CodeRateLimited, "too many requests, please try again later")
		if n := queryInt(t, app.pool, `SELECT count(*) FROM carts WHERE user_id = $1`, aliceID); n != 0 {
			t.Errorf("alice carts rows after limited POST = %d, want 0", n)
		}

		key := "pizzaiolo:rl:cart_user:user:" + aliceID.String()
		exists, err := app.rdb.Exists(context.Background(), key).Result()
		if err != nil {
			t.Fatalf("check rate-limit key: %v", err)
		}
		if exists != 1 {
			t.Errorf("rate-limit key %q exists = %d, want 1", key, exists)
		}
	})

	t.Run("another user has an independent bucket and succeeds", func(t *testing.T) {
		w := m6CartDo(t, app, http.MethodGet, m6CartPath, bob.AccessToken, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("bob cart GET status = %d, want 200 (body=%q)", w.Code, w.Body.String())
		}
		if got := w.Header().Get("X-RateLimit-Limit"); got != "3" {
			t.Errorf("bob X-RateLimit-Limit = %q, want 3", got)
		}
		if got := w.Header().Get("X-RateLimit-Remaining"); got != "2" {
			t.Errorf("bob X-RateLimit-Remaining = %q, want 2", got)
		}
		m6CartAssertNoStore(t, "bob cart GET", w)

		bobCart, _ := m6CartAddOK(t, app, bob.AccessToken, map[string]any{"productId": "pepsi", "quantity": 1})
		if len(bobCart.Items) != 1 || bobCart.Items[0].ProductSlug != "pepsi" {
			t.Fatalf("bob cart after add = %+v, want one pepsi line", bobCart.Items)
		}
	})
}
