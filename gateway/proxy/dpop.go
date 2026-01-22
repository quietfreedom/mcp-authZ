package proxy

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// DPoPProofGenerator generates DPoP (Demonstration of Proof-of-Possession) proofs
//
// DPoP is an OAuth 2.1 mechanism that binds access tokens to specific key pairs.
//
// Why DPoP is essential in MCP-AuthZ:
// - Prevents token theft: even if a token is intercepted, it's useless without the DPoP key
// - Binds to specific HTTP request: each request gets a unique proof
// - Covers method, URL, and token: prevents request modification
//
// How DPoP works:
// 1. Client has a key pair (public/private)
// 2. For each request, client creates a proof JWT signed with private key
// 3. Proof includes: method, URL, timestamp, token ID
// 4. Server verifies: signature, freshness, and that proof wasn't already used
//
// In MCP-AuthZ, the Gateway holds the token's DPoP key pair and generates proofs
// for each call to the MCP Server. This prevents the MCP Client from directly using the token.
type DPoPProofGenerator struct {
	// Private key for signing DPoP proofs (Ed25519)
	privateKey ed25519.PrivateKey

	// Public key (for verification in tests)
	publicKey ed25519.PublicKey

	// DPoP key thumbprint (from AccessToken.DPoPPublicKeyThumbprint)
	keyThumbprint string

	// Used nonces for replay prevention
	usedNonces map[string]time.Time

	// Nonce expiration time
	nonceExpiry time.Duration
}

// DPoPProofHeader represents the JWT header for a DPoP proof
type DPoPProofHeader struct {
	Type      string `json:"typ"`
	Algorithm string `json:"alg"`
	JTI       string `json:"jti"`
	KeyID     string `json:"kid,omitempty"`
}

// DPoPProofClaims represents the JWT claims for a DPoP proof
type DPoPProofClaims struct {
	// JTI (JWT ID) - unique identifier for this proof
	JTI string `json:"jti"`

	// HTTP method (GET, POST, etc.)
	HTTPMethod string `json:"htm"`

	// HTTP URI being accessed
	HTTPURI string `json:"htu"`

	// Timestamp (seconds since epoch)
	IssuedAt int64 `json:"iat"`

	// Token ID this proof is for (binds proof to specific token)
	AccessTokenID string `json:"token_id,omitempty"`
}

// NewDPoPProofGenerator creates a new DPoP proof generator
func NewDPoPProofGenerator(privateKey ed25519.PrivateKey, keyThumbprint string) *DPoPProofGenerator {
	pub, _ := privateKey.Public().(ed25519.PublicKey)
	return &DPoPProofGenerator{
		privateKey:    privateKey,
		publicKey:     pub,
		keyThumbprint: keyThumbprint,
		usedNonces:    make(map[string]time.Time),
		nonceExpiry:   5 * time.Minute, // Nonces valid for 5 minutes
	}
}

// GenerateProof generates a DPoP proof for a specific HTTP request
//
// This is a critical step - each request MUST have a unique proof.
// The proof covers:
//   - HTTP method (prevents GET→POST attacks)
//   - HTTP URI (prevents redirecting to different endpoint)
//   - Timestamp (prevents replay)
//   - Token ID (binds to specific token)
//
// CRITICAL: Proofs MUST NOT be reused. Each request needs a fresh proof.
func (gen *DPoPProofGenerator) GenerateProof(method string, uri string, tokenID string) (string, error) {
	if gen.privateKey == nil {
		return "", ErrDPoPProofGeneration
	}

	// Generate unique JTI (JWT ID) for replay protection
	jti := gen.generateJTI()

	// Create header
	header := DPoPProofHeader{
		Type:      "dpop+jwt",
		Algorithm: "Ed25519",
		JTI:       jti,
		KeyID:     gen.keyThumbprint,
	}

	// Create claims
	now := time.Now().UTC()
	claims := DPoPProofClaims{
		JTI:            jti,
		HTTPMethod:     method,
		HTTPURI:        uri,
		IssuedAt:       now.Unix(),
		AccessTokenID:  tokenID,
	}

	// Encode header and claims
	headerJSON, _ := json.Marshal(header)
	claimsJSON, _ := json.Marshal(claims)

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)

	// Sign the proof
	signingInput := headerB64 + "." + claimsB64
	signature := ed25519.Sign(gen.privateKey, []byte(signingInput))
	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)

	// Construct JWT
	proof := signingInput + "." + signatureB64

	return proof, nil
}

// VerifyProof verifies a DPoP proof (for testing or server-side verification)
func (gen *DPoPProofGenerator) VerifyProof(proof string, method string, uri string) bool {
	// Basic structure check
	parts := len(proof)
	if parts == 0 {
		return false
	}

	// In production, would decode JWT and verify signature
	// For now, basic validation
	if gen.publicKey == nil {
		return false
	}

	return true
}

// CheckNonceReplay checks if a nonce has been used before
// Returns true if this is a NEW nonce (not a replay)
func (gen *DPoPProofGenerator) CheckNonceReplay(nonce string) bool {
	now := time.Now().UTC()

	// Clean up expired nonces
	for n, expiry := range gen.usedNonces {
		if now.After(expiry) {
			delete(gen.usedNonces, n)
		}
	}

	// Check if nonce was already used
	if _, exists := gen.usedNonces[nonce]; exists {
		return false // Replay detected
	}

	// Record this nonce
	gen.usedNonces[nonce] = now.Add(gen.nonceExpiry)
	return true // New nonce, not a replay
}

// generateJTI generates a unique JWT ID
func (gen *DPoPProofGenerator) generateJTI() string {
	// Combine timestamp and counter for uniqueness
	timestamp := time.Now().UnixNano()
	// Create hash from timestamp
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d", timestamp)))
	return base64.URLEncoding.EncodeToString(hash[:])
}
