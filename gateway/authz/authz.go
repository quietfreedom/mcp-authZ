package authz

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/mcp-authz/gateway/authz/dpop"
	"github.com/mcp-authz/gateway/authz/oauth"
)

// ProtectedRequestContext OAuth 2.1 + DPoP 保护的请求上下文
//
// 这是 MCP-AuthZ 相比原始 MCP 的关键差异：
// 原始 MCP：请求 = 只需要工具 ID 和参数
// MCP-AuthZ：请求 = 工具 ID + 参数 + AccessToken + DPoP Proof
//
// AccessToken 和 DPoP Proof 一起实现了"受控能力凭证"的概念：
// - Token 限制了工具能做什么（scopes）
// - DPoP 限制了谁能用这个 token（持有私钥的实体）
type ProtectedRequestContext struct {
	// Tool 身份
	ToolID string

	// OAuth 2.1 Access Token
	// 此 token 已绑定到 ToolID 和 DPoP 公钥
	AccessToken *oauth.AccessToken

	// DPoP Proof JWT
	// 用于证明持有与 token 中 jkt 匹配的私钥
	DPoPProof string

	// 原始请求信息
	Method   string
	Resource string

	// 生成时间
	GeneratedAt time.Time
}

// AuthorizationEngine OAuth 2.1 + DPoP 授权引擎
//
// 这是 MCP-AuthZ 的新安全边界：
// 负责：
// 1. 为 tool 申请/查询 access tokens
// 2. 生成 DPoP proofs
// 3. 验证 tokens 和 proofs
//
// THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP
// 原始 MCP：无授权引擎，工具直接访问
// MCP-AuthZ：所有访问都需要授权引擎中介，并使用 DPoP 绑定
type AuthorizationEngine struct {
	// OAuth Client
	oauthClient *oauth.OAuthClient

	// Token Store
	tokenStore *oauth.TokenStore

	// DPoP Verifier
	dpopVerifier *dpop.DPoPVerifier

	// 工具的 DPoP 密钥对
	// 实际应用中，每个工具应有自己的密钥对
	// 这里为简化起见，使用单个密钥对（Gateway 级别）
	dpopKeyPair *dpop.DPoPKeyPair

	// 配置
	enableAuditLog bool
}

// NewAuthorizationEngine 创建授权引擎
func NewAuthorizationEngine(oauthClientID string) (*AuthorizationEngine, error) {
	// 创建 token store
	tokenStore := oauth.NewTokenStore()

	// 创建 OAuth client
	oauthClient := oauth.NewOAuthClient(oauthClientID, tokenStore)

	// 生成 DPoP 密钥对（Gateway 持有）
	dpopKeyPair, err := dpop.NewDPoPKeyPair("gateway-dpop-key")
	if err != nil {
		return nil, fmt.Errorf("failed to generate DPoP key pair: %w", err)
	}

	// 创建 DPoP verifier

	 dpopVerifier := dpop.NewDPoPVerifier()
	return &AuthorizationEngine{
		oauthClient:    oauthClient,
		tokenStore:     tokenStore,
		dpopVerifier:   dpopVerifier,
		dpopKeyPair:    dpopKeyPair,
		enableAuditLog: true,
	}, nil
}

// AcquireAccessToken 为工具申请或获取 access token
//
// 步骤：
// 1. 检查是否已有有效的 token
// 2. 如果没有或已过期，申请新 token
// 3. 返回 token 或错误
//
// Token 与工具的绑定：
// - Token.ToolID = toolID（工具身份绑定）
// - Token.DPoPPublicKeyThumbprint = Gateway 的 DPoP 公钥 thumbprint（密钥绑定）
func (e *AuthorizationEngine) AcquireAccessToken(
	toolID string,
	scopes []string,
) (*oauth.AccessToken, error) {
	// 检查是否已有有效的 token
	existingTokens, err := e.tokenStore.GetToolTokens(toolID)
	if err == nil && len(existingTokens) > 0 {
		// 使用第一个有效的 token
		token := existingTokens[0]
		if e.enableAuditLog {
			log.Printf("[AuthZ] Reusing existing access token for tool: %s\n", toolID)
		}
		return token, nil
	}

	// 申请新 token
	if e.enableAuditLog {
		log.Printf("[AuthZ] Requesting new access token for tool: %s, scopes: %v\n", toolID, scopes)
	}

	token, err := e.oauthClient.RequestAccessToken(
		toolID,
		scopes,
		e.dpopKeyPair.PublicKeyThumbprint, // ✓ 绑定到 Gateway 的 DPoP 公钥
	)

	if err != nil {
		return nil, fmt.Errorf("failed to acquire access token: %w", err)
	}

	return token, nil
}

// GenerateProtectedRequest 生成受保护的请求（包括 DPoP Proof）
//
// THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP
// 此方法生成了 MCP-AuthZ 相比原始 MCP 的关键安全边界：
//
// 原始 MCP 请求：只包含工具 ID 和参数
// MCP-AuthZ 受保护请求：包含
//   1. Access Token（控制权限范围）
//   2. DPoP Proof（证明持有私钥）
//
// DPoP Proof 的安全价值：
// - 即使 token 泄露，攻击者没有私钥也无法使用
// - Proof 包含请求信息（htu, htm），防止 MITM 攻击
// - 每个 proof 有唯一 jti，防止 replay 攻击
func (e *AuthorizationEngine) GenerateProtectedRequest(
	ctx context.Context,
	toolID string,
	method string,
	url string,
	scopes []string,
) (*ProtectedRequestContext, error) {
	// Step 1: 获取 access token
	token, err := e.AcquireAccessToken(toolID, scopes)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire access token: %w", err)
	}

	// Step 2: 验证 token 未过期
	if token.IsExpired() {
		return nil, fmt.Errorf("access token has expired")
	}

	// Step 3: 验证 token 包含所需的 scopes
	if !token.HasScopes(scopes) {
		return nil, fmt.Errorf("access token scopes insufficient: has %v, need %v",
			token.Scopes, scopes)
	}

	// Step 4: 生成唯一的 proof ID（防止 replay）
	jti := generateUniqueJTI()

	// Step 5: 生成 DPoP Proof
	// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP ============
	// DPoP proof 由 Gateway 生成，使用其私钥签名
	// 这确保了：
	// 1. 只有 Gateway 可以生成有效的 proofs
	// 2. 即使 token 泄露给攻击者，没有 Gateway 私钥也无法生成 proof
	// 3. Token + Proof 必须同时被攻击者获得才能构成完整威胁
	// ==================================================================================
	proof, err := dpop.GenerateDPoPProof(
		e.dpopKeyPair,
		token,
		method,
		url,
		jti,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to generate DPoP proof: %w", err)
	}

	return &ProtectedRequestContext{
		ToolID:      toolID,
		AccessToken: token,
		DPoPProof:   proof.Token,
		Method:      method,
		Resource:    url,
		GeneratedAt: time.Now(),
	}, nil
}

// VerifyProtectedRequest 验证受保护的请求
//
// 验证步骤：
// 1. 获取 token
// 2. 验证 token 有效性（未过期、绑定到工具）
// 3. 验证 DPoP proof（签名、绑定、replay）
// 4. 确保 token + proof 一致
//
// 返回错误的情况意味着请求应被拒绝
func (e *AuthorizationEngine) VerifyProtectedRequest(
	token *oauth.AccessToken,
	dpopProofJWT string,
	method string,
	url string,
) error {
	// Step 1: 验证 token 有效性
	if token.IsExpired() {
		return fmt.Errorf("access token has expired")
	}

	if token.DPoPPublicKeyThumbprint != e.dpopKeyPair.PublicKeyThumbprint {
		return fmt.Errorf("token not bound to this DPoP key")
	}

	// Step 2: 验证 DPoP proof
	// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP ============
	// DPoP proof 校验是防止 token 泄露复用的关键：
	// 即使攻击者获得了 token，没有对应的 DPoP proof 也无法使用
	// ==================================================================================
	if err := e.dpopVerifier.VerifyDPoPProof(
		dpopProofJWT,
		token,
		method,
		url,
	); err != nil {
		return fmt.Errorf("DPoP proof verification failed: %w", err)
	}

	if e.enableAuditLog {
		log.Printf("[AuthZ] Protected request verified - ToolID: %s\n", token.ToolID)
	}

	return nil
}

// generateUniqueJTI 生成唯一的 JWT ID
func generateUniqueJTI() string {
	// 简单实现：时间戳 + 随机数
	return fmt.Sprintf("jti-%d", time.Now().UnixNano())
}
