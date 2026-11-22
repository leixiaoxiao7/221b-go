package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// IdempotentChecker 幂等检查器，用于去重Alert
type IdempotentChecker struct {
	client *redis.Client
}

// NewIdempotentChecker 创建幂等检查器
func NewIdempotentChecker(addr string, password string, db int) *IdempotentChecker {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	return &IdempotentChecker{client: client}
}

// IsProcessed 检查alert是否已处理
func (c *IdempotentChecker) IsProcessed(ctx context.Context, alertID string) bool {
	key := fmt.Sprintf("alert:processed:%s", alertID)
	val, err := c.client.Get(ctx, key).Result()
	if err != nil {
		return false
	}
	return val == "1"
}

// MarkProcessed 标记alert为已处理
func (c *IdempotentChecker) MarkProcessed(ctx context.Context, alertID string, ttl time.Duration) error {
	key := fmt.Sprintf("alert:processed:%s", alertID)
	return c.client.Set(ctx, key, "1", ttl).Err()
}

// Close 关闭Redis连接
func (c *IdempotentChecker) Close() error {
	return c.client.Close()
}
