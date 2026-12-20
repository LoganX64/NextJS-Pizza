package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/LoganX64/NextJS-Pizza/backend/migrations"
)

// ErrNoMigration is returned by Version when no migration has been applied.
var ErrNoMigration = migrate.ErrNilVersion

// MigrationStatus is the migration field reported by /readyz.
type MigrationStatus string

// Migration states exposed by GET /readyz.
const (
	MigrationsUpToDate MigrationStatus = "up_to_date"
	MigrationsPending  MigrationStatus = "pending"
	MigrationsUnknown  MigrationStatus = "unknown"
)

// Readiness is the result of checking PostgreSQL and the embedded migrations.
type Readiness struct {
	DBUp       bool
	Migrations MigrationStatus
	Version    uint
	Latest     uint
	Dirty      bool
}

// LatestMigrationVersion returns the highest numbered migration embedded in
// the binary.
func LatestMigrationVersion() (uint, error) {
	entries, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}
	var latest uint
	for _, name := range entries {
		base := strings.TrimSuffix(name, ".up.sql")
		prefix, _, ok := strings.Cut(base, "_")
		if !ok {
			return 0, fmt.Errorf("invalid migration filename %q", name)
		}
		n, err := strconv.ParseUint(prefix, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid migration version in %q: %w", name, err)
		}
		if uint(n) > latest {
			latest = uint(n)
		}
	}
	return latest, nil
}

func newMigrator(databaseURL string) (*migrate.Migrate, func(), error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("open migration database: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("ping migration database: %w", err)
	}
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("create postgres migration driver: %w", err)
	}
	sourceDriver, err := iofs.New(migrations.FS, ".")
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("create embedded migration source: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", sourceDriver, "postgres", driver)
	if err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("create migrator: %w", err)
	}
	cleanup := func() {
		_, _ = m.Close()
		_ = db.Close()
	}
	return m, cleanup, nil
}

// Up applies all pending embedded migrations.
func Up(databaseURL string) error {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// Down rolls back migrations. steps <= 0 rolls back all applied migrations.
func Down(databaseURL string, steps int) error {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return err
	}
	defer cleanup()
	var downErr error
	if steps <= 0 {
		downErr = m.Down()
	} else {
		downErr = m.Steps(-steps)
	}
	if downErr != nil && !errors.Is(downErr, migrate.ErrNoChange) && !errors.Is(downErr, migrate.ErrNilVersion) && !errors.Is(downErr, os.ErrNotExist) {
		return fmt.Errorf("roll back migrations: %w", downErr)
	}
	return nil
}

// Version returns the currently applied migration version and dirty flag.
// It returns ErrNoMigration when no migration has been applied.
func Version(databaseURL string) (uint, bool, error) {
	m, cleanup, err := newMigrator(databaseURL)
	if err != nil {
		return 0, false, err
	}
	defer cleanup()
	version, dirty, err := m.Version()
	if err != nil {
		if errors.Is(err, migrate.ErrNilVersion) {
			return 0, false, ErrNoMigration
		}
		return 0, false, fmt.Errorf("read migration version: %w", err)
	}
	return version, dirty, nil
}

// CheckReady pings PostgreSQL and compares the applied migration version with
// the latest embedded version. Redis is intentionally not checked (D89).
func CheckReady(ctx context.Context, pool *pgxpool.Pool) Readiness {
	if pool == nil {
		return Readiness{DBUp: false, Migrations: MigrationsUnknown}
	}
	if err := pool.Ping(ctx); err != nil {
		return Readiness{DBUp: false, Migrations: MigrationsUnknown}
	}
	latest, err := LatestMigrationVersion()
	if err != nil {
		return Readiness{DBUp: true, Migrations: MigrationsUnknown}
	}
	result := Readiness{DBUp: true, Latest: latest, Migrations: MigrationsUnknown}

	var version int64
	var dirty bool
	err = pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "42P01") {
			if latest == 0 {
				result.Migrations = MigrationsUpToDate
			} else {
				result.Migrations = MigrationsPending
			}
			return result
		}
		return result
	}

	result.Dirty = dirty
	if dirty || version < 0 {
		result.Migrations = MigrationsUnknown
		return result
	}
	result.Version = uint(version)
	switch {
	case uint(version) == latest:
		result.Migrations = MigrationsUpToDate
	case uint(version) < latest:
		result.Migrations = MigrationsPending
	default:
		result.Migrations = MigrationsUnknown
	}
	return result
}
