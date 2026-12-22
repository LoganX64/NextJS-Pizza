package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/testutil"
)

type integrationApp struct {
	server *httpserver.Server
	cfg    *config.Config
	pool   *pgxpool.Pool
	rdb    *redis.Client
	logs   *syncBuffer
}

func newIntegrationApp(t *testing.T, mutate func(*config.Config)) *integrationApp {
	t.Helper()
	cfg := testutil.TestConfig(t)
	if mutate != nil {
		mutate(cfg)
	}
	pool := testutil.NewPool(t, cfg)
	testutil.ResetAndMigrate(t, cfg, pool)
	rdb := testutil.NewTestRedis(t, cfg)
	testutil.FlushRedis(t, rdb)

	var buf syncBuffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server, err := httpserver.New(cfg, logger, pool, rdb)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(server.Close)
	return &integrationApp{server: server, cfg: cfg, pool: pool, rdb: rdb, logs: &buf}
}

func (a *integrationApp) get(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = "192.0.2.1:4321"
	w := httptest.NewRecorder()
	a.server.Handler().ServeHTTP(w, req)
	return w
}

type readyBody struct {
	Status     string `json:"status"`
	DB         string `json:"db"`
	Migrations string `json:"migrations"`
}

func decodeReady(t *testing.T, w *httptest.ResponseRecorder) readyBody {
	t.Helper()
	var body readyBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode ready body: %v (%q)", err, w.Body.String())
	}
	return body
}

func TestHealthzAndReadyzWithTestDatabase(t *testing.T) {
	app := newIntegrationApp(t, nil)

	w := app.get("/healthz")
	if w.Code != http.StatusOK || w.Body.String() != `{"status":"ok"}` {
		t.Fatalf("healthz: status=%d body=%s", w.Code, w.Body.String())
	}

	w = app.get("/readyz")
	if w.Code != http.StatusOK {
		t.Fatalf("readyz status = %d, body = %s", w.Code, w.Body.String())
	}
	body := decodeReady(t, w)
	if body.Status != "ready" || body.DB != "up" || body.Migrations != "up_to_date" {
		t.Fatalf("unexpected ready body: %+v", body)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("readyz missing security headers: %q", got)
	}
}

func TestMigrationLifecycleAndReadyzStatus(t *testing.T) {
	app := newIntegrationApp(t, nil)
	cfg := app.cfg

	latest, err := database.LatestMigrationVersion()
	if err != nil {
		t.Fatalf("LatestMigrationVersion: %v", err)
	}
	version, dirty, err := database.Version(cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if version != latest || dirty || version == 0 {
		t.Fatalf("initial migration version=%d dirty=%t, want version=%d dirty=false", version, dirty, latest)
	}

	// No migration applied -> pending, 503.
	testutil.ResetSchema(t, app.pool)
	w := app.get("/readyz")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("pending readyz status = %d, want 503", w.Code)
	}
	if body := decodeReady(t, w); body.Status != "not_ready" || body.DB != "up" || body.Migrations != "pending" {
		t.Fatalf("unexpected pending body: %+v", body)
	}

	// Up -> ready.
	if err := database.Up(cfg.DatabaseURL); err != nil {
		t.Fatalf("Up: %v", err)
	}
	if w := app.get("/readyz"); w.Code != http.StatusOK {
		t.Fatalf("ready after up = %d, body %s", w.Code, w.Body.String())
	}

	// Dirty migration -> unknown, 503.
	if _, err := app.pool.Exec(context.Background(), `UPDATE schema_migrations SET dirty = true`); err != nil {
		t.Fatalf("set dirty: %v", err)
	}
	w = app.get("/readyz")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("dirty readyz status = %d, want 503", w.Code)
	}
	if body := decodeReady(t, w); body.Migrations != "unknown" {
		t.Fatalf("dirty migrations = %q, want unknown", body.Migrations)
	}
	if _, err := app.pool.Exec(context.Background(), `UPDATE schema_migrations SET dirty = false`); err != nil {
		t.Fatalf("clear dirty: %v", err)
	}

	// Down all -> no migration, pending, 503.
	if err := database.Down(cfg.DatabaseURL, 0); err != nil {
		t.Fatalf("Down all: %v", err)
	}
	if _, _, err := database.Version(cfg.DatabaseURL); !errors.Is(err, database.ErrNoMigration) {
		t.Fatalf("Version after down = %v, want ErrNoMigration", err)
	}
	// Rolling back with no applied migration is a no-op.
	if err := database.Down(cfg.DatabaseURL, 1); err != nil {
		t.Fatalf("Down with no migration: %v", err)
	}
	w = app.get("/readyz")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz after down = %d, want 503", w.Code)
	}
	if body := decodeReady(t, w); body.Migrations != "pending" {
		t.Fatalf("migrations after down = %q, want pending", body.Migrations)
	}

	// Up again -> ready.
	if err := database.Up(cfg.DatabaseURL); err != nil {
		t.Fatalf("Up after down: %v", err)
	}
	if w := app.get("/readyz"); w.Code != http.StatusOK || decodeReady(t, w).Status != "ready" {
		t.Fatalf("ready after re-up = %d body=%s", w.Code, w.Body.String())
	}
}

func TestReadyzReturns503WhenDatabaseIsDown(t *testing.T) {
	cfg := testutil.TestConfig(t)
	deadPool, err := pgxpool.New(context.Background(), "postgres://x:x@127.0.0.1:1/pizzaiolo_test?sslmode=disable")
	if err != nil {
		t.Fatalf("create dead pool: %v", err)
	}
	t.Cleanup(deadPool.Close)

	server, err := httpserver.New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), deadPool, nil)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(server.Close)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	req.RemoteAddr = "192.0.2.1:4321"
	w := httptest.NewRecorder()
	started := time.Now()
	server.Handler().ServeHTTP(w, req)
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("readyz with dead database took too long: %v", elapsed)
	}
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d, want 503, body=%s", w.Code, w.Body.String())
	}
	body := decodeReady(t, w)
	if body.Status != "not_ready" || body.DB != "down" || body.Migrations != "unknown" {
		t.Fatalf("unexpected down body: %+v", body)
	}
}

func TestReadyzIgnoresRedisOutage(t *testing.T) {
	cfg := testutil.TestConfig(t)
	pool := testutil.NewPool(t, cfg)
	testutil.ResetAndMigrate(t, cfg, pool)

	deadRedis := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DB:           15,
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = deadRedis.Close() })

	server, err := httpserver.New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), pool, deadRedis)
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(server.Close)
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	req.RemoteAddr = "192.0.2.1:4321"
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("readyz with Redis down = %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	if body := decodeReady(t, w); body.Status != "ready" || body.DB != "up" || body.Migrations != "up_to_date" {
		t.Fatalf("unexpected body: %+v", body)
	}
}
