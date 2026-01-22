package callback

import (
	"sync"
	"time"
)

// MemoryContextStore implements ContextStore with in-memory storage
type MemoryContextStore struct {
	// contexts stores callback contexts by ID
	contexts map[string]*CallbackContext
	lock     sync.RWMutex
}

// NewMemoryContextStore creates a new in-memory context store
func NewMemoryContextStore() *MemoryContextStore {
	return &MemoryContextStore{
		contexts: make(map[string]*CallbackContext),
	}
}

// StoreContext saves a callback context
func (m *MemoryContextStore) StoreContext(ctx *CallbackContext) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	m.contexts[ctx.CallbackID] = ctx
	return nil
}

// GetContext retrieves a callback context by ID
func (m *MemoryContextStore) GetContext(callbackID string) (*CallbackContext, error) {
	m.lock.RLock()
	defer m.lock.RUnlock()

	ctx, exists := m.contexts[callbackID]
	if !exists {
		return nil, ErrCallbackContextNotFound
	}

	return ctx, nil
}

// DeleteContext removes a callback context
func (m *MemoryContextStore) DeleteContext(callbackID string) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	delete(m.contexts, callbackID)
	return nil
}

// PurgeExpiredContexts removes all expired contexts
func (m *MemoryContextStore) PurgeExpiredContexts() error {
	m.lock.Lock()
	defer m.lock.Unlock()

	now := time.Now().UTC()
	toDelete := []string{}

	for id, ctx := range m.contexts {
		if now.After(ctx.ExpiresAt) {
			toDelete = append(toDelete, id)
		}
	}

	for _, id := range toDelete {
		delete(m.contexts, id)
	}

	return nil
}

// ListContexts returns all stored contexts (for testing)
func (m *MemoryContextStore) ListContexts() []*CallbackContext {
	m.lock.RLock()
	defer m.lock.RUnlock()

	contexts := make([]*CallbackContext, 0, len(m.contexts))
	for _, ctx := range m.contexts {
		contexts = append(contexts, ctx)
	}
	return contexts
}

// MemoryReplayDetector implements ReplayDetector with in-memory storage
type MemoryReplayDetector struct {
	// usedCallbacks tracks callback_ids that have been verified
	usedCallbacks map[string]time.Time

	// usedNonces tracks nonces that have been used
	usedNonces map[string]time.Time

	// lock protects both maps
	lock sync.RWMutex

	// nonceExpiry: How long to keep nonce records
	// After this time, nonce can be "reused" (but context will be expired anyway)
	nonceExpiry time.Duration
}

// NewMemoryReplayDetector creates a new in-memory replay detector
func NewMemoryReplayDetector() *MemoryReplayDetector {
	return &MemoryReplayDetector{
		usedCallbacks: make(map[string]time.Time),
		usedNonces:    make(map[string]time.Time),
		nonceExpiry:   5 * time.Minute,
	}
}

// RecordUsedCallback marks a callback as used
func (m *MemoryReplayDetector) RecordUsedCallback(callbackID string) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	m.usedCallbacks[callbackID] = time.Now().UTC()
	return nil
}

// IsCallbackUsed checks if a callback has been used
func (m *MemoryReplayDetector) IsCallbackUsed(callbackID string) bool {
	m.lock.RLock()
	defer m.lock.RUnlock()

	_, used := m.usedCallbacks[callbackID]
	return used
}

// RecordUsedNonce marks a nonce as used
func (m *MemoryReplayDetector) RecordUsedNonce(nonce string) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	m.usedNonces[nonce] = time.Now().UTC().Add(m.nonceExpiry)
	return nil
}

// IsNonceUsed checks if a nonce has been used
func (m *MemoryReplayDetector) IsNonceUsed(nonce string) bool {
	m.lock.RLock()
	defer m.lock.RUnlock()

	expiry, used := m.usedNonces[nonce]
	if !used {
		return false
	}

	// Check if nonce record has expired
	if time.Now().UTC().After(expiry) {
		return false
	}

	return true
}

// PurgeExpiredNonces removes expired nonce records
func (m *MemoryReplayDetector) PurgeExpiredNonces() error {
	m.lock.Lock()
	defer m.lock.Unlock()

	now := time.Now().UTC()
	toDelete := []string{}

	for nonce, expiry := range m.usedNonces {
		if now.After(expiry) {
			toDelete = append(toDelete, nonce)
		}
	}

	for _, nonce := range toDelete {
		delete(m.usedNonces, nonce)
	}

	return nil
}

// CallbackManager provides high-level management of callbacks
//
// This is the public API for callback management.
// Used by Gateway to create contexts and verify callbacks.
type CallbackManager struct {
	validator      *CallbackValidator
	contextStore   ContextStore
	replayDetector ReplayDetector
	auditRecorder  AuditRecorder
}

// AuditRecorder interface for recording callback audit events
type AuditRecorder interface {
	// RecordCallbackAccepted records successful callback verification
	RecordCallbackAccepted(toolID, sessionID, callbackID string) error

	// RecordCallbackRejected records failed callback verification
	RecordCallbackRejected(toolID, sessionID, callbackID string, reason string) error
}

// NewCallbackManager creates a new callback manager
func NewCallbackManager(
	contextStore ContextStore,
	keyProvider ServerKeyProvider,
	replayDetector ReplayDetector,
	auditRecorder AuditRecorder,
) *CallbackManager {
	validator := NewCallbackValidator(contextStore, keyProvider, replayDetector)

	return &CallbackManager{
		validator:      validator,
		contextStore:   contextStore,
		replayDetector: replayDetector,
		auditRecorder:  auditRecorder,
	}
}

// CreateCallbackContext creates a new callback context for a tool invocation
func (cm *CallbackManager) CreateCallbackContext(toolID, sessionID, serverKeyID string) (*CallbackContext, error) {
	ctx := NewCallbackContext(toolID, sessionID, serverKeyID)
	if err := cm.contextStore.StoreContext(ctx); err != nil {
		return nil, err
	}
	return ctx, nil
}

// VerifyToolCallback verifies and accepts a tool callback
// Returns VerifiedCallbackResponse if verification succeeds
func (cm *CallbackManager) VerifyToolCallback(verification *CallbackVerification) (*VerifiedCallbackResponse, error) {
	if err := cm.validator.VerifyToolCallback(verification); err != nil {
		// Record rejection for audit trail
		if auditErr, ok := err.(*CallbackVerificationError); ok {
			_ = cm.auditRecorder.RecordCallbackRejected(
				auditErr.ToolID,
				auditErr.SessionID,
				auditErr.CallbackID,
				auditErr.Reason,
			)
		}
		return nil, err
	}

	// Record acceptance for audit trail
	_ = cm.auditRecorder.RecordCallbackAccepted(
		verification.ToolID,
		verification.SessionID,
		verification.CallbackID,
	)

	// Create verified response safe for LLM injection
	response := NewVerifiedCallbackResponse(verification)
	return response, nil
}

// VerifyOAuthCallback verifies an OAuth provider callback
func (cm *CallbackManager) VerifyOAuthCallback(
	verification *OAuthCallbackVerification,
	callbackID string,
) error {
	if err := cm.validator.VerifyOAuthCallback(verification, callbackID); err != nil {
		// Record rejection
		if auditErr, ok := err.(*CallbackVerificationError); ok {
			_ = cm.auditRecorder.RecordCallbackRejected(
				"oauth",
				"",
				auditErr.CallbackID,
				auditErr.Reason,
			)
		}
		return err
	}

	// Record acceptance
	_ = cm.auditRecorder.RecordCallbackAccepted("oauth", "", callbackID)
	return nil
}

// PurgeExpiredContexts removes all expired callback contexts
func (cm *CallbackManager) PurgeExpiredContexts() error {
	return cm.contextStore.PurgeExpiredContexts()
}

// GetCallbackContext retrieves a callback context (for validation checks)
func (cm *CallbackManager) GetCallbackContext(callbackID string) (*CallbackContext, error) {
	return cm.contextStore.GetContext(callbackID)
}
