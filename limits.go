package pricecutter

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// RedisUsageTracker implements UsageTracker using Redis.
// Recommended for high-concurrency environments.
type RedisUsageTracker struct {
	client *redis.Client
	prefix string
}

// NewRedisUsageTracker creates a new Redis usage tracker.
func NewRedisUsageTracker(client *redis.Client, prefix string) *RedisUsageTracker {
	if prefix == "" {
		prefix = "pricecutter:limits:"
	}
	return &RedisUsageTracker{
		client: client,
		prefix: prefix,
	}
}

// globalKey returns the Redis key for a rule's global usage.
func (r *RedisUsageTracker) globalKey(ruleID string) string {
	return r.prefix + "global:" + ruleID
}

// userKey returns the Redis key for a user's usage of a rule.
func (r *RedisUsageTracker) userKey(ruleID, userID string) string {
	return r.prefix + "user:" + userID + ":" + ruleID
}

// checkAndIncrScript matches the logic: check limit, if ok, increment.
var checkAndIncrScript = redis.NewScript(`
local key = KEYS[1]
local max = tonumber(ARGV[1])
local current = tonumber(redis.call('GET', key) or '0')

if max > 0 and current >= max then
    return 0
end

redis.call('INCR', key)
return 1
`)

// IncrementGlobalUsage atomically checks and increments global usage.
func (r *RedisUsageTracker) IncrementGlobalUsage(ctx context.Context, ruleID string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}

	result, err := checkAndIncrScript.Run(ctx, r.client, []string{r.globalKey(ruleID)}, limit).Int()
	if err != nil {
		return false, fmt.Errorf("redis usage check: %w", err)
	}
	return result == 1, nil
}

// IncrementUserUsage atomically checks and increments user-specific usage.
func (r *RedisUsageTracker) IncrementUserUsage(ctx context.Context, ruleID string, userID string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}

	result, err := checkAndIncrScript.Run(ctx, r.client, []string{r.userKey(ruleID, userID)}, limit).Int()
	if err != nil {
		return false, fmt.Errorf("redis user usage check: %w", err)
	}
	return result == 1, nil
}

// GetGlobalUsage retrieves the current global usage count (helper method).
func (r *RedisUsageTracker) GetGlobalUsage(ctx context.Context, ruleID string) (int, error) {
	val, err := r.client.Get(ctx, r.globalKey(ruleID)).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(val)
}
