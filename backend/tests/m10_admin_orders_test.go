package tests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestM10AdminOrdersListFiltersPaginationAndDetail(t *testing.T) {
	app := m8NewApp(t)
	user1, token1 := m7NewUser(t, app, "m10-orders-alice@example.com")
	user2, token2 := m7NewUser(t, app, "m10-orders-bob@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	m7Exec(t, app, `UPDATE users SET full_name = 'Alice Kulkarni', phone = '9876501234' WHERE id = $1`, user1)
	m7Exec(t, app, `UPDATE users SET full_name = 'Bob Verma', phone = NULL WHERE id = $1`, user2)

	order1, payment1, _ := m8PaidOrder(t, app, token1)
	order2, _, _ := m8PaidOrder(t, app, token1)
	order3, _, _ := m8PaidOrder(t, app, token2)

	// Unpaid pending_payment order must never appear in admin lists.
	pending, _, _ := m7CheckoutOK(t, app, token1, m7BaseCheckoutBody())
	if pending.Order.Status != "pending_payment" {
		t.Fatalf("pending checkout status = %q", pending.Order.Status)
	}

	// Fixed IST calendar-day boundaries for deterministic date filter tests.
	m10SetOrderPlacedAt(t, app, order2.ID, time.Date(2026, 1, 10, 18, 30, 0, 0, time.UTC)) // 2026-01-11 00:00 IST
	m10SetOrderPlacedAt(t, app, order1.ID, time.Date(2026, 1, 11, 18, 29, 0, 0, time.UTC)) // 2026-01-11 23:59 IST
	m10SetOrderPlacedAt(t, app, order3.ID, time.Date(2026, 1, 11, 18, 30, 0, 0, time.UTC)) // 2026-01-12 00:00 IST

	// Partial refund order2 -> partially_refunded.
	m8AdminRefundOK(t, app, adminToken, order2.ID, map[string]any{"amountPaise": 100})

	// Default list: all three paid orders, newest first, pending excluded.
	w := m10OrdersGet(t, app, adminToken, nil)
	items, meta := m10DecodeList[m10AdminOrderSummary](t, "admin orders default", w)
	if len(items) != 3 || meta.Page != 1 || meta.Limit != 20 || meta.Total != 3 || meta.TotalPages != 1 {
		t.Fatalf("admin orders default = %d items meta=%+v, want 3", len(items), meta)
	}
	if items[0].ID != order3.ID || items[1].ID != order1.ID || items[2].ID != order2.ID {
		t.Errorf("admin orders order = %s,%s,%s, want newest first %s,%s,%s",
			items[0].ID, items[1].ID, items[2].ID, order3.ID, order1.ID, order2.ID)
	}
	for _, item := range items {
		if item.ID == pending.Order.ID {
			t.Fatalf("unpaid pending_payment order appeared in admin list")
		}
	}
	first := items[0]
	if first.Customer.ID != user2.String() || first.Customer.FullName != "Bob Verma" ||
		first.Customer.Email != "m10-orders-bob@example.com" || first.Customer.Phone != nil {
		t.Errorf("order3 customer = %+v, want Bob with nil phone", first.Customer)
	}
	if first.TotalPaise != order3.TotalPaise || first.Status != "placed" || first.PaymentStatus != "paid" {
		t.Errorf("order3 summary = %+v", first)
	}
	if first.ItemCount < 1 || len(first.ItemsPreview) < 1 || first.Currency != "INR" {
		t.Errorf("order3 summary items/currency = %+v", first)
	}
	if items[1].Customer.ID != user1.String() || items[1].Customer.Phone == nil || *items[1].Customer.Phone != "9876501234" {
		t.Errorf("order1 customer = %+v, want Alice with phone", items[1].Customer)
	}
	if items[2].PaymentStatus != "partially_refunded" {
		t.Errorf("order2 paymentStatus = %q, want partially_refunded", items[2].PaymentStatus)
	}

	// Status filters: paid-only always; active = placed/confirmed/preparing/out_for_delivery.
	m7Exec(t, app, `UPDATE orders SET status = 'confirmed' WHERE id = $1`, m8ParseUUID(t, "order3 id", order3.ID))
	for _, tc := range []struct {
		label string
		q     urlValues
		want  int
	}{
		{"all", urlValues{"status": "all"}, 3},
		{"active", urlValues{"status": "active"}, 3},
		{"placed", urlValues{"status": "placed"}, 2},
		{"confirmed", urlValues{"status": "confirmed"}, 1},
		{"cancelled", urlValues{"status": "cancelled"}, 0},
		{"pending_payment never shows", urlValues{"status": "pending_payment"}, 0},
		{"paid", urlValues{"paymentStatus": "paid"}, 2},
		{"partially refunded", urlValues{"paymentStatus": "partially_refunded"}, 1},
		{"refunded", urlValues{"paymentStatus": "refunded"}, 0},
	} {
		got, gotMeta := m10DecodeList[m10AdminOrderSummary](t, "admin orders "+tc.label, m10OrdersGet(t, app, adminToken, tc.q))
		if len(got) != tc.want || int(gotMeta.Total) != tc.want {
			t.Errorf("admin orders %s = %d items total=%d, want %d", tc.label, len(got), gotMeta.Total, tc.want)
		}
	}

	// Search q: case-insensitive substring over order number, customer name/email/phone.
	orderPrefix := strings.ToUpper(order1.OrderNumber)
	for _, tc := range []struct {
		label string
		q     urlValues
		want  int
		check func(ids []string) bool
	}{
		{"order number case-insensitive", urlValues{"q": "  " + strings.ToLower(orderPrefix) + " "}, 1, func(ids []string) bool { return ids[0] == order1.ID }},
		{"customer name", urlValues{"q": "alice"}, 2, nil},
		{"customer last name", urlValues{"q": "KULKARNI"}, 2, nil},
		{"customer email", urlValues{"q": "orders-bob@"}, 1, func(ids []string) bool { return ids[0] == order3.ID }},
		{"customer phone", urlValues{"q": "987650"}, 2, nil},
		{"no match", urlValues{"q": "zzzz-no-match"}, 0, nil},
	} {
		got, gotMeta := m10DecodeList[m10AdminOrderSummary](t, "admin orders q "+tc.label, m10OrdersGet(t, app, adminToken, tc.q))
		if len(got) != tc.want || int(gotMeta.Total) != tc.want {
			t.Errorf("admin orders q %s = %d items total=%d, want %d", tc.label, len(got), gotMeta.Total, tc.want)
			continue
		}
		if tc.check != nil {
			ids := make([]string, len(got))
			for i, item := range got {
				ids[i] = item.ID
			}
			if !tc.check(ids) {
				t.Errorf("admin orders q %s ids = %v, unexpected match", tc.label, ids)
			}
		}
	}

	// Inclusive IST calendar dates on placed_at.
	for _, tc := range []struct {
		label string
		q     urlValues
		ids   []string
	}{
		{"exact day inclusive", urlValues{"from": "2026-01-11", "to": "2026-01-11"}, []string{order1.ID, order2.ID}},
		{"from only", urlValues{"from": "2026-01-12"}, []string{order3.ID}},
		{"to only", urlValues{"to": "2026-01-11"}, []string{order1.ID, order2.ID}},
		{"range", urlValues{"from": "2026-01-10", "to": "2026-01-12"}, []string{order3.ID, order1.ID, order2.ID}},
		{"before all", urlValues{"to": "2026-01-10"}, nil},
	} {
		got, _ := m10DecodeList[m10AdminOrderSummary](t, "admin orders dates "+tc.label, m10OrdersGet(t, app, adminToken, tc.q))
		if len(got) != len(tc.ids) {
			t.Errorf("admin orders %s = %d items, want %d", tc.label, len(got), len(tc.ids))
			continue
		}
		for i, want := range tc.ids {
			if got[i].ID != want {
				t.Errorf("admin orders %s[%d] = %s, want %s", tc.label, i, got[i].ID, want)
			}
		}
	}

	// Pagination.
	page1, page1Meta := m10DecodeList[m10AdminOrderSummary](t, "admin orders page 1", m10OrdersGet(t, app, adminToken, urlValues{"limit": "2", "page": "1"}))
	if len(page1) != 2 || page1Meta.Total != 3 || page1Meta.TotalPages != 2 || page1Meta.Limit != 2 || page1Meta.Page != 1 {
		t.Fatalf("admin orders page1 = %d meta=%+v", len(page1), page1Meta)
	}
	page2, page2Meta := m10DecodeList[m10AdminOrderSummary](t, "admin orders page 2", m10OrdersGet(t, app, adminToken, urlValues{"limit": "2", "page": "2"}))
	if len(page2) != 1 || page2Meta.Total != 3 || page2Meta.TotalPages != 2 || page2Meta.Page != 2 {
		t.Fatalf("admin orders page2 = %d meta=%+v", len(page2), page2Meta)
	}
	if page1[0].ID != order3.ID || page1[1].ID != order1.ID || page2[0].ID != order2.ID {
		t.Errorf("admin orders paging = %s,%s / %s", page1[0].ID, page1[1].ID, page2[0].ID)
	}

	// Detail: full order + customer + payments.
	detail := m10DecodeData[m10AdminOrderDetail](t, "admin order detail", m10OrderDetailGet(t, app, adminToken, order1.ID), http.StatusOK)
	if detail.ID != order1.ID || detail.OrderNumber != order1.OrderNumber || detail.Status != "placed" ||
		detail.TotalPaise != order1.TotalPaise || len(detail.Items) != len(order1.Items) {
		t.Errorf("admin order detail mismatch: %+v vs order1=%+v", detail, order1)
	}
	if detail.Customer.ID != user1.String() || detail.Customer.FullName != "Alice Kulkarni" ||
		detail.Customer.Email != "m10-orders-alice@example.com" || detail.Customer.Phone == nil || *detail.Customer.Phone != "9876501234" {
		t.Errorf("admin order detail customer = %+v", detail.Customer)
	}
	if len(detail.Payments) != 1 || detail.Payments[0].ID != payment1.ID || detail.Payments[0].AmountPaise != payment1.AmountPaise {
		t.Errorf("admin order detail payments = %+v, want payment %s", detail.Payments, payment1.ID)
	}
	if len(detail.StatusHistory) == 0 {
		t.Errorf("admin order detail statusHistory is empty")
	}

	// Detail 404: unpaid pending_payment, malformed id, unknown id.
	for _, tc := range []struct{ label, id string }{
		{"pending payment", pending.Order.ID},
		{"malformed", "not-a-uuid"},
		{"unknown", uuid.NewString()},
	} {
		w := m10OrderDetailGet(t, app, adminToken, tc.id)
		m8ExpectNotFound(t, "admin order detail "+tc.label, w, "order not found")
	}

	// Validation errors on list.
	for _, tc := range []struct {
		label string
		query urlValues
		want  string
	}{
		{"status", urlValues{"status": "shipped"}, "status|must be one of all, active, pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled"},
		{"paymentStatus", urlValues{"paymentStatus": "bogus"}, "paymentStatus|must be one of pending, authorized, paid, failed, refunded, partially_refunded"},
		{"q short", urlValues{"q": " a "}, "q|must be at least 2 characters"},
		{"q long", urlValues{"q": strings.Repeat("a", 121)}, "q|must be at most 120 characters"},
		{"from bad", urlValues{"from": "2026-1-1"}, "from|must be a date (YYYY-MM-DD)"},
		{"to bad", urlValues{"to": "nope"}, "to|must be a date (YYYY-MM-DD)"},
		{"from after to", urlValues{"from": "2026-01-13", "to": "2026-01-12"}, "from|must not be after to"},
		{"page zero", urlValues{"page": "0"}, "page|must be at least 1"},
		{"page nan", urlValues{"page": "abc"}, "page|must be an integer"},
		{"limit zero", urlValues{"limit": "0"}, "limit|must be between 1 and 100"},
		{"limit big", urlValues{"limit": "101"}, "limit|must be between 1 and 100"},
		{"limit nan", urlValues{"limit": "abc"}, "limit|must be an integer"},
	} {
		w := m10OrdersGet(t, app, adminToken, tc.query)
		m7ExpectValidationError(t, "admin orders "+tc.label, w, tc.want)
	}

	_ = adminID
}
