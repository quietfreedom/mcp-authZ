package dpop

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
)

// DPoPKeyPair DPoP 密钥对结构
//
// DPoP (Demonstration of Proof-of-Possession) 核心概念：
// - 使用 ECDSA P-256 椭圆曲线密钥对
// - 公钥用于生成 thumbprint（jkt），存储在 token 中
// - 私钥用于签名 DPoP proof JWT，实现绑定
type DPoPKeyPair struct {
	// 私钥（秘密，仅 Gateway 持有）
	PrivateKey *ecdsa.PrivateKey

	// 公钥（可公开）
	PublicKey *ecdsa.PublicKey

	// 公钥 JWK Thumbprint (RFC 8949)
	// 这是 DPoP 的"证明"——token 中记录这个值
	// 每次使用 token 时，都必须提交由对应私钥签名的 proof
	PublicKeyThumbprint string

	// 密钥对 ID
	KeyID string
}

// NewDPoPKeyPair 生成新的 DPoP 密钥对
//
// 这是引入 DPoP 的关键步骤：
// 1. 生成 P-256 密钥对
// 2. 计算公钥的 JWK Thumbprint
// 3. 后续所有使用此密钥的 proof 都会绑定到这个 thumbprint
//
// 安全说明：
// - 私钥必须安全存储（本实现存内存，生产环境应使用 HSM）
// - 公钥 thumbprint 可以公开和存储在 token 中
// - DPoP proof 由私钥签名，只有持有私钥的实体能生成
func NewDPoPKeyPair(keyID string) (*DPoPKeyPair, error) {
	// 使用 crypto/rand 生成随机曲线参数
	// Go 1.24 使用 elliptic.P256() 返回 elliptic.Curve
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ECDSA key pair: %w", err)
	}

	publicKey := &privateKey.PublicKey

	// 计算公钥的 JWK Thumbprint
	// 这是 RFC 8949 标准的 JWK Thumbprint
	jkt, err := computeJWKThumbprint(publicKey)
	if err != nil {
		return nil, fmt.Errorf("failed to compute JWK thumbprint: %w", err)
	}

	log.Printf("[DPoP] Generated new key pair (ID: %s, JKT: %s)\n", keyID, jkt[:16]+"...")

	return &DPoPKeyPair{
		PrivateKey:          privateKey,
		PublicKey:           publicKey,
		PublicKeyThumbprint: jkt,
		KeyID:               keyID,
	}, nil
}

// computeJWKThumbprint 计算 ECDSA 公钥的 JWK Thumbprint
//
// 实现 RFC 8949 标准的 JWK Thumbprint 计算：
// 1. 构造 JWK 对象
// 2. 序列化为规范 JSON（字段按字母序）
// 3. 计算 SHA256 哈希
// 4. Base64URL 编码
func computeJWKThumbprint(publicKey *ecdsa.PublicKey) (string, error) {
	// 提取坐标，补零至 32 字节（P-256 标准）
	x := publicKey.X.Bytes()
	y := publicKey.Y.Bytes()

	// 补零
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	copy(xBytes[32-len(x):], x)
	copy(yBytes[32-len(y):], y)

	// 创建 JWK 对象（RFC 7517）
	// 字段必须按字母序排列（规范形式）
	jwk := map[string]interface{}{
		"crv": "P-256",
		"kty": "EC",
		"x":   base64.RawURLEncoding.EncodeToString(xBytes),
		"y":   base64.RawURLEncoding.EncodeToString(yBytes),
	}

	// 规范化序列化（确保字段顺序一致）
	jwkJSON, err := json.Marshal(jwk)
	if err != nil {
		return "", fmt.Errorf("failed to marshal JWK: %w", err)
	}

	// 计算 SHA256 哈希
	hash := sha256.Sum256(jwkJSON)

	// Base64URL 编码
	jkt := base64.RawURLEncoding.EncodeToString(hash[:])

	return jkt, nil
}

// ────────────────────────────────────────────────────────
// DPoP Security Analysis
// ────────────────────────────────────────────────────────
//
// DPoP (RFC 9449 Draft) Core Security Properties:
//
// 1. Sender-Constrained Tokens
//    - Token is bound to a specific public key (via jkt)
//    - Only holder of corresponding private key can use it
//    - Even if token leaks, cannot be used without private key
//
// 2. Proof of Possession
//    - Each token use requires fresh DPoP proof (signed JWT)
//    - Proof contains proof of possessing the private key
//    - Cannot replay same proof (jti + timestamp check)
//
// 3. Attack Prevention
//    - Token Theft: Useless without private key
//    - Replay: Each use requires fresh timestamp + unique jti
//    - Man-in-the-Middle: Proof is bound to specific HTTP request (htu + htm)
//
// 4. Advantage over Bearer Tokens
//    Original OAuth 2.0:
//      - Token leaked → full compromise (attacker can use anywhere)
//
//    OAuth 2.1 + DPoP:
//      - Token leaked → limited damage (useless without private key)
//      - Private key leaked → can generate fresh proofs (but limited by scope)
//      - Both leaked → compromise (but now has two secrets to keep)
//
// This implementation in Gateway creates additional protection layer:
// - Gateway generates DPoP proofs on behalf of Tools
// - Gateway holds the private key securely
// - Tools never see the private key
// - Only Gateway can send DPoP proofs to backend MCP Server
//
// ────────────────────────────────────────────────────────
