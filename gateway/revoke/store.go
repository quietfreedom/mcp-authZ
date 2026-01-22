package revoke

import (
	"fmt"
	"sync"
	"time"
)

// Store manages the revocation state storage.
type Store struct {
	mu        sync.RWMutex
	rules     map[string]RevocationRule
	rulesList []RevocationRule
}

// NewStore creates a new revocation store instance.
func NewStore() *Store {
	return &Store{
		rules:     make(map[string]RevocationRule),
		rulesList: make([]RevocationRule, 0),
	}
}

// SaveRevocation saves a revocation rule.
func (s *Store) SaveRevocation(rule RevocationRule) error {
	if err := rule.Validate(); err != nil {
		return fmt.Errorf("invalid revocation rule: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.rules[rule.RuleID] = rule
	s.rulesList = append(s.rulesList, rule)
	return nil
}

// GetRevocation retrieves a revocation rule by its ID.
func (s *Store) GetRevocation(ruleID string) (*RevocationRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rule, exists := s.rules[ruleID]
	if !exists {
		return nil, fmt.Errorf("revocation rule not found: %s", ruleID)
	}
	return &rule, nil
}

// DeleteRevocation deletes a revocation rule by its ID.
func (s *Store) DeleteRevocation(ruleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.rules[ruleID]; !exists {
		return fmt.Errorf("revocation rule not found: %s", ruleID)
	}

	delete(s.rules, ruleID)

	// Remove from list
	for i, rule := range s.rulesList {
		if rule.RuleID == ruleID {
			s.rulesList = append(s.rulesList[:i], s.rulesList[i+1:]...)
			break
		}
	}

	return nil
}

// ListRevocations returns all revocation rules.
func (s *Store) ListRevocations() []RevocationRule {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]RevocationRule, len(s.rulesList))
	copy(result, s.rulesList)
	return result
}

// ListRevocationsByScope returns revocation rules for a specific scope.
func (s *Store) ListRevocationsByScope(scope string) []RevocationRule {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []RevocationRule
	for _, rule := range s.rulesList {
		if rule.Scope == scope {
			result = append(result, rule)
		}
	}
	return result
}

// PurgeExpiredRevocations removes rules that have expired based on the Before time.
func (s *Store) PurgeExpiredRevocations() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	purged := 0
	newList := make([]RevocationRule, 0)

	for _, rule := range s.rulesList {
		// Keep rule if Before time hasn't passed yet or is not set
		if rule.Before.IsZero() || rule.Before.After(now) {
			newList = append(newList, rule)
		} else {
			delete(s.rules, rule.RuleID)
			purged++
		}
	}

	s.rulesList = newList
	return purged
}