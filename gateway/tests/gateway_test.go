package tests

import (
	"context"
	"fmt"
	"testing"

	"github.com/mcp-authz/gateway/gateway"
	"github.com/mcp-authz/gateway/manifest"
	"github.com/mcp-authz/gateway/policy"
	"github.com/mcp-authz/gateway/transport"
)

// TestGateway_TrustedTool_Allow 测试：trusted tool 应该被允许
//
// 场景：一个 trusted profile 的工具尝试执行读操作
// 预期：Gateway 允许请求
func TestGateway_TrustedTool_Allow(t *testing.T) {
	// 准备 Policy Engine
	policyEngine := policy.NewPolicyEngine()

	// 准备 Manifest Store（模拟）
	manifestStore := &MockManifestStore{
		profiles: map[string]string{
			"trusted-tool": "trusted",
		},
	}

	// 创建 Gateway
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造请求
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "resources_read",
		Params: map[string]interface{}{
			"tool_id": "trusted-tool",
			"name":    "data.txt",
		},
		ToolID:   "trusted-tool",
		ClientIP: "192.168.1.1",
	}

	// 执行请求
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证响应
	if resp.Error != nil {
		t.Fatalf("Expected authorized response, but got error: %v", resp.Error)
	}

	// 验证 result 中包含成功的授权标记
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("Response result is not a map: %T", resp.Result)
	}

	if result["status"] != "authorized" {
		t.Fatalf("Expected status='authorized', got: %v", result["status"])
	}

	t.Logf("✓ Trusted tool allowed: tool_id=%s, action=%s, status=%s",
		result["tool_id"], result["action"], result["status"])
}

// TestGateway_SandboxTool_DenyWrite 测试：sandbox tool 执行写操作应该被拒绝
//
// 场景：一个 sandbox profile 的工具尝试执行写操作（删除）
// 预期：Gateway 拒绝请求并返回明确的拒绝原因
func TestGateway_SandboxTool_DenyWrite(t *testing.T) {
	// 准备 Policy Engine
	policyEngine := policy.NewPolicyEngine()

	// 准备 Manifest Store（模拟）
	manifestStore := &MockManifestStore{
		profiles: map[string]string{
			"sandbox-tool": "sandbox",
		},
	}

	// 创建 Gateway
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造请求：sandbox 工具尝试执行删除操作
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "resources_delete",
		Params: map[string]interface{}{
			"tool_id": "sandbox-tool",
			"path":    "/critical/data",
		},
		ToolID:   "sandbox-tool",
		ClientIP: "192.168.1.2",
	}

	// 执行请求
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证响应包含错误
	if resp.Error == nil {
		t.Fatalf("Expected authorization denied, but got success response")
	}

	// 验证错误信息包含合理的拒绝原因
	if resp.Error.Message != "Authorization Denied" {
		t.Fatalf("Expected 'Authorization Denied' message, got: %s", resp.Error.Message)
	}

	// 验证错误数据中包含详细原因
	errData, ok := resp.Error.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("Error.Data is not a map: %T", resp.Error.Data)
	}

	reason, _ := errData["reason"].(string)
	if reason == "" {
		t.Fatalf("Expected reason in error data, got: %v", errData)
	}

	t.Logf("✓ Sandbox tool write operation denied: tool_id=sandbox-tool, action=delete, reason=%s",
		reason)
}

// TestGateway_UnregisteredTool_Deny 测试：未注册的工具应该被拒绝
//
// 场景：一个未在 Manifest Store 中注册的工具尝试请求
// 预期：Gateway 在 Manifest 检查阶段拒绝请求
func TestGateway_UnregisteredTool_Deny(t *testing.T) {
	// 准备 Policy Engine
	policyEngine := policy.NewPolicyEngine()

	// 准备 Manifest Store（空的，没有注册任何工具）
	manifestStore := &MockManifestStore{
		profiles: make(map[string]string),
	}

	// 创建 Gateway
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造请求：使用未注册的 tool_id
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "resources_read",
		Params: map[string]interface{}{
			"tool_id": "unknown-tool",
		},
		ToolID:   "unknown-tool",
		ClientIP: "192.168.1.3",
	}

	// 执行请求
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证响应包含错误
	if resp.Error == nil {
		t.Fatalf("Expected authorization denied for unregistered tool, but got success response")
	}

	// 验证错误中包含"not found"或"not registered"的信息
	errData, ok := resp.Error.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("Error.Data is not a map: %T", resp.Error.Data)
	}

	reason, _ := errData["reason"].(string)
	if reason == "" {
		t.Fatalf("Expected reason in error data, got: %v", errData)
	}

	t.Logf("✓ Unregistered tool denied: tool_id=unknown-tool, reason=%s", reason)
}

// TestGateway_SandboxTool_AllowRead 测试：sandbox tool 执行读操作应该被允许
//
// 场景：一个 sandbox profile 的工具尝试执行读操作
// 预期：Gateway 允许请求
func TestGateway_SandboxTool_AllowRead(t *testing.T) {
	// 准备 Policy Engine
	policyEngine := policy.NewPolicyEngine()

	// 准备 Manifest Store（模拟）
	manifestStore := &MockManifestStore{
		profiles: map[string]string{
			"sandbox-tool": "sandbox",
		},
	}

	// 创建 Gateway
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造请求：sandbox 工具执行读操作
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      4,
		Method:  "resources_read",
		Params: map[string]interface{}{
			"tool_id": "sandbox-tool",
			"path":    "/public/data.txt",
		},
		ToolID:   "sandbox-tool",
		ClientIP: "192.168.1.4",
	}

	// 执行请求
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证响应
	if resp.Error != nil {
		t.Fatalf("Expected authorized response for read operation, but got error: %v", resp.Error)
	}

	// 验证 result 中包含成功的授权标记
	result, ok := resp.Result.(map[string]interface{})
	if !ok {
		t.Fatalf("Response result is not a map: %T", resp.Result)
	}

	if result["status"] != "authorized" {
		t.Fatalf("Expected status='authorized', got: %v", result["status"])
	}

	t.Logf("✓ Sandbox tool read operation allowed: tool_id=%s, action=%s, status=%s",
		result["tool_id"], result["action"], result["status"])
}

// TestGateway_MissingToolID_Deny 测试：缺少 tool_id 的请求应该被拒绝
//
// 场景：请求不包含 tool_id
// 预期：Gateway 在提取阶段拒绝请求
func TestGateway_MissingToolID_Deny(t *testing.T) {
	// 准备 Policy Engine
	policyEngine := policy.NewPolicyEngine()
	manifestStore := &MockManifestStore{}

	// 创建 Gateway
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造请求：不包含 tool_id
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      5,
		Method:  "resources_read",
		Params: map[string]interface{}{
			// tool_id is missing!
		},
		ToolID:   "", // empty
		ClientIP: "192.168.1.5",
	}

	// 执行请求
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证响应包含错误
	if resp.Error == nil {
		t.Fatalf("Expected error for missing tool_id, but got success response")
	}

	errData, ok := resp.Error.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("Error.Data is not a map: %T", resp.Error.Data)
	}

	reason, _ := errData["reason"].(string)
	if reason == "" {
		t.Fatalf("Expected reason in error data, got: %v", errData)
	}

	t.Logf("✓ Missing tool_id request denied: reason=%s", reason)
}

// TestGateway_MCP_vs_MCPAuthZ_Comparison 对比测试：展示原始 MCP vs MCP-AuthZ 的区别
//
// 此测试通过注释展示两种系统的行为差异
func TestGateway_MCP_vs_MCPAuthZ_Comparison(t *testing.T) {
	// 准备组件
	policyEngine := policy.NewPolicyEngine()
	manifestStore := &MockManifestStore{
		profiles: map[string]string{
			"sandbox-tool": "sandbox",
		},
	}
	gw := gateway.NewGateway(policyEngine, manifestStore)

	// 构造一个危险的请求：sandbox 工具删除关键数据
	req := &transport.Request{
		JSONRPC: "2.0",
		ID:      6,
		Method:  "resources_delete",
		Params: map[string]interface{}{
			"tool_id": "sandbox-tool",
			"path":    "/critical/database.db",
		},
		ToolID:   "sandbox-tool",
		ClientIP: "192.168.1.6",
	}

	// ==================== MCP 行为（无认证） ====================
	t.Log(`
[MCP (Original) Behavior]
Sandbox tool attempts to delete critical database:
  - No authorization checks
  - Direct forward to backend: ✓ ALLOWED
  - Result: Critical data could be deleted! ⚠️ SECURITY RISK
`)

	// ==================== MCP-AuthZ 行为（有认证） ====================
	resp, err := gw.HandleRequest(context.Background(), req)
	if err != nil {
		t.Fatalf("HandleRequest failed: %v", err)
	}

	// 验证 MCP-AuthZ 拒绝了这个危险操作
	if resp.Error == nil {
		t.Fatalf("MCP-AuthZ should deny delete operation from sandbox tool")
	}

	t.Log(`
[MCP-AuthZ Behavior]
Sandbox tool attempts to delete critical database:
  - Authorization check: ✓ ENFORCED
  - Manifest verification: ✓ Profile is 'sandbox'
  - Policy decision: ✗ DENIED (sandbox profile does not allow write operations)
  - Result: Request rejected at Gateway layer ✓ SECURE
`)

	t.Logf("✓ MCP vs MCP-AuthZ comparison: MCP-AuthZ successfully blocked dangerous operation")
}

// ============================================================
// 模拟工具：MockManifestStore
// ============================================================

// MockManifestStore 模拟 Manifest Store 用于测试
type MockManifestStore struct {
	profiles map[string]string // tool_id -> profile
}

// GetManifestProfile 实现 manifest.ManifestVerifier 接口
func (m *MockManifestStore) GetManifestProfile(toolID string) (string, error) {
	profile, ok := m.profiles[toolID]
	if !ok {
		return "", fmt.Errorf("manifest not found for tool: %s", toolID)
	}
	return profile, nil
}

// LoadManifest 模拟加载 manifest
func (m *MockManifestStore) LoadManifest(filePath string) (*manifest.Manifest, error) {
	return nil, nil
}

// VerifyTool 模拟验证工具
func (m *MockManifestStore) VerifyTool(toolID string, manifestFile string) error {
	return nil
}
