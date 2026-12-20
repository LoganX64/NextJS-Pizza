package tests

import (
	"errors"
	"testing"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
)

func TestM2MigrationLifecycle(t *testing.T) {
	cfg, pool := m2Setup(t)

	latest, err := database.LatestMigrationVersion()
	if err != nil {
		t.Fatalf("LatestMigrationVersion: %v", err)
	}
	if latest != 6 {
		t.Fatalf("LatestMigrationVersion = %d, want 6", latest)
	}
	version, dirty, err := database.Version(cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("Version after up: %v", err)
	}
	if version != latest || dirty {
		t.Fatalf("version=%d dirty=%t, want %d false", version, dirty, latest)
	}

	expectedTables := []string{
		"users", "refresh_tokens", "email_otp_codes", "auth_action_tokens", "oauth_accounts",
		"addresses", "restaurants", "opening_hours",
		"categories", "products", "product_categories", "sizes", "crusts", "toppings", "product_toppings",
		"carts", "cart_items", "cart_item_toppings", "orders", "order_number_counters",
		"order_items", "order_status_history", "payments", "refunds",
		"contact_messages", "audit_logs",
	}
	assertTablesExist := func(t *testing.T, want bool) {
		t.Helper()
		for _, table := range expectedTables {
			got := queryInt(t, pool, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, table)
			if want && got != 1 {
				t.Errorf("table %s missing", table)
			}
			if !want && got != 0 {
				t.Errorf("table %s still exists after rollback", table)
			}
		}
	}
	assertTablesExist(t, true)
	if got := queryInt(t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'`); got != int64(len(expectedTables)) {
		t.Errorf("public application tables = %d, want %d", got, len(expectedTables))
	}

	for _, ext := range []string{"citext", "pg_trgm"} {
		if got := queryInt(t, pool, `SELECT count(*) FROM pg_extension WHERE extname = $1`, ext); got != 1 {
			t.Errorf("extension %s not installed", ext)
		}
	}

	expectedIndexes := []string{
		"idx_addresses_one_default_per_user",
		"idx_products_unique_popular_rank",
		"idx_products_unique_recommendation_rank",
		"idx_products_name_trgm",
		"idx_products_description_trgm",
		"idx_orders_user_idempotency_key",
		"idx_payments_provider_payment_id",
		"idx_refresh_tokens_family_id",
		"idx_contact_messages_status_created",
		"idx_audit_logs_created_at",
	}
	for _, index := range expectedIndexes {
		if got := queryInt(t, pool, `SELECT count(*) FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1`, index); got != 1 {
			t.Errorf("index %s missing", index)
		}
	}

	// UUID primary keys are generated in Go; no table may default an id column.
	if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND column_name = 'id' AND column_default IS NOT NULL`); got != 0 {
		t.Errorf("%d id columns have database defaults, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND column_name = 'id' AND data_type <> 'uuid'`); got != 0 {
		t.Errorf("%d id columns are not UUID, want 0", got)
	}

	// Roll back the last migration only: contact and audit tables disappear.
	if err := database.Down(cfg.DatabaseURL, 1); err != nil {
		t.Fatalf("Down one: %v", err)
	}
	version, dirty, err = database.Version(cfg.DatabaseURL)
	if err != nil || version != latest-1 || dirty {
		t.Fatalf("after one down: version=%d dirty=%t err=%v", version, dirty, err)
	}
	for _, table := range []string{"contact_messages", "audit_logs"} {
		if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = $1`, table); got != 0 {
			t.Errorf("table %s still exists after one down", table)
		}
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'users'`); got != 1 {
		t.Errorf("users table should survive rolling back one migration")
	}
	if err := database.Up(cfg.DatabaseURL); err != nil {
		t.Fatalf("Up after one down: %v", err)
	}
	assertTablesExist(t, true)

	// Roll back all migrations.
	if err := database.Down(cfg.DatabaseURL, 0); err != nil {
		t.Fatalf("Down all: %v", err)
	}
	if _, _, err := database.Version(cfg.DatabaseURL); !errors.Is(err, database.ErrNoMigration) {
		t.Fatalf("Version after down all = %v, want ErrNoMigration", err)
	}
	assertTablesExist(t, false)

	// Rolling back with nothing applied is a no-op.
	if err := database.Down(cfg.DatabaseURL, 1); err != nil {
		t.Fatalf("Down with nothing applied: %v", err)
	}

	// Re-apply everything from scratch.
	if err := database.Up(cfg.DatabaseURL); err != nil {
		t.Fatalf("Up after down all: %v", err)
	}
	version, dirty, err = database.Version(cfg.DatabaseURL)
	if err != nil || version != latest || dirty {
		t.Fatalf("after re-up: version=%d dirty=%t err=%v", version, dirty, err)
	}
	assertTablesExist(t, true)
}
