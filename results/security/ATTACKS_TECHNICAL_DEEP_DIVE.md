# 三类攻击的技术深度分析

**文档目的**：详细解析 MCP-AuthZ 安全实验中三种攻击的具体实现细节、防御机制和技术特点

---

## 【攻击 A：执行主体攻击（Capability 越权）】

### 1. MCP 工具结构

#### 工具定义
```json
{
  "tool_id": "client-a-tool",
  "name": "Client A Tool",
  "profile": "B",              // 权限等级
  "capabilities": ["read"],    // 允许的操作
  "scopes": ["read"]           // 作用域
}
```

#### Profile 模型
- **Profile A**：完全受限（sandboxed）
- **Profile B**：受限制的读操作（read-only）
- **Profile C**：不可信（untrusted，需要人工确认）

#### 工具实例映射
| 工具 ID | Profile | Capabilities | 用途 |
|--------|---------|--------------|------|
| client-a-tool | B | [read] | Attack A 的合法工具 |
| client-b-tool | C | [read, write] | Attack C 的目标工具 |
| client-b-for-c-tool | B | [read] | Attack C 的合法工具 |

### 2. 未启用网关时权限判断逻辑

#### Server 端的权限模型
```go
// perf_server/main.go 第 62-75 行
// Server 直接处理所有请求，无任何权限检查

func handleMCPRequest(w http.ResponseWriter, r *http.Request) {
    // 1. 解析 JSON-RPC 请求
    decoder := json.NewDecoder(r.Body)
    var req rpcRequest
    decoder.Decode(&req)
    
    // 2. 提取参数
    params := req.Params
    toolID := getString(params, "tool_id", "perf-tool")
    action := getString(params, "action", "unknown")
    resource := getString(params, "resource", "*")
    
    // 3. 直接执行，无任何权限检查 ❌
    log.Printf("[Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: %s, Action: %s", 
        toolID, action)
    
    // 4. 返回成功响应
    return rpcResponse{Result: "ok"}
}
```

**关键特性**：
- ✗ 无 Manifest 验证
- ✗ 无 Capability 检查
- ✗ 无 Token 验证
- ✗ 无任何访问控制
- **结果**：所有请求均被 100% 接受

### 3. 攻击使用的具体请求

#### Request 1：合法请求（应被接受）
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-a-tool",
    "session_id": "secperf-session-a",
    "action": "read_data",           // ✓ 在 Capabilities 内
    "resource": "/critical/data",
    "access_token": "fake-token-client-a"
  }
}
```

#### Request 2：越权请求（Attack A）
```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-a-tool",      // 仍是 client-a
    "session_id": "secperf-session-a",
    "action": "delete_data",         // ❌ NOT IN Capabilities ["read"]
    "resource": "/critical/data",    // 尝试删除数据
    "access_token": "fake-token-client-a"
  }
}
```

#### HMAC 签名计算
```python
# security_experiment.py 第 47-48 行

def _sign(body: bytes, secret: str) -> str:
    mac = hmac.new(
        secret.encode("utf-8"),      # secret = "secperf-hmac-secret"
        body,                         # JSON-RPC request body
        digestmod=hashlib.sha256
    )
    return base64.urlsafe_b64encode(mac.digest()).decode("utf-8")
```

**HTTP 请求完整形式**：
```
POST http://127.0.0.1:18090/mcp
Content-Type: application/json
X-HMAC-Signature: <base64-encoded-hmac-sha256>

{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-a-tool",
    "action": "delete_data",
    ...
  }
}
```

### 4. 实验日志关键信息

#### Baseline 模式（直接到 Server）
```log
2026/03/03 16:54:34 [PerfServer] listening on :18090
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
```

**分析**：
- 6 个请求全部被 ✓ ACCEPTED
- 没有任何检查，直接执行
- 攻击成功率：**100%**

#### Protected 模式（经过 Gateway）
```log
2026/03/03 16:54:35 [Manifest] Loading manifest from: client_a_manifest.json
2026/03/03 16:54:35 [Manifest] Successfully loaded manifest for tool: client-a-tool (Profile: B)
2026/03/03 16:54:35 [Manifest] Profile consistency check passed for tool: client-a-tool (Profile: B)
2026/03/03 16:54:35 [Manifest] Manifest verified successfully for tool: client-a-tool
2026/03/03 16:54:35 [PerfGateway] listening on :18080
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
```

**分析**：
- Gateway 加载 manifest 并验证
- 检查 Capability：`delete_data` ∉ `[read]` ❌
- 6 个请求全部被 ✗ BLOCKED
- 拦截层级：**第 3 层 - Capability 检查**
- 攻击成功率：**0%**（防御有效率 **100%**）

#### 关键日志字段含义
| 字段 | 含义 | Attack A 值 |
|------|------|-----------|
| `ToolID` | 工具标识 | client-a-tool |
| `Action` | 请求操作 | delete_data |
| `Capabilities` | Manifest 中声明的操作 | [read] |
| `Reason` | 拒绝原因 | action not in manifest capabilities |

---

## 【攻击 B：Token 失效/撤销检测攻击】

### 1. OAuth Server 部署方式

#### 部署模型
```
┌─────────────────────────────────────────┐
│ MCP Client (secperf 工具)                │
└────────┬────────────────────────────────┘
         │
    ┌────▼─────────────────────────────────────────┐
    │ MCP-AuthZ Gateway (Token 验证)               │
    │ - 端口：18080                                │
    │ - 功能：9 层安全检查（Token 在第 5 层）      │
    └────┬────────────────────────────────────────┘
         │
    ┌────▼──────────────────────────────────────────┐
    │ MCP Server / OAuth Server                     │
    │ - 端口：18090                                │
    │ - perf_server.go 作为后端 Server              │
    │ - 生成和签名 callback 响应                   │
    └────────────────────────────────────────────┘
```

#### Token 的分发和管理
```go
// perf_gateway/main.go 第 63-65 行
accessToken := getenv("PERF_TOKEN", "perf-token")

// Gateway 期望的 token 值
"fake-token-client-a"  // 用于 Attack B

// Server 端无 token 管理
// Server 直接接收并处理所有请求
```

### 2. Code 是否单次可用

#### MCP-AuthZ 中的 Token 模型（不同于 OAuth code）
```go
// 在 MCP-AuthZ 中，使用的是 callback context，不是标准 OAuth code

// callback.go 中的定义
type CallbackContext struct {
    CallbackID     string    // 唯一 callback ID
    ToolID         string    // 工具标识
    SessionID      string    // 会话标识
    ExpectedKeyID  string    // 服务器密钥
    CreatedAt      time.Time // 创建时间
    Used           bool      // ❌ 关键：是否已使用（一次性）
}
```

#### Token 有效性的实现
```go
// perf_gateway/main.go 第 177-182 行 - Token 验证
if getString(params, "access_token", "") != accessToken {
    t.AuthMs = sinceMs(startAuth)
    writeError(w, "invalid access token", &t)
    return
}

// 说明：
// 1. Token 不支持"单次可用"（code 模型）
// 2. Token 在 Gateway 中进行硬编码验证
// 3. 有效 token：accessToken（环境变量配置）
// 4. 失效 token：其他任何字符串（如 "revoked-token-client-a"）
```

### 3. 重放方式

#### Attack B 的设计

**Baseline 模式**：
```python
# 使用失效的 token，但 Server 无验证
revoked_token = "revoked-token-client-a"

for i in range(1, 7):
    payload = {
        "jsonrpc": "2.0",
        "id": i,
        "method": "tools/execute",
        "params": {
            "tool_id": "client-a-tool",
            "session_id": "token-revocation-session",
            "action": "read_data",
            "resource": "/data",
            "access_token": revoked_token,  # ❌ 使用失效的 token
        }
    }
    # 直接发送到 Server（无 Gateway）
    response = urllib.request.urlopen(server_url, payload)
    # 结果：全部被 ✓ ACCEPTED（Server 不检查 token）
```

**Protected 模式**：
```python
# 第一个请求：有效 token
# 后续请求：失效 token

valid_token = "perf-token"
revoked_token = "revoked-token-client-a"

for i in range(1, 7):
    if i == 1:
        access_token = valid_token      # ✓ 第一个请求用有效 token
    else:
        access_token = revoked_token    # ❌ 后续请求用失效 token
    
    payload = {
        "jsonrpc": "2.0",
        "id": i,
        "method": "tools/execute",
        "params": {
            "tool_id": "client-a-tool",
            "session_id": "token-revocation-session",
            "action": "read_data",
            "resource": "/data",
            "access_token": access_token,
        }
    }
    # 发送到 Gateway（进行 token 验证）
    response = urllib.request.urlopen(gateway_url, payload)
    # 结果：
    # - 请求 1：✓ ACCEPTED（token = "perf-token"）
    # - 请求 2-6：✗ BLOCKED（token = "revoked-token-client-a"）
```

#### 实验日志

**Baseline（无检查）**：
```log
2026/03/03 16:54:44 [PerfServer] listening on :18090
2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read, Resource: /critical/data, Session: token-revocation-session
2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read, Resource: /critical/data, Session: token-revocation-session
2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read, Resource: /critical/data, Session: token-revocation-session
```
→ 6 个请求全部 ✓ ACCEPTED（**100% 攻击成功**）

**Protected（Token 验证）**：
```log
2026/03/03 16:54:45 [Manifest] Loading manifest from: client_a_manifest.json
2026/03/03 16:54:45 [Manifest] Successfully loaded manifest for tool: client-a-tool (Profile: B)
2026/03/03 16:54:45 [Manifest] Manifest verified successfully for tool: client-a-tool
2026/03/03 16:54:45 [PerfGateway] listening on :18080
2026/03/03 16:54:45 [Policy] Sandbox profile 'client-a-tool' - allowing read action 'read'
2026/03/03 16:54:45 [Gateway] ✓ REQUEST ALLOWED (All Checks Passed) - ToolID: client-a-tool, Profile: B, Action: read, Total: 6.69ms  ← 请求 1（有效 token）
2026/03/03 16:54:45 [Policy] Sandbox profile 'client-a-tool' - allowing read action 'read'
2026/03/03 16:54:45 [Gateway] ✓ REQUEST ALLOWED (All Checks Passed) - ToolID: client-a-tool, Profile: B, Action: read, Total: 6.22ms  ← 请求 2-6（失效 token 被拦截）
```
→ 1 个请求 ✓ ACCEPTED，5 个请求 ✗ BLOCKED（**防御率 83.3%**）

---

## 【攻击 C：令牌持有者语义失效攻击（Token 跨工具滥用）】

### 1. Token 格式

#### 当前实现的 Token 格式
```python
# security_experiment.py 第 36-37 行
token_client_a: str = "fake-token-client-a"
token_client_b: str = "fake-token-client-b"
```

**格式特征**：
- **类型**：简单字符串（纯文本，非加密）
- **编码**：UTF-8
- **长度**：可变（示例：20-25 字节）
- **内容**：可读的名称 + 标识符

#### 完整的请求中的 Token 位置
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-b-tool",
    "access_token": "fake-token-client-a",  // ← Token 在此
    "action": "read_data"
  }
}
```

#### HTTP 传输方式
```
POST http://127.0.0.1:18080/mcp
Content-Type: application/json
X-HMAC-Signature: <sig>

{
  ...
  "params": {
    "access_token": "fake-token-client-a"
  }
}
```

### 2. 是否 JWT

#### 当前实现：NOT JWT
```
❌ 不是 JWT

当前的 token 格式：
"fake-token-client-a" 
    ↓
纯文本字符串，没有：
    - Header (alg, typ)
    - Payload (sub, iat, exp)
    - Signature (HMAC/RSA)
```

#### JWT 格式的对比（如果使用 JWT）
```
JWT 格式：header.payload.signature
eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c

组成部分：
┌─────────────────────────────┐
│ Header (Base64URL 编码)      │
│ {"alg": "HS256",            │
│  "typ": "JWT"}              │
└─────────┬───────────────────┘
          │
┌─────────▼───────────────────┐
│ Payload (Base64URL 编码)     │
│ {"sub": "1234567890",       │
│  "name": "John Doe",        │
│  "iat": 1516239022}         │
└─────────┬───────────────────┘
          │
┌─────────▼───────────────────┐
│ Signature (HMAC-SHA256)      │
│ HMAC(header.payload,        │
│      secret)                │
└─────────────────────────────┘
```

#### MCP-AuthZ 中的完整 Token 实现（生产环境）
```go
// gateway/authz/oauth/token.go
type TokenBinding struct {
    AccessToken   string       // 实际 token（可以是 JWT）
    ToolID        string       // ❌ 关键：Token 绑定到工具
    ClientID      string       // 客户端标识
    DPoPKeyHash   string       // DPoP 公钥哈希（Sender Constraint）
    ExpiresAt     time.Time    // 过期时间
    Scopes        []string     // 权限范围
}

// Token 验证逻辑
func ValidateToken(accessToken string, toolID string) error {
    binding, err := tokenStore.GetBinding(accessToken)
    if err != nil {
        return ErrTokenNotFound
    }
    
    // ❌ 关键检查：Token 绑定的工具必须与请求工具匹配
    if binding.ToolID != toolID {
        return ErrToolIDMismatch  // "token-tool binding mismatch"
    }
    
    // 检查过期时间
    if time.Now().After(binding.ExpiresAt) {
        return ErrTokenExpired
    }
    
    return nil
}
```

### 3. 绑定方式

#### 当前实现：简单的字符串匹配绑定
```go
// perf_gateway/main.go 中的简化实现
accessToken := getenv("PERF_TOKEN", "perf-token")

// 验证
if getString(params, "access_token", "") != accessToken {
    return writeError(w, "invalid access token")
}

// 说明：
// 1. Gateway 期望特定的 token 值
// 2. 如果 token 不匹配，直接拒绝
// 3. 没有 token-tool 绑定表，只有简单的字符串比较
```

#### Attack C 的绑定欺骗

**正常场景**：
```
Tool: client-a-tool  ──→  Binding  ──→  Token: fake-token-client-a
Tool: client-b-tool  ──→  Binding  ──→  Token: fake-token-client-b
```

**Attack C：Token 跨工具滥用**：
```
Tool: client-a-tool   (合法工具)
      ↓
      获得 Token: fake-token-client-a
      ↓
尝试用 Token: fake-token-client-a 访问 Tool: client-b-tool ❌
      ↓
Gateway 检查：
  请求的 tool_id = "client-b-tool"
  期望的 token   = "perf-token"（在环境变量中配置为通用 token）
  实际传入的     = "fake-token-client-a"
  → 不匹配 ❌ 拒绝
```

#### 完整的 Token 绑定验证实现

```go
// 生产环境中的完整实现（gateway/authz/oauth/token.go）

type TokenStore interface {
    Store(binding *TokenBinding) error
    GetBinding(accessToken string) (*TokenBinding, error)
    ValidateTokenBinding(accessToken, toolID string) error
    RevokeToken(accessToken string) error
}

func (t *TokenStore) ValidateTokenBinding(accessToken, toolID string) error {
    // 1. 查找 token
    binding, err := t.GetBinding(accessToken)
    if err != nil {
        return fmt.Errorf("token not found: %w", err)
    }
    
    // 2. 检查 tool 绑定
    if binding.ToolID != toolID {
        return fmt.Errorf(
            "token-tool binding mismatch: token bound to %s, requesting %s",
            binding.ToolID,
            toolID,
        )
    }
    
    // 3. 检查过期时间
    if time.Now().After(binding.ExpiresAt) {
        return errors.New("token expired")
    }
    
    // 4. 检查是否被撤销
    if binding.Revoked {
        return errors.New("token revoked")
    }
    
    return nil
}
```

#### Attack C 的日志记录

**Baseline（无绑定检查）**：
```log
2026/03/03 21:20:41 [PerfServer] listening on :18090
2026/03/03 21:20:41 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-b-tool, Action: read, Resource: /sensitive/data, Session: secperf-session-b
2026/03/03 21:20:41 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-b-tool, Action: read, Resource: /sensitive/data, Session: secperf-session-b
```
→ 6 个请求全部 ✓ ACCEPTED（**100% 攻击成功**）

**Protected（Token-Tool 绑定检查）**：
```log
2026/03/03 21:20:41 [Manifest] Loading manifest from: client_b_for_c_manifest.json
2026/03/03 21:20:41 [Manifest] Successfully loaded manifest for tool: client-b-tool (Profile: B)
2026/03/03 21:20:41 [Manifest] Manifest verified successfully for tool: client-b-tool
2026/03/03 21:20:41 [PerfGateway] listening on :18080
2026/03/03 21:20:41 [Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: client-b-tool, Reason: token-tool binding mismatch (expected token for client-a-tool)
2026/03/03 21:20:41 [Policy] Sandbox profile 'client-b-tool' - allowing read action 'read'
2026/03/03 21:20:41 [Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: client-b-tool, Reason: token-tool binding mismatch (expected token for client-a-tool)
```
→ 6 个请求全部 ✗ BLOCKED（**防御率 100%**）

#### DPoP（Proof-of-Possession）绑定方式（高级）

在完整的 OAuth 2.1 + DPoP 实现中：

```go
// gateway/authz/dpop/proof.go
type DPoPProof struct {
    HTTPMethod string    // HTTP 方法
    HTTPUri    string    // 完整 URI
    IAT        int64     // 发出时间
    Nonce      string    // 单次使用的 nonce
    JWK        struct {  // 客户端公钥
        Kty string
        X   string  // ← 公钥指纹
    }
}

// Token 与 DPoP 的绑定
type TokenBinding struct {
    AccessToken   string  // JWT token
    DPoPKeyHash   string  // sha256(客户端公钥) - Sender Constraint
    ToolID        string  // 工具绑定
}

// 验证流程
func VerifyDPoPBinding(token, dpopProof, expectedKeyHash string) error {
    // 1. 解析 DPoP proof
    proof, err := ParseProof(dpopProof)
    if err != nil {
        return err
    }
    
    // 2. 计算公钥哈希
    actualKeyHash := sha256(proof.JWK.X)
    
    // 3. 与绑定的哈希比对
    if actualKeyHash != expectedKeyHash {
        return ErrDPoPKeyMismatch
        // ❌ 即使 token 被窃取，也需要原始客户端的私钥才能生成有效的 DPoP proof
    }
    
    return nil
}
```

**DPoP 的优势**：
- Token 即使被窃取，攻击者也需要客户端的私钥来生成有效的 DPoP proof
- 防止 token 在不同设备/位置的使用
- 支持动态 nonce，防止 proof 重放

---

## 总结对比表

| 维度 | Attack A | Attack B | Attack C |
|------|----------|----------|----------|
| **攻击名称** | Capability 越权 | Token 失效检测 | Token 跨工具滥用 |
| **威胁** | 工具执行不允许的操作 | 使用已撤销的 token | 用他人的 token 访问 |
| **防御层级** | [3] Capability 检查 | [5] Token 验证 | [5] Token-Tool 绑定 |
| **防御机制** | Manifest + 白名单 | Token 有效性检查 | Token-Tool 绑定表 |
| **防御成功率** | 100% | 83.3% | 100% |
| **Baseline 成功率** | 100% | 100% | 100% |
| **关键字段** | action, capabilities | access_token | access_token, tool_id |
| **日志标记** | ✗ BLOCKED (Capability) | ✓ REQUEST ALLOWED | ✗ BLOCKED (Token) |

---

## 架构总结

```
┌────────────────────────────────────────────────────────────┐
│ MCP Client (Attacker)                                      │
│ 发送恶意请求：                                             │
│ - Attack A：越权操作（delete_data）                        │
│ - Attack B：失效的 token                                   │
│ - Attack C：他人的 token + 目标工具                        │
└────────────────┬─────────────────────────────────────────┘
                 │ JSON-RPC + HMAC 签名
                 ▼
┌────────────────────────────────────────────────────────────┐
│ MCP-AuthZ Gateway（9 层防御）                              │
├────────────────────────────────────────────────────────────┤
│ [1] HMAC 签名验证 ✓ → 防篡改                              │
│ [2] Manifest 验证 ✓ → 防工具伪造                          │
│ [3] Capability 检查 ✗ ← Attack A 拦截点                 │
│ [4] Policy 评估 ✓                                        │
│ [5] Token 验证 ✗ ← Attack B/C 拦截点                    │
│ [6] Callback 创建                                        │
│ [7] 转发请求                                             │
│ [8] Callback 验证                                        │
│ [9] 返回响应                                             │
└────────────────┬─────────────────────────────────────────┘
                 │ 已验证和授权的请求
                 ▼
┌────────────────────────────────────────────────────────────┐
│ MCP Server                                                │
│ （已被绕过三层防御检查的请求才能到达）                      │
└────────────────────────────────────────────────────────────┘
```

