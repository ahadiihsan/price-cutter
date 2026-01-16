package pricecutter

import (
	"context"
	"testing"
	"time"
)

func TestEvaluateMaxUserUsage(t *testing.T) {
	engine, _ := NewEngine()

	// Add rule with MaxUserUsage = 1
	engine.AddRule(Rule{
		ID:           "once-per-user",
		Name:         "One time offer",
		Condition:    "true",
		Effect:       Effect{Type: EffectTypePercentageDiscount, Value: 50},
		Strategy:     StrategyStackable,
		MaxUserUsage: 1,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	// First evaluation: Should apply
	proposal1, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("First Evaluate() error = %v", err)
	}
	if len(proposal1.AppliedRules) != 1 {
		t.Errorf("First eval: rules applied = %d, want 1", len(proposal1.AppliedRules))
	}

	// Second evaluation: Should NOT apply
	proposal2, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Second Evaluate() error = %v", err)
	}
	if len(proposal2.AppliedRules) != 0 {
		t.Errorf("Second eval: rules applied = %d, want 0", len(proposal2.AppliedRules))
	}

	// Different user: Should apply
	input2 := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-2"},
		Environment: Environment{Now: time.Now()},
	}
	proposal3, err := engine.Evaluate(ctx, input2)
	if err != nil {
		t.Fatalf("Third Evaluate() error = %v", err)
	}
	if len(proposal3.AppliedRules) != 1 {
		t.Errorf("Third eval (new user): rules applied = %d, want 1", len(proposal3.AppliedRules))
	}
}
