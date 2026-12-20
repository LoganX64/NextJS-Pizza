// Package logging builds the structured JSON logger used by the API.
package logging

import (
	"io"
	"log/slog"
)

// New returns a JSON slog logger at the given level writing to w.
func New(level slog.Level, w io.Writer) *slog.Logger {
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(handler)
}
