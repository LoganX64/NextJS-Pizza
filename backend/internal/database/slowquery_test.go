package database

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestNormalizeSQL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "collapses whitespace and replaces literals",
			in:   "SELECT *\n  FROM users\tWHERE email = 'alice@example.com' AND age > 42 AND id = $1",
			want: "SELECT * FROM users WHERE email = ? AND age > ? AND id = $1",
		},
		{
			name: "handles escaped quotes",
			in:   "UPDATE notes SET body = 'it''s fine' WHERE id = $1",
			want: "UPDATE notes SET body = ? WHERE id = $1",
		},
		{
			name: "keeps identifiers with digits",
			in:   "SELECT col1, table2.column3 FROM table2 WHERE x = 3.14",
			want: "SELECT col1, table2.column3 FROM table2 WHERE x = ?",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeSQL(tc.in); got != tc.want {
				t.Fatalf("NormalizeSQL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSlowQueryTracerLogsStatementWithoutBindArgs(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	tracer := newSlowQueryTracer(logger, time.Millisecond)

	const secretArg = "secret.customer@example.com"
	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
		SQL:  "SELECT * FROM users WHERE email = $1 AND note = 'private note'",
		Args: []any{secretArg},
	})
	time.Sleep(5 * time.Millisecond)
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	raw := buf.String()
	if raw == "" {
		t.Fatal("expected a slow query log line")
	}
	if strings.Contains(raw, secretArg) || strings.Contains(raw, "private note") {
		t.Fatalf("slow query log leaked values: %s", raw)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &entry); err != nil {
		t.Fatalf("decode log line: %v (%s)", err, raw)
	}
	if entry["level"] != "WARN" {
		t.Fatalf("level = %v, want WARN", entry["level"])
	}
	if entry["msg"] != "slow database query" {
		t.Fatalf("msg = %v", entry["msg"])
	}
	if entry["statement"] != "SELECT * FROM users WHERE email = $1 AND note = ?" {
		t.Fatalf("statement = %v", entry["statement"])
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Fatalf("missing duration_ms: %v", entry)
	}
}

func TestSlowQueryTracerRespectsThreshold(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	disabled := newSlowQueryTracer(logger, 0)
	ctx := disabled.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	time.Sleep(2 * time.Millisecond)
	disabled.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	if buf.Len() != 0 {
		t.Fatalf("threshold 0 should disable logging, got %s", buf.String())
	}

	fast := newSlowQueryTracer(logger, time.Hour)
	ctx = fast.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{SQL: "SELECT 1"})
	fast.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})
	if buf.Len() != 0 {
		t.Fatalf("fast query should not log, got %s", buf.String())
	}
}
