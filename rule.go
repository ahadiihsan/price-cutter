package pricecutter

import "time"

// Strategy defines how a rule interacts with other matching rules.
type Strategy int

const (
	// StrategyStackable allows the rule to be combined with other matching rules.
	StrategyStackable Strategy = iota
	// StrategyExclusive stops processing lower-priority rules when this rule matches.
	StrategyExclusive
	// StrategyBestValue evaluates all applicable rules and returns the one giving the biggest discount.
	StrategyBestValue
)

// String returns the string representation of the strategy.
func (s Strategy) String() string {
	switch s {
	case StrategyStackable:
		return "STACKABLE"
	case StrategyExclusive:
		return "EXCLUSIVE"
	case StrategyBestValue:
		return "BEST_VALUE"
	default:
		return "UNKNOWN"
	}
}

// EffectType defines the type of discount or benefit applied.
type EffectType string

const (
	EffectTypePercentageDiscount EffectType = "percentage_discount"
	EffectTypeFixedDiscount      EffectType = "fixed_discount"
	EffectTypeFreeShipping       EffectType = "free_shipping"
	EffectTypeBuyXGetY           EffectType = "buy_x_get_y"
	EffectTypeFreeItem           EffectType = "free_item"
)

// Effect defines what happens when a rule's condition evaluates to true.
type Effect struct {
	// Type specifies the kind of discount/benefit.
	Type EffectType `json:"type"`
	// Value is the discount amount (percentage or fixed amount).
	Value float64 `json:"value"`
	// TargetSKUs limits the effect to specific products. Empty means all products.
	TargetSKUs []string `json:"target_skus,omitempty"`
	// Metadata contains additional effect-specific data.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Rule represents a promotion rule with a CEL-based condition.
type Rule struct {
	// ID is the unique identifier for the rule.
	ID string `json:"id"`
	// Name is a human-readable name for the rule.
	Name string `json:"name"`
	// Condition is the CEL expression that determines if the rule applies.
	// Example: `cart.total >= 5000 && user.tags.exists(t, t == 'vip')`
	Condition string `json:"condition"`
	// Effect defines what happens when the condition is true.
	Effect Effect `json:"effect"`
	// Strategy determines how this rule interacts with other rules.
	Strategy Strategy `json:"strategy"`
	// Priority determines evaluation order. Higher priority = evaluated first.
	Priority int `json:"priority"`
	// MaxGlobalUsage limits how many times this rule can be applied globally.
	// 0 means unlimited. Enforced via UsageTracker.
	MaxGlobalUsage int `json:"max_global_usage,omitempty"`
	// MaxUserUsage limits how many times this rule can be applied per user.
	// 0 means unlimited. Enforced via UsageTracker.
	MaxUserUsage int `json:"max_user_usage,omitempty"`
	// ValidFrom is the start time for when the rule becomes active.
	ValidFrom *time.Time `json:"valid_from,omitempty"`
	// ValidUntil is the end time for when the rule expires.
	ValidUntil *time.Time `json:"valid_until,omitempty"`
	// Metadata contains additional rule-specific data.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// IsValid checks if the rule is currently valid based on time constraints.
func (r Rule) IsValid(now time.Time) bool {
	if r.ValidFrom != nil && now.Before(*r.ValidFrom) {
		return false
	}
	if r.ValidUntil != nil && now.After(*r.ValidUntil) {
		return false
	}
	return true
}

// CartItem represents a single item in the shopping cart.
type CartItem struct {
	SKU      string         `json:"sku"`
	Name     string         `json:"name"`
	Price    float64        `json:"price"`
	Quantity int            `json:"quantity"`
	Category string         `json:"category,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Total returns the total price for this cart item.
func (c CartItem) Total() float64 {
	return c.Price * float64(c.Quantity)
}

// Cart represents the shopping cart context for rule evaluation.
type Cart struct {
	Items      []CartItem     `json:"items"`
	Subtotal   float64        `json:"subtotal"`
	Currency   string         `json:"currency"`
	CouponCode string         `json:"coupon_code,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

// TotalItems returns the total number of items in the cart.
func (c Cart) TotalItems() int {
	total := 0
	for _, item := range c.Items {
		total += item.Quantity
	}
	return total
}

// HasSKU checks if the cart contains a specific SKU.
func (c Cart) HasSKU(sku string) bool {
	for _, item := range c.Items {
		if item.SKU == sku {
			return true
		}
	}
	return false
}

// HasCategory checks if the cart contains items from a specific category.
func (c Cart) HasCategory(category string) bool {
	for _, item := range c.Items {
		if item.Category == category {
			return true
		}
	}
	return false
}

// User represents the user/customer context for rule evaluation.
type User struct {
	ID       string         `json:"id"`
	Email    string         `json:"email,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
	Tier     string         `json:"tier,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// HasTag checks if the user has a specific tag.
func (u User) HasTag(tag string) bool {
	for _, t := range u.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Environment represents the environmental context for rule evaluation.
type Environment struct {
	Now        time.Time      `json:"now"`
	Region     string         `json:"region,omitempty"`
	ClientType string         `json:"client_type,omitempty"` // web, mobile, api
	Channel    string         `json:"channel,omitempty"`     // online, in-store
	Metadata   map[string]any `json:"metadata,omitempty"`
}

// EvaluationContext is the complete context passed to CEL for rule evaluation.
type EvaluationContext struct {
	Cart        Cart        `json:"cart"`
	User        User        `json:"user"`
	Environment Environment `json:"environment"`
}

// AppliedRule represents a rule that was successfully applied.
type AppliedRule struct {
	RuleID         string  `json:"rule_id"`
	RuleName       string  `json:"rule_name"`
	Effect         Effect  `json:"effect"`
	DiscountAmount float64 `json:"discount_amount"`
}

// Proposal contains the results of rule evaluation.
type Proposal struct {
	// AppliedRules lists all rules that were applied.
	AppliedRules []AppliedRule `json:"applied_rules"`
	// OriginalTotal is the cart total before any discounts.
	OriginalTotal float64 `json:"original_total"`
	// FinalTotal is the cart total after all discounts.
	FinalTotal float64 `json:"final_total"`
	// TotalDiscount is the sum of all discounts applied.
	TotalDiscount float64 `json:"total_discount"`
	// FreeShipping indicates if free shipping was granted.
	FreeShipping bool `json:"free_shipping"`
	// FreeItems lists any free items granted by promotions.
	FreeItems []CartItem `json:"free_items,omitempty"`
}

// DiscountPercentage returns the total discount as a percentage of the original total.
func (p Proposal) DiscountPercentage() float64 {
	if p.OriginalTotal == 0 {
		return 0
	}
	return (p.TotalDiscount / p.OriginalTotal) * 100
}
