package dpop

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/mcp-authz/gateway/authz/oauth"
)

// DPoPVerifier DPoP Proof 校验器
//
// 职责：
// 1. 验证 DPoP JWT 的完整性和签名
// 2. 验证 DPoP proof 与 access token 的绑定
// 3. 检测 replay 攻击（跟踪已使用过的 jti）
type DPoPVerifier struct {
	// 已看到的 jti（用于防止 replay）
	seenJTIs map[string]int64
	mu       sync.RWMutex
	jtiRetentionSeconds int64
}

// NewDPoPVerifier 创建新的 DPoP 校验器
func NewDPoPVerifier() *DPoPVerifier {
	v := &DPoPVerifier{
		seenJTIs:            make(map[string]int64),
		jtiRetentionSeconds: 300,
	}
	go v.cleanupExpiredJTIs()
	return v
}

// VerifyDPoPProof 验证 DPoP Proof JWT
func (v *DPoPVerifier) VerifyDPoPProof(
	proofJWT string,
	token *oauth.AccessToken,
	expectedMethod string,
	expectedURL string,
) error {
	parts := strings.Split(proofJWT, ".")
	if len(parts) != 3 {
		return fmt.Errorf("DPoP proof must have 3 parts")
	}

	headerB64, payloadB64, signatureB64 := parts[0], parts[1], parts[2]

	headerJSON, err := base64.RawURLEncoding.DecodeString(headerB64)
	if err != nil {
		return fmt.Errorf("failed to decode header: %w", err)
	}

	payloadJSON, err := base64.RawURLEncoding.DecodeString(payloadB64)
	if err != nil {
		return fmt.Errorf("failed to decode payload: %w", err)
	}

	var header map[string]interface{}
	var payload map[string]interface{}

	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return fmt.Errorf("failed to unmarshal header: %w", err)
	}

	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	jwkData, ok := header["jwk"]
	if !ok {
		return fmt.Errorf("DPoP header missing jwk")
	}

	jwkMap, ok := jwkData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("DPoP jwk not a JSON object")
	}

	publicKey, err := extractPublicKeyFromJWK(jwkMap)
	if err != nil {
		return fmt.Errorf("failed to extract public key: %w", err)
	}

	message := headerB64 + "." + payloadB64
	signatureBytes, err := base64.RawURLEncoding.DecodeString(signatureB64)
	if err != nil {
		return fmt.Errorf("failed to decode signature: %w", err)
	}

	if len(signatureBytes) != 64 {
		return fmt.Errorf("signature must be 64 bytes, got %d", len(signatureBytes))
	}

	if err := verifySignature(publicKey, []byte(message), signatureBytes); err != nil {
		return fmt.Errorf("signature verification failed: %w", err)
	}

	log.Printf("[DPoP] Signature verified")

	jti, ok := payload["jti"].(string)
	if !ok || jti == "" {
		return fmt.Errorf("DPoP missing jti claim")
	}

	htm, ok := payload["htm"].(string)
	if !ok || htm == "" {
		return fmt.Errorf("DPoP missing htm claim")
	}

	htu, ok := payload["htu"].(string)
	if !ok || htu == "" {
		return fmt.Errorf("DPoP missing htu claim")
	}

	iat, ok := payload["iat"].(float64)
	if !ok {
		return fmt.Errorf("DPoP missing iat claim")
	}

	ath, ok := payload["ath"].(string)
	if !ok || ath == "" {
		return fmt.Errorf("DPoP missing ath claim")
	}

	now := time.Now().Unix()
	iatInt := int64(iat)
	freshnessTolerance := int64(60)

	if now-iatInt > freshnessTolerance {
		return fmt.Errorf("DPoP proof expired (age: %d seconds)", now-iatInt)
	}

	if iatInt-now > 30 {
		return fmt.Errorf("DPoP proof timestamp in future")
	}

	log.Printf("[DPoP] Timestamp verified")

	if v.hasSeenJTI(jti) {
		return fmt.Errorf("DPoP proof replay detected")
	}

	v.recordJTI(jti, now)

	log.Printf("[DPoP] Replay check passed")

	currentJKT, err := computeJWKThumbprintFromData(jwkMap)
	if err != nil {
		return fmt.Errorf("failed to compute JKT: %w", err)
	}

	if currentJKT != token.DPoPPublicKeyThumbprint {
		return fmt.Errorf("DPoP public key mismatch")
	}

	log.Printf("[DPoP] Key binding verified")

	expectedATH := computeAccessTokenHash(token.Value)
	if ath != expectedATH {
		return fmt.Errorf("DPoP token hash mismatch")
	}

	log.Printf("[DPoP] Token hash verified")

	if htm != expectedMethod {
		return fmt.Errorf("DPoP method mismatch")
	}

	if htu != expectedURL {
		return fmt.Errorf("DPoP URL mismatch")
	}

	log.Printf("[DPoP] Request binding verified")

	return nil
}

// verifySignature 验证 ECDSA 签名
func verifySignature(publicKey *ecdsa.PublicKey, message, signatureBytes []byte) error {
	if len(signatureBytes) != 64 {
		return fmt.Errorf("signature must be 64 bytes")
	}

	r := new(big.Int).SetBytes(signatureBytes[:32])
	s := new(big.Int).SetBytes(signatureBytes[32:])

	if !ecdsa.Verify(publicKey, message, r, s) {
		return fmt.Errorf("ECDSA verification failed")
	}

	return nil
}

func (v *DPoPVerifier) hasSeenJTI(jti string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, ok := v.seenJTIs[jti]
	return ok
}

func (v *DPoPVerifier) recordJTI(jti string, timestamp int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.seenJTIs[jti] = timestamp
}

func (v *DPoPVerifier) cleanupExpiredJTIs() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		v.mu.Lock()
		now := time.Now().Unix()
		for jti, timestamp := range v.seenJTIs {
			if now-timestamp > v.jtiRetentionSeconds {
				delete(v.seenJTIs, jti)
			}
		}
		v.mu.Unlock()
		log.Printf("[DPoP] Cleanup: %d JTIs remaining", len(v.seenJTIs))
	}
}

func extractPublicKeyFromJWK(jwk map[string]interface{}) (*ecdsa.PublicKey, error) {
	xB64, ok := jwk["x"].(string)
	if !ok {
		return nil, fmt.Errorf("JWK missing x")
	}

	yB64, ok := jwk["y"].(string)
	if !ok {
		return nil, fmt.Errorf("JWK missing y")
	}

	xBytes, err := base64.RawURLEncoding.DecodeString(xB64)
	if err != nil {
		return nil, fmt.Errorf("decode x failed: %w", err)
	}

	yBytes, err := base64.RawURLEncoding.DecodeString(yB64)
	if err != nil {
		return nil, fmt.Errorf("decode y failed: %w", err)
	}

	x := new(big.Int).SetBytes(xBytes)
	y := new(big.Int).SetBytes(yBytes)

	return &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     x,
		Y:     y,
	}, nil
}

func computeJWKThumbprintFromData(jwk map[string]interface{}) (string, error) {
	canonicalJWK := map[string]interface{}{
		"crv": "P-256",
		"kty": "EC",
		"x":   jwk["x"],
		"y":   jwk["y"],
	}

	jwkJSON, _ := json.Marshal(canonicalJWK)
	hash := sha256.Sum256(jwkJSON)
	return base64.RawURLEncoding.EncodeToString(hash[:]), nil
}
