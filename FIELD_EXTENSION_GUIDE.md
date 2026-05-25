# MCP-AuthZ 字段扩展与兼容性改动指南

## 📋 快速总结

### 网关添加的新字段

网关在转发请求给 MCP Server 时，添加了两个标准化字段来实现安全增强：

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {...},          // ✅ 标准字段，无改动
  
  "auth": {                 // ⚡ 新增字段 1
    "token": "OAuth token",
    "dpop_proof": "DPoP JWT"
  },
  
  "mcp_authz": {            // ⚡ 新增字段 2
    "request_signature": {...},
    "gateway_id": "...",
    "authorized_scopes": [...],
    "decision_time": "..."
  }
}
```

---

## 👥 Client 和 Server 改动一览表

### MCP Client

| 改动项 | 状态 | 说明 |
|------|------|------|
| 需要改代码？ | ❌ 不需要 | Client 发送标准 MCP 请求给 Gateway |
| 改动行数 | **0** | 完全无需修改 |
| 兼容性 | **100%** | 现有代码立即可用 |

**原因**：Client 只与 Gateway 通信，新字段只在 Gateway → Server 路径中出现

---

### MCP Server

| 改动项 | 选项 1 | 选项 2 | 选项 3 |
|------|--------|--------|--------|
| 方案名称 | **标准兼容** | **明确兼容** | **完整验证** |
| 改动行数 | **0** | ~50 | ~150 |
| 工作量 | 🟢 无 | 🟡 低 | 🔴 中 |
| 是否必须 | ✅ 推荐 | ✅ 推荐 | ⚠️ 可选 |
| 兼容性 | **100%** | **100%** | **100%** |
| 安全性 | ⭐ | ⭐⭐⭐ | ⭐⭐⭐⭐⭐ |

---

## 📝 三种 Server 改动方案

### 方案 1：标准兼容（推荐给现有 Server）

**改动说明**：无需改动代码，利用 JSON 的自动忽略特性

```go
// 完全无需改动！JSON parser 会自动忽略额外字段
type MCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
}

// 现有的处理逻辑完全不变
func (s *Server) Handle(req *MCPRequest) error {
    return s.ProcessBusinessLogic(req.Method, req.Params)
}
```

**优点**：
- ✅ 改动为 0
- ✅ 兼容性 100%
- ✅ 现有代码无需任何修改
- ✅ JSON 解析器自动处理

**缺点**：
- 看不到安全信息
- 无法验证 Gateway 的授权决策

---

### 方案 2：明确兼容（推荐新 Server）

**改动说明**：显式声明支持新字段，但不强制验证

```go
// 新增字段定义
type ExtendedMCPRequest struct {
    JSONRPC string                 `json:"jsonrpc"`
    ID      interface{}            `json:"id"`
    Method  string                 `json:"method"`
    Params  map[string]interface{} `json:"params"`
    
    // 新增可选字段
    Auth    *AuthField       `json:"auth,omitempty"`
    MCPAuthZ *MCPAuthZField   `json:"mcp_authz,omitempty"`
}

// 类型定义（约 30 行）
type AuthField struct {
    Token     string `json:"token"`
    DPoPProof string `json:"dpop_proof"`
}

type MCPAuthZField struct {
    RequestSignature struct {
        Signature string `json:"signature"`
        Canonical string `json:"canonical"`
    } `json:"request_signature"`
    GatewayID        string   `json:"gateway_id"`
    AuthorizedScopes []string `json:"authorized_scopes"`
    DecisionTime     string   `json:"decision_time"`
}

// 处理逻辑（约 20 行）
func (s *Server) Handle(req *ExtendedMCPRequest) error {
    // 如果想验证，可以加验证逻辑
    // 如果不验证，行为与方案 1 完全相同
    return s.ProcessBusinessLogic(req.Method, req.Params)
}
```

**优点**：
- ✅ 改动仅 50 行
- ✅ 兼容性 100%
- ✅ 为将来升级预留接口
- ✅ 可选的安全验证

**缺点**：
- 需要添加新的结构体定义
- 不进行验证就和方案 1 效果相同

---

### 方案 3：完整验证（企业级）

**改动说明**：完整验证所有安全字段

```go
// 完整的 Server 实现（约 150 行）
type MCPAuthZAwareServer struct {
    gatewayPublicKey ed25519.PublicKey
    allowedGateways  map[string]bool
}

func (s *MCPAuthZAwareServer) Handle(req *ExtendedMCPRequest) error {
    // 1. 验证 Token（如果存在）
    if req.Auth != nil {
        s.VerifyToken(req.Auth.Token)
        s.VerifyDPoP(req.Auth.DPoPProof, req.Auth.Token)
    }
    
    // 2. 验证 Gateway 授权（如果存在）
    if req.MCPAuthZ != nil {
        // 验证 Gateway 是否被允许
        if !s.allowedGateways[req.MCPAuthZ.GatewayID] {
            return fmt.Errorf("unauthorized gateway")
        }
        
        // 验证 Gateway 签名
        s.VerifyRequestSignature(
            req.MCPAuthZ.RequestSignature.Signature,
            req.MCPAuthZ.RequestSignature.Canonical,
        )
        
        // 验证时间戳（防重放）
        s.CheckTimestamp(req.MCPAuthZ.DecisionTime)
        
        // 检查权限范围
        s.CheckScopes(req.MCPAuthZ.AuthorizedScopes, req.Method)
    }
    
    // 3. 业务逻辑处理
    return s.ProcessBusinessLogic(req.Method, req.Params)
}
```

**优点**：
- ✅ 完整的安全链
- ✅ 可验证 Gateway 的决策
- ✅ 防重放、防篡改
- ✅ 企业级安全保证

**缺点**：
- 需要 150+ 行代码
- 需要配置 Gateway 公钥
- 实现复杂度较高

---

## 🎯 建议方案选择

### 对于现有的标准 MCP Server
**选择**：✅ **方案 1（无改动）**
- 新字段会被自动忽略
- 现有代码零改动
- 完全向后兼容
- 可以继续正常工作

---

### 对于新建的 MCP Server
**选择**：✅ **方案 2（明确兼容）**
- 仅需 ~50 行额外代码
- 为将来升级预留接口
- 可以选择验证或不验证
- 推荐做法

---

### 对于安全性要求高的环境
**选择**：⚠️ **方案 3（完整验证）**
- 完整验证 Gateway 的决策
- 获得最高的安全保证
- 需要 ~150 行代码
- 企业级部署

---

## 📊 字段详细说明

### auth 字段

**用途**：OAuth 2.1 认证信息

```json
{
  "auth": {
    "token": "eyJhbGciOiJFZDI1NTE5IiwidHlwIjoiSldUIn0...",
    "dpop_proof": "eyJhbGciOiJFZDI1NTE5IiwidHlwIjoiZHBvcCtqd3QifQ..."
  }
}
```

**字段说明**：
- `token`：Gateway 颁发的 OAuth 2.1 Access Token
- `dpop_proof`：DPoP (Demonstration of Proof-of-Possession) JWT，用于证明 Token 持有者的身份，防止 Token 重放

**Server 处理**：
- 可以验证 Token 的有效性
- 可以验证 DPoP 证明确认了 Token 持有者
- 或者直接忽略

---

### mcp_authz 字段

**用途**：Gateway 授权决策信息

```json
{
  "mcp_authz": {
    "request_signature": {
      "signature": "base64_encoded_ed25519_signature",
      "canonical": "file_reader|{...}|token_id|1234567890"
    },
    "gateway_id": "gateway_001",
    "authorized_scopes": ["read", "write"],
    "decision_time": "2026-03-03T10:00:00Z"
  }
}
```

**字段说明**：
- `request_signature.signature`：Gateway 用私钥签署的请求签名
- `request_signature.canonical`：签名覆盖的内容（规范化）
- `gateway_id`：签署此请求的网关 ID
- `authorized_scopes`：该请求被授予的权限范围
- `decision_time`：授权决策的时间戳

**Server 处理**：
- 可以用 Gateway 公钥验证签名（确认这个请求被 Gateway 授权）
- 可以检查时间戳（防重放）
- 可以检查权限范围（确认权限足够）
- 或者直接忽略

---

## ✅ 兼容性验证

### 旧 Server 接收新格式请求

```
新格式请求（含 auth 和 mcp_authz）
        ↓
   JSON 解析
        ↓
   提取 jsonrpc, id, method, params
   忽略 auth, mcp_authz
        ↓
   ✅ 正常处理，无错误
```

**结果**：✅ 完全兼容，旧 Server 无需任何改动

---

### 新 Server 接收旧格式请求

```
旧格式请求（无 auth 和 mcp_authz）
        ↓
   JSON 解析
        ↓
   提取 jsonrpc, id, method, params
   auth 和 mcp_authz = nil
        ↓
   处理逻辑检查：if req.Auth != nil { ... }
        ↓
   ✅ 正常处理
```

**结果**：✅ 完全向后兼容

---

## 📚 总结表

| 方面 | Client | Server（任选一） |
|-----|--------|--------------|
| **改动必要性** | ❌ 不需要 | ✅ 可选（建议选项 2） |
| **改动复杂度** | 无 | 🟢 低（方案 1-2）/ 🔴 中（方案 3） |
| **兼容性** | 100% | 100%（全部方案） |
| **推荐方案** | 无需改动 | 方案 2（明确兼容） |
| **预期工作量** | 0 小时 | 0.5-2 小时 |

---

## 🎓 结论

1. ✅ **完全向后兼容**：旧 Server 无需任何改动，新字段会被忽略

2. ⚡ **简单的字段添加**：仅添加两个可选字段，不破坏现有结构

3. 🔒 **可选的安全增强**：Server 可以选择验证新字段内容，获得完整的安全链

4. 📊 **灵活的实现方式**：提供了三种方案，适应不同的安全需求

5. 🎯 **推荐方案**：
   - **现有 Server**：继续使用（无需改动）
   - **新 Server**：采用方案 2（明确兼容）
   - **安全场景**：采用方案 3（完整验证）
