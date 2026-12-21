package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func minimalEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":        "postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo?sslmode=disable",
		"REDIS_URL":           "redis://localhost:6379/0",
		"JWT_SECRET":          "test-secret-test-secret-test-secret-1234",
		"MOCK_WEBHOOK_SECRET": "test-mock-webhook-secret-1234",
		"ADMIN_EMAIL":         "admin@pizzaiolo.local",
		"ADMIN_PASSWORD":      "test-admin-password",
	}
}

func parseEnvMap(m map[string]string) (*Config, error) {
	return Parse(func(key string) string { return m[key] })
}

func requireProblem(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
}

func TestParseMinimalValid(t *testing.T) {
	cfg, err := parseEnvMap(minimalEnv())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppEnv != EnvDevelopment {
		t.Fatalf("AppEnv = %q, want development", cfg.AppEnv)
	}
	if cfg.Port != 8080 {
		t.Fatalf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.DBSlowQuery != 500*time.Millisecond {
		t.Fatalf("DBSlowQuery = %v, want 500ms", cfg.DBSlowQuery)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("CORSAllowedOrigins = %v", cfg.CORSAllowedOrigins)
	}
	if !cfg.RateLimitEnabled {
		t.Fatal("RateLimitEnabled default should be true")
	}
	if cfg.RateLimitCartUserRPM != 60 {
		t.Fatalf("RateLimitCartUserRPM = %d, want 60", cfg.RateLimitCartUserRPM)
	}
	if cfg.AutoMigrate {
		t.Fatal("AutoMigrate default should be false")
	}
	if cfg.CookieSameSite != "lax" {
		t.Fatalf("CookieSameSite = %q, want lax", cfg.CookieSameSite)
	}
	if cfg.DBMaxConns != 10 || cfg.DBMinConns != 1 {
		t.Fatalf("DB pool defaults = min %d max %d", cfg.DBMinConns, cfg.DBMaxConns)
	}
	if cfg.MetricsEnabled {
		t.Fatal("MetricsEnabled default should be false")
	}
}

func TestParseMissingRequired(t *testing.T) {
	_, err := parseEnvMap(map[string]string{})
	if err == nil {
		t.Fatal("expected error for missing required env")
	}
	for _, key := range []string{
		"DATABASE_URL", "REDIS_URL", "JWT_SECRET", "MOCK_WEBHOOK_SECRET", "ADMIN_EMAIL", "ADMIN_PASSWORD",
	} {
		if !strings.Contains(err.Error(), key+" is required") {
			t.Errorf("error should mention %s is required: %v", key, err)
		}
	}
}

func TestEnvExampleMatchesConfig(t *testing.T) {
	values, err := godotenv.Read(filepath.Join("..", "..", ".env.example"))
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	cfg, err := parseEnvMap(values)
	if err != nil {
		t.Fatalf(".env.example must satisfy config validation: %v", err)
	}
	if cfg.AppEnv != EnvDevelopment {
		t.Fatalf("AppEnv = %q, want development", cfg.AppEnv)
	}
	if cfg.TestDatabaseURL == "" || cfg.TestRedisURL == "" {
		t.Fatal(".env.example should define TEST_DATABASE_URL and TEST_REDIS_URL")
	}
	if cfg.RedisURL != "redis://localhost:6379/0" {
		t.Fatalf("RedisURL = %q", cfg.RedisURL)
	}
	if cfg.MockWebhookSecret == "" || cfg.AdminEmail == "" {
		t.Fatal("expected payment webhook secret and admin email from example")
	}
	if cfg.TrustedProxies != nil {
		t.Fatalf("TRUSTED_PROXIES empty should yield nil, got %v", cfg.TrustedProxies)
	}
}

func TestCORSCannotUseWildcard(t *testing.T) {
	env := minimalEnv()
	env["CORS_ALLOWED_ORIGINS"] = "*"
	_, err := parseEnvMap(env)
	requireProblem(t, err, "wildcard")

	env["CORS_ALLOWED_ORIGINS"] = "https://example.com,*"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "wildcard")
}

func TestCORSValidationAndNormalization(t *testing.T) {
	env := minimalEnv()
	env["CORS_ALLOWED_ORIGINS"] = " HTTPS://App.Example.com , https://app.example.com,http://localhost:3000 "
	cfg, err := parseEnvMap(env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.CORSAllowedOrigins) != 2 {
		t.Fatalf("origins = %v, want 2 deduplicated entries", cfg.CORSAllowedOrigins)
	}
	if cfg.CORSAllowedOrigins[0] != "https://app.example.com" || cfg.CORSAllowedOrigins[1] != "http://localhost:3000" {
		t.Fatalf("origins = %v", cfg.CORSAllowedOrigins)
	}

	for _, bad := range []string{
		"https://example.com/",
		"https://example.com/path",
		"https://example.com?x=1",
		"ftp://example.com",
		"not-a-url",
		"https://a.example.com,,https://b.example.com",
	} {
		env["CORS_ALLOWED_ORIGINS"] = bad
		if _, err := parseEnvMap(env); err == nil {
			t.Errorf("expected error for CORS origin %q", bad)
		}
	}
}

func TestProductionValidationFailsFast(t *testing.T) {
	env := minimalEnv()
	env["APP_ENV"] = EnvProduction
	env["JWT_SECRET"] = "change-me-in-production-change-me-in-production"
	env["MOCK_WEBHOOK_SECRET"] = "change-me-mock-webhook-secret"
	env["ADMIN_PASSWORD"] = "change-me-admin-password"
	env["EMAIL_DRIVER"] = "log"
	env["SITE_URL"] = "http://localhost:3000"
	env["CORS_ALLOWED_ORIGINS"] = "http://localhost:3000"
	env["COOKIE_SECURE"] = "false"
	env["AUTO_MIGRATE"] = "true"
	env["SEED_DEMO_DATA"] = "true"

	_, err := parseEnvMap(env)
	for _, want := range []string{
		"JWT_SECRET",
		"MOCK_WEBHOOK_SECRET",
		"ADMIN_PASSWORD",
		"EMAIL_DRIVER",
		"SITE_URL",
		"CORS_ALLOWED_ORIGINS",
		"COOKIE_SECURE",
		"AUTO_MIGRATE",
		"SEED_DEMO_DATA",
	} {
		requireProblem(t, err, want)
	}
}

func TestValidProductionConfig(t *testing.T) {
	env := minimalEnv()
	env["APP_ENV"] = EnvProduction
	env["JWT_SECRET"] = "a-very-long-production-jwt-secret-that-is-not-a-placeholder"
	env["MOCK_WEBHOOK_SECRET"] = "prod-webhook-secret-value-123456"
	env["ADMIN_PASSWORD"] = "prod-admin-password-value"
	env["EMAIL_DRIVER"] = "resend"
	env["RESEND_API_KEY"] = "re_test_key"
	env["SITE_URL"] = "https://pizzaiolo.example"
	env["CORS_ALLOWED_ORIGINS"] = "https://pizzaiolo.example"
	env["COOKIE_SECURE"] = "true"
	env["COOKIE_SAME_SITE"] = "none"

	cfg, err := parseEnvMap(env)
	if err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}
	if cfg.AppEnv != EnvProduction || !cfg.CookieSecure || cfg.CookieSameSite != "none" {
		t.Fatalf("unexpected production config: %+v", cfg)
	}
}

func TestEmailAndPaymentValidation(t *testing.T) {
	env := minimalEnv()
	env["EMAIL_DRIVER"] = "resend"
	_, err := parseEnvMap(env)
	requireProblem(t, err, "RESEND_API_KEY")

	env = minimalEnv()
	env["EMAIL_DRIVER"] = "smtp"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "SMTP_HOST")

	env = minimalEnv()
	env["SMTP_HOST"] = "smtp.example.com"
	env["SMTP_TLS"] = "bogus"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "SMTP_TLS")

	env = minimalEnv()
	env["PAYMENT_PROVIDER"] = "razorpay"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "PAYMENT_PROVIDER")
}

func TestNumericAndDurationValidation(t *testing.T) {
	env := minimalEnv()
	env["DB_SLOW_QUERY_MS"] = "0"
	cfg, err := parseEnvMap(env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DBSlowQuery != 0 {
		t.Fatalf("DBSlowQuery = %v, want 0", cfg.DBSlowQuery)
	}

	env = minimalEnv()
	env["DB_SLOW_QUERY_MS"] = "-1"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "DB_SLOW_QUERY_MS")

	env = minimalEnv()
	env["JWT_ACCESS_TTL"] = "soon"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "JWT_ACCESS_TTL")

	env = minimalEnv()
	env["DB_MAX_CONNS"] = "2"
	env["DB_MIN_CONNS"] = "5"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "DB_MIN_CONNS")

	env = minimalEnv()
	env["PORT"] = "70000"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "PORT")

	env = minimalEnv()
	env["REFRESH_TOKEN_TTL_REMEMBER"] = "24h"
	env["REFRESH_TOKEN_TTL_DEFAULT"] = "168h"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "REFRESH_TOKEN_TTL_REMEMBER")
}

func TestTrustedProxiesValidation(t *testing.T) {
	env := minimalEnv()
	env["TRUSTED_PROXIES"] = "127.0.0.1/32, 10.0.0.0/8, 192.168.1.10"
	cfg, err := parseEnvMap(env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.TrustedProxies) != 3 {
		t.Fatalf("TrustedProxies = %v", cfg.TrustedProxies)
	}

	env["TRUSTED_PROXIES"] = "not-an-ip"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "TRUSTED_PROXIES")
}

func TestSmokeCredentialsRules(t *testing.T) {
	env := minimalEnv()
	env["SMOKE_EMAIL"] = "smoke@example.com"
	_, err := parseEnvMap(env)
	requireProblem(t, err, "SMOKE_EMAIL and SMOKE_PASSWORD")

	env = minimalEnv()
	env["SMOKE_EMAIL"] = "smoke@example.com"
	env["SMOKE_PASSWORD"] = "smoke-secret"
	if _, err := parseEnvMap(env); err != nil {
		t.Fatalf("valid smoke credentials rejected in development: %v", err)
	}

	env["APP_ENV"] = EnvProduction
	env["JWT_SECRET"] = "a-very-long-production-jwt-secret-that-is-not-a-placeholder"
	env["MOCK_WEBHOOK_SECRET"] = "prod-webhook-secret-value-123456"
	env["ADMIN_PASSWORD"] = "prod-admin-password-value"
	env["EMAIL_DRIVER"] = "resend"
	env["RESEND_API_KEY"] = "re_test_key"
	env["SITE_URL"] = "https://pizzaiolo.example"
	env["CORS_ALLOWED_ORIGINS"] = "https://pizzaiolo.example"
	env["COOKIE_SECURE"] = "true"
	_, err = parseEnvMap(env)
	requireProblem(t, err, "SMOKE_EMAIL")
}

func TestCookieSameSiteNoneRequiresSecure(t *testing.T) {
	env := minimalEnv()
	env["COOKIE_SAME_SITE"] = "none"
	env["COOKIE_SECURE"] = "false"
	_, err := parseEnvMap(env)
	requireProblem(t, err, "COOKIE_SAME_SITE")
}

func TestLoadDotEnvOnlyInDevelopment(t *testing.T) {
	dir := t.TempDir()
	const sentinel = "PIZZA_DOTENV_LOAD_TEST"
	original, hadOriginal := os.LookupEnv(sentinel)
	t.Cleanup(func() {
		if hadOriginal {
			_ = os.Setenv(sentinel, original)
		} else {
			_ = os.Unsetenv(sentinel)
		}
	})
	_ = os.Unsetenv(sentinel)
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(sentinel+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatalf("write temp .env: %v", err)
	}
	t.Chdir(dir)

	if err := loadDotEnv(EnvProduction); err != nil {
		t.Fatalf("production loadDotEnv: %v", err)
	}
	if v, ok := os.LookupEnv(sentinel); ok {
		t.Fatalf(".env must not be loaded in production, got %s=%q", sentinel, v)
	}

	if err := loadDotEnv(EnvDevelopment); err != nil {
		t.Fatalf("development loadDotEnv: %v", err)
	}
	if got := os.Getenv(sentinel); got != "from-dotenv" {
		t.Fatalf("%s = %q, want from-dotenv", sentinel, got)
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	t.Setenv("APP_ENV", EnvProduction)
	t.Setenv("DATABASE_URL", "")
	_, err := LoadDatabaseURL()
	requireProblem(t, err, "DATABASE_URL is required")

	t.Setenv("DATABASE_URL", "postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo?sslmode=disable")
	got, err := LoadDatabaseURL()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(got, "postgres://") {
		t.Fatalf("unexpected url %q", got)
	}

	t.Setenv("DATABASE_URL", "mysql://localhost/db")
	_, err = LoadDatabaseURL()
	requireProblem(t, err, "DATABASE_URL")
}
