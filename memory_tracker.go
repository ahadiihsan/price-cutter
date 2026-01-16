package pricecutter

import (
	"context"
	"sync"
)

// InMemoryUsageTracker implements UsageTracker using thread-safe maps.
// Suitable for testing, development, or single-instance deployments.
// NOT suitable for distributed deployments (use RedisUsageTracker instead).
type InMemoryUsageTracker struct {
	mu           sync.Mutex
	globalCounts map[string]int
	userCounts   map[string]map[string]int
}

// NewInMemoryUsageTracker creates a new in-memory usage tracker.
func NewInMemoryUsageTracker() *InMemoryUsageTracker {
	return &InMemoryUsageTracker{
		globalCounts: make(map[string]int),
		userCounts:   make(map[string]map[string]int),
	}
}

// IncrementGlobalUsage checks and increments global usage in memory.
func (m *InMemoryUsageTracker) IncrementGlobalUsage(ctx context.Context, ruleID string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	current := m.globalCounts[ruleID]
	if current >= limit {
		return false, nil
	}

	m.globalCounts[ruleID]++
	return true, nil
}

// IncrementUserUsage checks and increments user-specific usage in memory.
func (m *InMemoryUsageTracker) IncrementUserUsage(ctx context.Context, ruleID string, userID string, limit int) (bool, error) {
	if limit <= 0 {
		return true, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	userMap, ok := m.userCounts[ruleID]
	if !ok {
		userMap = make(map[string]int)
		m.userCounts[ruleID] = userMap
	}

	current := userMap[userID]
	if current >= limit {
		return false, nil
	}

	userMap[userID]++
	return true, nil
}
