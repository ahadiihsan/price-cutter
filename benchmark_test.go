package pricecutter

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// BenchmarkEvaluate benchmarks the rule evaluation with AST caching.
func BenchmarkEvaluate(b *testing.B) {
	engine, err := NewEngine()
	if err != nil {
		b.Fatalf("NewEngine() error = %v", err)
	}

	// Add 100 rules for realistic benchmark
	for i := 0; i < 100; i++ {
		rule := Rule{
			ID:        fmt.Sprintf("rule-%d", i),
			Name:      fmt.Sprintf("Rule %d", i),
			Condition: fmt.Sprintf("cart.total >= %d", i*10),
			Effect:    Effect{Type: EffectTypePercentageDiscount, Value: float64(i % 30)},
			Strategy:  StrategyStackable,
			Priority:  i,
		}
		if err := engine.AddRule(rule); err != nil {
			b.Fatalf("AddRule() error = %v", err)
		}
	}

	input := EvaluationContext{
		Cart: Cart{
			Items: []CartItem{
				{SKU: "SKU-001", Price: 100, Quantity: 2},
				{SKU: "SKU-002", Price: 50, Quantity: 3},
			},
			Subtotal: 350,
			Currency: "USD",
		},
		User: User{
			ID:   "user-123",
			Tags: []string{"vip", "premium"},
			Tier: "gold",
		},
		Environment: Environment{
			Now:        time.Now(),
			Region:     "US",
			ClientType: "web",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, err := engine.Evaluate(ctx, input)
		if err != nil {
			b.Fatalf("Evaluate() error = %v", err)
		}
	}
}

// BenchmarkEvaluateParallel benchmarks parallel evaluation.
func BenchmarkEvaluateParallel(b *testing.B) {
	engine, _ := NewEngine()

	for i := 0; i < 50; i++ {
		engine.AddRule(Rule{
			ID:        fmt.Sprintf("rule-%d", i),
			Name:      fmt.Sprintf("Rule %d", i),
			Condition: fmt.Sprintf("cart.total >= %d", i*10),
			Effect:    Effect{Type: EffectTypePercentageDiscount, Value: float64(i % 20)},
			Strategy:  StrategyStackable,
			Priority:  i,
		})
	}

	input := EvaluationContext{
		Cart:        Cart{Subtotal: 500, Currency: "USD"},
		User:        User{ID: "user-123", Tags: []string{"vip"}},
		Environment: Environment{Now: time.Now()},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			engine.Evaluate(ctx, input)
		}
	})
}

// BenchmarkAddRule benchmarks rule compilation.
func BenchmarkAddRule(b *testing.B) {
	conditions := []string{
		"cart.total >= 100",
		`cart.total >= 500 && user.tags.exists(t, t == "vip")`,
		"cart.total >= 1000 && user.tier == 'gold'",
		"environment.hour >= 18 && environment.hour <= 22",
		`cart.items.exists(i, i.category == "electronics")`,
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		engine, _ := NewEngine()
		for j, cond := range conditions {
			engine.AddRule(Rule{
				ID:        fmt.Sprintf("rule-%d-%d", i, j),
				Condition: cond,
				Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 10},
			})
		}
	}
}

// BenchmarkComplexCondition benchmarks evaluation of complex CEL expressions.
func BenchmarkComplexCondition(b *testing.B) {
	engine, _ := NewEngine()

	// Add complex rules with various CEL features
	engine.AddRule(Rule{
		ID:   "complex-1",
		Name: "Complex VIP + Cart Value",
		Condition: `cart.total >= 100 && 
			user.tags.exists(t, t == "vip") && 
			environment.hour >= 9 && 
			environment.hour <= 21`,
		Effect:   Effect{Type: EffectTypePercentageDiscount, Value: 15},
		Strategy: StrategyStackable,
	})

	engine.AddRule(Rule{
		ID:        "complex-2",
		Name:      "High Value + Premium",
		Condition: `cart.total >= 500 && user.tier == "premium"`,
		Effect:    Effect{Type: EffectTypePercentageDiscount, Value: 20},
		Strategy:  StrategyStackable,
	})

	input := EvaluationContext{
		Cart: Cart{
			Items: []CartItem{
				{SKU: "A", Price: 200, Quantity: 1, Category: "electronics"},
				{SKU: "B", Price: 150, Quantity: 2, Category: "accessories"},
			},
			Subtotal: 500,
			Currency: "USD",
		},
		User: User{
			ID:   "user-vip",
			Tags: []string{"vip", "loyal"},
			Tier: "premium",
		},
		Environment: Environment{
			Now:        time.Date(2024, 1, 15, 14, 0, 0, 0, time.UTC),
			Region:     "US",
			ClientType: "mobile",
		},
	}

	ctx := context.Background()

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		engine.Evaluate(ctx, input)
	}
}

// BenchmarkManyRules tests performance with a large number of rules.
func BenchmarkManyRules(b *testing.B) {
	ruleCounts := []int{10, 50, 100, 500, 1000}

	for _, count := range ruleCounts {
		b.Run(fmt.Sprintf("rules_%d", count), func(b *testing.B) {
			engine, _ := NewEngine()

			for i := 0; i < count; i++ {
				engine.AddRule(Rule{
					ID:        fmt.Sprintf("rule-%d", i),
					Condition: fmt.Sprintf("cart.total >= %d", (i*10)%5000),
					Effect:    Effect{Type: EffectTypePercentageDiscount, Value: float64(i % 25)},
					Strategy:  StrategyStackable,
					Priority:  i,
				})
			}

			input := EvaluationContext{
				Cart:        Cart{Subtotal: 1000, Currency: "USD"},
				User:        User{ID: "test"},
				Environment: Environment{Now: time.Now()},
			}

			ctx := context.Background()

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				engine.Evaluate(ctx, input)
			}
		})
	}
}

// BenchmarkStrategyComparison compares performance of different strategies.
func BenchmarkStrategyComparison(b *testing.B) {
	strategies := map[string]Strategy{
		"stackable":  StrategyStackable,
		"exclusive":  StrategyExclusive,
		"best_value": StrategyBestValue,
	}

	for name, strategy := range strategies {
		b.Run(name, func(b *testing.B) {
			engine, _ := NewEngine()

			for i := 0; i < 20; i++ {
				engine.AddRule(Rule{
					ID:        fmt.Sprintf("rule-%d", i),
					Condition: "true",
					Effect:    Effect{Type: EffectTypePercentageDiscount, Value: float64(i + 5)},
					Strategy:  strategy,
					Priority:  i,
				})
			}

			input := EvaluationContext{
				Cart:        Cart{Subtotal: 500, Currency: "USD"},
				User:        User{ID: "test"},
				Environment: Environment{Now: time.Now()},
			}

			ctx := context.Background()

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				engine.Evaluate(ctx, input)
			}
		})
	}
}
