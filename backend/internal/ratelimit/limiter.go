// Package ratelimit implements Redis-backed, fail-open rate limiting
// middleware. If Redis is unavailable requests are allowed and the error is
// logged (D20).
package ratelimit

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const keyPrefix = "pizzaiolo:rl:"

// incrementScript atomically increments the counter and ensures it expires.
// Returns {current count, remaining TTL in milliseconds}.
var incrementScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
local ttl = redis.call('PTTL', KEYS[1])
if ttl < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return {current, ttl}
`)

// Rule describes one rate-limited scope.
type Rule struct {
	Name    string
	Limit   int
	Window  time.Duration
	KeyFunc func(*gin.Context) string
}

// Decision is the result of one Allow check.
type Decision struct {
	Allowed    bool
	Count      int64
	Remaining  int64
	RetryAfter time.Duration
	Err        error
}

// Limiter checks counters in Redis. It is safe for concurrent use.
type Limiter struct {
	rdb     redis.Cmdable
	logger  *slog.Logger
	enabled bool
}

// New creates a Limiter. A nil client or enabled=false makes it a no-op that
// allows every request.
func New(rdb redis.Cmdable, logger *slog.Logger, enabled bool) *Limiter {
	if logger == nil {
		logger = slog.Default()
	}
	return &Limiter{rdb: rdb, logger: logger, enabled: enabled}
}

// Allow increments the counter for key and reports whether the request is
// within limit for window. Redis failures return Allowed=true with Err set so
// callers can fail open.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) Decision {
	if l == nil || !l.enabled || l.rdb == nil || limit <= 0 || window <= 0 {
		return Decision{Allowed: true}
	}
	windowMS := window.Milliseconds()
	if windowMS < 1 {
		windowMS = 1
	}
	values, err := incrementScript.Run(ctx, l.rdb, []string{keyPrefix + key}, windowMS).Int64Slice()
	if err != nil {
		return Decision{Allowed: true, Err: err}
	}
	if len(values) != 2 {
		return Decision{Allowed: true, Err: fmt.Errorf("unexpected rate limit result length %d", len(values))}
	}
	count, ttlMS := values[0], values[1]
	allowed := count <= int64(limit)
	remaining := int64(limit) - count
	if remaining < 0 {
		remaining = 0
	}
	if ttlMS < 0 {
		ttlMS = 0
	}
	return Decision{
		Allowed:    allowed,
		Count:      count,
		Remaining:  remaining,
		RetryAfter: time.Duration(ttlMS) * time.Millisecond,
	}
}

// Middleware returns a gin middleware enforcing rule. The key is the client IP
// (respecting trusted proxies) unless Rule.KeyFunc overrides it.
func (l *Limiter) Middleware(rule Rule) gin.HandlerFunc {
	return func(c *gin.Context) {
		if l == nil || !l.enabled {
			c.Next()
			return
		}
		identifier := c.ClientIP()
		if rule.KeyFunc != nil {
			identifier = rule.KeyFunc(c)
		}
		key := rule.Name + ":" + identifier
		decision := l.Allow(c.Request.Context(), key, rule.Limit, rule.Window)
		if decision.Err != nil {
			l.logger.ErrorContext(c.Request.Context(), "rate limiter unavailable; allowing request",
				"scope", rule.Name,
				"error", decision.Err,
				"request_id", c.GetString(response.RequestIDContextKey),
			)
			c.Next()
			return
		}
		if !decision.Allowed {
			retryAfter := int(math.Ceil(decision.RetryAfter.Seconds()))
			if retryAfter < 1 {
				retryAfter = 1
			}
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			response.Error(c, http.StatusTooManyRequests, response.CodeRateLimited, "too many requests, please try again later")
			return
		}
		c.Header("X-RateLimit-Limit", strconv.Itoa(rule.Limit))
		c.Header("X-RateLimit-Remaining", strconv.FormatInt(decision.Remaining, 10))
		c.Next()
	}
}
