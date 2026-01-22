package revoke

import (
	"fmt"
	"time"
)

// API provides internal interfaces for revocation.
type API interface {
	RevokeToken(tokenID string) error
	RevokeTokenWithExpiry(tokenID string, expiry time.Time) error
	RevokeScope(scope string) error
	CheckTokenRevoked(tokenID string) bool
}

// DefaultAPI is the default implementation of the API interface.
type DefaultAPI struct {
	engine *Engine
	store  *Store
}

// NewDefaultAPI creates a new default API instance.
func NewDefaultAPI(engine *Engine, store *Store) *DefaultAPI {
	return &DefaultAPI{
		engine: engine,
		store:  store,
	}
}

// RevokeToken revokes a specific token immediately.
func (api *DefaultAPI) RevokeToken(tokenID string) error {
	rule := NewRevocationRule("", "", tokenID, time.Time{}, time.Time{})
	if err := api.engine.AddRule(*rule); err != nil {
		return fmt.Errorf("failed to add revocation rule to engine: %w", err)
	}

	if err := api.store.SaveRevocation(*rule); err != nil {
		return fmt.Errorf("failed to save revocation rule: %w", err)
	}

	return nil
}

// RevokeTokenWithExpiry revokes a token with an expiry time.
func (api *DefaultAPI) RevokeTokenWithExpiry(tokenID string, expiry time.Time) error {
	now := time.Now().UTC()
	rule := NewRevocationRule("", "", tokenID, expiry, now)
	if err := api.engine.AddRule(*rule); err != nil {
		return fmt.Errorf("failed to add revocation rule to engine: %w", err)
	}

	if err := api.store.SaveRevocation(*rule); err != nil {
		return fmt.Errorf("failed to save revocation rule: %w", err)
	}

	return nil
}

// RevokeScope revokes all tokens within a specific scope.
func (api *DefaultAPI) RevokeScope(scope string) error {
	rule := NewRevocationRule("", scope, "", time.Time{}, time.Time{})
	if err := api.engine.AddRule(*rule); err != nil {
		return fmt.Errorf("failed to add revocation rule to engine: %w", err)
	}

	if err := api.store.SaveRevocation(*rule); err != nil {
		return fmt.Errorf("failed to save revocation rule: %w", err)
	}

	return nil
}

// CheckTokenRevoked checks if a token is revoked.
func (api *DefaultAPI) CheckTokenRevoked(tokenID string) bool {
	return api.engine.CheckRevocation(tokenID)
}