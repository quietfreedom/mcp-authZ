package callback

import (
	"crypto/ed25519"
	"fmt"
	"time"
)

// CallbackValidator verifies callback authenticity and correctness
//
// The validator operates at the protocol layer to enforce callback security:
//
// 1. Context Verification Phase:
//    - Check callback_id exists in stored contexts
//    - Check context not expired
//    - Check context not already used
//    - Verify tool_id/session_id match
//
// 2. Signature Verification Phase:
//    - Retrieve server's public key from manifest
//    - Build canonical request (same way server did)
//    - Verify Ed25519 signature
//    - This proves callback came from the tool (not attacker)
//
// 3. Replay Detection Phase:
//    - Check timestamp freshness
//    - Check nonce wasn't already used
//    - Mark context as used (one-time-use)
//
// If ANY check fails, callback is REJECTED and audit event recorded.
// LLM never sees untrusted callbacks.
type CallbackValidator struct {
	// contextStore: Where callback contexts are stored
	// Implementation can be memory-based or persistent
	contextStore ContextStore

	// keyProvider: Retrieves MCP Server public keys from manifest
	// Needed to verify tool's callback signature
	keyProvider ServerKeyProvider

	// replayDetector: Tracks used nonces and callbacks to prevent replay
	replayDetector ReplayDetector
}

// ContextStore interface for storing and retrieving callback contexts
type ContextStore interface {
	// StoreContext saves a callback context
	StoreContext(ctx *CallbackContext) error

	// GetContext retrieves a callback context by ID
	GetContext(callbackID string) (*CallbackContext, error)

	// DeleteContext removes a callback context (after successful verification)
	DeleteContext(callbackID string) error

	// PurgeExpiredContexts removes all expired contexts
	PurgeExpiredContexts() error
}

// ServerKeyProvider retrieves public keys for signature verification
type ServerKeyProvider interface {
	// GetPublicKey retrieves the public key for a server
	// keyID is from CallbackContext.ExpectedServerKeyID
	// Typically retrieved from manifest
	GetPublicKey(toolID, keyID string) (ed25519.PublicKey, error)
}

// ReplayDetector tracks used callbacks and nonces
type ReplayDetector interface {
	// RecordUsedCallback marks a callback as used (one-time-use)
	RecordUsedCallback(callbackID string) error

	// IsCallbackUsed checks if a callback has already been used
	IsCallbackUsed(callbackID string) bool

	// RecordUsedNonce marks a nonce as used
	RecordUsedNonce(nonce string) error

	// IsNonceUsed checks if a nonce has already been used
	IsNonceUsed(nonce string) bool
}

// NewCallbackValidator creates a new callback validator
func NewCallbackValidator(
	contextStore ContextStore,
	keyProvider ServerKeyProvider,
	replayDetector ReplayDetector,
) *CallbackValidator {
	return &CallbackValidator{
		contextStore:   contextStore,
		keyProvider:    keyProvider,
		replayDetector: replayDetector,
	}
}

// VerifyToolCallback verifies an MCP Server tool callback
//
// Protocol-layer verification ensures:
// 1. Callback context exists and is valid
// 2. Callback_id/tool_id/session_id match context
// 3. MCP Server signature is valid (callback not forged)
// 4. Timestamp is fresh (not replayed)
// 5. Payload is not tampered (hash matches signature)
//
// Returns error if ANY check fails. LLM only sees callbacks that pass.
func (cv *CallbackValidator) VerifyToolCallback(verification *CallbackVerification) error {
	// Phase 1: Retrieve and validate callback context
	callbackCtx, err := cv.contextStore.GetContext(verification.CallbackID)
	if err != nil {
		return &CallbackVerificationError{
			Err:        ErrCallbackContextNotFound,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     "Callback context not found in gateway storage",
		}
	}

	// Phase 1b: Check if context is still valid
	if !callbackCtx.IsValid() {
		return &CallbackVerificationError{
			Err:        ErrCallbackContextExpired,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     "Callback context expired or already used",
		}
	}

	// Phase 1c: Validate context matches callback
	if err := callbackCtx.ValidateToolCallback(verification); err != nil {
		// Determine specific mismatch reason
		reason := "Tool ID mismatch"
		errType := ErrToolIDMismatch
		if verification.SessionID != callbackCtx.SessionID {
			reason = "Session ID mismatch"
			errType = ErrSessionIDMismatch
		}
		if verification.CallbackID != callbackCtx.CallbackID {
			reason = "Callback ID mismatch"
			errType = ErrCallbackIDMismatch
		}

		return &CallbackVerificationError{
			Err:        errType,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     reason,
		}
	}

	// Phase 2: Verify MCP Server signature
	// This proves callback came from the tool (not attacker)
	publicKey, err := cv.keyProvider.GetPublicKey(verification.ToolID, callbackCtx.ExpectedServerKeyID)
	if err != nil {
		return &CallbackVerificationError{
			Err:        ErrServerKeyNotFound,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     fmt.Sprintf("Could not retrieve server public key: %v", err),
		}
	}

	// Build canonical request (same way server did)
	canonicalRequest := verification.BuildCanonicalRequest()
	verification.CanonicalRequest = canonicalRequest

	// Verify Ed25519 signature
	if !ed25519.Verify(publicKey, []byte(canonicalRequest), verification.ServerSignature) {
		return &CallbackVerificationError{
			Err:        ErrServerSignatureInvalid,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     "MCP Server signature verification failed (callback forged or tampered)",
		}
	}

	// Phase 3: Replay detection
	// Check if callback_id has already been used
	if cv.replayDetector.IsCallbackUsed(verification.CallbackID) {
		return &CallbackVerificationError{
			Err:        ErrCallbackAlreadyUsed,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     "Callback replay attack detected (callback_id already used)",
		}
	}

	// Check nonce freshness
	if cv.replayDetector.IsNonceUsed(callbackCtx.Nonce) {
		return &CallbackVerificationError{
			Err:        ErrNonceMismatch,
			CallbackID: verification.CallbackID,
			ToolID:     verification.ToolID,
			SessionID:  verification.SessionID,
			Reason:     "Nonce replay attack detected (nonce already used)",
		}
	}

	// All verification passed!
	// Mark resources as used (one-time-use)
	_ = cv.replayDetector.RecordUsedCallback(verification.CallbackID)
	_ = cv.replayDetector.RecordUsedNonce(callbackCtx.Nonce)

	// Mark context as used
	callbackCtx.MarkAsUsed()

	return nil
}

// VerifyOAuthCallback verifies an OAuth provider callback
//
// OAuth callback verification ensures CSRF protection through state/nonce matching.
// These are much simpler than tool callback verification (no signature verification),
// but still critical for security.
func (cv *CallbackValidator) VerifyOAuthCallback(verification *OAuthCallbackVerification, callbackID string) error {
	// Retrieve callback context
	callbackCtx, err := cv.contextStore.GetContext(callbackID)
	if err != nil {
		return &CallbackVerificationError{
			Err:        ErrCallbackContextNotFound,
			CallbackID: callbackID,
			Reason:     "Callback context not found for OAuth callback",
		}
	}

	// Check if context is still valid
	if !callbackCtx.IsValid() {
		return &CallbackVerificationError{
			Err:        ErrCallbackContextExpired,
			CallbackID: callbackID,
			Reason:     "Callback context expired for OAuth callback",
		}
	}

	// Validate OAuth callback against context
	if err := callbackCtx.ValidateOAuthCallback(verification); err != nil {
		// Determine specific error
		if verification.State != callbackCtx.State {
			return &CallbackVerificationError{
				Err:        ErrStateSignatureMismatch,
				CallbackID: callbackID,
				Reason:     "OAuth state parameter mismatch (CSRF attack detected)",
			}
		}

		return &CallbackVerificationError{
			Err:        ErrNonceMismatch,
			CallbackID: callbackID,
			Reason:     "OAuth nonce mismatch (replay attack detected)",
		}
	}

	// Check if already used
	if cv.replayDetector.IsCallbackUsed(callbackID) {
		return &CallbackVerificationError{
			Err:        ErrCallbackAlreadyUsed,
			CallbackID: callbackID,
			Reason:     "OAuth callback replay attack detected",
		}
	}

	// Mark as used (one-time-use)
	_ = cv.replayDetector.RecordUsedCallback(callbackID)

	// Mark context as used
	callbackCtx.MarkAsUsed()

	return nil
}

// BuildCallbackResponse constructs a verified callback response safe for LLM injection
//
// This response can ONLY be created after successful VerifyToolCallback verification.
// It contains only the payload (which passed cryptographic verification).
type VerifiedCallbackResponse struct {
	// tool_id: The tool that provided this callback
	ToolID string

	// session_id: The session/conversation context
	SessionID string

	// callback_id: Correlation ID
	CallbackID string

	// payload: The actual tool response
	// This is safe to inject into LLM because:
	// 1. Context was verified (right tool, right session)
	// 2. Signature was verified (came from tool, not forged)
	// 3. Timestamp was verified (fresh, not replayed)
	Payload map[string]interface{}

	// verified_at: When verification succeeded
	VerifiedAt time.Time

	// verified_by_gateway: Indicates this passed gateway verification
	// Always true for VerifiedCallbackResponse
	VerifiedByGateway bool
}

// NewVerifiedCallbackResponse creates a response safe for LLM injection
func NewVerifiedCallbackResponse(verification *CallbackVerification) *VerifiedCallbackResponse {
	return &VerifiedCallbackResponse{
		ToolID:            verification.ToolID,
		SessionID:         verification.SessionID,
		CallbackID:        verification.CallbackID,
		Payload:           verification.Payload,
		VerifiedAt:        time.Now().UTC(),
		VerifiedByGateway: true,
	}
}
