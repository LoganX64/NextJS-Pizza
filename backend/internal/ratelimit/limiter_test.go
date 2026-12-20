package ratelimit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/ratelimit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/testutil"
)

func newRedisLimiter(t *testing.T, logger *slog.Logger) (*ratelimit.Limiter, *redis.Client) {
	t.Helper()
	cfg := testutil.TestConfig(t)
	rdb := testutil.NewTestRedis(t, cfg)
	testutil.FlushRedis(t, rdb)
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelError}))
	}
	return ratelimit.New(rdb, logger, true), rdb
}

func TestAllowWithinAndOverLimit(t *testing.T) {
	limiter, rdb := newRedisLimiter(t, nil)
	ctx := context.Background()
	key := "allow-" + t.Name()

	for i := 1; i <= 3; i++ {
		decision := limiter.Allow(ctx, key, 3, time.Minute)
		if decision.Err != nil {
			t.Fatalf("Allow() err = %v", decision.Err)
		}
		if !decision.Allowed {
			t.Fatalf("request %d should be allowed", i)
		}
		if decision.Count != int64(i) {
			t.Fatalf("request %d count = %d", i, decision.Count)
		}
		wantRemaining := int64(3 - i)
		if decision.Remaining != wantRemaining {
			t.Fatalf("request %d remaining = %d, want %d", i, decision.Remaining, wantRemaining)
		}
	}

	denied := limiter.Allow(ctx, key, 3, time.Minute)
	if denied.Err != nil {
		t.Fatalf("Allow() err = %v", denied.Err)
	}
	if denied.Allowed {
		t.Fatal("4th request should be denied")
	}
	if denied.Count != 4 || denied.Remaining != 0 {
		t.Fatalf("denied decision = %+v", denied)
	}
	if denied.RetryAfter <= 0 || denied.RetryAfter > time.Minute {
		t.Fatalf("RetryAfter = %v", denied.RetryAfter)
	}

	ttl, err := rdb.TTL(ctx, "pizzaiolo:rl:"+key).Result()
	if err != nil {
		t.Fatalf("TTL: %v", err)
	}
	if ttl <= 0 || ttl > time.Minute {
		t.Fatalf("redis key TTL = %v, want (0, 1m]", ttl)
	}
}

func TestAllowWindowExpires(t *testing.T) {
	limiter, _ := newRedisLimiter(t, nil)
	ctx := context.Background()
	key := "expire-" + t.Name()

	first := limiter.Allow(ctx, key, 1, 150*time.Millisecond)
	if !first.Allowed || first.Err != nil {
		t.Fatalf("first request = %+v", first)
	}
	second := limiter.Allow(ctx, key, 1, 150*time.Millisecond)
	if second.Allowed || second.Err != nil {
		t.Fatalf("second request should be denied: %+v", second)
	}

	time.Sleep(250 * time.Millisecond)
	third := limiter.Allow(ctx, key, 1, 150*time.Millisecond)
	if !third.Allowed || third.Err != nil {
		t.Fatalf("request after window should be allowed: %+v", third)
	}
}

func TestMiddlewareReturnsRateLimitedEnvelope(t *testing.T) {
	limiter, _ := newRedisLimiter(t, nil)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(httpserver.RequestID(), limiter.Middleware(ratelimit.Rule{
		Name:   "middleware-" + strings.ReplaceAll(t.Name(), "/", "-"),
		Limit:  2,
		Window: time.Minute,
	}))
	engine.GET("/limited", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": "ok"})
	})

	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/limited", nil)
		req.RemoteAddr = "192.0.2.10:1234"
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	for i := 0; i < 2; i++ {
		w := send()
		if w.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, w.Code)
		}
		if w.Header().Get("X-RateLimit-Limit") != "2" {
			t.Errorf("X-RateLimit-Limit = %q", w.Header().Get("X-RateLimit-Limit"))
		}
		wantRemaining := strconv.Itoa(1 - i)
		if w.Header().Get("X-RateLimit-Remaining") != wantRemaining {
			t.Errorf("X-RateLimit-Remaining = %q, want %s", w.Header().Get("X-RateLimit-Remaining"), wantRemaining)
		}
	}

	w := send()
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("limited request status = %d, want 429", w.Code)
	}
	retryAfter, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if err != nil || retryAfter < 1 {
		t.Fatalf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
	var body response.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != response.CodeRateLimited {
		t.Fatalf("error code = %q, want %q", body.Error.Code, response.CodeRateLimited)
	}
	if body.Error.RequestID == "" || body.Error.RequestID != w.Header().Get(response.RequestIDHeader) {
		t.Fatalf("requestId = %q, header = %q", body.Error.RequestID, w.Header().Get(response.RequestIDHeader))
	}
}

func TestAllowFailsOpenWhenRedisDown(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DB:           15,
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = rdb.Close() })

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	limiter := ratelimit.New(rdb, logger, true)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(httpserver.RequestID(), limiter.Middleware(ratelimit.Rule{
		Name:   "outage",
		Limit:  1,
		Window: time.Minute,
	}))
	engine.GET("/ok", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.RemoteAddr = "192.0.2.50:1234"
	rec := httptest.NewRecorder()
	started := time.Now()
	engine.ServeHTTP(rec, req)
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("fail-open request took too long: %v", elapsed)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 when Redis is down", rec.Code)
	}
	raw := buf.String()
	for _, want := range []string{`"level":"ERROR"`, "rate limiter unavailable", `"scope":"outage"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("expected log to contain %q, got %s", want, raw)
		}
	}
}

func TestLimiterDisabledOrWithoutClientAllowsEveryRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	for name, limiter := range map[string]*ratelimit.Limiter{
		"no client": ratelimit.New(nil, logger, true),
		"disabled":  ratelimit.New(nil, logger, false),
	} {
		t.Run(name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(limiter.Middleware(ratelimit.Rule{Name: "noop", Limit: 1, Window: time.Second}))
			engine.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
			for i := 0; i < 3; i++ {
				rec := httptest.NewRecorder()
				engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("request %d status = %d", i+1, rec.Code)
				}
			}
		})
	}
	if buf.Len() != 0 {
		t.Fatalf("no-op limiter should not log errors: %s", buf.String())
	}

	decision := ratelimit.New(nil, logger, true).Allow(context.Background(), "k", 1, time.Second)
	if !decision.Allowed || decision.Err != nil {
		t.Fatalf("no-op Allow = %+v", decision)
	}
}
