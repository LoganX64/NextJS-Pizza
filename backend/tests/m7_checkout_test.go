//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- Shared assertions for this file ---------------------------------------

func m7ExpectServiceHTTPError(t *testing.T, label string, err error, status int, code, message string) *orders.HTTPError {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected error, got nil", label)
	}
	var httpErr *orders.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("%s: error type %T (%v), want *orders.HTTPError", label, err, err)
	}
	if httpErr.Status != status || httpErr.Code != code {
		t.Errorf("%s: error = %d %s (%q), want %d %s", label, httpErr.Status, httpErr.Code, httpErr.Message, status, code)
	}
	if message != "" && httpErr.Message != message {
		t.Errorf("%s: message = %q, want %q", label, httpErr.Message, message)
	}
	return httpErr
}

func m7AssertPayment(t *testing.T, label string, p m7Payment, order m7Order) {
	t.Helper()
	if _, err := uuid.Parse(p.ID); err != nil {
		t.Errorf("%s.id = %q, not a UUID: %v", label, p.ID, err)
	}
	m6AssertString(t, label+".orderId", p.OrderID, order.ID)
	m6AssertString(t, label+".provider", p.Provider, "mock")
	m6AssertStringPtr(t, label+".providerOrderId", p.ProviderOrderID, nil)
	m6AssertStringPtr(t, label+".providerPaymentId", p.ProviderPaymentID, nil)
	m6AssertInt64(t, label+".amountPaise", p.AmountPaise, order.TotalPaise)
	m6AssertString(t, label+".currency", p.Currency, "INR")
	m6AssertString(t, label+".status", p.Status, "created")
	m6AssertStringPtr(t, label+".method", p.Method, m6StringPtr("online"))
	m6AssertStringPtr(t, label+".failureReason", p.FailureReason, nil)
	m7ParseTime(t, label+".createdAt", p.CreatedAt)
}

// --- Auth and no-store ------------------------------------------------------

func TestM7OrdersAuthAndNoStore(t *testing.T) {
	app := m7NewApp(t)
	ref := newUUID(t).String()
	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"list", http.MethodGet, "/api/v1/orders", nil},
		{"checkout", http.MethodPost, "/api/v1/orders", m7BaseCheckoutBody()},
		{"active", http.MethodGet, "/api/v1/orders/active", nil},
		{"detail by id", http.MethodGet, "/api/v1/orders/" + ref, nil},
		{"detail by number", http.MethodGet, "/api/v1/orders/PZ20261221-001", nil},
		{"tracking", http.MethodGet, "/api/v1/orders/" + ref + "/tracking", nil},
		{"cancel", http.MethodPost, "/api/v1/orders/" + ref + "/cancel", map[string]any{"reason": "changed mind"}},
		{"reorder", http.MethodPost, "/api/v1/orders/" + ref + "/reorder", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := m7Do(t, app, tc.method, tc.path, "", tc.body)
			m7ExpectError(t, tc.name, w, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		})
	}
	t.Run("malformed bearer token", func(t *testing.T) {
		w := m7Do(t, app, http.MethodGet, "/api/v1/orders", "not-a-jwt", nil)
		m7ExpectError(t, "malformed bearer", w, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
	})
	t.Run("bogus bearer token", func(t *testing.T) {
		w := m7Do(t, app, http.MethodGet, "/api/v1/orders/active", "abc.def.ghi", nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("bogus bearer status = %d, want 401 (body=%q)", w.Code, w.Body.String())
		}
		m7AssertNoStore(t, "bogus bearer", w)
	})
	if got := m7CountRows(t, app); got.Orders != 0 || got.Carts != 0 {
		t.Errorf("anonymous requests wrote rows: %+v", got)
	}
}

// --- Checkout success, snapshots, amounts and persisted state --------------

func TestM7CheckoutSuccessSnapshots(t *testing.T) {
	app := m7NewApp(t)
	userID, token := m7NewUser(t, app, "m7-checkout-success@example.com")

	items := []map[string]any{
		m6PizzaItem("margherita", "medium", "thick", []string{"cheese", "jalapeno"}, 2),
		m6SimpleItem("pepsi", 1),
	}
	quote, _ := m6QuoteOK(t, app, map[string]any{"items": items})

	addr := map[string]any{
		"recipientName": "  Test Recipient  ",
		"phone":         "98765 43210",
		"line1":         "  12 Silco Street  ",
		"line2":         "   ",
		"city":          " New Delhi ",
		"state":         " Delhi ",
		"postalCode":    " 110001 ",
	}
	body := map[string]any{
		"items":               items,
		"deliveryAddress":     addr,
		"paymentMethod":       "online",
		"specialInstructions": "  Extra spicy  ",
		"couponCode":          "WELCOME",
	}

	data, raw, w := m7CheckoutOK(t, app, token, body)
	order, payment := data.Order, data.Payment

	if _, err := uuid.Parse(order.ID); err != nil {
		t.Errorf("order.id = %q, not UUID: %v", order.ID, err)
	}
	if want := "PZ" + orderNumberISTDay(t, order.CreatedAt) + "-001"; order.OrderNumber != want {
		t.Errorf("order.orderNumber = %q, want %q", order.OrderNumber, want)
	}
	m6AssertString(t, "order.userId", order.UserID, userID.String())
	m6AssertString(t, "order.status", order.Status, "pending_payment")
	m6AssertString(t, "order.paymentStatus", order.PaymentStatus, "pending")
	m6AssertString(t, "order.paymentMethod", order.PaymentMethod, "online")
	m6AssertInt64(t, "order.subtotalPaise", order.SubtotalPaise, quote.SubtotalPaise)
	m6AssertInt64(t, "order.deliveryFeePaise", order.DeliveryFeePaise, quote.DeliveryFeePaise)
	m6AssertInt64(t, "order.discountPaise", order.DiscountPaise, quote.DiscountPaise)
	m6AssertInt64(t, "order.taxPaise", order.TaxPaise, quote.TaxPaise)
	m6AssertInt64(t, "order.totalPaise", order.TotalPaise, quote.TotalPaise)
	m6AssertInt64(t, "order.subtotalPaise", order.SubtotalPaise, 115800)
	m6AssertInt64(t, "order.deliveryFeePaise", order.DeliveryFeePaise, 0)
	m6AssertInt64(t, "order.totalPaise", order.TotalPaise, 115800)
	m6AssertString(t, "order.currency", order.Currency, "INR")
	m6AssertStringPtr(t, "order.specialInstructions", order.SpecialInstructions, m6StringPtr("Extra spicy"))
	m6AssertStringPtr(t, "order.placedAt", order.PlacedAt, nil)
	m6AssertStringPtr(t, "order.confirmedAt", order.ConfirmedAt, nil)
	m6AssertStringPtr(t, "order.estimatedDeliveryAt", order.EstimatedDeliveryAt, nil)
	m6AssertStringPtr(t, "order.deliveredAt", order.DeliveredAt, nil)
	m6AssertStringPtr(t, "order.cancelledAt", order.CancelledAt, nil)
	m6AssertStringPtr(t, "order.cancellationReason", order.CancellationReason, nil)
	m7ParseTime(t, "order.createdAt", order.CreatedAt)
	m7ParseTime(t, "order.updatedAt", order.UpdatedAt)
	if order.CreatedAt != order.UpdatedAt {
		t.Errorf("new order createdAt %q != updatedAt %q", order.CreatedAt, order.UpdatedAt)
	}

	// Raw JSON null/array contract for the pending order.
	orderRaw := m6JSONObject(t, "data.order", raw["order"])
	for _, key := range []string{"placedAt", "confirmedAt", "estimatedDeliveryAt", "deliveredAt", "cancelledAt", "cancellationReason"} {
		m6AssertRawJSON(t, "data.order."+key, orderRaw[key], "null")
	}
	m6AssertRawJSON(t, "data.order.specialInstructions", orderRaw["specialInstructions"], `"Extra spicy"`)
	m5JSONArray(t, "data.order.items", orderRaw["items"]) // non-null, 2 entries

	// Address snapshot: trimmed inline fields, normalized phone, blank line2
	// dropped, default country IN.
	m6AssertString(t, "address.recipientName", order.Address.RecipientName, "Test Recipient")
	m6AssertString(t, "address.phone", order.Address.Phone, "+919876543210")
	m6AssertString(t, "address.line1", order.Address.Line1, "12 Silco Street")
	m6AssertStringPtr(t, "address.line2", order.Address.Line2, nil)
	m6AssertString(t, "address.city", order.Address.City, "New Delhi")
	m6AssertString(t, "address.state", order.Address.State, "Delhi")
	m6AssertString(t, "address.postalCode", order.Address.PostalCode, "110001")
	m6AssertString(t, "address.country", order.Address.Country, "IN")
	addrRaw := m6JSONObject(t, "data.order.address", orderRaw["address"])
	m6AssertRawJSON(t, "data.order.address.line2", addrRaw["line2"], "null")
	m6AssertRawJSON(t, "data.order.address.country", addrRaw["country"], `"IN"`)

	// Item snapshots.
	if len(order.Items) != 2 {
		t.Fatalf("order.items = %d, want 2", len(order.Items))
	}
	margheritaID := m5ProductID(t, app, "margherita").String()
	pepsiID := m5ProductID(t, app, "pepsi").String()
	cheeseID := m5ToppingID(t, app, "cheese").String()
	jalapenoID := m5ToppingID(t, app, "jalapeno").String()

	pizza := order.Items[0]
	m7AssertOrderItem(t, "pizza", pizza, m7OrderItemWant{
		ProductID:      m6StringPtr(margheritaID),
		ProductSlug:    "margherita",
		Name:           "Margherita Pizza",
		ImageURL:       "/icons/images/menu/pizza/Isolated%20Margherita%20Pizza%20Delight.png",
		CategoryType:   "pizza",
		IsVeg:          m6BoolPtr(true),
		Size:           m6StringPtr("Medium"),
		Crust:          m6StringPtr("Thick"),
		BasePricePaise: 29900,
		UnitPricePaise: 54900,
		Quantity:       2,
		LineTotalPaise: 109800,
		Toppings: []m7ToppingWant{
			{ID: m6StringPtr(cheeseID), Slug: m6StringPtr("cheese"), Name: "Cheese", PricePaise: 5000, IsVeg: m6BoolPtr(true)},
			{ID: m6StringPtr(jalapenoID), Slug: m6StringPtr("jalapeno"), Name: "Jalapeño", PricePaise: 5000, IsVeg: m6BoolPtr(true)},
		},
	})
	pepsi := order.Items[1]
	m7AssertOrderItem(t, "pepsi", pepsi, m7OrderItemWant{
		ProductID:      m6StringPtr(pepsiID),
		ProductSlug:    "pepsi",
		Name:           "Pepsi",
		ImageURL:       "/icons/images/menu/beverages/HD%20Cold%20Pepsi%20Soda%20Can%20Transparent%20PNG.png",
		CategoryType:   "beverage",
		IsVeg:          nil,
		Size:           nil,
		Crust:          nil,
		BasePricePaise: 6000,
		UnitPricePaise: 6000,
		Quantity:       1,
		LineTotalPaise: 6000,
		Toppings:       nil,
	})

	// Pending tracking steps and initial history row.
	m7AssertSteps(t, "order.trackingSteps", order.TrackingSteps, []m7StepWant{
		{Key: "order_placed", Label: "Order Placed", State: "pending"},
		{Key: "preparing", Label: "Preparing", State: "pending"},
		{Key: "on_the_way", Label: "On the Way", State: "pending"},
		{Key: "delivered", Label: "Delivered", State: "pending"},
	})
	if len(order.StatusHistory) != 1 {
		t.Fatalf("statusHistory len = %d, want 1", len(order.StatusHistory))
	}
	hist := order.StatusHistory[0]
	if _, err := uuid.Parse(hist.ID); err != nil {
		t.Errorf("history.id = %q, not UUID: %v", hist.ID, err)
	}
	m6AssertStringPtr(t, "history.fromStatus", hist.FromStatus, nil)
	m6AssertString(t, "history.toStatus", hist.ToStatus, "pending_payment")
	m6AssertStringPtr(t, "history.note", hist.Note, nil)
	m6AssertStringPtr(t, "history.changedByUserId", hist.ChangedByUserID, m6StringPtr(userID.String()))
	m7ParseTime(t, "history.createdAt", hist.CreatedAt)
	m6AssertRawJSON(t, "raw history fromStatus", m6JSONObject(t, "raw history", m5JSONArray(t, "raw history array", orderRaw["statusHistory"])[0])["fromStatus"], "null")

	m7AssertPayment(t, "payment", payment, order)
	if order.CreatedAt != payment.CreatedAt {
		t.Errorf("payment.createdAt = %q, want order.createdAt %q (same transaction)", payment.CreatedAt, order.CreatedAt)
	}
	m6AssertRawJSON(t, "data.payment.method", m6JSONObject(t, "data.payment", raw["payment"])["method"], `"online"`)

	// Persisted rows mirror the response.
	orderUUID := uuid.MustParse(order.ID)
	row := m7OrderByID(t, app, orderUUID)
	m6AssertString(t, "db.status", row.Status, "pending_payment")
	m6AssertString(t, "db.payment_status", row.PaymentStatus, "pending")
	m6AssertString(t, "db.payment_method", row.PaymentMethod, "online")
	if row.PlacedAt.Valid || row.ConfirmedAt.Valid || row.EstimatedDeliveryAt.Valid || row.DeliveredAt.Valid || row.CancelledAt.Valid {
		t.Errorf("pending order has lifecycle timestamps set: %+v", row)
	}
	if row.IdempotencyKey.Valid {
		t.Errorf("db.idempotency_key = %q, want NULL", row.IdempotencyKey.String)
	}
	if !row.SpecialInstructions.Valid || row.SpecialInstructions.String != "Extra spicy" {
		t.Errorf("db.special_instructions = %+v, want Extra spicy", row.SpecialInstructions)
	}
	m6AssertString(t, "db.order_number", row.OrderNumber, order.OrderNumber)
	m6AssertInt64(t, "db.total_paise", row.TotalPaise, 115800)
	if got := m7OrderItemsRows(t, app, orderUUID); len(got) != 2 {
		t.Errorf("db order_items = %d, want 2", len(got))
	}
	if got := m7HistoryRowList(t, app, orderUUID); len(got) != 1 {
		t.Errorf("db order_status_history = %d, want 1", len(got))
	} else {
		if !got[0].ChangedByUserID.Valid || got[0].ChangedByUserID.UUID != userID {
			t.Errorf("db history changed_by = %+v, want %s", got[0].ChangedByUserID, userID)
		}
		if got[0].FromStatus.Valid || got[0].ToStatus != "pending_payment" {
			t.Errorf("db history = %+v, want null -> pending_payment", got[0])
		}
	}
	payments := m7PaymentRows(t, app, orderUUID)
	if len(payments) != 1 {
		t.Fatalf("db payments = %d, want 1", len(payments))
	}
	prow := payments[0]
	m6AssertString(t, "db payment.provider", prow.Provider, "mock")
	m6AssertString(t, "db payment.status", prow.Status, "created")
	m6AssertInt64(t, "db payment.amount", prow.AmountPaise, 115800)
	if !prow.Method.Valid || prow.Method.String != "online" {
		t.Errorf("db payment.method = %+v, want online", prow.Method)
	}
	if got := m7RefundRows(t, app, orderUUID); len(got) != 0 {
		t.Errorf("db refunds = %d, want 0", len(got))
	}

	day := orderNumberISTDay(t, order.CreatedAt)
	gotCounter := queryInt(t, app.pool, `SELECT last_value FROM order_number_counters WHERE day = $1::date`, day)
	m6AssertInt64(t, "counter."+day, gotCounter, 1)
	if got := m7CountRows(t, app); got.Orders != 1 || got.OrderItems != 2 || got.OrderHistory != 1 || got.Payments != 1 || got.Refunds != 0 {
		t.Errorf("unexpected persisted row counts: %+v", got)
	}
	_ = w
}

// Helper DTOs for item/step assertions within this file.
type m7OrderItemWant struct {
	ProductID      *string
	ProductSlug    string
	Name           string
	ImageURL       string
	CategoryType   string
	IsVeg          *bool
	Size           *string
	Crust          *string
	BasePricePaise int64
	UnitPricePaise int64
	Quantity       int
	LineTotalPaise int64
	Toppings       []m7ToppingWant
}

type m7ToppingWant struct {
	ID         *string
	Slug       *string
	Name       string
	PricePaise int64
	IsVeg      *bool
}

func m7AssertOrderItem(t *testing.T, label string, got m7OrderItem, want m7OrderItemWant) {
	t.Helper()
	if _, err := uuid.Parse(got.ID); err != nil {
		t.Errorf("%s.id = %q, not UUID: %v", label, got.ID, err)
	}
	m6AssertStringPtr(t, label+".productId", got.ProductID, want.ProductID)
	m6AssertString(t, label+".productSlug", got.ProductSlug, want.ProductSlug)
	m6AssertString(t, label+".name", got.Name, want.Name)
	m6AssertString(t, label+".imageUrl", got.ImageURL, want.ImageURL)
	m6AssertString(t, label+".categoryType", got.CategoryType, want.CategoryType)
	m6AssertBoolPtr(t, label+".isVeg", got.IsVeg, want.IsVeg)
	m6AssertStringPtr(t, label+".size", got.Size, want.Size)
	m6AssertStringPtr(t, label+".crust", got.Crust, want.Crust)
	m6AssertInt64(t, label+".basePricePaise", got.BasePricePaise, want.BasePricePaise)
	m6AssertInt64(t, label+".unitPricePaise", got.UnitPricePaise, want.UnitPricePaise)
	m6AssertInt(t, label+".quantity", got.Quantity, want.Quantity)
	m6AssertInt64(t, label+".lineTotalPaise", got.LineTotalPaise, want.LineTotalPaise)
	if got.Toppings == nil {
		t.Errorf("%s.toppings is nil, want non-nil array", label)
	}
	if len(got.Toppings) != len(want.Toppings) {
		t.Fatalf("%s.toppings len = %d, want %d", label, len(got.Toppings), len(want.Toppings))
	}
	for i, w := range want.Toppings {
		g := got.Toppings[i]
		tl := label + ".toppings[" + itoa(i) + "]"
		m6AssertStringPtr(t, tl+".id", g.ID, w.ID)
		m6AssertStringPtr(t, tl+".slug", g.Slug, w.Slug)
		m6AssertString(t, tl+".name", g.Name, w.Name)
		m6AssertInt64(t, tl+".pricePaise", g.PricePaise, w.PricePaise)
		m6AssertBoolPtr(t, tl+".isVeg", g.IsVeg, w.IsVeg)
	}
}

type m7StepWant struct {
	Key         string
	Label       string
	State       string
	CompletedAt *string
}

func m7AssertSteps(t *testing.T, label string, got []m7TrackingStep, want []m7StepWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s len = %d, want %d (got=%+v)", label, len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		sl := label + "[" + itoa(i) + "]"
		m6AssertString(t, sl+".key", g.Key, w.Key)
		m6AssertString(t, sl+".label", g.Label, w.Label)
		m6AssertString(t, sl+".state", g.State, w.State)
		m6AssertStringPtr(t, sl+".completedAt", g.CompletedAt, w.CompletedAt)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var digits [20]byte
	pos := len(digits)
	for i > 0 {
		pos--
		digits[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		digits[pos] = '-'
	}
	return string(digits[pos:])
}

func orderNumberISTDay(t *testing.T, createdAt string) string {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		t.Fatalf("parse createdAt %q: %v", createdAt, err)
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation Asia/Kolkata: %v", err)
	}
	return parsed.In(loc).Format("20060102")
}

// --- Address resolution: saved vs inline, ownership, Delhi-only ------------

func TestM7CheckoutAddressResolution(t *testing.T) {
	app := m7NewApp(t)
	userAID, tokenA := m7NewUser(t, app, "m7-checkout-addr-a@example.com")
	userBID, tokenB := m7NewUser(t, app, "m7-checkout-addr-b@example.com")

	// A saved own address snapshots stored values as-is (no re-normalization).
	savedLine2 := "  Floor 2  "
	savedID := m7InsertAddress(t, app, userAID, m7AddressFixture{
		Label:         m6StringPtr("Home"),
		RecipientName: "Saved Recipient",
		Phone:         "9876500000",
		Line1:         "42 Saved Street",
		Line2:         &savedLine2,
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110002",
		Country:       "IN",
	})
	body := map[string]any{
		"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
		"addressId":     savedID.String(),
		"paymentMethod": "online",
	}
	order := m7CreateOrder(t, app, tokenA, body)
	m6AssertString(t, "saved address.recipientName", order.Address.RecipientName, "Saved Recipient")
	m6AssertString(t, "saved address.phone", order.Address.Phone, "9876500000")
	m6AssertString(t, "saved address.line1", order.Address.Line1, "42 Saved Street")
	m6AssertStringPtr(t, "saved address.line2", order.Address.Line2, m6StringPtr("  Floor 2  "))
	m6AssertString(t, "saved address.city", order.Address.City, "New Delhi")
	m6AssertString(t, "saved address.state", order.Address.State, "Delhi")
	m6AssertString(t, "saved address.postalCode", order.Address.PostalCode, "110002")
	m6AssertString(t, "saved address.country", order.Address.Country, "IN")

	// Lowercase "delhi"/New Delhi is accepted case-insensitively.
	lowerID := m7InsertAddress(t, app, userAID, m7AddressFixture{
		RecipientName: "Lowercase Delhi",
		Phone:         "+91 98765 00001",
		Line1:         "7 Lower Street",
		City:          "new delhi",
		State:         "delhi",
		PostalCode:    "110003",
		Country:       "IN",
	})
	lower := m7CreateOrder(t, app, tokenA, map[string]any{
		"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
		"addressId":     lowerID.String(),
		"paymentMethod": "online",
	})
	m6AssertString(t, "lowercase state snapshot", lower.Address.State, "delhi")
	if lower.ID == order.ID {
		t.Errorf("two checkouts produced the same order id %q", lower.ID)
	}

	// Foreign, deleted and malformed address references all return 404.
	foreignID := m7InsertAddress(t, app, m7NewUserIDOnly(t, app, "m7-foreign-owner@example.com"), m7DefaultAddressFixture())
	deletedAt := time.Now().UTC()
	deletedID := m7InsertAddress(t, app, userAID, m7AddressFixture{
		RecipientName: "Deleted",
		Phone:         "9876500002",
		Line1:         "9 Gone Street",
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110004",
		Country:       "IN",
		DeletedAt:     &deletedAt,
	})
	before := m7CountRows(t, app)
	notFoundCases := []struct {
		name      string
		addressID string
	}{
		{"foreign address", foreignID.String()},
		{"deleted address", deletedID.String()},
		{"malformed address id", "not-a-uuid"},
		{"blank address id", "   "},
		{"unknown address id", newUUID(t).String()},
	}
	for _, tc := range notFoundCases {
		t.Run(tc.name, func(t *testing.T) {
			w := m7CheckoutDo(t, app, tokenA, map[string]any{
				"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
				"addressId":     tc.addressID,
				"paymentMethod": "online",
			})
			m7ExpectError(t, tc.name, w, http.StatusNotFound, response.CodeNotFound, "address not found")
		})
	}
	m7AssertCountsEqual(t, "failed address lookups", m7CountRows(t, app), before)

	// Another user's valid saved address is usable by that owner (and not by A,
	// already covered above).
	ownBAddressID := m7InsertAddress(t, app, userBID, m7DefaultAddressFixture())
	ownB := m7CreateOrder(t, app, tokenB, map[string]any{
		"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
		"addressId":     ownBAddressID.String(),
		"paymentMethod": "online",
	})
	m6AssertString(t, "owner B order userId", ownB.UserID, userBID.String())

	// addressId + deliveryAddress is rejected before any work.
	w := m7CheckoutDo(t, app, tokenA, map[string]any{
		"items":           []map[string]any{m6SimpleItem("pepsi", 1)},
		"addressId":       savedID.String(),
		"deliveryAddress": m7InlineAddress(),
		"paymentMethod":   "online",
	})
	m7ExpectValidationError(t, "both addresses", w, "deliveryAddress|must not be provided when addressId is set")

	w = m7CheckoutDo(t, app, tokenA, map[string]any{
		"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
		"paymentMethod": "online",
	})
	m7ExpectValidationError(t, "neither address", w, "addressId|addressId or deliveryAddress is required")

	// Inline validation aggregates all field issues before serviceability.
	w = m7CheckoutDo(t, app, tokenA, map[string]any{
		"items":           []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress": map[string]any{},
		"paymentMethod":   "online",
	})
	m7ExpectValidationError(t, "empty inline address", w,
		"recipientName|is required",
		"phone|is required",
		"line1|is required",
		"city|is required",
		"state|is required",
		"postalCode|must be exactly 6 digits",
	)

	longName := strings.Repeat("é", 121)
	w = m7CheckoutDo(t, app, tokenA, map[string]any{
		"items": []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress": map[string]any{
			"recipientName": longName,
			"phone":         "12345",
			"line1":         "   ",
			"city":          "",
			"state":         "",
			"postalCode":    "abc",
			"country":       "   ",
			"latitude":      91,
			"longitude":     -181,
		},
		"paymentMethod": "online",
	})
	m7ExpectValidationError(t, "aggregated inline issues", w,
		"recipientName|must be at most 120 characters",
		"phone|phone number must be a valid 10-digit Indian mobile number",
		"line1|is required",
		"city|is required",
		"state|is required",
		"postalCode|must be exactly 6 digits",
		"country|is required",
		"latitude|must be between -90 and 90",
		"longitude|must be between -180 and 180",
	)

	// Field validation wins over serviceability even when the state is
	// non-Delhi; an invalid PIN is a 400 detail, not 422.
	w = m7CheckoutDo(t, app, tokenA, map[string]any{
		"items": []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress": map[string]any{
			"recipientName": "Haryana Customer",
			"phone":         "9876543210",
			"line1":         "1 Gurgaon Road",
			"city":          "Gurgaon",
			"state":         "Haryana",
			"postalCode":    "abc",
		},
		"paymentMethod": "online",
	})
	m7ExpectValidationError(t, "bad pin outranks serviceability", w, "postalCode|must be exactly 6 digits")

	// Serviceability: 422 with state and/or PIN details, no writes.
	svcCases := []struct {
		name       string
		state      string
		postalCode string
		details    []string
	}{
		{"non-Delhi state only", "Haryana", "110001", []string{"state|must be Delhi or New Delhi"}},
		{"non-110 pin only", "New Delhi", "220001", []string{"postalCode|must start with 110"}},
		{"both", "Punjab", "400001", []string{"state|must be Delhi or New Delhi", "postalCode|must start with 110"}},
	}
	for _, tc := range svcCases {
		t.Run("inline "+tc.name, func(t *testing.T) {
			addr := m7InlineAddress()
			addr["state"] = tc.state
			addr["postalCode"] = tc.postalCode
			before := m7CountRows(t, app)
			w := m7CheckoutDo(t, app, tokenA, map[string]any{
				"items":           []map[string]any{m6SimpleItem("pepsi", 1)},
				"deliveryAddress": addr,
				"paymentMethod":   "online",
			})
			m7ExpectError(t, tc.name, w, http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, "delivery is only available within Delhi")
			env := m3DecodeError(t, w)
			m6AssertDetails(t, tc.name, env.Error.Details, tc.details...)
			m7AssertCountsEqual(t, tc.name, m7CountRows(t, app), before)
		})
	}

	// Saved non-Delhi addresses are re-validated at checkout.
	savedBadID := m7InsertAddress(t, app, userAID, m7AddressFixture{
		RecipientName: "Saved Haryana",
		Phone:         "9876543210",
		Line1:         "Somewhere",
		City:          "Gurgaon",
		State:         "Haryana",
		PostalCode:    "122001",
		Country:       "IN",
	})
	before = m7CountRows(t, app)
	w = m7CheckoutDo(t, app, tokenA, map[string]any{
		"items":         []map[string]any{m6SimpleItem("pepsi", 1)},
		"addressId":     savedBadID.String(),
		"paymentMethod": "online",
	})
	m7ExpectError(t, "saved non-Delhi", w, http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, "delivery is only available within Delhi")
	m6AssertDetails(t, "saved non-Delhi", m3DecodeError(t, w).Error.Details,
		"state|must be Delhi or New Delhi",
		"postalCode|must start with 110",
	)
	m7AssertCountsEqual(t, "saved non-Delhi failed", m7CountRows(t, app), before)

	// Valid inline boundary: lat/lon at inclusive limits and explicit country
	// trimmed are accepted.
	m7AssertCountsEqual(t, "validation and serviceability failures", m7CountRows(t, app), before)
	boundaryAddr := m7InlineAddress()
	boundaryAddr["latitude"] = -90
	boundaryAddr["longitude"] = 180
	boundaryAddr["country"] = "  US  "
	boundaryAddr["line2"] = nil
	boundary := m7CreateOrder(t, app, tokenA, map[string]any{
		"items":           []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress": boundaryAddr,
		"paymentMethod":   "online",
	})
	m6AssertString(t, "boundary address country", boundary.Address.Country, "US")
	m6AssertStringPtr(t, "boundary address line2", boundary.Address.Line2, nil)
}

// m7NewUserIDOnly inserts a verified-less user row directly for address
// ownership fixtures where no HTTP token is needed.
func m7NewUserIDOnly(t *testing.T, app *m3App, email string) uuid.UUID {
	t.Helper()
	return insertTestUser(t, app.pool, email, "customer")
}

// --- Request validation and pricing details --------------------------------

func TestM7CheckoutRequestValidation(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-checkout-validation@example.com")

	invalidBodies := []struct {
		name string
		body any
	}{
		{"empty body", ""},
		{"malformed json", `{"items":`},
		{"top-level array", `[]`},
		{"unknown top-level field", `{"items":[{"productId":"pepsi","quantity":1}],"deliveryAddress":{"recipientName":"A","phone":"9876543210","line1":"L","city":"C","state":"Delhi","postalCode":"110001"},"paymentMethod":"online","foo":1}`},
		{"client-supplied item price", `{"items":[{"productId":"pepsi","quantity":1,"unitPricePaise":1}],"deliveryAddress":{"recipientName":"A","phone":"9876543210","line1":"L","city":"C","state":"Delhi","postalCode":"110001"},"paymentMethod":"online"}`},
		{"trailing value", `{"items":[],"paymentMethod":"online"} {"x":1}`},
		{"wrong field type", `{"items":"pepsi","paymentMethod":"online"}`},
	}
	for _, tc := range invalidBodies {
		t.Run("invalid body/"+tc.name, func(t *testing.T) {
			w := m7CheckoutDo(t, app, token, tc.body)
			m7ExpectInvalidBody(t, tc.name, w)
		})
	}

	before := m7CountRows(t, app)

	// Validation aggregates across request-level fields in fixed order.
	w := m7CheckoutDo(t, app, token, map[string]any{})
	m7ExpectValidationError(t, "empty body fields", w,
		"paymentMethod|is required",
		"items|must contain between 1 and 50 items",
		"addressId|addressId or deliveryAddress is required",
	)

	w = m7CheckoutDo(t, app, token, map[string]any{
		"items":               []map[string]any{},
		"addressId":           "x",
		"deliveryAddress":     m7InlineAddress(),
		"paymentMethod":       "cod",
		"specialInstructions": strings.Repeat("é", 501),
	})
	m7ExpectValidationError(t, "aggregated request issues", w,
		"paymentMethod|must be online",
		"specialInstructions|must be at most 500 characters",
		"items|must contain between 1 and 50 items",
		"deliveryAddress|must not be provided when addressId is set",
	)

	w = m7CheckoutDo(t, app, token, map[string]any{
		"items":               []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress":     m7InlineAddress(),
		"paymentMethod":       "   ",
		"specialInstructions": strings.Repeat("é", 501),
	})
	m7ExpectValidationError(t, "blank payment method", w,
		"paymentMethod|is required",
		"specialInstructions|must be at most 500 characters",
	)

	// Exactly 501 and 505 runes are rejected; 500 runes pass.
	w = m7CheckoutDo(t, app, token, map[string]any{
		"items":               []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress":     m7InlineAddress(),
		"paymentMethod":       "online",
		"specialInstructions": strings.Repeat("a", 501),
	})
	m7ExpectValidationError(t, "501 ascii instructions", w, "specialInstructions|must be at most 500 characters")

	// 51 lines exceeds the request cap; 50 is accepted later.
	tooMany := make([]map[string]any, 51)
	for i := range tooMany {
		tooMany[i] = m6SimpleItem("pepsi", 1)
	}
	w = m7CheckoutDo(t, app, token, map[string]any{
		"items":           tooMany,
		"deliveryAddress": m7InlineAddress(),
		"paymentMethod":   "online",
	})
	m7ExpectValidationError(t, "51 items", w, "items|must contain between 1 and 50 items")

	// Pricing line validation details are rooted at items[i] and aggregate
	// across lines.
	lineCases := []struct {
		name  string
		items []map[string]any
		want  []string
	}{
		{
			"unknown product and bad quantity",
			[]map[string]any{{"productId": "does-not-exist", "quantity": 0}},
			[]string{"items[0].productId|must be an existing product", "items[0].quantity|must be between 1 and 20"},
		},
		{
			"non-pizza with pizza options",
			[]map[string]any{{"productId": "pepsi", "size": "small", "crust": "thin", "toppingIds": []string{"cheese"}, "quantity": 1}},
			[]string{
				"items[0].size|must be omitted for non-pizza items",
				"items[0].crust|must be omitted for non-pizza items",
				"items[0].toppingIds|toppings are only allowed on pizzas",
			},
		},
		{
			"pizza missing options",
			[]map[string]any{{"productId": "margherita", "quantity": 1}},
			[]string{"items[0].size|is required for pizzas", "items[0].crust|is required for pizzas"},
		},
		{
			"pizza invalid option and topping refs",
			[]map[string]any{{"productId": "margherita", "size": "huge", "crust": "stale", "toppingIds": []string{"unicorn"}, "quantity": 1}},
			[]string{
				"items[0].size|must be an existing size",
				"items[0].crust|must be an existing crust",
				"items[0].toppingIds[0]|must be an existing topping",
			},
		},
		{
			"quantity above max across lines",
			[]map[string]any{{"productId": "pepsi", "quantity": 21}, {"productId": "margherita", "size": "small", "crust": "thin", "quantity": 21}},
			[]string{"items[0].quantity|must be between 1 and 20", "items[1].quantity|must be between 1 and 20"},
		},
	}
	for _, tc := range lineCases {
		t.Run("pricing validation/"+tc.name, func(t *testing.T) {
			w := m7CheckoutDo(t, app, token, map[string]any{
				"items":           tc.items,
				"deliveryAddress": m7InlineAddress(),
				"paymentMethod":   "online",
			})
			m7ExpectValidationError(t, tc.name, w, tc.want...)
		})
	}
	m7AssertCountsEqual(t, "all validation failures", m7CountRows(t, app), before)

	// Accept boundary values: whitespace paymentMethod " online ", blank
	// instructions (stored null), 500-rune instructions, and 50 lines.
	body500 := map[string]any{
		"items":               []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress":     m7InlineAddress(),
		"paymentMethod":       " online ",
		"specialInstructions": strings.Repeat("é", 500),
	}
	order500 := m7CreateOrder(t, app, token, body500)
	m6AssertString(t, "order500.paymentMethod", order500.PaymentMethod, "online")
	m6AssertStringPtr(t, "order500.specialInstructions", order500.SpecialInstructions, m6StringPtr(strings.Repeat("é", 500)))

	blank := m7CreateOrder(t, app, token, map[string]any{
		"items":               []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress":     m7InlineAddress(),
		"paymentMethod":       "online",
		"specialInstructions": "   ",
	})
	m6AssertStringPtr(t, "blank instructions", blank.SpecialInstructions, nil)
	row := m7OrderByID(t, app, uuid.MustParse(blank.ID))
	if row.SpecialInstructions.Valid {
		t.Errorf("blank special instructions stored as %q, want NULL", row.SpecialInstructions.String)
	}

	order50 := m7CreateOrder(t, app, token, map[string]any{
		"items":           tooMany[:50],
		"deliveryAddress": m7InlineAddress(),
		"paymentMethod":   "online",
	})
	if len(order50.Items) != 50 {
		t.Errorf("50-line order items = %d, want 50", len(order50.Items))
	}
}

// --- Checkout guards and rollback ------------------------------------------

func TestM7CheckoutGuards(t *testing.T) {
	t.Run("not accepting orders", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-not-accepting@example.com")
		m7Exec(t, app, `UPDATE restaurants SET is_accepting_orders = false`)
		before := m7CountRows(t, app)
		w := m7CheckoutDo(t, app, token, m7BaseCheckoutBody())
		m7ExpectError(t, "not accepting", w, http.StatusServiceUnavailable, response.CodeServiceUnavailable, "The restaurant is not accepting orders right now.")
		m7AssertCountsEqual(t, "not accepting", m7CountRows(t, app), before)
	})

	t.Run("schedule enforcement closed", func(t *testing.T) {
		app := newM6AppWithConfig(t, func(c *config.Config) { c.ScheduleEnforcement = true })
		userID := insertTestUser(t, app.pool, "m7-guard-closed@example.com", "customer")
		closedAt := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC) // Monday 08:30 IST
		svc := m7DirectOrdersService(t, app, orders.WithClock(func() time.Time { return closedAt }))
		before := m7CountRows(t, app)
		_, err := svc.Checkout(context.Background(), userID, m7DirectCheckoutRequest(), nil)
		_ = m7ExpectServiceHTTPError(t, "closed schedule", err, http.StatusServiceUnavailable, response.CodeServiceUnavailable, "The restaurant is currently closed.")
		m7AssertCountsEqual(t, "closed schedule", m7CountRows(t, app), before)
	})

	t.Run("schedule enforcement open", func(t *testing.T) {
		app := newM6AppWithConfig(t, func(c *config.Config) { c.ScheduleEnforcement = true })
		userID := insertTestUser(t, app.pool, "m7-guard-open@example.com", "customer")
		openAt := time.Date(2026, 11, 30, 6, 0, 0, 0, time.UTC) // Monday 11:30 IST
		svc := m7DirectOrdersService(t, app, orders.WithClock(func() time.Time { return openAt }))
		res, err := svc.Checkout(context.Background(), userID, m7DirectCheckoutRequest(), nil)
		if err != nil {
			t.Fatalf("open schedule checkout: %v", err)
		}
		m6AssertString(t, "open schedule orderNumber", res.Order.OrderNumber, "PZ20261130-001")
		m6AssertString(t, "open schedule status", res.Order.Status, "pending_payment")
	})

	t.Run("unavailable product beats min order", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-unavailable-product@example.com")
		m7Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepsi'`)
		m7Exec(t, app, `UPDATE restaurants SET min_order_paise = 99999`)
		before := m7CountRows(t, app)
		w := m7CheckoutDo(t, app, token, m7BaseCheckoutBody())
		m7ExpectError(t, "unavailable product", w, http.StatusConflict, response.CodeProductUnavailable, "This product is currently unavailable.")
		m6AssertDetails(t, "unavailable product", m3DecodeError(t, w).Error.Details, "items[0]|This product is currently unavailable.")
		m7AssertCountsEqual(t, "unavailable product", m7CountRows(t, app), before)
	})

	t.Run("soft-deleted product", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-deleted-product@example.com")
		m7Exec(t, app, `UPDATE products SET deleted_at = now() WHERE slug = 'pepsi'`)
		before := m7CountRows(t, app)
		w := m7CheckoutDo(t, app, token, m7BaseCheckoutBody())
		m7ExpectError(t, "soft-deleted product", w, http.StatusConflict, response.CodeProductUnavailable, "This product is currently unavailable.")
		m6AssertDetails(t, "soft-deleted product", m3DecodeError(t, w).Error.Details, "items[0]|This product is currently unavailable.")
		m7AssertCountsEqual(t, "soft-deleted product", m7CountRows(t, app), before)
	})

	t.Run("unavailable topping", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-unavailable-topping@example.com")
		m7Exec(t, app, `UPDATE toppings SET is_available = false WHERE slug = 'cheese'`)
		before := m7CountRows(t, app)
		body := map[string]any{
			"items":           []map[string]any{m6PizzaItem("margherita", "medium", "thin", []string{"cheese"}, 1)},
			"deliveryAddress": m7InlineAddress(),
			"paymentMethod":   "online",
		}
		w := m7CheckoutDo(t, app, token, body)
		m7ExpectError(t, "unavailable topping", w, http.StatusConflict, response.CodeProductUnavailable, "One or more selected toppings are currently unavailable.")
		m6AssertDetails(t, "unavailable topping", m3DecodeError(t, w).Error.Details, "items[0]|One or more selected toppings are currently unavailable.")
		m7AssertCountsEqual(t, "unavailable topping", m7CountRows(t, app), before)
	})

	t.Run("unavailable option", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-unavailable-option@example.com")
		m7Exec(t, app, `UPDATE sizes SET is_active = false WHERE slug = 'medium'`)
		before := m7CountRows(t, app)
		body := map[string]any{
			"items":           []map[string]any{m6PizzaItem("margherita", "medium", "thin", nil, 1)},
			"deliveryAddress": m7InlineAddress(),
			"paymentMethod":   "online",
		}
		w := m7CheckoutDo(t, app, token, body)
		m7ExpectError(t, "unavailable option", w, http.StatusConflict, response.CodeProductUnavailable, "One or more selected options are currently unavailable.")
		m6AssertDetails(t, "unavailable option", m3DecodeError(t, w).Error.Details, "items[0]|One or more selected options are currently unavailable.")
		m7AssertCountsEqual(t, "unavailable option", m7CountRows(t, app), before)
	})

	t.Run("multiple unavailable lines report each", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-multi-unavailable@example.com")
		m7Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepsi'`)
		m7Exec(t, app, `UPDATE crusts SET is_active = false WHERE slug = 'thick'`)
		before := m7CountRows(t, app)
		body := map[string]any{
			"items": []map[string]any{
				m6SimpleItem("pepsi", 1),
				m6PizzaItem("margherita", "medium", "thick", nil, 1),
			},
			"deliveryAddress": m7InlineAddress(),
			"paymentMethod":   "online",
		}
		w := m7CheckoutDo(t, app, token, body)
		m7ExpectError(t, "multi unavailable", w, http.StatusConflict, response.CodeProductUnavailable, "This product is currently unavailable.")
		m6AssertDetails(t, "multi unavailable", m3DecodeError(t, w).Error.Details,
			"items[0]|This product is currently unavailable.",
			"items[1]|One or more selected options are currently unavailable.",
		)
		m7AssertCountsEqual(t, "multi unavailable", m7CountRows(t, app), before)
	})

	t.Run("min order boundary", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-min-order@example.com")
		m7Exec(t, app, `UPDATE restaurants SET min_order_paise = 6000`)
		order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		m6AssertInt64(t, "min boundary subtotal", order.SubtotalPaise, 6000)
		m6AssertInt64(t, "min boundary total", order.TotalPaise, 10900)

		m7Exec(t, app, `UPDATE restaurants SET min_order_paise = 6001`)
		before := m7CountRows(t, app)
		w := m7CheckoutDo(t, app, token, m7BaseCheckoutBody())
		m7ExpectError(t, "below min order", w, http.StatusUnprocessableEntity, response.CodeMinOrderNotMet, "minimum order value not met")
		if env := m3DecodeError(t, w); len(env.Error.Details) != 0 {
			t.Errorf("min order details = %v, want none", m6DetailStrings(env.Error.Details))
		}
		m7AssertCountsEqual(t, "min order failed", m7CountRows(t, app), before)
	})

	t.Run("server price mutation is authoritative", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-guard-price@example.com")
		m7Exec(t, app, `UPDATE products SET base_price_paise = 7000 WHERE slug = 'pepsi'`)
		order := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{m6SimpleItem("pepsi", 2)}, m7InlineAddress()))
		m6AssertInt64(t, "mutated subtotal", order.SubtotalPaise, 14000)
		m6AssertInt64(t, "mutated fee", order.DeliveryFeePaise, 4900)
		m6AssertInt64(t, "mutated total", order.TotalPaise, 18900)
		if len(order.Items) != 1 {
			t.Fatalf("items = %d, want 1", len(order.Items))
		}
		m6AssertInt64(t, "mutated item.basePricePaise", order.Items[0].BasePricePaise, 7000)
		m6AssertInt64(t, "mutated item.unitPricePaise", order.Items[0].UnitPricePaise, 7000)
		m6AssertInt64(t, "mutated item.lineTotalPaise", order.Items[0].LineTotalPaise, 14000)
		row := m7OrderByID(t, app, uuid.MustParse(order.ID))
		m6AssertInt64(t, "mutated db total", row.TotalPaise, 18900)
	})
}

// --- Order numbering and concurrency ---------------------------------------

func TestM7OrderNumbering(t *testing.T) {
	t.Run("OrderNumberFor uses location date", func(t *testing.T) {
		loc, err := time.LoadLocation("Asia/Kolkata")
		if err != nil {
			t.Fatalf("LoadLocation: %v", err)
		}
		beforeMidnight := time.Date(2026, 11, 30, 18, 29, 0, 0, time.UTC) // 23:59 IST
		afterMidnight := time.Date(2026, 11, 30, 18, 31, 0, 0, time.UTC)  // 00:01 IST Dec 1
		m6AssertString(t, "before IST midnight", orders.OrderNumberFor(beforeMidnight, loc, 1), "PZ20261130-001")
		m6AssertString(t, "after IST midnight", orders.OrderNumberFor(afterMidnight, loc, 1), "PZ20261201-001")
		m6AssertString(t, "nil loc falls back to UTC", orders.OrderNumberFor(afterMidnight, nil, 12), "PZ20261130-012")
	})

	t.Run("service clock drives date and sequence", func(t *testing.T) {
		app := m7NewApp(t)
		userID := insertTestUser(t, app.pool, "m7-numbering-clock@example.com", "customer")
		now := time.Date(2026, 11, 30, 18, 29, 0, 0, time.UTC) // 23:59 IST
		svc := m7DirectOrdersService(t, app, orders.WithClock(func() time.Time { return now }))
		ctx := context.Background()

		first, err := svc.Checkout(ctx, userID, m7DirectCheckoutRequest(), nil)
		if err != nil {
			t.Fatalf("checkout 1: %v", err)
		}
		m6AssertString(t, "first number", first.Order.OrderNumber, "PZ20261130-001")

		second, err := svc.Checkout(ctx, userID, m7DirectCheckoutRequest(), nil)
		if err != nil {
			t.Fatalf("checkout 2: %v", err)
		}
		m6AssertString(t, "second number same IST day", second.Order.OrderNumber, "PZ20261130-002")

		now = time.Date(2026, 11, 30, 18, 31, 0, 0, time.UTC) // 00:01 IST Dec 1
		third, err := svc.Checkout(ctx, userID, m7DirectCheckoutRequest(), nil)
		if err != nil {
			t.Fatalf("checkout 3: %v", err)
		}
		m6AssertString(t, "third number resets on IST day", third.Order.OrderNumber, "PZ20261201-001")

		m6AssertInt64(t, "counter 2026-11-30", queryInt(t, app.pool, `SELECT last_value FROM order_number_counters WHERE day = '2026-11-30'::date`), 2)
		m6AssertInt64(t, "counter 2026-12-01", queryInt(t, app.pool, `SELECT last_value FROM order_number_counters WHERE day = '2026-12-01'::date`), 1)
	})

	t.Run("concurrent checkouts produce gapless unique numbers", func(t *testing.T) {
		app := m7NewApp(t)
		const workers = 8
		users := make([]uuid.UUID, workers)
		for i := range users {
			users[i] = insertTestUser(t, app.pool, "m7-numbering-"+itoa(i)+"@example.com", "customer")
		}
		fixed := time.Date(2026, 12, 2, 4, 30, 0, 0, time.UTC) // 10:00 IST Dec 2
		svc := m7DirectOrdersService(t, app, orders.WithClock(func() time.Time { return fixed }))

		var wg sync.WaitGroup
		numbers := make(chan string, workers)
		errs := make(chan error, workers)
		start := make(chan struct{})
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(userID uuid.UUID) {
				defer wg.Done()
				<-start
				res, err := svc.Checkout(context.Background(), userID, m7DirectCheckoutRequest(), nil)
				if err != nil {
					errs <- err
					return
				}
				numbers <- res.Order.OrderNumber
			}(users[i])
		}
		close(start)
		wg.Wait()
		close(numbers)
		close(errs)
		for err := range errs {
			t.Errorf("concurrent checkout error: %v", err)
		}
		got := make([]string, 0, workers)
		for number := range numbers {
			got = append(got, number)
		}
		if len(got) != workers {
			t.Fatalf("successful concurrent orders = %d, want %d", len(got), workers)
		}
		sort.Strings(got)
		want := make([]string, workers)
		for i := range want {
			want[i] = "PZ20261202-" + pad3(i+1)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("sorted order numbers = %v, want %v", got, want)
				break
			}
		}
		counts := m7CountRows(t, app)
		if counts.Orders != workers || counts.OrderItems != workers || counts.OrderHistory != workers || counts.Payments != workers {
			t.Errorf("concurrent rows = %+v, want %d orders/items/history/payments", counts, workers)
		}
		m6AssertInt64(t, "counter 2026-12-02", queryInt(t, app.pool, `SELECT last_value FROM order_number_counters WHERE day = '2026-12-02'::date`), workers)
	})
}

func pad3(n int) string {
	return string([]byte{byte('0' + (n/100)%10), byte('0' + (n/10)%10), byte('0' + n%10)})
}

// --- Idempotency ------------------------------------------------------------

func TestM7CheckoutIdempotency(t *testing.T) {
	t.Run("replay returns same order and skips guards", func(t *testing.T) {
		app := m7NewApp(t)
		userID, token := m7NewUser(t, app, "m7-idem-replay@example.com")
		body := m7BaseCheckoutBody()
		header := withHeader("Idempotency-Key", "  idem-key-1  ")

		first, _, _ := m7CheckoutOK(t, app, token, body, header)
		row := m7OrderByID(t, app, uuid.MustParse(first.Order.ID))
		if !row.IdempotencyKey.Valid || row.IdempotencyKey.String != "idem-key-1" {
			t.Fatalf("stored idempotency_key = %+v, want idem-key-1", row.IdempotencyKey)
		}
		if row.UserID != userID {
			t.Errorf("order.user_id = %s, want %s", row.UserID, userID)
		}

		// Make every post-lookup guard fail; replay must still return the
		// original order/payment with no new rows.
		m7Exec(t, app, `UPDATE restaurants SET is_accepting_orders = false, min_order_paise = 999999`)
		m7Exec(t, app, `UPDATE products SET is_available = false WHERE slug = 'pepsi'`)
		before := m7CountRows(t, app)

		second, _, _ := m7CheckoutOK(t, app, token, body, header)
		m6AssertString(t, "replay order.id", second.Order.ID, first.Order.ID)
		m6AssertString(t, "replay order.orderNumber", second.Order.OrderNumber, first.Order.OrderNumber)
		m6AssertString(t, "replay order.createdAt", second.Order.CreatedAt, first.Order.CreatedAt)
		m6AssertString(t, "replay payment.id", second.Payment.ID, first.Payment.ID)
		m6AssertString(t, "replay payment.orderId", second.Payment.OrderID, first.Order.ID)
		m7AssertCountsEqual(t, "replay", m7CountRows(t, app), before)
	})

	t.Run("distinct keys, missing key and blank key create orders", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-idem-distinct@example.com")
		body := m7BaseCheckoutBody()

		o1 := m7CreateOrder(t, app, token, body)
		o2 := m7CreateOrder(t, app, token, body)
		o3 := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", "   "))
		o4 := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", "key-a"))
		o5 := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", "key-b"))

		seen := map[string]bool{}
		for _, o := range []m7Order{o1, o2, o3, o4, o5} {
			if seen[o.ID] {
				t.Errorf("duplicate order id %q across distinct/no-key checkouts", o.ID)
			}
			seen[o.ID] = true
		}
		if got := m7CountRows(t, app).Orders; got != 5 {
			t.Errorf("orders = %d, want 5", got)
		}
		if row := m7OrderByID(t, app, uuid.MustParse(o3.ID)); row.IdempotencyKey.Valid {
			t.Errorf("blank key stored as %q, want NULL", row.IdempotencyKey.String)
		}
		if row := m7OrderByID(t, app, uuid.MustParse(o4.ID)); !row.IdempotencyKey.Valid || row.IdempotencyKey.String != "key-a" {
			t.Errorf("key-a stored = %+v, want key-a", row.IdempotencyKey)
		}
		if row := m7OrderByID(t, app, uuid.MustParse(o5.ID)); !row.IdempotencyKey.Valid || row.IdempotencyKey.String != "key-b" {
			t.Errorf("key-b stored = %+v, want key-b", row.IdempotencyKey)
		}

		// Replaying key-a returns o4 and writes nothing.
		before := m7CountRows(t, app)
		replay := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", "key-a"))
		m6AssertString(t, "key-a replay id", replay.ID, o4.ID)
		m7AssertCountsEqual(t, "key-a replay", m7CountRows(t, app), before)
	})

	t.Run("keys are scoped per user", func(t *testing.T) {
		app := m7NewApp(t)
		userAID, tokenA := m7NewUser(t, app, "m7-idem-user-a@example.com")
		userBID, tokenB := m7NewUser(t, app, "m7-idem-user-b@example.com")
		body := m7BaseCheckoutBody()
		header := withHeader("Idempotency-Key", "shared-key")

		a, _, _ := m7CheckoutOK(t, app, tokenA, body, header)
		b, _, _ := m7CheckoutOK(t, app, tokenB, body, header)
		if a.Order.ID == b.Order.ID {
			t.Fatalf("users A and B replayed the same order %q for one key", a.Order.ID)
		}
		m6AssertString(t, "A order userId", a.Order.UserID, userAID.String())
		m6AssertString(t, "B order userId", b.Order.UserID, userBID.String())

		aReplay := m7CreateOrder(t, app, tokenA, body, header)
		bReplay := m7CreateOrder(t, app, tokenB, body, header)
		m6AssertString(t, "A replay", aReplay.ID, a.Order.ID)
		m6AssertString(t, "B replay", bReplay.ID, b.Order.ID)
		if got := m7CountRows(t, app).Orders; got != 2 {
			t.Errorf("orders = %d, want 2", got)
		}
	})

	t.Run("255 rune limit", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-idem-limit@example.com")
		body := m7BaseCheckoutBody()

		before := m7CountRows(t, app)
		tooLong := strings.Repeat("a", 256)
		w := m7CheckoutDo(t, app, token, body, withHeader("Idempotency-Key", tooLong))
		m7ExpectError(t, "256-rune key", w, http.StatusBadRequest, response.CodeValidationError, "validation failed")
		m6AssertDetails(t, "256-rune key", m3DecodeError(t, w).Error.Details, "Idempotency-Key|must be at most 255 characters")
		m7AssertCountsEqual(t, "overlong key", m7CountRows(t, app), before)

		atLimit := strings.Repeat("a", 255)
		order := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", atLimit))
		row := m7OrderByID(t, app, uuid.MustParse(order.ID))
		if !row.IdempotencyKey.Valid || row.IdempotencyKey.String != atLimit {
			t.Errorf("255-rune key stored len=%d valid=%v, want exact stored key", len(row.IdempotencyKey.String), row.IdempotencyKey.Valid)
		}
		replay := m7CreateOrder(t, app, token, body, withHeader("Idempotency-Key", atLimit))
		m6AssertString(t, "255 replay", replay.ID, order.ID)
	})

	t.Run("23h replays and expired key is cleared and reused", func(t *testing.T) {
		app := m7NewApp(t)
		_, token := m7NewUser(t, app, "m7-idem-expiry@example.com")
		body := m7BaseCheckoutBody()
		header := withHeader("Idempotency-Key", "expiring-key")

		original := m7CreateOrder(t, app, token, body, header)
		originalID := uuid.MustParse(original.ID)

		// 23 hours old: still within the 24h replay window.
		m7Exec(t, app, `UPDATE orders SET created_at = now() - interval '23 hours' WHERE id = $1`, originalID)
		before := m7CountRows(t, app)
		within := m7CreateOrder(t, app, token, body, header)
		m6AssertString(t, "23h replay id", within.ID, original.ID)
		m7AssertCountsEqual(t, "23h replay", m7CountRows(t, app), before)
		if row := m7OrderByID(t, app, originalID); !row.IdempotencyKey.Valid || row.IdempotencyKey.String != "expiring-key" {
			t.Errorf("23h replay altered stored key: %+v", row.IdempotencyKey)
		}

		// Older than 24 hours: the old key is cleared and a new order is
		// created with the same key.
		m7Exec(t, app, `UPDATE orders SET created_at = now() - interval '24 hours 1 minute' WHERE id = $1`, originalID)
		fresh := m7CreateOrder(t, app, token, body, header)
		if fresh.ID == original.ID {
			t.Fatalf("expired key still replayed the original order")
		}
		if got := m7CountRows(t, app).Orders; got != 2 {
			t.Errorf("orders after expiry = %d, want 2", got)
		}
		oldRow := m7OrderByID(t, app, originalID)
		if oldRow.IdempotencyKey.Valid {
			t.Errorf("expired old order key = %q, want NULL", oldRow.IdempotencyKey.String)
		}
		newRow := m7OrderByID(t, app, uuid.MustParse(fresh.ID))
		if !newRow.IdempotencyKey.Valid || newRow.IdempotencyKey.String != "expiring-key" {
			t.Errorf("new order key = %+v, want expiring-key", newRow.IdempotencyKey)
		}
		if newRow.OrderNumber == oldRow.OrderNumber {
			t.Errorf("new order reused order number %q", newRow.OrderNumber)
		}
	})
}

// ensure httptest.ResponseRecorder stays referenced if this file is trimmed.
var _ *httptest.ResponseRecorder
