package tests

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
)

func TestM2SeedWithoutDemoDataAndGuards(t *testing.T) {
	cfg, pool := m2Setup(t)
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	cfg.AppEnv = config.EnvDevelopment
	cfg.AdminEmail = "admin@pizzaiolo.local"
	cfg.AdminPassword = "test-admin-password"
	cfg.SmokeEmail = ""
	cfg.SmokePassword = ""
	cfg.SeedDemoData = false

	assertSeedCounts := func(step string, wantUsers int64) {
		t.Helper()
		counts := map[string]int64{
			"products": 26, "categories": 7, "toppings": 3, "sizes": 3, "crusts": 2,
			"restaurants": 1, "opening_hours": 7, "product_toppings": 0,
			"users": wantUsers, "orders": 0, "order_items": 0, "order_status_history": 0,
			"payments": 0, "refunds": 0, "carts": 0,
		}
		for table, want := range counts {
			if got := tableCount(t, pool, table); got != want {
				t.Errorf("%s: %s count = %d, want %d", step, table, got, want)
			}
		}
	}

	// Guard checks happen before any database writes.
	guardCases := []struct {
		name   string
		mutate func(*config.Config)
		want   string
	}{
		{
			name:   "missing admin email",
			mutate: func(c *config.Config) { c.AdminEmail = "" },
			want:   "ADMIN_EMAIL",
		},
		{
			name:   "blank admin email",
			mutate: func(c *config.Config) { c.AdminEmail = "   " },
			want:   "ADMIN_EMAIL",
		},
		{
			name:   "missing admin password",
			mutate: func(c *config.Config) { c.AdminPassword = "" },
			want:   "ADMIN_PASSWORD",
		},
		{
			name:   "smoke email without password",
			mutate: func(c *config.Config) { c.SmokeEmail = "smoke@pizzaiolo.local"; c.SmokePassword = "" },
			want:   "SMOKE_EMAIL and SMOKE_PASSWORD must be set together",
		},
		{
			name:   "smoke password without email",
			mutate: func(c *config.Config) { c.SmokeEmail = ""; c.SmokePassword = "smoke-password-123" },
			want:   "SMOKE_EMAIL and SMOKE_PASSWORD must be set together",
		},
	}
	for _, tc := range guardCases {
		t.Run(tc.name, func(t *testing.T) {
			c := *cfg
			tc.mutate(&c)
			result, err := seed.Run(ctx, pool, &c, logger)
			if err == nil {
				t.Fatalf("seed.Run succeeded, want error containing %q", tc.want)
			}
			if result != nil {
				t.Errorf("seed.Run result = %+v, want nil on error", result)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("seed.Run error = %q, want substring %q", err, tc.want)
			}
		})
	}

	if result, err := seed.Run(ctx, nil, cfg, logger); err == nil || result != nil || !strings.Contains(err.Error(), "nil database pool") {
		t.Errorf("seed.Run(nil pool) = (%+v, %v), want nil result and nil database pool error", result, err)
	}
	if result, err := seed.Run(ctx, pool, nil, logger); err == nil || result != nil || !strings.Contains(err.Error(), "nil config") {
		t.Errorf("seed.Run(nil config) = (%+v, %v), want nil result and nil config error", result, err)
	}

	// No writes happened during validation failures.
	if got := tableCount(t, pool, "users"); got != 0 {
		t.Errorf("users after rejected seed runs = %d, want 0", got)
	}
	if got := tableCount(t, pool, "products"); got != 0 {
		t.Errorf("products after rejected seed runs = %d, want 0", got)
	}

	// Development seed without demo data or smoke account creates only the
	// catalog and the bootstrap admin.
	result, err := seed.Run(ctx, pool, cfg, logger)
	if err != nil {
		t.Fatalf("seed.Run first run: %v", err)
	}
	if !result.AdminCreated || result.SmokeEnsured {
		t.Errorf("AdminCreated=%t SmokeEnsured=%t, want true/false", result.AdminCreated, result.SmokeEnsured)
	}
	if result.DemoCustomerID.String() != "00000000-0000-0000-0000-000000000000" || result.DemoOrdersCreated != 0 || result.DemoOrdersSkipped != 0 {
		t.Errorf("demo fields without SEED_DEMO_DATA: customer=%s created=%d skipped=%d",
			result.DemoCustomerID, result.DemoOrdersCreated, result.DemoOrdersSkipped)
	}
	if result.Products != 26 || result.Categories != 7 || result.Toppings != 3 || result.Sizes != 3 || result.Crusts != 2 || result.OpeningHours != 7 {
		t.Errorf("result counts = %+v", result)
	}
	if result.CatalogVersion != 1 {
		t.Errorf("CatalogVersion = %d, want 1", result.CatalogVersion)
	}
	assertSeedCounts("first run", 1)

	q := sqlc.New(pool)
	admin, err := q.GetUserByEmail(ctx, cfg.AdminEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(admin): %v", err)
	}
	if admin.Role != "admin" || admin.FullName != "Pizzaiolo Admin" || !admin.EmailVerifiedAt.Valid {
		t.Errorf("unexpected admin: role=%q name=%q verified=%t", admin.Role, admin.FullName, admin.EmailVerifiedAt.Valid)
	}
	adminHash := admin.PasswordHash
	if got := queryInt(t, pool, `SELECT count(*) FROM users WHERE email = $1`, seed.DemoCustomerEmail); got != 0 {
		t.Errorf("demo customer rows without demo data = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM users WHERE email = $1`, "smoke@pizzaiolo.local"); got != 0 {
		t.Errorf("smoke customer rows without smoke config = %d, want 0", got)
	}

	// Re-running with a different ADMIN_PASSWORD must not overwrite the admin.
	cfg.AdminPassword = "different-admin-password"
	var logBuf bytes.Buffer
	warnLogger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	second, err := seed.Run(ctx, pool, cfg, warnLogger)
	if err != nil {
		t.Fatalf("seed.Run second run: %v", err)
	}
	if second.AdminCreated || second.SmokeEnsured || second.DemoOrdersCreated != 0 || second.DemoOrdersSkipped != 0 {
		t.Errorf("second run flags = %+v, want all false/zero", second)
	}
	if second.RestaurantID != result.RestaurantID || second.CatalogVersion != 1 {
		t.Errorf("second run restaurant=%s catalogVersion=%d, want %s/1", second.RestaurantID, second.CatalogVersion, result.RestaurantID)
	}
	assertSeedCounts("second run", 1)
	if !strings.Contains(logBuf.String(), "admin user already exists; leaving role and password unchanged") {
		t.Errorf("second run logs missing admin warning: %s", logBuf.String())
	}
	adminAfter, err := q.GetUserByEmail(ctx, cfg.AdminEmail)
	if err != nil {
		t.Fatalf("GetUserByEmail(admin after second run): %v", err)
	}
	if adminAfter.ID != admin.ID || adminAfter.PasswordHash != adminHash || adminAfter.Role != "admin" {
		t.Errorf("existing admin modified on re-seed: id=%s hashUnchanged=%t role=%q", adminAfter.ID, adminAfter.PasswordHash == adminHash, adminAfter.Role)
	}
	if ok, err := auth.VerifyPassword("test-admin-password", adminAfter.PasswordHash); err != nil || !ok {
		t.Errorf("original admin password no longer verifies: ok=%t err=%v", ok, err)
	}
	if ok, err := auth.VerifyPassword("different-admin-password", adminAfter.PasswordHash); err != nil || ok {
		t.Errorf("changed admin password should not verify: ok=%t err=%v", ok, err)
	}

	// Production guards: demo data and smoke credentials are refused even
	// though config.Load would normally reject them first.
	prodCases := []struct {
		name   string
		mutate func(*config.Config)
		want   string
	}{
		{
			name:   "demo data in production",
			mutate: func(c *config.Config) { c.SeedDemoData = true },
			want:   "demo data is not allowed",
		},
		{
			name: "smoke credentials in production",
			mutate: func(c *config.Config) {
				c.SmokeEmail = "smoke@pizzaiolo.local"
				c.SmokePassword = "smoke-password-123"
			},
			want: "smoke customer is not allowed",
		},
		{
			name:   "smoke email only in production",
			mutate: func(c *config.Config) { c.SmokeEmail = "smoke@pizzaiolo.local" },
			want:   "smoke customer is not allowed",
		},
		{
			name:   "smoke password only in production",
			mutate: func(c *config.Config) { c.SmokePassword = "smoke-password-123" },
			want:   "smoke customer is not allowed",
		},
		{
			name: "demo and smoke in production",
			mutate: func(c *config.Config) {
				c.SeedDemoData = true
				c.SmokeEmail = "smoke@pizzaiolo.local"
				c.SmokePassword = "smoke-password-123"
			},
			want: "demo data is not allowed",
		},
	}
	for _, tc := range prodCases {
		t.Run(tc.name, func(t *testing.T) {
			c := *cfg
			c.AppEnv = config.EnvProduction
			c.SeedDemoData = false
			c.SmokeEmail = ""
			c.SmokePassword = ""
			tc.mutate(&c)
			res, err := seed.Run(ctx, pool, &c, logger)
			if err == nil || res != nil {
				t.Fatalf("seed.Run(production) = (%+v, %v), want nil result and error", res, err)
			}
			if !strings.Contains(err.Error(), "APP_ENV=production") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("seed.Run(production) error = %q, want production guard for %q", err, tc.want)
			}
		})
	}
	// Rejected production runs must not modify any rows.
	assertSeedCounts("after production guards", 1)
	if got := queryInt(t, pool, `SELECT count(*) FROM orders`); got != 0 {
		t.Errorf("orders after production guards = %d, want 0", got)
	}

	// A plain production seed (no demo data, no smoke account) is allowed.
	prodCfg, prodPool := m2Setup(t)
	prodCfg.AppEnv = config.EnvProduction
	prodCfg.AdminEmail = "prod-admin@example.com"
	prodCfg.AdminPassword = "prod-admin-password"
	prodCfg.SeedDemoData = false
	prodCfg.SmokeEmail = ""
	prodCfg.SmokePassword = ""

	prodResult, err := seed.Run(ctx, prodPool, prodCfg, logger)
	if err != nil {
		t.Fatalf("seed.Run(production, no demo/smoke): %v", err)
	}
	if !prodResult.AdminCreated || prodResult.SmokeEnsured || prodResult.DemoOrdersCreated != 0 || prodResult.DemoOrdersSkipped != 0 {
		t.Errorf("production result = %+v, want admin created only", prodResult)
	}
	if prodResult.Products != 26 || prodResult.CatalogVersion != 1 {
		t.Errorf("production catalog = products:%d version:%d, want 26/1", prodResult.Products, prodResult.CatalogVersion)
	}
	if got := tableCount(t, prodPool, "users"); got != 1 {
		t.Errorf("production users = %d, want 1", got)
	}
	if got := tableCount(t, prodPool, "orders"); got != 0 {
		t.Errorf("production orders = %d, want 0", got)
	}
	if got := tableCount(t, prodPool, "products"); got != 26 {
		t.Errorf("production products = %d, want 26", got)
	}
	prodQ := sqlc.New(prodPool)
	prodAdmin, err := prodQ.GetUserByEmail(ctx, "prod-admin@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail(prod admin): %v", err)
	}
	if prodAdmin.Role != "admin" || !prodAdmin.EmailVerifiedAt.Valid {
		t.Errorf("production admin role=%q verified=%t", prodAdmin.Role, prodAdmin.EmailVerifiedAt.Valid)
	}
	if ok, err := auth.VerifyPassword("prod-admin-password", prodAdmin.PasswordHash); err != nil || !ok {
		t.Errorf("production admin password does not verify: ok=%t err=%v", ok, err)
	}
	if got := queryInt(t, prodPool, `SELECT count(*) FROM users WHERE email = $1`, seed.DemoCustomerEmail); got != 0 {
		t.Errorf("production demo customer rows = %d, want 0", got)
	}
}
