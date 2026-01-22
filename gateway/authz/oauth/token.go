package oauth

import (
	"time"
)

// AccessToken OAuth 2.1 Access Token 定义
//
// 核心安全设计：
// 1. Token 与 ToolID 强绑定 - 防止跨工具复用
// 2. Token 与 DPoP 公钥强绑定 (jkt) - 防止 token 泄露复用
//
// DPoP (Demonstration of Proof-of-Possession) 引入的安全边界：
// 原始 OAuth 2.0: Token 泄露后可被任意使用
// OAuth 2.1 + DPoP: Token 只能由持有对应私钥的实体使用
type AccessToken struct {
	// Token 唯一标识
	TokenID string

	// Token 文本本身（JW T或不透明字符串）
	Value string

	// Tool 身份绑定
	// 此 token 只能用于访问指定的 tool
	ToolID string

	// OAuth Scopes
	// 限制 token 的权限范围
	Scopes []string

	// Token 过期时间
	ExpiresAt time.Time

	// DPoP Public Key Thumbprint (RFC 8949 JWK Thumbprint)
	// This is the core of sender-constrained tokens
	//
	// DPoP 的工作原理：
	// 1. Client 生成 ECDSA P-256 密钥对
	// 2. 在获取 token 时，提交公钥 thumbprint 给 Authorization Server
	// 3. Authorization Server 在 token 中记录这个 jkt
	// 4. 使用 token 时，必须提交 DPoP proof (由私钥签名的 JWT)
	// 5. 校验器验证 proof 的签名并检查 jkt 匹配
	//
	// 安全优势：即使 token 泄露，没有私钥的攻击者也无法使用
	DPoPPublicKeyThumbprint string

	// Token 生成时间
	IssuedAt time.Time

	// 发行者（通常是 Authorization Server）
	Issuer string

	// Token 类型（通常 "Bearer" 或 "DPoP"）
	TokenType string

	// Refresh Token（可选，用于续约）
	RefreshToken string

	// RefreshToken 过期时间
	RefreshExpiresAt time.Time
}

// RefreshToken OAuth 2.1 Refresh Token 定义
type RefreshToken struct {
	// Token 唯一标识
	TokenID string

	// Token 文本
	Value string

	// 关联的 Access Token
	AccessTokenID string

	// Tool 身份（与 access token 相同）
	ToolID string

	// 过期时间
	ExpiresAt time.Time

	// 生成时间
	IssuedAt time.Time
}

// IsExpired 检查 token 是否过期
func (t *AccessToken) IsExpired() bool {
	return time.Now().After(t.ExpiresAt)
}

// IsRefreshExpired 检查 refresh token 是否过期
func (t *AccessToken) IsRefreshExpired() bool {
	return time.Now().After(t.RefreshExpiresAt)
}

// HasScope 检查 token 是否包含指定的 scope
func (t *AccessToken) HasScope(scope string) bool {
	for _, s := range t.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// HasScopes 检查 token 是否包含所有指定的 scopes
func (t *AccessToken) HasScopes(scopes []string) bool {
	for _, required := range scopes {
		found := false
		for _, tokenScope := range t.Scopes {
			if tokenScope == required {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// BoundToTool 检查 token 是否绑定到指定的 tool
func (t *AccessToken) BoundToTool(toolID string) bool {
	return t.ToolID == toolID
}

// BoundToDPoP 检查 token 是否绑定到指定的 DPoP 公钥
func (t *AccessToken) BoundToDPoP(jkt string) bool {
	return t.DPoPPublicKeyThumbprint == jkt
}

// ────────────────────────────────────────────────────────
// OAuth 2.1 Compliance Notes
// ────────────────────────────────────────────────────────
//
// This implementation follows RFC 6749 (OAuth 2.0) and the upcoming
// OAuth 2.1 specification, with additional security via DPoP.
//
// Key security properties:
//
// 1. Sender-Constrained Tokens (RFC 8705 + DPoP)
//    - Token is bound to a specific tool (BoundToTool)
//    - Token is bound to a specific DPoP key (BoundToDPoP)
//    - Even if token leaks, only the key holder can use it
//
// 2. Scope Limitation
//    - Token specifies exactly what scopes it can use
//    - Cannot be used for operations outside its scopes
//
// 3. Time-Limited
//    - Token expires after fixed time
//    - Reduces window of exposure if compromised
//    - Refresh token allows renewal without user interaction
//
// 4. Tool Isolation
//    - Token is bound to specific tool
//    - Cannot be used to access other tools
//    - Implements principle of least privilege
//
// ────────────────────────────────────────────────────────
