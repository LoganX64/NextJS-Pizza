// Package httpserver wires the Gin router, middleware and infrastructure
// probes for the API.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/ratelimit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const readinessTimeout = 3 * time.Second

// Server holds the HTTP engine and shared dependencies.
type Server struct {
	cfg     *config.Config
	logger  *slog.Logger
	db      *pgxpool.Pool
	redis   *redis.Client
	engine  *gin.Engine
	limiter *ratelimit.Limiter
}

type readyResponse struct {
	Status     string `json:"status"`
	DB         string `json:"db"`
	Migrations string `json:"migrations,omitempty"`
}

// New builds the router with the full middleware chain and probe routes.
func New(cfg *config.Config, logger *slog.Logger, db *pgxpool.Pool, rdb *redis.Client) (*Server, error) {
	if cfg == nil {
		return nil, errors.New("httpserver: config is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	corsMiddleware, err := newCORS(cfg.CORSAllowedOrigins)
	if err != nil {
		return nil, fmt.Errorf("httpserver: cors: %w", err)
	}

	gin.SetMode(cfg.GinMode)
	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	if err := engine.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("httpserver: trusted proxies: %w", err)
	}

	engine.Use(
		RequestID(),
		AccessLog(logger),
		Recovery(logger),
		SecurityHeaders(cfg.AppEnv == config.EnvProduction),
		corsMiddleware,
		BodyLimit(cfg.HTTPMaxBodyBytes),
		Timeout(cfg.HTTPWriteTimeout),
	)

	s := &Server{
		cfg:     cfg,
		logger:  logger,
		db:      db,
		redis:   rdb,
		engine:  engine,
		limiter: ratelimit.New(rdb, logger, cfg.RateLimitEnabled),
	}

	engine.GET("/healthz", s.handleHealthz)
	engine.GET("/readyz", s.handleReadyz)

	engine.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "route not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, response.CodeMethodNotAllowed, "method not allowed")
	})

	return s, nil
}

// Handler returns the HTTP handler for the server.
func (s *Server) Handler() http.Handler {
	return s.engine
}

// Engine exposes the underlying Gin engine for route registration.
func (s *Server) Engine() *gin.Engine {
	return s.engine
}

// Limiter exposes the shared rate limiter for route-level middleware.
func (s *Server) Limiter() *ratelimit.Limiter {
	return s.limiter
}

func (s *Server) handleHealthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleReadyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
	defer cancel()

	state := database.CheckReady(ctx, s.db)
	body := readyResponse{
		Status:     "not_ready",
		DB:         "down",
		Migrations: string(state.Migrations),
	}
	status := http.StatusServiceUnavailable
	if state.DBUp {
		body.DB = "up"
		if state.Migrations == database.MigrationsUpToDate {
			body.Status = "ready"
			status = http.StatusOK
		}
	}
	c.JSON(status, body)
}
