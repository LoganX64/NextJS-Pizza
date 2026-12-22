package tests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

// --- DTOs mirroring the M8 OpenAPI payment/refund schemas -------------------

type m8Intent struct {
	PaymentID       string `json:"paymentId"`
	Provider        string `json:"provider"`
	ProviderOrderID string `json:"providerOrderId"`
	AmountPaise     int64  `json:"amountPaise"`
	Currency        string `json:"currency"`
	PublicKeyID     string `json:"publicKeyId"`
}

type m8Refund struct {
	ID               string  `json:"id"`
	OrderID          string  `json:"orderId"`
	PaymentID        string  `json:"paymentId"`
	AmountPaise      int64   `json:"amountPaise"`
	Reason           *string `json:"reason"`
	ProviderRefundID *string `json:"providerRefundId"`
	Status           string  `json:"status"`
	CreatedAt        string  `json:"createdAt"`
	ProcessedAt      *string `json:"processedAt"`
}

var (
	m8IntentKeys = []string{
		"paymentId", "provider", "providerOrderId", "amountPaise", "currency", "publicKeyId",
	}
	m8RefundKeys = []string{
		"id", "orderId", "paymentId", "amountPaise", "reason", "providerRefundId",
		"status", "createdAt", "processedAt",
	}
	m8CountMetaKeys = []string{"count"}
	m8AckKeys       = []string{"received"}
)

// --- App and gateway helpers ------------------------------------------------

func m8NewApp(t *testing.T) *m3App {
	t.Helper()
	return m7NewApp(t)
}

// m8FaultyGateway wraps the real mock gateway and can inject provider failures
// for CreateIntent, Refund and VerifySignature without network access.
type m8FaultyGateway struct {
	mu                sync.Mutex
	delegate          gateway.Gateway
	failCreate        bool
	onceCreate        bool
	wrongIntentAmount bool
	failRefund        bool
	failVerify        error
}

var _ gateway.Gateway = (*m8FaultyGateway)(nil)

func (g *m8FaultyGateway) Name() string { return g.delegate.Name() }

func (g *m8FaultyGateway) CreateIntent(ctx context.Context, req gateway.CreateIntentRequest) (gateway.Intent, error) {
	g.mu.Lock()
	fail := g.failCreate
	if fail && g.onceCreate {
		g.failCreate = false
	}
	wrongAmount := g.wrongIntentAmount
	g.mu.Unlock()
	if fail {
		return gateway.Intent{}, errors.New("provider timeout")
	}
	intent, err := g.delegate.CreateIntent(ctx, req)
	if err == nil && wrongAmount {
		intent.AmountPaise++
	}
	return intent, err
}

func (g *m8FaultyGateway) VerifySignature(ctx context.Context, req gateway.VerifyRequest) error {
	g.mu.Lock()
	fail := g.failVerify
	g.mu.Unlock()
	if fail != nil {
		return fail
	}
	return g.delegate.VerifySignature(ctx, req)
}

func (g *m8FaultyGateway) ParseWebhook(rawBody []byte, signature string) (gateway.WebhookEvent, error) {
	return g.delegate.ParseWebhook(rawBody, signature)
}

func (g *m8FaultyGateway) Refund(ctx context.Context, req gateway.RefundRequest) (gateway.RefundResult, error) {
	g.mu.Lock()
	fail := g.failRefund
	g.mu.Unlock()
	if fail {
		return gateway.RefundResult{}, errors.New("provider refund timeout")
	}
	return g.delegate.Refund(ctx, req)
}

func (g *m8FaultyGateway) setFailCreateOnce(fail bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failCreate = fail
	g.onceCreate = fail
}

func (g *m8FaultyGateway) setWrongIntentAmount(wrong bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.wrongIntentAmount = wrong
}

func (g *m8FaultyGateway) setFailRefund(fail bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failRefund = fail
}

func (g *m8FaultyGateway) setFailVerify(err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failVerify = err
}

// m8NewAppWithGateway builds a fully seeded test app wired to an injectable
// faulty gateway that delegates to the real mock provider.
func m8NewAppWithGateway(t *testing.T) (*m3App, *m8FaultyGateway) {
	t.Helper()
	faulty := &m8FaultyGateway{}
	app := newM3App(t, nil, httpserver.WithPaymentGateway(faulty))
	faulty.delegate = gateway.FromConfig(app.cfg)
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
	return app, faulty
}

// --- Path and request helpers ----------------------------------------------

func m8OrderPaymentsPath(ref string) string {
	return "/api/v1/orders/" + ref + "/payments"
}

func m8OrderVerifyPath(ref string) string {
	return "/api/v1/orders/" + ref + "/payments/verify"
}

func m8AdminRefundPath(orderID string) string {
	return "/api/v1/admin/orders/" + orderID + "/refunds"
}

func m8AdminPaymentStatusPath(orderID string) string {
	return "/api/v1/admin/orders/" + orderID + "/payment-status"
}

func m8PathWithQuery(base string, query urlValues) string {
	if len(query) == 0 {
		return base
	}
	values := url.Values{}
	for k, v := range query {
		values.Set(k, v)
	}
	return base + "?" + values.Encode()
}

func m8CreateIntentDo(t *testing.T, app *m3App, token, ref string, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m8OrderPaymentsPath(ref), token, map[string]any{"provider": "mock"}, opts...)
}

func m8CreateIntentOK(t *testing.T, app *m3App, token, ref string, opts ...m3Opt) m8Intent {
	t.Helper()
	w := m8CreateIntentDo(t, app, token, ref, opts...)
	intent, _ := m8DecodeIntentOK(t, "POST "+m8OrderPaymentsPath(ref), w)
	return intent
}

func m8VerifyDo(t *testing.T, app *m3App, token, ref string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m8OrderVerifyPath(ref), token, body, opts...)
}

func m8ListOrderPaymentsDo(t *testing.T, app *m3App, token, ref string) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m8OrderPaymentsPath(ref), token, nil)
}

func m8WebhookDo(t *testing.T, app *m3App, provider string, rawBody []byte, signature string) *httptest.ResponseRecorder {
	t.Helper()
	var opts []m3Opt
	if signature != "" {
		opts = append(opts, withHeader("X-Webhook-Signature", signature))
	}
	return app.do(t, http.MethodPost, "/api/v1/payments/webhook/"+provider, rawBody, opts...)
}

func m8SignBody(app *m3App, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(app.cfg.MockWebhookSecret))
	_, _ = mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

func m8WebhookEvent(t *testing.T, id, eventType string, data map[string]any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id":   id,
		"type": eventType,
		"data": data,
	})
	if err != nil {
		t.Fatalf("marshal webhook event: %v", err)
	}
	return raw
}

func m8SendWebhook(t *testing.T, app *m3App, rawBody []byte) *httptest.ResponseRecorder {
	t.Helper()
	return m8WebhookDo(t, app, "mock", rawBody, m8SignBody(app, rawBody))
}

func m8AdminRefundDo(t *testing.T, app *m3App, token, orderID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m8AdminRefundPath(orderID), token, body)
}

func m8AdminRefundOK(t *testing.T, app *m3App, token, orderID string, body any) m8Refund {
	t.Helper()
	w := m8AdminRefundDo(t, app, token, orderID, body)
	refund, _ := m8DecodeRefundOK(t, "POST "+m8AdminRefundPath(orderID), w)
	return refund
}

func m8AdminPaymentStatusDo(t *testing.T, app *m3App, token, orderID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPatch, m8AdminPaymentStatusPath(orderID), token, body)
}

func m8AdminPaymentsGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m8PathWithQuery("/api/v1/admin/payments", query), token, nil)
}

func m8AdminRefundsGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m8PathWithQuery("/api/v1/admin/refunds", query), token, nil)
}

// --- Order / payment flow helpers ------------------------------------------

// m8PayOrder checks out a fresh order and completes intent creation + verify
// with the mock provider, returning the placed order, captured payment and the
// intent used.
func m8PayOrder(t *testing.T, app *m3App, token string, checkoutBody any) (m7Order, m7Payment, m8Intent) {
	t.Helper()
	checkout, _, _ := m7CheckoutOK(t, app, token, checkoutBody)
	intent := m8CreateIntentOK(t, app, token, checkout.Order.ID)
	w := m8VerifyDo(t, app, token, checkout.Order.ID, map[string]any{
		"providerOrderId":   intent.ProviderOrderID,
		"providerPaymentId": "mock_pay_" + uuid.NewString(),
		"signature":         "mock",
	})
	order, payment, _ := m8DecodeOrderPaymentOK(t, "POST verify", w)
	return order, payment, intent
}

func m8PaidOrder(t *testing.T, app *m3App, token string) (m7Order, m7Payment, m8Intent) {
	t.Helper()
	return m8PayOrder(t, app, token, m7BaseCheckoutBody())
}

func m8ParseUUID(t *testing.T, label, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("%s: parse uuid %q: %v", label, raw, err)
	}
	return id
}

// --- Response decoders ------------------------------------------------------

func m8DecodeIntentOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m8Intent, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusCreated {
		t.Fatalf("%s: status = %d, want 201 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m8IntentKeys...)
	return m5Unmarshal[m8Intent](t, env.Data, label+" data"), obj
}

func m8DecodeOrderPaymentOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m7Order, m7Payment, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	dataObj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", dataObj, "order", "payment")
	order, _ := m7DecodeOrderObject(t, label+" data.order", dataObj["order"])
	paymentObj := m5JSONObject(t, label+" data.payment", dataObj["payment"])
	m5AssertExactKeys(t, label+" data.payment", paymentObj, m7PaymentKeys...)
	payment := m5Unmarshal[m7Payment](t, dataObj["payment"], label+" data.payment")
	return order, payment, dataObj
}

func m8DecodeRefundOK(t *testing.T, label string, w *httptest.ResponseRecorder) (m8Refund, map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusCreated {
		t.Fatalf("%s: status = %d, want 201 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m8RefundKeys...)
	return m5Unmarshal[m8Refund](t, env.Data, label+" data"), obj
}

func m8ExpectWebhookAck(t *testing.T, label string, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	raw := m5JSONObject(t, label+" body", json.RawMessage(w.Body.Bytes()))
	m5AssertExactKeys(t, label+" body", raw, m8AckKeys...)
	var ack struct {
		Received bool `json:"received"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ack); err != nil {
		t.Fatalf("%s: decode ack: %v", label, err)
	}
	if !ack.Received {
		t.Errorf("%s: received = false, want true", label)
	}
}

func m8DecodePaymentListOK(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m7Payment, int64) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	metaObj := m5JSONObject(t, label+" meta", env.Meta)
	m5AssertExactKeys(t, label+" meta", metaObj, m8CountMetaKeys...)
	var meta struct {
		Count int64 `json:"count"`
	}
	if err := json.Unmarshal(env.Meta, &meta); err != nil {
		t.Fatalf("%s: decode meta: %v", label, err)
	}
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m7Payment, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := label + " data[" + strconv.Itoa(i) + "]"
		obj := m5JSONObject(t, itemLabel, raw)
		m5AssertExactKeys(t, itemLabel, obj, m7PaymentKeys...)
		items = append(items, m5Unmarshal[m7Payment](t, raw, itemLabel))
	}
	return items, meta.Count
}

func m8DecodeAdminRefundsOK(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m8Refund, m7PageMeta) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	metaObj := m5JSONObject(t, label+" meta", env.Meta)
	m5AssertExactKeys(t, label+" meta", metaObj, m7PageMetaKeys...)
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m8Refund, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := label + " data[" + strconv.Itoa(i) + "]"
		obj := m5JSONObject(t, itemLabel, raw)
		m5AssertExactKeys(t, itemLabel, obj, m8RefundKeys...)
		items = append(items, m5Unmarshal[m8Refund](t, raw, itemLabel))
	}
	return items, m5Unmarshal[m7PageMeta](t, env.Meta, label+" meta")
}

// --- DB fixture and assertion helpers ---------------------------------------

type m8AuditRow struct {
	ID          uuid.UUID
	ActorUserID *uuid.UUID
	Action      string
	EntityType  *string
	EntityID    *string
	Metadata    map[string]any
}

func m8AuditRows(t *testing.T, app *m3App, action string) []m8AuditRow {
	t.Helper()
	rows, err := app.pool.Query(context.Background(), `
		SELECT id, actor_user_id, action, entity_type, entity_id, metadata
		FROM audit_logs
		WHERE action = $1
		ORDER BY created_at ASC, id ASC`, action)
	if err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	defer rows.Close()
	var out []m8AuditRow
	for rows.Next() {
		var (
			row      m8AuditRow
			actor    uuid.NullUUID
			entityTy pgtype.Text
			entityID pgtype.Text
			metadata []byte
		)
		if err := rows.Scan(&row.ID, &actor, &row.Action, &entityTy, &entityID, &metadata); err != nil {
			t.Fatalf("scan audit_logs: %v", err)
		}
		if actor.Valid {
			id := actor.UUID
			row.ActorUserID = &id
		}
		if entityTy.Valid {
			v := entityTy.String
			row.EntityType = &v
		}
		if entityID.Valid {
			v := entityID.String
			row.EntityID = &v
		}
		if len(metadata) > 0 {
			if err := json.Unmarshal(metadata, &row.Metadata); err != nil {
				t.Fatalf("unmarshal audit metadata: %v", err)
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit_logs: %v", err)
	}
	return out
}

func m8SetPaymentAmount(t *testing.T, app *m3App, paymentID uuid.UUID, amount int64) {
	t.Helper()
	m7Exec(t, app, `UPDATE payments SET amount_paise = $2 WHERE id = $1`, paymentID, amount)
}

func m8SetPaymentCurrency(t *testing.T, app *m3App, paymentID uuid.UUID, currency string) {
	t.Helper()
	m7Exec(t, app, `UPDATE payments SET currency = $2 WHERE id = $1`, paymentID, currency)
}

func m8SetPaymentCreatedAt(t *testing.T, app *m3App, paymentID uuid.UUID, at time.Time) {
	t.Helper()
	m7Exec(t, app, `UPDATE payments SET created_at = $2 WHERE id = $1`, paymentID, at.UTC())
}

func m8SetRefundCreatedAt(t *testing.T, app *m3App, refundID uuid.UUID, at time.Time) {
	t.Helper()
	m7Exec(t, app, `UPDATE refunds SET created_at = $2 WHERE id = $1`, refundID, at.UTC())
}

func m8InsertPendingRefund(t *testing.T, app *m3App, paymentID, orderID uuid.UUID, amount int64, providerRefundID string) uuid.UUID {
	t.Helper()
	id := newUUID(t)
	m7Exec(t, app, `
		INSERT INTO refunds (
			id, payment_id, order_id, amount_paise, reason, provider_refund_id, status, processed_at
		) VALUES ($1, $2, $3, $4, NULL, $5, 'pending', NULL)`,
		id, paymentID, orderID, amount, providerRefundID)
	return id
}

func m8AssertRFC3339Z(t *testing.T, label, value string) time.Time {
	t.Helper()
	return m7ParseTime(t, label, value)
}

// --- Failure expectations ---------------------------------------------------

func m8ExpectInvalidState(t *testing.T, label string, w *httptest.ResponseRecorder, message string) {
	t.Helper()
	m7ExpectError(t, label, w, http.StatusUnprocessableEntity, "INVALID_STATE", message)
}

func m8ExpectNotFound(t *testing.T, label string, w *httptest.ResponseRecorder, message string) {
	t.Helper()
	m7ExpectError(t, label, w, http.StatusNotFound, "NOT_FOUND", message)
}
