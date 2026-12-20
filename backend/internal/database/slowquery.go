package database

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	sqlStringLiteral  = regexp.MustCompile(`'(?:''|[^'])*'`)
	sqlNumericLiteral = regexp.MustCompile(`(^|[^$0-9A-Za-z_])([0-9]+(?:\.[0-9]+)?)`)
)

// NormalizeSQL reduces a SQL statement to a safe log form: string and numeric
// literals are replaced with ?, bind placeholders ($1) are preserved, and
// whitespace is collapsed.
func NormalizeSQL(sql string) string {
	normalized := sqlStringLiteral.ReplaceAllString(sql, "?")
	normalized = sqlNumericLiteral.ReplaceAllString(normalized, "${1}?")
	return strings.Join(strings.Fields(normalized), " ")
}

type queryStartKey struct{}

type queryStartInfo struct {
	started time.Time
	sql     string
}

// slowQueryTracer is a pgx.QueryTracer that logs queries slower than the
// configured threshold. It records only the normalized statement and duration
// and never the bound arguments (D89).
type slowQueryTracer struct {
	logger    *slog.Logger
	threshold time.Duration
}

func newSlowQueryTracer(logger *slog.Logger, threshold time.Duration) *slowQueryTracer {
	if logger == nil {
		logger = slog.Default()
	}
	return &slowQueryTracer{logger: logger, threshold: threshold}
}

func (t *slowQueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	info := queryStartInfo{started: time.Now(), sql: data.SQL}
	return context.WithValue(ctx, queryStartKey{}, info)
}

func (t *slowQueryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if t == nil || t.threshold <= 0 {
		return
	}
	info, ok := ctx.Value(queryStartKey{}).(queryStartInfo)
	if !ok {
		return
	}
	elapsed := time.Since(info.started)
	if elapsed <= t.threshold {
		return
	}
	t.logger.WarnContext(ctx, "slow database query",
		"duration_ms", float64(elapsed.Microseconds())/1000.0,
		"statement", NormalizeSQL(info.sql),
	)
}
