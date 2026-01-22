# Policy 模块

## 模块职责

Policy 模块是 MCP-AuthZ Gateway 的授权决策中心（PDP - Policy Decision Point）。负责根据工具的 Profile、请求的操作和资源，进行分级授权决策。

### 核心功能：

1. **分级授权策略**：基于 Profile（trusted/sandbox/untrusted）的差异化权限控制
2. **细粒度操作控制**：区分只读、写操作和执行操作
3. **Scope 验证**：检查 OAuth scope 覆盖范围
4. **HITL 决策**：判断操作是否需要人工确认
5. **风险评估**：评估操作的风险级别

## MCP vs MCP-AuthZ 的对比

### 原始 MCP 的问题
- ❌ 所有工具默认被信任，无细粒度授权控制
- ❌ 无法防止工具权限滥用
- ❌ 无法区分不同信任级别的工具

### MCP-AuthZ 的改进
- ✅ 基于 Profile 的分级授权策略
- ✅ 细粒度的操作权限控制
- ✅ 可扩展的决策框架
- ✅ 风险评估和 HITL 支持

## 模块边界（重要）

### Policy 模块负责：
- ✅ 授权决策逻辑（ALLOW/DENY）
- ✅ Profile 类型处理（trusted/sandbox/untrusted）
- ✅ 操作类型判断（read/write/execute）
- ✅ Scope 验证
- ✅ HITL 判断
- ✅ 风险评估

### Policy 模块不负责：
- ❌ OAuth token 管理（authz 模块）
- ❌ Manifest 签名验证（manifest 模块）
- ❌ 请求转发和签名（proxy 模块）
- ❌ 审计日志（audit 模块）

## 核心结构

### PolicyEngine

```go
type PolicyEngine struct {
    enableStrictMode bool // 严格模式：拒绝未知 profile
    auditLog         bool // 是否记录决策日志
}
```

### AuthorizationRequest

```go
type AuthorizationRequest struct {
    ToolID   string   // 工具唯一标识
    Profile  string   // 工具 Profile（trusted/sandbox/untrusted 或 A/B/C）
    Action   string   // 请求的操作（read/write/execute/list/delete等）
    Resource string   // 目标资源（文件路径/API端点等）
    
    // 可选上下文信息
    UserID   string   // 用户标识
    ClientIP string   // 客户端IP
    Scopes   []string // OAuth scopes
}
```

### AuthorizationDecision

```go
type AuthorizationDecision struct {
    Allowed     bool   // 是否允许
    Reason      string // 决策原因（拒绝时必须提供）
    RequireHITL bool   // 是否需要人工确认
    RiskLevel   string // 风险级别（low/medium/high）
}
```

## 授权策略

### Profile: trusted（A-profile）

**特性**：
- 只读操作、公共资源
- 允许 Host 级 API Key
- 不强制 HITL

**决策规则**：
- ✅ 允许所有操作（read、write、delete、execute）
- ✅ 不需要 HITL
- ✅ 风险级别：低

**原始 MCP 对标**：等价于原始 MCP 的"无限制信任"模式

```go
// 示例
req := AuthorizationRequest{
    ToolID:   "trusted-tool",
    Profile:  "trusted",
    Action:   "write",
    Resource: "/data",
}
decision := engine.Evaluate(req)
// decision.Allowed == true  ✓
```

### Profile: sandbox（B-profile）

**特性**：
- 私有只读、高隐私
- 必须使用用户级 OAuth token
- 建议 PoP/mTLS 绑定

**决策规则**：
- ✅ 允许只读操作（read、list、get、query、search）
- ❌ 拒绝写操作（write、delete、execute）
- ⚠️ 高隐私操作（delete、remove）需要 HITL
- ✅ 风险级别：低（读）/ 高（写）

**MCP-AuthZ 改进点**：原始 MCP 无此限制，可能导致权限滥用

```go
// 允许读操作
req := AuthorizationRequest{
    ToolID:   "sandbox-tool",
    Profile:  "sandbox",
    Action:   "read",
    Resource: "/private/data",
}
decision := engine.Evaluate(req)
// decision.Allowed == true  ✓

// 拒绝写操作
req = AuthorizationRequest{
    ToolID:   "sandbox-tool",
    Profile:  "sandbox",
    Action:   "write",
    Resource: "/private/data",
}
decision = engine.Evaluate(req)
// decision.Allowed == false  ✓
// decision.Reason == "Sandbox profile does not allow write action 'write'"
```

### Profile: untrusted（C-profile）

**特性**：
- 写操作或执行操作
- 必须使用 PoP/mTLS token
- 每次调用带请求签名
- 强制 HITL

**决策规则**：
- ❌ 默认拒绝所有操作
- ⚠️ 所有操作都需要 HITL
- ✅ 风险级别：高

**MCP-AuthZ 改进点**：最小权限原则，防止未授权的危险操作

```go
// 拒绝所有操作
req := AuthorizationRequest{
    ToolID:   "untrusted-tool",
    Profile:  "untrusted",
    Action:   "read", // 即使是只读操作
    Resource: "/data",
}
decision := engine.Evaluate(req)
// decision.Allowed == false  ✓
// decision.RequireHITL == true  ✓
// decision.RiskLevel == "high"  ✓
```

## Profile 别名

支持多种 Profile 名称别名，便于不同场景使用：

```
trusted  ←→ A, a, low, public
sandbox  ←→ B, b, medium, private
untrusted ←→ C, c, high, dangerous
```

## 公共 API

### 创建引擎

```go
// 默认配置
engine := policy.NewPolicyEngine()

// 自定义配置
engine := policy.NewPolicyEngineWithOptions(
    strictMode: true,  // 严格模式：拒绝未知 profile
    auditLog:   true,  // 记录决策日志
)
```

### 评估请求

```go
decision := engine.Evaluate(req)

if !decision.Allowed {
    log.Printf("Denied: %s", decision.Reason)
    if decision.RequireHITL {
        // 需要人工确认
        approveFromUser()
    }
}
```

### Scope 验证

```go
// 检查请求的 scope 是否在已授权的 scope 内
allowed := engine.CheckScope(
    []string{"files:read", "files:write"},
    []string{"files:read"},
)
// allowed == false （files:write 未被授权）
```

### HITL 判断

```go
requireHITL := engine.RequireHITL(profile, action)

if requireHITL {
    // 需要人工审批
    needsApproval()
}
```

### 操作类型判断

```go
isWrite := engine.IsWriteAction("delete")  // true
isRead := engine.IsReadAction("list")      // true
```

### 风险评估

```go
riskLevel := engine.GetRiskLevel(profile, action)
// "low" | "medium" | "high"

if riskLevel == "high" {
    logHighRiskOperation()
}
```

### 请求验证

```go
err := engine.ValidateRequest(req)
if err != nil {
    // 处理验证错误
}
```

## 操作类型

### 只读操作

```
read, list, get, query, search, view, fetch, show
```

### 写操作

```
write, create, update, delete, modify, remove, insert, put, post, execute
```

## 使用示例

### 基础授权决策

```go
package main

import (
    "log"
    "github.com/mcp-authz/gateway/policy"
)

func main() {
    engine := policy.NewPolicyEngine()
    
    // 请求访问
    req := policy.AuthorizationRequest{
        ToolID:   "file-reader-001",
        Profile:  "sandbox",
        Action:   "write",
        Resource: "/etc/config",
    }
    
    // 做决策
    decision := engine.Evaluate(req)
    
    if decision.Allowed {
        log.Printf("✓ Allowed: %s", decision.Reason)
    } else {
        log.Printf("✗ Denied: %s", decision.Reason)
        if decision.RequireHITL {
            log.Printf("⚠️  Requires human approval")
        }
    }
}
```

### 多条件判断

```go
engine := policy.NewPolicyEngine()

// 先验证请求格式
if err := engine.ValidateRequest(req); err != nil {
    return err
}

// 再验证 scope
if !engine.CheckScope(req.Scopes, grantedScopes) {
    return fmt.Errorf("scope not granted")
}

// 最后做授权决策
decision := engine.Evaluate(req)

// 检查是否需要 HITL
if decision.RequireHITL {
    // 要求用户确认
    approved, err := requestUserApproval()
    if !approved {
        return fmt.Errorf("user rejected operation")
    }
}

return nil
```

## 测试

运行所有 policy 测试：

```bash
go test ./tests -v -run "Policy|Scope|HITL|WriteAction|ReadAction|RiskLevel|ValidateRequest|MCP_vs"
```

### 测试覆盖

- ✅ trusted profile - 允许所有操作
- ✅ sandbox profile - 只允许只读操作
- ✅ untrusted profile - 默认拒绝所有操作
- ✅ Profile 别名支持（A/B/C）
- ✅ Scope 验证
- ✅ HITL 判断
- ✅ 操作类型识别
- ✅ 风险级别评估
- ✅ 请求验证
- ✅ 原始 MCP vs MCP-AuthZ 对比

**测试结果**：50+ 个测试用例全部通过

## 与其他模块的集成

### Transport 模块
- Transport 接收请求后，提取 tool_id 和 action
- 调用 Policy.Evaluate() 获取决策

### Manifest 模块
- Policy 需要获取工具的 Profile
- 从 Manifest 中读取工具的 capabilities

### Authz 模块
- Authz 调用 Policy 获取授权决策
- Policy 返回 RequireHITL 标志给 Authz

### Proxy 模块
- Proxy 根据 Policy 的决策转发或拒绝请求
- 如果需要 HITL，Proxy 会等待用户确认

### Audit 模块
- Audit 记录所有授权决策
- 包括 Allowed/Denied 和 Reason

## 后续开发

1. **支持自定义策略规则**：允许用户定义自己的策略
2. **动态策略更新**：从数据库或配置服务加载策略
3. **条件表达式支持**：支持更复杂的授权条件
4. **策略版本管理**：支持策略的版本化和灰度发布
5. **性能优化**：缓存决策结果
6. **可观测性**：集成 metrics 和 tracing

## 安全注意事项

⚠️ **当前实现是硬编码的默认策略**，用于验证架构设计。生产环境应该：

1. 实现策略配置文件（YAML/JSON）
2. 添加策略版本化和审计
3. 支持动态策略加载和热更新
4. 实现策略冲突检查和优化
5. 添加策略测试框架
6. 实现策略的细粒度版本控制

## 理论基础

Policy 模块的设计基于以下安全原则：

1. **最小权限原则**（Principle of Least Privilege）
   - 工具只获得完成任务所需的最小权限
   - 不同 Profile 对应不同权限级别

2. **纵深防御**（Defense in Depth）
   - 多层授权检查（manifest → policy → proxy）
   - HITL 作为最后的人工防线

3. **最小信任**（Zero Trust）
   - 即使是 trusted 工具也进行审计记录
   - 所有操作都需要验证

4. **风险自适应**（Risk-Adaptive）
   - 根据操作风险级别调整授权策略
   - 高风险操作需要额外确认
