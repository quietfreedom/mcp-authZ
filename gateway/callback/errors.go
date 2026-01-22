package callback

import "errors"

// Error types for callback verification failures

var (
	// ErrCallbackContextNotFound indicates the callback context doesn't exist
	// This is raised when a callback is received but no matching context is found
	ErrCallbackContextNotFound = errors.New("callback context not found")

	// ErrCallbackContextExpired indicates the callback context has expired
	// Contexts expire after configurable time (default: 15 minutes)
	// This prevents indefinite callback acceptance windows
	ErrCallbackContextExpired = errors.New("callback context expired")

	// ErrCallbackAlreadyUsed indicates the callback context was already verified once
	// Callback contexts are one-time-use to prevent replay attacks
	ErrCallbackAlreadyUsed = errors.New("callback context already used (replay detected)")

	// ErrStateSignatureMismatch indicates state/CSRF token doesn't match
	// For OAuth callbacks: state from provider must match saved state
	ErrStateSignatureMismatch = errors.New("state signature mismatch: CSRF protection triggered")

	// ErrNonceMismatch indicates nonce doesn't match
	// Nonce must match to prevent replay attacks
	ErrNonceMismatch = errors.New("nonce mismatch: callback freshness verification failed")

	// ErrToolIDMismatch indicates tool_id in callback doesn't match context
	// This prevents callback confusion attacks (Tool A response in Tool B context)
	ErrToolIDMismatch = errors.New("tool_id mismatch: callback context binding verification failed")

	// ErrSessionIDMismatch indicates session_id in callback doesn't match context
	// This prevents callbacks from crossing session/conversation boundaries
	ErrSessionIDMismatch = errors.New("session_id mismatch: session binding verification failed")

	// ErrCallbackIDMismatch indicates callback_id doesn't match context
	// callback_id is the correlation ID between original request and callback response
	ErrCallbackIDMismatch = errors.New("callback_id mismatch: request-response correlation failed")

	// ErrServerSignatureInvalid indicates MCP Server callback signature verification failed
	// Signature must be valid Ed25519 signature covering: payload + callback_id + timestamp
	ErrServerSignatureInvalid = errors.New("server signature verification failed: callback tampering detected")

	// ErrServerKeyNotFound indicates the MCP Server's public key couldn't be found
	// Key is retrieved from manifest using expected_server_key_id
	ErrServerKeyNotFound = errors.New("server public key not found: signature verification impossible")

	// ErrTimestampInvalid indicates callback timestamp is outside acceptable window
	// Prevents replay by rejecting very old or future-dated callbacks
	ErrTimestampInvalid = errors.New("callback timestamp invalid: replay or clock skew detected")

	// ErrPayloadTampered indicates payload hash doesn't match signature
	// Signature covers payload hash to protect against modification
	ErrPayloadTampered = errors.New("callback payload tampering detected: hash mismatch")

	// ErrCallbackRejected is a generic callback rejection
	// Raised when callback fails verification for unspecified reason
	ErrCallbackRejected = errors.New("callback rejected: verification failed")

	// ErrInvalidOAuthCallback indicates OAuth callback structure is invalid
	ErrInvalidOAuthCallback = errors.New("invalid OAuth callback format")

	// ErrInvalidToolCallback indicates tool callback structure is invalid
	ErrInvalidToolCallback = errors.New("invalid tool callback format")
)

// CallbackVerificationError wraps a callback verification error with context
type CallbackVerificationError struct {
	// Type of error that occurred
	Err error

	// CallbackID for audit trail
	CallbackID string

	// ToolID for audit trail
	ToolID string

	// SessionID for audit trail
	SessionID string

	// Reason for rejection (for audit)
	Reason string
}

// Error implements error interface
func (e *CallbackVerificationError) Error() string {
	return e.Reason + ": " + e.Err.Error()
}

// Unwrap implements errors.Unwrap interface
func (e *CallbackVerificationError) Unwrap() error {
	return e.Err
}
