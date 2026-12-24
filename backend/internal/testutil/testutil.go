// Package testutil provides shared helpers for integration tests. Every
// helper refuses to touch a database whose name does not end in _test and
// requires a dedicated (non-zero) Redis database index.
package testutil

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
)

const (
	defaultTestDatabaseURL = "postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo_test?sslmode=disable"
	defaultTestRedisURL    = "redis://localhost:6379/15"
)

var (
	dotEnvOnce sync.Once
	quietLog   = slog.New(slog.NewJSONHandler(io.Discard, nil))
)

// TestConfig builds a valid development/test configuration against the test
// database and test Redis database. It loads backend/.env once if present
// (without overriding process env) and always forces the test targets.
func TestConfig(t *testing.T) *config.Config {
	t.Helper()
	loadDotEnvOnce()

	databaseURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if databaseURL == "" {
		databaseURL = defaultTestDatabaseURL
	}
	if err := ValidateTestDatabaseURL(databaseURL); err != nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	redisURL := strings.TrimSpace(os.Getenv("TEST_REDIS_URL"))
	if redisURL == "" {
		redisURL = defaultTestRedisURL
	}
	if err := ValidateTestRedisURL(redisURL); err != nil {
		t.Fatalf("invalid TEST_REDIS_URL: %v", err)
	}

	base := baseEnv()
	base["DATABASE_URL"] = databaseURL
	base["TEST_DATABASE_URL"] = databaseURL
	base["REDIS_URL"] = redisURL
	base["TEST_REDIS_URL"] = redisURL

	cfg, err := config.Parse(func(key string) string {
		switch key {
		case "APP_ENV":
			return config.EnvDevelopment
		case "GIN_MODE":
			return "test"
		case "AUTO_MIGRATE":
			return "false"
		case "DATABASE_URL", "TEST_DATABASE_URL":
			return databaseURL
		case "REDIS_URL", "TEST_REDIS_URL":
			return redisURL
		case "SMOKE_EMAIL", "SMOKE_PASSWORD":
			return ""
		}
		if v, ok := os.LookupEnv(key); ok && v != "" {
			return v
		}
		return base[key]
	})
	if err != nil {
		t.Fatalf("parse test config: %v", err)
	}
	return cfg
}

// ValidateTestDatabaseURL rejects any database name not ending in _test.
func ValidateTestDatabaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("database url scheme must be postgres or postgresql")
	}
	if u.Host == "" {
		return fmt.Errorf("database url host is required")
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return fmt.Errorf("database name is required")
	}
	if !strings.HasSuffix(name, "_test") || len(name) <= len("_test") {
		return fmt.Errorf("refusing to use database %q: test database name must end with _test", name)
	}
	return nil
}

// ValidateTestRedisURL requires a Redis URL selecting a dedicated database
// index greater than zero so tests can flush it safely.
func ValidateTestRedisURL(raw string) error {
	opts, err := redis.ParseURL(raw)
	if err != nil {
		return fmt.Errorf("parse redis url: %w", err)
	}
	if opts.DB <= 0 {
		return fmt.Errorf("refusing to use Redis DB %d: test Redis URL must select a database index greater than 0", opts.DB)
	}
	return nil
}

// NewPool connects to the test database and closes the pool on test cleanup.
func NewPool(t *testing.T, cfg *config.Config) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := database.NewPool(ctx, cfg, quietLog)
	if err != nil {
		t.Fatalf("connect to test database (is PostgreSQL running?): %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// NewTestRedis connects to the dedicated test Redis database and closes the
// client on test cleanup.
func NewTestRedis(t *testing.T, cfg *config.Config) *redis.Client {
	t.Helper()
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		t.Fatalf("parse test Redis URL: %v", err)
	}
	opts.DialTimeout = 2 * time.Second
	opts.ReadTimeout = 2 * time.Second
	opts.WriteTimeout = 2 * time.Second
	opts.MaxRetries = 1
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		t.Fatalf("connect to test Redis (start it with `docker compose up -d redis`): %v", err)
	}
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// FlushRedis clears the dedicated test Redis database.
func FlushRedis(t *testing.T, rdb *redis.Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush test Redis: %v", err)
	}
}

// ResetSchema drops and recreates the public schema in the test database.
func ResetSchema(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset test schema: %v", err)
	}
}

// ResetAndMigrate resets the schema and applies all embedded migrations.
func ResetAndMigrate(t *testing.T, cfg *config.Config, pool *pgxpool.Pool) {
	t.Helper()
	ResetSchema(t, pool)
	if err := database.Up(cfg.DatabaseURL); err != nil {
		t.Fatalf("apply test migrations: %v", err)
	}
}

// TruncateAll empties every application table (except schema_migrations) in
// the test database. Useful for tests that want a clean slate without
// recreating the schema.
func TruncateAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := pool.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatalf("scan table name: %v", err)
		}
		tables = append(tables, pgx.Identifier{name}.Sanitize())
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}
	if len(tables) == 0 {
		return
	}
	statement := "TRUNCATE TABLE " + strings.Join(tables, ", ") + " RESTART IDENTITY CASCADE"
	if _, err := pool.Exec(ctx, statement); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func loadDotEnvOnce() {
	dotEnvOnce.Do(func() {
		root, err := backendRoot()
		if err != nil {
			return
		}
		_ = godotenv.Load(filepath.Join(root, ".env"))
	})
}

func backendRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}

func baseEnv() map[string]string {
	return map[string]string{
		"APP_ENV":                          config.EnvDevelopment,
		"LOG_LEVEL":                        "info",
		"GIN_MODE":                         "test",
		"SITE_URL":                         "http://localhost:3000",
		"PORT":                             "8080",
		"HTTP_READ_TIMEOUT":                "10s",
		"HTTP_WRITE_TIMEOUT":               "20s",
		"HTTP_IDLE_TIMEOUT":                "60s",
		"HTTP_MAX_BODY_BYTES":              "6291456",
		"DB_MAX_CONNS":                     "10",
		"DB_MIN_CONNS":                     "1",
		"DB_CONN_MAX_LIFETIME":             "30m",
		"DB_SLOW_QUERY_MS":                 "500",
		"AUTO_MIGRATE":                     "false",
		"JWT_SECRET":                       "test-jwt-secret-test-jwt-secret-test-jwt-secret",
		"JWT_ACCESS_TTL":                   "15m",
		"REFRESH_TOKEN_TTL_REMEMBER":       "720h",
		"REFRESH_TOKEN_TTL_DEFAULT":        "168h",
		"COOKIE_SECURE":                    "false",
		"COOKIE_DOMAIN":                    "",
		"COOKIE_SAME_SITE":                 "lax",
		"OTP_TTL":                          "10m",
		"OTP_MAX_ATTEMPTS":                 "5",
		"OTP_RESEND_COOLDOWN":              "60s",
		"OTP_RESEND_WINDOW":                "1h",
		"OTP_MAX_RESENDS_PER_WINDOW":       "5",
		"PASSWORD_RESET_TTL":               "1h",
		"CORS_ALLOWED_ORIGINS":             "http://localhost:3000",
		"TRUSTED_PROXIES":                  "",
		"METRICS_ENABLED":                  "false",
		"METRICS_TOKEN":                    "",
		"REDIS_PASSWORD":                   "",
		"REDIS_DIAL_TIMEOUT":               "2s",
		"RATE_LIMIT_ENABLED":               "true",
		"RATE_LIMIT_RPM":                   "120",
		"RATE_LIMIT_LOGIN_IP_RPM":          "10",
		"RATE_LIMIT_LOGIN_EMAIL_RPM":       "5",
		"RATE_LIMIT_REGISTER_IP_PER_HOUR":  "5",
		"RATE_LIMIT_FORGOT_EMAIL_PER_HOUR": "3",
		"RATE_LIMIT_RESEND_EMAIL_PER_HOUR": "5",
		"RATE_LIMIT_VERIFY_IP_RPM":         "10",
		"RATE_LIMIT_CONTACT_RPM":           "5",
		"RATE_LIMIT_CART_USER_RPM":         "60",
		"AVATAR_KEYS":                      "neutral-default,male-default,female-default",
		"EMAIL_DRIVER":                     "log",
		"EMAIL_FROM":                       "Pizzaiolo <no-reply@pizzaiolo.local>",
		"EMAIL_REPLY_TO":                   "hello@pizzaiolo.com",
		"RESEND_API_KEY":                   "",
		"SMTP_HOST":                        "",
		"SMTP_PORT":                        "587",
		"SMTP_USERNAME":                    "",
		"SMTP_PASSWORD":                    "",
		"SMTP_TLS":                         "starttls",
		"PAYMENT_PROVIDER":                 "mock",
		"MOCK_PUBLIC_KEY_ID":               "mock_public_key",
		"MOCK_WEBHOOK_SECRET":              "test-mock-webhook-secret-123456",
		"SEED_DEMO_DATA":                   "false",
		"ADMIN_EMAIL":                      "admin@pizzaiolo.local",
		"ADMIN_PASSWORD":                   "test-admin-password",
		"SMOKE_EMAIL":                      "",
		"SMOKE_PASSWORD":                   "",
		"SCHEDULE_ENFORCEMENT":             "false",
		"SMOKE_BASE_URL":                   "http://localhost:8080",
	}
}
