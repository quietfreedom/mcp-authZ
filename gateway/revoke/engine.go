package revoke

import (
	"fmt"
	"sync"
	"time"
)

// Engine handles the revocation logic.
type Engine struct {
	mu    sync.RWMutex
	rules []RevocationRule
}

// NewEngine creates a new revocation engine instance.
func NewEngine() *Engine {
	return &Engine{
		rules: make([]RevocationRule, 0),
	}
}

// AddRule adds a new revocation rule to the engine.
func (e *Engine) AddRule(rule RevocationRule) error {
	if err := rule.Validate(); err != nil {
		return fmt.Errorf("invalid revocation rule: %w", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules = append(e.rules, rule)
	return nil
}

// CheckRevocation checks if a token is revoked based on the rules.
func (e *Engine) CheckRevocation(tokenID string) bool {
	return e.CheckRevocationAtTime(tokenID, time.Now().UTC())
}

// CheckRevocationAtTime checks if a token is revoked at a specific time.
func (e *Engine) CheckRevocationAtTime(tokenID string, checkTime time.Time) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, rule := range e.rules {
		if rule.IsTokenRevoked(tokenID, checkTime) {
			return true
		}
	}
	return false
}

// RemoveRule removes a rule by its ID.
func (e *Engine) RemoveRule(ruleID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	for i, rule := range e.rules {
		if rule.RuleID == ruleID {
			e.rules = append(e.rules[:i], e.rules[i+1:]...)
			return true
		}
	}
	return false
}

// GetRules returns all active revocation rules.
func (e *Engine) GetRules() []RevocationRule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make([]RevocationRule, len(e.rules))
	copy(result, e.rules)
	return result
}