package tests

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

func TestM2SeedDemoOrders(t *testing.T) {
	cfg, pool := m2Setup(t)
	ctx := context.Background()

	cfg.AppEnv = config.EnvDevelopment
	cfg.AdminEmail = "admin@pizzaiolo.local"
	cfg.AdminPassword = "test-admin-password"
	cfg.SeedDemoData = true
	cfg.SmokeEmail = ""
	cfg.SmokePassword = ""

	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("ParseCatalog(embedded): %v", err)
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	result, err := seed.Run(ctx, pool, cfg, logger)
	if err != nil {
		t.Fatalf("seed.Run first run: %v", err)
	}
	if result.DemoCustomerID == uuid.Nil || result.DemoCustomerID.Version() != 7 {
		t.Errorf("demo customer id = %s, want UUID v7", result.DemoCustomerID)
	}
	if result.DemoOrdersCreated != 3 || result.DemoOrdersSkipped != 0 {
		t.Errorf("demo orders created=%d skipped=%d, want 3/0", result.DemoOrdersCreated, result.DemoOrdersSkipped)
	}
	if !result.AdminCreated || result.SmokeEnsured || result.CatalogVersion != 1 || result.RestaurantID == uuid.Nil {
		t.Errorf("unexpected first-run result: %+v", result)
	}

	counts := map[string]int64{
		"products": 26, "categories": 7, "toppings": 3, "sizes": 3, "crusts": 2,
		"restaurants": 1, "opening_hours": 7, "product_toppings": 0, "product_categories": 12,
		"users": 2, "orders": 3, "order_items": 4, "order_status_history": 14,
		"payments": 3, "refunds": 0, "carts": 0,
	}
	assertDemoCounts := func(step string) {
		t.Helper()
		for table, want := range counts {
			if got := tableCount(t, pool, table); got != want {
				t.Errorf("%s: %s count = %d, want %d", step, table, got, want)
			}
		}
	}
	assertDemoCounts("first run")

	q := sqlc.New(pool)
	dbProducts, toppingBySlug, _ := assertSeededCatalog(t, ctx, pool, q, catalog)

	demo, err := q.GetUserByEmail(ctx, seed.DemoCustomerEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(demo): %v", err)
	}
	if demo.ID != result.DemoCustomerID || demo.ID.Version() != 7 || demo.Role != "customer" ||
		demo.FullName != "Demo Customer" || !demo.EmailVerifiedAt.Valid || demo.IsBlocked {
		t.Errorf("unexpected demo customer: id=%s role=%q name=%q verified=%t blocked=%t",
			demo.ID, demo.Role, demo.FullName, demo.EmailVerifiedAt.Valid, demo.IsBlocked)
	}
	if !strings.HasPrefix(demo.PasswordHash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("demo customer hash is not Argon2id PHC: %q", demo.PasswordHash)
	}

	type demoItemSpec struct {
		slug, name, category  string
		isVeg                 *bool
		sizeSlug, sizeLabel   string
		sizeDelta             int64
		crustSlug, crustLabel string
		crustDelta            int64
		base, unit, line      int64
		qty                   int32
		toppingSlugs          []string
	}
	type demoOrderSpec struct {
		number, status            string
		subtotal, delivery, total int64
		placedUTC, confirmedUTC   time.Time
		deliveredUTC              *time.Time
		items                     []demoItemSpec
		history                   []string
	}
	atUTC := func(y int, m time.Month, d, h, mi int) time.Time {
		return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
	}
	delivered1 := atUTC(2026, 11, 25, 8, 35)
	delivered2 := atUTC(2026, 11, 28, 14, 45)
	deliveredHistory := []string{
		"->placed", "placed->confirmed", "confirmed->preparing",
		"preparing->out_for_delivery", "out_for_delivery->delivered",
	}
	activeHistory := deliveredHistory[:4]
	specs := []demoOrderSpec{
		{
			number: "PZ20261125-001", status: "delivered",
			subtotal: 39900, delivery: 4900, total: 44800,
			placedUTC: atUTC(2026, 11, 25, 7, 42), confirmedUTC: atUTC(2026, 11, 25, 7, 47), deliveredUTC: &delivered1,
			items: []demoItemSpec{{
				slug: "pepperoni", name: "Pepperoni Pizza", category: "pizza", isVeg: boolPointer(false),
				sizeSlug: "small", sizeLabel: "Small", crustSlug: "thin", crustLabel: "Thin",
				base: 39900, unit: 39900, line: 39900, qty: 1,
			}},
			history: deliveredHistory,
		},
		{
			number: "PZ20261128-002", status: "delivered",
			subtotal: 49900, delivery: 0, total: 49900,
			placedUTC: atUTC(2026, 11, 28, 13, 50), confirmedUTC: atUTC(2026, 11, 28, 13, 55), deliveredUTC: &delivered2,
			items: []demoItemSpec{{
				slug: "margherita", name: "Margherita Pizza", category: "pizza", isVeg: boolPointer(true),
				sizeSlug: "large", sizeLabel: "Large", sizeDelta: 20000,
				crustSlug: "thin", crustLabel: "Thin",
				base: 29900, unit: 49900, line: 49900, qty: 1,
			}},
			history: deliveredHistory,
		},
		{
			number: "PZ20261201-001", status: "out_for_delivery",
			subtotal: 55900, delivery: 0, total: 55900,
			placedUTC: atUTC(2026, 12, 1, 7, 15), confirmedUTC: atUTC(2026, 12, 1, 7, 20),
			items: []demoItemSpec{
				{
					slug: "farmhouse", name: "Farmhouse Pizza", category: "pizza", isVeg: boolPointer(true),
					sizeSlug: "medium", sizeLabel: "Medium", sizeDelta: 10000,
					crustSlug: "thin", crustLabel: "Thin",
					base: 34900, unit: 49900, line: 49900, qty: 1, toppingSlugs: []string{"cheese"},
				},
				{
					slug: "pepsi", name: "Pepsi", category: "beverage",
					base: 6000, unit: 6000, line: 6000, qty: 1,
				},
			},
			history: activeHistory,
		},
	}

	orderIDs := make(map[string]uuid.UUID, len(specs))
	for _, want := range specs {
		order, err := q.GetOrderByNumber(ctx, want.number)
		if err != nil {
			t.Fatalf("GetOrderByNumber(%q): %v", want.number, err)
		}
		orderIDs[want.number] = order.ID
		if order.ID.Version() != 7 {
			t.Errorf("order %q id %s is not UUID v7", want.number, order.ID)
		}
		if order.UserID != result.DemoCustomerID {
			t.Errorf("order %q user_id = %s, want demo customer %s", want.number, order.UserID, result.DemoCustomerID)
		}
		if order.Status != want.status || order.PaymentStatus != "paid" || order.PaymentMethod != "online" || order.Currency != "INR" {
			t.Errorf("order %q status/payment = %q/%q/%q/%q", want.number, order.Status, order.PaymentStatus, order.PaymentMethod, order.Currency)
		}
		if order.SubtotalPaise != want.subtotal || order.DeliveryFeePaise != want.delivery || order.DiscountPaise != 0 ||
			order.TaxPaise != 0 || order.TotalPaise != want.total {
			t.Errorf("order %q totals = sub:%d fee:%d disc:%d tax:%d total:%d, want %d/%d/0/0/%d",
				want.number, order.SubtotalPaise, order.DeliveryFeePaise, order.DiscountPaise, order.TaxPaise, order.TotalPaise,
				want.subtotal, want.delivery, want.total)
		}
		if !order.PlacedAt.Valid || !order.PlacedAt.Time.Equal(want.placedUTC) {
			t.Errorf("order %q placed_at = %+v, want %s", want.number, order.PlacedAt, want.placedUTC)
		}
		if !order.ConfirmedAt.Valid || !order.ConfirmedAt.Time.Equal(want.confirmedUTC) {
			t.Errorf("order %q confirmed_at = %+v, want %s", want.number, order.ConfirmedAt, want.confirmedUTC)
		}
		if !order.EstimatedDeliveryAt.Valid || !order.EstimatedDeliveryAt.Time.Equal(want.placedUTC.Add(45*time.Minute)) {
			t.Errorf("order %q estimated_delivery_at = %+v, want placed+45m %s", want.number, order.EstimatedDeliveryAt, want.placedUTC.Add(45*time.Minute))
		}
		if want.deliveredUTC == nil {
			if order.DeliveredAt.Valid {
				t.Errorf("order %q delivered_at should be NULL, got %s", want.number, order.DeliveredAt.Time)
			}
		} else if !order.DeliveredAt.Valid || !order.DeliveredAt.Time.Equal(*want.deliveredUTC) {
			t.Errorf("order %q delivered_at = %+v, want %s", want.number, order.DeliveredAt, *want.deliveredUTC)
		}
		if order.CancelledAt.Valid {
			t.Errorf("order %q should not be canceled", want.number)
		}

		var addr struct {
			RecipientName string `json:"recipientName"`
			Phone         string `json:"phone"`
			Line1         string `json:"line1"`
			City          string `json:"city"`
			State         string `json:"state"`
			PostalCode    string `json:"postalCode"`
			Country       string `json:"country"`
		}
		if err := json.Unmarshal(order.AddressSnapshot, &addr); err != nil {
			t.Fatalf("unmarshal order %q address_snapshot: %v", want.number, err)
		}
		if addr.RecipientName != "Demo Customer" || addr.Phone != "+91 9800 098 998" ||
			addr.Line1 != "12 Silco Street, Sector 21" || addr.City != "New Delhi" ||
			addr.State != "New Delhi" || addr.PostalCode != "110001" || addr.Country != "IN" {
			t.Errorf("order %q address snapshot = %+v", want.number, addr)
		}

		items, err := q.ListOrderItemsByOrder(ctx, order.ID)
		if err != nil {
			t.Fatalf("ListOrderItemsByOrder(%q): %v", want.number, err)
		}
		if len(items) != len(want.items) {
			t.Errorf("order %q items = %d, want %d", want.number, len(items), len(want.items))
		}
		itemsBySlug := make(map[string]sqlc.OrderItem, len(items))
		for _, item := range items {
			itemsBySlug[item.ProductSlug] = item
		}
		for _, wi := range want.items {
			item, ok := itemsBySlug[wi.slug]
			if !ok {
				t.Errorf("order %q missing item %q", want.number, wi.slug)
				continue
			}
			dbp, ok := dbProducts[wi.slug]
			if !ok {
				t.Errorf("order %q item %q is not a seeded product", want.number, wi.slug)
				continue
			}
			if !item.ProductID.Valid || item.ProductID.UUID != dbp.ID {
				t.Errorf("order %q item %q product_id = %+v, want %s", want.number, wi.slug, item.ProductID, dbp.ID)
			}
			if item.NameSnapshot != wi.name || item.ImageSnapshot != dbp.ImageUrl || item.CategorySnapshot != wi.category {
				t.Errorf("order %q item %q snapshots = %q/%q/%q", want.number, wi.slug, item.NameSnapshot, item.ImageSnapshot, item.CategorySnapshot)
			}
			if !matchBoolPtr(item.IsVegSnapshot, wi.isVeg) {
				t.Errorf("order %q item %q is_veg_snapshot = %+v, want %v", want.number, wi.slug, item.IsVegSnapshot, wi.isVeg)
			}
			if wi.sizeSlug == "" {
				if item.SizeSlug.Valid || item.SizeLabel.Valid || item.SizeDeltaPaise != 0 {
					t.Errorf("order %q item %q should have no size snapshot", want.number, wi.slug)
				}
			} else if !item.SizeSlug.Valid || item.SizeSlug.String != wi.sizeSlug || !item.SizeLabel.Valid ||
				item.SizeLabel.String != wi.sizeLabel || item.SizeDeltaPaise != wi.sizeDelta {
				t.Errorf("order %q item %q size snapshot = %+v/%+v/%d", want.number, wi.slug, item.SizeSlug, item.SizeLabel, item.SizeDeltaPaise)
			}
			if wi.crustSlug == "" {
				if item.CrustSlug.Valid || item.CrustLabel.Valid || item.CrustDeltaPaise != 0 {
					t.Errorf("order %q item %q should have no crust snapshot", want.number, wi.slug)
				}
			} else if !item.CrustSlug.Valid || item.CrustSlug.String != wi.crustSlug || !item.CrustLabel.Valid ||
				item.CrustLabel.String != wi.crustLabel || item.CrustDeltaPaise != wi.crustDelta {
				t.Errorf("order %q item %q crust snapshot = %+v/%+v/%d", want.number, wi.slug, item.CrustSlug, item.CrustLabel, item.CrustDeltaPaise)
			}
			if item.BasePricePaise != wi.base || item.UnitPricePaise != wi.unit || item.LineTotalPaise != wi.line || item.Quantity != wi.qty {
				t.Errorf("order %q item %q pricing = base:%d unit:%d line:%d qty:%d, want %d/%d/%d/%d",
					want.number, wi.slug, item.BasePricePaise, item.UnitPricePaise, item.LineTotalPaise, item.Quantity,
					wi.base, wi.unit, wi.line, wi.qty)
			}

			var snaps []struct {
				ID         uuid.UUID `json:"id"`
				Slug       string    `json:"slug"`
				Name       string    `json:"name"`
				PricePaise int64     `json:"pricePaise"`
				IsVeg      *bool     `json:"isVeg"`
			}
			if err := json.Unmarshal(item.ToppingsSnapshot, &snaps); err != nil {
				t.Errorf("order %q item %q toppings_snapshot: %v", want.number, wi.slug, err)
				continue
			}
			if len(snaps) != len(wi.toppingSlugs) {
				t.Errorf("order %q item %q topping snapshots = %d, want %d", want.number, wi.slug, len(snaps), len(wi.toppingSlugs))
				continue
			}
			for i, slug := range wi.toppingSlugs {
				if snaps[i].Slug != slug {
					t.Errorf("order %q item %q topping[%d] = %q, want %q", want.number, wi.slug, i, snaps[i].Slug, slug)
				}
			}
			if wi.slug == "farmhouse" {
				cheese := toppingBySlug["cheese"]
				if snaps[0].ID != cheese.ID || snaps[0].Name != "Cheese" || snaps[0].PricePaise != 5000 ||
					snaps[0].IsVeg == nil || !*snaps[0].IsVeg {
					t.Errorf("farmhouse topping snapshot = %+v, want cheese %s", snaps[0], cheese.ID)
				}
			}
			lowerSlug := strings.ToLower(item.ProductSlug)
			if strings.Contains(lowerSlug, "garlic") || strings.Contains(lowerSlug, "coke") {
				t.Errorf("demo order %q contains non-menu item %q", want.number, item.ProductSlug)
			}
		}

		payments, err := q.ListPaymentsByOrder(ctx, order.ID)
		if err != nil {
			t.Fatalf("ListPaymentsByOrder(%q): %v", want.number, err)
		}
		if len(payments) != 1 {
			t.Errorf("order %q payments = %d, want 1", want.number, len(payments))
		} else {
			pay := payments[0]
			if pay.OrderID != order.ID || pay.Provider != "mock" || pay.Status != "captured" ||
				pay.AmountPaise != want.total || pay.Currency != "INR" {
				t.Errorf("order %q payment = order:%s provider:%q status:%q amount:%d currency:%q",
					want.number, pay.OrderID, pay.Provider, pay.Status, pay.AmountPaise, pay.Currency)
			}
			if !pay.Method.Valid || pay.Method.String != "online" {
				t.Errorf("order %q payment method = %+v, want online", want.number, pay.Method)
			}
			if !pay.ProviderOrderID.Valid || pay.ProviderOrderID.String != "mock_order_"+pay.ID.String() {
				t.Errorf("order %q provider_order_id = %+v, want mock_order_%s", want.number, pay.ProviderOrderID, pay.ID)
			}
			if !pay.ProviderPaymentID.Valid || !strings.HasPrefix(pay.ProviderPaymentID.String, "mock_pay_") {
				t.Errorf("order %q provider_payment_id = %+v, want mock_pay_*", want.number, pay.ProviderPaymentID)
			}
			if !pay.ProviderSignature.Valid || pay.ProviderSignature.String != "seeded" {
				t.Errorf("order %q provider_signature = %+v, want seeded", want.number, pay.ProviderSignature)
			}
			var raw map[string]any
			if err := json.Unmarshal(pay.RawResponse, &raw); err != nil {
				t.Errorf("order %q raw_response: %v", want.number, err)
			} else if raw["seeded"] != true || raw["orderNumber"] != want.number {
				t.Errorf("order %q raw_response = %v", want.number, raw)
			}
		}

		history, err := q.ListOrderStatusHistoryByOrder(ctx, order.ID)
		if err != nil {
			t.Fatalf("ListOrderStatusHistoryByOrder(%q): %v", want.number, err)
		}
		if len(history) != len(want.history) {
			t.Errorf("order %q history rows = %d, want %d", want.number, len(history), len(want.history))
		}
		gotPairs := make(map[string]int, len(history))
		for _, h := range history {
			from := ""
			if h.FromStatus.Valid {
				from = h.FromStatus.String
			}
			gotPairs[from+"->"+h.ToStatus]++
			if h.ChangedByUserID.Valid {
				t.Errorf("order %q history changed_by_user_id should be NULL", want.number)
			}
		}
		for _, pair := range want.history {
			if gotPairs[pair] != 1 {
				t.Errorf("order %q history pair %q count = %d, want 1", want.number, pair, gotPairs[pair])
			}
			delete(gotPairs, pair)
		}
		if len(gotPairs) != 0 {
			t.Errorf("order %q unexpected history pairs: %v", want.number, gotPairs)
		}
	}

	if got := queryInt(t, pool, `SELECT count(*) FROM orders WHERE user_id IS NULL`); got != 0 {
		t.Errorf("orders with NULL user_id = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM order_items WHERE product_slug IN ('garlic-bread', 'coke')`); got != 0 {
		t.Errorf("order_items with non-menu products = %d, want 0", got)
	}

	// Re-running skips every demo order, keeps the demo customer password and
	// IDs stable, and re-verifies the customer without duplicating rows.
	demoHash := demo.PasswordHash
	mustExec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, demo.ID)

	second, err := seed.Run(ctx, pool, cfg, logger)
	if err != nil {
		t.Fatalf("seed.Run second run: %v", err)
	}
	if second.DemoCustomerID != result.DemoCustomerID || second.DemoOrdersCreated != 0 ||
		second.DemoOrdersSkipped != 3 || second.AdminCreated {
		t.Errorf("second run result = %+v", second)
	}
	assertDemoCounts("second run")

	demoAfter, err := q.GetUserByEmail(ctx, seed.DemoCustomerEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(demo after second run): %v", err)
	}
	if demoAfter.ID != demo.ID || demoAfter.PasswordHash != demoHash || !demoAfter.EmailVerifiedAt.Valid {
		t.Errorf("demo customer changed on re-seed: id=%s hashUnchanged=%t verified=%t",
			demoAfter.ID, demoAfter.PasswordHash == demoHash, demoAfter.EmailVerifiedAt.Valid)
	}
	for number, beforeID := range orderIDs {
		order, err := q.GetOrderByNumber(ctx, number)
		if err != nil {
			t.Errorf("GetOrderByNumber(%q) after second run: %v", number, err)
			continue
		}
		if order.ID != beforeID {
			t.Errorf("demo order %q id changed: before=%s after=%s", number, beforeID, order.ID)
		}
	}
}
