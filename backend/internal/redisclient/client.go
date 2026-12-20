// Package redisclient builds the Redis client used for rate limiting.
package redisclient

import (
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

// New creates a Redis client from configuration. It does not connect eagerly;
// the API fails open when Redis is unreachable (D20).
func New(cfg *config.Config) (*redis.Client, error) {
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if cfg.RedisPassword != "" {
		opts.Password = cfg.RedisPassword
	}
	opts.DialTimeout = cfg.RedisDialTimeout
	opts.ReadTimeout = cfg.RedisDialTimeout
	opts.WriteTimeout = cfg.RedisDialTimeout
	opts.MaxRetries = 1
	opts.ContextTimeoutEnabled = true
	return redis.NewClient(opts), nil
}
