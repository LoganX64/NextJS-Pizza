// Package config loads and validates the API configuration from the process
// environment. In development it also reads a local .env file, without
// overriding variables that are already set in the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Supported APP_ENV values.
const (
	EnvDevelopment = "development"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

var avatarKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Config is the fully validated runtime configuration.
type Config struct {
	AppEnv   string
	LogLevel slog.Level
	GinMode  string
	SiteURL  string
	Port     int

	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration
	HTTPMaxBodyBytes int64

	DatabaseURL       string
	TestDatabaseURL   string
	DBMaxConns        int32
	DBMinConns        int32
	DBConnMaxLifetime time.Duration
	DBSlowQuery       time.Duration // 0 disables slow-query logging
	AutoMigrate       bool

	JWTSecret               string
	JWTAccessTTL            time.Duration
	RefreshTokenTTLRemember time.Duration
	RefreshTokenTTLDefault  time.Duration
	CookieSecure            bool
	CookieDomain            string
	CookieSameSite          string

	OTPTTL                 time.Duration
	OTPMaxAttempts         int
	OTPResendCooldown      time.Duration
	OTPResendWindow        time.Duration
	OTPMaxResendsPerWindow int
	PasswordResetTTL       time.Duration

	CORSAllowedOrigins []string
	TrustedProxies     []string
	MetricsEnabled     bool
	MetricsToken       string

	RedisURL                    string
	TestRedisURL                string
	RedisPassword               string
	RedisDialTimeout            time.Duration
	RateLimitEnabled            bool
	RateLimitRPM                int
	RateLimitLoginIPRPM         int
	RateLimitLoginEmailRPM      int
	RateLimitRegisterIPPerHour  int
	RateLimitForgotEmailPerHour int
	RateLimitResendEmailPerHour int
	RateLimitVerifyIPRPM        int
	RateLimitContactRPM         int
	RateLimitCartUserRPM        int

	AvatarKeys []string

	EmailDriver  string
	EmailFrom    string
	EmailReplyTo string
	ResendAPIKey string
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPTLS      string

	PaymentProvider   string
	MockPublicKeyID   string
	MockWebhookSecret string

	SeedDemoData        bool
	AdminEmail          string
	AdminPassword       string
	SmokeEmail          string
	SmokePassword       string
	ScheduleEnforcement bool
	SmokeBaseURL        string
}

// ValidationError lists every configuration problem found while loading.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return "invalid configuration: " + strings.Join(e.Problems, "; ")
}

// Load reads configuration from the environment. In development, a .env file
// in the working directory is loaded first; existing environment variables
// always win.
func Load() (*Config, error) {
	if err := loadDotEnv(strings.TrimSpace(os.Getenv("APP_ENV"))); err != nil {
		return nil, err
	}
	return Parse(os.Getenv)
}

// LoadDatabaseURL loads only DATABASE_URL. It is used by the migrate CLI so
// migrations can run without the full server configuration.
func LoadDatabaseURL() (string, error) {
	if err := loadDotEnv(strings.TrimSpace(os.Getenv("APP_ENV"))); err != nil {
		return "", err
	}
	raw := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if raw == "" {
		return "", &ValidationError{Problems: []string{"DATABASE_URL is required"}}
	}
	if err := validatePostgresURL(raw); err != nil {
		return "", &ValidationError{Problems: []string{fmt.Sprintf("DATABASE_URL: %v", err)}}
	}
	return raw, nil
}

func loadDotEnv(appEnv string) error {
	if appEnv != "" && appEnv != EnvDevelopment {
		return nil
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	return nil
}

// Parse builds a Config from getenv without touching the filesystem. All
// problems are collected and returned together.
func Parse(getenv func(string) string) (*Config, error) {
	p := &parser{get: getenv}
	cfg := &Config{}

	cfg.AppEnv = p.oneOf("APP_ENV", EnvDevelopment, EnvDevelopment, EnvStaging, EnvProduction)
	prod := cfg.AppEnv == EnvProduction

	logLevel := p.oneOf("LOG_LEVEL", "info", "debug", "info", "warn", "error")
	switch logLevel {
	case "debug":
		cfg.LogLevel = slog.LevelDebug
	case "warn":
		cfg.LogLevel = slog.LevelWarn
	case "error":
		cfg.LogLevel = slog.LevelError
	default:
		cfg.LogLevel = slog.LevelInfo
	}

	cfg.GinMode = p.oneOf("GIN_MODE", "release", "debug", "release", "test")
	cfg.SiteURL = p.str("SITE_URL", "http://localhost:3000")
	if u, err := parseHTTPURL(cfg.SiteURL); err != nil {
		p.add("SITE_URL: %v", err)
	} else if prod && u.Scheme != "https" {
		p.add("SITE_URL must use https in production")
	}
	cfg.Port = p.intRange("PORT", "8080", 1, 65535)

	cfg.HTTPReadTimeout = p.positiveDuration("HTTP_READ_TIMEOUT", "10s")
	cfg.HTTPWriteTimeout = p.positiveDuration("HTTP_WRITE_TIMEOUT", "20s")
	cfg.HTTPIdleTimeout = p.positiveDuration("HTTP_IDLE_TIMEOUT", "60s")
	cfg.HTTPMaxBodyBytes = p.positiveInt64("HTTP_MAX_BODY_BYTES", "6291456")

	cfg.DatabaseURL = p.required("DATABASE_URL")
	if cfg.DatabaseURL != "" {
		if err := validatePostgresURL(cfg.DatabaseURL); err != nil {
			p.add("DATABASE_URL: %v", err)
		}
	}
	cfg.TestDatabaseURL = strings.TrimSpace(p.get("TEST_DATABASE_URL"))
	if cfg.TestDatabaseURL != "" {
		if err := validatePostgresURL(cfg.TestDatabaseURL); err != nil {
			p.add("TEST_DATABASE_URL: %v", err)
		}
	}
	cfg.DBMaxConns = int32(p.intRange("DB_MAX_CONNS", "10", 1, 1000))
	cfg.DBMinConns = int32(p.intRange("DB_MIN_CONNS", "1", 0, 1000))
	if cfg.DBMinConns > cfg.DBMaxConns {
		p.add("DB_MIN_CONNS must not exceed DB_MAX_CONNS")
	}
	cfg.DBConnMaxLifetime = p.positiveDuration("DB_CONN_MAX_LIFETIME", "30m")
	slowQueryMS := p.intRange("DB_SLOW_QUERY_MS", "500", 0, math.MaxInt32)
	cfg.DBSlowQuery = time.Duration(slowQueryMS) * time.Millisecond
	cfg.AutoMigrate = p.boolValue("AUTO_MIGRATE", "false")
	if cfg.AutoMigrate && cfg.AppEnv != EnvDevelopment {
		p.add("AUTO_MIGRATE must be false unless APP_ENV=development")
	}

	cfg.JWTSecret = p.required("JWT_SECRET")
	if cfg.JWTSecret != "" && len(cfg.JWTSecret) < 32 {
		p.add("JWT_SECRET must be at least 32 characters")
	}
	if prod && isPlaceholderSecret(cfg.JWTSecret) {
		p.add("JWT_SECRET must not use the development placeholder in production")
	}
	cfg.JWTAccessTTL = p.positiveDuration("JWT_ACCESS_TTL", "15m")
	cfg.RefreshTokenTTLRemember = p.positiveDuration("REFRESH_TOKEN_TTL_REMEMBER", "720h")
	cfg.RefreshTokenTTLDefault = p.positiveDuration("REFRESH_TOKEN_TTL_DEFAULT", "168h")
	if cfg.RefreshTokenTTLRemember > 0 && cfg.RefreshTokenTTLDefault > 0 && cfg.RefreshTokenTTLRemember < cfg.RefreshTokenTTLDefault {
		p.add("REFRESH_TOKEN_TTL_REMEMBER must be greater than or equal to REFRESH_TOKEN_TTL_DEFAULT")
	}
	cfg.CookieSecure = p.boolValue("COOKIE_SECURE", "false")
	if prod && !cfg.CookieSecure {
		p.add("COOKIE_SECURE must be true in production")
	}
	cfg.CookieDomain = strings.TrimSpace(p.get("COOKIE_DOMAIN"))
	cfg.CookieSameSite = p.oneOf("COOKIE_SAME_SITE", "lax", "lax", "none", "strict")
	if cfg.CookieSameSite == "none" && !cfg.CookieSecure {
		p.add("COOKIE_SAME_SITE=none requires COOKIE_SECURE=true")
	}

	cfg.OTPTTL = p.positiveDuration("OTP_TTL", "10m")
	cfg.OTPMaxAttempts = p.intRange("OTP_MAX_ATTEMPTS", "5", 1, 100)
	cfg.OTPResendCooldown = p.positiveDuration("OTP_RESEND_COOLDOWN", "60s")
	cfg.OTPResendWindow = p.positiveDuration("OTP_RESEND_WINDOW", "1h")
	cfg.OTPMaxResendsPerWindow = p.intRange("OTP_MAX_RESENDS_PER_WINDOW", "5", 1, 1000)
	cfg.PasswordResetTTL = p.positiveDuration("PASSWORD_RESET_TTL", "1h")

	cfg.CORSAllowedOrigins = p.corsOrigins(prod)
	cfg.TrustedProxies = p.trustedProxies()
	cfg.MetricsEnabled = p.boolValue("METRICS_ENABLED", "false")
	cfg.MetricsToken = strings.TrimSpace(p.get("METRICS_TOKEN"))

	cfg.RedisURL = p.required("REDIS_URL")
	if cfg.RedisURL != "" {
		if err := validateRedisURL(cfg.RedisURL); err != nil {
			p.add("REDIS_URL: %v", err)
		}
	}
	cfg.TestRedisURL = strings.TrimSpace(p.get("TEST_REDIS_URL"))
	if cfg.TestRedisURL != "" {
		if err := validateRedisURL(cfg.TestRedisURL); err != nil {
			p.add("TEST_REDIS_URL: %v", err)
		}
	}
	cfg.RedisPassword = strings.TrimSpace(p.get("REDIS_PASSWORD"))
	cfg.RedisDialTimeout = p.positiveDuration("REDIS_DIAL_TIMEOUT", "2s")
	cfg.RateLimitEnabled = p.boolValue("RATE_LIMIT_ENABLED", "true")
	cfg.RateLimitRPM = p.intRange("RATE_LIMIT_RPM", "120", 1, math.MaxInt32)
	cfg.RateLimitLoginIPRPM = p.intRange("RATE_LIMIT_LOGIN_IP_RPM", "10", 1, math.MaxInt32)
	cfg.RateLimitLoginEmailRPM = p.intRange("RATE_LIMIT_LOGIN_EMAIL_RPM", "5", 1, math.MaxInt32)
	cfg.RateLimitRegisterIPPerHour = p.intRange("RATE_LIMIT_REGISTER_IP_PER_HOUR", "5", 1, math.MaxInt32)
	cfg.RateLimitForgotEmailPerHour = p.intRange("RATE_LIMIT_FORGOT_EMAIL_PER_HOUR", "3", 1, math.MaxInt32)
	cfg.RateLimitResendEmailPerHour = p.intRange("RATE_LIMIT_RESEND_EMAIL_PER_HOUR", "5", 1, math.MaxInt32)
	cfg.RateLimitVerifyIPRPM = p.intRange("RATE_LIMIT_VERIFY_IP_RPM", "10", 1, math.MaxInt32)
	cfg.RateLimitContactRPM = p.intRange("RATE_LIMIT_CONTACT_RPM", "5", 1, math.MaxInt32)
	cfg.RateLimitCartUserRPM = p.intRange("RATE_LIMIT_CART_USER_RPM", "60", 1, math.MaxInt32)

	cfg.AvatarKeys = p.avatarKeys()

	cfg.EmailDriver = p.oneOf("EMAIL_DRIVER", "log", "log", "resend", "smtp")
	cfg.EmailFrom = p.str("EMAIL_FROM", "Pizzaiolo <no-reply@pizzaiolo.local>")
	if _, err := mail.ParseAddress(cfg.EmailFrom); err != nil {
		p.add("EMAIL_FROM must be a valid email address: %v", err)
	}
	cfg.EmailReplyTo = p.str("EMAIL_REPLY_TO", "hello@pizzaiolo.com")
	if addr, err := mail.ParseAddress(cfg.EmailReplyTo); err != nil || addr.Address != cfg.EmailReplyTo {
		p.add("EMAIL_REPLY_TO must be a valid email address")
	}
	cfg.ResendAPIKey = strings.TrimSpace(p.get("RESEND_API_KEY"))
	if cfg.EmailDriver == "resend" && cfg.ResendAPIKey == "" {
		p.add("RESEND_API_KEY is required when EMAIL_DRIVER=resend")
	}
	cfg.SMTPHost = strings.TrimSpace(p.get("SMTP_HOST"))
	cfg.SMTPPort = p.intRange("SMTP_PORT", "587", 1, 65535)
	cfg.SMTPUsername = strings.TrimSpace(p.get("SMTP_USERNAME"))
	cfg.SMTPPassword = strings.TrimSpace(p.get("SMTP_PASSWORD"))
	cfg.SMTPTLS = p.oneOf("SMTP_TLS", "starttls", "none", "starttls", "tls")
	if cfg.EmailDriver == "smtp" && cfg.SMTPHost == "" {
		p.add("SMTP_HOST is required when EMAIL_DRIVER=smtp")
	}
	if prod && cfg.EmailDriver == "log" {
		p.add("EMAIL_DRIVER must be resend or smtp in production")
	}

	cfg.PaymentProvider = p.str("PAYMENT_PROVIDER", "mock")
	if cfg.PaymentProvider != "mock" {
		p.add("PAYMENT_PROVIDER must be \"mock\" (only provider supported in MVP)")
	}
	cfg.MockPublicKeyID = p.str("MOCK_PUBLIC_KEY_ID", "mock_public_key")
	cfg.MockWebhookSecret = p.required("MOCK_WEBHOOK_SECRET")
	if cfg.MockWebhookSecret != "" && len(cfg.MockWebhookSecret) < 16 {
		p.add("MOCK_WEBHOOK_SECRET must be at least 16 characters")
	}
	if prod && isPlaceholderSecret(cfg.MockWebhookSecret) {
		p.add("MOCK_WEBHOOK_SECRET must not use the development placeholder in production")
	}

	cfg.SeedDemoData = p.boolValue("SEED_DEMO_DATA", "false")
	if cfg.SeedDemoData && prod {
		p.add("SEED_DEMO_DATA must be false in production")
	}
	cfg.AdminEmail = p.required("ADMIN_EMAIL")
	if addr, err := mail.ParseAddress(cfg.AdminEmail); err != nil || addr.Address != cfg.AdminEmail {
		p.add("ADMIN_EMAIL must be a valid email address")
	}
	cfg.AdminPassword = p.required("ADMIN_PASSWORD")
	if cfg.AdminPassword != "" && len(cfg.AdminPassword) < 8 {
		p.add("ADMIN_PASSWORD must be at least 8 characters")
	}
	if prod && isPlaceholderSecret(cfg.AdminPassword) {
		p.add("ADMIN_PASSWORD must not use the development placeholder in production")
	}
	cfg.SmokeEmail = strings.TrimSpace(p.get("SMOKE_EMAIL"))
	cfg.SmokePassword = strings.TrimSpace(p.get("SMOKE_PASSWORD"))
	if (cfg.SmokeEmail == "") != (cfg.SmokePassword == "") {
		p.add("SMOKE_EMAIL and SMOKE_PASSWORD must be set together")
	}
	if cfg.SmokeEmail != "" {
		if addr, err := mail.ParseAddress(cfg.SmokeEmail); err != nil || addr.Address != cfg.SmokeEmail {
			p.add("SMOKE_EMAIL must be a valid email address")
		}
		if prod {
			p.add("SMOKE_EMAIL/SMOKE_PASSWORD are not allowed when APP_ENV=production")
		}
	}
	cfg.ScheduleEnforcement = p.boolValue("SCHEDULE_ENFORCEMENT", "false")
	cfg.SmokeBaseURL = p.str("SMOKE_BASE_URL", "http://localhost:8080")
	if _, err := parseHTTPURL(cfg.SmokeBaseURL); err != nil {
		p.add("SMOKE_BASE_URL: %v", err)
	}

	if len(p.problems) > 0 {
		return nil, &ValidationError{Problems: p.problems}
	}
	return cfg, nil
}

type parser struct {
	get      func(string) string
	problems []string
}

func (p *parser) add(format string, args ...any) {
	p.problems = append(p.problems, fmt.Sprintf(format, args...))
}

func (p *parser) str(key, def string) string {
	if v := strings.TrimSpace(p.get(key)); v != "" {
		return v
	}
	return def
}

func (p *parser) required(key string) string {
	v := strings.TrimSpace(p.get(key))
	if v == "" {
		p.add("%s is required", key)
	}
	return v
}

func (p *parser) boolValue(key, def string) bool {
	raw := p.str(key, def)
	v, err := strconv.ParseBool(raw)
	if err != nil {
		p.add("%s must be a boolean (true or false): %q", key, raw)
		return false
	}
	return v
}

func (p *parser) duration(key, def string) time.Duration {
	raw := p.str(key, def)
	d, err := time.ParseDuration(raw)
	if err != nil {
		p.add("%s must be a valid duration such as 15m or 720h: %q", key, raw)
		return 0
	}
	return d
}

func (p *parser) positiveDuration(key, def string) time.Duration {
	d := p.duration(key, def)
	if d <= 0 {
		p.add("%s must be greater than zero", key)
	}
	return d
}

func (p *parser) intRange(key, def string, min, max int) int {
	raw := p.str(key, def)
	n, err := strconv.Atoi(raw)
	if err != nil {
		p.add("%s must be an integer: %q", key, raw)
		return min
	}
	if n < min || n > max {
		p.add("%s must be between %d and %d: %q", key, min, max, raw)
		return min
	}
	return n
}

func (p *parser) positiveInt64(key, def string) int64 {
	raw := p.str(key, def)
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		p.add("%s must be a positive integer: %q", key, raw)
		return 0
	}
	return n
}

func (p *parser) oneOf(key, def string, allowed ...string) string {
	raw := strings.ToLower(p.str(key, def))
	for _, a := range allowed {
		if raw == a {
			return raw
		}
	}
	p.add("%s must be one of %s: %q", key, strings.Join(allowed, ", "), raw)
	return def
}

func (p *parser) corsOrigins(prod bool) []string {
	raw := p.str("CORS_ALLOWED_ORIGINS", "http://localhost:3000")
	var origins []string
	seen := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(part)
		if origin == "" {
			p.add("CORS_ALLOWED_ORIGINS must not contain empty entries")
			continue
		}
		if strings.Contains(origin, "*") {
			p.add("CORS_ALLOWED_ORIGINS must list exact origins; wildcard %q is not allowed", origin)
			continue
		}
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			p.add("CORS_ALLOWED_ORIGINS entry %q must be an absolute http(s) origin", origin)
			continue
		}
		if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			p.add("CORS_ALLOWED_ORIGINS entry %q must be a bare origin with no path, query, user or trailing slash", origin)
			continue
		}
		if prod && u.Scheme != "https" {
			p.add("CORS_ALLOWED_ORIGINS entries must use https in production: %q", origin)
			continue
		}
		normalized := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
		if _, dup := seen[normalized]; dup {
			continue
		}
		seen[normalized] = struct{}{}
		origins = append(origins, normalized)
	}
	if len(origins) == 0 {
		p.add("CORS_ALLOWED_ORIGINS must contain at least one origin")
	}
	return origins
}

func (p *parser) trustedProxies() []string {
	raw := strings.TrimSpace(p.get("TRUSTED_PROXIES"))
	if raw == "" {
		return nil
	}
	var proxies []string
	for _, part := range strings.Split(raw, ",") {
		proxy := strings.TrimSpace(part)
		if proxy == "" {
			p.add("TRUSTED_PROXIES must not contain empty entries")
			continue
		}
		if net.ParseIP(proxy) == nil {
			if _, _, err := net.ParseCIDR(proxy); err != nil {
				p.add("TRUSTED_PROXIES entry %q must be an IP address or CIDR", proxy)
				continue
			}
		}
		proxies = append(proxies, proxy)
	}
	return proxies
}

func (p *parser) avatarKeys() []string {
	raw := p.str("AVATAR_KEYS", "neutral-default,male-default,female-default")
	var keys []string
	seen := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		key := strings.TrimSpace(part)
		if key == "" {
			p.add("AVATAR_KEYS must not contain empty entries")
			continue
		}
		if !avatarKeyPattern.MatchString(key) {
			p.add("AVATAR_KEYS entry %q must contain only lowercase letters, digits and hyphens", key)
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		p.add("AVATAR_KEYS must contain at least one key")
	}
	return keys
}

func parseHTTPURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("scheme must be http or https")
	}
	if u.Host == "" {
		return nil, fmt.Errorf("host is required")
	}
	return u, nil
}

func validatePostgresURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return fmt.Errorf("scheme must be postgres or postgresql")
	}
	if u.Host == "" {
		return fmt.Errorf("host is required")
	}
	if strings.Trim(u.Path, "/") == "" {
		return fmt.Errorf("database name is required")
	}
	return nil
}

func validateRedisURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "redis" && u.Scheme != "rediss" {
		return fmt.Errorf("scheme must be redis or rediss")
	}
	if u.Host == "" {
		return fmt.Errorf("host is required")
	}
	if db := strings.TrimPrefix(u.Path, "/"); db != "" {
		n, err := strconv.Atoi(db)
		if err != nil || n < 0 {
			return fmt.Errorf("database index must be a non-negative integer")
		}
	}
	return nil
}

func isPlaceholderSecret(v string) bool {
	v = strings.ToLower(v)
	return strings.Contains(v, "change-me") || strings.Contains(v, "changeme")
}
