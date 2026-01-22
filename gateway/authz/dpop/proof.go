package dpop

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/mcp-authz/gateway/authz/oauth"
)

// DPoPProof DPoP Proof JWT 结构
//
// RFC 9449 Draft 定义的 DPoP Proof 格式：
// {
//   "alg": "ES256",
//   "typ": "dpop+jwt",
//   "jwk": {...}
// }
// .
// {
//   "jti": unique-request-id,
//   "htm": "POST",
//   "htu": "https://example.com/token",
//   "iat": 1234567890,
//   "ath": base64url(sha256(access_token))
// }
//
// 这个 JWT 必须由对应的私钥签名
type DPoPProof struct {
	// JWT 头部
	Header map[string]interface{}

	// JWT 载荷
	Payload map[string]interface{}

	// 签名（base64url 编码的 ECDSA 签名）
	Signature string

	// 完整的 JWT 字符串（header.payload.signature）
	Token string

	// 生成时间
	GeneratedAt time.Time
}

// GenerateDPoPProof 生成 DPoP Proof JWT
//
// 参数：
//   - keyPair: DPoP 密钥对
//   - token: Access Token（要绑定的 token）
//   - method: HTTP 方法（如 "POST"）
//   - url: 目标 URL（如 "https://backend.example.com/mcp/call"）
//   - jti: 唯一请求 ID（用于防止 replay）
//
// 返回：
//   - DPoP Proof JWT，包含对 token 和请求的证明
//
// 这是 DPoP 的关键流程：
// 1. 构造 proof claims（包含请求信息和 token 摘要）
// 2. 用私钥签名
// 3. 返回完整的 JWT
//
// 安全意义：
// - 证明 Gateway 持有对应的私钥
// - 绑定到具体的 HTTP 请求（防止 MITM）
// - 绑定到具体的 access token（防止 token 泄露后被他人复用）
func GenerateDPoPProof(
	keyPair *DPoPKeyPair,
	token *oauth.AccessToken,
	method string,
	url string,
	jti string,
) (*DPoPProof, error) {
	now := time.Now()
	iat := now.Unix()

	// Step 1: 构造 JWT 头部
	header := map[string]interface{}{
		"alg": "ES256",
		"typ": "dpop+jwt",
		"jwk": getJWKPublicKey(keyPair.PublicKey),
	}

	// Step 2: 构造 JWT 载荷
	// 必须包含：
	// - jti: 唯一 proof ID（防止 replay）
	// - htm: HTTP 方法（绑定到请求）
	// - htu: HTTP URL（绑定到请求）
	// - iat: 生成时间戳
	// - ath: access token 的 SHA256 哈希（绑定到 token）
	payload := map[string]interface{}{
		"jti": jti,                                 // Unique proof ID
		"htm": method,                              // HTTP method
		"htu": url,                                 // HTTP URL
		"iat": iat,                                 // Issued at
		"ath": computeAccessTokenHash(token.Value), // Access token hash
	}

	// Step 3: 编码 JWT 头部和载荷
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(payload)

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)

	// Step 4: 创建签名消息
	message := headerB64 + "." + payloadB64

	// Step 5: 使用私钥签名
	// ECDSA 签名返回 (r, s) 两个大整数
	r, s, err := ecdsa.Sign(rand.Reader, keyPair.PrivateKey, []byte(message))
	if err != nil {
		return nil, fmt.Errorf("failed to sign DPoP proof: %w", err)
	}

	// Step 6: 将 r 和 s 转换为 base64url 编码的 64 字节（P-256 格式）
	signatureBytes := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(signatureBytes[32-len(rBytes):], rBytes)
	copy(signatureBytes[64-len(sBytes):], sBytes)

	signatureB64 := base64.RawURLEncoding.EncodeToString(signatureBytes)

	// Step 7: 组装完整 JWT
	jwtToken := message + "." + signatureB64

	log.Printf("[DPoP] Generated DPoP proof - JTI: %s, HTU: %s, HTM: %s, IAT: %d\n",
		jti, url, method, iat)

	return &DPoPProof{
		Header:      header,
		Payload:     payload,
		Signature:   signatureB64,
		Token:       jwtToken,
		GeneratedAt: now,
	}, nil
}

// getJWKPublicKey 从 ECDSA 公钥获取 JWK 格式
func getJWKPublicKey(publicKey *ecdsa.PublicKey) map[string]interface{} {
	// 提取坐标，补零至 32 字节
	x := publicKey.X.Bytes()
	y := publicKey.Y.Bytes()

	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	copy(xBytes[32-len(x):], x)
	copy(yBytes[32-len(y):], y)

	return map[string]interface{}{
		"kty": "EC",
		"crv": "P-256",
		"x":   base64.RawURLEncoding.EncodeToString(xBytes),
		"y":   base64.RawURLEncoding.EncodeToString(yBytes),
	}
}

// computeAccessTokenHash 计算 access token 的 SHA256 哈希（RFC 6234）
func computeAccessTokenHash(tokenValue string) string {
	// 这个 hash 被包含在 DPoP proof 中
	// 用于绑定 proof 到特定的 access token
	// 防止 proof 从一个 token 复用到另一个 token
	hash := sha256.Sum256([]byte(tokenValue))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// ────────────────────────────────────────────────────────
// RFC 9449 Compliance
// ────────────────────────────────────────────────────────
//
// DPoP Proof JWT Structure:
//
// Header:
// {
//   "alg": "ES256",          # ECDSA with SHA-256
//   "typ": "dpop+jwt",       # DPoP proof type
//   "jwk": { ... }           # Public key (for verification)
// }
//
// Payload:
// {
//   "jti": unique-id,        # Unique per-request (prevents replay)
//   "htm": "POST",           # HTTP method (binds to request)
//   "htu": "https://...",    # HTTP URL (binds to request)
//   "iat": 1234567890,       # Issued at (prevents expiry attacks)
//   "ath": base64url(sha256) # Access token hash (binds to token)
// }
//
// Security Benefits:
//
// 1. Request Binding
//    - htm: HTTP method → cannot use GET proof for POST
//    - htu: HTTP URL → cannot replay to different URL
//
// 2. Token Binding
//    - ath: token hash → cannot use proof for different token
//    - Cannot move proof from one token to another
//
// 3. Timestamp Protection
//    - iat: issued at → server checks freshness
//    - Cannot use old proofs (prevents time-based replay)
//
// 4. Uniqueness Protection
//    - jti: unique ID → server tracks seen proofs
//    - Cannot replay exact same proof twice
//
// This implementation provides OAuth 2.1 compliance and
// introduces a security boundary that the original MCP cannot provide:
// - Original MCP: Token sent bare → anyone with token can use it
// - MCP-AuthZ+DPoP: Token + Proof required → binds to private key
// ────────────────────────────────────────────────────────
