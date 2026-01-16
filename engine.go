package pricecutter

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"
)

// Engine is the core promotion rules evaluation engine.
// It compiles CEL expressions once and caches the compiled programs
// for high-performance evaluation.
type Engine struct {
	mu     sync.RWMutex
	rules  map[string]*compiledRule
	celEnv *cel.Env

	usageTracker UsageTracker
	logger       *slog.Logger
}

// compiledRule holds the original rule and its compiled CEL program.
type compiledRule struct {
	Rule
	program cel.Program
}

// NewEngine creates a new promotion rules engine with the given options.
func NewEngine(opts ...Option) (*Engine, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(cfg)
	}

	// Create CEL environment with custom types
	env, err := createCELEnvironment()
	if err != nil {
		return nil, fmt.Errorf("create CEL environment: %w", err)
	}

	return &Engine{
		rules:        make(map[string]*compiledRule),
		celEnv:       env,
		usageTracker: cfg.usageTracker,
		logger:       cfg.logger,
	}, nil
}

// createCELEnvironment sets up the CEL environment with custom types and functions.
func createCELEnvironment() (*cel.Env, error) {
	return cel.NewEnv(
		// Declare the input variables available in CEL expressions
		cel.Variable("cart", cel.MapType(cel.StringType, cel.DynType)),
		cel.Variable("user", cel.MapType(cel.StringType, cel.DynType)),
		cel.Variable("environment", cel.MapType(cel.StringType, cel.DynType)),

		// Enable standard macros like exists(), all(), filter(), map()
		cel.EnableMacroCallTracking(),
	)
}

// AddRule adds a new rule to the engine, compiling its CEL expression immediately.
// Returns an error if the rule already exists or if the CEL syntax is invalid.
func (e *Engine) AddRule(rule Rule) error {
	if rule.ID == "" {
		return ErrEmptyRuleID
	}
	if rule.Condition == "" {
		return ErrEmptyCondition
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.rules[rule.ID]; exists {
		return NewRuleError(rule.ID, rule.Name, "add", ErrRuleExists)
	}

	// Compile the CEL expression
	program, err := e.compile(rule.Condition)
	if err != nil {
		return NewRuleError(rule.ID, rule.Name, "compile", err)
	}

	e.rules[rule.ID] = &compiledRule{
		Rule:    rule,
		program: program,
	}

	e.logger.Debug("rule added",
		slog.String("rule_id", rule.ID),
		slog.String("rule_name", rule.Name),
		slog.String("strategy", rule.Strategy.String()),
	)

	return nil
}

// compile parses and compiles a CEL expression into a program.
func (e *Engine) compile(condition string) (cel.Program, error) {
	ast, issues := e.celEnv.Compile(condition)
	if issues != nil && issues.Err() != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuleSyntax, issues.Err())
	}

	// Verify the expression returns a boolean
	if ast.OutputType() != cel.BoolType {
		return nil, fmt.Errorf("%w: got %v", ErrInvalidType, ast.OutputType())
	}

	program, err := e.celEnv.Program(ast)
	if err != nil {
		return nil, fmt.Errorf("create CEL program: %w", err)
	}

	return program, nil
}

// RemoveRule removes a rule from the engine by its ID.
func (e *Engine) RemoveRule(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.rules[id]; !exists {
		return ErrRuleNotFound
	}

	delete(e.rules, id)
	e.logger.Debug("rule removed", slog.String("rule_id", id))
	return nil
}

// GetRule returns a rule by its ID.
func (e *Engine) GetRule(id string) (Rule, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if cr, exists := e.rules[id]; exists {
		return cr.Rule, true
	}
	return Rule{}, false
}

// ListRules returns all rules in the engine, sorted by priority (descending).
func (e *Engine) ListRules() []Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	rules := make([]Rule, 0, len(e.rules))
	for _, cr := range e.rules {
		rules = append(rules, cr.Rule)
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].Priority > rules[j].Priority
	})

	return rules
}

// RuleCount returns the number of rules in the engine.
func (e *Engine) RuleCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.rules)
}

// Evaluate evaluates all rules against the given context and returns a proposal.
func (e *Engine) Evaluate(ctx context.Context, input EvaluationContext) (*Proposal, error) {
	start := time.Now()

	e.mu.RLock()
	// Get sorted rules by priority
	sortedRules := e.getSortedRulesLocked()
	e.mu.RUnlock()

	// Convert input to CEL activation
	activation := e.createActivation(input)

	// Evaluate rules based on strategy
	proposal, err := e.evaluateRules(ctx, sortedRules, activation, input)
	if err != nil {
		return nil, err
	}

	e.logger.Debug("evaluation completed",
		slog.Duration("latency", time.Since(start)),
		slog.Int("rules_evaluated", len(sortedRules)),
		slog.Int("rules_applied", len(proposal.AppliedRules)),
		slog.Float64("total_discount", proposal.TotalDiscount),
	)

	return proposal, nil
}

// getSortedRulesLocked returns rules sorted by priority (must be called with read lock held).
func (e *Engine) getSortedRulesLocked() []*compiledRule {
	rules := make([]*compiledRule, 0, len(e.rules))
	for _, cr := range e.rules {
		rules = append(rules, cr)
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].Priority > rules[j].Priority
	})

	return rules
}

// createActivation converts EvaluationContext to a CEL activation map.
func (e *Engine) createActivation(input EvaluationContext) map[string]any {
	// Convert cart items to a list of maps
	items := make([]map[string]any, len(input.Cart.Items))
	for i, item := range input.Cart.Items {
		items[i] = map[string]any{
			"sku":      item.SKU,
			"name":     item.Name,
			"price":    item.Price,
			"quantity": item.Quantity,
			"category": item.Category,
			"tags":     item.Tags,
			"metadata": item.Metadata,
			"total":    item.Total(),
		}
	}

	return map[string]any{
		"cart": map[string]any{
			"items":       items,
			"subtotal":    input.Cart.Subtotal,
			"total":       input.Cart.Subtotal, // alias for convenience
			"currency":    input.Cart.Currency,
			"coupon_code": input.Cart.CouponCode,
			"total_items": input.Cart.TotalItems(),
			"metadata":    input.Cart.Metadata,
		},
		"user": map[string]any{
			"id":       input.User.ID,
			"email":    input.User.Email,
			"tags":     input.User.Tags,
			"tier":     input.User.Tier,
			"metadata": input.User.Metadata,
		},
		"environment": map[string]any{
			"now":         input.Environment.Now.Unix(),
			"hour":        input.Environment.Now.Hour(),
			"day_of_week": int(input.Environment.Now.Weekday()),
			"region":      input.Environment.Region,
			"client_type": input.Environment.ClientType,
			"channel":     input.Environment.Channel,
			"metadata":    input.Environment.Metadata,
		},
	}
}

// evaluateRules evaluates the sorted rules and applies conflict resolution.
func (e *Engine) evaluateRules(ctx context.Context, rules []*compiledRule, activation map[string]any, input EvaluationContext) (*Proposal, error) {
	proposal := &Proposal{
		OriginalTotal: input.Cart.Subtotal,
		FinalTotal:    input.Cart.Subtotal,
		AppliedRules:  make([]AppliedRule, 0),
	}

	now := input.Environment.Now
	if now.IsZero() {
		now = time.Now()
	}

	// Separate rules by strategy for BEST_VALUE processing
	var bestValueRules []*compiledRule
	var matchedRules []AppliedRule

	for _, cr := range rules {
		// Check time validity
		if !cr.Rule.IsValid(now) {
			continue
		}

		// Evaluate the CEL expression
		match, err := e.evaluateRule(cr, activation)
		if err != nil {
			e.logger.Warn("rule evaluation failed",
				slog.String("rule_id", cr.ID),
				slog.String("error", err.Error()),
			)
			continue
		}

		if !match {
			continue
		}

		// Check global usage limits
		if cr.MaxGlobalUsage > 0 {
			allowed, err := e.usageTracker.IncrementGlobalUsage(ctx, cr.ID, cr.MaxGlobalUsage)
			if err != nil {
				e.logger.Warn("global limit check failed",
					slog.String("rule_id", cr.ID),
					slog.String("error", err.Error()),
				)
				continue
			}
			if !allowed {
				e.logger.Debug("global rule limit exceeded", slog.String("rule_id", cr.ID))
				continue
			}
		}

		// Check per-user usage limits
		if cr.MaxUserUsage > 0 && input.User.ID != "" {
			allowed, err := e.usageTracker.IncrementUserUsage(ctx, cr.ID, input.User.ID, cr.MaxUserUsage)
			if err != nil {
				e.logger.Warn("user limit check failed",
					slog.String("rule_id", cr.ID),
					slog.String("user_id", input.User.ID),
					slog.String("error", err.Error()),
				)
				continue
			}
			if !allowed {
				e.logger.Debug("user rule limit exceeded",
					slog.String("rule_id", cr.ID),
					slog.String("user_id", input.User.ID),
				)
				continue
			}
		}

		// Calculate discount for this rule
		discount := e.calculateDiscount(cr.Effect, input)

		applied := AppliedRule{
			RuleID:         cr.ID,
			RuleName:       cr.Name,
			Effect:         cr.Effect,
			DiscountAmount: discount,
		}

		// Handle based on strategy
		switch cr.Strategy {
		case StrategyExclusive:
			// Apply this rule and stop
			proposal.AppliedRules = []AppliedRule{applied}
			proposal.TotalDiscount = discount
			proposal.FinalTotal = proposal.OriginalTotal - discount
			e.handleSpecialEffects(proposal, cr.Effect)
			return proposal, nil

		case StrategyBestValue:
			bestValueRules = append(bestValueRules, cr)

		case StrategyStackable:
			fallthrough
		default:
			matchedRules = append(matchedRules, applied)
		}
	}

	// Handle BEST_VALUE strategy
	if len(bestValueRules) > 0 {
		bestRule := e.findBestValueRule(bestValueRules, input)
		if bestRule != nil {
			discount := e.calculateDiscount(bestRule.Effect, input)
			matchedRules = append(matchedRules, AppliedRule{
				RuleID:         bestRule.ID,
				RuleName:       bestRule.Name,
				Effect:         bestRule.Effect,
				DiscountAmount: discount,
			})
		}
	}

	// Apply all stackable rules
	for _, applied := range matchedRules {
		proposal.AppliedRules = append(proposal.AppliedRules, applied)
		proposal.TotalDiscount += applied.DiscountAmount
		e.handleSpecialEffects(proposal, applied.Effect)
	}

	proposal.FinalTotal = proposal.OriginalTotal - proposal.TotalDiscount
	if proposal.FinalTotal < 0 {
		proposal.FinalTotal = 0
	}

	return proposal, nil
}

// evaluateRule evaluates a single compiled rule against the activation.
func (e *Engine) evaluateRule(cr *compiledRule, activation map[string]any) (bool, error) {
	result, _, err := cr.program.Eval(activation)
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrRuntimeEval, err)
	}

	// Convert result to bool
	if result.Type() != types.BoolType {
		return false, ErrInvalidType
	}

	return result.Value().(bool), nil
}

// calculateDiscount calculates the discount amount based on the effect type.
func (e *Engine) calculateDiscount(effect Effect, input EvaluationContext) float64 {
	switch effect.Type {
	case EffectTypePercentageDiscount:
		base := e.getDiscountBase(effect, input)
		return base * (effect.Value / 100)

	case EffectTypeFixedDiscount:
		return effect.Value

	case EffectTypeFreeShipping:
		// Free shipping typically has a value representing shipping cost
		return effect.Value

	default:
		return 0
	}
}

// getDiscountBase returns the base amount for percentage discounts.
func (e *Engine) getDiscountBase(effect Effect, input EvaluationContext) float64 {
	if len(effect.TargetSKUs) == 0 {
		return input.Cart.Subtotal
	}

	// Calculate total for targeted SKUs only
	var total float64
	for _, item := range input.Cart.Items {
		for _, sku := range effect.TargetSKUs {
			if item.SKU == sku {
				total += item.Total()
				break
			}
		}
	}
	return total
}

// findBestValueRule finds the rule that provides the maximum discount.
func (e *Engine) findBestValueRule(rules []*compiledRule, input EvaluationContext) *compiledRule {
	var bestRule *compiledRule
	var maxDiscount float64

	for _, cr := range rules {
		discount := e.calculateDiscount(cr.Effect, input)
		if discount > maxDiscount {
			maxDiscount = discount
			bestRule = cr
		}
	}

	return bestRule
}

// handleSpecialEffects handles non-discount effects like free shipping.
func (e *Engine) handleSpecialEffects(proposal *Proposal, effect Effect) {
	switch effect.Type {
	case EffectTypeFreeShipping:
		proposal.FreeShipping = true
	case EffectTypeFreeItem:
		if sku, ok := effect.Metadata["free_sku"].(string); ok {
			proposal.FreeItems = append(proposal.FreeItems, CartItem{
				SKU:      sku,
				Quantity: 1,
			})
		}
	}
}

// Ensure Engine methods exist for interface compatibility
var _ interface {
	AddRule(Rule) error
	RemoveRule(string) error
	Evaluate(context.Context, EvaluationContext) (*Proposal, error)
} = (*Engine)(nil)

// Helper functions for CEL expressions (can be extended)

// celContains is a helper function for checking list membership.
func celContains(list ref.Val, item ref.Val) ref.Val {
	lister, ok := list.(interface{ Contains(ref.Val) ref.Val })
	if !ok {
		return types.False
	}
	return lister.Contains(item)
}
