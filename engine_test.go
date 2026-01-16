package pricecutter

import (
	"context"
	"testing"
	"time"
)

func TestNewEngine(t *testing.T) {
	engine, err := NewEngine()
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	if engine == nil {
		t.Fatal("NewEngine() returned nil engine")
	}
}

func TestAddRule(t *testing.T) {
	engine, _ := NewEngine()

	tests := []struct {
		name    string
		rule    Rule
		wantErr error
	}{
		{
			name: "valid simple rule",
			rule: Rule{
				ID:        "test-1",
				Name:      "10% off on orders over $100",
				Condition: "cart.total >= 100",
				Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
				Strategy:  StrategyStackable,
			},
			wantErr: nil,
		},
		{
			name: "valid complex rule with exists",
			rule: Rule{
				ID:        "test-2",
				Name:      "VIP 20% discount",
				Condition: `cart.total >= 500 && user.tags.exists(t, t == "vip")`,
				Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 20},
				Strategy:  StrategyExclusive,
			},
			wantErr: nil,
		},
		{
			name: "empty rule ID",
			rule: Rule{
				Condition: "true",
			},
			wantErr: ErrEmptyRuleID,
		},
		{
			name: "empty condition",
			rule: Rule{
				ID: "test-empty-cond",
			},
			wantErr: ErrEmptyCondition,
		},
		{
			name: "invalid CEL syntax",
			rule: Rule{
				ID:        "test-invalid",
				Name:      "Invalid Rule",
				Condition: "cart.total >= ", // incomplete expression
			},
			wantErr: ErrRuleSyntax,
		},
		{
			name: "non-boolean return type",
			rule: Rule{
				ID:        "test-non-bool",
				Name:      "Non-boolean Rule",
				Condition: "cart.total + 10", // returns int, not bool
			},
			wantErr: ErrInvalidType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := engine.AddRule(tt.rule)
			if tt.wantErr != nil {
				if err == nil {
					t.Errorf("AddRule() expected error containing %v, got nil", tt.wantErr)
					return
				}
				// Check if error wraps the expected error
				if !containsError(err, tt.wantErr) {
					t.Errorf("AddRule() error = %v, want error containing %v", err, tt.wantErr)
				}
			} else if err != nil {
				t.Errorf("AddRule() unexpected error = %v", err)
			}
		})
	}
}

func TestAddRuleDuplicate(t *testing.T) {
	engine, _ := NewEngine()

	rule := Rule{
		ID:        "dup-test",
		Name:      "Duplicate Test",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
	}

	if err := engine.AddRule(rule); err != nil {
		t.Fatalf("First AddRule() error = %v", err)
	}

	err := engine.AddRule(rule)
	if !containsError(err, ErrRuleExists) {
		t.Errorf("Second AddRule() error = %v, want %v", err, ErrRuleExists)
	}
}

func TestRemoveRule(t *testing.T) {
	engine, _ := NewEngine()

	rule := Rule{
		ID:        "remove-test",
		Name:      "Remove Test",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
	}

	engine.AddRule(rule)

	if err := engine.RemoveRule(rule.ID); err != nil {
		t.Errorf("RemoveRule() error = %v", err)
	}

	if err := engine.RemoveRule("non-existent"); err != ErrRuleNotFound {
		t.Errorf("RemoveRule() error = %v, want %v", err, ErrRuleNotFound)
	}
}

func TestEvaluateSimpleCondition(t *testing.T) {
	engine, _ := NewEngine()

	// Add rule: 10% off for orders >= $100
	engine.AddRule(Rule{
		ID:        "min-100",
		Name:      "10% off $100+",
		Condition: "cart.total >= 100",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
		Strategy:  StrategyStackable,
	})

	tests := []struct {
		name         string
		cartTotal    float64
		wantApplied  int
		wantDiscount float64
	}{
		{
			name:         "cart $150 should apply rule",
			cartTotal:    150,
			wantApplied:  1,
			wantDiscount: 15, // 10% of 150
		},
		{
			name:         "cart $50 should not apply rule",
			cartTotal:    50,
			wantApplied:  0,
			wantDiscount: 0,
		},
		{
			name:         "cart exactly $100 should apply rule",
			cartTotal:    100,
			wantApplied:  1,
			wantDiscount: 10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			input := EvaluationContext{
				Cart: Cart{
					Subtotal: tt.cartTotal,
					Currency: "USD",
				},
				User: User{ID: "user-1"},
				Environment: Environment{
					Now: time.Now(),
				},
			}

			proposal, err := engine.Evaluate(ctx, input)
			if err != nil {
				t.Fatalf("Evaluate() error = %v", err)
			}

			if len(proposal.AppliedRules) != tt.wantApplied {
				t.Errorf("AppliedRules count = %d, want %d", len(proposal.AppliedRules), tt.wantApplied)
			}

			if proposal.TotalDiscount != tt.wantDiscount {
				t.Errorf("TotalDiscount = %v, want %v", proposal.TotalDiscount, tt.wantDiscount)
			}
		})
	}
}

func TestEvaluateUserTags(t *testing.T) {
	engine, _ := NewEngine()

	// Add VIP-only rule
	engine.AddRule(Rule{
		ID:        "vip-discount",
		Name:      "VIP 20% off",
		Condition: `user.tags.exists(t, t == "vip")`,
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 20},
		Strategy:  StrategyStackable,
	})

	tests := []struct {
		name        string
		userTags    []string
		wantApplied bool
	}{
		{
			name:        "VIP user should get discount",
			userTags:    []string{"vip", "early-adopter"},
			wantApplied: true,
		},
		{
			name:        "non-VIP user should not get discount",
			userTags:    []string{"regular"},
			wantApplied: false,
		},
		{
			name:        "no tags should not get discount",
			userTags:    nil,
			wantApplied: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			input := EvaluationContext{
				Cart:        Cart{Subtotal: 100, Currency: "USD"},
				User:        User{ID: "user-1", Tags: tt.userTags},
				Environment: Environment{Now: time.Now()},
			}

			proposal, err := engine.Evaluate(ctx, input)
			if err != nil {
				t.Fatalf("Evaluate() error = %v", err)
			}

			applied := len(proposal.AppliedRules) > 0
			if applied != tt.wantApplied {
				t.Errorf("rule applied = %v, want %v", applied, tt.wantApplied)
			}
		})
	}
}

func TestEvaluateStrategyExclusive(t *testing.T) {
	engine, _ := NewEngine()

	// Add multiple rules with different priorities
	engine.AddRule(Rule{
		ID:        "exclusive-high",
		Name:      "Exclusive High Priority",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 30},
		Strategy:  StrategyExclusive,
		Priority:  100,
	})

	engine.AddRule(Rule{
		ID:        "stackable-low",
		Name:      "Stackable Low Priority",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
		Strategy:  StrategyStackable,
		Priority:  50,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	// Should only apply the exclusive rule
	if len(proposal.AppliedRules) != 1 {
		t.Errorf("AppliedRules count = %d, want 1", len(proposal.AppliedRules))
	}

	if proposal.AppliedRules[0].RuleID != "exclusive-high" {
		t.Errorf("Applied rule ID = %s, want exclusive-high", proposal.AppliedRules[0].RuleID)
	}

	if proposal.TotalDiscount != 30 {
		t.Errorf("TotalDiscount = %v, want 30", proposal.TotalDiscount)
	}
}

func TestEvaluateStrategyStackable(t *testing.T) {
	engine, _ := NewEngine()

	engine.AddRule(Rule{
		ID:        "stackable-1",
		Name:      "10% off",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
		Strategy:  StrategyStackable,
		Priority:  100,
	})

	engine.AddRule(Rule{
		ID:        "stackable-2",
		Name:      "$5 off",
		Condition: "true",
		Effect:    Effect{Type: EffectTypeFixedDiscount, Value: 5},
		Strategy:  StrategyStackable,
		Priority:  50,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	if len(proposal.AppliedRules) != 2 {
		t.Errorf("AppliedRules count = %d, want 2", len(proposal.AppliedRules))
	}

	// 10% of 100 = 10, plus $5 = 15
	if proposal.TotalDiscount != 15 {
		t.Errorf("TotalDiscount = %v, want 15", proposal.TotalDiscount)
	}

	if proposal.FinalTotal != 85 {
		t.Errorf("FinalTotal = %v, want 85", proposal.FinalTotal)
	}
}

func TestEvaluateStrategyBestValue(t *testing.T) {
	engine, _ := NewEngine()

	// Two best-value rules - should pick the one with higher discount
	engine.AddRule(Rule{
		ID:        "best-10",
		Name:      "10% off (best value)",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
		Strategy:  StrategyBestValue,
		Priority:  100,
	})

	engine.AddRule(Rule{
		ID:        "best-20",
		Name:      "20% off (best value)",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 20},
		Strategy:  StrategyBestValue,
		Priority:  50,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	// Should only apply the best value (20%)
	if len(proposal.AppliedRules) != 1 {
		t.Errorf("AppliedRules count = %d, want 1", len(proposal.AppliedRules))
	}

	if proposal.AppliedRules[0].RuleID != "best-20" {
		t.Errorf("Applied rule ID = %s, want best-20", proposal.AppliedRules[0].RuleID)
	}

	if proposal.TotalDiscount != 20 {
		t.Errorf("TotalDiscount = %v, want 20", proposal.TotalDiscount)
	}
}

func TestEvaluateTimeValidity(t *testing.T) {
	engine, _ := NewEngine()

	past := time.Now().Add(-24 * time.Hour)
	future := time.Now().Add(24 * time.Hour)

	// Expired rule
	engine.AddRule(Rule{
		ID:         "expired",
		Name:       "Expired Rule",
		Condition:  "true",
		Effect:     Effect{Type: EffectTypePercentageDiscount, Value: 10},
		Strategy:   StrategyStackable,
		ValidUntil: &past,
	})

	// Future rule
	engine.AddRule(Rule{
		ID:        "future",
		Name:      "Future Rule",
		Condition: "true",
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 20},
		Strategy:  StrategyStackable,
		ValidFrom: &future,
	})

	// Active rule
	engine.AddRule(Rule{
		ID:         "active",
		Name:       "Active Rule",
		Condition:  "true",
		Effect:     Effect{Type: EffectTypePercentageDiscount, Value: 15},
		Strategy:   StrategyStackable,
		ValidFrom:  &past,
		ValidUntil: &future,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	// Should only apply the active rule
	if len(proposal.AppliedRules) != 1 {
		t.Errorf("AppliedRules count = %d, want 1", len(proposal.AppliedRules))
	}

	if proposal.AppliedRules[0].RuleID != "active" {
		t.Errorf("Applied rule ID = %s, want active", proposal.AppliedRules[0].RuleID)
	}
}

func TestEvaluateFreeShipping(t *testing.T) {
	engine, _ := NewEngine()

	engine.AddRule(Rule{
		ID:        "free-ship",
		Name:      "Free Shipping over $50",
		Condition: "cart.total >= 50",
		Effect:    Effect{Type: EffectTypeFreeShipping, Value: 10}, // shipping cost
		Strategy:  StrategyStackable,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart:        Cart{Subtotal: 100, Currency: "USD"},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	if !proposal.FreeShipping {
		t.Error("FreeShipping = false, want true")
	}
}

func TestEvaluateTargetSKUs(t *testing.T) {
	engine, _ := NewEngine()

	engine.AddRule(Rule{
		ID:        "sku-discount",
		Name:      "20% off specific SKUs",
		Condition: "true",
		Effect: Effect{
			Type:       EffectTypePercentageDiscount,
			Value:      20,
			TargetSKUs: []string{"SKU-001", "SKU-002"},
		},
		Strategy: StrategyStackable,
	})

	ctx := context.Background()
	input := EvaluationContext{
		Cart: Cart{
			Items: []CartItem{
				{SKU: "SKU-001", Price: 50, Quantity: 1},
				{SKU: "SKU-003", Price: 100, Quantity: 1},
			},
			Subtotal: 150,
			Currency: "USD",
		},
		User:        User{ID: "user-1"},
		Environment: Environment{Now: time.Now()},
	}

	proposal, err := engine.Evaluate(ctx, input)
	if err != nil {
		t.Fatalf("Evaluate() error = %v", err)
	}

	// Should only discount SKU-001 = 20% of $50 = $10
	if proposal.TotalDiscount != 10 {
		t.Errorf("TotalDiscount = %v, want 10", proposal.TotalDiscount)
	}
}

func TestListRules(t *testing.T) {
	engine, _ := NewEngine()

	engine.AddRule(Rule{ID: "a", Name: "Rule A", Condition: "true", Priority: 10})
	engine.AddRule(Rule{ID: "b", Name: "Rule B", Condition: "true", Priority: 50})
	engine.AddRule(Rule{ID: "c", Name: "Rule C", Condition: "true", Priority: 30})

	rules := engine.ListRules()

	if len(rules) != 3 {
		t.Fatalf("ListRules() = %d rules, want 3", len(rules))
	}

	// Should be sorted by priority descending
	if rules[0].ID != "b" || rules[1].ID != "c" || rules[2].ID != "a" {
		t.Errorf("Rules not sorted by priority: %v, %v, %v", rules[0].ID, rules[1].ID, rules[2].ID)
	}
}

func TestRuleCount(t *testing.T) {
	engine, _ := NewEngine()

	if engine.RuleCount() != 0 {
		t.Errorf("RuleCount() = %d, want 0", engine.RuleCount())
	}

	engine.AddRule(Rule{ID: "test", Condition: "true"})

	if engine.RuleCount() != 1 {
		t.Errorf("RuleCount() = %d, want 1", engine.RuleCount())
	}
}

func TestGetRule(t *testing.T) {
	engine, _ := NewEngine()

	rule := Rule{ID: "test", Name: "Test Rule", Condition: "true"}
	engine.AddRule(rule)

	got, ok := engine.GetRule("test")
	if !ok {
		t.Fatal("GetRule() ok = false, want true")
	}
	if got.ID != rule.ID || got.Name != rule.Name {
		t.Errorf("GetRule() = %+v, want %+v", got, rule)
	}

	_, ok = engine.GetRule("non-existent")
	if ok {
		t.Error("GetRule() for non-existent rule ok = true, want false")
	}
}

// Helper function to check if an error contains another error.
func containsError(err, target error) bool {
	if err == nil {
		return target == nil
	}
	if target == nil {
		return false
	}

	// Check direct error string contains
	if err.Error() == target.Error() {
		return true
	}

	// Check if wrapped error matches
	for e := err; e != nil; {
		if e.Error() == target.Error() {
			return true
		}
		if unwrapper, ok := e.(interface{ Unwrap() error }); ok {
			e = unwrapper.Unwrap()
		} else {
			break
		}
	}

	// Check error message contains target message
	return len(target.Error()) > 0 && len(err.Error()) > len(target.Error()) &&
		(err.Error()[:len(target.Error())] == target.Error() ||
			containsSubstring(err.Error(), target.Error()))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Test model methods

func TestCartItemTotal(t *testing.T) {
	item := CartItem{Price: 10.50, Quantity: 3}
	if item.Total() != 31.50 {
		t.Errorf("CartItem.Total() = %v, want 31.50", item.Total())
	}
}

func TestCartTotalItems(t *testing.T) {
	cart := Cart{
		Items: []CartItem{
			{Quantity: 2},
			{Quantity: 3},
		},
	}
	if cart.TotalItems() != 5 {
		t.Errorf("Cart.TotalItems() = %d, want 5", cart.TotalItems())
	}
}

func TestCartHasSKU(t *testing.T) {
	cart := Cart{Items: []CartItem{{SKU: "ABC-123"}}}
	if !cart.HasSKU("ABC-123") {
		t.Error("Cart.HasSKU() = false, want true")
	}
	if cart.HasSKU("XYZ-999") {
		t.Error("Cart.HasSKU() = true, want false")
	}
}

func TestUserHasTag(t *testing.T) {
	user := User{Tags: []string{"vip", "premium"}}
	if !user.HasTag("vip") {
		t.Error("User.HasTag() = false, want true")
	}
	if user.HasTag("regular") {
		t.Error("User.HasTag() = true, want false")
	}
}

func TestRuleIsValid(t *testing.T) {
	now := time.Now()
	past := now.Add(-24 * time.Hour)
	future := now.Add(24 * time.Hour)

	tests := []struct {
		name       string
		validFrom  *time.Time
		validUntil *time.Time
		want       bool
	}{
		{"no constraints", nil, nil, true},
		{"valid from past", &past, nil, true},
		{"valid from future", &future, nil, false},
		{"valid until future", nil, &future, true},
		{"valid until past", nil, &past, false},
		{"within range", &past, &future, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := Rule{ValidFrom: tt.validFrom, ValidUntil: tt.validUntil}
			if got := rule.IsValid(now); got != tt.want {
				t.Errorf("Rule.IsValid() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProposalDiscountPercentage(t *testing.T) {
	proposal := Proposal{
		OriginalTotal: 100,
		TotalDiscount: 25,
	}
	if proposal.DiscountPercentage() != 25 {
		t.Errorf("Proposal.DiscountPercentage() = %v, want 25", proposal.DiscountPercentage())
	}

	// Test zero division
	proposal.OriginalTotal = 0
	if proposal.DiscountPercentage() != 0 {
		t.Errorf("Proposal.DiscountPercentage() with zero original = %v, want 0", proposal.DiscountPercentage())
	}
}

func TestStrategyString(t *testing.T) {
	tests := []struct {
		strategy Strategy
		want     string
	}{
		{StrategyStackable, "STACKABLE"},
		{StrategyExclusive, "EXCLUSIVE"},
		{StrategyBestValue, "BEST_VALUE"},
		{Strategy(99), "UNKNOWN"},
	}

	for _, tt := range tests {
		if got := tt.strategy.String(); got != tt.want {
			t.Errorf("Strategy.String() = %s, want %s", got, tt.want)
		}
	}
}
