package tests

import (
	"testing"

	"github.com/mcp-authz/gateway/policy"
)

// TestNewPolicyEngine 测试创建策略引擎
func TestNewPolicyEngine(t *testing.T) {
	engine := policy.NewPolicyEngine()
	if engine == nil {
		t.Fatal("Failed to create PolicyEngine")
	}
}

// TestEvaluate_TrustedProfile 测试 trusted profile（允许所有操作）
func TestEvaluate_TrustedProfile(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name     string
		action   string
		expected bool
	}{
		{"Read operation", "read", true},
		{"Write operation", "write", true},
		{"Delete operation", "delete", true},
		{"Execute operation", "execute", true},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := policy.AuthorizationRequest{
				ToolID:   "trusted-tool-001",
				Profile:  "trusted",
				Action:   tc.action,
				Resource: "/test/resource",
			}
			
			decision := engine.Evaluate(req)
			
			if decision.Allowed != tc.expected {
				t.Errorf("Expected Allowed=%v for action '%s', got %v", 
					tc.expected, tc.action, decision.Allowed)
			}
			
			if !decision.Allowed && decision.Reason == "" {
				t.Error("Denied decision must have a Reason")
			}
			
			if decision.RiskLevel == "" {
				t.Error("Decision must have a RiskLevel")
			}
		})
	}
}

// TestEvaluate_TrustedProfile_Alias 测试 A-profile 别名
func TestEvaluate_TrustedProfile_Alias(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	aliases := []string{"trusted", "A", "a", "low", "public"}
	
	for _, alias := range aliases {
		t.Run("Profile_"+alias, func(t *testing.T) {
			req := policy.AuthorizationRequest{
				ToolID:   "test-tool",
				Profile:  alias,
				Action:   "write",
				Resource: "/test",
			}
			
			decision := engine.Evaluate(req)
			
			if !decision.Allowed {
				t.Errorf("Profile alias '%s' should be treated as trusted", alias)
			}
		})
	}
}

// TestEvaluate_SandboxProfile 测试 sandbox profile（只读操作）
func TestEvaluate_SandboxProfile(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name           string
		action         string
		expectedAllow  bool
		expectedReason string
	}{
		{
			name:          "Read allowed",
			action:        "read",
			expectedAllow: true,
		},
		{
			name:          "List allowed",
			action:        "list",
			expectedAllow: true,
		},
		{
			name:          "Get allowed",
			action:        "get",
			expectedAllow: true,
		},
		{
			name:          "Query allowed",
			action:        "query",
			expectedAllow: true,
		},
		{
			name:           "Write denied",
			action:         "write",
			expectedAllow:  false,
			expectedReason: "Sandbox profile does not allow write action 'write'",
		},
		{
			name:           "Delete denied",
			action:         "delete",
			expectedAllow:  false,
			expectedReason: "Sandbox profile does not allow write action 'delete'",
		},
		{
			name:           "Execute denied",
			action:         "execute",
			expectedAllow:  false,
			expectedReason: "Sandbox profile does not allow write action 'execute'",
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := policy.AuthorizationRequest{
				ToolID:   "sandbox-tool-001",
				Profile:  "sandbox",
				Action:   tc.action,
				Resource: "/test/resource",
			}
			
			decision := engine.Evaluate(req)
			
			if decision.Allowed != tc.expectedAllow {
				t.Errorf("Expected Allowed=%v for action '%s', got %v", 
					tc.expectedAllow, tc.action, decision.Allowed)
			}
			
			if !decision.Allowed {
				if decision.Reason == "" {
					t.Error("Denied decision must have a Reason")
				}
				if tc.expectedReason != "" && decision.Reason != tc.expectedReason {
					t.Errorf("Expected reason '%s', got '%s'", tc.expectedReason, decision.Reason)
				}
			}
		})
	}
}

// TestEvaluate_SandboxProfile_Alias 测试 B-profile 别名
func TestEvaluate_SandboxProfile_Alias(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	aliases := []string{"sandbox", "B", "b", "medium", "private"}
	
	for _, alias := range aliases {
		t.Run("Profile_"+alias, func(t *testing.T) {
			// 测试只读操作
			reqRead := policy.AuthorizationRequest{
				ToolID:   "test-tool",
				Profile:  alias,
				Action:   "read",
				Resource: "/test",
			}
			
			decisionRead := engine.Evaluate(reqRead)
			if !decisionRead.Allowed {
				t.Errorf("Profile alias '%s' should allow read", alias)
			}
			
			// 测试写操作
			reqWrite := policy.AuthorizationRequest{
				ToolID:   "test-tool",
				Profile:  alias,
				Action:   "write",
				Resource: "/test",
			}
			
			decisionWrite := engine.Evaluate(reqWrite)
			if decisionWrite.Allowed {
				t.Errorf("Profile alias '%s' should deny write", alias)
			}
		})
	}
}

// TestEvaluate_UntrustedProfile 测试 untrusted profile（默认拒绝）
func TestEvaluate_UntrustedProfile(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name   string
		action string
	}{
		{"Read operation", "read"},
		{"Write operation", "write"},
		{"Delete operation", "delete"},
		{"Execute operation", "execute"},
		{"List operation", "list"},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := policy.AuthorizationRequest{
				ToolID:   "untrusted-tool-001",
				Profile:  "untrusted",
				Action:   tc.action,
				Resource: "/test/resource",
			}
			
			decision := engine.Evaluate(req)
			
			// Untrusted profile 应该拒绝所有操作
			if decision.Allowed {
				t.Errorf("Untrusted profile should deny action '%s'", tc.action)
			}
			
			// 必须提供拒绝原因
			if decision.Reason == "" {
				t.Error("Denied decision must have a Reason")
			}
			
			// 应该需要 HITL
			if !decision.RequireHITL {
				t.Error("Untrusted profile should require HITL")
			}
			
			// 风险级别应该是 high
			if decision.RiskLevel != "high" {
				t.Errorf("Expected risk level 'high', got '%s'", decision.RiskLevel)
			}
		})
	}
}

// TestEvaluate_UntrustedProfile_Alias 测试 C-profile 别名
func TestEvaluate_UntrustedProfile_Alias(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	aliases := []string{"untrusted", "C", "c", "high", "dangerous"}
	
	for _, alias := range aliases {
		t.Run("Profile_"+alias, func(t *testing.T) {
			req := policy.AuthorizationRequest{
				ToolID:   "test-tool",
				Profile:  alias,
				Action:   "read",
				Resource: "/test",
			}
			
			decision := engine.Evaluate(req)
			
			if decision.Allowed {
				t.Errorf("Profile alias '%s' should be treated as untrusted", alias)
			}
			
			if !decision.RequireHITL {
				t.Errorf("Profile alias '%s' should require HITL", alias)
			}
		})
	}
}

// TestEvaluate_UnknownProfile_StrictMode 测试未知 profile（严格模式）
func TestEvaluate_UnknownProfile_StrictMode(t *testing.T) {
	engine := policy.NewPolicyEngineWithOptions(true, false) // strictMode=true
	
	req := policy.AuthorizationRequest{
		ToolID:   "unknown-tool",
		Profile:  "unknown-profile",
		Action:   "read",
		Resource: "/test",
	}
	
	decision := engine.Evaluate(req)
	
	if decision.Allowed {
		t.Error("Unknown profile should be denied in strict mode")
	}
	
	if decision.Reason == "" {
		t.Error("Denied decision must have a Reason")
	}
	
	if decision.RiskLevel != "high" {
		t.Errorf("Unknown profile should have high risk level, got '%s'", decision.RiskLevel)
	}
}

// TestEvaluate_UnknownProfile_NonStrictMode 测试未知 profile（非严格模式）
func TestEvaluate_UnknownProfile_NonStrictMode(t *testing.T) {
	engine := policy.NewPolicyEngineWithOptions(false, false) // strictMode=false
	
	// 未知 profile 应该降级到 sandbox 策略
	req := policy.AuthorizationRequest{
		ToolID:   "unknown-tool",
		Profile:  "unknown-profile",
		Action:   "read",
		Resource: "/test",
	}
	
	decision := engine.Evaluate(req)
	
	if !decision.Allowed {
		t.Error("Unknown profile should be allowed for read in non-strict mode (sandbox policy)")
	}
	
	// 测试写操作应该被拒绝
	reqWrite := policy.AuthorizationRequest{
		ToolID:   "unknown-tool",
		Profile:  "unknown-profile",
		Action:   "write",
		Resource: "/test",
	}
	
	decisionWrite := engine.Evaluate(reqWrite)
	
	if decisionWrite.Allowed {
		t.Error("Unknown profile should deny write in non-strict mode (sandbox policy)")
	}
}

// TestCheckScope 测试 scope 检查
func TestCheckScope(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name            string
		requestedScopes []string
		grantedScopes   []string
		expected        bool
	}{
		{
			name:            "All scopes granted",
			requestedScopes: []string{"files:read", "config:read"},
			grantedScopes:   []string{"files:read", "config:read", "extra:scope"},
			expected:        true,
		},
		{
			name:            "Missing scope",
			requestedScopes: []string{"files:read", "files:write"},
			grantedScopes:   []string{"files:read"},
			expected:        false,
		},
		{
			name:            "No requested scopes",
			requestedScopes: []string{},
			grantedScopes:   []string{"files:read"},
			expected:        true,
		},
		{
			name:            "Exact match",
			requestedScopes: []string{"api:call"},
			grantedScopes:   []string{"api:call"},
			expected:        true,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := engine.CheckScope(tc.requestedScopes, tc.grantedScopes)
			
			if result != tc.expected {
				t.Errorf("Expected %v, got %v for requested=%v, granted=%v",
					tc.expected, result, tc.requestedScopes, tc.grantedScopes)
			}
		})
	}
}

// TestRequireHITL 测试 HITL 判断逻辑
func TestRequireHITL(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name     string
		profile  string
		action   string
		expected bool
	}{
		// A-profile: 不需要 HITL
		{"Trusted read", "trusted", "read", false},
		{"Trusted write", "trusted", "write", false},
		{"A-profile read", "A", "read", false},
		{"A-profile write", "A", "write", false},
		
		// B-profile: 高隐私操作需要 HITL
		{"Sandbox read", "sandbox", "read", false},
		{"Sandbox write", "sandbox", "write", false},
		{"Sandbox delete", "sandbox", "delete", true}, // 高隐私操作
		{"B-profile remove", "B", "remove", true},     // 高隐私操作
		
		// C-profile: 写操作强制 HITL
		{"Untrusted read", "untrusted", "read", false},
		{"Untrusted write", "untrusted", "write", true},
		{"Untrusted delete", "untrusted", "delete", true},
		{"Untrusted execute", "untrusted", "execute", true},
		{"C-profile create", "C", "create", true},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := engine.RequireHITL(tc.profile, tc.action)
			
			if result != tc.expected {
				t.Errorf("Expected RequireHITL=%v for profile='%s', action='%s', got %v",
					tc.expected, tc.profile, tc.action, result)
			}
		})
	}
}

// TestIsWriteAction 测试写操作判断
func TestIsWriteAction(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	writeActions := []string{"write", "create", "update", "delete", "execute", "modify", "remove", "insert", "put", "post"}
	
	for _, action := range writeActions {
		t.Run("Write_"+action, func(t *testing.T) {
			if !engine.IsWriteAction(action) {
				t.Errorf("'%s' should be recognized as write action", action)
			}
		})
	}
	
	readActions := []string{"read", "list", "get", "query", "search", "view"}
	
	for _, action := range readActions {
		t.Run("NotWrite_"+action, func(t *testing.T) {
			if engine.IsWriteAction(action) {
				t.Errorf("'%s' should not be recognized as write action", action)
			}
		})
	}
}

// TestIsReadAction 测试只读操作判断
func TestIsReadAction(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	readActions := []string{"read", "list", "get", "query", "search", "view", "fetch", "show"}
	
	for _, action := range readActions {
		t.Run("Read_"+action, func(t *testing.T) {
			if !engine.IsReadAction(action) {
				t.Errorf("'%s' should be recognized as read action", action)
			}
		})
	}
	
	writeActions := []string{"write", "create", "delete"}
	
	for _, action := range writeActions {
		t.Run("NotRead_"+action, func(t *testing.T) {
			if engine.IsReadAction(action) {
				t.Errorf("'%s' should not be recognized as read action", action)
			}
		})
	}
}

// TestGetRiskLevel 测试风险级别评估
func TestGetRiskLevel(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name     string
		profile  string
		action   string
		expected string
	}{
		{"Untrusted always high", "untrusted", "read", "high"},
		{"Sandbox write high", "sandbox", "write", "high"},
		{"Sandbox read low", "sandbox", "read", "low"},
		{"Trusted write medium", "trusted", "write", "medium"},
		{"Trusted read low", "trusted", "read", "low"},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := engine.GetRiskLevel(tc.profile, tc.action)
			
			if result != tc.expected {
				t.Errorf("Expected risk level '%s', got '%s' for profile='%s', action='%s'",
					tc.expected, result, tc.profile, tc.action)
			}
		})
	}
}

// TestValidateRequest 测试请求验证
func TestValidateRequest(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	testCases := []struct {
		name      string
		req       policy.AuthorizationRequest
		shouldErr bool
	}{
		{
			name: "Valid request",
			req: policy.AuthorizationRequest{
				ToolID:   "tool-001",
				Profile:  "trusted",
				Action:   "read",
				Resource: "/test",
			},
			shouldErr: false,
		},
		{
			name: "Missing ToolID",
			req: policy.AuthorizationRequest{
				Profile:  "trusted",
				Action:   "read",
				Resource: "/test",
			},
			shouldErr: true,
		},
		{
			name: "Missing Profile",
			req: policy.AuthorizationRequest{
				ToolID:   "tool-001",
				Action:   "read",
				Resource: "/test",
			},
			shouldErr: true,
		},
		{
			name: "Missing Action",
			req: policy.AuthorizationRequest{
				ToolID:   "tool-001",
				Profile:  "trusted",
				Resource: "/test",
			},
			shouldErr: true,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := engine.ValidateRequest(tc.req)
			
			if tc.shouldErr && err == nil {
				t.Error("Expected validation error")
			}
			
			if !tc.shouldErr && err != nil {
				t.Errorf("Unexpected validation error: %v", err)
			}
		})
	}
}

// TestMCP_vs_MCPAuthZ_Comparison 对比测试：原始 MCP vs MCP-AuthZ
//
// 这个测试展示了 MCP-AuthZ 相比原始 MCP 的安全改进
func TestMCP_vs_MCPAuthZ_Comparison(t *testing.T) {
	engine := policy.NewPolicyEngine()
	
	t.Run("Original_MCP_Behavior", func(t *testing.T) {
		// 原始 MCP：所有工具默认被信任，无授权控制
		// 等价行为：trusted profile
		
		req := policy.AuthorizationRequest{
			ToolID:   "any-tool",
			Profile:  "trusted", // 原始 MCP 的等价模式
			Action:   "delete",  // 即使是危险操作
			Resource: "/critical/data",
		}
		
		decision := engine.Evaluate(req)
		
		// 原始 MCP：无条件允许
		if !decision.Allowed {
			t.Error("Original MCP would allow all operations")
		}
		
		t.Logf("Original MCP: Allowed=%v (no restrictions)", decision.Allowed)
	})
	
	t.Run("MCPAuthZ_Improvement_Sandbox", func(t *testing.T) {
		// MCP-AuthZ 改进：细粒度授权控制
		
		req := policy.AuthorizationRequest{
			ToolID:   "semi-trusted-tool",
			Profile:  "sandbox", // MCP-AuthZ 的沙箱策略
			Action:   "delete",  // 危险操作
			Resource: "/critical/data",
		}
		
		decision := engine.Evaluate(req)
		
		// MCP-AuthZ：拒绝危险操作
		if decision.Allowed {
			t.Error("MCP-AuthZ should deny dangerous operations for sandbox profile")
		}
		
		if decision.Reason == "" {
			t.Error("MCP-AuthZ must provide reason for denial")
		}
		
		t.Logf("MCP-AuthZ: Allowed=%v, Reason='%s'", decision.Allowed, decision.Reason)
	})
	
	t.Run("MCPAuthZ_Improvement_HITL", func(t *testing.T) {
		// MCP-AuthZ 改进：高风险操作需要人工确认
		
		req := policy.AuthorizationRequest{
			ToolID:   "dangerous-tool",
			Profile:  "untrusted", // MCP-AuthZ 的非信任策略
			Action:   "execute",
			Resource: "/system/command",
		}
		
		decision := engine.Evaluate(req)
		
		// MCP-AuthZ：需要 HITL
		if !decision.RequireHITL {
			t.Error("MCP-AuthZ should require HITL for high-risk operations")
		}
		
		if decision.RiskLevel != "high" {
			t.Errorf("Expected high risk level, got '%s'", decision.RiskLevel)
		}
		
		t.Logf("MCP-AuthZ: RequireHITL=%v, RiskLevel='%s'", decision.RequireHITL, decision.RiskLevel)
	})
}
