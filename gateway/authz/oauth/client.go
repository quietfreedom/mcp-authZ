package oauth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"time"
)

// OAuthClient OAuth 2.1 客户端
//
// 职责：
// 1. 向 Authorization Server 请求 access tokens
// 2. 管理 client credentials
// 3. 处理 token 续约
//
// 注意：此实现是本地版本（mock），用于演示
// 生产环境应与真实的 Authorization Server 通信
type OAuthClient struct {
	// Client ID 和 Secret
	ClientID     string
	ClientSecret string

	// Authorization Server 地址（用于真实实现）
	AuthServerURL string

	// Token Store 引用
	tokenStore *TokenStore

	// Token 默认过期时间（秒）
	tokenExpirySeconds int64

	// 已颁发的 client credentials（用于测试）
	validClientCredentials map[string]bool
}

// NewOAuthClient 创建 OAuth Client
func NewOAuthClient(clientID string, tokenStore *TokenStore) *OAuthClient {
	return &OAuthClient{
		ClientID:               clientID,
		ClientSecret:           generateRandomSecret(),
		tokenStore:             tokenStore,
		tokenExpirySeconds:     3600, // 1 小时
		validClientCredentials: make(map[string]bool),
	}
}

// RequestAccessToken 请求 access token
//
// 参数：
//   - toolID: 工具 ID
//   - scopes: 申请的权限范围
//   - dPopJKT: DPoP 公钥 thumbprint（绑定 token 到 DPoP 密钥）
//
// 返回：
//   - AccessToken: 新颁发的 token
//
// 这是引入 OAuth 2.1 + DPoP 的关键流程：
// 1. 客户端请求 token，并提交 DPoP 公钥 thumbprint
// 2. Authorization Server 颁发 token，并在其中记录 jkt
// 3. 后续使用 token 时，必须提交由对应私钥签名的 DPoP proof
//
// 安全意义：
// - 原始 OAuth 2.0: Token 就是密码，泄露即全部丧失
// - OAuth 2.1 + DPoP: Token + DPoP 密钥，两者都需要被攻击者获得
func (c *OAuthClient) RequestAccessToken(
	toolID string,
	scopes []string,
	dPopJKT string,
) (*AccessToken, error) {
	// 生成唯一的 token ID
	tokenID := generateTokenID()

	// 生成 token 值（实际应该是签名的 JWT）
	tokenValue := "bearer_" + generateRandomSecret()

	// 计算过期时间
	now := time.Now()
	expiresAt := now.Add(time.Duration(c.tokenExpirySeconds) * time.Second)

	// 创建 token
	token := &AccessToken{
		TokenID:                  tokenID,
		Value:                    tokenValue,
		ToolID:                   toolID,
		Scopes:                   scopes,
		ExpiresAt:                expiresAt,
		DPoPPublicKeyThumbprint: dPopJKT, // ✓ 绑定到 DPoP 公钥
		IssuedAt:                 now,
		Issuer:                   c.ClientID,
		TokenType:                "Bearer",
	}

	// 同时颁发 refresh token
	refreshTokenID := generateTokenID()
	refreshTokenValue := "refresh_" + generateRandomSecret()
	refreshExpiresAt := now.Add(24 * time.Hour)

	refreshToken := &RefreshToken{
		TokenID:       refreshTokenID,
		Value:         refreshTokenValue,
		AccessTokenID: tokenID,
		ToolID:        toolID,
		ExpiresAt:     refreshExpiresAt,
		IssuedAt:      now,
	}

	// 存储 tokens
	if err := c.tokenStore.StoreAccessToken(token); err != nil {
		return nil, fmt.Errorf("failed to store access token: %w", err)
	}

	if err := c.tokenStore.StoreRefreshToken(refreshToken); err != nil {
		return nil, fmt.Errorf("failed to store refresh token: %w", err)
	}

	log.Printf("[OAuthClient] Issued access token - ToolID: %s, Scopes: %v, DPoP JKT: %s...\n",
		toolID, scopes, dPopJKT[:16]+"...")

	return token, nil
}

// RefreshAccessToken 使用 refresh token 续约 access token
//
// 参数：
//   - refreshTokenValue: refresh token 的值
//   - newDPopJKT: 新的 DPoP 公钥 thumbprint（可能已更新）
//
// 返回：
//   - 新的 AccessToken
func (c *OAuthClient) RefreshAccessToken(
	refreshTokenValue string,
	newDPopJKT string,
) (*AccessToken, error) {
	// 这里应该查找 refresh token
	// 为了简单起见，我们假设总是成功
	// 实际应该：
	// 1. 验证 refresh token 的有效性
	// 2. 检查其是否未过期
	// 3. 创建新的 access token
	// 4. 可选地旋转 refresh token

	// 创建新的 token（简化实现）
	return nil, fmt.Errorf("refresh token flow not yet implemented")
}

// IntrospectAccessToken 内省 access token（检查其有效性）
//
// 这用于 Gateway 在使用 token 前进行验证
func (c *OAuthClient) IntrospectAccessToken(tokenValue string) (*AccessToken, error) {
	token, err := c.tokenStore.GetAccessTokenByValue(tokenValue)
	if err != nil {
		return nil, err
	}

	// 验证 token 未过期
	if token.IsExpired() {
		return nil, fmt.Errorf("token has expired")
	}

	return token, nil
}

// generateTokenID 生成唯一的 token ID
func generateTokenID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// generateRandomSecret 生成随机的 secret 字符串
func generateRandomSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ────────────────────────────────────────────────────────
// OAuth 2.1 Authorization Flow with DPoP
// ────────────────────────────────────────────────────────
//
// This implementation demonstrates the OAuth 2.1 + DPoP flow:
//
// 1. Tool requests access token:
//    - Submits: tool_id, scopes, DPoP_public_key_jkt
//
// 2. Authorization Server (OAuthClient) validates and issues:
//    - AccessToken with jkt bound (BoundToDPoP property)
//    - Token cannot be used without DPoP proof from matching key
//
// 3. Gateway generates DPoP proof when using token:
//    - Private key signs the proof
//    - Proof includes reference to access token (ath hash)
//    - Backend verifies: proof signed by key with matching jkt
//
// Security Properties:
// - Even if token leaks to attacker, cannot use without private key
// - DPoP proof includes request-specific data (htu, htm)
// - Cannot replay the same proof twice (unique jti per request)
//
// This creates a security boundary not present in original MCP:
// Original MCP: Access Control at backend only, token is password
// MCP-AuthZ+DPoP: Access Control at Gateway, token+proof required
// ────────────────────────────────────────────────────────
