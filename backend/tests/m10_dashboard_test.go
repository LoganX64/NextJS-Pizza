package tests

import (
	"net/http"
	"testing"
	"time"
)

func TestM10DashboardStatsRangesRevenueAndTopProducts(t *testing.T) {
	app := m8NewApp(t)
	_, userToken := m7NewUser(t, app, "m10-dashboard@example.com")
	adminToken := m7AdminToken(t, app)

	now := time.Now()
	// A: today paid.
	orderA, _, _ := m8PaidOrder(t, app, userToken)
	// B: 6 IST days ago -> included in 7d/30d, not today.
	orderB, _, _ := m8PaidOrder(t, app, userToken)
	m10SetOrderPlacedAt(t, app, orderB.ID, m10ISTDay(t, now, -6))
	// C: 7 IST days ago -> excluded from 7d, included in 30d.
	orderC, _, _ := m8PaidOrder(t, app, userToken)
	m10SetOrderPlacedAt(t, app, orderC.ID, m10ISTDay(t, now, -7))
	// D: 30 IST days ago -> excluded from all ranges.
	orderD, _, _ := m8PaidOrder(t, app, userToken)
	m10SetOrderPlacedAt(t, app, orderD.ID, m10ISTDay(t, now, -30))
	// E: unpaid pending_payment today -> excluded from paid metrics.
	checkout, _, _ := m7CheckoutOK(t, app, userToken, m7BaseCheckoutBody())
	if checkout.Order.Status != "pending_payment" {
		t.Fatalf("pending checkout status = %q, want pending_payment", checkout.Order.Status)
	}
	// F: today paid and fully refunded.
	orderF, _, _ := m8PaidOrder(t, app, userToken)
	refundF := m8AdminRefundOK(t, app, adminToken, orderF.ID, map[string]any{})
	if refundF.AmountPaise != orderF.TotalPaise {
		t.Fatalf("full refund amount = %d, want %d", refundF.AmountPaise, orderF.TotalPaise)
	}
	// G: today paid then raw-cancelled (still counted in ordersCount/revenue;
	// excluded from topProducts).
	orderG, _, _ := m8PaidOrder(t, app, userToken)
	m10SetOrderStatusRaw(t, app, orderG.ID, "cancelled")

	// Contact inbox: only status='new' counts, all-time.
	m10InsertContactMessage(t, app, "new")
	m10InsertContactMessage(t, app, "new")
	m10InsertContactMessage(t, app, "read")
	m10InsertContactMessage(t, app, "closed")

	// Backdate the contact rows far in the past to prove the metric is not
	// range-filtered.
	m7Exec(t, app, `UPDATE contact_messages SET created_at = $1`, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))

	// Default range = today.
	today := m10DecodeData[m10Dashboard](t, "dashboard default today", m10DashboardGet(t, app, adminToken, ""), http.StatusOK)
	if today.Range != "today" {
		t.Errorf("default range = %q, want today", today.Range)
	}
	wantTodayRevenue := orderA.TotalPaise + orderG.TotalPaise
	wantTodayCount := 3
	if today.OrdersCount != wantTodayCount || today.RevenuePaise != wantTodayRevenue {
		t.Errorf("today orders=%d revenue=%d, want %d/%d", today.OrdersCount, today.RevenuePaise, wantTodayCount, wantTodayRevenue)
	}
	wantAOV := (wantTodayRevenue + int64(wantTodayCount)/2) / int64(wantTodayCount)
	if today.AverageOrderValuePaise != wantAOV {
		t.Errorf("today AOV = %d, want %d", today.AverageOrderValuePaise, wantAOV)
	}
	if today.StatusCounts["placed"] != 2 || today.StatusCounts["cancelled"] != 1 || len(today.StatusCounts) != 2 {
		t.Errorf("today statusCounts = %v, want placed=2 cancelled=1", today.StatusCounts)
	}
	if today.PaymentStatusCounts["paid"] != 2 || today.PaymentStatusCounts["refunded"] != 1 || len(today.PaymentStatusCounts) != 2 {
		t.Errorf("today paymentStatusCounts = %v, want paid=2 refunded=1", today.PaymentStatusCounts)
	}
	if today.NewContactMessages != 2 {
		t.Errorf("newContactMessages = %d, want 2", today.NewContactMessages)
	}
	if len(today.TopProducts) != 1 {
		t.Fatalf("today topProducts = %+v, want 1 entry", today.TopProducts)
	}
	top := today.TopProducts[0]
	if top.Slug != "pepsi" || top.Name == "" || top.ProductID == nil || *top.ProductID == "" {
		t.Errorf("today topProduct = %+v, want persisted pepsi product", top)
	}
	if top.Quantity != 2 {
		t.Errorf("today topProduct quantity = %d, want 2 (cancelled order excluded)", top.Quantity)
	}
	if top.RevenuePaise <= 0 {
		t.Errorf("today topProduct revenue = %d, want > 0", top.RevenuePaise)
	}

	// 7d includes B.
	week := m10DecodeData[m10Dashboard](t, "dashboard 7d", m10DashboardGet(t, app, adminToken, "range=7d"), http.StatusOK)
	wantWeekRevenue := wantTodayRevenue + orderB.TotalPaise
	if week.Range != "7d" || week.OrdersCount != 4 || week.RevenuePaise != wantWeekRevenue {
		t.Errorf("7d range=%q orders=%d revenue=%d, want 7d/4/%d", week.Range, week.OrdersCount, week.RevenuePaise, wantWeekRevenue)
	}
	if week.NewContactMessages != 2 {
		t.Errorf("7d newContactMessages = %d, want 2", week.NewContactMessages)
	}
	if len(week.TopProducts) != 1 || week.TopProducts[0].Quantity != 3 {
		t.Errorf("7d topProducts = %+v, want pepsi qty 3", week.TopProducts)
	}

	// 30d includes C but not D (30 days ago).
	month := m10DecodeData[m10Dashboard](t, "dashboard 30d", m10DashboardGet(t, app, adminToken, "range=30d"), http.StatusOK)
	wantMonthRevenue := wantWeekRevenue + orderC.TotalPaise
	if month.Range != "30d" || month.OrdersCount != 5 || month.RevenuePaise != wantMonthRevenue {
		t.Errorf("30d range=%q orders=%d revenue=%d, want 30d/5/%d", month.Range, month.OrdersCount, month.RevenuePaise, wantMonthRevenue)
	}
	if len(month.TopProducts) != 1 || month.TopProducts[0].Quantity != 4 {
		t.Errorf("30d topProducts = %+v, want pepsi qty 4", month.TopProducts)
	}
	_ = orderD

	// Invalid range.
	w := m10DashboardGet(t, app, adminToken, "range=year")
	m7ExpectValidationError(t, "dashboard invalid range", w, "range|must be one of today, 7d, 30d")
}

func TestM10DashboardEmptyData(t *testing.T) {
	app := m8NewApp(t)
	adminToken := m7AdminToken(t, app)
	stats := m10DecodeData[m10Dashboard](t, "empty dashboard", m10DashboardGet(t, app, adminToken, "range=30d"), http.StatusOK)
	if stats.Range != "30d" || stats.OrdersCount != 0 || stats.RevenuePaise != 0 || stats.AverageOrderValuePaise != 0 {
		t.Errorf("empty dashboard totals = %+v, want zeros", stats)
	}
	if stats.StatusCounts == nil || stats.PaymentStatusCounts == nil {
		t.Errorf("empty dashboard counts must be empty objects, got status=%v payment=%v", stats.StatusCounts, stats.PaymentStatusCounts)
	}
	if stats.TopProducts == nil || len(stats.TopProducts) != 0 {
		t.Errorf("empty dashboard topProducts = %#v, want empty array", stats.TopProducts)
	}
	if stats.NewContactMessages != 0 {
		t.Errorf("empty newContactMessages = %d, want 0", stats.NewContactMessages)
	}
}
