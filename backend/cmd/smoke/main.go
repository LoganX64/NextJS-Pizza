package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/smoke"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smoke:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := loadDotEnv(); err != nil {
		return err
	}
	cfg, err := smoke.ConfigFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	runner, err := smoke.New(cfg, os.Stdout, nil)
	if err != nil {
		return err
	}
	return runner.Run(context.Background())
}

func loadDotEnv() error {
	env := strings.TrimSpace(os.Getenv("APP_ENV"))
	if env != "" && env != config.EnvDevelopment {
		return nil
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	return nil
}
