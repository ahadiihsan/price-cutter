# Price-Cutter 🏷️

A high-performance, generic Rules Evaluation Engine for e-commerce promotions using Google CEL (Common Expression Language). Unlike traditional systems that hardcode promotion logic, Price-Cutter allows dynamic, runtime definition of complex promotion rules.

## ✨ Features

- **CEL-Based Rules**: Define conditions using the safe, non-Turing-complete CEL language
- **AST Caching**: Compile expressions once, evaluate millions of times for blazing performance
- **Conflict Resolution Strategies**: 
  - `STACKABLE`: Apply all matching rules (combine discounts)
  - `EXCLUSIVE`: Stop evaluating when highest-priority rule matches  
  - `BEST_VALUE`: Automatically select the rule with maximum discount
- **Global Usage Limits**: Redis-backed distributed counters for "First 1000 users" promotions
- **Time-Based Validity**: Schedule promotions with `ValidFrom` and `ValidUntil`
- **Observability**: Structured logging with `slog`, evaluation latency tracking

## 📊 Performance

Benchmarked on Apple M1 Pro:

| Scenario | Rules | Performance |
|----------|-------|-------------|
| Simple evaluation | 100 | ~38,000 ops/sec |
| Complex conditions | 2 | ~357,000 ops/sec |
| Exclusive strategy | 20 | ~576,000 ops/sec |
| 1000 rules | 1000 | ~4,500 ops/sec |

The engine uses compiled CEL programs, not string-based evaluation, ensuring consistent sub-millisecond response times.

## 🚀 Installation

```bash
go get github.com/ahadiihsan/price-cutter
```

## 📖 Quick Start

```go
package main

import (
    "context"
    "fmt"
    "time"

    pricecutter "github.com/ahadiihsan/price-cutter"
)

func main() {
    // Create engine
    engine, _ := pricecutter.NewEngine()

    // Add a percentage discount rule
    engine.AddRule(pricecutter.Rule{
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

    // Add a VIP-exclusive rule
    engine.AddRule(pricecutter.Rule{
        ID:        "vip-discount",
        Name:      "VIP 20% Off",
        Condition: `cart.total >= 200 && user.tags.exists(t, t == "vip")`,
        Effect: pricecutter.Effect{
            Type:  pricecutter.EffectTypePercentageDiscount,
            Value: 20,
        },
        Strategy: pricecutter.StrategyStackable,
    })

    // Evaluate against a cart
    ctx := context.Background()
    proposal, _ := engine.Evaluate(ctx, pricecutter.EvaluationContext{
        Cart: pricecutter.Cart{
            Items: []pricecutter.CartItem{
                {SKU: "SHIRT-001", Price: 150, Quantity: 2},
            },
            Subtotal: 300,
            Currency: "USD",
        },
        User: pricecutter.User{
            ID:   "user-123",
            Tags: []string{"vip"},
        },
        Environment: pricecutter.Environment{
            Now: time.Now(),
        },
    })

    fmt.Printf("Original: $%.2f\n", proposal.OriginalTotal)  // $300.00
    fmt.Printf("Discount: $%.2f\n", proposal.TotalDiscount)  // $90.00 (10% + 20%)
    fmt.Printf("Final: $%.2f\n", proposal.FinalTotal)        // $210.00
}
```

## 🎯 CEL Expression Examples

```go
// Simple threshold
"cart.total >= 100"

// VIP users only
`user.tags.exists(t, t == "vip")`

// Combined conditions
`cart.total >= 500 && user.tier == "gold"`

// Time-based (happy hour)
"environment.hour >= 18 && environment.hour <= 22"

// Category check
`cart.items.exists(i, i.category == "electronics")`

// Regional promotion
`environment.region == "US" && cart.total >= 50`
```

## 🏗️ Hexagonal Architecture

Price-Cutter follows the **Ports and Adapters** (Hexagonal) pattern to ensure it is production-ready for both simple and massive scale deployments. The core logic is decoupled from infrastructure concerns.

### Interfaces (Ports)

- **`RuleRepository`**: Handles fetching rule logic (READ path). Can be backed by SQL, NoSQL, or Git.
- **`UsageTracker`**: Handles usage limits (WRITE path). Can be an in-memory map or Redis.

### Adapters

- **In-Memory** (Default): Fast, zero-setup, perfect for single-instance apps or testing.
- **Redis** (`RedisUsageTracker`): Distributed, atomic, high-concurrency safe.

## 🤔 Trade-offs: Which Driver Should I Use?

| Driver | Best For | Pros | Cons |
|--------|----------|------|------|
| **Redis** (Recommended) | High traffic (>1k ops/sec), Distributed systems | Atomic, Scalable, Durable | Requires Redis infrastructure |
| **In-Memory** | Startups, Testing, Single-instance | Zero setup, Fastest latency | State lost on restart, Not distributed |
| **SQL/NoSQL** | Strict consistency, Moderate traffic | Simplifies infra stack | Higher latency on writes |

**Recommendation**: Use Redis if you need to enforce "First 1000 users" limits across multiple server instances. Use In-Memory if you just need logic evaluation without global interaction limits.

## ⚙️ Configuration Options

```go
import (
    "log/slog"
    "github.com/redis/go-redis/v9"
)

// Standard (In-Memory Tracker)
engine, _ := pricecutter.NewEngine()

// With Redis Usage Tracker (Distributed)
redisClient := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
tracker := pricecutter.NewRedisUsageTracker(redisClient, "myapp:promo:")

engine, _ := pricecutter.NewEngine(
    pricecutter.WithUsageTracker(tracker),
    pricecutter.WithLogger(slog.Default()),
)
```

## 📚 API Reference

### Rule

```go
type Rule struct {
    ID             string     // Unique identifier
    Name           string     // Human-readable name
    Condition      string     // CEL expression (must return bool)
    Effect         Effect     // What happens when condition is true
    Strategy       Strategy   // STACKABLE, EXCLUSIVE, or BEST_VALUE
    Priority       int        // Higher = evaluated first
    MaxGlobalUsage int        // 0 = unlimited (requires Redis)
    ValidFrom      *time.Time // Optional start time
    ValidUntil     *time.Time // Optional end time
}
```

### Effect Types

| Type | Description |
|------|-------------|
| `percentage_discount` | Discount as % of cart/SKU total |
| `fixed_discount` | Fixed amount off |
| `free_shipping` | Waive shipping costs |
| `buy_x_get_y` | Buy X items, get Y free |
| `free_item` | Add free item to cart |

### Strategies

- **STACKABLE**: All matching rules apply. Discounts combine.
- **EXCLUSIVE**: First (highest priority) matching exclusive rule wins. Lower priority rules skipped.
- **BEST_VALUE**: Evaluate all matching rules, apply only the one giving maximum discount.

## 🧪 Testing

```bash
# Run all tests
go test -v -race ./...

# Run benchmarks
go test -bench=. -benchmem ./...

# Check coverage
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## 📋 Requirements

- Go 1.22+
- Redis (optional, for global usage limits)

## 📄 License

MIT License
