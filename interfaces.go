package pricecutter

import "context"

// RuleRepository handles the READ path (Fetching the logic).
// Implementations can be backed by SQL, NoSQL, or any other storage.
type RuleRepository interface {
	// GetRule fetches a rule by its ID.
	GetRule(ctx context.Context, ruleID string) (*Rule, error)
}

// UsageTracker handles the WRITE path (Counting usage limits).
// Implementations can use Redis (for high concurrency) or SQL/NoSQL (strict consistency).
type UsageTracker interface {
	// IncrementGlobalUsage increments the global usage count for a rule.
	// Returns true if the increment was successful (limit not reached).
	IncrementGlobalUsage(ctx context.Context, ruleID string, limit int) (bool, error)

	// IncrementUserUsage increments the usage count for a specific user and rule.
	// Returns true if the user has not exceeded their personal limit.
	IncrementUserUsage(ctx context.Context, ruleID string, userID string, limit int) (bool, error)
}
