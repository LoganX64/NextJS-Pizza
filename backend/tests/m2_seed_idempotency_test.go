package tests

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
	"github.com/LoganX64/NextJS-Pizza/backend/seeds"
)

func TestM2SeedCatalogAndAccountsIdempotent(t *testing.T) {
	cfg, pool := m2Setup(t)
	ctx := context.Background()

	cfg.AppEnv = config.EnvDevelopment
	cfg.AdminEmail = "admin@pizzaiolo.local"
	cfg.AdminPassword = "test-admin-password"
	cfg.SeedDemoData = false
	cfg.SmokeEmail = "smoke@pizzaiolo.local"
	cfg.SmokePassword = "smoke-password-123"

	catalog, err := seed.ParseCatalog(seeds.CatalogJSON)
	if err != nil {
		t.Fatalf("ParseCatalog(embedded): %v", err)
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	result, err := seed.Run(ctx, pool, cfg, logger)
	if err != nil {
		t.Fatalf("seed.Run first run: %v", err)
	}
	if result.RestaurantID == uuid.Nil || result.RestaurantID.Version() != 7 {
		t.Errorf("restaurant id = %s, want UUID v7", result.RestaurantID)
	}
	if result.CatalogVersion != 1 {
		t.Errorf("result.CatalogVersion = %d, want 1", result.CatalogVersion)
	}
	if result.Products != 26 || result.Categories != 7 || result.Toppings != 3 || result.Sizes != 3 || result.Crusts != 2 || result.OpeningHours != 7 {
		t.Errorf("result counts = products:%d categories:%d toppings:%d sizes:%d crusts:%d hours:%d",
			result.Products, result.Categories, result.Toppings, result.Sizes, result.Crusts, result.OpeningHours)
	}
	if !result.AdminCreated || !result.SmokeEnsured {
		t.Errorf("AdminCreated=%t SmokeEnsured=%t, want true/true", result.AdminCreated, result.SmokeEnsured)
	}
	if result.DemoCustomerID != uuid.Nil || result.DemoOrdersCreated != 0 || result.DemoOrdersSkipped != 0 {
		t.Errorf("demo data created without SEED_DEMO_DATA: customer=%s created=%d skipped=%d",
			result.DemoCustomerID, result.DemoOrdersCreated, result.DemoOrdersSkipped)
	}

	tableCounts := map[string]int64{
		"products": 26, "categories": 7, "toppings": 3, "sizes": 3, "crusts": 2,
		"restaurants": 1, "opening_hours": 7, "product_toppings": 0, "product_categories": 12,
		"users": 2, "orders": 0, "order_items": 0, "order_status_history": 0, "payments": 0,
		"carts": 0, "refunds": 0,
	}
	assertCounts := func(step string) {
		t.Helper()
		for table, want := range tableCounts {
			if got := tableCount(t, pool, table); got != want {
				t.Errorf("%s: %s count = %d, want %d", step, table, got, want)
			}
		}
	}
	assertCounts("first run")

	q := sqlc.New(pool)
	dbProducts, _, restaurant := assertSeededCatalog(t, ctx, pool, q, catalog)
	if restaurant.ID != result.RestaurantID {
		t.Errorf("GetRestaurant id = %s, want result id %s", restaurant.ID, result.RestaurantID)
	}

	admin, err := q.GetUserByEmail(ctx, cfg.AdminEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(admin): %v", err)
	}
	if admin.ID.Version() != 7 || admin.Role != "admin" || admin.FullName != "Pizzaiolo Admin" || !admin.EmailVerifiedAt.Valid || admin.IsBlocked {
		t.Errorf("unexpected admin user: id=%s role=%q name=%q verified=%t blocked=%t",
			admin.ID, admin.Role, admin.FullName, admin.EmailVerifiedAt.Valid, admin.IsBlocked)
	}
	if !strings.HasPrefix(admin.PasswordHash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("admin password hash is not the expected Argon2id PHC string: %q", admin.PasswordHash)
	}
	if ok, err := auth.VerifyPassword(cfg.AdminPassword, admin.PasswordHash); err != nil || !ok {
		t.Errorf("admin password does not verify: ok=%t err=%v", ok, err)
	}

	smoke, err := q.GetUserByEmail(ctx, cfg.SmokeEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(smoke): %v", err)
	}
	if smoke.ID.Version() != 7 || smoke.Role != "customer" || smoke.FullName != "Smoke Test Customer" || !smoke.EmailVerifiedAt.Valid || smoke.IsBlocked {
		t.Errorf("unexpected smoke customer: id=%s role=%q name=%q verified=%t blocked=%t",
			smoke.ID, smoke.Role, smoke.FullName, smoke.EmailVerifiedAt.Valid, smoke.IsBlocked)
	}
	if ok, err := auth.VerifyPassword(cfg.SmokePassword, smoke.PasswordHash); err != nil || !ok {
		t.Errorf("smoke password does not verify: ok=%t err=%v", ok, err)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM users WHERE email = $1`, seed.DemoCustomerEmail); got != 0 {
		t.Errorf("demo customer exists without SEED_DEMO_DATA")
	}

	adminHash := admin.PasswordHash
	smokeHash := smoke.PasswordHash
	productIDsBefore := make(map[string]uuid.UUID, len(dbProducts))
	for slug, p := range dbProducts {
		productIDsBefore[slug] = p.ID
	}
	catsBefore, err := q.ListAllCategories(ctx)
	if err != nil {
		t.Fatalf("ListAllCategories: %v", err)
	}
	categoryIDsBefore := make(map[string]uuid.UUID, len(catsBefore))
	for _, c := range catsBefore {
		categoryIDsBefore[c.Slug] = c.ID
	}

	// Second run: change attempted admin password, change smoke password, and
	// clear the smoke email verification to prove it is restored.
	logBuf.Reset()
	cfg.AdminPassword = "changed-admin-password-999"
	cfg.SmokePassword = "new-smoke-password-456"
	mustExec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, smoke.ID)

	second, err := seed.Run(ctx, pool, cfg, logger)
	if err != nil {
		t.Fatalf("seed.Run second run: %v", err)
	}
	if second.RestaurantID != result.RestaurantID || second.CatalogVersion != 1 {
		t.Errorf("second run restaurant=%s catalogVersion=%d, want %s / 1", second.RestaurantID, second.CatalogVersion, result.RestaurantID)
	}
	if second.Products != 26 || second.Categories != 7 || second.Toppings != 3 || second.Sizes != 3 || second.Crusts != 2 || second.OpeningHours != 7 {
		t.Errorf("second run result counts = %+v", second)
	}
	if second.AdminCreated || !second.SmokeEnsured || second.DemoCustomerID != uuid.Nil || second.DemoOrdersCreated != 0 || second.DemoOrdersSkipped != 0 {
		t.Errorf("second run result flags = %+v", second)
	}
	assertCounts("second run")

	if logs := logBuf.String(); !strings.Contains(logs, "admin user already exists; leaving role and password unchanged") {
		t.Errorf("second run logs missing existing-admin warning: %s", logs)
	}

	adminAfter, err := q.GetUserByEmail(ctx, cfg.AdminEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(admin after second run): %v", err)
	}
	if adminAfter.ID != admin.ID || adminAfter.PasswordHash != adminHash || adminAfter.Role != "admin" || adminAfter.FullName != "Pizzaiolo Admin" {
		t.Errorf("existing admin was modified by re-seed: id=%s hashUnchanged=%t role=%q name=%q",
			adminAfter.ID, adminAfter.PasswordHash == adminHash, adminAfter.Role, adminAfter.FullName)
	}
	if ok, err := auth.VerifyPassword("test-admin-password", adminAfter.PasswordHash); err != nil || !ok {
		t.Errorf("original admin password no longer verifies: ok=%t err=%v", ok, err)
	}
	if ok, err := auth.VerifyPassword(cfg.AdminPassword, adminAfter.PasswordHash); err != nil || ok {
		t.Errorf("changed admin password should not verify: ok=%t err=%v", ok, err)
	}

	smokeAfter, err := q.GetUserByEmail(ctx, cfg.SmokeEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(smoke after second run): %v", err)
	}
	if smokeAfter.ID != smoke.ID || smokeAfter.Role != "customer" || smokeAfter.FullName != "Smoke Test Customer" || !smokeAfter.EmailVerifiedAt.Valid {
		t.Errorf("smoke customer changed unexpectedly: id=%s role=%q name=%q verified=%t",
			smokeAfter.ID, smokeAfter.Role, smokeAfter.FullName, smokeAfter.EmailVerifiedAt.Valid)
	}
	if smokeAfter.PasswordHash == smokeHash {
		t.Errorf("smoke password hash was not updated on re-seed")
	}
	if ok, err := auth.VerifyPassword("smoke-password-123", smokeAfter.PasswordHash); err != nil || ok {
		t.Errorf("old smoke password should not verify: ok=%t err=%v", ok, err)
	}
	if ok, err := auth.VerifyPassword(cfg.SmokePassword, smokeAfter.PasswordHash); err != nil || !ok {
		t.Errorf("new smoke password does not verify: ok=%t err=%v", ok, err)
	}

	// Catalog IDs and catalog_version are stable across re-seeds.
	productsAfter, err := q.ListCatalogProducts(ctx)
	if err != nil {
		t.Fatalf("ListCatalogProducts after second run: %v", err)
	}
	if len(productsAfter) != 26 {
		t.Fatalf("products after second run = %d, want 26", len(productsAfter))
	}
	for _, p := range productsAfter {
		if before, ok := productIDsBefore[p.Slug]; !ok || before != p.ID {
			t.Errorf("product %q id changed across seed runs: before=%s after=%s", p.Slug, before, p.ID)
		}
	}
	catsAfter, err := q.ListAllCategories(ctx)
	if err != nil {
		t.Fatalf("ListAllCategories after second run: %v", err)
	}
	for _, c := range catsAfter {
		if before, ok := categoryIDsBefore[c.Slug]; !ok || before != c.ID {
			t.Errorf("category %q id changed across seed runs: before=%s after=%s", c.Slug, before, c.ID)
		}
	}
	restaurantAfter, err := q.GetRestaurant(ctx)
	if err != nil {
		t.Fatalf("GetRestaurant after second run: %v", err)
	}
	if restaurantAfter.ID != result.RestaurantID || restaurantAfter.CatalogVersion != 1 {
		t.Errorf("restaurant after second run: id=%s catalogVersion=%d, want %s / 1", restaurantAfter.ID, restaurantAfter.CatalogVersion, result.RestaurantID)
	}
}
