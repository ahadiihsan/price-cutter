package pricecutter

import "errors"

// Sentinel errors for the promotion engine.
var (
	// ErrRuleSyntax indicates the CEL expression has invalid syntax.
	ErrRuleSyntax = errors.New("invalid CEL syntax")

	// ErrRuleNotFound indicates the requested rule does not exist.
	ErrRuleNotFound = errors.New("rule not found")

	// ErrRuntimeEval indicates an error occurred during CEL expression evaluation.
	ErrRuntimeEval = errors.New("CEL runtime evaluation error")

	// ErrLimitExceeded indicates the global usage limit for a rule has been reached.
	ErrLimitExceeded = errors.New("global usage limit exceeded")

	// ErrInvalidType indicates the CEL expression returned a non-boolean value.
	ErrInvalidType = errors.New("CEL expression must return bool")

	// ErrRuleExists indicates a rule with the same ID already exists.
	ErrRuleExists = errors.New("rule already exists")

	// ErrEmptyRuleID indicates the rule ID is empty.
	ErrEmptyRuleID = errors.New("rule ID cannot be empty")

	// ErrEmptyCondition indicates the rule condition is empty.
	ErrEmptyCondition = errors.New("rule condition cannot be empty")

	// ErrRedisUnavailable indicates the Redis connection is not available.
	ErrRedisUnavailable = errors.New("redis connection unavailable")
)

// RuleError wraps an error with additional rule context.
type RuleError struct {
	RuleID   string
	RuleName string
	Op       string
	Err      error
}

// Error implements the error interface.
func (e *RuleError) Error() string {
	if e.RuleName != "" {
		return e.Op + " rule " + e.RuleID + " (" + e.RuleName + "): " + e.Err.Error()
	}
	return e.Op + " rule " + e.RuleID + ": " + e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *RuleError) Unwrap() error {
	return e.Err
}

// NewRuleError creates a new RuleError.
func NewRuleError(ruleID, ruleName, op string, err error) *RuleError {
	return &RuleError{
		RuleID:   ruleID,
		RuleName: ruleName,
		Op:       op,
		Err:      err,
	}
}

// EvaluationError wraps an error that occurred during rule evaluation.
type EvaluationError struct {
	RuleID string
	Stage  string // "compile", "evaluate", "limit_check"
	Err    error
}

// Error implements the error interface.
func (e *EvaluationError) Error() string {
	return "evaluation error at " + e.Stage + " for rule " + e.RuleID + ": " + e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *EvaluationError) Unwrap() error {
	return e.Err
}
