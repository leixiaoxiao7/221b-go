package data

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisConfig holds Redis connection settings.
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// RedisConfigFromEnv reads B221_REDIS_ADDR (default 127.0.0.1:6379), B221_REDIS_PASSWORD, B221_REDIS_DB (default 0).
func RedisConfigFromEnv() RedisConfig {
	addr := os.Getenv("B221_REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	db := 0
	if s := os.Getenv("B221_REDIS_DB"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			db = n
		}
	}
	return RedisConfig{
		Addr:     addr,
		Password: os.Getenv("B221_REDIS_PASSWORD"),
		DB:       db,
	}
}

// NewRedisClient creates a Redis client for idempotency checking.
func NewRedisClient(cfg RedisConfig) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping failed: %w", err)
	}

	return client, nil
}

// AlertIdempotencyKey generates Redis key for alert idempotency check.
// Format: alert:processed:{tenant}:{source}:{alert_id}
func AlertIdempotencyKey(tenantID, source, alertID string) string {
	return fmt.Sprintf("alert:processed:%s:%s:%s", tenantID, source, alertID)
}
