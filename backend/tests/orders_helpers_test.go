package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/address"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- DTOs mirroring the M7 OpenAPI order schemas ----------------------------

type m7Topping struct {
	ID         *string `json:"id"`
	Slug       *string `json:"slug"`
	Name       string  `json:"name"`
	PricePaise int64   `json:"pricePaise"`
	IsVeg      *bool   `json:"isVeg"`
}

type m7OrderItem struct {
	ID             string      `json:"id"`
	ProductID      *string     `json:"productId"`
	ProductSlug    string      `json:"productSlug"`
	Name           string      `json:"name"`
	ImageURL       string      `json:"imageUrl"`
	CategoryType   string      `json:"categoryType"`
	IsVeg          *bool       `json:"isVeg"`
	Size           *string     `json:"size"`
	Crust          *string     `json:"crust"`
	Toppings       []m7Topping `json:"toppings"`
	BasePricePaise int64       `json:"basePricePaise"`
	UnitPricePaise int64       `json:"unitPricePaise"`
	Quantity       int         `json:"quantity"`
	LineTotalPaise int64       `json:"lineTotalPaise"`
}

type m7AddressSnapshot struct {
	RecipientName string  `json:"recipientName"`
	Phone         string  `json:"phone"`
	Line1         string  `json:"line1"`
	Line2         *string `json:"line2"`
	City          string  `json:"city"`
	State         string  `json:"state"`
	PostalCode    string  `json:"postalCode"`
	Country       string  `json:"country"`
}

type m7HistoryEntry struct {
	ID              string  `json:"id"`
	FromStatus      *string `json:"fromStatus"`
	ToStatus        string  `json:"toStatus"`
	Note            *string `json:"note"`
	ChangedByUserID *string `json:"changedByUserId"`
	CreatedAt       string  `json:"createdAt"`
}

type m7TrackingStep struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	State       string  `json:"state"`
	CompletedAt *string `json:"completedAt"`
}

type m7Order struct {
	ID                  string            `json:"id"`
	OrderNumber         string            `json:"orderNumber"`
	UserID              string            `json:"userId"`
	Status              string            `json:"status"`
	PaymentStatus       string            `json:"paymentStatus"`
	PaymentMethod       string            `json:"paymentMethod"`
	Items               []m7OrderItem     `json:"items"`
	Address             m7AddressSnapshot `json:"address"`
	SubtotalPaise       int64             `json:"subtotalPaise"`
	DeliveryFeePaise    int64             `json:"deliveryFeePaise"`
	DiscountPaise       int64             `json:"discountPaise"`
	TaxPaise            int64             `json:"taxPaise"`
	TotalPaise          int64             `json:"totalPaise"`
	Currency            string            `json:"currency"`
	SpecialInstructions *string           `json:"specialInstructions"`
	PlacedAt            *string           `json:"placedAt"`
	ConfirmedAt         *string           `json:"confirmedAt"`
	EstimatedDeliveryAt *string           `json:"estimatedDeliveryAt"`
	DeliveredAt         *string           `json:"deliveredAt"`
	CancelledAt         *string           `json:"cancelledAt"`
	CancellationReason  *string           `json:"cancellationReason"`
	StatusHistory       []m7HistoryEntry  `json:"statusHistory"`
	TrackingSteps       []m7TrackingStep  `json:"trackingSteps"`
	CreatedAt           string            `json:"createdAt"`
	UpdatedAt           string            `json:"updatedAt"`
}

type m7Payment struct {
	ID                string  `json:"id"`
	OrderID           string  `json:"orderId"`
	Provider          string  `json:"provider"`
	ProviderOrderID   *string `json:"providerOrderId"`
	ProviderPaymentID *string `json:"providerPaymentId"`
	AmountPaise       int64   `json:"amountPaise"`
	Currency          string  `json:"currency"`
	Status            string  `json:"status"`
	Method            *string `json:"method"`
	FailureReason     *string `json:"failureReason"`
	CreatedAt         string  `json:"createdAt"`
}

type m7CheckoutData struct {
	Order   m7Order   `json:"order"`
	Payment m7Payment `json:"payment"`
}

type m7OrderSummary struct {
	ID              string   `json:"id"`
	OrderNumber     string   `json:"orderNumber"`
	Status          string   `json:"status"`
	PaymentStatus   string   `json:"paymentStatus"`
	PlacedAt        *string  `json:"placedAt"`
	DeliveredAt     *string  `json:"deliveredAt"`
	ItemsPreview    []string `json:"itemsPreview"`
	ExtraCount      int      `json:"extraCount"`
	ItemCount       int      `json:"itemCount"`
	TotalPaise      int64    `json:"totalPaise"`
	Currency        string   `json:"currency"`
	PrimaryImageURL *string  `json:"primaryImageUrl"`
	CreatedAt       string   `json:"createdAt"`
}

type m7PageMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

type m7Tracking struct {
	OrderNumber         string           `json:"orderNumber"`
	Status              string           `json:"status"`
	StatusLabel         string           `json:"statusLabel"`
	EstimatedDeliveryAt *string          `json:"estimatedDeliveryAt"`
	Steps               []m7TrackingStep `json:"steps"`
	History             []m7HistoryEntry `json:"history"`
}

// --- Golden key sets --------------------------------------------------------

var (
	m7OrderKeys = []string{
		"id", "orderNumber", "userId", "status", "paymentStatus", "paymentMethod",
		"items", "address", "subtotalPaise", "deliveryFeePaise", "discountPaise",
		"taxPaise", "totalPaise", "currency", "specialInstructions", "placedAt",
		"confirmedAt", "estimatedDeliveryAt", "deliveredAt", "cancelledAt",
		"cancellationReason", "statusHistory", "trackingSteps", "createdAt", "updatedAt",
	}
	m7OrderItemKeys = []string{
		"id", "productId", "productSlug", "name", "imageUrl", "categoryType",
		"isVeg", "size", "crust", "toppings", "basePricePaise", "unitPricePaise",
		"quantity", "lineTotalPaise",
	}
	m7AddressKeys      = []string{"recipientName", "phone", "line1", "line2", "city", "state", "postalCode", "country"}
	m7HistoryKeys      = []string{"id", "fromStatus", "toStatus", "note", "changedByUserId", "createdAt"}
	m7TrackingStepKeys = []string{"key", "label", "state", "completedAt"}
	m7TrackingKeys     = []string{"orderNumber", "status", "statusLabel", "estimatedDeliveryAt", "steps", "history"}
	m7PaymentKeys      = []string{
		"id", "orderId", "provider", "providerOrderId", "providerPaymentId",
		"amountPaise", "currency", "status", "method", "failureReason", "createdAt",
	}
	m7CheckoutKeys = []string{"order", "payment"}
	m7SummaryKeys  = []string{
		"id", "orderNumber", "status", "paymentStatus", "placedAt", "deliveredAt",
		"itemsPreview", "extraCount", "itemCount", "totalPaise", "currency",
		"primaryImageUrl", "createdAt",
	}
	m7PageMetaKeys = []string{"page", "limit", "total", "totalPages"}
	m7ToppingKeys  = []string{"id", "slug", "name", "pricePaise", "isVeg"}
)

const (
	m7OrdersPath = "/api/v1/orders"
	m7Password   = "Pizza1234"
)

// --- App / user / admin helpers ---------------------------------------------

func m7NewApp(t *testing.T) *m3App {
	t.Helper()
	// Full seeded catalog, migrated database and flushed Redis.
	app := newM6AppWithConfig(t, nil)
	return app
}

func m7NewUser(t *testing.T, app *m3App, email string) (uuid.UUID, string) {
	t.Helper()
	m3FlushRateLimits(t, app)
	auth := registerAndVerify(t, app, email, m7Password)
	if auth.AccessToken == "" {
		t.Fatalf("user %s has empty access token", email)
	}
	return m3UserID(t, app.pool, email), auth.AccessToken
}

func m7AdminToken(t *testing.T, app *m3App) string {
	t.Helper()
	m3FlushRateLimits(t, app)
	w := m3Login(t, app, app.cfg.AdminEmail, app.cfg.AdminPassword)
	if w.Code != http.StatusOK {
		t.Fatalf("admin login: status=%d body=%q", w.Code, w.Body.String())
	}
	var data m3AuthData
	m3DecodeData(t, w, &data)
	if data.AccessToken == "" {
		t.Fatalf("admin login returned empty access token")
	}
	return data.AccessToken
}

// --- Request builders -------------------------------------------------------

func m7InlineAddress() map[string]any {
	return map[string]any{
		"recipientName": "Test Recipient",
		"phone":         "9876543210",
		"line1":         "12 Silco Street",
		"line2":         "Sector 21",
		"city":          "New Delhi",
		"state":         "Delhi",
		"postalCode":    "110001",
	}
}

func m7BaseCheckoutBody() map[string]any {
	return map[string]any{
		"items":           []map[string]any{m6SimpleItem("pepsi", 1)},
		"deliveryAddress": m7InlineAddress(),
		"paymentMethod":   "online",
	}
}

func m7CheckoutBody(items []map[string]any, addr map[string]any) map[string]any {
	body := map[string]any{
		"items":         items,
		"paymentMethod": "online",
	}
	if addr != nil {
		body["deliveryAddress"] = addr
	}
	return body
}

func m7DirectCheckoutRequest(items ...pricing.ItemRequest) orders.OrderRequest {
	if len(items) == 0 {
		items = []pricing.ItemRequest{{ProductID: "pepsi", Quantity: 1}}
	}
	return orders.OrderRequest{
		Items: items,
		DeliveryAddress: &address.AddressInput{
			RecipientName: "Test Recipient",
			Phone:         "9876543210",
			Line1:         "12 Silco Street",
			City:          "New Delhi",
			State:         "Delhi",
			PostalCode:    "110001",
		},
		PaymentMethod: "online",
	}
}

// --- HTTP helpers -----------------------------------------------------------

func m7AssertNoStore(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s Cache-Control = %q, want no-store", label, got)
	}
}

func m7ExpectError(t *testing.T, label string, w *httptest.ResponseRecorder, status int, code, message string) response.ErrorResponse {
	t.Helper()
	if w.Code != status {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, status, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env := m3ExpectError(t, w, status, code)
	if message != "" && env.Error.Message != message {
		t.Errorf("%s: error message = %q, want %q (body=%q)", label, env.Error.Message, message, w.Body.String())
	}
	return env
}

func m7ExpectValidationError(t *testing.T, label string, w *httptest.ResponseRecorder, details ...string) response.ErrorResponse {
	t.Helper()
	env := m7ExpectError(t, label, w, http.StatusBadRequest, response.CodeValidationError, "validation failed")
	m6AssertDetails(t, label, env.Error.Details, details...)
	return env
}

func m7ExpectInvalidBody(t *testing.T, label string, w *httptest.ResponseRecorder) response.ErrorResponse {
	t.Helper()
	env := m7ExpectError(t, label, w, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
	if len(env.Error.Details) != 0 {
		t.Errorf("%s: details = %v, want none", label, m6DetailStrings(env.Error.Details))
	}
	return env
}

func m7Do(t *testing.T, app *m3App, method, path, token string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	all := make([]m3Opt, 0, len(opts)+1)
	if token != "" {
		all = append(all, withBearer(token))
	}
	all = append(all, opts...)
	return app.do(t, method, path, body, all...)
}

func m7CheckoutDo(t *testing.T, app *m3App, token string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m7OrdersPath, token, body, opts...)
}

func m7AssertOrderRaw(t *testing.T, label string, raw map[string]json.RawMessage, requireItemsNonEmpty bool) {
	t.Helper()
	m5AssertExactKeys(t, label, raw, m7OrderKeys...)

	rawItems := m5JSONArray(t, label+".items", raw["items"])
	if requireItemsNonEmpty && len(rawItems) == 0 {
		t.Errorf("%s.items is empty, want at least one", label)
	}
	for i, rawItem := range rawItems {
		itemLabel := fmt.Sprintf("%s.items[%d]", label, i)
		itemObj := m5JSONObject(t, itemLabel, rawItem)
		m5AssertExactKeys(t, itemLabel, itemObj, m7OrderItemKeys...)
		rawToppings := m5JSONArray(t, itemLabel+".toppings", itemObj["toppings"])
		for j, rawTopping := range rawToppings {
			toppingLabel := fmt.Sprintf("%s.toppings[%d]", itemLabel, j)
			m5AssertExactKeys(t, toppingLabel, m5JSONObject(t, toppingLabel, rawTopping), m7ToppingKeys...)
		}
	}

	addrObj := m5JSONObject(t, label+".address", raw["address"])
	m5AssertExactKeys(t, label+".address", addrObj, m7AddressKeys...)

	for i, rawHistory := range m5JSONArray(t, label+".statusHistory", raw["statusHistory"]) {
		historyLabel := fmt.Sprintf("%s.statusHistory[%d]", label, i)
		m5AssertExactKeys(t, historyLabel, m5JSONObject(t, historyLabel, rawHistory), m7HistoryKeys...)
	}
	for i, rawStep := range m5JSONArray(t, label+".trackingSteps", raw["trackingSteps"]) {
		stepLabel := fmt.Sprintf("%s.trackingSteps[%d]", label, i)
		m5AssertExactKeys(t, stepLabel, m5JSONObject(t, stepLabel, rawStep), m7TrackingStepKeys...)
	}
}

func m7DecodeOrderObject(t *testing.T, label string, raw json.RawMessage) (m7Order, map[string]json.RawMessage) {
	t.Helper()
	obj := m5JSONObject(t, label, raw)
	m7AssertOrderRaw(t, label, obj, true)
	order := m5Unmarshal[m7Order](t, raw, label)
	if order.Items == nil {
		t.Errorf("%s.items decoded to nil slice", label)
	}
	for i, item := range order.Items {
		if item.Toppings == nil {
			t.Errorf("%s.items[%d].toppings decoded to nil slice", label, i)
		}
	}
	if order.StatusHistory == nil {
		t.Errorf("%s.statusHistory decoded to nil slice", label)
	}
	if order.TrackingSteps == nil {
		t.Errorf("%s.trackingSteps decoded to nil slice", label)
	}
	return order, obj
}

// m7DecodeOrderOK asserts a 200 {"data": Order} envelope and exact order keys.
func m7DecodeOrderOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m7Order, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	return m7DecodeOrderObject(t, label+" data", env.Data)
}

func m7DecodeCheckoutOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m7CheckoutData, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusCreated {
		t.Fatalf("%s: status = %d, want 201 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	dataObj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", dataObj, m7CheckoutKeys...)
	order, _ := m7DecodeOrderObject(t, label+" data.order", dataObj["order"])
	paymentObj := m5JSONObject(t, label+" data.payment", dataObj["payment"])
	m5AssertExactKeys(t, label+" data.payment", paymentObj, m7PaymentKeys...)
	payment := m5Unmarshal[m7Payment](t, dataObj["payment"], label+" data.payment")
	return m7CheckoutData{Order: order, Payment: payment}, dataObj
}

func m7CheckoutOK(t *testing.T, app *m3App, token string, body any, opts ...m3Opt) (m7CheckoutData, map[string]json.RawMessage, *httptest.ResponseRecorder) {
	t.Helper()
	w := m7CheckoutDo(t, app, token, body, opts...)
	data, raw := m7DecodeCheckoutOK(t, "POST /api/v1/orders", w)
	return data, raw, w
}

func m7CreateOrder(t *testing.T, app *m3App, token string, body any, opts ...m3Opt) m7Order {
	t.Helper()
	data, _, _ := m7CheckoutOK(t, app, token, body, opts...)
	return data.Order
}

func m7OrderGet(t *testing.T, app *m3App, token, ref string) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m7OrdersPath+"/"+ref, token, nil)
}

func m7OrderGetOK(t *testing.T, app *m3App, token, ref string) m7Order {
	t.Helper()
	w := m7OrderGet(t, app, token, ref)
	order, _ := m7DecodeOrderOK(t, "GET /api/v1/orders/"+ref, w)
	return order
}

func m7TrackingGet(t *testing.T, app *m3App, token, ref string) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m7OrdersPath+"/"+ref+"/tracking", token, nil)
}

func m7DecodeTrackingOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m7Tracking, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m7TrackingKeys...)
	for i, rawStep := range m5JSONArray(t, label+" data.steps", obj["steps"]) {
		stepLabel := fmt.Sprintf("%s data.steps[%d]", label, i)
		m5AssertExactKeys(t, stepLabel, m5JSONObject(t, stepLabel, rawStep), m7TrackingStepKeys...)
	}
	for i, rawHistory := range m5JSONArray(t, label+" data.history", obj["history"]) {
		historyLabel := fmt.Sprintf("%s data.history[%d]", label, i)
		m5AssertExactKeys(t, historyLabel, m5JSONObject(t, historyLabel, rawHistory), m7HistoryKeys...)
	}
	tracking := m5Unmarshal[m7Tracking](t, env.Data, label+" data")
	if tracking.Steps == nil || tracking.History == nil {
		t.Errorf("%s data: steps/history decoded to nil slice", label)
	}
	return tracking, obj
}

func m7ListPath(query urlValues) string {
	if len(query) == 0 {
		return m7OrdersPath
	}
	values := url.Values{}
	for k, v := range query {
		values.Set(k, v)
	}
	return m7OrdersPath + "?" + values.Encode()
}

// urlValues is a tiny query builder preserving a deterministic test call site.
type urlValues map[string]string

func m7ListGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m7ListPath(query), token, nil)
}

func m7DecodeListOK(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m7OrderSummary, m7PageMeta, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	metaRaw := m5JSONObject(t, label+" meta", env.Meta)
	m5AssertExactKeys(t, label+" meta", metaRaw, m7PageMetaKeys...)

	rawItems := m5JSONArray(t, label+" data", env.Data)
	summaries := make([]m7OrderSummary, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := fmt.Sprintf("%s data[%d]", label, i)
		obj := m5JSONObject(t, itemLabel, raw)
		m5AssertExactKeys(t, itemLabel, obj, m7SummaryKeys...)
		m5JSONArray(t, itemLabel+".itemsPreview", obj["itemsPreview"])
		summary := m5Unmarshal[m7OrderSummary](t, raw, itemLabel)
		if summary.ItemsPreview == nil {
			t.Errorf("%s.itemsPreview decoded to nil slice", itemLabel)
		}
		summaries = append(summaries, summary)
	}
	meta := m5Unmarshal[m7PageMeta](t, env.Meta, label+" meta")
	return summaries, meta, top
}

// --- DB fixture and state helpers ------------------------------------------

func m7Exec(t *testing.T, app *m3App, query string, args ...any) {
	t.Helper()
	m5Exec(t, app, query, args...)
}

func m7OrderByID(t *testing.T, app *m3App, id uuid.UUID) sqlc.Order {
	t.Helper()
	row, err := sqlc.New(app.pool).GetOrderByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetOrderByID(%s): %v", id, err)
	}
	return row
}

func m7OrderItemsRows(t *testing.T, app *m3App, orderID uuid.UUID) []sqlc.OrderItem {
	t.Helper()
	rows, err := sqlc.New(app.pool).ListOrderItemsByOrder(context.Background(), orderID)
	if err != nil {
		t.Fatalf("ListOrderItemsByOrder(%s): %v", orderID, err)
	}
	return rows
}

func m7HistoryRowList(t *testing.T, app *m3App, orderID uuid.UUID) []sqlc.OrderStatusHistory {
	t.Helper()
	rows, err := sqlc.New(app.pool).ListOrderStatusHistoryByOrder(context.Background(), orderID)
	if err != nil {
		t.Fatalf("ListOrderStatusHistoryByOrder(%s): %v", orderID, err)
	}
	return rows
}

func m7PaymentRows(t *testing.T, app *m3App, orderID uuid.UUID) []sqlc.Payment {
	t.Helper()
	rows, err := sqlc.New(app.pool).ListPaymentsByOrder(context.Background(), orderID)
	if err != nil {
		t.Fatalf("ListPaymentsByOrder(%s): %v", orderID, err)
	}
	return rows
}

func m7RefundRows(t *testing.T, app *m3App, orderID uuid.UUID) []sqlc.Refund {
	t.Helper()
	rows, err := sqlc.New(app.pool).ListRefundsByOrder(context.Background(), orderID)
	if err != nil {
		t.Fatalf("ListRefundsByOrder(%s): %v", orderID, err)
	}
	return rows
}

// m7RowCounts snapshots every table an order write can touch so guards and
// failed writes can prove they wrote nothing.
type m7RowCounts struct {
	Orders             int64
	OrderItems         int64
	OrderHistory       int64
	Payments           int64
	Refunds            int64
	Carts              int64
	CartItems          int64
	CartItemToppings   int64
	OrderNumberCounter int64
}

func m7CountRows(t *testing.T, app *m3App) m7RowCounts {
	t.Helper()
	return m7RowCounts{
		Orders:             tableCount(t, app.pool, "orders"),
		OrderItems:         tableCount(t, app.pool, "order_items"),
		OrderHistory:       tableCount(t, app.pool, "order_status_history"),
		Payments:           tableCount(t, app.pool, "payments"),
		Refunds:            tableCount(t, app.pool, "refunds"),
		Carts:              tableCount(t, app.pool, "carts"),
		CartItems:          tableCount(t, app.pool, "cart_items"),
		CartItemToppings:   tableCount(t, app.pool, "cart_item_toppings"),
		OrderNumberCounter: tableCount(t, app.pool, "order_number_counters"),
	}
}

func m7AssertCountsEqual(t *testing.T, label string, got, want m7RowCounts) {
	t.Helper()
	if got != want {
		t.Errorf("%s: row counts changed: got %+v, want %+v", label, got, want)
	}
}

type m7AddressFixture struct {
	ID            uuid.UUID
	Label         *string
	RecipientName string
	Phone         string
	Line1         string
	Line2         *string
	City          string
	State         string
	PostalCode    string
	Country       string
	DeletedAt     *time.Time
	IsDefault     bool
}

func m7DefaultAddressFixture() m7AddressFixture {
	return m7AddressFixture{
		RecipientName: "Saved Recipient",
		Phone:         "+919876543210",
		Line1:         "42 Saved Street",
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110002",
		Country:       "IN",
	}
}

func m7InsertAddress(t *testing.T, app *m3App, userID uuid.UUID, fx m7AddressFixture) uuid.UUID {
	t.Helper()
	if fx.ID == uuid.Nil {
		fx.ID = newUUID(t)
	}
	if fx.Country == "" {
		fx.Country = "IN"
	}
	var deletedAt any
	if fx.DeletedAt != nil {
		deletedAt = fx.DeletedAt.UTC()
	}
	m7Exec(t, app, `
		INSERT INTO addresses (
			id, user_id, label, recipient_name, phone, line1, line2, city,
			state, postal_code, country, is_default, deleted_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		fx.ID, userID, nullTextValue(fx.Label), fx.RecipientName, fx.Phone, fx.Line1,
		nullTextValue(fx.Line2), fx.City, fx.State, fx.PostalCode, fx.Country, fx.IsDefault, deletedAt,
	)
	return fx.ID
}

func nullTextValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

type m7HistoryFixture struct {
	ID         uuid.UUID
	FromStatus *string
	ToStatus   string
	Note       *string
	ChangedBy  *uuid.UUID
	CreatedAt  time.Time
}

// m7ReplaceHistory replaces one order's status history with explicit rows so
// tracking/ordering tests can pin exact timestamps and IDs.
func m7ReplaceHistory(t *testing.T, app *m3App, orderID uuid.UUID, rows ...m7HistoryFixture) {
	t.Helper()
	m7Exec(t, app, `DELETE FROM order_status_history WHERE order_id = $1`, orderID)
	for _, row := range rows {
		id := row.ID
		if id == uuid.Nil {
			id = newUUID(t)
		}
		var changedBy uuid.NullUUID
		if row.ChangedBy != nil {
			changedBy = uuid.NullUUID{UUID: *row.ChangedBy, Valid: true}
		}
		m7Exec(t, app, `
			INSERT INTO order_status_history (
				id, order_id, from_status, to_status, note, changed_by_user_id, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, orderID, nullTextValue(row.FromStatus), row.ToStatus,
			nullTextValue(row.Note), changedBy, row.CreatedAt.UTC(),
		)
	}
}

func m7WithCreatedAt(t *testing.T, app *m3App, orderID uuid.UUID, at time.Time) {
	t.Helper()
	m7Exec(t, app, `UPDATE orders SET created_at = $2, updated_at = $2 WHERE id = $1`, orderID, at.UTC())
}

// m7SetPaymentStatus updates one payment status directly for fixtures.
func m7SetPaymentStatus(t *testing.T, app *m3App, paymentID uuid.UUID, status string) {
	t.Helper()
	m7Exec(t, app, `UPDATE payments SET status = $2 WHERE id = $1`, paymentID, status)
}

// --- Direct service, transitions and event sink helpers -------------------

func m7DiscardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func m7DirectOrdersService(t *testing.T, app *m3App, opts ...orders.Option) *orders.Service {
	t.Helper()
	svc, err := orders.NewService(app.cfg, m7DiscardLogger(), app.pool, nil, opts...)
	if err != nil {
		t.Fatalf("orders.NewService: %v", err)
	}
	return svc
}

// m7EventSink captures emitted metadata-only order events synchronously.
type m7EventSink struct {
	mu     sync.Mutex
	events []orders.OrderEvent
}

var _ orders.EventSink = (*m7EventSink)(nil)

func (s *m7EventSink) EmitOrderEvent(_ context.Context, event orders.OrderEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *m7EventSink) Events() []orders.OrderEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]orders.OrderEvent(nil), s.events...)
}

// m7TransitionDryRun executes TransitionOrder inside a transaction that is
// always rolled back, returning the result and error without persisting.
func m7TransitionDryRun(t *testing.T, app *m3App, orderID uuid.UUID, to orders.OrderStatus, actorID *uuid.UUID, note *string) (orders.TransitionResult, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := app.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin dry-run transition tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result, err := orders.TransitionOrder(ctx, tx, orderID, to, actorID, note)
	if err != nil {
		return orders.TransitionResult{}, err
	}
	// Validate the in-transaction effects before rolling back.
	if result.Order.ID != orderID || result.Order.Status != string(to) {
		t.Errorf("dry-run transition result = id %s status %s, want id %s status %s",
			result.Order.ID, result.Order.Status, orderID, to)
	}
	return result, nil
}

// m7TransitionApply executes and commits one raw TransitionOrder.
func m7TransitionApply(t *testing.T, app *m3App, orderID uuid.UUID, to orders.OrderStatus, actorID *uuid.UUID, note *string) (orders.TransitionResult, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := app.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin transition tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result, err := orders.TransitionOrder(ctx, tx, orderID, to, actorID, note)
	if err != nil {
		return orders.TransitionResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit transition: %v", err)
	}
	return result, nil
}

// m7ParseTime parses an RFC3339 UTC timestamp string and requires a trailing Z.
func m7ParseTime(t *testing.T, label, value string) time.Time {
	t.Helper()
	if !strings.HasSuffix(value, "Z") {
		t.Errorf("%s = %q, want UTC RFC3339 with Z suffix", label, value)
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("%s: parse RFC3339 %q: %v", label, value, err)
	}
	return parsed
}

func m7AssertTimeWithin(t *testing.T, label, value string, want time.Time, tolerance time.Duration) {
	t.Helper()
	parsed := m7ParseTime(t, label, value)
	m3TimeWithin(t, parsed, want, tolerance, label)
}
