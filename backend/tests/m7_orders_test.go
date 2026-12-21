//nolint:misspell // API contract uses British spelling ("cancelled")
package tests

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- Order history list ----------------------------------------------------

func m7SummaryIDs(list []m7OrderSummary) []string {
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.ID
	}
	return out
}

func m7AssertSummaryIDs(t *testing.T, label string, list []m7OrderSummary, want ...string) {
	t.Helper()
	got := m7SummaryIDs(list)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s ids = %v, want %v", label, got, want)
	}
}

func TestM7OrderHistoryList(t *testing.T) {
	app := m7NewApp(t)
	_, tokenA := m7NewUser(t, app, "m7-history-a@example.com")
	_, tokenB := m7NewUser(t, app, "m7-history-b@example.com")

	// Empty history: non-nil data:[], default pagination meta.
	w := m7ListGet(t, app, tokenA, nil)
	list, meta, _ := m7DecodeListOK(t, "empty history", w)
	if len(list) != 0 {
		t.Errorf("empty history returned %d rows, want 0", len(list))
	}
	if meta != (m7PageMeta{Page: 1, Limit: 20, Total: 0, TotalPages: 0}) {
		t.Errorf("empty history meta = %+v, want page=1 limit=20 total=0 totalPages=0", meta)
	}

	// A three-line order exercises itemsPreview (first two lines), extraCount,
	// itemCount (sum of quantities), total, currency and primaryImageUrl.
	rich := m7CreateOrder(t, app, tokenA, m7CheckoutBody([]map[string]any{
		m6PizzaItem("margherita", "medium", "thick", []string{"cheese"}, 2),
		m6SimpleItem("pepsi", 3),
		m6SimpleItem("lemonade", 4),
	}, m7InlineAddress()))
	if len(rich.Items) != 3 {
		t.Fatalf("rich order items = %d, want 3", len(rich.Items))
	}
	w = m7ListGet(t, app, tokenA, nil)
	list, meta, _ = m7DecodeListOK(t, "rich summary", w)
	if len(list) != 1 {
		t.Fatalf("rich summary rows = %d, want 1", len(list))
	}
	summary := list[0]
	m6AssertString(t, "summary.id", summary.ID, rich.ID)
	m6AssertString(t, "summary.orderNumber", summary.OrderNumber, rich.OrderNumber)
	m6AssertString(t, "summary.status", summary.Status, "pending_payment")
	m6AssertString(t, "summary.paymentStatus", summary.PaymentStatus, "pending")
	m6AssertStringPtr(t, "summary.placedAt", summary.PlacedAt, nil)
	m6AssertStringPtr(t, "summary.deliveredAt", summary.DeliveredAt, nil)
	if want := []string{"Margherita Pizza × 2", "Pepsi × 3"}; !reflect.DeepEqual(summary.ItemsPreview, want) {
		t.Errorf("summary.itemsPreview = %#v, want %#v", summary.ItemsPreview, want)
	}
	m6AssertInt(t, "summary.extraCount", summary.ExtraCount, 1)
	m6AssertInt(t, "summary.itemCount", summary.ItemCount, 9)
	m6AssertInt64(t, "summary.totalPaise", summary.TotalPaise, rich.TotalPaise)
	m6AssertString(t, "summary.currency", summary.Currency, rich.Currency)
	m6AssertStringPtr(t, "summary.primaryImageUrl", summary.PrimaryImageURL, m6StringPtr(rich.Items[0].ImageURL))
	m6AssertString(t, "summary.createdAt", summary.CreatedAt, rich.CreatedAt)
	if meta != (m7PageMeta{Page: 1, Limit: 20, Total: 1, TotalPages: 1}) {
		t.Errorf("rich summary meta = %+v, want page=1 limit=20 total=1 totalPages=1", meta)
	}

	// Four orders in distinct statuses with deterministic created_at ordering.
	placed := m7CreateOrder(t, app, tokenA, m7BaseCheckoutBody())
	delivered := m7CreateOrder(t, app, tokenA, m7BaseCheckoutBody())
	cancelled := m7CreateOrder(t, app, tokenA, m7BaseCheckoutBody())
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	tCancelled := base
	tDelivered := base.Add(24 * time.Hour)
	tPlaced := base.Add(48 * time.Hour)
	tPending := base.Add(72 * time.Hour)

	pendingID := uuid.MustParse(rich.ID)
	placedID := uuid.MustParse(placed.ID)
	deliveredID := uuid.MustParse(delivered.ID)
	cancelledID := uuid.MustParse(cancelled.ID)
	m7Exec(t, app, `UPDATE orders SET created_at = $2 WHERE id = $1`, pendingID, tPending)
	m7Exec(t, app, `
		UPDATE orders
		SET status = 'placed', payment_status = 'paid', placed_at = $2, created_at = $3
		WHERE id = $1`, placedID, tPlaced.Add(5*time.Minute), tPlaced)
	m7Exec(t, app, `
		UPDATE orders
		SET status = 'delivered', payment_status = 'paid', placed_at = $2,
		    delivered_at = $3, created_at = $2
		WHERE id = $1`, deliveredID, tDelivered, tDelivered.Add(45*time.Minute))
	m7Exec(t, app, `
		UPDATE orders
		SET status = 'cancelled', payment_status = 'pending', cancelled_at = $2, created_at = $3
		WHERE id = $1`, cancelledID, tCancelled.Add(5*time.Minute), tCancelled)

	// Default list: newest first, all four present.
	w = m7ListGet(t, app, tokenA, nil)
	list, meta, _ = m7DecodeListOK(t, "all history", w)
	m7AssertSummaryIDs(t, "all history", list,
		rich.ID, placed.ID, delivered.ID, cancelled.ID)
	if meta != (m7PageMeta{Page: 1, Limit: 20, Total: 4, TotalPages: 1}) {
		t.Errorf("all history meta = %+v, want page=1 limit=20 total=4 totalPages=1", meta)
	}
	// Status/payment status/placed/delivered projections follow each order.
	m6AssertString(t, "placed summary status", list[1].Status, "placed")
	m6AssertString(t, "placed summary paymentStatus", list[1].PaymentStatus, "paid")
	if list[1].PlacedAt == nil {
		t.Errorf("placed summary placedAt = null, want timestamp")
	}
	if list[1].DeliveredAt != nil {
		t.Errorf("placed summary deliveredAt = %v, want null", *list[1].DeliveredAt)
	}
	m6AssertString(t, "delivered summary status", list[2].Status, "delivered")
	m6AssertStringPtr(t, "delivered summary deliveredAt", list[2].DeliveredAt, m6StringPtr(tDelivered.Add(45*time.Minute).Format(time.RFC3339)))
	m6AssertString(t, "cancelled summary status", list[3].Status, "cancelled")
	m6AssertStringPtr(t, "cancelled summary placedAt", list[3].PlacedAt, nil)

	// Filters.
	filterCases := []struct {
		status string
		want   []string
	}{
		{"all", []string{rich.ID, placed.ID, delivered.ID, cancelled.ID}},
		{"active", []string{rich.ID, placed.ID}},
		{"pending_payment", []string{rich.ID}},
		{"placed", []string{placed.ID}},
		{"confirmed", []string{}},
		{"preparing", []string{}},
		{"out_for_delivery", []string{}},
		{"delivered", []string{delivered.ID}},
		{"cancelled", []string{cancelled.ID}},
	}
	for _, tc := range filterCases {
		t.Run("filter "+tc.status, func(t *testing.T) {
			w := m7ListGet(t, app, tokenA, urlValues{"status": tc.status})
			list, meta, _ := m7DecodeListOK(t, "filter "+tc.status, w)
			m7AssertSummaryIDs(t, "filter "+tc.status, list, tc.want...)
			if meta.Total != int64(len(tc.want)) {
				t.Errorf("filter %s meta.Total = %d, want %d", tc.status, meta.Total, len(tc.want))
			}
			wantPages := 0
			if len(tc.want) > 0 {
				wantPages = 1
			}
			if meta.TotalPages != wantPages {
				t.Errorf("filter %s meta.TotalPages = %d, want %d", tc.status, meta.TotalPages, wantPages)
			}
		})
	}

	// Pagination over the default list.
	w = m7ListGet(t, app, tokenA, urlValues{"limit": "2", "page": "1"})
	list, meta, _ = m7DecodeListOK(t, "page 1 limit 2", w)
	m7AssertSummaryIDs(t, "page 1 limit 2", list, rich.ID, placed.ID)
	if meta != (m7PageMeta{Page: 1, Limit: 2, Total: 4, TotalPages: 2}) {
		t.Errorf("page 1 limit 2 meta = %+v", meta)
	}
	w = m7ListGet(t, app, tokenA, urlValues{"limit": "2", "page": "2"})
	list, meta, _ = m7DecodeListOK(t, "page 2 limit 2", w)
	m7AssertSummaryIDs(t, "page 2 limit 2", list, delivered.ID, cancelled.ID)
	if meta != (m7PageMeta{Page: 2, Limit: 2, Total: 4, TotalPages: 2}) {
		t.Errorf("page 2 limit 2 meta = %+v", meta)
	}
	w = m7ListGet(t, app, tokenA, urlValues{"limit": "3", "page": "2"})
	list, meta, _ = m7DecodeListOK(t, "page 2 limit 3", w)
	m7AssertSummaryIDs(t, "page 2 limit 3", list, cancelled.ID)
	if meta != (m7PageMeta{Page: 2, Limit: 3, Total: 4, TotalPages: 2}) {
		t.Errorf("page 2 limit 3 meta = %+v", meta)
	}
	w = m7ListGet(t, app, tokenA, urlValues{"limit": "3", "page": "5"})
	list, meta, _ = m7DecodeListOK(t, "page past end", w)
	if len(list) != 0 {
		t.Errorf("page past end returned %d rows, want 0", len(list))
	}
	if meta != (m7PageMeta{Page: 5, Limit: 3, Total: 4, TotalPages: 2}) {
		t.Errorf("page past end meta = %+v", meta)
	}
	// Filtered pagination and max limit.
	w = m7ListGet(t, app, tokenA, urlValues{"status": "active", "limit": "1", "page": "2"})
	list, meta, _ = m7DecodeListOK(t, "active page 2", w)
	m7AssertSummaryIDs(t, "active page 2", list, placed.ID)
	if meta != (m7PageMeta{Page: 2, Limit: 1, Total: 2, TotalPages: 2}) {
		t.Errorf("active page 2 meta = %+v", meta)
	}
	w = m7ListGet(t, app, tokenA, urlValues{"limit": "100"})
	list, meta, _ = m7DecodeListOK(t, "max limit", w)
	m7AssertSummaryIDs(t, "max limit", list, rich.ID, placed.ID, delivered.ID, cancelled.ID)
	if meta != (m7PageMeta{Page: 1, Limit: 100, Total: 4, TotalPages: 1}) {
		t.Errorf("max limit meta = %+v", meta)
	}

	// Invalid filters and pagination are 400 VALIDATION_ERROR with details.
	statusIssue := "must be one of all, active, pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled"
	invalidCases := []struct {
		name  string
		query urlValues
		want  []string
	}{
		{"bad status", urlValues{"status": "shipped"}, []string{"status|" + statusIssue}},
		{"blank status ok is all", urlValues{"status": "  "}, nil},
		{"page zero", urlValues{"page": "0"}, []string{"page|must be at least 1"}},
		{"page negative", urlValues{"page": "-2"}, []string{"page|must be at least 1"}},
		{"page non-int", urlValues{"page": "abc"}, []string{"page|must be an integer"}},
		{"limit zero", urlValues{"limit": "0"}, []string{"limit|must be between 1 and 100"}},
		{"limit 101", urlValues{"limit": "101"}, []string{"limit|must be between 1 and 100"}},
		{"limit negative", urlValues{"limit": "-1"}, []string{"limit|must be between 1 and 100"}},
		{"limit non-int", urlValues{"limit": "abc"}, []string{"limit|must be an integer"}},
		{"all three invalid", urlValues{"status": "shipped", "page": "0", "limit": "101"}, []string{
			"status|" + statusIssue,
			"page|must be at least 1",
			"limit|must be between 1 and 100",
		}},
	}
	for _, tc := range invalidCases {
		t.Run("query/"+tc.name, func(t *testing.T) {
			w := m7ListGet(t, app, tokenA, tc.query)
			if len(tc.want) == 0 {
				list, _, _ := m7DecodeListOK(t, tc.name, w)
				m7AssertSummaryIDs(t, tc.name, list, rich.ID, placed.ID, delivered.ID, cancelled.ID)
				return
			}
			m7ExpectValidationError(t, tc.name, w, tc.want...)
		})
	}

	// History is scoped to the caller.
	w = m7ListGet(t, app, tokenB, nil)
	list, meta, _ = m7DecodeListOK(t, "user B empty", w)
	if len(list) != 0 {
		t.Errorf("user B sees %d orders, want 0", len(list))
	}
	if meta != (m7PageMeta{Page: 1, Limit: 20, Total: 0, TotalPages: 0}) {
		t.Errorf("user B meta = %+v", meta)
	}
	bOrder := m7CreateOrder(t, app, tokenB, m7BaseCheckoutBody())
	w = m7ListGet(t, app, tokenB, nil)
	list, meta, _ = m7DecodeListOK(t, "user B one", w)
	m7AssertSummaryIDs(t, "user B one", list, bOrder.ID)
	if meta.Total != 1 {
		t.Errorf("user B total = %d, want 1", meta.Total)
	}
	w = m7ListGet(t, app, tokenA, nil)
	list, meta, _ = m7DecodeListOK(t, "user A unchanged", w)
	m7AssertSummaryIDs(t, "user A unchanged", list, rich.ID, placed.ID, delivered.ID, cancelled.ID)
	if meta.Total != 4 {
		t.Errorf("user A total = %d, want 4", meta.Total)
	}
}

// --- Active order ----------------------------------------------------------

func TestM7ActiveOrder(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-active@example.com")

	// No active order: 200 {"data":null}.
	w := m7Do(t, app, http.MethodGet, m7OrdersPath+"/active", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GET active empty status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	m7AssertNoStore(t, "GET active empty", w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET active empty", top, "data")
	if got := strings.TrimSpace(string(env.Data)); got != "null" {
		t.Errorf("GET active empty data = %s, want null", got)
	}

	t1 := time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(2 * time.Hour)
	older := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	newer := m7CreateOrder(t, app, token, m7CheckoutBody([]map[string]any{
		m6SimpleItem("pepsi", 2),
		m6SimpleItem("lemonade", 1),
	}, m7InlineAddress()))
	m7WithCreatedAt(t, app, uuid.MustParse(older.ID), t1)
	m7WithCreatedAt(t, app, uuid.MustParse(newer.ID), t2)

	// Most recent non-terminal order wins; full order payload is returned.
	w = m7Do(t, app, http.MethodGet, m7OrdersPath+"/active", token, nil)
	active, _ := m7DecodeOrderOK(t, "active newest", w)
	m6AssertString(t, "active newest id", active.ID, newer.ID)
	m6AssertString(t, "active newest orderNumber", active.OrderNumber, newer.OrderNumber)
	m6AssertString(t, "active newest status", active.Status, "pending_payment")
	m6AssertString(t, "active newest paymentStatus", active.PaymentStatus, "pending")
	if len(active.Items) != 2 || len(active.StatusHistory) != 1 || len(active.TrackingSteps) != 4 {
		t.Errorf("active newest payload: items=%d history=%d steps=%d, want 2/1/4",
			len(active.Items), len(active.StatusHistory), len(active.TrackingSteps))
	}

	// Delivered orders are excluded; the older pending order becomes active.
	m7Exec(t, app, `
		UPDATE orders
		SET status = 'delivered', payment_status = 'paid',
		    placed_at = $2, delivered_at = $3
		WHERE id = $1`,
		uuid.MustParse(newer.ID), t2, t2.Add(45*time.Minute))
	w = m7Do(t, app, http.MethodGet, m7OrdersPath+"/active", token, nil)
	active, _ = m7DecodeOrderOK(t, "active falls back", w)
	m6AssertString(t, "active falls back id", active.ID, older.ID)

	// Cancelled orders are also terminal; null when only terminal orders exist.
	m7Exec(t, app, `
		UPDATE orders
		SET status = 'cancelled', payment_status = 'pending', cancelled_at = $2
		WHERE id = $1`, uuid.MustParse(older.ID), t1.Add(5*time.Minute))
	w = m7Do(t, app, http.MethodGet, m7OrdersPath+"/active", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("GET active terminal-only status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	env, top = m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, "GET active terminal-only", top, "data")
	if got := strings.TrimSpace(string(env.Data)); got != "null" {
		t.Errorf("GET active terminal-only data = %s, want null", got)
	}
}

// --- Detail by UUID/order number and admin rule -----------------------------

func TestM7OrderDetailAccess(t *testing.T) {
	app := m7NewApp(t)
	userAID, tokenA := m7NewUser(t, app, "m7-detail-a@example.com")
	_, tokenB := m7NewUser(t, app, "m7-detail-b@example.com")
	adminToken := m7AdminToken(t, app)

	order := m7CreateOrder(t, app, tokenA, m7BaseCheckoutBody())

	// Owner can fetch by UUID and by order number with the exact order shape.
	byID := m7OrderGetOK(t, app, tokenA, order.ID)
	m6AssertString(t, "detail by id id", byID.ID, order.ID)
	m6AssertString(t, "detail by id orderNumber", byID.OrderNumber, order.OrderNumber)
	m6AssertString(t, "detail by id userId", byID.UserID, userAID.String())
	m6AssertString(t, "detail by id status", byID.Status, "pending_payment")
	byNumber := m7OrderGetOK(t, app, tokenA, order.OrderNumber)
	m6AssertString(t, "detail by number id", byNumber.ID, order.ID)
	m6AssertString(t, "detail by number paymentStatus", byNumber.PaymentStatus, "pending")
	m6AssertString(t, "detail by number paymentMethod", byNumber.PaymentMethod, "online")
	m6AssertStringPtr(t, "detail by number placedAt", byNumber.PlacedAt, nil)
	m6AssertStringPtr(t, "detail by number estimatedDeliveryAt", byNumber.EstimatedDeliveryAt, nil)
	if len(byNumber.Items) != 1 || len(byNumber.StatusHistory) != 1 || len(byNumber.TrackingSteps) != 4 {
		t.Errorf("detail payload: items=%d history=%d steps=%d, want 1/1/4",
			len(byNumber.Items), len(byNumber.StatusHistory), len(byNumber.TrackingSteps))
	}
	if len(byNumber.TrackingSteps) == 4 {
		m7AssertSteps(t, "detail pending steps", byNumber.TrackingSteps, []m7StepWant{
			{Key: "order_placed", Label: "Order Placed", State: "pending"},
			{Key: "preparing", Label: "Preparing", State: "pending"},
			{Key: "on_the_way", Label: "On the Way", State: "pending"},
			{Key: "delivered", Label: "Delivered", State: "pending"},
		})
	}

	// Malformed and unknown references all return 404 NOT_FOUND.
	notFoundRefs := []string{
		"not-a-ref",
		newUUID(t).String(),
		"PZ20990101-001",
	}
	for _, ref := range notFoundRefs {
		t.Run("owner unknown "+ref, func(t *testing.T) {
			w := m7OrderGet(t, app, tokenA, ref)
			m7ExpectError(t, "unknown order "+ref, w, http.StatusNotFound, response.CodeNotFound, "order not found")
		})
	}

	// Foreign user gets 404 by both UUID and order number.
	t.Run("foreign by id", func(t *testing.T) {
		w := m7OrderGet(t, app, tokenB, order.ID)
		m7ExpectError(t, "foreign by id", w, http.StatusNotFound, response.CodeNotFound, "order not found")
	})
	t.Run("foreign by number", func(t *testing.T) {
		w := m7OrderGet(t, app, tokenB, order.OrderNumber)
		m7ExpectError(t, "foreign by number", w, http.StatusNotFound, response.CodeNotFound, "order not found")
	})

	// Admin cannot see another customer's unpaid pending_payment order.
	t.Run("admin pending_payment other user", func(t *testing.T) {
		w := m7OrderGet(t, app, adminToken, order.ID)
		m7ExpectError(t, "admin pending order", w, http.StatusNotFound, response.CodeNotFound, "order not found")
		w = m7OrderGet(t, app, adminToken, order.OrderNumber)
		m7ExpectError(t, "admin pending order by number", w, http.StatusNotFound, response.CodeNotFound, "order not found")
	})

	// Admin can see another customer's paid order (status placed or later).
	m7Exec(t, app, `
		UPDATE orders SET status = 'placed', payment_status = 'paid', placed_at = now()
		WHERE id = $1`, uuid.MustParse(order.ID))
	for _, ref := range []string{order.ID, order.OrderNumber} {
		t.Run("admin paid "+ref, func(t *testing.T) {
			got := m7OrderGetOK(t, app, adminToken, ref)
			m6AssertString(t, "admin paid id", got.ID, order.ID)
			m6AssertString(t, "admin paid status", got.Status, "placed")
			m6AssertString(t, "admin paid userId", got.UserID, userAID.String())
		})
	}

	// Admin still sees their own pending_payment order as owner.
	t.Run("admin own pending order", func(t *testing.T) {
		own := m7CreateOrder(t, app, adminToken, m7BaseCheckoutBody())
		got := m7OrderGetOK(t, app, adminToken, own.ID)
		m6AssertString(t, "admin own id", got.ID, own.ID)
		m6AssertString(t, "admin own status", got.Status, "pending_payment")
	})
}

// --- Tracking timeline -----------------------------------------------------

func TestM7OrderTracking(t *testing.T) {
	app := m7NewApp(t)
	_, token := m7NewUser(t, app, "m7-tracking@example.com")
	_, otherToken := m7NewUser(t, app, "m7-tracking-other@example.com")
	adminToken := m7AdminToken(t, app)

	base := time.Date(2026, 3, 1, 6, 0, 0, 0, time.UTC)
	t0 := base
	t1 := base.Add(5 * time.Minute)  // placed
	t2 := base.Add(8 * time.Minute)  // confirmed
	t3 := base.Add(12 * time.Minute) // preparing
	t4 := base.Add(20 * time.Minute) // out_for_delivery
	t5 := base.Add(40 * time.Minute) // delivered
	tmFormat := func(at time.Time) string { return at.UTC().Format(time.RFC3339) }
	tmPtr := func(at time.Time) *string {
		value := tmFormat(at)
		return &value
	}

	histPending := []m7HistoryFixture{{ToStatus: "pending_payment", CreatedAt: t0}}
	histPlaced := append(append([]m7HistoryFixture{}, histPending...), m7HistoryFixture{
		FromStatus: m6StringPtr("pending_payment"), ToStatus: "placed", CreatedAt: t1,
	})
	histConfirmed := append(append([]m7HistoryFixture{}, histPlaced...), m7HistoryFixture{
		FromStatus: m6StringPtr("placed"), ToStatus: "confirmed", CreatedAt: t2,
	})
	histPreparing := append(append([]m7HistoryFixture{}, histConfirmed...), m7HistoryFixture{
		FromStatus: m6StringPtr("confirmed"), ToStatus: "preparing", CreatedAt: t3,
	})
	histOut := append(append([]m7HistoryFixture{}, histPreparing...), m7HistoryFixture{
		FromStatus: m6StringPtr("preparing"), ToStatus: "out_for_delivery", CreatedAt: t4,
	})
	histDelivered := append(append([]m7HistoryFixture{}, histOut...), m7HistoryFixture{
		FromStatus: m6StringPtr("out_for_delivery"), ToStatus: "delivered", CreatedAt: t5,
	})
	histCancelledPending := append(append([]m7HistoryFixture{}, histPending...), m7HistoryFixture{
		FromStatus: m6StringPtr("pending_payment"), ToStatus: "cancelled", CreatedAt: t1,
	})
	histCancelledPlaced := append(append([]m7HistoryFixture{}, histPlaced...), m7HistoryFixture{
		FromStatus: m6StringPtr("placed"), ToStatus: "cancelled", CreatedAt: t2,
	})
	etaPlaced := t1.Add(45 * time.Minute)

	cases := []struct {
		name            string
		status          string
		placedAt        *time.Time
		confirmedAt     *time.Time
		eta             *time.Time
		deliveredAt     *time.Time
		cancelledAt     *time.Time
		history         []m7HistoryFixture
		wantLabel       string
		wantStepStates  []string
		wantCompletedAt []*time.Time
	}{
		{
			name: "pending_payment", status: "pending_payment",
			history: histPending, wantLabel: "Pending Payment",
			wantStepStates: []string{"pending", "pending", "pending", "pending"},
		},
		{
			name: "placed", status: "placed", placedAt: &t1, eta: &etaPlaced,
			history: histPlaced, wantLabel: "Order Placed",
			wantStepStates: []string{"active", "pending", "pending", "pending"},
		},
		{
			name: "confirmed", status: "confirmed", placedAt: &t1, confirmedAt: &t2, eta: &etaPlaced,
			history: histConfirmed, wantLabel: "Order Placed",
			wantStepStates: []string{"active", "pending", "pending", "pending"},
		},
		{
			name: "preparing", status: "preparing", placedAt: &t1, confirmedAt: &t2, eta: &etaPlaced,
			history: histPreparing, wantLabel: "Preparing",
			wantStepStates:  []string{"done", "active", "pending", "pending"},
			wantCompletedAt: []*time.Time{&t1, nil, nil, nil},
		},
		{
			name: "out_for_delivery", status: "out_for_delivery", placedAt: &t1, confirmedAt: &t2, eta: &etaPlaced,
			history: histOut, wantLabel: "On the Way",
			wantStepStates:  []string{"done", "done", "active", "pending"},
			wantCompletedAt: []*time.Time{&t1, &t3, nil, nil},
		},
		{
			name: "delivered", status: "delivered", placedAt: &t1, confirmedAt: &t2, eta: &etaPlaced, deliveredAt: &t5,
			history: histDelivered, wantLabel: "Delivered",
			wantStepStates:  []string{"done", "done", "done", "done"},
			wantCompletedAt: []*time.Time{&t1, &t3, &t4, &t5},
		},
		{
			name: "cancelled from pending_payment", status: "cancelled", cancelledAt: &t1,
			history: histCancelledPending, wantLabel: "Cancelled",
			wantStepStates: []string{"pending", "pending", "pending", "pending"},
		},
		{
			name: "cancelled after placement", status: "cancelled", placedAt: &t1, eta: &etaPlaced, cancelledAt: &t2,
			history: histCancelledPlaced, wantLabel: "Cancelled",
			wantStepStates:  []string{"done", "pending", "pending", "pending"},
			wantCompletedAt: []*time.Time{&t1, nil, nil, nil},
		},
	}

	keys := []string{"order_placed", "preparing", "on_the_way", "delivered"}
	labels := []string{"Order Placed", "Preparing", "On the Way", "Delivered"}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			order := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
			orderID := uuid.MustParse(order.ID)
			// Pin every status timestamp explicitly; nullable args become nil.
			arg := func(v *time.Time) any {
				if v == nil {
					return nil
				}
				return *v
			}
			m7Exec(t, app, `
				UPDATE orders
				SET status = $2,
				    payment_status = CASE WHEN $2 = 'pending_payment' THEN 'pending' ELSE 'paid' END,
				    placed_at = $3, confirmed_at = $4, estimated_delivery_at = $5,
				    delivered_at = $6, cancelled_at = $7,
				    cancellation_reason = CASE WHEN $2 = 'cancelled' THEN 'because' ELSE NULL END
				WHERE id = $1`,
				orderID, tc.status, arg(tc.placedAt), arg(tc.confirmedAt), arg(tc.eta),
				arg(tc.deliveredAt), arg(tc.cancelledAt),
			)
			history := make([]m7HistoryFixture, len(tc.history))
			copy(history, tc.history)
			for i := range history {
				history[i].ChangedBy = nil
				if history[i].ToStatus == "cancelled" {
					history[i].Note = m6StringPtr("because")
				}
			}
			m7ReplaceHistory(t, app, orderID, history...)

			w := m7TrackingGet(t, app, token, order.ID)
			tracking, _ := m7DecodeTrackingOK(t, "tracking "+tc.name, w)
			m6AssertString(t, "tracking.orderNumber", tracking.OrderNumber, order.OrderNumber)
			m6AssertString(t, "tracking.status", tracking.Status, tc.status)
			m6AssertString(t, "tracking.statusLabel", tracking.StatusLabel, tc.wantLabel)
			if tc.eta == nil {
				m6AssertStringPtr(t, "tracking.estimatedDeliveryAt", tracking.EstimatedDeliveryAt, nil)
			} else {
				m6AssertStringPtr(t, "tracking.estimatedDeliveryAt", tracking.EstimatedDeliveryAt, tmPtr(*tc.eta))
			}

			wantSteps := make([]m7StepWant, 4)
			for i := 0; i < 4; i++ {
				wantSteps[i] = m7StepWant{Key: keys[i], Label: labels[i], State: tc.wantStepStates[i]}
				if tc.wantCompletedAt != nil && tc.wantCompletedAt[i] != nil {
					wantSteps[i].CompletedAt = tmPtr(*tc.wantCompletedAt[i])
				}
			}
			m7AssertSteps(t, "tracking.steps", tracking.Steps, wantSteps)

			if len(tracking.History) != len(history) {
				t.Fatalf("tracking.history len = %d, want %d", len(tracking.History), len(history))
			}
			for i, want := range history {
				got := tracking.History[i]
				if _, err := uuid.Parse(got.ID); err != nil {
					t.Errorf("tracking.history[%d].id = %q, not UUID: %v", i, got.ID, err)
				}
				m6AssertStringPtr(t, "history.fromStatus", got.FromStatus, want.FromStatus)
				m6AssertString(t, "history.toStatus", got.ToStatus, want.ToStatus)
				m6AssertStringPtr(t, "history.note", got.Note, want.Note)
				m6AssertStringPtr(t, "history.changedByUserId", got.ChangedByUserID, nil)
				m6AssertString(t, "history.createdAt", got.CreatedAt, tmFormat(want.CreatedAt))
			}
			// Owner can also address tracking by order number.
			w = m7TrackingGet(t, app, token, order.OrderNumber)
			byNumber, _ := m7DecodeTrackingOK(t, "tracking by number "+tc.name, w)
			m6AssertString(t, "tracking by number status", byNumber.Status, tc.status)
			m6AssertString(t, "tracking by number label", byNumber.StatusLabel, tc.wantLabel)
		})
	}

	// Ownership and unknown references all return the same 404.
	ownerOrder := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
	// Make it a paid order so an admin non-owner would pass the detail rule;
	// tracking is strictly owner-only regardless.
	m7Exec(t, app, `UPDATE orders SET status = 'placed', payment_status = 'paid', placed_at = now() WHERE id = $1`, uuid.MustParse(ownerOrder.ID))
	notOwnerCases := []struct {
		name  string
		token string
		ref   string
	}{
		{"other customer by id", otherToken, ownerOrder.ID},
		{"other customer by number", otherToken, ownerOrder.OrderNumber},
		{"admin non-owner by id", adminToken, ownerOrder.ID},
		{"admin non-owner by number", adminToken, ownerOrder.OrderNumber},
		{"unknown uuid", token, newUUID(t).String()},
		{"unknown number", token, "PZ20990101-001"},
		{"malformed ref", token, "not-a-ref"},
	}
	for _, tc := range notOwnerCases {
		t.Run("denied/"+tc.name, func(t *testing.T) {
			w := m7TrackingGet(t, app, tc.token, tc.ref)
			m7ExpectError(t, tc.name, w, http.StatusNotFound, response.CodeNotFound, "order not found")
		})
	}

	// Ensure an unexpected transition error never leaks through: tracking for
	// an owner still works when there is no history row at all.
	t.Run("owner without history rows", func(t *testing.T) {
		emptyHistoryOrder := m7CreateOrder(t, app, token, m7BaseCheckoutBody())
		m7Exec(t, app, `DELETE FROM order_status_history WHERE order_id = $1`, uuid.MustParse(emptyHistoryOrder.ID))
		w := m7TrackingGet(t, app, token, emptyHistoryOrder.ID)
		tracking, _ := m7DecodeTrackingOK(t, "tracking without history", w)
		if len(tracking.History) != 0 {
			t.Errorf("history len = %d, want 0", len(tracking.History))
		}
		m6AssertString(t, "no history label", tracking.StatusLabel, "Pending Payment")
		m7AssertSteps(t, "no history steps", tracking.Steps, []m7StepWant{
			{Key: "order_placed", Label: "Order Placed", State: "pending"},
			{Key: "preparing", Label: "Preparing", State: "pending"},
			{Key: "on_the_way", Label: "On the Way", State: "pending"},
			{Key: "delivered", Label: "Delivered", State: "pending"},
		})
	})
}
