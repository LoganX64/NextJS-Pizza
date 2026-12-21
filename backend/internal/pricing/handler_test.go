package pricing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- test plumbing -----------------------------------------------------------

func newQuoteTestRouter(load snapshotLoader) (*gin.Engine, *bytes.Buffer) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	svc := &Service{logger: logger, load: load}
	h := NewHandler(svc)
	router := gin.New()
	router.POST("/api/v1/pricing/quote", h.Quote)
	return router, &buf
}

func postQuote(router *gin.Engine, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pricing/quote", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func decodeEnvelope[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	var out T
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("decode data: %v (body=%q)", err, w.Body.String())
	}
	return out
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) response.ErrorResponse {
	t.Helper()
	var env response.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	return env
}

func rawObject(t *testing.T, label string, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	if string(bytes.TrimSpace(raw)) == "null" {
		t.Fatalf("%s: got JSON null, want object", label)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("%s: decode object: %v (raw=%s)", label, err, string(raw))
	}
	return obj
}

func assertExactKeys(t *testing.T, label string, obj map[string]json.RawMessage, want ...string) {
	t.Helper()
	got := make([]string, 0, len(obj))
	for key := range obj {
		got = append(got, key)
	}
	sort.Strings(got)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if !slices.Equal(got, wantSorted) {
		t.Errorf("%s keys = %v, want %v", label, got, wantSorted)
	}
}

var (
	handlerQuoteKeys = []string{
		"lines", "subtotalPaise", "deliveryFeePaise", "discountPaise", "taxPaise", "totalPaise",
		"currency", "freeDeliveryThresholdPaise", "amountToFreeDeliveryPaise",
		"minOrderPaise", "amountToMinOrderPaise", "estimatedDeliveryMinutes",
	}
	handlerLineKeys = []string{
		"productId", "productSlug", "name", "imageUrl", "categoryType", "size", "crust",
		"toppings", "quantity", "unitPricePaise", "lineTotalPaise", "isAvailable", "unavailableReason",
	}
	handlerToppingKeys = []string{"id", "slug", "name", "pricePaise", "isVeg"}
)

// --- success / shape ---------------------------------------------------------

func TestHandlerQuoteSuccessEnvelopeAndKeySets(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	body := `{"items":[{"productId":"margherita","size":"medium","crust":"thin","toppingIds":["cheese"],"quantity":1},{"productId":"pepsi","quantity":2}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &top); err != nil {
		t.Fatalf("decode top-level: %v", err)
	}
	assertExactKeys(t, "envelope", top, "data")

	dataObj := rawObject(t, "data", top["data"])
	assertExactKeys(t, "quote data", dataObj, handlerQuoteKeys...)

	var linesRaw []json.RawMessage
	if err := json.Unmarshal(dataObj["lines"], &linesRaw); err != nil {
		t.Fatalf("decode lines: %v", err)
	}
	if len(linesRaw) != 2 {
		t.Fatalf("lines = %d, want 2", len(linesRaw))
	}
	for i, rawLine := range linesRaw {
		lineObj := rawObject(t, "line", rawLine)
		assertExactKeys(t, "quote line", lineObj, handlerLineKeys...)
		var toppingsRaw []json.RawMessage
		if err := json.Unmarshal(lineObj["toppings"], &toppingsRaw); err != nil {
			t.Fatalf("decode line toppings: %v", err)
		}
		if i == 1 && string(bytes.TrimSpace(lineObj["toppings"])) != "[]" {
			t.Errorf("beverage toppings = %s, want []", lineObj["toppings"])
		}
		for _, rawTop := range toppingsRaw {
			assertExactKeys(t, "topping snapshot", rawObject(t, "topping", rawTop), handlerToppingKeys...)
		}
	}

	quote := decodeEnvelope[Quote](t, w)
	if quote.SubtotalPaise != 56900 || quote.DeliveryFeePaise != 0 || quote.TotalPaise != 56900 {
		t.Errorf("totals = %d/%d/%d, want 56900/0/56900", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
	}
	if quote.DiscountPaise != 0 || quote.TaxPaise != 0 || quote.Currency != "INR" {
		t.Errorf("discount/tax/currency = %d/%d/%q", quote.DiscountPaise, quote.TaxPaise, quote.Currency)
	}
	if quote.AmountToFreeDeliveryPaise != 0 || quote.AmountToMinOrderPaise != 0 || quote.MinOrderPaise != 0 {
		t.Errorf("amounts = free:%d min:%d required:%d", quote.AmountToFreeDeliveryPaise, quote.AmountToMinOrderPaise, quote.MinOrderPaise)
	}
	if quote.FreeDeliveryThresholdPaise == nil || *quote.FreeDeliveryThresholdPaise != 49900 {
		t.Errorf("threshold = %v, want 49900", quote.FreeDeliveryThresholdPaise)
	}
	if quote.EstimatedDeliveryMinutes != 45 {
		t.Errorf("eta = %d, want 45", quote.EstimatedDeliveryMinutes)
	}
	if len(quote.Lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(quote.Lines))
	}
	if quote.Lines[0].ProductID != idMargherita.String() || quote.Lines[0].UnitPricePaise != 44900 || quote.Lines[0].LineTotalPaise != 44900 {
		t.Errorf("line[0] = %+v", quote.Lines[0])
	}
	if len(quote.Lines[0].Toppings) != 1 || quote.Lines[0].Toppings[0].Name != "Cheese" || quote.Lines[0].Toppings[0].PricePaise != 5000 {
		t.Errorf("line[0] toppings = %+v", quote.Lines[0].Toppings)
	}
	if quote.Lines[1].ProductID != idPepsi.String() || quote.Lines[1].UnitPricePaise != 6000 || quote.Lines[1].LineTotalPaise != 12000 {
		t.Errorf("line[1] = %+v", quote.Lines[1])
	}
	if quote.Lines[1].Size != nil || quote.Lines[1].Crust != nil || quote.Lines[1].Toppings == nil {
		t.Errorf("line[1] option fields = %+v", quote.Lines[1])
	}
}

func TestHandlerQuoteOptionalCouponAndAddressIgnored(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	base := `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}]}`
	baseW := postQuote(router, base)
	if baseW.Code != http.StatusOK {
		t.Fatalf("baseline status = %d body=%q", baseW.Code, baseW.Body.String())
	}

	variants := []string{
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"couponCode":"SAVE50"}`,
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"couponCode":null}`,
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"address":{"postalCode":"110001","city":"New Delhi"}}`,
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"address":{}}`,
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"address":null}`,
		`{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"couponCode":"SAVE50","address":{"postalCode":"110001","city":"New Delhi"}}`,
	}
	for i, body := range variants {
		w := postQuote(router, body)
		if w.Code != http.StatusOK {
			t.Errorf("variant %d: status = %d, want 200 (body=%q)", i, w.Code, w.Body.String())
			continue
		}
		if w.Body.String() != baseW.Body.String() {
			t.Errorf("variant %d changed quote output:\n got: %s\nwant: %s", i, w.Body.String(), baseW.Body.String())
		}
	}
}

func TestHandlerQuoteSlugAndUUIDReferences(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	upperID := uuidMustUpper(idMargherita)
	upperTopping := uuidMustUpper(idCheeseTop)
	body := `{"items":[{"productId":"` + upperID + `","size":"medium","crust":"thick","toppingIds":["` + upperTopping + `"],"quantity":1}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	quote := decodeEnvelope[Quote](t, w)
	if len(quote.Lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(quote.Lines))
	}
	line := quote.Lines[0]
	if line.ProductID != idMargherita.String() || line.ProductSlug != "margherita" {
		t.Errorf("canonical product = %q/%q, want lowercase canonical UUID and slug", line.ProductID, line.ProductSlug)
	}
	if len(line.Toppings) != 1 || line.Toppings[0].ID == nil || *line.Toppings[0].ID != idCheeseTop.String() {
		t.Errorf("canonical topping = %+v", line.Toppings)
	}
	// 29900 + 10000 + 5000 + 5000 = 49900 (free delivery threshold boundary).
	if line.UnitPricePaise != 49900 || quote.SubtotalPaise != 49900 || quote.DeliveryFeePaise != 0 {
		t.Errorf("pricing = %d / %d / %d", line.UnitPricePaise, quote.SubtotalPaise, quote.DeliveryFeePaise)
	}

	// Slug references produce the same quote.
	slugBody := `{"items":[{"productId":"margherita","size":"medium","crust":"thick","toppingIds":["cheese"],"quantity":1}]}`
	slugW := postQuote(router, slugBody)
	if slugW.Code != http.StatusOK {
		t.Fatalf("slug status = %d body=%q", slugW.Code, slugW.Body.String())
	}
	if slugW.Body.String() != w.Body.String() {
		t.Errorf("slug and UUID quote differ:\n slug: %s\n uuid: %s", slugW.Body.String(), w.Body.String())
	}
}

// --- strict decoding / unknown fields ---------------------------------------

func TestHandlerQuoteDecodeErrors(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	cases := []struct {
		name string
		body string
	}{
		{"empty body", ``},
		{"malformed JSON", `{"items":[`},
		{"top-level array", `[]`},
		{"client unit price in item", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1,"unitPricePaise":1}]}`},
		{"client line total in item", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1,"lineTotalPaise":1}]}`},
		{"client price field in item", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1,"price":1}]}`},
		{"client expected total at root", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"totalPaise":1}`},
		{"client expected total named field", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"expectedTotalPaise":34800}`},
		{"unknown address field", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"address":{"postalCode":"110001","country":"IN"}}`},
		{"unknown root field", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"extra":true}`},
		{"coupon wrong type", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"couponCode":123}`},
		{"items wrong type", `{"items":{}}`},
		{"quantity fractional", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1.5}]}`},
		{"quantity string", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":"1"}]}`},
		{"size wrong type", `{"items":[{"productId":"margherita","size":123,"crust":"thin","quantity":1}]}`},
		{"toppingIds wrong type", `{"items":[{"productId":"margherita","size":"small","crust":"thin","toppingIds":"cheese","quantity":1}]}`},
		{"address wrong type", `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1}],"address":"Delhi"}`},
		{"trailing value", `{"items":[{"productId":"pepsi","quantity":1}]}{"items":[]}`},
		{"trailing garbage", `{"items":[{"productId":"pepsi","quantity":1}]} 12`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postQuote(router, tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body=%q)", w.Code, w.Body.String())
			}
			env := decodeError(t, w)
			if env.Error.Code != response.CodeValidationError {
				t.Errorf("code = %q, want VALIDATION_ERROR", env.Error.Code)
			}
			if env.Error.Message != "invalid request body" {
				t.Errorf("message = %q, want %q", env.Error.Message, "invalid request body")
			}
			if len(env.Error.Details) != 0 {
				t.Errorf("details = %+v, want none", env.Error.Details)
			}
		})
	}
}

// --- 400 validation policy ---------------------------------------------------

func TestHandlerQuoteItemsCountValidation(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	validItem := `{"productId":"pepsi","quantity":1}`
	repeatItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = validItem
		}
		return `{"items":[` + strings.Join(parts, ",") + `]}`
	}

	cases := []struct {
		name string
		body string
	}{
		{"missing items", `{}`},
		{"empty items", `{"items":[]}`},
		{"null items", `{"items":null}`},
		{"fifty one items", repeatItems(51)},
		{"null item element", `{"items":[null]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := postQuote(router, tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body=%q)", w.Code, w.Body.String())
			}
			env := decodeError(t, w)
			if env.Error.Code != response.CodeValidationError || env.Error.Message != "validation failed" {
				t.Errorf("error = %+v", env.Error)
			}
			if tc.name == "null item element" {
				want := []response.Detail{
					{Field: "items[0].productId", Issue: "is required"},
					{Field: "items[0].quantity", Issue: "must be between 1 and 20"},
				}
				if !slices.Equal(env.Error.Details, want) {
					t.Errorf("details = %+v, want %+v", env.Error.Details, want)
				}
				return
			}
			want := []response.Detail{{Field: "items", Issue: "must contain between 1 and 50 items"}}
			if !slices.Equal(env.Error.Details, want) {
				t.Errorf("details = %+v, want %+v", env.Error.Details, want)
			}
		})
	}

	// Exactly 50 items is allowed.
	w := postQuote(router, repeatItems(50))
	if w.Code != http.StatusOK {
		t.Fatalf("50 items: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	quote := decodeEnvelope[Quote](t, w)
	if len(quote.Lines) != 50 {
		t.Errorf("lines = %d, want 50", len(quote.Lines))
	}
}

func TestHandlerQuoteValidationAggregation(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	body := `{"items":[{"productId":"margherita","crust":"thin","quantity":1},{"productId":"pepsi","quantity":0},{"productId":"margherita","size":"small","crust":"thin","toppingIds":["nope"],"quantity":1}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%q)", w.Code, w.Body.String())
	}
	env := decodeError(t, w)
	if env.Error.Code != response.CodeValidationError || env.Error.Message != "validation failed" {
		t.Errorf("error = %+v", env.Error)
	}
	want := []response.Detail{
		{Field: "items[0].size", Issue: "is required for pizzas"},
		{Field: "items[1].quantity", Issue: "must be between 1 and 20"},
		{Field: "items[2].toppingIds[0]", Issue: "must be an existing topping"},
	}
	if !slices.Equal(env.Error.Details, want) {
		t.Errorf("details = %+v, want %+v", env.Error.Details, want)
	}
}

func TestHandlerQuoteValidationTakesPrecedenceOverUnavailableProduct(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	// soldout-pizza is unavailable, but the unknown size is a validation error.
	body := `{"items":[{"productId":"soldout-pizza","size":"jumbo","crust":"thin","quantity":1}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%q)", w.Code, w.Body.String())
	}
	env := decodeError(t, w)
	if env.Error.Code != response.CodeValidationError {
		t.Errorf("code = %q, want VALIDATION_ERROR", env.Error.Code)
	}
	want := []response.Detail{{Field: "items[0].size", Issue: "must be an existing size"}}
	if !slices.Equal(env.Error.Details, want) {
		t.Errorf("details = %+v, want %+v", env.Error.Details, want)
	}
}

// --- 409 unavailable product policy -----------------------------------------

func TestHandlerQuoteUnavailableProductReturns409(t *testing.T) {
	snap := newTestSnapshot()
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	body := `{"items":[{"productId":"margherita","size":"small","crust":"thin","quantity":1},{"productId":"soldout-pizza","size":"small","crust":"thin","quantity":2},{"productId":"deleted-pizza","size":"medium","crust":"thin","toppingIds":["cheese"],"quantity":1}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body=%q)", w.Code, w.Body.String())
	}
	env := decodeError(t, w)
	if env.Error.Code != response.CodeProductUnavailable {
		t.Errorf("code = %q, want PRODUCT_UNAVAILABLE", env.Error.Code)
	}
	if env.Error.Message != "one or more products are unavailable" {
		t.Errorf("message = %q", env.Error.Message)
	}
	want := []response.Detail{
		{Field: "items[1]", Issue: "product is unavailable"},
		{Field: "items[2]", Issue: "product is unavailable"},
	}
	if !slices.Equal(env.Error.Details, want) {
		t.Errorf("details = %+v, want %+v", env.Error.Details, want)
	}
	if strings.Contains(w.Body.String(), `"data"`) {
		t.Errorf("409 response must not include a data envelope: %s", w.Body.String())
	}
}

func TestHandlerQuoteUnavailableOptionAndToppingStay200(t *testing.T) {
	snap := newTestSnapshotWith(func(_ *[]Product, sizes *[]Size, crusts *[]Crust, toppings *[]Topping) {
		for i := range *sizes {
			if (*sizes)[i].Slug == "large" {
				(*sizes)[i].IsActive = false
			}
		}
		for i := range *toppings {
			if (*toppings)[i].Slug == "soldout-topping" {
				(*toppings)[i].IsAvailable = false
			}
		}
	})
	router, _ := newQuoteTestRouter(func(context.Context) (*Snapshot, error) { return snap, nil })

	body := `{"items":[{"productId":"margherita","size":"large","crust":"thin","quantity":1},{"productId":"margherita","size":"small","crust":"thin","toppingIds":["soldout-topping"],"quantity":1},{"productId":"pepsi","quantity":1}]}`
	w := postQuote(router, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	quote := decodeEnvelope[Quote](t, w)
	if len(quote.Lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(quote.Lines))
	}
	if quote.Lines[0].IsAvailable || quote.Lines[0].UnavailableReason == nil || *quote.Lines[0].UnavailableReason != UnavailableOption {
		t.Errorf("line[0] = (%t, %v), want OPTION_UNAVAILABLE", quote.Lines[0].IsAvailable, quote.Lines[0].UnavailableReason)
	}
	if quote.Lines[1].IsAvailable || quote.Lines[1].UnavailableReason == nil || *quote.Lines[1].UnavailableReason != UnavailableTopping {
		t.Errorf("line[1] = (%t, %v), want TOPPING_UNAVAILABLE", quote.Lines[1].IsAvailable, quote.Lines[1].UnavailableReason)
	}
	if !quote.Lines[2].IsAvailable || quote.Lines[2].UnavailableReason != nil {
		t.Errorf("line[2] availability = (%t, %v), want available", quote.Lines[2].IsAvailable, quote.Lines[2].UnavailableReason)
	}
	if quote.SubtotalPaise != 6000 || quote.DeliveryFeePaise != 4900 || quote.TotalPaise != 10900 {
		t.Errorf("totals = %d/%d/%d, want 6000/4900/10900", quote.SubtotalPaise, quote.DeliveryFeePaise, quote.TotalPaise)
	}
	if quote.AmountToFreeDeliveryPaise != 43900 {
		t.Errorf("AmountToFreeDeliveryPaise = %d, want 43900", quote.AmountToFreeDeliveryPaise)
	}
}

// --- 500 handling / service wiring ------------------------------------------

func TestHandlerQuoteLoaderErrorReturns500WithoutLeaking(t *testing.T) {
	router, logs := newQuoteTestRouter(func(context.Context) (*Snapshot, error) {
		return nil, errors.New("boom secret database detail")
	})
	w := postQuote(router, `{"items":[{"productId":"pepsi","quantity":1}]}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body=%q)", w.Code, w.Body.String())
	}
	env := decodeError(t, w)
	if env.Error.Code != response.CodeInternalError || env.Error.Message != "internal server error" {
		t.Errorf("error = %+v", env.Error)
	}
	if strings.Contains(w.Body.String(), "boom") || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("500 response leaked internal error: %s", w.Body.String())
	}
	logOutput := logs.String()
	if !strings.Contains(logOutput, "pricing operation failed") || !strings.Contains(logOutput, "load_snapshot") {
		t.Errorf("log missing structured failure info: %s", logOutput)
	}
	if strings.Contains(logOutput, "boom") || strings.Contains(logOutput, "secret") {
		t.Errorf("logs leaked raw error text: %s", logOutput)
	}
}

func TestWriteErrorFallbackForUnexpectedErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/pricing/quote", nil)

	writeError(c, logger, errors.New("raw unexpected secret"))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	env := decodeError(t, w)
	if env.Error.Code != response.CodeInternalError || env.Error.Message != "internal server error" {
		t.Errorf("error = %+v", env.Error)
	}
	if strings.Contains(w.Body.String(), "secret") {
		t.Errorf("response leaked error text: %s", w.Body.String())
	}
	if !strings.Contains(buf.String(), "pricing: unexpected error") || strings.Contains(buf.String(), "secret") {
		t.Errorf("unexpected log output: %s", buf.String())
	}
}

func TestHTTPErrorError(t *testing.T) {
	var nilErr *HTTPError
	if got := nilErr.Error(); got != "<nil>" {
		t.Errorf("nil HTTPError.Error() = %q", got)
	}
	err := &HTTPError{Status: 409, Code: response.CodeProductUnavailable, Message: "unavailable"}
	if got := err.Error(); got != "http 409 PRODUCT_UNAVAILABLE: unavailable" {
		t.Errorf("HTTPError.Error() = %q", got)
	}
}

func TestServiceConstructionAndLoadSnapshot(t *testing.T) {
	if _, err := NewService(nil, nil, &pgxpool.Pool{}); err == nil {
		t.Errorf("NewService(nil cfg) = nil error, want error")
	}
	if _, err := NewService(&config.Config{}, nil, nil); err == nil {
		t.Errorf("NewService(nil pool) = nil error, want error")
	}
	svc, err := NewService(&config.Config{}, nil, &pgxpool.Pool{})
	if err != nil {
		t.Fatalf("NewService(valid args): %v", err)
	}
	if svc == nil || svc.load == nil {
		t.Fatalf("NewService returned incomplete service: %+v", svc)
	}

	var nilSvc *Service
	if _, err := nilSvc.LoadSnapshot(context.Background()); err == nil {
		t.Errorf("nil Service.LoadSnapshot = nil error, want error")
	}
	if _, err := (&Service{}).LoadSnapshot(context.Background()); err == nil {
		t.Errorf("Service.LoadSnapshot without loader = nil error, want error")
	}

	snap := newTestSnapshot()
	stub := &Service{load: func(context.Context) (*Snapshot, error) { return snap, nil }}
	loaded, err := stub.LoadSnapshot(context.Background())
	if err != nil || loaded != snap {
		t.Errorf("stub LoadSnapshot = (%v, %v), want fixture", loaded, err)
	}
	// A nil loader with a non-nil pool falls back to the package DB loader; a
	// canceled context makes it fail before acquiring a connection.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/unreachable?sslmode=disable")
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()
	fallback := &Service{pool: pool}
	if _, err := fallback.LoadSnapshot(ctx); err == nil {
		t.Errorf("fallback LoadSnapshot with canceled ctx = nil error")
	}
	if _, err := LoadSnapshot(ctx, nil); err == nil {
		t.Errorf("LoadSnapshot(nil pool) = nil error")
	}
	if _, err := LoadSnapshot(ctx, pool); err == nil {
		t.Errorf("LoadSnapshot with canceled ctx = nil error")
	}
}

func TestHandlerNewHandlerWithoutServiceLogger(t *testing.T) {
	h := NewHandler(&Service{})
	if h.logger == nil {
		t.Errorf("NewHandler logger is nil")
	}
	hNil := NewHandler(nil)
	if hNil.logger == nil {
		t.Errorf("NewHandler(nil) logger is nil")
	}
}

func TestDecodeJSONNilBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = &http.Request{Method: http.MethodPost, Body: nil}
	var dst QuoteRequest
	if err := DecodeJSON(c, &dst); err == nil {
		t.Errorf("DecodeJSON(nil body) = nil error, want error")
	}
}

func TestItemRequestLineInput(t *testing.T) {
	req := QuoteRequest{
		Items: []ItemRequest{{
			ProductID:  "margherita",
			Size:       strPtr("small"),
			Crust:      strPtr("thin"),
			ToppingIDs: []string{"cheese"},
			Quantity:   2,
		}},
		CouponCode: strPtr("IGNORED"),
	}
	inputs := req.LineInputs()
	if len(inputs) != 1 {
		t.Fatalf("LineInputs() = %d, want 1", len(inputs))
	}
	in := inputs[0]
	if in.ProductID != "margherita" || in.Size == nil || *in.Size != "small" || in.Crust == nil || *in.Crust != "thin" ||
		!slices.Equal(in.ToppingIDs, []string{"cheese"}) || in.Quantity != 2 {
		t.Errorf("LineInputs()[0] = %+v", in)
	}
	// Empty request maps to a non-nil empty slice.
	empty := QuoteRequest{}.LineInputs()
	if empty == nil || len(empty) != 0 {
		t.Errorf("QuoteRequest{}.LineInputs() = %#v, want non-nil empty slice", empty)
	}
}
