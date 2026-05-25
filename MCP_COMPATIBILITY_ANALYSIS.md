# MCP-AuthZ 与 MCP 官方协议兼容性分析

## 📋 执行摘要

本网关系统与 MCP（Model Context Protocol）官方定义的交互协议 **完全兼容**，同时在协议层之上添加了 **4 层安全增强机制**。

**核心设计原则**：
- ✅ 对于 **Client 端**：网关 **表现完全像标准 MCP Server**
- ✅ 对于 **Server 端**：网关 **表现完全像标准 MCP Client**  
- ✅ **MCP 消息格式**保持 100% 一致
- ⚡ **附加的安全头部和信息**在协议层之外

---

## 🔄 交互模式对比

### 原始 MCP 的交互模式

```
┌──────────────┐                    ┌──────────────┐
│  MCP Client  │                    │  MCP Server  │
│  (LLM Host)  │                    │  (Tool)      │
└──────┬───────┘                    └──────┬───────┘
       │                                   │
       │  Request (JSON-RPC 2.0)           │
       │──────────────────────────────────>│
       │                                   │
       │  (无授权检查，直接处理)           │
       │                                   │
       │  Response (JSON-RPC 2.0)          │
       │<──────────────────────────────────│
       │                                   │
```

### MCP-AuthZ 的交互模式（网关架构）

```
┌──────────────┐         ┌────────────────┐         ┌──────────────┐
│  MCP Client  │         │   MCP-AuthZ    │         │  MCP Server  │
│  (LLM Host)  │         │    Gateway     │         │   (Tool)     │
└──────┬───────┘         └────────┬───────┘         └──────┬───────┘
       │                          │                        │
       │ ① Request               │                        │
       │ (JSON-RPC 2.0)          │                        │
       │─────────────────────────>│                        │
       │                          │                        │
       │                  ② Validate & Decide             │
       │                  ③ Enhance Request               │
       │                  ④ Inject Credentials            │
       │                          │ ⑤ Enhanced Request    │
       │                          │ (+ OAuth + DPoP +     │
       │                          │  Signature)           │
       │                          │──────────────────────>│
       │                          │                        │
       │                          │             ⑥ Process │
       │                          │             ⑦ Verify  │
       │                          │                        │
       │                          │ ⑧ Response (MCP)      │
       │                          │<──────────────────────│
       │                          │                        │
       │ ⑨ Response              │                        │
       │ (JSON-RPC 2.0)          │                        │
       │<─────────────────────────│                        │
       │                          │                        │
```

---

## ✅ MCP 协议兼容性详解

### 1️⃣ Client ↔ Gateway 交互（Gateway 扮演 Server）

#### Request 格式完全兼容

**MCP 官方定义的请求**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "file_reader",
    "action": "read",
    "path": "/etc/config.json"
  }
}
```

**Gateway 接收的请求**（完全相同）：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "file_reader",
    "action": "read",
    "path": "/etc/config.json"
  }
}
```

**实现代码** ([transport/transport.go](gateway/transport/transport.go#L32))：
```go
type Request struct {
    JSONRPC string                 `json:"jsonrpc"` // "2.0"
    ID      interface{}            `json:"id"`      // 请求 ID
    Method  string                 `json:"method"`  // MCP 方法名
    Params  map[string]interface{} `json:"params"`  // 方法参数
}
```

✅ **完全兼容** - Gateway 的 Transport 层严格遵循 JSON-RPC 2.0

#### Response 格式完全兼容

**MCP 官方定义的成功响应**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "status": "allowed",
    "message": "Request authorized",
    "tool_id": "file_reader",
    "content": "..."
  }
}
```

**Gateway 返回的响应**（格式完全相同）：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "status": "allowed",
    "message": "Request authorized",
    "tool_id": "file_reader"
  }
}
```

**拒绝响应**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "error": {
    "code": -32603,
    "message": "Authorization denied",
    "data": {
      "reason": "tool_not_registered",
      "policy": "trusted"
    }
  }
}
```

✅ **完全兼容** - Gateway 遵循 JSON-RPC 2.0 错误规范

#### HTTP 传输兼容

**MCP 官方使用 HTTP**：
```
POST /mcp HTTP/1.1
Host: localhost:8080
Content-Type: application/json

{
  "jsonrpc": "2.0",
  ...
}
```

**Gateway 端点** ([transport/transport.go](gateway/transport/transport.go#L15))：
```go
// POST /mcp - MCP 请求接收端点
router.POST("/mcp", handler)

// 服务器监听标准 HTTP 端口
listener, _ := net.Listen("tcp", ":8080")
```

✅ **完全兼容** - HTTP POST 方式完全相同

---

### 2️⃣ Gateway ↔ Server 交互（Gateway 扮演 Client）

#### 向 Server 转发的请求

**Gateway 向 MCP Server 转发的请求**（MCP 兼容）：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "file_reader",
    "action": "read",
    "path": "/etc/config.json"
  }
}
```

**实现代码** ([proxy/client.go](gateway/proxy/client.go#L194))：
```go
func (client *MCPServerClient) sendRequest(
    endpoint string,
    request map[string]interface{},
) (map[string]interface{}, int, error) {
    requestBody, _ := json.Marshal(request)
    
    httpReq, _ := http.NewRequest("POST", endpoint, bytes.NewReader(requestBody))
    httpReq.Header.Set("Content-Type", "application/json")
    httpReq.Header.Set("User-Agent", "MCP-AuthZ-Gateway/1.0")
    
    // 发送请求，服务器看到的是标准 MCP 请求格式
}
```

✅ **完全兼容** - JSON-RPC 格式 100% 保持

#### 处理 Server 响应

**Server 返回的响应格式**（标准 MCP）：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "status": "success",
    "content": "file content here"
  }
}
```

**Gateway 解析并转发给 Client**（完全相同格式）：
```go
// 解析服务器响应
var response map[string]interface{}
_ = json.Unmarshal(respBody, &response)

// 转发给客户端（格式不变）
return response, statusCode, nil
```

✅ **完全兼容** - 响应直接穿透，不修改结构

---

## ⚡ MCP-AuthZ 添加的增强机制（4 层）

### 第 1 层：Manifest 校验（工具身份验证）

**MCP 官方中缺失**：工具身份伪造风险

**MCP-AuthZ 添加**：
```go
// manifest/manifest.go - 工具身份校验
type ManifestVerifier struct {
    toolRegistry map[string]*ToolManifest  // 工具签名清单
}

func (mv *ManifestVerifier) VerifyTool(toolID string) (*ToolProfile, error) {
    manifest := mv.toolRegistry[toolID]
    if manifest == nil {
        return nil, ErrToolNotFound
    }
    
    // 验证工具的数字签名（Ed25519）
    if !verifySignature(manifest) {
        return nil, ErrSignatureMismatch
    }
    
    return manifest.Profile, nil
}
```

---

## 🆕 消息格式扩展详解

### MCP-AuthZ 添加的标准化字段扩展

网关实现了对 MCP 协议的**向后兼容的扩展**，通过在 JSON-RPC 消息中添加标准化字段来实现安全增强。

#### Client → Gateway 请求（标准格式，无修改）

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "file_reader",
    "action": "read",
    "path": "/etc/config.json"
  }
}
```

✅ **完全遵循 MCP 标准**，Client 无需任何修改

---

#### Gateway → Server 请求（MCP-AuthZ 扩展格式）

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "file_reader",
    "action": "read",
    "path": "/etc/config.json"
  },
  "auth": {
    "token": "eyJhbGciOiJFZDI1NTE5IiwidHlwIjoiSldUIn0...",
    "dpop_proof": "eyJhbGciOiJFZDI1NTE5IiwidHlwIjoiZHBvcCtqd3QifQ..."
  },
  "mcp_authz": {
    "request_signature": {
      "signature": "base64_encoded_ed25519_signature",
      "canonical": "file_reader|{params}|token_id|1234567890"
    },
    "gateway_id": "gateway_001",
    "authorized_scopes": ["read", "write"],
    "decision_time": "2026-03-03T10:00:00Z"
  }
}
```

✅ **向后兼容的扩展**：
- 标准字段完全保留
- 新增的 `auth` 和 `mcp_authz` 是可选的扩展字段
- 不支持新字段的 Server 可以忽略，仍能处理基本请求
- 支持新字段的 Server 可以进行完整的安全验证

---

### 新增字段详细说明

#### 字段 1: `auth` - OAuth 认证信息

**用途**：传递 OAuth 2.1 Token 和 DPoP 证明

**结构**：
```json
{
  "auth": {
    "token": "OAuth 2.1 Access Token",
    "dpop_proof": "DPoP JWT Proof"
  }
}
```

**字段详解**：

| 字段 | 类型 | 含义 | 来源 | 用途 |
|-----|------|------|------|------|
| `token` | string | 访问令牌 | Gateway 颁发 | Server 验证权限 |
| `dpop_proof` | string | DPoP 证明 JWT | Gateway 生成 | Server 验证 Token 持有者 |

**DPoP 证明内容**（JWT 格式）：
```json
{
  "header": {
    "typ": "dpop+jwt",
    "alg": "EdDSA",
    "jwk": {...}
  },
  "payload": {
    "jti": "unique_jwt_id",
    "htm": "POST",
    "htu": "http://mcp-server:8080/rpc",
    "iat": 1234567890,
    "exp": 1234567950
  }
}
```

**Server 需要支持的操作**：
```go
// Server 端解析 auth 字段
type AuthField struct {
    Token     string `json:"token"`      // Bearer token
    DPoPProof string `json:"dpop_proof"` // DPoP JWT
}

// 验证流程
func (s *Server) ValidateAuth(auth *AuthField) error {
    // 1. 验证 Token 的有效性
    claims, err := s.verifyToken(auth.Token)
    if err != nil {
        return fmt.Errorf("token invalid: %w", err)
    }
    
    // 2. 验证 DPoP 证明
    if err := s.verifyDPoPProof(auth.DPoPProof, auth.Token); err != nil {
        return fmt.Errorf("DPoP verification failed: %w", err)
    }
    
    return nil
}
```

---

#### 字段 2: `mcp_authz` - Gateway 授权信息

**用途**：传递 Gateway 的授权决策和请求签名

**结构**：
```json
{
  "mcp_authz": {
    "request_signature": {
      "signature": "base64_string",
      "canonical": "string"
    },
    "gateway_id": "gateway_001",
    "authorized_scopes": ["scope1", "scope2"],
    "decision_time": "ISO8601_timestamp"
  }
}
```

**字段详解**：

| 字段 | 类型 | 含义 | 说明 |
|-----|------|------|------|
| `request_signature.signature` | string | 请求签名 | Ed25519 签名，Base64 编码 |
| `request_signature.canonical` | string | 规范化请求 | 签名覆盖的内容 |
| `gateway_id` | string | 网关标识 | 用于审计和追踪 |
| `authorized_scopes` | array | 授权权限 | 该请求被授予的权限范围 |
| `decision_time` | string | 决策时间 | ISO8601 格式，用于防重放 |

**Request Signature 验证**：
```go
type MCPAuthZField struct {
    RequestSignature struct {
        Signature string `json:"signature"`   // Ed25519 签名
        Canonical string `json:"canonical"`   // 规范化请求内容
    } `json:"request_signature"`
    GatewayID        string    `json:"gateway_id"`
    AuthorizedScopes []string  `json:"authorized_scopes"`
    DecisionTime     time.Time `json:"decision_time"`
}

// Server 验证流程
func (s *Server) ValidateMCPAuthZ(mcp_authz *MCPAuthZField, request_body []byte) error {
    // 1. 验证签名（使用 Gateway 公钥）
    canonicalRequest := mcp_authz.RequestSignature.Canonical
    sig, _ := base64.StdEncoding.DecodeString(mcp_authz.RequestSignature.Signature)
    
    if !ed25519.Verify(s.gatewayPublicKey, []byte(canonicalRequest), sig) {
        return fmt.Errorf("signature verification failed")
    }
    
    // 2. 验证时间戳（防重放）
    age := time.Since(mcp_authz.DecisionTime)
    if age > 5*time.Minute {
        return fmt.Errorf("request too old: %v", age)
    }
    
    // 3. 检查权限范围
    s.validateScopes(mcp_authz.AuthorizedScopes, request.Method)
    
    return nil
}
```

---

### 兼容性策略

#### 不支持新字段的 Server（向后兼容）

```go
// 方式 1：JSON 解析时忽略额外字段（自动）
type StandardMCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
    // 新增字段会自动被忽略
}

// 解析时只提取标准字段
var req StandardMCPRequest
json.Unmarshal(data, &req)
// auth 和 mcp_authz 不会被解析，但不会报错

// 方式 2：显式忽略新字段
type ExtendedMCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
    Auth    json.RawMessage        `json:"auth,omitempty"`      // 保留但忽略
    MCPAuthZ json.RawMessage        `json:"mcp_authz,omitempty"` // 保留但忽略
}

var req ExtendedMCPRequest
json.Unmarshal(data, &req)
// auth 和 mcp_authz 被解析但不使用
```

**效果**：✅ 完全向后兼容，旧 Server 不需要任何修改

---

#### 支持新字段的 Server（安全增强）

```go
// Server 实现完整的 MCP-AuthZ 支持
type MCPAuthZAwareServer struct {
    gatewayPublicKey ed25519.PublicKey
    tokenValidator   *TokenValidator
    dpopVerifier     *DPoPVerifier
}

func (s *MCPAuthZAwareServer) HandleRequest(req *ExtendedMCPRequest) error {
    // 1. 验证 auth 字段（如果存在）
    if req.Auth != nil {
        var authField AuthField
        json.Unmarshal(req.Auth, &authField)
        if err := s.ValidateAuth(&authField); err != nil {
            return fmt.Errorf("auth validation failed: %w", err)
        }
    }
    
    // 2. 验证 mcp_authz 字段（如果存在）
    if req.MCPAuthZ != nil {
        var mcp_authz MCPAuthZField
        json.Unmarshal(req.MCPAuthZ, &mcp_authz)
        if err := s.ValidateMCPAuthZ(&mcp_authz, req.OriginalBody); err != nil {
            return fmt.Errorf("authorization validation failed: %w", err)
        }
    }
    
    // 3. 处理正常的业务逻辑
    return s.ProcessBusinessLogic(req.Method, req.Params)
}
```

**效果**：✅ 获得完整的安全验证，同时保持与标准 MCP 兼容

---

### Client 端支持

#### 标准 MCP Client（无需改动）

```go
// 现有的 MCP Client 完全无需改动
func (c *MCPClient) SendRequest(method string, params interface{}) (interface{}, error) {
    req := map[string]interface{}{
        "jsonrpc": "2.0",
        "id":      c.nextID(),
        "method":  method,
        "params":  params,
    }
    
    body, _ := json.Marshal(req)
    resp, _ := http.Post(c.gatewayURL+"/mcp", "application/json", bytes.NewReader(body))
    
    // 解析响应
    var result interface{}
    json.NewDecoder(resp.Body).Decode(&result)
    return result, nil
}
```

✅ **完全无需修改**，Client 完全不感知 Gateway 内部的新字段

#### 支持完整链路的 Client（可选增强）

```go
// 如果 Client 想要完整验证回调内容，可以支持新字段
// 但这是可选的，标准 Client 不需要这样做
type MCPAuthZAwareClient struct {
    // ... 标准字段 ...
}

func (c *MCPAuthZAwareClient) ValidateResponse(resp interface{}) error {
    // Client 可以选择验证来自 Gateway 的新字段
    // 但这通常由 Server 端处理
    return nil
}
```

✅ **完全可选**，标准 Client 不需要任何改动

---

**位置**：在 Gateway 的 `HandleRequest` 中调用
```go
// gateway/gateway.go - Step 2
profile, err := g.ManifestStore.GetManifestProfile(toolID)
if err != nil {
    return g.denyResponse(req, "tool not found or not registered")
}
```

**对 MCP 协议的影响**：
- ❌ **不改变** JSON-RPC 格式
- ✅ **添加**关键安全检查（工具注册校验）
- 🔒 **防止**工具身份伪造攻击

---

### 第 2 层：OAuth 2.1 + DPoP Token 注入

**MCP 官方中缺失**：无 Token 生命周期管理，无 token 绑定

**MCP-AuthZ 添加**：
```go
// proxy/client.go - Token 注入
func (client *MCPServerClient) enhanceRequest(
    ctx *AuthorizedCallContext,
    dpopProof string,
    requestSig *RequestSignature,
) map[string]interface{} {
    // 在请求中注入授权信息（NOT 改变 JSON-RPC 体）
    return map[string]interface{}{
        "headers": map[string]string{
            "Authorization": fmt.Sprintf("Bearer %s", ctx.AccessToken.Value),
            "DPoP": dpopProof,  // OAuth 2.1 DPoP 防重放
        },
        "body": ctx.OriginalRequest,  // 原始 MCP 请求体不变
    }
}
```

**HTTP 请求示例**：
```
POST /rpc HTTP/1.1
Host: mcp-server:8080
Authorization: Bearer <token_value>
DPoP: <jwt_proof>
Content-Type: application/json

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {...}
}
```

**对 MCP 协议的影响**：
- ❌ **不改变** JSON-RPC 请求体
- ✅ **添加** HTTP 头部信息（OAuth 标准）
- 🔒 **防止** Token 重放攻击
- 🔐 **支持** 细粒度权限控制

---

### 第 3 层：请求级签名（完整性验证）

**MCP 官方中缺失**：无请求级签名，容易被中间人修改

**MCP-AuthZ 添加**：
```go
// proxy/signature.go - 请求签名
type RequestSigner struct {
    gatewayPrivateKey ed25519.PrivateKey
}

func (rs *RequestSigner) Sign(ctx *AuthorizedCallContext) (*RequestSignature, error) {
    // 构造规范化请求（Canonical Request）
    canonical := fmt.Sprintf(
        "%s|%v|%s|%d",
        ctx.ToolID,
        ctx.OriginalRequest,
        ctx.AccessToken.ID,
        ctx.DecisionTime.Unix(),
    )
    
    // 使用 Gateway 私钥签署
    sig := ed25519.Sign(rs.gatewayPrivateKey, []byte(canonical))
    
    return &RequestSignature{
        Signature: base64.StdEncoding.EncodeToString(sig),
        Canonical: canonical,
    }, nil
}
```

**HTTP 请求示例**：
```
POST /rpc HTTP/1.1
Host: mcp-server:8080
Authorization: Bearer <token>
DPoP: <proof>
X-Gateway-Signature: <ed25519_signature>
X-Request-Timestamp: 1234567890
Content-Type: application/json

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {...}
}
```

**对 MCP 协议的影响**：
- ❌ **不改变** JSON-RPC 消息内容
- ✅ **添加** 自定义 HTTP 头部
- 🔒 **防止** 中间人攻击
- ✅ **可选择**是否验证（Server 向后兼容）

---

### 第 4 层：回调验证（OAuth 回调安全）

**MCP 官方中缺失**：无回调验证，容易被污染或混淆

**MCP-AuthZ 添加**：
```go
// callback/callback.go - 回调验证
type CallbackValidator struct {
    contexts map[string]*CallbackContext
}

func (cv *CallbackValidator) ValidateCallback(
    toolID string,
    sessionID string,
    callbackID string,
    payload map[string]interface{},
    signature string,
) error {
    // Phase 1: 上下文验证
    ctx, exists := cv.contexts[callbackID]
    if !exists || ctx.ToolID != toolID {
        return ErrToolIDMismatch
    }
    
    // Phase 2: 签名验证（Ed25519）
    if !verifySignature(payload, signature, ctx.ServerPublicKey) {
        return ErrSignatureInvalid
    }
    
    // Phase 3: 重放检测（Nonce）
    if cv.nonceUsed[ctx.Nonce] {
        return ErrReplayAttack
    }
    
    return nil
}
```

**对 MCP 协议的影响**：
- ❌ **不改变** MCP 的消息格式
- ✅ **添加** 回调验证机制
- 🔒 **防止** 回调污染攻击（Callback Confusion）
- 🔒 **防止** 回调重放攻击

---

## 📊 兼容性矩阵

| 层级 | 组件 | MCP 协议 | MCP-AuthZ | 兼容性 | 说明 |
|-----|------|---------|----------|------|------|
| **1** | Transport | JSON-RPC 2.0 | JSON-RPC 2.0 | ✅ 100% | 格式完全相同 |
| **1** | HTTP 端点 | POST /mcp | POST /mcp | ✅ 100% | 端点完全相同 |
| **2** | Manifest | 无 | ✅ 工具校验 | ⚡ 增强 | MCP 中无此机制 |
| **3** | OAuth Token | 无 | ✅ OAuth 2.1 DPoP | ⚡ 增强 | MCP 中无此机制 |
| **4** | Request Sig | 无 | ✅ Ed25519 签名 | ⚡ 增强 | MCP 中无此机制 |
| **5** | Callback | 无验证 | ✅ 三阶段验证 | ⚡ 增强 | MCP 中无此机制 |
| **6** | Token 撤销 | 无 | ✅ 实时撤销引擎 | ⚡ 增强 | MCP 中无此机制 |
| **7** | 审计日志 | 无 | ✅ 完整审计链 | ⚡ 增强 | MCP 中无此机制 |

---

## 🎯 是否符合设计目标？

### 设计目标：**对于 Client，网关像 Server；对于 Server，网关像 Client**

#### ✅ 对于 Client：网关 100% 表现像 MCP Server

| 检查项 | 结果 |
|------|------|
| 接收 JSON-RPC 2.0 请求 | ✅ 是 |
| 返回 JSON-RPC 2.0 响应 | ✅ 是 |
| 使用相同的 HTTP 端点 | ✅ 是 |
| 保持相同的请求 ID 对应 | ✅ 是 |
| 实现标准错误响应 | ✅ 是 |
| Client 无需改动 | ✅ 是 |

**代码验证** ([transport/transport.go](gateway/transport/transport.go))：
```go
type TransportServer struct {
    server *http.Server
    addr   string
    handler RequestHandler
}

// Client 看到的就是标准 MCP Server
func (t *TransportServer) Start() error {
    return t.server.ListenAndServe()
}

// 完全兼容的响应格式
type Response struct {
    JSONRPC string      `json:"jsonrpc"`
    ID      interface{} `json:"id"`
    Result  interface{} `json:"result,omitempty"`
    Error   *RPCError   `json:"error,omitempty"`
}
```

#### ✅ 对于 Server：网关 100% 表现像 MCP Client

| 检查项 | 结果 |
|------|------|
| 发送 JSON-RPC 2.0 请求 | ✅ 是 |
| 处理 JSON-RPC 2.0 响应 | ✅ 是 |
| 使用相同的 HTTP 方法 | ✅ 是 |
| 保持请求格式一致 | ✅ 是 |
| Server 无需改动 | ✅ 是（可选验证签名） |

**代码验证** ([proxy/client.go](gateway/proxy/client.go))：
```go
type MCPServerClient struct {
    httpClient *http.Client
    signer *RequestSigner
    dpopGen *DPoPProofGenerator
}

// Gateway 向 Server 发送标准 MCP 请求
func (client *MCPServerClient) sendRequest(
    endpoint string,
    request map[string]interface{},
) (map[string]interface{}, int, error) {
    requestBody, _ := json.Marshal(request)
    httpReq, _ := http.NewRequest("POST", endpoint, bytes.NewReader(requestBody))
    
    // 标准 MCP 客户端行为
    return client.httpClient.Do(httpReq)
}
```

---

## 🔒 MCP-AuthZ 相比官方 MCP 多了什么？

### 第一级：协议层增强（不影响 MCP 兼容性）

| 功能 | 实现 | 位置 | 兼容性影响 |
|------|------|------|----------|
| 工具身份校验 | Manifest 签名验证 | manifest/ | 无（检查 tool_id 有效性） |
| Token 颁发 | OAuth 2.1 集成 | authz/ | 无（新增头部） |
| Token 绑定 | DPoP 证明 | proxy/dpop.go | 无（新增头部） |
| 请求签名 | Ed25519 签名 | proxy/signature.go | 无（新增头部） |
| 回调验证 | 签名 + nonce | callback/ | 无（验证逻辑） |

### 第二级：策略执行增强（新增的 Gateway 层）

| 功能 | 实现 | 位置 | MCP 中的位置 |
|------|------|------|------------|
| 授权决策 | PolicyEngine | policy/ | **原始 MCP 中无** |
| scope 限制 | Policy Profile | policy/ | **原始 MCP 中无** |
| Token 撤销 | Revoke Engine | revoke/ | **原始 MCP 中无** |
| 审计日志 | Audit Recorder | audit/ | **原始 MCP 中无** |

### 第三级：整体架构增强

```
原始 MCP：
  Client ←→ Server
  （无中间层，无安全检查）

MCP-AuthZ：
  Client ←→ [Gateway] ←→ Server
           ├─ Manifest Validation
           ├─ Policy Decision
           ├─ Token Management
           ├─ Request Enhancement
           ├─ Callback Verification
           └─ Audit Logging
```

---

## 🧪 向后兼容性

### MCP Server 可以无改动地工作

**如果 MCP Server 忽略新头部：**
```
✅ Authorization 头部 → Server 忽略，仍工作
✅ DPoP 头部 → Server 忽略，仍工作
✅ X-Gateway-Signature 头部 → Server 忽略，仍工作
✅ JSON-RPC 请求体 → Server 100% 兼容处理
```

### MCP Client 无需任何改动

```
✅ Client 完全看不到 Gateway 的内部运作
✅ 返回的 JSON-RPC 响应格式完全相同
✅ Client 代码 0 修改
```

---

## 📋 设计验证清单

- [x] **JSON-RPC 2.0 兼容**：100% 保持协议格式
- [x] **HTTP 兼容**：POST /mcp 端点完全相同
- [x] **Client 无改动**：接收标准 MCP Server 响应
- [x] **Server 无强制改动**：可选择验证额外头部
- [x] **安全增强不破坏协议**：所有增强都在 HTTP 层或 Gateway 层
- [x] **完整的授权边界**：单一的 Gateway 作为 PEP
- [x] **清晰的模块职责**：Transport/Manifest/Policy/Proxy/Callback 各司其职

---

## 📚 相关代码位置

### Transport 层（MCP 兼容性保证）
- [gateway/transport/transport.go](gateway/transport/transport.go) - JSON-RPC 解析与响应
- [gateway/transport/README.md](gateway/transport/README.md) - 协议兼容性说明

### Manifest 层（工具身份验证）
- [gateway/manifest/manifest.go](gateway/manifest/manifest.go) - 工具签名验证
- [gateway/manifest/README.md](gateway/manifest/README.md) - 设计说明

### Policy 层（授权决策）
- [gateway/policy/policy.go](gateway/policy/policy.go) - 策略引擎
- [gateway/policy/README.md](gateway/policy/README.md) - Profile 说明

### Proxy 层（请求转发 + 增强）
- [gateway/proxy/client.go](gateway/proxy/client.go) - MCP Server 通信
- [gateway/proxy/dpop.go](gateway/proxy/dpop.go) - DPoP 证明生成
- [gateway/proxy/signature.go](gateway/proxy/signature.go) - 请求签名

### Callback 层（回调验证）
- [gateway/callback/callback.go](gateway/callback/callback.go) - 三阶段验证
- [gateway/callback/README.md](gateway/callback/README.md) - 安全设计说明

---

## 📋 Client 和 Server 的具体改动指南

### MCP Client 改动说明

#### 现状
- ✅ **完全无需改动**

#### 原因
```
Client → Gateway: 发送标准 MCP JSON-RPC 请求
Gateway → Client: 返回标准 MCP JSON-RPC 响应

Client 完全看不到 auth 和 mcp_authz 字段
因为这些字段仅在 Gateway → Server 路径中出现
```

#### 验证代码
```go
// 现有的 Client 代码工作不变
type StandardMCPClient struct {
    gatewayURL string
}

func (c *StandardMCPClient) SendRequest(req interface{}) (interface{}, error) {
    // 发送标准请求
    body, _ := json.Marshal(req)
    resp, _ := http.Post(c.gatewayURL+"/mcp", "application/json", bytes.NewReader(body))
    
    // 接收标准响应（仅包含 jsonrpc, id, result/error）
    var result interface{}
    json.NewDecoder(resp.Body).Decode(&result)
    return result, nil
}

// ✅ 改动行数：0
// ✅ 复杂度：无
// ✅ 兼容性：100%
```

---

### MCP Server 改动说明

#### 选项 1：标准兼容（无改动）

**原理**：JSON 解析器自动忽略未知字段

```go
// ✅ 完全无需改动
type MCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
    // 不定义 Auth 和 MCPAuthZ，Parser 会自动忽略
}

// 现有的处理逻辑完全不变
func (s *Server) HandleRequest(req *MCPRequest) error {
    return s.ProcessBusinessLogic(req.Method, req.Params)
}

// ✅ 改动行数：0
// ✅ 复杂度：无
// ✅ 兼容性：100%（完全向后兼容）
```

**测试验证**：
```go
// 旧 Server 收到新格式请求
oldRequest := map[string]interface{}{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/execute",
    "params": {...},
    "auth": {...},        // ← 新增字段
    "mcp_authz": {...},   // ← 新增字段
}

var req MCPRequest
json.Unmarshal(marshal(oldRequest), &req)
// ✅ 解析成功，auth 和 mcp_authz 被忽略
```

---

#### 选项 2：明确兼容（推荐）

**优势**：明确处理新字段，易于将来升级

```go
// Server 明确声明可处理新字段
type ExtendedMCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
    
    // 新增可选字段（明确支持 MCP-AuthZ）
    Auth    *AuthField       `json:"auth,omitempty"`      // ← 新增
    MCPAuthZ *MCPAuthZField   `json:"mcp_authz,omitempty"` // ← 新增
}

// 类型定义
type AuthField struct {
    Token     string `json:"token"`      // OAuth 2.1 Token
    DPoPProof string `json:"dpop_proof"` // DPoP JWT
}

type MCPAuthZField struct {
    RequestSignature struct {
        Signature string `json:"signature"`   // Ed25519 签名
        Canonical string `json:"canonical"`   // 规范化请求
    } `json:"request_signature"`
    GatewayID        string    `json:"gateway_id"`
    AuthorizedScopes []string  `json:"authorized_scopes"`
    DecisionTime     string    `json:"decision_time"`
}

// 处理请求（向后兼容）
func (s *Server) HandleRequest(req *ExtendedMCPRequest) error {
    // 如果包含认证信息，可选验证
    // （但不是必须的，标准请求可以无认证）
    if req.Auth != nil && s.RequireAuth {
        if err := s.ValidateAuth(req.Auth); err != nil {
            return fmt.Errorf("auth validation failed: %w", err)
        }
    }
    
    if req.MCPAuthZ != nil && s.RequireAuthorization {
        if err := s.ValidateMCPAuthZ(req.MCPAuthZ); err != nil {
            return fmt.Errorf("authz validation failed: %w", err)
        }
    }
    
    // 业务逻辑不变
    return s.ProcessBusinessLogic(req.Method, req.Params)
}

// ✅ 改动行数：50-100 行
// ✅ 复杂度：低
// ✅ 兼容性：100%（完全向后兼容）
```

---

#### 选项 3：完整安全验证（深度集成）

**用途**：Server 想要完整验证 Gateway 的授权决策

```go
// 完整的 MCP-AuthZ 感知 Server
type MCPAuthZAwareServer struct {
    gatewayPublicKey ed25519.PublicKey
    allowedGateways  map[string]bool
    tokenCache       map[string]*CachedToken
}

func (s *MCPAuthZAwareServer) HandleRequest(req *ExtendedMCPRequest) error {
    // 1. 验证 auth 字段（Token + DPoP）
    if req.Auth != nil {
        if err := s.VerifyToken(req.Auth.Token); err != nil {
            return fmt.Errorf("token verification failed: %w", err)
        }
        
        if err := s.VerifyDPoP(req.Auth.DPoPProof, req.Auth.Token); err != nil {
            return fmt.Errorf("DPoP verification failed: %w", err)
        }
    }
    
    // 2. 验证 mcp_authz 字段（Gateway 签名）
    if req.MCPAuthZ != nil {
        // 验证 Gateway ID
        if !s.allowedGateways[req.MCPAuthZ.GatewayID] {
            return fmt.Errorf("unauthorized gateway: %s", req.MCPAuthZ.GatewayID)
        }
        
        // 验证请求签名
        if err := s.VerifyRequestSignature(
            req.MCPAuthZ.RequestSignature.Signature,
            req.MCPAuthZ.RequestSignature.Canonical,
        ); err != nil {
            return fmt.Errorf("signature verification failed: %w", err)
        }
        
        // 验证时间戳（防重放）
        decisionTime, _ := time.Parse(time.RFC3339, req.MCPAuthZ.DecisionTime)
        if time.Since(decisionTime) > 5*time.Minute {
            return fmt.Errorf("request decision too old: %v", time.Since(decisionTime))
        }
        
        // 检查授权权限范围
        if !s.CheckScopes(req.MCPAuthZ.AuthorizedScopes, req.Method) {
            return fmt.Errorf("insufficient scopes for method: %s", req.Method)
        }
    }
    
    // 3. 业务逻辑处理
    return s.ProcessBusinessLogic(req.Method, req.Params)
}

// 验证函数示例
func (s *MCPAuthZAwareServer) VerifyRequestSignature(sigStr string, canonical string) error {
    sig, _ := base64.StdEncoding.DecodeString(sigStr)
    if !ed25519.Verify(s.gatewayPublicKey, []byte(canonical), sig) {
        return fmt.Errorf("signature mismatch")
    }
    return nil
}

// ✅ 改动行数：150-200 行
// ✅ 复杂度：中等
// ✅ 兼容性：100%（完全向后兼容）
// ✅ 安全性：⭐⭐⭐⭐⭐ 完整验证
```

---

### 改动对比表

| 方案 | Client 改动 | Server 改动 | 工作量 | 安全性 | 推荐度 |
|-----|-----------|-----------|------|------|------|
| **无改动** | 0 行 | 0 行 | 🟢 低 | ⭐⭐ 低 | ✅ 最简单 |
| **明确兼容** | 0 行 | 50 行 | 🟡 中 | ⭐⭐⭐ 中 | ✅ 推荐 |
| **完整验证** | 0 行 | 150 行 | 🔴 高 | ⭐⭐⭐⭐⭐ 完整 | ⚠️ 企业级 |

---

## 🎓 结论

**MCP-AuthZ Gateway 的兼容性：**

1. ✅ **与 MCP 官方协议 100% 兼容**
   - JSON-RPC 2.0 格式完全保持
   - HTTP 交互模式完全相同
   - Client/Server 可无改动使用

2. ✅ **完美实现"透明代理"角色**
   - 对 Client：看起来就是标准 MCP Server（无需任何改动）
   - 对 Server：看起来就是标准 MCP Client（无需任何改动）

3. ⚡ **添加标准化字段扩展**
   - `auth` 字段：OAuth 2.1 Token + DPoP 证明
   - `mcp_authz` 字段：Gateway 授权决策 + 请求签名
   - 两个字段都是**可选的**，向后兼容

4. 🔒 **灵活的安全增强**
   - Server 可以选择完全忽略（向后兼容）
   - Server 可以选择验证（获得完整安全）
   - Server 可以选择部分验证（定制化）

5. 📊 **完整的可审计性**
   - 所有决策都被记录
   - 所有 Token 操作都被跟踪
   - 支持完整的安全审计链

---

## 📝 实施建议

### 对于现有的 MCP Client
**建议**：✅ **完全无需改动**
- 现有代码可以立即使用
- 发送标准 MCP 请求给 Gateway
- 接收标准 MCP 响应

### 对于现有的 MCP Server
**推荐方案**：选项 2（明确兼容）
- 增加 ~50 行代码
- 声明支持新字段
- 可选验证新字段内容
- 既保证向后兼容，又为将来安全增强预留接口

### 对于想要完整安全的 Server
**选择方案**：选项 3（完整验证）
- 增加 ~150 行代码
- 完整验证所有安全字段
- Gateway 和 Server 形成完整的安全链
- 获得企业级的安全保证
