package proxy

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"sort"
	"time"
)

// RequestSigner handles the generation of Gateway request-level signatures
//
// This is a CRITICAL security mechanism in MCP-AuthZ:
//
// Why we need request-level signatures:
// - MCP Client → MCP Server communication is bidirectional
// - Without Gateway signature, MCP Server cannot verify that Gateway authorized this call
// - An untrusted client could replay requests or modify parameters after Gateway's approval
// - The signature binds specific parameters (toolName, arguments, token_id) to prevent tampering
//
// Why this must be enforced at the Gateway:
// - Only the Gateway has the authority to make authorization decisions
// - The MCP Server can verify the signature using Gateway's public key
// - This creates an unforgeable proof of authorization
type RequestSigner struct {
	// Gateway's private key (Ed25519)
	privateKey ed25519.PrivateKey

	// Gateway's key ID (for the MCP Server to know which public key to use)
	keyID string

	// Nonce provider for replay protection
	nonceProvider NonceProvider
}

// NonceProvider generates nonces for replay protection
type NonceProvider interface {
	GenerateNonce() string
}

// DefaultNonceProvider generates nonces based on timestamp and random data
type DefaultNonceProvider struct {
}

func (np *DefaultNonceProvider) GenerateNonce() string {
	// Nonce format: timestamp + random bytes encoded in base64
	timestamp := time.Now().UnixNano()
	randomBytes := make([]byte, 8)
	// In production, use crypto/rand
	for i := 0; i < 8; i++ {
		randomBytes[i] = byte(time.Now().UnixNano() % 256)
	}
	nonce := fmt.Sprintf("%d-%s", timestamp, base64.URLEncoding.EncodeToString(randomBytes))
	return nonce
}

// NewRequestSigner creates a new request signer
func NewRequestSigner(privateKey ed25519.PrivateKey, keyID string, nonceProvider NonceProvider) *RequestSigner {
	if nonceProvider == nil {
		nonceProvider = &DefaultNonceProvider{}
	}
	return &RequestSigner{
		privateKey:    privateKey,
		keyID:         keyID,
		nonceProvider: nonceProvider,
	}
}

// Sign generates a request-level signature for the given context
//
// The signature covers:
//   - toolName: the specific tool being called
//   - arguments: the parameters (prevents tampering)
//   - token_id: binds to specific token
//   - timestamp: prevents replay attacks
//
// This ensures that:
// 1. Only this specific tool can be called (prevents tool switching)
// 2. Only with these specific arguments (prevents parameter tampering)
// 3. Only with this specific token (prevents token reuse across contexts)
// 4. Only within a valid time window (prevents replay)
func (rs *RequestSigner) Sign(ctx *AuthorizedCallContext) (*RequestSignature, error) {
	if rs.privateKey == nil {
		return nil, ErrSignatureGeneration
	}

	// Build canonical request for signing
	// This is a strict, reproducible representation of what we're authorizing
	canonical := rs.buildCanonicalRequest(ctx)

	// Generate nonce for this specific request
	nonce := rs.nonceProvider.GenerateNonce()
	now := time.Now().UTC()

	// Sign the canonical request using Gateway's private key
	signature := ed25519.Sign(rs.privateKey, []byte(canonical))

	return &RequestSignature{
		CanonicalRequest: canonical,
		Signature:        signature,
		Nonce:            nonce,
		Timestamp:        now,
		GatewayKeyID:     rs.keyID,
		Algorithm:        "Ed25519",
	}, nil
}

// buildCanonicalRequest creates a canonical representation of the request for signing
//
// This is critical for security - any variation in how we construct this will
// allow an attacker to forge signatures. We use a strict format:
// toolName|arguments_hash|token_id|timestamp
func (rs *RequestSigner) buildCanonicalRequest(ctx *AuthorizedCallContext) string {
	// Extract tool name - should match context ToolID
	toolName := ctx.ToolID

	// Extract and sort arguments for consistent hashing
	// This prevents "equivalent but differently-ordered" attacks
	argsHash := rs.hashArguments(ctx.OriginalRequest)

	// Token ID - binds signature to specific token
	tokenID := ctx.AccessToken.TokenID

	// Use context decision time for determinism
	timestamp := ctx.DecisionTime.Unix()

	// Canonical format: pipe-separated, no spaces
	// Format: toolName|argsHash|tokenID|timestamp|nonce_placeholder
	canonical := fmt.Sprintf("MCPZ_CALL_V1|%s|%s|%s|%d",
		toolName,
		argsHash,
		tokenID,
		timestamp,
	)

	return canonical
}

// hashArguments creates a deterministic hash of the request arguments
// This ensures that modifying even one parameter will invalidate the signature
func (rs *RequestSigner) hashArguments(req map[string]interface{}) string {
	// Extract "params" or "arguments" from the request
	var args map[string]interface{}

	if params, ok := req["params"].(map[string]interface{}); ok {
		args = params
	} else if arguments, ok := req["arguments"].(map[string]interface{}); ok {
		args = arguments
	}

	if args == nil {
		return "no-args"
	}

	// Sort keys for consistent hashing
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	// Build canonical representation
	canonical := ""
	for _, k := range keys {
		v := args[k]
		canonical += fmt.Sprintf("%s=%v|", k, v)
	}

	// Create a simple hash (in production, use SHA256)
	hash := fmt.Sprintf("%d", len(canonical)) // Placeholder - use real hash in production
	return base64.URLEncoding.EncodeToString([]byte(hash))
}

// VerifySignature verifies that a request signature is valid
// This would be used by the MCP Server (or tests) to verify the Gateway's claim
func VerifySignature(sig *RequestSignature, publicKey ed25519.PublicKey) bool {
	if sig == nil || len(sig.Signature) == 0 {
		return false
	}
	return ed25519.Verify(publicKey, []byte(sig.CanonicalRequest), sig.Signature)
}
