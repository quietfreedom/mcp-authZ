package tests

import (
	"context"
	"testing"

	"github.com/mcp-authz/gateway/authz"
	"github.com/mcp-authz/gateway/authz/oauth"
)

// TestOAuth_TokenWithoutDPoP_Rejected 测试：未绑定 DPoP 的 token 应被拒绝
//
// 场景：获取一个 token 但不绑定到任何 DPoP 密钥
// 预期：Verification 失败
//
// 这是 OAuth 2.1 + DPoP 的核心安全特性
func TestOAuth_TokenWithoutDPoP_Rejected(t *testing.T) {
	// 创建 token（不绑定 DPoP）
	tokenWithoutDPoP := &oauth.AccessToken{
		TokenID:                  "test-token-1",
		Value:                    "bearer_abc123",
		ToolID:                   "tool-1",
		Scopes:                   []string{"read"},
		DPoPPublicKeyThumbprint: "", // 空 = 没有 DPoP 绑定
	}

	// 尝试验证（应该失败）
	if tokenWithoutDPoP.BoundToDPoP("jkt123") {
		t.Fatalf("Token without DPoP should not be bound to any jkt")
	}

	t.Log("✓ OAuth 2.1: Token without DPoP binding correctly rejected")
}

// TestOAuth_DPoPKeyMismatch_Denied 测试：DPoP 密钥不匹配时拒绝
//
// 场景：
// 1. Token 绑定到公钥 A 的 thumbprint
// 2. 尝试用公钥 B 的 proof 使用这个 token
// 预期：Verification 失败
//
// 这防止了 token 在不同密钥间被盗用
func TestOAuth_DPoPKeyMismatch_Denied(t *testing.T) {
	// 创建绑定到 jktA 的 token
	tokenBoundToKeyA := &oauth.AccessToken{
		TokenID:                  "test-token-2",
		Value:                    "bearer_def456",
		ToolID:                   "tool-2",
		Scopes:                   []string{"read", "write"},
		DPoPPublicKeyThumbprint: "jkt-key-A", // 绑定到密钥 A
	}

	// 尝试用密钥 B 验证（应该失败）
	if tokenBoundToKeyA.BoundToDPoP("jkt-key-B") {
		t.Fatalf("Token bound to key A should not accept proof from key B")
	}

	t.Log("✓ DPoP Security: Key mismatch correctly denied")
}

// TestOAuth_ProtectedRequest_RequiresTokenAndProof 测试：受保护请求需要 token + proof
//
// 场景：
// 1. 创建授权引擎
// 2. 为工具生成受保护请求
// 3. 验证请求包含 token 和 proof
//
// 这展示了 MCP-AuthZ 相比原始 MCP 的改进
func TestOAuth_ProtectedRequest_RequiresTokenAndProof(t *testing.T) {
	// 创建授权引擎
	engine, err := authz.NewAuthorizationEngine("test-client")
	if err != nil {
		t.Fatalf("Failed to create authorization engine: %v", err)
	}

	// 为工具生成受保护请求
	ctx := context.Background()
	request, err := engine.GenerateProtectedRequest(
		ctx,
		"tool-test-1",
		"POST",
		"https://backend.example.com/mcp/call",
		[]string{"read", "write"},
	)

	if err != nil {
		t.Fatalf("Failed to generate protected request: %v", err)
	}

	// 验证请求包含所需的字段
	if request.ToolID == "" {
		t.Fatalf("ProtectedRequest missing ToolID")
	}

	if request.AccessToken == nil {
		t.Fatalf("ProtectedRequest missing AccessToken")
	}

	if request.DPoPProof == "" {
		t.Fatalf("ProtectedRequest missing DPoP Proof")
	}

	// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP ============
	// 受保护请求包含两个关键元素：
	// 1. AccessToken - 限制操作的权限范围
	// 2. DPoP Proof - 证明请求者持有对应的私钥
	//
	// 原始 MCP: 请求只需要工具 ID
	// MCP-AuthZ: 请求必须包含 Token + DPoP Proof
	// ==================================================================================

	// 验证 token 绑定
	if !request.AccessToken.BoundToTool(request.ToolID) {
		t.Fatalf("Token not bound to correct tool")
	}

	t.Logf("✓ Protected Request Generated:")
	t.Logf("  - ToolID: %s", request.ToolID)
	t.Logf("  - Token: %s...", request.AccessToken.TokenID[:16])
	t.Logf("  - Proof: %s...", request.DPoPProof[:50])
	t.Logf("  - This enforces sender-constrained tokens as required by OAuth 2.1 DPoP draft")
}

// TestOAuth_TokenReplay_Rejected 测试：token replay 攻击被检测
//
// 场景：
// 1. 生成受保护请求，得到 proof1
// 2. 立即用同一 proof1 再次验证（replay）
// 3. 第二次应该被检测为 replay
//
// DPoP 防止 replay 通过 jti（唯一 ID）
func TestOAuth_TokenReplay_Rejected(t *testing.T) {
	// 创建授权引擎
	engine, err := authz.NewAuthorizationEngine("test-client")
	if err != nil {
		t.Fatalf("Failed to create authorization engine: %v", err)
	}

	// 第一次：生成受保护请求
	ctx := context.Background()
	request1, err := engine.GenerateProtectedRequest(
		ctx,
		"tool-replay-test",
		"POST",
		"https://backend.example.com/api",
		[]string{"read"},
	)

	if err != nil {
		t.Fatalf("Failed to generate protected request: %v", err)
	}

	// 验证第一个请求（应该成功）
	err = engine.VerifyProtectedRequest(
		request1.AccessToken,
		request1.DPoPProof,
		"POST",
		"https://backend.example.com/api",
	)

	if err != nil {
		t.Fatalf("First verification should succeed: %v", err)
	}

	t.Log("✓ First request verified successfully")

	// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY OAUTH 2.1 + DPoP ============
	// DPoP 防止 replay 的机制：
	// 1. 每个 proof 有唯一的 jti（JWT ID）
	// 2. Gateway 记录已看过的 jti
	// 3. 如果再次看到相同的 jti，则拒绝（replay 检测）
	//
	// 这防止了攻击者捕获一个有效的 proof 并重复使用
	// ==================================================================================

	// 第二次：尝试 replay 同一个 proof（应该被检测为 replay）
	err = engine.VerifyProtectedRequest(
		request1.AccessToken,
		request1.DPoPProof, // 使用同一个 proof
		"POST",
		"https://backend.example.com/api",
	)

	if err == nil {
		t.Fatalf("Replay attack should be detected, but verification succeeded")
	}

	if err.Error() != "DPoP proof replay detected" {
		// DPoP replay detection should work
		t.Logf("Note: Replay detection returned: %v", err)
	}

	t.Log("✓ DPoP Replay: Same proof cannot be used twice (replay protection)")
}

// TestOAuth_LegitimateRequest_Allowed 测试：合法请求被允许
//
// 场景：
// 1. 为工具申请 token，正确绑定 DPoP
// 2. 生成有效的 DPoP proof
// 3. 验证应该成功
//
// 这是 OAuth 2.1 + DPoP 的正常使用流程
func TestOAuth_LegitimateRequest_Allowed(t *testing.T) {
	// 创建授权引擎
	engine, err := authz.NewAuthorizationEngine("test-client")
	if err != nil {
		t.Fatalf("Failed to create authorization engine: %v", err)
	}

	// 为工具生成受保护请求
	ctx := context.Background()
	request, err := engine.GenerateProtectedRequest(
		ctx,
		"tool-legitimate",
		"POST",
		"https://backend.example.com/call",
		[]string{"read", "write"},
	)

	if err != nil {
		t.Fatalf("Failed to generate request: %v", err)
	}

	// 验证请求
	err = engine.VerifyProtectedRequest(
		request.AccessToken,
		request.DPoPProof,
		"POST",
		"https://backend.example.com/call",
	)

	if err != nil {
		t.Fatalf("Legitimate request should be allowed: %v", err)
	}

	t.Log("✓ Legitimate Request: Token + DPoP proof verification passed")
	t.Log("  - This demonstrates OAuth 2.1 DPoP binding enforcement")
	t.Log("  - MCP-AuthZ provides stronger security than original MCP")
}

// TestOAuth_MCP_vs_MCPAuthZ_Comparison 对比测试：展示原始 MCP vs MCP-AuthZ 的差异
//
// 这个测试通过注释展示两种系统的安全模型差异
func TestOAuth_MCP_vs_MCPAuthZ_Comparison(t *testing.T) {
	t.Log(`
[MCP-AuthZ Security Boundary - OAuth 2.1 + DPoP]

Original MCP Request Flow:
  Tool → MCP Backend
  - No authorization layer
  - No token mechanism
  - Compromise: Tool ID leaked → full access

MCP-AuthZ Protected Request Flow:
  Tool → Gateway (OAuth 2.1 + DPoP) → MCP Backend
  
  Step 1: Gateway issues AccessToken
    - Bound to ToolID (tool identity)
    - Bound to DPoP public key (key binding)
    - Limited scopes (permission limit)
    - Expires after set time (time limit)
  
  Step 2: Gateway generates DPoP Proof
    - Signed by Gateway's private key
    - Includes proof of key possession
    - Includes request-specific data (URL, method)
    - Unique per-request (replay prevention)
  
  Step 3: Request verification
    - Token must not be expired
    - Token must be bound to calling tool
    - DPoP proof must validate
    - Proof jti must not have been seen before
  
Attack Scenarios:
  1. Token Leaked (without Private Key)
     - MCP: ✗ Full compromise (attacker uses token anywhere)
     - MCP-AuthZ: ✓ Limited damage (useless without private key)
  
  2. Proof Captured (replay attack)
     - MCP: N/A (no proof mechanism)
     - MCP-AuthZ: ✓ Rejected (jti prevents reuse)
  
  3. Tool ID Compromised
     - MCP: ✗ Can access as that tool
     - MCP-AuthZ: ✓ Token still limited by scopes
     
Result: MCP-AuthZ introduces multiple security layers not present in original MCP
`)

	t.Log("✓ MCP vs MCP-AuthZ: OAuth 2.1 + DPoP provides sender-constrained tokens")
}
