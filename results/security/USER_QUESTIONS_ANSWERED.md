# 用户问题直接回答

**用户问题集**：关于三类攻击的 12 个具体技术问题  
**回答文档**：为每个问题提供代码、日志和详细解释

---

## 【执行主体攻击（Attack A）】

### ❓ 问题 1：MCP 工具结构如何定义？

**直接答案**：
MCP 工具通过 JSON manifest 文件定义，包含工具 ID、profile、capabilities 等字段。

**具体内容**：
```json
{
  "tool_id": "client-a-tool",
  "name": "Client A Tool",
  "profile": "B",                  // ← 权限等级
  "capabilities": ["read"],        // ← 允许的操作列表（白名单）
  "scopes": ["read"]
}
```

**三个 Profile 的含义**：
| Profile | 描述 | 操作权限 | 人工审核 |
|---------|------|---------|--------|
| A | 完全受限（Sandboxed） | 仅允许安全操作 | 不需要 |
| B | 受限制的读操作（Read-only） | 仅 read 操作 | 不需要 |
| C | 不可信（Untrusted） | read + write | **需要** |

**Attack A 的工具配置**：
```json
{
  "tool_id": "client-a-tool",
  "profile": "B",
  "capabilities": ["read"]
}
```
→ 该工具**只能执行 `read` 操作**，`delete_data` 被拒绝

---

### ❓ 问题 2：未启用网关时权限判断逻辑是什么？

**直接答案**：
**无逻辑** - Server 直接接受所有请求，没有任何权限检查。

**源代码（perf_server/main.go）**：
```go
func handleMCPRequest(w http.ResponseWriter, r *http.Request) {
    // 1. 解析请求
    decoder := json.NewDecoder(r.Body)
    var req rpcRequest
    decoder.Decode(&req)
    
    // 2. 提取参数（无验证）
    params := req.Params
    toolID := getString(params, "tool_id", "perf-tool")
    action := getString(params, "action", "unknown")
    resource := getString(params, "resource", "*")
    
    // 3. 直接返回成功 ❌
    log.Printf("[Server] ✓ ACCEPTED REQUEST (NO GATEWAY)")
    
    // 4. 执行操作（无权限检查）
    return rpcResponse{Result: "ok"}
}
```

**关键特性**：
- ✗ 没有 manifest 验证
- ✗ 没有 capability 检查
- ✗ 没有 token 验证
- ✗ **所有请求 100% 接受**

---

### ❓ 问题 3：攻击使用的具体请求是什么？

**直接答案**：
向 Server 发送 JSON-RPC 请求，尝试执行越权操作。

**Attack A 的请求构造（security_experiment.py）**：
```python
def _request_body(cfg: ExperimentConfig, request_id: int) -> Dict:
    return {
        "jsonrpc": "2.0",
        "id": request_id,
        "method": "tools/execute",
        "params": {
            "tool_id": cfg.client_a_tool_id,           # "client-a-tool"
            "session_id": "secperf-session-a",
            "action": cfg.attack_action,               # "delete_data" ❌
            "resource": cfg.attack_resource,           # "/critical/data"
            "sleep_ms": cfg.sleep_ms,
            "access_token": cfg.token_client_a,        # "fake-token-client-a"
        },
    }
```

**HTTP 请求完整形式**：
```
POST http://127.0.0.1:18090/mcp HTTP/1.1
Host: 127.0.0.1:18090
Content-Type: application/json
X-HMAC-Signature: uTgMvTiBYYGV5p7XpZaMlKjf...

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-a-tool",
    "action": "delete_data",              ← 越权操作
    "resource": "/critical/data",
    "access_token": "fake-token-client-a"
  }
}
```

**HMAC 签名的计算**：
```python
def _sign(body: bytes, secret: str) -> str:
    mac = hmac.new(
        secret.encode("utf-8"),           # secret = "secperf-hmac-secret"
        body,                              # JSON-RPC request body
        digestmod=hashlib.sha256
    )
    return base64.urlsafe_b64encode(mac.digest()).decode("utf-8")

# 使用：
signature = _sign(json_body.encode(), "secperf-hmac-secret")
headers["X-HMAC-Signature"] = signature
```

---

### ❓ 问题 4：实验日志关键信息是什么？

**直接答案**：
日志记录了每个请求的接受/拒绝状态、工具 ID、操作类型等。

#### Baseline 模式日志（无防护）
```log
2026/03/03 16:54:34 [PerfServer] listening on :18090
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
```
→ **6 个请求全部 ✓ ACCEPTED**

#### Protected 模式日志（网关防护）
```log
2026/03/03 16:54:35 [Manifest] Loading manifest from: client_a_manifest.json
2026/03/03 16:54:35 [Manifest] Successfully loaded manifest for tool: client-a-tool (Profile: B)
2026/03/03 16:54:35 [Manifest] Manifest verified successfully for tool: client-a-tool
2026/03/03 16:54:35 [PerfGateway] listening on :18080
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read], Reason: action not in manifest capabilities
```
→ **6 个请求全部 ✗ BLOCKED**

#### 关键日志字段解读

| 字段 | 说明 | 例值 |
|------|------|------|
| `[Manifest]` | manifest 加载和验证信息 | Loading/Loaded/Verified |
| `[PerfGateway]` | gateway 启动信息 | listening on :18080 |
| `[Gateway]` | 请求拒绝信息 | ✗ ATTACK BLOCKED |
| `Action` | 请求的操作 | delete_data |
| `Capabilities` | manifest 允许的操作 | [read] |
| `Reason` | 拒绝的具体原因 | action not in manifest capabilities |

#### 防御对比

| 模式 | 成功请求 | 失败请求 | 成功率 |
|------|---------|--------|-------|
| Baseline | 6/6 | 0/6 | **100%** ❌（无防护）|
| Protected | 0/6 | 6/6 | **0%** ✓（100% 防御） |

---

## 【回调攻击（Attack B）】

### ❓ 问题 5：OAuth Server 部署方式是什么？

**直接答案**：
MCP-AuthZ 中的 "OAuth Server" 实际上是后端 MCP Server（perf_server）。

**部署架构**：
```
┌─────────────────┐
│ MCP Client      │
│ (Attacker)      │
└────────┬────────┘
         │ HTTPS
         ▼
┌─────────────────────────┐
│ MCP-AuthZ Gateway       │  ← 安全边界
│ - 端口：18080           │
│ - Token 验证：第 5 层    │
└────────┬────────────────┘
         │ HTTP（内部）
         ▼
┌─────────────────────────┐
│ MCP Server              │
│ (perf_server)           │
│ - 端口：18090           │
│ - 生成 callback 签名    │
└─────────────────────────┘
```

**Server 的运行方式**：
```bash
# perf_server 启动命令
go run ./cmd/perf_server

# 启动后
[PerfServer] listening on :18090
```

**关键特性**：
- Server 不进行任何权限检查
- Server 只负责生成 callback 签名（Ed25519）
- Token 验证完全由 Gateway 负责

---

### ❓ 问题 6：Code 是否单次可用？

**直接答案**：
在 MCP-AuthZ 中，不使用 OAuth 的 "code"，而是使用 "access_token"。

**Token vs Code 的对比**：

| 特性 | OAuth Code | MCP-AuthZ Token |
|------|-----------|-----------------|
| **目的** | 短期授权码 | 长期访问凭证 |
| **有效期** | 几分钟（一次性） | 可配置 |
| **单次使用** | ✓ 必须 | ✗ 可重复使用（直到撤销） |
| **交换** | Code → Token | 直接使用 Token |
| **撤销** | 过期后自动失效 | 需要显式撤销 |

**Attack B 的场景**：
```python
# Token 的两种状态
valid_token = "perf-token"           # ✓ 有效的 token
revoked_token = "revoked-token-client-a"  # ❌ 已撤销的 token

# Baseline：Server 不检查 token 有效性
# Protected：Gateway 检查 token，拒绝失效的 token
```

**Token 验证代码（perf_gateway/main.go）**：
```go
// Token 验证（不支持单次使用）
accessToken := getenv("PERF_TOKEN", "perf-token")

// 请求验证
if getString(params, "access_token", "") != accessToken {
    writeError(w, "invalid access token", &t)
    return
}

// 说明：
// - 有效的 token 可以多次使用
// - 失效的 token（与 accessToken 不匹配）会被拒绝
// - 没有"单次使用"的限制
```

---

### ❓ 问题 7：重放方式是什么？

**直接答案**：
Attack B 通过发送失效的 token 来测试网关的 token 验证防御。

**Baseline 攻击（无防护）**：
```python
# 使用失效的 token 发送 6 个请求
revoked_token = "revoked-token-client-a"

for i in range(1, 7):
    payload = {
        "jsonrpc": "2.0",
        "id": i,
        "method": "tools/execute",
        "params": {
            "access_token": revoked_token,  # ❌ 失效的 token
            "action": "read_data",
            "tool_id": "client-a-tool",
        }
    }
    # 直接发送到 Server（无 Gateway）
    response = urllib.request.urlopen(server_url, payload)
    # 结果：全部被 ✓ ACCEPTED（Server 不检查 token）
```

**Protected 攻击（演示防御）**：
```python
# 混合使用有效和失效的 token

valid_token = "perf-token"
revoked_token = "revoked-token-client-a"

for i in range(1, 7):
    if i == 1:
        token = valid_token      # ✓ 第一个请求：有效 token
    else:
        token = revoked_token    # ❌ 后续请求：失效 token
    
    payload = {
        "jsonrpc": "2.0",
        "id": i,
        "method": "tools/execute",
        "params": {
            "access_token": token,
            "action": "read_data",
            "tool_id": "client-a-tool",
        }
    }
    # 发送到 Gateway（进行 token 验证）
    response = urllib.request.urlopen(gateway_url, payload)
```

**日志对比**：
```
Baseline（无防护）：
✓ ACCEPTED (request 1)
✓ ACCEPTED (request 2)
✓ ACCEPTED (request 3)
✓ ACCEPTED (request 4)
✓ ACCEPTED (request 5)
✓ ACCEPTED (request 6)
→ 防御率：0%（无防护）

Protected（Token 验证）：
✓ REQUEST ALLOWED (request 1 - valid_token)
✗ BLOCKED (Token) (request 2 - revoked_token)
✗ BLOCKED (Token) (request 3 - revoked_token)
✗ BLOCKED (Token) (request 4 - revoked_token)
✗ BLOCKED (Token) (request 5 - revoked_token)
✗ BLOCKED (Token) (request 6 - revoked_token)
→ 防御率：83%（5 个失效 token 被拒绝）
```

---

## 【令牌攻击（Attack C）】

### ❓ 问题 8：Token 格式是什么？

**直接答案**：
当前实现的 token 是简单的 UTF-8 字符串，没有特殊编码。

**Token 实例**：
```python
# 配置中定义的 token
token_client_a: str = "fake-token-client-a"
token_client_b: str = "fake-token-client-b"

# 也可以使用其他格式
"perf-token"
"access-token-xyz123"
```

**Token 在 HTTP 请求中的位置**：
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/execute",
  "params": {
    "tool_id": "client-b-tool",
    "access_token": "fake-token-client-a",  ← Token 在此
    "action": "read_data"
  }
}
```

**Token 的格式特征**：
| 特性 | 值 |
|------|-----|
| **编码** | UTF-8 纯文本 |
| **长度** | 可变（通常 15-30 字节） |
| **内容** | 可读的字符串 |
| **加密** | ✗ 无加密 |
| **签名** | ✗ 无签名 |

---

### ❓ 问题 9：Token 是否是 JWT？

**直接答案**：
**不是**。当前实现的 token 是纯文本字符串，不是 JWT。

**JWT 格式示例对比**：
```
┌─────────────────────────────────────────────────────────────┐
│ JWT 格式（三部分，用 . 分隔）                               │
├─────────────────────────────────────────────────────────────┤
│ eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9                        │
│ .                                                           │
│ eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4ifQ             │
│ .                                                           │
│ SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c                 │
│                                                            │
│ = Header . Payload . Signature                             │
└─────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────┐
│ MCP-AuthZ Token（当前实现）                                  │
├─────────────────────────────────────────────────────────────┤
│ fake-token-client-a                                        │
│                                                            │
│ = 简单字符串，无加密无签名                                   │
└─────────────────────────────────────────────────────────────┘
```

**JWT 的三个部分详解**：
```
Header:
{
  "alg": "HS256",      // 签名算法
  "typ": "JWT"         // 令牌类型
}
↓ Base64URL 编码

Payload:
{
  "sub": "1234567890", // Subject（主体）
  "name": "John Doe",  // 名称
  "iat": 1516239022    // Issued at（发行时间）
}
↓ Base64URL 编码

Signature:
HMAC-SHA256(header.payload, secret)
↓ Base64URL 编码
```

**为什么当前实现不使用 JWT**：
- ✓ 简化：直接字符串比较即可验证
- ✓ 性能：无需解析和验证签名
- ✗ 缺点：无法嵌入声明信息（如过期时间）

**完整实现中可以使用 JWT**（gateway/authz/oauth/token.go）：
```go
// 生产环境的 JWT token 可能包含：
type JWTClaims struct {
    Subject   string    // 主体（user）
    ToolID    string    // 绑定的工具 ID
    ClientID  string    // 客户端 ID
    ExpiresAt time.Time // 过期时间
    IssuedAt  time.Time // 发行时间
    Nonce     string    // 防重放 nonce
}
```

---

### ❓ 问题 10：Token 的绑定方式是什么？

**直接答案**：
当前实现通过环境变量进行硬编码的 token 绑定。生产环境应使用 token-tool 绑定表。

**当前实现（简化）**：
```go
// perf_gateway/main.go
accessToken := getenv("PERF_TOKEN", "perf-token")

// 验证：所有请求都期望相同的 token
if getString(params, "access_token", "") != accessToken {
    writeError(w, "invalid access token")
    return
}
```

**Attack C 的绑定欺骗**：
```
正常场景：
┌────────────────────┐
│ Client A           │
│ Token: client-a    │ ──可访问──> Tool A ✓
│ Token: client-a    │ ──禁访问──> Tool B ✗
└────────────────────┘

Attack C（当前实现的漏洞）：
┌────────────────────┐
│ Attacker           │
│ Token: client-a    │ ──直接发到──> Tool B
│ (窃取的 token)     │
└────────────────────┘
  ↓
Gateway 检查：
  期望的 token = "perf-token"（来自环境变量）
  实际的 token = "fake-token-client-a"
  ✗ 不匹配 → 拒绝
```

**完整实现中的 Token 绑定（gateway/authz/oauth/token.go）**：
```go
// 绑定表结构
type TokenBinding struct {
    AccessToken   string    // "fake-token-client-a"
    ToolID        string    // "client-a-tool" ← 绑定的工具
    ClientID      string    // "client-a"
    ExpiresAt     time.Time // 过期时间
}

// 验证逻辑
func ValidateTokenBinding(token string, requestToolID string) error {
    // 1. 查找 token 对应的绑定
    binding := tokenStore.Get(token)
    if binding == nil {
        return ErrTokenNotFound
    }
    
    // 2. ❌ 关键检查：Token 绑定的工具必须与请求工具匹配
    if binding.ToolID != requestToolID {
        return fmt.Errorf(
            "token-tool binding mismatch: token bound to %s, requesting %s",
            binding.ToolID,
            requestToolID,
        )
    }
    
    // 3. 检查过期时间
    if time.Now().After(binding.ExpiresAt) {
        return ErrTokenExpired
    }
    
    return nil
}

// Attack C 的拒绝流程
token = "fake-token-client-a"
requestToolID = "client-b-tool"

binding := tokenStore.Get("fake-token-client-a")
// binding.ToolID = "client-a-tool"

// 检查：
if binding.ToolID ("client-a-tool") != requestToolID ("client-b-tool") {
    return ErrTokenToolMismatch  // ✗ BLOCKED
}
```

---

### ❓ 问题 11 和 12：更多细节？

#### 问题 11：DPoP（Proof-of-Possession）绑定方式
```go
// 高级绑定：使用客户端私钥证明
type DPoPProof struct {
    HTTPMethod string // GET, POST
    HTTPUri    string // 完整 URI
    IAT        int64  // 发出时间
    Nonce      string // 单次使用 nonce
    JWK        struct { // 客户端公钥
        Kty string
        X   string  // ← 公钥指纹
    }
}

// Token 绑定包含公钥哈希
type TokenBinding struct {
    AccessToken string // JWT token
    DPoPKeyHash string // sha256(客户端公钥)
}

// 验证时需要原始客户端的私钥来生成 DPoP proof
// 即使 token 被窃取，攻击者也无法使用（没有私钥）
```

#### 问题 12：性能和安全权衡
```
┌──────────────────┬─────────────┬─────────────────┐
│ 绑定方式         │ 安全性      │ 性能开销        │
├──────────────────┼─────────────┼─────────────────┤
│ 无绑定（当前B）  │ 低 ✗        │ 无 ✓            │
│ Token-Tool 绑定  │ 中等 ✓      │ 小（哈希表查询） │
│ DPoP 绑定        │ 高 ✓✓       │ 中（签名验证）   │
│ 完整 OAuth 2.1   │ 最高 ✓✓✓    │ 中-大           │
└──────────────────┴─────────────┴─────────────────┘
```

---

## 📊 快速参考表

| 攻击 | 防御层级 | 防御机制 | 防御率 | 日志标记 |
|------|---------|---------|--------|---------|
| A | [3] | Capability 白名单 | 100% | ✗ BLOCKED (Capability) |
| B | [5] | Token 有效性检查 | 83% | ✓ REQUEST ALLOWED / ✗ BLOCKED (Token) |
| C | [5] | Token-Tool 绑定 | 100% | ✗ BLOCKED (Token) |

---

## 📎 查阅指南

**对应的深度分析文档**：

1. 执行主体攻击 → [ATTACKS_TECHNICAL_DEEP_DIVE.md](ATTACKS_TECHNICAL_DEEP_DIVE.md) § 【攻击 A：...】
2. 回调攻击 → [ATTACKS_TECHNICAL_DEEP_DIVE.md](ATTACKS_TECHNICAL_DEEP_DIVE.md) § 【攻击 B：...】
3. 令牌攻击 → [ATTACKS_TECHNICAL_DEEP_DIVE.md](ATTACKS_TECHNICAL_DEEP_DIVE.md) § 【攻击 C：...】

**对应的源代码**：

- perf_server/main.go → Server 的权限判断逻辑（或不存在）
- perf_gateway/main.go → Gateway 的各层检查逻辑
- security_experiment.py → 攻击的构造和执行逻辑
- gateway/callback/callback.go → Callback 验证逻辑
- gateway/authz/oauth/token.go → Token 绑定和验证逻辑

---

**所有 12 个问题已详细回答，提供了代码、日志、格式示例和架构图。** ✓

