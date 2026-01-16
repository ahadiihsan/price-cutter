package pricecutter

import (
	"log/slog"
)

// Option is a functional option for configuring the Engine.
type Option func(*engineConfig)

// engineConfig holds the configuration for the Engine.
type engineConfig struct {
	logger       *slog.Logger
	usageTracker UsageTracker
	ruleRepo     RuleRepository
}

// defaultConfig returns the default engine configuration.
func defaultConfig() *engineConfig {
	return &engineConfig{
		logger:       slog.Default(),
		usageTracker: NewInMemoryUsageTracker(), // Default to safe in-memory tracker
	}
}

// WithLogger sets a custom logger for the engine.
func WithLogger(logger *slog.Logger) Option {
	return func(c *engineConfig) {
		c.logger = logger
	}
}

// WithUsageTracker sets the UsageTracker implementation.
// Use this to plug in Redis (for distributed) or SQL/NoSQL implementations.
func WithUsageTracker(tracker UsageTracker) Option {
	return func(c *engineConfig) {
		c.usageTracker = tracker
	}
}

// WithRuleRepository sets the RuleRepository implementation.
// This allows the engine to fetch rules from external sources if needed.
func WithRuleRepository(repo RuleRepository) Option {
	return func(c *engineConfig) {
		c.ruleRepo = repo
	}
}
