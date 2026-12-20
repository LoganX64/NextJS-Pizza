// Command seed idempotently seeds the catalog, opening hours, pricing options
// and configured bootstrap accounts. Demo orders are added only when
// SEED_DEMO_DATA=true in non-production environments (plan.md T2.7).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/logging"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/seed"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(cfg.LogLevel, os.Stdout)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if _, err := seed.Run(ctx, pool, cfg, logger); err != nil {
		return err
	}
	return nil
}
