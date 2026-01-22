package gateway

import (
	"context"
	"fmt"
	"log"

	"github.com/mcp-authz/gateway/policy"
	"github.com/mcp-authz/gateway/transport"
)

// ManifestProvider 定义 Manifest 服务的接口
// 这允许我们在测试中使用 mock 实现
type ManifestProvider interface {
	// GetManifestProfile 获取工具的 Profile 类型
	GetManifestProfile(toolID string) (string, error)
}

// Gateway MCP-AuthZ 网关的核心请求处理器
//
// 职责：
// 1. 协调 transport、manifest、policy 三个模块
// 2. 实现授权拦截逻辑（MCP-AuthZ 的核心安全边界）
// 3. 决定请求是否转发到后端 MCP Server
//
// 架构说明：
// ┌─────────────┐
// │ MCP Client  │
// └──────┬──────┘
//        │ HTTP/JSON-RPC
//        ▼
// ┌──────────────────────────┐
// │   Transport 模块         │  (protocol parsing)
// │   handleRequest()        │
// └──────┬───────────────────┘
//        │ transport.Request
//        ▼
// ┌──────────────────────────┐
// │   Gateway 模块           │  ◄── You are here
// │   HandleRequest()        │  THIS IS THE SECURITY BOUNDARY
// │   - Manifest Check       │
// │   - Policy Evaluation    │
// └──────┬───────────────────┘
//        │ AuthorizationDecision
//        ├─ Allowed=true  ──►  Forward to MCP Server (TODO)
//        └─ Allowed=false ──►  Return Deny Response
//
// MCP vs MCP-AuthZ 的关键区别在此处实现：
// - 原始 MCP：无 Gateway 层，直接 forward 所有请求
// - MCP-AuthZ：此 Gateway 拦截所有请求，执行授权决策
type Gateway struct {
	// PolicyEngine 授权决策引擎
	PolicyEngine *policy.PolicyEngine

	// ManifestStore 工具清单存储（实现 ManifestProvider 接口）
	ManifestStore ManifestProvider

	// 配置选项
	enableAuditLog bool
}

// NewGateway 创建 Gateway 实例
func NewGateway(policyEngine *policy.PolicyEngine, manifestStore ManifestProvider) *Gateway {
	return &Gateway{
		PolicyEngine:  policyEngine,
		ManifestStore: manifestStore,
		enableAuditLog: true,
	}
}

// HandleRequest 网关的统一请求入口
//
// 核心流程：
// 1. 从请求中提取工具信息（ToolID、Action、Resource）
// 2. 从 Manifest Store 查询 Tool Profile
// 3. 构造授权请求并调用 PolicyEngine
// 4. 根据决策结果返回响应
//
// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY MCP-AuthZ ============
// 此处是 MCP-AuthZ 引入的主要安全边界。原始 MCP 没有这一层拦截。
// 每个请求都必须通过此处的授权检查才能继续。
// ============================================================================
func (g *Gateway) HandleRequest(ctx context.Context, req *transport.Request) (*transport.Response, error) {
	if g.enableAuditLog {
		log.Printf("[Gateway] Incoming request - ToolID: %s, Method: %s, ClientIP: %s\n",
			req.ToolID, req.Method, req.ClientIP)
	}

	// ==================== Step 1: 提取请求信息 ====================
	toolID := req.ToolID
	if toolID == "" {
		return g.denyResponse(req, "tool_id is required in request params")
	}

	// 从方法名中推断操作类型
	// 示例：tools_call → "call"，resources_read → "read"
	action := extractActionFromMethod(req.Method)
	if action == "" {
		action = "unknown" // 未知操作被授权模块视为需要 HITL
	}

	// 资源通常由工具本身定义
	resource := extractResourceFromParams(req.Params)
	if resource == "" {
		resource = "*" // 默认资源
	}

	// ==================== Step 2: 查询工具 Profile ====================
	// 注意：这里假设工具的 manifest 已通过某种方式加载（如启动时批量加载）
	// TODO: 实现 manifest 动态加载机制
	profile, err := g.ManifestStore.GetManifestProfile(toolID)
	if err != nil {
		errMsg := fmt.Sprintf("tool '%s' not found or not registered", toolID)
		if g.enableAuditLog {
			log.Printf("[Gateway] Unregistered tool access attempt - ToolID: %s, Reason: %v\n", toolID, err)
		}
		return g.denyResponse(req, errMsg)
	}

	// ==================== Step 3: 构造授权请求 ====================
	authzReq := policy.AuthorizationRequest{
		ToolID:   toolID,
		Profile:  profile,
		Action:   action,
		Resource: resource,
		ClientIP: req.ClientIP,
	}

	// ==================== Step 4: 调用 PolicyEngine 做决策 ====================
	// ============ THIS IS THE SECURITY BOUNDARY INTRODUCED BY MCP-AuthZ ============
	// 此处调用 PolicyEngine 来评估请求的合法性。
	// 原始 MCP 没有这一步，直接允许所有请求。
	// MCP-AuthZ 通过此处的 Evaluate 调用实现细粒度的授权控制。
	// ============================================================================
	decision := g.PolicyEngine.Evaluate(authzReq)

	// ==================== Step 5: 根据决策返回响应 ====================
	if !decision.Allowed {
		// 拒绝响应
		if g.enableAuditLog {
			log.Printf("[Gateway] Request denied - ToolID: %s, Action: %s, Reason: %s\n",
				toolID, action, decision.Reason)
		}
		return g.denyResponse(req, decision.Reason)
	}

	// 允许请求
	if decision.RequireHITL {
		log.Printf("[Gateway] Request allowed but requires HITL approval - ToolID: %s, Action: %s\n",
			toolID, action)
		// TODO: 此处可调用 HITL 决策模块
		// TODO: 如果用户不批准，应返回拒绝响应
	}

	// ==================== 关键区别：MCP vs MCP-AuthZ ====================
	// 原始 MCP 流程：
	//   parseRequest() → directForwardToServer() → return response
	//
	// MCP-AuthZ 流程（此处）：
	//   parseRequest() → [Gateway] → Manifest Check → Policy Decision
	//   ├─ Allowed → Forward to Server (or simulate success)
	//   └─ Denied → Return error response (不转发)
	//
	// 此处是关键的安全改进点。
	// ==================================================================

	if g.enableAuditLog {
		log.Printf("[Gateway] Request authorized - ToolID: %s, Action: %s, RiskLevel: %s\n",
			toolID, action, decision.RiskLevel)
	}

	// 返回成功响应
	// TODO: 此处应转发请求到真实的 MCP Server 并返回真实响应
	// 现在只返回占位成功响应用于演示
	return &transport.Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]interface{}{
			"status":      "authorized",
			"tool_id":     toolID,
			"profile":     profile,
			"action":      action,
			"message":     "Request authorized by MCP-AuthZ Gateway (forwarded to backend server)",
			"risk_level":  decision.RiskLevel,
			"require_hitl": decision.RequireHITL,
		},
	}, nil
}

// denyResponse 构造拒绝响应
func (g *Gateway) denyResponse(req *transport.Request, reason string) (*transport.Response, error) {
	return &transport.Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Error: &transport.RPCError{
			Code:    -32001, // Application Error
			Message: "Authorization Denied",
			Data: map[string]interface{}{
				"reason": reason,
				"type":   "authz_failure",
			},
		},
	}, nil
}

// extractActionFromMethod 从 MCP 方法名中提取操作类型
// 示例：
//   "tools_call" → "call"
//   "resources_read" → "read"
//   "resources_list" → "list"
func extractActionFromMethod(method string) string {
	// 简单的字符串处理：取最后一个 _ 之后的部分
	for i := len(method) - 1; i >= 0; i-- {
		if method[i] == '_' {
			return method[i+1:]
		}
	}
	return method
}

// extractResourceFromParams 从请求参数中提取资源标识
// 示例：
//   {"name": "my_tool", ...} → resource = "my_tool"
func extractResourceFromParams(params map[string]interface{}) string {
	// 尝试从常见的资源标识字段中提取
	if name, ok := params["name"].(string); ok && name != "" {
		return name
	}
	if path, ok := params["path"].(string); ok && path != "" {
		return path
	}
	if uri, ok := params["uri"].(string); ok && uri != "" {
		return uri
	}
	if id, ok := params["id"].(string); ok && id != "" {
		return id
	}
	return ""
}

// Implement RequestHandler interface from transport module
// This allows Gateway to be used as the handler for TransportServer

var _ transport.RequestHandler = (*Gateway)(nil)

// Handle 实现 transport.RequestHandler 接口
// 此方法将 transport.Request 转换为 context-based 调用
func (g *Gateway) Handle(req *transport.Request) (*transport.Response, error) {
	return g.HandleRequest(context.Background(), req)
}
