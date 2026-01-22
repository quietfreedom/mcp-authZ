# MCP-AuthZ Proxy Module Implementation

## 概述

代理模块是 MCP-AuthZ Gateway 的核心执行点，用于在协议层强制授权语义。代理**不做授权判断**，而是接收已授权的调用上下文，然后注入安全凭证和签名，将请求安全地转发给 MCP Server。

### 关键原则

**代理不是普通的反向代理**。它是一个**授权感知的执行代理**，具有以下特性：

1. **被动执行**：接收 policy 模块的授权决策，不进行二次判断
2. **被迫增强**：为转发的请求注入必要的安全凭证
3. **协议级强制**：在 HTTP/MCP 协议层强制授权边界

## 架构

### 模块文件结构

```
proxy/
├── context.go           # AuthorizedCallContext 和 RequestContext 定义
├── errors.go            # 代理操作的错误定义
├── signature.go         # RequestSigner - 请求级签名
├── dpop.go              # DPoPProofGenerator - OAuth 2.1 DPoP 证明
└── client.go            # MCPServerClient - MCP Server 通信
```

## 核心概念

### 1. 授权调用上下文 (AuthorizedCallContext)

代表 policy 模块已授权的 MCP 调用。

```go
type AuthorizedCallContext struct {
    ToolID              string           // MCP Server 中工具的 ID
    ServerEndpoint      string           // MCP Server 的 HTTP 地址
    AccessToken         *AccessToken     // OAuth 2.1 access token
    GrantedScopes       []string         // 授予的权限范围
    DPoPKeyMaterial     ed25519.PrivateKey // DPoP 密钥对
    RequestID           int64            // 请求 ID (JSON-RPC)
    OriginalRequest     map[string]interface{} // 原始 MCP 请求
    ClientIP            string           // 客户端来源 IP
    DecisionTime        time.Time        // 授权决策时间
}
```

**为什么上下文必须完整？**
- `OriginalRequest` 用于生成不可篡改的签名
- `DPoPKeyMaterial` 用于为每个请求生成唯一的 DPoP 证明
- `AccessToken` 绑定到特定工具和权限范围

### 2. 三层请求增强

代理通过三个机制保护转发的请求：

#### 层 1：OAuth 2.1 Token 注入
```
Authorization: Bearer <token_value>
```
- Token 由 Gateway 持有（不泄漏给客户端）
- Token 绑定到 ToolID 和权限范围

#### 层 2：DPoP (Demonstration of Proof-of-Possession) 证明
```
DPoP: <jwt_proof>
```
- 为每个请求生成唯一证明
- 证明覆盖：HTTP 方法、HTTP URI、请求时间戳、Token ID
- 防止 token 被盗后重放

**DPoP 防护的攻击场景：**
```
场景 1：Token 被截获
─────────────────────
1. 攻击者获得 token："bearer_xyz"
2. 尝试用 token 访问 MCP Server
3. 缺少 DPoP 证明 → 被拒绝 ✓ 防护成功

场景 2：Token + DPoP 都被截获（重放）
────────────────────────────────────────
1. 攻击者捕获请求：Authorization + DPoP proof
2. 尝试重新发送相同请求
3. MCP Server 拒绝：jti（JWT ID）已被使用 ✓ 防护成功
```

#### 层 3：请求级签名 (Request Signature)
```
mcp_authz.request_signature: {
  "signature": <base64_ed25519_signature>,
  "canonical_request": "tool-id|args|token_id|timestamp"
}
```
- 覆盖关键参数：工具名、参数、token ID、时间戳
- 用 Gateway 私钥签署
- 防止中间人修改请求参数

### 3. DPoP Proof 的生成

每个请求必须有**唯一的 DPoP 证明**。

```go
// 证明格式：JWT
{
  "typ": "dpop+jwt",
  "alg": "Ed25519",
  "jti": "jti-1768989959998522700",  // ← 唯一标识符，防止重放
  "kid": "dpop_jkt_xxxxx"            // ← 公钥指纹
}
{
  "jti": "jti-1768989959998522700",
  "htm": "POST",                      // ← HTTP 方法
  "htu": "http://mcp-server:8080/rpc", // ← 完整 HTTP URI
  "iat": 1768989959,                  // ← 生成时间
  "token_id": "token_xyz"             // ← Token ID
}
```

**唯一性保证：**
- `jti` 基于 `UnixNano()` 时间戳生成
- 每个 JTI 只能使用一次（MCP Server 跟踪已使用的 JTI）
- 纳秒精度确保即使在紧密循环中也能生成不同证明

### 4. 请求级签名

请求签名覆盖完整的调用上下文：

```go
// 规范请求格式
canonical := toolName + "|" + 
            json.Marshal(args) + "|" + 
            tokenID + "|" + 
            timestamp

// 签名
signature := ed25519.Sign(gatewayPrivKey, canonical)
```

**签名的目的：**
1. **完整性**：任何参数改变会导致签名失效
2. **真实性**：只有 Gateway 能生成有效签名（私钥保密）
3. **不可否认**：Gateway 不能否认某个请求

## 工作流程

### 正常请求流程

```
1. 策略模块判断
   ┌─────────────────┐
   │ Policy Engine   │ - 评估授权规则
   │ ✓ 工具已注册     │ - 检查权限范围
   │ ✓ 权限充分      │ - 确定要授予的作用域
   │ ✓ 允许执行      │
   └────────┬────────┘
            │
            ▼
2. Gateway 生成 AuthorizedCallContext
   ┌──────────────────────────┐
   │ Context 包含：           │
   │ - AccessToken (OAuth 2.1)│
   │ - DPoP 密钥对            │
   │ - 原始请求内容           │
   │ - 已授予权限范围         │
   └────────┬─────────────────┘
            │
            ▼
3. Proxy 增强请求
   ┌───────────────────────────┐
   │ RequestSigner             │ 生成签名
   │ + DPoPProofGenerator      │ 生成 DPoP
   │ + RequestEnhancer         │ 注入头部
   └────────┬──────────────────┘
            │
            ▼
4. 转发到 MCP Server
   ┌──────────────────────────────────┐
   │ POST http://mcp-server:8080/rpc  │
   │                                  │
   │ Authorization: Bearer <token>    │
   │ DPoP: <jwt_proof>               │
   │ X-Request-Signature: <sig>      │
   │                                  │
   │ {"jsonrpc":"2.0","method":"..."}│
   └────────┬───────────────────────┘
            │
            ▼
5. MCP Server 验证
   ┌─────────────────┐
   │ Validate DPoP   │ - 检查签名
   │ Check jti       │ - 检查 JTI 唯一性
   │ Verify Token    │ - 确认 Token 绑定
   │ ✓ 全部通过      │
   └────────┬────────┘
            │
            ▼
6. 执行并返回结果
```

### 失败场景

#### 场景 1：参数被篡改

```
原始参数：
  args: { "user_id": 123, "action": "read" }

攻击者修改：
  args: { "user_id": 456, "action": "delete" }

结果：
  原始签名 ≠ 新参数的签名 → 拒绝 ✓
```

#### 场景 2：Token 被撤销

```
1. Token 发放：token_xyz 有效期 1 小时
2. 发现 Token 泄露：立即撤销
3. 代理转发请求前：
   api.CheckTokenRevoked("token_xyz") → true
   → 拒绝转发 ✓
```

#### 场景 3：DPoP 重放攻击

```
时间 T1：
  请求 1 使用 jti="jti-12345"
  MCP Server 记录此 JTI
  
时间 T2：
  攻击者重新发送相同请求（含相同 DPoP）
  MCP Server 检查：jti="jti-12345" 已被使用
  → 拒绝 ✓ 防止重放
```

## 代理的职责与限制

### ✓ 代理应该做的

1. 检查 Token 是否被撤销（实时检查）
2. 注入正确的授权头部
3. 为每个请求生成唯一的 DPoP 证明
4. 生成请求级签名
5. 记录审计日志（用于事后分析）
6. 转发请求到正确的 MCP Server

### ✗ 代理不应该做的

```go
// ✗ 不要重新评估授权
if !policy.CheckPermission(toolID, action) {
    return errors.New("unauthorized")
}

// ✗ 不要缓存 Token
tokenCache[tokenID] = token

// ✗ 不要解析业务 payload
if args["user_id"] < 0 {
    return errors.New("invalid user ID")
}

// ✗ 不要解密敏感信息
decrypted := decrypt(args["password"])

// ✗ 不要修改请求参数
args["user_id"] = 999  // ← 这会破坏签名
```

**理由**：
- 代理违反了单一职责原则
- 代理无法像 policy 模块那样做出好的授权决策
- 参数修改会破坏完整性保护

## 安全保证

### 威胁模型

```
攻击者可以：
├─ 截获网络流量 (HTTPS 也可能被中间人攻击)
├─ 获得 Token 值
├─ 重放请求
└─ 修改请求参数

攻击者不能：
├─ 访问 Gateway 私钥
├─ 访问 DPoP 密钥对
├─ 生成有效的请求签名
└─ 访问策略引擎
```

### MCP-AuthZ 如何防御

| 攻击 | 防御机制 | 结果 |
|-----|--------|------|
| **Token 盗窃** | DPoP 证明 | 攻击者需要 DPoP 密钥 |
| **DPoP 重放** | JTI 唯一性 | 同一证明只能用一次 |
| **参数篡改** | 请求签名 | 改动会破坏签名 |
| **Token 泄露后使用** | 实时撤销检查 | Gateway 拒绝转发 |
| **批量请求** | 审计日志 | 事后取证 |

## 集成点

### 与 Policy 模块的集成

```go
// policy 模块决定
decision := policy.Evaluate(toolID, action, resource)

if decision.Allowed {
    // 创建已授权的上下文
    ctx := &proxy.AuthorizedCallContext{
        ToolID:         toolID,
        GrantedScopes:  decision.GrantedScopes,
        AccessToken:    oauth.IssueToken(toolID, decision.Scopes),
        DPoPKeyMaterial: generateDPoPKeys(),
        // ...
    }
    
    // proxy 只负责转发
    result := proxy.ForwardCall(ctx)
}
```

### 与 Audit 模块的集成

```go
// 请求进入
audit.Record(audit.AUTHZ_GRANTED, toolID, scopes, "...")

// 代理转发
err := proxy.ForwardCall(ctx)

// 请求完成
if err != nil {
    audit.Record(audit.AUTHZ_DENIED, toolID, scopes, err.Error())
} else {
    audit.Record(audit.TOKEN_USED, toolID, scopes, "Success")
}
```

### 与 Revoke 模块的集成

```go
// 代理转发前检查
if revoke.CheckTokenRevoked(token.TokenID) {
    return errors.New("token revoked")
}

// 代理处理过程中
if !revoke.CheckPermission(token.TokenID, scopes) {
    return errors.New("permission denied")
}
```

## 测试覆盖

### 测试用例

| 测试 | 场景 | 验证 |
|-----|------|------|
| **TestProxy_NormalForward** | 正常转发 | DPoP + 签名生成成功 |
| **TestProxy_TamperedArguments** | 参数被篡改 | 不同参数产生不同签名 |
| **TestProxy_ReplayAttack** | 重放攻击 | 每个 DPoP 都唯一 |
| **TestProxy_RevokedToken** | Token 被撤销 | 转发前检查撤销状态 |
| **TestProxy_AuditIntegration** | 审计集成 | 事件被正确记录 |

### 测试结果

```
✓ TestProxy_NormalForward
✓ TestProxy_TamperedArguments
✓ TestProxy_ReplayAttack
✓ TestProxy_RevokedToken
✓ TestProxy_AuditIntegration

所有 5 个测试通过 (0.329s)
```

## 性能考虑

### 关键操作的成本

| 操作 | 成本 | 说明 |
|-----|------|------|
| **Token 撤销检查** | O(1) | 哈希表查找 |
| **DPoP 生成** | ~1ms | JWT 签名 (Ed25519) |
| **请求签名** | ~1ms | Ed25519 签名 |
| **审计记录** | ~0.1ms | 内存写入 |

### 优化机会

1. **缓存 DPoP 公钥**：避免重复密钥生成
2. **批量签名**：支持批处理请求
3. **异步审计**：使用消息队列解耦审计

## 文件组织

```go
// context.go - 数据结构
type AuthorizedCallContext struct { ... }
type RequestContext struct { ... }
type RequestSignature struct { ... }

// signature.go - 请求签名
type RequestSigner struct { ... }
func (rs *RequestSigner) Sign(ctx *AuthorizedCallContext) (*RequestSignature, error)

// dpop.go - DPoP 证明
type DPoPProofGenerator struct { ... }
func (dpop *DPoPProofGenerator) GenerateProof(method, uri, tokenID string) (string, error)

// client.go - MCP Server 通信
type MCPServerClient struct { ... }
func (client *MCPServerClient) ForwardCall(ctx *AuthorizedCallContext) (*CallResult, error)

// errors.go - 错误定义
var (
    ErrDPoPProofGeneration
    ErrSignatureGeneration
    ErrTokenRevoked
    // ...
)
```

## 论文导向说明

### 关键研究贡献

1. **协议级授权强制**：
   - 不同于应用层授权（易被绕过）
   - 代理在协议层强制授权边界
   - 确保即使应用层有漏洞也能防护

2. **三层防御**：
   - Token 注入：防止客户端直接访问
   - DPoP 证明：防止 Token 盗窃和重放
   - 请求签名：防止参数篡改

3. **OAuth 2.1 DPoP 在 MCP 中的应用**：
   - 原始 MCP 无法防止 Token 盗窃
   - MCP-AuthZ 通过 DPoP 实现 sender-constrained tokens
   - 每个请求都绑定到特定密钥对

### 安全形式化

```
安全属性（Security Properties）:

1. 机密性 (Confidentiality)
   ├─ Token 只在 Gateway 持有
   ├─ DPoP 密钥对 Gateway 生成并管理
   └─ 结果：Token 泄露也无法使用

2. 完整性 (Integrity)
   ├─ 请求签名覆盖所有关键字段
   ├─ 签名用 Gateway 私钥生成
   └─ 结果：参数篡改被立即检测

3. 不可否认性 (Non-repudiation)
   ├─ 请求由 Gateway 签署
   ├─ 签名中包含请求内容和时间戳
   └─ 结果：Gateway 无法否认某个请求

4. 防重放 (Replay Protection)
   ├─ DPoP JTI 唯一性
   ├─ MCP Server 跟踪已使用 JTI
   └─ 结果：旧请求无法重放
```

## 常见问题

**Q: 为什么 Token 不直接给客户端？**
A: 因为客户端可能被攻击或有漏洞。Gateway 保持 Token 控制权，确保 Token 只被用于授权的用途。

**Q: 为什么需要 DPoP？**
A: Token 可能被中间人窃取。DPoP 将 Token 绑定到特定密钥，使被盗的 Token 无法被直接使用。

**Q: 为什么需要请求签名？**
A: DPoP 只保护 Token 本身，不保护请求参数。签名防止攻击者在 Token 有效的基础上篡改请求参数。

**Q: 代理为什么不能做权限检查？**
A: 权限检查需要完整的安全策略理解。代理只是执行点，不应该复制 Policy 模块的逻辑，否则容易出现不一致。

## 总结

MCP-AuthZ 代理模块是授权感知的执行代理，在以下方面超越了原始 MCP：

| 方面 | 原始 MCP | MCP-AuthZ |
|-----|---------|----------|
| **Token 管理** | 无 | Gateway 持有，客户端无法直接访问 |
| **重放防护** | 无 | DPoP + JTI 唯一性 |
| **参数保护** | 无 | 请求级签名 |
| **撤销支持** | 无 | 实时撤销检查 |
| **审计追踪** | 无 | 完整审计日志 |

代理模块将 MCP 从"信任所有工具"的模型升级到"验证每个调用"的安全模型。
