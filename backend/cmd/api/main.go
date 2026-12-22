package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/httpserver"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/logging"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/redisclient"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(cfg.LogLevel, os.Stdout)
	slog.SetDefault(logger)

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.AppEnv == config.EnvDevelopment && cfg.AutoMigrate {
		if err := database.Up(cfg.DatabaseURL); err != nil {
			return fmt.Errorf("auto-migrate: %w", err)
		}
		logger.Info("database migrations applied")
	}

	rdb, err := redisclient.New(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	pingCtx, cancelPing := context.WithTimeout(ctx, cfg.RedisDialTimeout)
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		logger.Warn("redis unavailable at startup; rate limiting will fail open", "error", err)
	}
	cancelPing()

	app, err := httpserver.New(cfg, logger, pool, rdb)
	if err != nil {
		return err
	}
	defer app.Close()

	// Create the signal context before serving so housekeeping runs from
	// startup and stops on shutdown, after the HTTP server has drained.
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app.StartHousekeeping(signalCtx)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		return fmt.Errorf("http listen: %w", err)
	}
	httpServer := &http.Server{
		Handler:           app.Handler(),
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	logger.Info("api listening", "addr", listener.Addr().String(), "env", cfg.AppEnv)
	return serve(signalCtx, listener, httpServer, logger, shutdownTimeout)
}

// serve runs srv on ln until ctx is cancelled or the server fails, then drains
// in-flight requests within timeout before returning.
func serve(ctx context.Context, ln net.Listener, srv *http.Server, logger *slog.Logger, timeout time.Duration) error {
	if logger == nil {
		logger = slog.Default()
	}
	if timeout <= 0 {
		timeout = shutdownTimeout
	}
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- srv.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		logger.Info("api stopped")
		return nil
	}
}
