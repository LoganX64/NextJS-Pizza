package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const m6QuotePath = "/api/v1/pricing/quote"

// --- DTOs and golden key sets ----------------------------------------------

type m6Quote struct {
	Lines                      []m6Line `json:"lines"`
	SubtotalPaise              int64    `json:"subtotalPaise"`
	DeliveryFeePaise           int64    `json:"deliveryFeePaise"`
	DiscountPaise              int64    `json:"discountPaise"`
	TaxPaise                   int64    `json:"taxPaise"`
	TotalPaise                 int64    `json:"totalPaise"`
	Currency                   string   `json:"currency"`
	FreeDeliveryThresholdPaise *int64   `json:"freeDeliveryThresholdPaise"`
	AmountToFreeDeliveryPaise  int64    `json:"amountToFreeDeliveryPaise"`
	MinOrderPaise              int64    `json:"minOrderPaise"`
	AmountToMinOrderPaise      int64    `json:"amountToMinOrderPaise"`
	EstimatedDeliveryMinutes   int      `json:"estimatedDeliveryMinutes"`
}

type m6Line struct {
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

type m6Topping struct {
	ID         *string `json:"id"`
	Slug       *string `json:"slug"`
	Name       string  `json:"name"`
	PricePaise int64   `json:"pricePaise"`
	IsVeg      *bool   `json:"isVeg"`
}

var (
	m6QuoteKeys = []string{
		"lines",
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
		"estimatedDeliveryMinutes",
	}
	m6LineKeys = []string{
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
	m6ToppingKeys = []string{"id", "slug", "name", "pricePaise", "isVeg"}
)

// --- Request builders -------------------------------------------------------

func m6Items(items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{"items": items}
}

func m6PizzaItem(productID, size, crust string, toppings []string, quantity int) map[string]any {
	if toppings == nil {
		toppings = []string{}
	}
	return map[string]any{
		"productId":  productID,
		"size":       size,
		"crust":      crust,
		"toppingIds": toppings,
		"quantity":   quantity,
	}
}

func m6SimpleItem(productID string, quantity int) map[string]any {
	return map[string]any{"productId": productID, "quantity": quantity}
}

// --- HTTP helpers -----------------------------------------------------------

func m6Post(t *testing.T, app *m3App, body any) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, m6QuotePath, body)
}

// m6QuoteOK posts a quote request, asserts 200 and the exact Quote/Line/Topping
// key sets (including non-null toppings arrays), then returns the decoded quote
// and the raw quote object.
func m6QuoteOK(t *testing.T, app *m3App, body any) (m6Quote, map[string]json.RawMessage) {
	t.Helper()
	w := m6Post(t, app, body)
	if w.Code != http.StatusOK {
		t.Fatalf("POST %s: status = %d, want 200 (body=%q)", m6QuotePath, w.Code, w.Body.String())
	}
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "quote envelope", top, "data")

	rawQuote := m6JSONObject(t, "quote data", env.Data)
	m5AssertExactKeys(t, "quote data", rawQuote, m6QuoteKeys...)

	rawLines := m5JSONArray(t, "quote data.lines", rawQuote["lines"])
	if len(rawLines) == 0 {
		t.Errorf("quote data.lines = [], want at least one line")
	}
	for i, rawLine := range rawLines {
		label := fmt.Sprintf("quote data.lines[%d]", i)
		obj := m5JSONObject(t, label, rawLine)
		m5AssertExactKeys(t, label, obj, m6LineKeys...)
		for j, rawTopping := range m5JSONArray(t, label+".toppings", obj["toppings"]) {
			toppingLabel := fmt.Sprintf("%s.toppings[%d]", label, j)
			m5AssertExactKeys(t, toppingLabel, m5JSONObject(t, toppingLabel, rawTopping), m6ToppingKeys...)
		}
	}

	quote := m5Unmarshal[m6Quote](t, env.Data, "quote data")
	if quote.Lines == nil {
		t.Errorf("quote data.lines decoded to nil slice")
	}
	for i, line := range quote.Lines {
		if line.Toppings == nil {
			t.Errorf("quote data.lines[%d].toppings decoded to nil slice", i)
		}
	}
	return quote, rawQuote
}

func m6QuoteError(t *testing.T, app *m3App, body any, status int, code, message string) response.ErrorResponse {
	t.Helper()
	w := m6Post(t, app, body)
	env := m3ExpectError(t, w, status, code)
	if env.Error.Message != message {
		t.Errorf("error message = %q, want %q (body=%q)", env.Error.Message, message, w.Body.String())
	}
	return env
}

func m6QuoteValidation(t *testing.T, app *m3App, body any) response.ErrorResponse {
	t.Helper()
	return m6QuoteError(t, app, body, http.StatusBadRequest, response.CodeValidationError, "validation failed")
}

func m6QuoteUnavailable(t *testing.T, app *m3App, body any) response.ErrorResponse {
	t.Helper()
	return m6QuoteError(t, app, body, http.StatusConflict, response.CodeProductUnavailable, "one or more products are unavailable")
}

// --- Raw JSON helpers -------------------------------------------------------

func m6JSONObject(t *testing.T, label string, raw json.RawMessage) map[string]json.RawMessage {
	t.Helper()
	return m5JSONObject(t, label, raw)
}

func m6RawLine(t *testing.T, rawQuote map[string]json.RawMessage, index int) map[string]json.RawMessage {
	t.Helper()
	lines := m5JSONArray(t, "quote data.lines", rawQuote["lines"])
	if index < 0 || index >= len(lines) {
		t.Fatalf("quote data.lines[%d] out of range (len=%d)", index, len(lines))
	}
	return m5JSONObject(t, fmt.Sprintf("quote data.lines[%d]", index), lines[index])
}

func m6AssertRawJSON(t *testing.T, label string, raw json.RawMessage, want string) {
	t.Helper()
	if got := string(bytes.TrimSpace(raw)); got != want {
		t.Errorf("%s = %s, want %s", label, got, want)
	}
}

// --- Assertion helpers ------------------------------------------------------

func m6StringPtr(v string) *string { return &v }
func m6BoolPtr(v bool) *bool       { return &v }

func m6AssertStringPtr(t *testing.T, label string, got, want *string) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil:
		t.Errorf("%s = null, want %q", label, *want)
	case want == nil:
		t.Errorf("%s = %q, want null", label, *got)
	case *got != *want:
		t.Errorf("%s = %q, want %q", label, *got, *want)
	}
}

func m6AssertBoolPtr(t *testing.T, label string, got, want *bool) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil:
		t.Errorf("%s = null, want %t", label, *want)
	case want == nil:
		t.Errorf("%s = %t, want null", label, *got)
	case *got != *want:
		t.Errorf("%s = %t, want %t", label, *got, *want)
	}
}

func m6AssertString(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", label, got, want)
	}
}

func m6AssertInt(t *testing.T, label string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", label, got, want)
	}
}

func m6AssertInt64(t *testing.T, label string, got, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", label, got, want)
	}
}

func m6AssertBool(t *testing.T, label string, got, want bool) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %t, want %t", label, got, want)
	}
}

// m6Summary is the full expected quote summary.
type m6Summary struct {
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

// m6SeedSummary is the seeded restaurant configuration summary for the given
// subtotal/fee/total/amount-to-free values.
func m6SeedSummary(subtotal, fee, total, amountToFree int64) m6Summary {
	threshold := int64(49900)
	return m6Summary{
		Subtotal:   subtotal,
		Fee:        fee,
		Discount:   0,
		Tax:        0,
		Total:      total,
		Currency:   "INR",
		Threshold:  &threshold,
		AmountFree: amountToFree,
		MinOrder:   0,
		AmountMin:  0,
		ETA:        45,
	}
}

func m6AssertSummary(t *testing.T, label string, q m6Quote, want m6Summary) {
	t.Helper()
	m6AssertInt64(t, label+".subtotalPaise", q.SubtotalPaise, want.Subtotal)
	m6AssertInt64(t, label+".deliveryFeePaise", q.DeliveryFeePaise, want.Fee)
	m6AssertInt64(t, label+".discountPaise", q.DiscountPaise, want.Discount)
	m6AssertInt64(t, label+".taxPaise", q.TaxPaise, want.Tax)
	m6AssertInt64(t, label+".totalPaise", q.TotalPaise, want.Total)
	m6AssertString(t, label+".currency", q.Currency, want.Currency)
	wantThreshold, gotThreshold := want.Threshold, q.FreeDeliveryThresholdPaise
	switch {
	case gotThreshold == nil && wantThreshold == nil:
	case gotThreshold == nil:
		t.Errorf("%s.freeDeliveryThresholdPaise = null, want %d", label, *wantThreshold)
	case wantThreshold == nil:
		t.Errorf("%s.freeDeliveryThresholdPaise = %d, want null", label, *gotThreshold)
	case *gotThreshold != *wantThreshold:
		t.Errorf("%s.freeDeliveryThresholdPaise = %d, want %d", label, *gotThreshold, *wantThreshold)
	}
	m6AssertInt64(t, label+".amountToFreeDeliveryPaise", q.AmountToFreeDeliveryPaise, want.AmountFree)
	m6AssertInt64(t, label+".minOrderPaise", q.MinOrderPaise, want.MinOrder)
	m6AssertInt64(t, label+".amountToMinOrderPaise", q.AmountToMinOrderPaise, want.AmountMin)
	m6AssertInt(t, label+".estimatedDeliveryMinutes", q.EstimatedDeliveryMinutes, want.ETA)
}

func m6AssertTopping(t *testing.T, label string, got m6Topping, id, slug, name string, price int64, isVeg bool) {
	t.Helper()
	m6AssertStringPtr(t, label+".id", got.ID, m6StringPtr(id))
	m6AssertStringPtr(t, label+".slug", got.Slug, m6StringPtr(slug))
	m6AssertString(t, label+".name", got.Name, name)
	m6AssertInt64(t, label+".pricePaise", got.PricePaise, price)
	m6AssertBoolPtr(t, label+".isVeg", got.IsVeg, m6BoolPtr(isVeg))
}

// --- Error detail helpers ---------------------------------------------------

func m6DetailStrings(details []response.Detail) []string {
	out := make([]string, 0, len(details))
	for _, detail := range details {
		out = append(out, detail.Field+"|"+detail.Issue)
	}
	return out
}

func m6AssertDetails(t *testing.T, label string, got []response.Detail, want ...string) {
	t.Helper()
	gotStrings := m6DetailStrings(got)
	if len(gotStrings) != len(want) || strings.Join(gotStrings, ";") != strings.Join(want, ";") {
		t.Errorf("%s details = %v, want %v", label, gotStrings, want)
	}
}

// --- Tests ------------------------------------------------------------------

func TestM6QuoteSeedPriceParity(t *testing.T) {
	app := newM5App(t)

	margheritaID := m5ProductID(t, app, "margherita").String()
	fourCheeseID := m5ProductID(t, app, "four-cheese").String()
	pepsiID := m5ProductID(t, app, "pepsi").String()
	sundaeID := m5ProductID(t, app, "chocolate-sundae").String()
	cheeseID := m5ToppingID(t, app, "cheese").String()
	chickenID := m5ToppingID(t, app, "chicken").String()
	jalapenoID := m5ToppingID(t, app, "jalapeno").String()

	t.Run("margherita small thin", func(t *testing.T) {
		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 1)))
		m6AssertSummary(t, "margherita small thin", q, m6SeedSummary(29900, 4900, 34800, 20000))
		if len(q.Lines) != 1 {
			t.Fatalf("lines = %d, want 1", len(q.Lines))
		}
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, margheritaID)
		m6AssertString(t, "line.productSlug", line.ProductSlug, "margherita")
		m6AssertString(t, "line.name", line.Name, "Margherita Pizza")
		m6AssertString(t, "line.imageUrl", line.ImageURL, "/icons/images/menu/pizza/Isolated%20Margherita%20Pizza%20Delight.png")
		m6AssertString(t, "line.categoryType", line.CategoryType, "pizza")
		m6AssertStringPtr(t, "line.size", line.Size, m6StringPtr("small"))
		m6AssertStringPtr(t, "line.crust", line.Crust, m6StringPtr("thin"))
		if line.Toppings == nil || len(line.Toppings) != 0 {
			t.Errorf("line.toppings = %#v, want non-nil empty slice", line.Toppings)
		}
		m6AssertInt(t, "line.quantity", line.Quantity, 1)
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 29900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 29900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, true)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, nil)

		rawLine := m6RawLine(t, raw, 0)
		m6AssertRawJSON(t, "raw line.size", rawLine["size"], `"small"`)
		m6AssertRawJSON(t, "raw line.crust", rawLine["crust"], `"thin"`)
		m6AssertRawJSON(t, "raw line.toppings", rawLine["toppings"], `[]`)
		m6AssertRawJSON(t, "raw line.unavailableReason", rawLine["unavailableReason"], `null`)
		m6AssertRawJSON(t, "quote.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "49900")
	})

	t.Run("margherita medium thin with cheese", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "medium", "thin", []string{"cheese"}, 1)))
		m6AssertSummary(t, "margherita medium cheese", q, m6SeedSummary(44900, 4900, 49800, 5000))
		if len(q.Lines) != 1 {
			t.Fatalf("lines = %d, want 1", len(q.Lines))
		}
		line := q.Lines[0]
		m6AssertStringPtr(t, "line.size", line.Size, m6StringPtr("medium"))
		m6AssertStringPtr(t, "line.crust", line.Crust, m6StringPtr("thin"))
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 44900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 44900)
		if len(line.Toppings) != 1 {
			t.Fatalf("line.toppings = %d, want 1", len(line.Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID, "cheese", "Cheese", 5000, true)
	})

	t.Run("margherita large thick with three toppings", func(t *testing.T) {
		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thick", []string{"cheese", "chicken", "jalapeno"}, 1)))
		m6AssertSummary(t, "margherita large thick all toppings", q, m6SeedSummary(69900, 0, 69900, 0))
		if len(q.Lines) != 1 {
			t.Fatalf("lines = %d, want 1", len(q.Lines))
		}
		line := q.Lines[0]
		m6AssertStringPtr(t, "line.size", line.Size, m6StringPtr("large"))
		m6AssertStringPtr(t, "line.crust", line.Crust, m6StringPtr("thick"))
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 69900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 69900)
		if len(line.Toppings) != 3 {
			t.Fatalf("line.toppings = %d, want 3", len(line.Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID, "cheese", "Cheese", 5000, true)
		m6AssertTopping(t, "line.toppings[1]", line.Toppings[1], chickenID, "chicken", "Chicken", 5000, false)
		m6AssertTopping(t, "line.toppings[2]", line.Toppings[2], jalapenoID, "jalapeno", "Jalapeño", 5000, true)
		rawToppings := m5JSONArray(t, "raw line.toppings", m6RawLine(t, raw, 0)["toppings"])
		if len(rawToppings) != 3 {
			t.Errorf("raw topping count = %d, want 3", len(rawToppings))
		}
	})

	t.Run("four-cheese small thin", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("four-cheese", "small", "thin", nil, 1)))
		m6AssertSummary(t, "four-cheese small thin", q, m6SeedSummary(49900, 0, 49900, 0))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, fourCheeseID)
		m6AssertString(t, "line.productSlug", line.ProductSlug, "four-cheese")
		m6AssertString(t, "line.name", line.Name, "Four Cheese Pizza")
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 49900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 49900)
	})

	t.Run("pepsi quantity 3", func(t *testing.T) {
		q, raw := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 3)))
		m6AssertSummary(t, "pepsi x3", q, m6SeedSummary(18000, 4900, 22900, 31900))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, pepsiID)
		m6AssertString(t, "line.productSlug", line.ProductSlug, "pepsi")
		m6AssertString(t, "line.name", line.Name, "Pepsi")
		m6AssertString(t, "line.categoryType", line.CategoryType, "beverage")
		m6AssertStringPtr(t, "line.size", line.Size, nil)
		m6AssertStringPtr(t, "line.crust", line.Crust, nil)
		if line.Toppings == nil || len(line.Toppings) != 0 {
			t.Errorf("line.toppings = %#v, want non-nil empty slice", line.Toppings)
		}
		m6AssertInt(t, "line.quantity", line.Quantity, 3)
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 6000)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 18000)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, true)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, nil)

		rawLine := m6RawLine(t, raw, 0)
		m6AssertRawJSON(t, "raw line.size", rawLine["size"], `null`)
		m6AssertRawJSON(t, "raw line.crust", rawLine["crust"], `null`)
		m6AssertRawJSON(t, "raw line.toppings", rawLine["toppings"], `[]`)
	})

	t.Run("pepsi quantity 20 max", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 20)))
		m6AssertSummary(t, "pepsi x20", q, m6SeedSummary(120000, 0, 120000, 0))
		m6AssertInt(t, "line.quantity", q.Lines[0].Quantity, 20)
		m6AssertInt64(t, "line.unitPricePaise", q.Lines[0].UnitPricePaise, 6000)
		m6AssertInt64(t, "line.lineTotalPaise", q.Lines[0].LineTotalPaise, 120000)
	})

	t.Run("chocolate sundae dessert", func(t *testing.T) {
		q, raw := m6QuoteOK(t, app, m6Items(m6SimpleItem("chocolate-sundae", 1)))
		m6AssertSummary(t, "chocolate-sundae", q, m6SeedSummary(14900, 4900, 19800, 35000))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, sundaeID)
		m6AssertString(t, "line.productSlug", line.ProductSlug, "chocolate-sundae")
		m6AssertString(t, "line.name", line.Name, "Chocolate Sundae")
		m6AssertString(t, "line.categoryType", line.CategoryType, "dessert")
		m6AssertStringPtr(t, "line.size", line.Size, nil)
		m6AssertStringPtr(t, "line.crust", line.Crust, nil)
		if line.Toppings == nil || len(line.Toppings) != 0 {
			t.Errorf("line.toppings = %#v, want non-nil empty slice", line.Toppings)
		}
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 14900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 14900)

		rawLine := m6RawLine(t, raw, 0)
		m6AssertRawJSON(t, "raw line.size", rawLine["size"], `null`)
		m6AssertRawJSON(t, "raw line.crust", rawLine["crust"], `null`)
		m6AssertRawJSON(t, "raw line.toppings", rawLine["toppings"], `[]`)
	})
}

func TestM6QuoteTotalsThresholdsAndMinOrder(t *testing.T) {
	app := newM5App(t)

	// OpenAPI example shape: pizza + beverage. 44900 + 2*6000 = 56900 >= 49900
	// so delivery is free.
	t.Run("pizza and beverage combined", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(
			m6PizzaItem("margherita", "medium", "thin", []string{"cheese"}, 1),
			m6SimpleItem("pepsi", 2),
		))
		m6AssertSummary(t, "pizza+beverage", q, m6SeedSummary(56900, 0, 56900, 0))
		if len(q.Lines) != 2 {
			t.Fatalf("lines = %d, want 2", len(q.Lines))
		}
		m6AssertInt64(t, "lines[0].unitPricePaise", q.Lines[0].UnitPricePaise, 44900)
		m6AssertInt64(t, "lines[0].lineTotalPaise", q.Lines[0].LineTotalPaise, 44900)
		m6AssertInt64(t, "lines[1].unitPricePaise", q.Lines[1].UnitPricePaise, 6000)
		m6AssertInt64(t, "lines[1].lineTotalPaise", q.Lines[1].LineTotalPaise, 12000)
	})

	t.Run("below minimum order returns 200 with shortfall", func(t *testing.T) {
		m5Exec(t, app, `UPDATE restaurants SET min_order_paise = $1`, int64(50000))

		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 1)))
		want := m6SeedSummary(29900, 4900, 34800, 20000)
		want.MinOrder = 50000
		want.AmountMin = 20100
		m6AssertSummary(t, "shortfall", q, want)

		q, _ = m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 2)))
		want = m6SeedSummary(59800, 0, 59800, 0)
		want.MinOrder = 50000
		want.AmountMin = 0
		m6AssertSummary(t, "above minimum", q, want)

		m5Exec(t, app, `UPDATE restaurants SET min_order_paise = $1`, int64(29900))
		q, _ = m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 1)))
		want = m6SeedSummary(29900, 4900, 34800, 20000)
		want.MinOrder = 29900
		want.AmountMin = 0
		m6AssertSummary(t, "exact minimum", q, want)

		m5Exec(t, app, `UPDATE restaurants SET min_order_paise = $1`, int64(0))
	})

	t.Run("free delivery threshold boundary", func(t *testing.T) {
		cases := []struct {
			basePrice  int64
			subtotal   int64
			fee        int64
			total      int64
			amountFree int64
		}{
			{49899, 49899, 4900, 54799, 1},
			{49900, 49900, 0, 49900, 0},
			{49901, 49901, 0, 49901, 0},
		}
		for _, tc := range cases {
			m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'margherita'`, tc.basePrice)
			q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 1)))
			m6AssertSummary(t, fmt.Sprintf("base=%d", tc.basePrice), q, m6SeedSummary(tc.subtotal, tc.fee, tc.total, tc.amountFree))
			m6AssertRawJSON(t, "quote.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "49900")
		}
		m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'margherita'`, int64(29900))
	})

	t.Run("nil free delivery threshold disables free delivery", func(t *testing.T) {
		m5Exec(t, app, `UPDATE restaurants SET free_delivery_threshold_paise = NULL`)
		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", nil, 1)))
		want := m6SeedSummary(29900, 4900, 34800, 0)
		want.Threshold = nil
		m6AssertSummary(t, "nil threshold", q, want)
		m6AssertRawJSON(t, "quote.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "null")
	})
}

func TestM6QuoteRejectsClientPricesAndStrictBody(t *testing.T) {
	app := newM5App(t)

	withField := func(base map[string]any, key string, value any) map[string]any {
		base[key] = value
		return base
	}
	bodyWithItemField := func(key string, value any) map[string]any {
		item := withField(m6PizzaItem("margherita", "small", "thin", nil, 1), key, value)
		return m6Items(item)
	}
	bodyWithTopField := func(key string, value any) map[string]any {
		return map[string]any{"items": []map[string]any{m6SimpleItem("pepsi", 1)}, key: value}
	}

	t.Run("unknown fields in quote or item are rejected", func(t *testing.T) {
		cases := []struct {
			name string
			body any
		}{
			{"item unitPricePaise", bodyWithItemField("unitPricePaise", 1)},
			{"item lineTotalPaise null", bodyWithItemField("lineTotalPaise", nil)},
			{"item pricePaise", bodyWithItemField("pricePaise", 0)},
			{"item expectedLineTotalPaise", bodyWithItemField("expectedLineTotalPaise", 29900)},
			{"quote totalPaise", bodyWithTopField("totalPaise", 1)},
			{"quote subtotalPaise", bodyWithTopField("subtotalPaise", 1)},
			{"quote expectedTotalPaise", bodyWithTopField("expectedTotalPaise", 29900)},
			{"quote discountPaise", bodyWithTopField("discountPaise", 0)},
			{"address unknown field", map[string]any{
				"items":   []map[string]any{m6SimpleItem("pepsi", 1)},
				"address": map[string]any{"postalCode": "110001", "city": "New Delhi", "country": "IN"},
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := m6QuoteError(t, app, tc.body, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
				if len(env.Error.Details) != 0 {
					t.Errorf("details = %+v, want none", env.Error.Details)
				}
			})
		}
	})

	t.Run("malformed bodies are rejected", func(t *testing.T) {
		cases := []struct {
			name string
			body any
		}{
			{"malformed json", `{"items":[`},
			{"empty body", ``},
			{"whitespace body", `   `},
			{"trailing json value", `{"items":[{"productId":"pepsi","quantity":1}]} {"items":[]}`},
			{"items wrong type", `{"items":"pepsi"}`},
			{"item wrong type", `{"items":["pepsi"]}`},
			{"quantity float", `{"items":[{"productId":"pepsi","quantity":1.5}]}`},
			{"couponCode number", `{"items":[{"productId":"pepsi","quantity":1}],"couponCode":123}`},
			{"address wrong type", `{"items":[{"productId":"pepsi","quantity":1}],"address":"110001"}`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				env := m6QuoteError(t, app, tc.body, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
				if len(env.Error.Details) != 0 {
					t.Errorf("details = %+v, want none", env.Error.Details)
				}
			})
		}
	})
}

func TestM6QuoteValidationErrors(t *testing.T) {
	app := newM5App(t)

	tooMany := make([]map[string]any, 0, 51)
	for i := 0; i < 51; i++ {
		tooMany = append(tooMany, m6SimpleItem("pepsi", 1))
	}

	cases := []struct {
		name string
		body any
		want []string
	}{
		{
			name: "empty items array",
			body: map[string]any{"items": []map[string]any{}},
			want: []string{"items|must contain between 1 and 50 items"},
		},
		{
			name: "missing items field",
			body: map[string]any{},
			want: []string{"items|must contain between 1 and 50 items"},
		},
		{
			name: "null items",
			body: map[string]any{"items": nil},
			want: []string{"items|must contain between 1 and 50 items"},
		},
		{
			name: "51 items",
			body: map[string]any{"items": tooMany},
			want: []string{"items|must contain between 1 and 50 items"},
		},
		{
			name: "omitted quantity defaults to zero",
			body: map[string]any{"items": []map[string]any{{"productId": "pepsi"}}},
			want: []string{"items[0].quantity|must be between 1 and 20"},
		},
		{
			name: "quantity zero",
			body: m6Items(m6SimpleItem("pepsi", 0)),
			want: []string{"items[0].quantity|must be between 1 and 20"},
		},
		{
			name: "quantity negative",
			body: m6Items(m6SimpleItem("pepsi", -1)),
			want: []string{"items[0].quantity|must be between 1 and 20"},
		},
		{
			name: "quantity 21",
			body: m6Items(m6SimpleItem("pepsi", 21)),
			want: []string{"items[0].quantity|must be between 1 and 20"},
		},
		{
			name: "pizza missing size and crust",
			body: map[string]any{"items": []map[string]any{{"productId": "margherita", "quantity": 1}}},
			want: []string{
				"items[0].size|is required for pizzas",
				"items[0].crust|is required for pizzas",
			},
		},
		{
			name: "pizza null and blank options",
			body: map[string]any{"items": []map[string]any{{"productId": "margherita", "size": nil, "crust": "   ", "quantity": 1}}},
			want: []string{
				"items[0].size|is required for pizzas",
				"items[0].crust|is required for pizzas",
			},
		},
		{
			name: "unknown size and crust",
			body: m6Items(m6PizzaItem("margherita", "xl", "stuffed", nil, 1)),
			want: []string{
				"items[0].size|must be an existing size",
				"items[0].crust|must be an existing crust",
			},
		},
		{
			name: "non-pizza with options and toppings",
			body: m6Items(map[string]any{
				"productId":  "pepsi",
				"size":       "small",
				"crust":      "thin",
				"toppingIds": []string{"cheese"},
				"quantity":   1,
			}),
			want: []string{
				"items[0].size|must be omitted for non-pizza items",
				"items[0].crust|must be omitted for non-pizza items",
				"items[0].toppingIds|toppings are only allowed on pizzas",
			},
		},
		{
			name: "dessert with size only",
			body: m6Items(map[string]any{
				"productId": "chocolate-sundae",
				"size":      "small",
				"quantity":  1,
			}),
			want: []string{"items[0].size|must be omitted for non-pizza items"},
		},
		{
			name: "missing productId",
			body: map[string]any{"items": []map[string]any{{"quantity": 1}}},
			want: []string{"items[0].productId|is required"},
		},
		{
			name: "blank productId",
			body: m6Items(m6SimpleItem("   ", 1)),
			want: []string{"items[0].productId|is required"},
		},
		{
			name: "unknown product slug",
			body: m6Items(m6SimpleItem("not-a-product", 1)),
			want: []string{"items[0].productId|must be an existing product"},
		},
		{
			name: "unknown product uuid",
			body: m6Items(m6SimpleItem(uuid.NewString(), 1)),
			want: []string{"items[0].productId|must be an existing product"},
		},
		{
			name: "unknown topping slug",
			body: m6Items(m6PizzaItem("margherita", "small", "thin", []string{"bacon"}, 1)),
			want: []string{"items[0].toppingIds[0]|must be an existing topping"},
		},
		{
			name: "unknown topping uuid keeps original index",
			body: m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese", uuid.NewString(), "ham"}, 1)),
			want: []string{
				"items[0].toppingIds[1]|must be an existing topping",
				"items[0].toppingIds[2]|must be an existing topping",
			},
		},
		{
			name: "aggregated details across items",
			body: m6Items(
				map[string]any{
					"productId":  "margherita",
					"size":       "xl",
					"crust":      "thin",
					"toppingIds": []string{"bacon"},
					"quantity":   21,
				},
				map[string]any{
					"productId": "nope",
					"quantity":  0,
				},
			),
			want: []string{
				"items[0].size|must be an existing size",
				"items[0].toppingIds[0]|must be an existing topping",
				"items[0].quantity|must be between 1 and 20",
				"items[1].productId|must be an existing product",
				"items[1].quantity|must be between 1 and 20",
			},
		},
		{
			name: "pizza missing all with bad quantity",
			body: map[string]any{"items": []map[string]any{{"productId": "margherita", "quantity": 0}}},
			want: []string{
				"items[0].size|is required for pizzas",
				"items[0].crust|is required for pizzas",
				"items[0].quantity|must be between 1 and 20",
			},
		},
		{
			name: "unknown product with bad quantity",
			body: m6Items(m6SimpleItem("nope", 21)),
			want: []string{
				"items[0].productId|must be an existing product",
				"items[0].quantity|must be between 1 and 20",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := m6QuoteValidation(t, app, tc.body)
			m6AssertDetails(t, tc.name, env.Error.Details, tc.want...)
		})
	}

	t.Run("non-pizza omitted or null options and empty toppings are valid", func(t *testing.T) {
		q, raw := m6QuoteOK(t, app, map[string]any{
			"items": []map[string]any{{
				"productId":  "pepsi",
				"size":       nil,
				"crust":      nil,
				"toppingIds": []string{},
				"quantity":   1,
			}},
		})
		m6AssertSummary(t, "pepsi explicit nulls", q, m6SeedSummary(6000, 4900, 10900, 43900))
		rawLine := m6RawLine(t, raw, 0)
		m6AssertRawJSON(t, "raw line.size", rawLine["size"], `null`)
		m6AssertRawJSON(t, "raw line.crust", rawLine["crust"], `null`)
		m6AssertRawJSON(t, "raw line.toppings", rawLine["toppings"], `[]`)
	})

	t.Run("pizza omitted toppingIds is valid", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, map[string]any{
			"items": []map[string]any{{
				"productId": "margherita",
				"size":      "small",
				"crust":     "thin",
				"quantity":  1,
			}},
		})
		m6AssertSummary(t, "pizza omitted toppingIds", q, m6SeedSummary(29900, 4900, 34800, 20000))
		if q.Lines[0].Toppings == nil || len(q.Lines[0].Toppings) != 0 {
			t.Errorf("line.toppings = %#v, want non-nil empty slice", q.Lines[0].Toppings)
		}
	})
}

func TestM6QuoteAllowList(t *testing.T) {
	app := newM5App(t)
	margheritaID := m5ProductID(t, app, "margherita")
	chickenID := m5ToppingID(t, app, "chicken")
	cheeseID := m5ToppingID(t, app, "cheese")

	// With no product_toppings rows, every topping is allowed.
	q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1)))
	m6AssertSummary(t, "unrestricted margherita cheese", q, m6SeedSummary(34900, 4900, 39800, 15000))

	// Restrict margherita to chicken only.
	m5Exec(t, app, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, margheritaID, chickenID)

	t.Run("disallowed topping is rejected", func(t *testing.T) {
		env := m6QuoteValidation(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1)))
		m6AssertDetails(t, "margherita cheese", env.Error.Details, "items[0].toppingIds[0]|topping is not available for this product")
	})

	t.Run("allowed topping succeeds", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"chicken"}, 1)))
		m6AssertSummary(t, "margherita chicken", q, m6SeedSummary(34900, 4900, 39800, 15000))
		m6AssertStringPtr(t, "line.toppings[0].slug", q.Lines[0].Toppings[0].Slug, m6StringPtr("chicken"))
	})

	t.Run("mixed allowed and disallowed reports disallowed index", func(t *testing.T) {
		env := m6QuoteValidation(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"chicken", "cheese"}, 1)))
		m6AssertDetails(t, "chicken+cheese", env.Error.Details, "items[0].toppingIds[1]|topping is not available for this product")

		env = m6QuoteValidation(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese", "chicken"}, 1)))
		m6AssertDetails(t, "cheese+chicken", env.Error.Details, "items[0].toppingIds[0]|topping is not available for this product")
	})

	t.Run("other products keep unrestricted toppings", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("four-cheese", "small", "thin", []string{"cheese"}, 1)))
		m6AssertSummary(t, "four-cheese cheese", q, m6SeedSummary(54900, 0, 54900, 0))
		m6AssertInt64(t, "line.unitPricePaise", q.Lines[0].UnitPricePaise, 54900)
	})

	t.Run("multiple allow-list rows permit each topping", func(t *testing.T) {
		m5Exec(t, app, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, margheritaID, cheeseID)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"chicken", "cheese"}, 1)))
		m6AssertSummary(t, "margherita chicken+cheese", q, m6SeedSummary(39900, 4900, 44800, 10000))
		m6AssertInt(t, "line.topping count", len(q.Lines[0].Toppings), 2)
		m6AssertTopping(t, "line.toppings[0]", q.Lines[0].Toppings[0], chickenID.String(), "chicken", "Chicken", 5000, false)
		m6AssertTopping(t, "line.toppings[1]", q.Lines[0].Toppings[1], cheeseID.String(), "cheese", "Cheese", 5000, true)
	})
}

func TestM6QuoteToppingLimitsAndDeduplication(t *testing.T) {
	app := newM5App(t)
	cheeseID := m5ToppingID(t, app, "cheese").String()

	extraIDs := make([]uuid.UUID, 0, 8)
	for i := 1; i <= 8; i++ {
		id := uuid.New()
		extraIDs = append(extraIDs, id)
		m5Exec(t, app,
			`INSERT INTO toppings (id, slug, name, price_paise, is_veg, sort_order) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, fmt.Sprintf("extra-%d", i), fmt.Sprintf("Extra %d", i), int64(5000), true, 10+i,
		)
	}

	seedSlugs := []string{"chicken", "jalapeno", "cheese"}
	extraSlugs := make([]string, 0, 8)
	for i := 1; i <= 8; i++ {
		extraSlugs = append(extraSlugs, fmt.Sprintf("extra-%d", i))
	}

	t.Run("eleven distinct toppings rejected", func(t *testing.T) {
		toppings := append(append([]string{}, seedSlugs...), extraSlugs...)
		env := m6QuoteValidation(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", toppings, 1)))
		m6AssertDetails(t, "11 distinct", env.Error.Details, "items[0].toppingIds|must contain at most 10 distinct toppings")
	})

	t.Run("ten distinct toppings accepted", func(t *testing.T) {
		toppings := append(append([]string{}, seedSlugs...), extraSlugs[:7]...)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", toppings, 1)))
		m6AssertSummary(t, "10 distinct", q, m6SeedSummary(79900, 0, 79900, 0))
		line := q.Lines[0]
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 79900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 79900)
		if len(line.Toppings) != 10 {
			t.Fatalf("line.toppings = %d, want 10", len(line.Toppings))
		}
	})

	t.Run("eleven refs with ten distinct dedupe before cap", func(t *testing.T) {
		toppings := append(append([]string{}, seedSlugs...), extraSlugs[:7]...)
		toppings = append(toppings, strings.ToUpper(cheeseID))
		if len(toppings) != 11 {
			t.Fatalf("test setup: refs = %d, want 11", len(toppings))
		}
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", toppings, 1)))
		m6AssertSummary(t, "11 refs 10 distinct", q, m6SeedSummary(79900, 0, 79900, 0))
		line := q.Lines[0]
		if len(line.Toppings) != 10 {
			t.Fatalf("line.toppings = %d, want 10", len(line.Toppings))
		}
		m6AssertStringPtr(t, "line.toppings[0].id", line.Toppings[0].ID, m6StringPtr(m5ToppingID(t, app, "chicken").String()))
		m6AssertStringPtr(t, "line.toppings[2].id", line.Toppings[2].ID, m6StringPtr(cheeseID))
		m6AssertStringPtr(t, "line.toppings[2].slug", line.Toppings[2].Slug, m6StringPtr("cheese"))
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 79900)
	})

	t.Run("duplicate slug and uuid billed once", func(t *testing.T) {
		toppings := []string{"cheese", strings.ToUpper(cheeseID), "cheese"}
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", toppings, 1)))
		m6AssertSummary(t, "duplicate cheese", q, m6SeedSummary(34900, 4900, 39800, 15000))
		line := q.Lines[0]
		if len(line.Toppings) != 1 {
			t.Fatalf("line.toppings = %d, want 1", len(line.Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID, "cheese", "Cheese", 5000, true)
	})

	t.Run("extra toppings appear in canonical UUID form", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"extra-1", "extra-8"}, 1)))
		m6AssertSummary(t, "extra toppings", q, m6SeedSummary(39900, 4900, 44800, 10000))
		if len(q.Lines[0].Toppings) != 2 {
			t.Fatalf("line.toppings = %d, want 2", len(q.Lines[0].Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", q.Lines[0].Toppings[0], extraIDs[0].String(), "extra-1", "Extra 1", 5000, true)
		m6AssertTopping(t, "line.toppings[1]", q.Lines[0].Toppings[1], extraIDs[7].String(), "extra-8", "Extra 8", 5000, true)
	})
}

func TestM6QuoteUnavailableProducts(t *testing.T) {
	app := newM5App(t)

	q, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 1)))
	m6AssertSummary(t, "baseline pepsi", q, m6SeedSummary(6000, 4900, 10900, 43900))

	m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepsi'`)

	t.Run("unavailable product returns 409", func(t *testing.T) {
		env := m6QuoteUnavailable(t, app, m6Items(m6SimpleItem("pepsi", 1)))
		m6AssertDetails(t, "single pepsi", env.Error.Details, "items[0]|product is unavailable")
	})

	t.Run("mixed available and unavailable reports only offending index", func(t *testing.T) {
		env := m6QuoteUnavailable(t, app, m6Items(
			m6PizzaItem("margherita", "small", "thin", nil, 1),
			m6SimpleItem("pepsi", 2),
			m6SimpleItem("chocolate-sundae", 1),
		))
		m6AssertDetails(t, "mixed", env.Error.Details, "items[1]|product is unavailable")
	})

	t.Run("multiple unavailable products report each index in order", func(t *testing.T) {
		m5Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'chocolate-sundae'`)

		env := m6QuoteUnavailable(t, app, m6Items(
			m6SimpleItem("pepsi", 1),
			m6SimpleItem("chocolate-sundae", 1),
		))
		m6AssertDetails(t, "both unavailable", env.Error.Details,
			"items[0]|product is unavailable",
			"items[1]|product is unavailable",
		)

		env = m6QuoteUnavailable(t, app, m6Items(
			m6SimpleItem("pepsi", 1),
			m6PizzaItem("margherita", "small", "thin", nil, 1),
			m6SimpleItem("chocolate-sundae", 1),
		))
		m6AssertDetails(t, "non-adjacent unavailable", env.Error.Details,
			"items[0]|product is unavailable",
			"items[2]|product is unavailable",
		)
	})

	t.Run("validation errors take precedence over 409", func(t *testing.T) {
		env := m6QuoteValidation(t, app, m6Items(m6SimpleItem("pepsi", 0)))
		m6AssertDetails(t, "unavailable + qty 0", env.Error.Details, "items[0].quantity|must be between 1 and 20")

		env = m6QuoteValidation(t, app, m6Items(m6SimpleItem("not-a-product", 1), m6SimpleItem("pepsi", 1)))
		m6AssertDetails(t, "unknown + unavailable", env.Error.Details, "items[0].productId|must be an existing product")

		env = m6QuoteValidation(t, app, m6Items(
			map[string]any{"productId": "margherita", "quantity": 1},
			m6SimpleItem("pepsi", 1),
		))
		m6AssertDetails(t, "missing options + unavailable", env.Error.Details,
			"items[0].size|is required for pizzas",
			"items[0].crust|is required for pizzas",
		)
	})

	t.Run("soft-deleted product returns 409 even when flagged available", func(t *testing.T) {
		m5Exec(t, app, `UPDATE products SET is_available = true, deleted_at = now() WHERE slug = 'chocolate-sundae'`)

		env := m6QuoteUnavailable(t, app, m6Items(m6SimpleItem("chocolate-sundae", 1)))
		m6AssertDetails(t, "deleted sundae", env.Error.Details, "items[0]|product is unavailable")

		env = m6QuoteUnavailable(t, app, m6Items(
			m6PizzaItem("margherita", "small", "thin", nil, 1),
			m6SimpleItem("chocolate-sundae", 1),
		))
		m6AssertDetails(t, "deleted sundae mixed", env.Error.Details, "items[1]|product is unavailable")

		env = m6QuoteValidation(t, app, m6Items(m6SimpleItem("chocolate-sundae", 0)))
		m6AssertDetails(t, "deleted sundae validation precedence", env.Error.Details, "items[0].quantity|must be between 1 and 20")
	})

	t.Run("re-enabled product is available again", func(t *testing.T) {
		m5Exec(t, app, `UPDATE products SET is_available = true WHERE slug = 'pepsi'`)
		q, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 1)))
		m6AssertSummary(t, "re-enabled pepsi", q, m6SeedSummary(6000, 4900, 10900, 43900))
	})
}

func TestM6QuoteUnavailableOptionsAndToppings(t *testing.T) {
	app := newM5App(t)
	cheeseID := m5ToppingID(t, app, "cheese").String()

	t.Run("inactive size marks line unavailable and excluded from totals", func(t *testing.T) {
		m5Exec(t, app, `UPDATE sizes SET is_active = false WHERE slug = 'large'`)

		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thin", nil, 1)))
		m6AssertSummary(t, "inactive large", q, m6SeedSummary(0, 0, 0, 49900))
		if len(q.Lines) != 1 {
			t.Fatalf("lines = %d, want 1", len(q.Lines))
		}
		line := q.Lines[0]
		m6AssertStringPtr(t, "line.size", line.Size, m6StringPtr("large"))
		m6AssertStringPtr(t, "line.crust", line.Crust, m6StringPtr("thin"))
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 49900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 49900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("OPTION_UNAVAILABLE"))
		if line.Toppings == nil || len(line.Toppings) != 0 {
			t.Errorf("line.toppings = %#v, want non-nil empty slice", line.Toppings)
		}

		rawLine := m6RawLine(t, raw, 0)
		m6AssertRawJSON(t, "raw line.unavailableReason", rawLine["unavailableReason"], `"OPTION_UNAVAILABLE"`)
		m6AssertRawJSON(t, "raw line.size", rawLine["size"], `"large"`)
		m6AssertRawJSON(t, "raw line.crust", rawLine["crust"], `"thin"`)
		m6AssertRawJSON(t, "raw line.toppings", rawLine["toppings"], `[]`)

		q, _ = m6QuoteOK(t, app, m6Items(
			m6PizzaItem("margherita", "large", "thin", nil, 1),
			m6SimpleItem("pepsi", 2),
		))
		m6AssertSummary(t, "inactive large plus pepsi", q, m6SeedSummary(12000, 4900, 16900, 37900))
		if len(q.Lines) != 2 {
			t.Fatalf("lines = %d, want 2", len(q.Lines))
		}
		m6AssertBool(t, "lines[0].isAvailable", q.Lines[0].IsAvailable, false)
		m6AssertStringPtr(t, "lines[0].unavailableReason", q.Lines[0].UnavailableReason, m6StringPtr("OPTION_UNAVAILABLE"))
		m6AssertInt64(t, "lines[0].unitPricePaise", q.Lines[0].UnitPricePaise, 49900)
		m6AssertBool(t, "lines[1].isAvailable", q.Lines[1].IsAvailable, true)
		m6AssertStringPtr(t, "lines[1].unavailableReason", q.Lines[1].UnavailableReason, nil)
		m6AssertInt64(t, "lines[1].unitPricePaise", q.Lines[1].UnitPricePaise, 6000)
		m6AssertInt64(t, "lines[1].lineTotalPaise", q.Lines[1].LineTotalPaise, 12000)
	})

	t.Run("inactive crust marks line unavailable", func(t *testing.T) {
		m5Exec(t, app, `UPDATE sizes SET is_active = true WHERE slug = 'large'`)
		m5Exec(t, app, `UPDATE crusts SET is_active = false WHERE slug = 'thick'`)

		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "medium", "thick", nil, 1)))
		m6AssertSummary(t, "inactive thick", q, m6SeedSummary(0, 0, 0, 49900))
		line := q.Lines[0]
		m6AssertStringPtr(t, "line.size", line.Size, m6StringPtr("medium"))
		m6AssertStringPtr(t, "line.crust", line.Crust, m6StringPtr("thick"))
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 44900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 44900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("OPTION_UNAVAILABLE"))
	})

	t.Run("unavailable topping marks line unavailable but keeps snapshot", func(t *testing.T) {
		m5Exec(t, app, `UPDATE crusts SET is_active = true WHERE slug = 'thick'`)
		m5Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'cheese'`)

		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 2)))
		m6AssertSummary(t, "inactive cheese", q, m6SeedSummary(0, 0, 0, 49900))
		line := q.Lines[0]
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 34900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 69800)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
		if len(line.Toppings) != 1 {
			t.Fatalf("line.toppings = %d, want 1", len(line.Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID, "cheese", "Cheese", 5000, true)
		m6AssertRawJSON(t, "raw line.unavailableReason", m6RawLine(t, raw, 0)["unavailableReason"], `"TOPPING_UNAVAILABLE"`)

		q, _ = m6QuoteOK(t, app, m6Items(
			m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 1),
			m6SimpleItem("pepsi", 1),
		))
		m6AssertSummary(t, "inactive cheese plus pepsi", q, m6SeedSummary(6000, 4900, 10900, 43900))
		if len(q.Lines) != 2 {
			t.Fatalf("lines = %d, want 2", len(q.Lines))
		}
		m6AssertBool(t, "lines[0].isAvailable", q.Lines[0].IsAvailable, false)
		m6AssertStringPtr(t, "lines[0].unavailableReason", q.Lines[0].UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
		m6AssertInt64(t, "lines[0].lineTotalPaise", q.Lines[0].LineTotalPaise, 34900)
		m6AssertBool(t, "lines[1].isAvailable", q.Lines[1].IsAvailable, true)
		m6AssertInt64(t, "lines[1].lineTotalPaise", q.Lines[1].LineTotalPaise, 6000)
	})

	t.Run("topping reason takes priority over option reason", func(t *testing.T) {
		m5Exec(t, app, `UPDATE sizes SET is_active = false WHERE slug = 'large'`)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thin", []string{"cheese"}, 1)))
		m6AssertSummary(t, "topping and option unavailable", q, m6SeedSummary(0, 0, 0, 49900))
		line := q.Lines[0]
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 54900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 54900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
	})

	t.Run("option reason when topping is available", func(t *testing.T) {
		m5Exec(t, app, `UPDATE toppings SET is_available = true WHERE slug = 'cheese'`)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thin", []string{"cheese"}, 1)))
		m6AssertSummary(t, "option only unavailable", q, m6SeedSummary(0, 0, 0, 49900))
		line := q.Lines[0]
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 54900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 54900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("OPTION_UNAVAILABLE"))
	})

	t.Run("one unavailable topping among several", func(t *testing.T) {
		m5Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'jalapeno'`)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese", "jalapeno"}, 1)))
		m6AssertSummary(t, "cheese plus unavailable jalapeno", q, m6SeedSummary(0, 0, 0, 49900))
		line := q.Lines[0]
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 39900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 39900)
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, false)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, m6StringPtr("TOPPING_UNAVAILABLE"))
		if len(line.Toppings) != 2 {
			t.Fatalf("line.toppings = %d, want 2", len(line.Toppings))
		}
		m5Exec(t, app, `UPDATE toppings SET is_available = true WHERE slug = 'jalapeno'`)
	})

	t.Run("nil threshold with only unavailable lines yields zero delivery", func(t *testing.T) {
		m5Exec(t, app, `UPDATE restaurants SET free_delivery_threshold_paise = NULL`)
		q, raw := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thin", []string{"cheese"}, 1)))
		want := m6SeedSummary(0, 0, 0, 0)
		want.Threshold = nil
		m6AssertSummary(t, "nil threshold unavailable", q, want)
		m6AssertRawJSON(t, "quote.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "null")
		m6AssertInt64(t, "line.unitPricePaise", q.Lines[0].UnitPricePaise, 54900)
		m6AssertBool(t, "line.isAvailable", q.Lines[0].IsAvailable, false)
	})

	t.Run("restored options and toppings price normally", func(t *testing.T) {
		m5Exec(t, app, `UPDATE sizes SET is_active = true WHERE slug = 'large'`)
		m5Exec(t, app, `UPDATE restaurants SET free_delivery_threshold_paise = 49900`)
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "large", "thin", []string{"cheese"}, 1)))
		m6AssertSummary(t, "restored", q, m6SeedSummary(54900, 0, 54900, 0))
		line := q.Lines[0]
		m6AssertBool(t, "line.isAvailable", line.IsAvailable, true)
		m6AssertStringPtr(t, "line.unavailableReason", line.UnavailableReason, nil)
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 54900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 54900)
	})
}

func TestM6QuoteOptionalFieldsAndPublicAccess(t *testing.T) {
	app := newM5App(t)

	baseline, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem("pepsi", 1)))
	m6AssertSummary(t, "baseline", baseline, m6SeedSummary(6000, 4900, 10900, 43900))

	cases := []struct {
		name string
		body map[string]any
	}{
		{
			name: "coupon code ignored",
			body: map[string]any{
				"items":      []map[string]any{m6SimpleItem("pepsi", 1)},
				"couponCode": "SAVE50",
			},
		},
		{
			name: "empty coupon code ignored",
			body: map[string]any{
				"items":      []map[string]any{m6SimpleItem("pepsi", 1)},
				"couponCode": "",
			},
		},
		{
			name: "coupon and address ignored",
			body: map[string]any{
				"items":      []map[string]any{m6SimpleItem("pepsi", 1)},
				"couponCode": "SAVE50",
				"address": map[string]any{
					"postalCode": "110001",
					"city":       "New Delhi",
				},
			},
		},
		{
			name: "partial address ignored",
			body: map[string]any{
				"items":   []map[string]any{m6SimpleItem("pepsi", 1)},
				"address": map[string]any{"postalCode": "110001"},
			},
		},
		{
			name: "empty address object ignored",
			body: map[string]any{
				"items":   []map[string]any{m6SimpleItem("pepsi", 1)},
				"address": map[string]any{},
			},
		},
		{
			name: "explicit nulls ignored",
			body: map[string]any{
				"items":      []map[string]any{m6SimpleItem("pepsi", 1)},
				"couponCode": nil,
				"address":    nil,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q, _ := m6QuoteOK(t, app, tc.body)
			m6AssertSummary(t, tc.name, q, m6SeedSummary(6000, 4900, 10900, 43900))
			if !reflect.DeepEqual(q, baseline) {
				t.Errorf("quote = %+v, want identical baseline %+v", q, baseline)
			}
		})
	}

	t.Run("no authorization header required", func(t *testing.T) {
		w := m6Post(t, app, m6Items(m6SimpleItem("pepsi", 1)))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", w.Code, w.Body.String())
		}
		if got := w.Header().Get("WWW-Authenticate"); got != "" {
			t.Errorf("WWW-Authenticate = %q, want empty", got)
		}
	})
}

func TestM6QuoteLiveReprice(t *testing.T) {
	app := newM5App(t)
	body := m6Items(m6PizzaItem("margherita", "small", "thin", []string{"cheese"}, 2))

	q, _ := m6QuoteOK(t, app, body)
	m6AssertSummary(t, "initial", q, m6SeedSummary(69800, 0, 69800, 0))
	m6AssertInt64(t, "initial unit", q.Lines[0].UnitPricePaise, 34900)
	m6AssertInt64(t, "initial line total", q.Lines[0].LineTotalPaise, 69800)

	m5Exec(t, app, `UPDATE products SET base_price_paise = $1 WHERE slug = 'margherita'`, int64(31000))
	q, _ = m6QuoteOK(t, app, body)
	m6AssertSummary(t, "after base price", q, m6SeedSummary(72000, 0, 72000, 0))
	m6AssertInt64(t, "after base price unit", q.Lines[0].UnitPricePaise, 36000)
	m6AssertInt64(t, "after base price line total", q.Lines[0].LineTotalPaise, 72000)

	m5Exec(t, app, `UPDATE toppings SET price_paise = $1 WHERE slug = 'cheese'`, int64(6000))
	q, _ = m6QuoteOK(t, app, body)
	m6AssertSummary(t, "after topping price", q, m6SeedSummary(74000, 0, 74000, 0))
	m6AssertInt64(t, "after topping price unit", q.Lines[0].UnitPricePaise, 37000)
	m6AssertInt64(t, "after topping price line total", q.Lines[0].LineTotalPaise, 74000)
	m6AssertInt64(t, "after topping price topping", q.Lines[0].Toppings[0].PricePaise, 6000)

	m5Exec(t, app, `UPDATE sizes SET price_delta_paise = $1 WHERE slug = 'small'`, int64(2000))
	q, _ = m6QuoteOK(t, app, body)
	m6AssertSummary(t, "after size delta", q, m6SeedSummary(78000, 0, 78000, 0))
	m6AssertInt64(t, "after size delta unit", q.Lines[0].UnitPricePaise, 39000)
	m6AssertInt64(t, "after size delta line total", q.Lines[0].LineTotalPaise, 78000)

	m5Exec(t, app,
		`UPDATE restaurants SET delivery_fee_paise = $1, free_delivery_threshold_paise = $2, min_order_paise = $3, estimated_delivery_minutes = $4`,
		int64(5900), int64(100000), int64(95000), 55,
	)
	q, raw := m6QuoteOK(t, app, body)
	m6AssertSummary(t, "after restaurant config", q, m6Summary{
		Subtotal:   78000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      83900,
		Currency:   "INR",
		Threshold:  m6Int64Ptr(100000),
		AmountFree: 22000,
		MinOrder:   95000,
		AmountMin:  17000,
		ETA:        55,
	})
	m6AssertRawJSON(t, "quote.freeDeliveryThresholdPaise", raw["freeDeliveryThresholdPaise"], "100000")
}

func TestM6QuoteReferenceFormats(t *testing.T) {
	app := newM5App(t)
	margheritaID := m5ProductID(t, app, "margherita")
	cheeseID := m5ToppingID(t, app, "cheese")

	t.Run("uppercase uuid refs normalize to canonical lowercase", func(t *testing.T) {
		body := m6Items(map[string]any{
			"productId":  strings.ToUpper(margheritaID.String()),
			"size":       "small",
			"crust":      "thin",
			"toppingIds": []string{strings.ToUpper(cheeseID.String())},
			"quantity":   1,
		})
		q, _ := m6QuoteOK(t, app, body)
		m6AssertSummary(t, "uppercase uuid refs", q, m6SeedSummary(34900, 4900, 39800, 15000))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, margheritaID.String())
		m6AssertString(t, "line.productSlug", line.ProductSlug, "margherita")
		if len(line.Toppings) != 1 {
			t.Fatalf("line.toppings = %d, want 1", len(line.Toppings))
		}
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID.String(), "cheese", "Cheese", 5000, true)
	})

	t.Run("slug refs resolve to canonical uuids", func(t *testing.T) {
		q, _ := m6QuoteOK(t, app, m6Items(m6PizzaItem("margherita", "small", "thin", []string{"chicken"}, 1)))
		m6AssertSummary(t, "slug refs", q, m6SeedSummary(34900, 4900, 39800, 15000))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, margheritaID.String())
		m6AssertStringPtr(t, "line.toppings[0].id", line.Toppings[0].ID, m6StringPtr(m5ToppingID(t, app, "chicken").String()))
		m6AssertStringPtr(t, "line.toppings[0].slug", line.Toppings[0].Slug, m6StringPtr("chicken"))
	})

	t.Run("mixed uuid and slug refs", func(t *testing.T) {
		body := m6Items(map[string]any{
			"productId":  margheritaID.String(),
			"size":       "medium",
			"crust":      "thick",
			"toppingIds": []string{"cheese", m5ToppingID(t, app, "chicken").String()},
			"quantity":   2,
		})
		q, _ := m6QuoteOK(t, app, body)
		// unit = 29900 + 10000 + 5000 + 5000 + 5000 = 54900; x2 = 109800.
		m6AssertSummary(t, "mixed refs", q, m6SeedSummary(109800, 0, 109800, 0))
		line := q.Lines[0]
		m6AssertString(t, "line.productId", line.ProductID, margheritaID.String())
		m6AssertInt64(t, "line.unitPricePaise", line.UnitPricePaise, 54900)
		m6AssertInt64(t, "line.lineTotalPaise", line.LineTotalPaise, 109800)
		m6AssertInt(t, "line.topping count", len(line.Toppings), 2)
		m6AssertTopping(t, "line.toppings[0]", line.Toppings[0], cheeseID.String(), "cheese", "Cheese", 5000, true)
	})
}

func m6Int64Ptr(v int64) *int64 { return &v }
