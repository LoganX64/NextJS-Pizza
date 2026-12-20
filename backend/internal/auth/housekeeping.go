package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Housekeeper periodically removes stale auth rows (expired/consumed OTPs and
// used/expired action tokens) so the tables stay bounded.
type Housekeeper struct {
	svc      *Service
	interval time.Duration
	logger   *slog.Logger
}

// NewHousekeeper creates a Housekeeper. A non-positive interval defaults to one
// hour and a nil logger falls back to slog.Default.
func NewHousekeeper(svc *Service, interval time.Duration, logger *slog.Logger) *Housekeeper {
	if interval <= 0 {
		interval = time.Hour
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Housekeeper{svc: svc, interval: interval, logger: logger}
}

// Run executes cleanup immediately, then every interval until ctx is done.
func (h *Housekeeper) Run(ctx context.Context) {
	if h == nil {
		return
	}
	interval := h.interval
	if interval <= 0 {
		interval = time.Hour
	}
	logger := h.logger
	if logger == nil {
		logger = slog.Default()
	}

	h.run(ctx, logger)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.run(ctx, logger)
		}
	}
}

// RunOnce performs a single cleanup pass and logs its outcome. It is exposed
// for tests and for callers that want to trigger cleanup on demand.
func (h *Housekeeper) RunOnce(ctx context.Context) CleanupResult {
	if h == nil {
		return CleanupResult{}
	}
	logger := h.logger
	if logger == nil {
		logger = slog.Default()
	}
	return h.run(ctx, logger)
}

func (h *Housekeeper) run(ctx context.Context, logger *slog.Logger) CleanupResult {
	if h.svc == nil {
		return CleanupResult{}
	}
	result, err := h.svc.CleanupAuthData(ctx)
	if err != nil {
		logger.WarnContext(ctx, "auth cleanup failed", "error_type", fmt.Sprintf("%T", err))
		return CleanupResult{}
	}
	logger.InfoContext(ctx, "auth cleanup completed",
		"stale_otps", result.StaleOTPs,
		"excess_otps", result.ExcessOTPs,
		"stale_action_tokens", result.StaleActionTokens,
	)
	return result
}
