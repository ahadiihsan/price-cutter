package pricecutter_test

import (
	"context"
	"fmt"
	"time"

	pricecutter "github.com/ahadiihsan/price-cutter"
)

func Example() {
	// Create a new engine
	engine, err := pricecutter.NewEngine()
	if err != nil {
		panic(err)
	}

	// Add a simple percentage discount rule
	err = engine.AddRule(pricecutter.Rule{
		ID:        "summer-sale",
		Name:      "Summer Sale 10% Off",
		Condition: "cart.total >= 100",
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypePercentageDiscount,
			Value: 10,
		},
		Strategy: pricecutter.StrategyStackable,
		Priority: 100,
	})
	if err != nil {
		panic(err)
	}

	// Add a VIP-only rule
	err = engine.AddRule(pricecutter.Rule{
		ID:        "vip-discount",
		Name:      "VIP 20% Off",
		Condition: `cart.total >= 200 && user.tags.exists(t, t == "vip")`,
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypePercentageDiscount,
			Value: 20,
		},
		Strategy: pricecutter.StrategyStackable,
		Priority: 50,
	})
	if err != nil {
		panic(err)
	}

	// Evaluate against a cart
	ctx := context.Background()
	proposal, err := engine.Evaluate(ctx, pricecutter.EvaluationContext{
		Cart: pricecutter.Cart{
			Items: []pricecutter.CartItem{
				{SKU: "SHIRT-001", Name: "Blue T-Shirt", Price: 150, Quantity: 2},
			},
			Subtotal: 300,
			Currency: "USD",
		},
		User: pricecutter.User{
			ID:   "user-123",
			Tags: []string{"vip", "loyal"},
		},
		Environment: pricecutter.Environment{
			Now: time.Now(),
		},
	})
	if err != nil {
		panic(err)
	}

	fmt.Printf("Original: $%.2f\n", proposal.OriginalTotal)
	fmt.Printf("Discount: $%.2f\n", proposal.TotalDiscount)
	fmt.Printf("Final: $%.2f\n", proposal.FinalTotal)
	fmt.Printf("Rules Applied: %d\n", len(proposal.AppliedRules))

	// Output:
	// Original: $300.00
	// Discount: $90.00
	// Final: $210.00
	// Rules Applied: 2
}

func ExampleEngine_exclusive() {
	engine, _ := pricecutter.NewEngine()

	// High-priority exclusive rule
	engine.AddRule(pricecutter.Rule{
		ID:        "flash-sale",
		Name:      "Flash Sale 30% Off",
		Condition: "cart.total >= 50",
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypePercentageDiscount,
			Value: 30,
		},
		Strategy: pricecutter.StrategyExclusive, // No other rules will apply
		Priority: 1000,
	})

	// This rule won't apply because flash-sale is exclusive
	engine.AddRule(pricecutter.Rule{
		ID:        "loyalty-bonus",
		Name:      "Loyalty 5% Off",
		Condition: "true",
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypePercentageDiscount,
			Value: 5,
		},
		Strategy: pricecutter.StrategyStackable,
		Priority: 100,
	})

	ctx := context.Background()
	proposal, _ := engine.Evaluate(ctx, pricecutter.EvaluationContext{
		Cart:        pricecutter.Cart{Subtotal: 100, Currency: "USD"},
		User:        pricecutter.User{ID: "user-1"},
		Environment: pricecutter.Environment{Now: time.Now()},
	})

	fmt.Printf("Discount: $%.2f\n", proposal.TotalDiscount)
	fmt.Printf("Rules Applied: %d\n", len(proposal.AppliedRules))
	fmt.Printf("Applied Rule: %s\n", proposal.AppliedRules[0].RuleName)

	// Output:
	// Discount: $30.00
	// Rules Applied: 1
	// Applied Rule: Flash Sale 30% Off
}

func ExampleEngine_bestValue() {
	engine, _ := pricecutter.NewEngine()

	// Multiple best-value rules - engine picks the best one
	engine.AddRule(pricecutter.Rule{
		ID:        "10-percent",
		Name:      "10% Off",
		Condition: "true",
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypePercentageDiscount,
			Value: 10,
		},
		Strategy: pricecutter.StrategyBestValue,
	})

	engine.AddRule(pricecutter.Rule{
		ID:        "25-fixed",
		Name:      "$25 Off",
		Condition: "true",
		Effect: pricecutter.Effect{
			Type:  pricecutter.EffectTypeFixedDiscount,
			Value: 25,
		},
		Strategy: pricecutter.StrategyBestValue,
	})

	ctx := context.Background()

	// For $200 cart: 10% = $20, $25 fixed = $25
	// Best value is $25 fixed
	proposal, _ := engine.Evaluate(ctx, pricecutter.EvaluationContext{
		Cart:        pricecutter.Cart{Subtotal: 200, Currency: "USD"},
		User:        pricecutter.User{ID: "user-1"},
		Environment: pricecutter.Environment{Now: time.Now()},
	})

	fmt.Printf("Best Discount: $%.2f\n", proposal.TotalDiscount)
	fmt.Printf("Applied Rule: %s\n", proposal.AppliedRules[0].RuleName)

	// Output:
	// Best Discount: $25.00
	// Applied Rule: $25 Off
}
