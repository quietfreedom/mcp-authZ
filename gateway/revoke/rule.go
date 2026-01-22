package revoke

import (
	"fmt"
	"time"
)

// RevocationRule defines the structure for revocation rules.
type RevocationRule struct {
	RuleID    string
	ToolID    string
	Scope     string
	TokenID   string
	Before    time.Time
	After     time.Time
	CreatedAt time.Time
}

// NewRevocationRule creates a new revocation rule.
func NewRevocationRule(toolID, scope, tokenID string, before, after time.Time) *RevocationRule {
	return &RevocationRule{
		RuleID:    fmt.Sprintf("rule_%d", time.Now().UnixNano()),
		ToolID:    toolID,
		Scope:     scope,
		TokenID:   tokenID,
		Before:    before,
		After:     after,
		CreatedAt: time.Now().UTC(),
	}
}

// IsTokenRevoked checks if a token matches this revocation rule at a given time.
func (rr *RevocationRule) IsTokenRevoked(tokenID string, checkTime time.Time) bool {
	if rr.TokenID != "" && rr.TokenID != tokenID {
		return false
	}

	// Check time range
	if !rr.After.IsZero() && checkTime.Before(rr.After) {
		return false
	}
	if !rr.Before.IsZero() && checkTime.After(rr.Before) {
		return false
	}

	return true
}

// Validate checks if the RevocationRule has all required fields.
func (rr *RevocationRule) Validate() error {
	if rr.ToolID == "" && rr.Scope == "" && rr.TokenID == "" {
		return fmt.Errorf("at least one of ToolID, Scope, or TokenID must be specified")
	}
	if !rr.After.IsZero() && !rr.Before.IsZero() && rr.After.After(rr.Before) {
		return fmt.Errorf("After time must be before Before time")
	}
	return nil
}