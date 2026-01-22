package policy

import (
	"fmt"
	"log"
	"strings"
)

// PolicyEngine 授权决策引擎（PDP - Policy Decision Point）
// 职责：根据 Tool Profile + Action + Resource 做 ALLOW/DENY 决策
//
// 对比说明：
// - 原始 MCP：所有工具默认被信任，无细粒度授权控制
// - 改进 MCP-AuthZ：基于 Profile 的分级授权策略
type PolicyEngine struct {
	enableStrictMode bool // 严格模式：拒绝未知 profile
	auditLog         bool // 是否记录决策日志
}

// AuthorizationRequest 授权请求
type AuthorizationRequest struct {
	ToolID   string // 工具唯一标识
	Profile  string // 工具 Profile（trusted/sandbox/untrusted 或 A/B/C）
	Action   string // 请求的操作（read/write/execute/list/delete等）
	Resource string // 目标资源（文件路径/API端点等）
	
	// 可选上下文信息
	UserID   string   // 用户标识
	ClientIP string   // 客户端IP
	Scopes   []string // OAuth scopes
}

// AuthorizationDecision 授权决策结果
type AuthorizationDecision struct {
	Allowed bool   // 是否允许
	Reason  string // 决策原因（拒绝时必须提供）
	
	// 额外信息
	RequireHITL bool   // 是否需要人工确认（Human-In-The-Loop）
	RiskLevel   string // 风险级别（low/medium/high）
}

// NewPolicyEngine 创建策略引擎实例
func NewPolicyEngine() *PolicyEngine {
	return &PolicyEngine{
		enableStrictMode: true,
		auditLog:         true,
	}
}

// NewPolicyEngineWithOptions 创建带配置的策略引擎
func NewPolicyEngineWithOptions(strictMode, auditLog bool) *PolicyEngine {
	return &PolicyEngine{
		enableStrictMode: strictMode,
		auditLog:         auditLog,
	}
}

// Evaluate 评估授权请求
//
// 这是 MCP-AuthZ Gateway 的核心安全决策点
// 原始 MCP 等价行为：return AuthorizationDecision{Allowed: true} // 无条件允许
func (p *PolicyEngine) Evaluate(req AuthorizationRequest) AuthorizationDecision {
	if p.auditLog {
		log.Printf("[Policy] Evaluating request - ToolID: %s, Profile: %s, Action: %s, Resource: %s\n",
			req.ToolID, req.Profile, req.Action, req.Resource)
	}
	
	// 标准化 Profile（支持 trusted/A、sandbox/B、untrusted/C 等别名）
	normalizedProfile := normalizeProfile(req.Profile)
	
	// 根据 Profile 执行分级授权策略
	switch normalizedProfile {
	case "trusted", "A":
		return p.evaluateTrustedProfile(req)
		
	case "sandbox", "B":
		return p.evaluateSandboxProfile(req)
		
	case "untrusted", "C":
		return p.evaluateUntrustedProfile(req)
		
	default:
		// 未知 Profile 的处理
		if p.enableStrictMode {
			return AuthorizationDecision{
				Allowed:   false,
				Reason:    fmt.Sprintf("Unknown profile '%s' rejected in strict mode", req.Profile),
				RiskLevel: "high",
			}
		}
		// 非严格模式：降级到 sandbox 策略
		log.Printf("[Policy] WARNING: Unknown profile '%s', applying sandbox policy\n", req.Profile)
		return p.evaluateSandboxProfile(req)
	}
}

// evaluateTrustedProfile 评估 trusted/A-profile 工具
//
// Profile A（低风险）：
// - 只读操作、公共资源
// - 允许 Host 级 API Key
// - 不强制 HITL
//
// 策略：允许所有操作（高度信任）
// 原始 MCP 行为：等价于原始 MCP 的"无限制信任"模式
func (p *PolicyEngine) evaluateTrustedProfile(req AuthorizationRequest) AuthorizationDecision {
	log.Printf("[Policy] Trusted profile '%s' - allowing all actions\n", req.ToolID)
	
	// MCP-AuthZ 改进点：即使是 trusted 工具，也记录审计日志
	// 原始 MCP：无审计记录
	
	return AuthorizationDecision{
		Allowed:     true,
		Reason:      "Trusted profile allows all operations",
		RequireHITL: false,
		RiskLevel:   "low",
	}
}

// evaluateSandboxProfile 评估 sandbox/B-profile 工具
//
// Profile B（中风险）：
// - 私有只读、高隐私
// - 必须使用用户级 OAuth token
// - 建议 PoP/mTLS 绑定
//
// 策略：仅允许只读操作（read/list/get等）
// MCP-AuthZ 改进点：细粒度的操作权限控制
func (p *PolicyEngine) evaluateSandboxProfile(req AuthorizationRequest) AuthorizationDecision {
	action := strings.ToLower(req.Action)
	
	// 定义允许的只读操作
	readOnlyActions := map[string]bool{
		"read":   true,
		"list":   true,
		"get":    true,
		"query":  true,
		"search": true,
		"view":   true,
		"fetch":  true,
	}
	
	if readOnlyActions[action] {
		log.Printf("[Policy] Sandbox profile '%s' - allowing read action '%s'\n", req.ToolID, req.Action)
		return AuthorizationDecision{
			Allowed:     true,
			Reason:      fmt.Sprintf("Sandbox profile allows read-only action '%s'", req.Action),
			RequireHITL: false,
			RiskLevel:   "low",
		}
	}
	
	// 拒绝写操作
	// MCP-AuthZ 改进点：原始 MCP 无此限制，可能导致权限滥用
	log.Printf("[Policy] Sandbox profile '%s' - denying write action '%s'\n", req.ToolID, req.Action)
	return AuthorizationDecision{
		Allowed:     false,
		Reason:      fmt.Sprintf("Sandbox profile does not allow write action '%s'", req.Action),
		RequireHITL: false,
		RiskLevel:   "medium",
	}
}

// evaluateUntrustedProfile 评估 untrusted/C-profile 工具
//
// Profile C（高风险）：
// - 写操作或执行操作
// - 必须使用 PoP/mTLS token
// - 每次调用带请求签名
// - 强制 HITL
//
// 策略：默认拒绝，所有操作需要用户明确授权
// MCP-AuthZ 改进点：最小权限原则，防止未授权的危险操作
func (p *PolicyEngine) evaluateUntrustedProfile(req AuthorizationRequest) AuthorizationDecision {
	log.Printf("[Policy] Untrusted profile '%s' - denying by default\n", req.ToolID)
	
	// 原始 MCP 风险：untrusted 工具也可能被无限制调用
	// MCP-AuthZ 改进：默认拒绝 + 强制 HITL
	
	return AuthorizationDecision{
		Allowed:     false,
		Reason:      "Untrusted profile requires explicit user authorization (HITL)",
		RequireHITL: true, // 需要人工确认
		RiskLevel:   "high",
	}
}

// CheckScope 检查 OAuth scope 覆盖范围
//
// MCP-AuthZ 改进点：验证请求的操作是否在已授权的 scope 内
// 原始 MCP：无 scope 验证机制
func (p *PolicyEngine) CheckScope(requestedScopes []string, grantedScopes []string) bool {
	if len(requestedScopes) == 0 {
		return true // 无 scope 要求，直接通过
	}
	
	// 构建已授权 scope 的快速查找表
	grantedSet := make(map[string]bool)
	for _, scope := range grantedScopes {
		grantedSet[scope] = true
	}
	
	// 检查所有请求的 scope 是否都已授权
	for _, reqScope := range requestedScopes {
		if !grantedSet[reqScope] {
			log.Printf("[Policy] Scope check failed: '%s' not in granted scopes\n", reqScope)
			return false
		}
	}
	
	return true
}

// RequireHITL 判断是否需要人工确认
//
// MCP-AuthZ 改进点：基于 Profile 和操作类型的动态 HITL 策略
// - A-profile: 不需要 HITL
// - B-profile: 高隐私操作可选 HITL
// - C-profile: 所有写操作强制 HITL
func (p *PolicyEngine) RequireHITL(profile string, action string) bool {
	normalizedProfile := normalizeProfile(profile)
	actionLower := strings.ToLower(action)
	
	switch normalizedProfile {
	case "trusted", "A":
		return false // A-profile 不需要 HITL
		
	case "sandbox", "B":
		// B-profile: 高隐私操作需要 HITL
		highPrivacyActions := map[string]bool{
			"delete": true,
			"remove": true,
		}
		return highPrivacyActions[actionLower]
		
	case "untrusted", "C":
		// C-profile: 所有写操作强制 HITL
		writeActions := map[string]bool{
			"write":   true,
			"create":  true,
			"update":  true,
			"delete":  true,
			"execute": true,
			"modify":  true,
			"remove":  true,
		}
		return writeActions[actionLower]
		
	default:
		return true // 未知 profile，保守起见需要 HITL
	}
}

// IsWriteAction 判断是否为写操作
func (p *PolicyEngine) IsWriteAction(action string) bool {
	actionLower := strings.ToLower(action)
	writeActions := map[string]bool{
		"write":   true,
		"create":  true,
		"update":  true,
		"delete":  true,
		"execute": true,
		"modify":  true,
		"remove":  true,
		"insert":  true,
		"put":     true,
		"post":    true,
	}
	return writeActions[actionLower]
}

// IsReadAction 判断是否为只读操作
func (p *PolicyEngine) IsReadAction(action string) bool {
	actionLower := strings.ToLower(action)
	readActions := map[string]bool{
		"read":   true,
		"list":   true,
		"get":    true,
		"query":  true,
		"search": true,
		"view":   true,
		"fetch":  true,
		"show":   true,
	}
	return readActions[actionLower]
}

// normalizeProfile 标准化 Profile 名称
// 支持 trusted/A、sandbox/B、untrusted/C 等别名
func normalizeProfile(profile string) string {
	switch strings.ToLower(profile) {
	case "trusted", "a", "low", "public":
		return "trusted"
	case "sandbox", "b", "medium", "private":
		return "sandbox"
	case "untrusted", "c", "high", "dangerous":
		return "untrusted"
	default:
		return strings.ToLower(profile)
	}
}

// GetRiskLevel 获取操作的风险级别
func (p *PolicyEngine) GetRiskLevel(profile string, action string) string {
	normalizedProfile := normalizeProfile(profile)
	isWrite := p.IsWriteAction(action)
	
	if normalizedProfile == "untrusted" {
		return "high"
	}
	
	if normalizedProfile == "sandbox" && isWrite {
		return "high"
	}
	
	if normalizedProfile == "sandbox" && !isWrite {
		return "low"
	}
	
	if normalizedProfile == "trusted" && isWrite {
		return "medium"
	}
	
	return "low"
}

// ValidateRequest 验证请求的基本字段
func (p *PolicyEngine) ValidateRequest(req AuthorizationRequest) error {
	if req.ToolID == "" {
		return fmt.Errorf("tool_id is required")
	}
	if req.Profile == "" {
		return fmt.Errorf("profile is required")
	}
	if req.Action == "" {
		return fmt.Errorf("action is required")
	}
	return nil
}
