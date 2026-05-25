# MCP-AuthZ 系统 - 论文附录代码建议

## 📋 建议概述

根据系统架构和核心功能，建议在论文附录中包含以下 **7 个关键代码模块**，这些代码最能说明系统的核心设计和创新点。

---

## 🎯 推荐代码清单

### 1️⃣ **Gateway 核心请求处理** ⭐⭐⭐
**文件**: `gateway/gateway/gateway.go`  
**行号**: 1-150 (初始化和请求处理入口)  
**为什么重要**:
- 展示 MCP-AuthZ 相比原始 MCP 的**关键安全边界**
- 说明网关如何拦截所有请求并做授权决策
- 体现三层架构：Transport → Gateway → Policy

**核心代码块**:
```go
// Gateway 的统一请求入口 (HandleRequest 方法)
// 展示：
// 1. 从请求中提取工具信息
// 2. 查询 Manifest Store
// 3. 调用 PolicyEngine 做决策
// 4. 返回 ALLOW/DENY 决策
```

**分量**: ~50 行

---

### 2️⃣ **策略引擎 - 分级授权决策** ⭐⭐⭐
**文件**: `gateway/policy/policy.go`  
**行号**: 1-150 (PolicyEngine 结构和 Evaluate 方法)  
**为什么重要**:
- 展示基于 Profile (A/B/C) 的**分级授权策略**
- 说明 MCP-AuthZ 如何实现细粒度访问控制
- 对比原始 MCP（无授权控制）

**核心代码块**:
```go
// AuthorizationRequest 和 AuthorizationDecision 结构
// Evaluate 方法展示：
// 1. Profile 标准化
// 2. 根据 Profile 执行不同授权逻辑
// 3. 返回 ALLOW/DENY/HITL 决策
```

**分量**: ~80 行

---

### 3️⃣ **请求字段扩展 - 安全增强** ⭐⭐⭐
**文件**: `gateway/proxy/client.go`  
**行号**: 1-50 (MCPServerClient 结构) + 140-180 (enhanceRequest 方法)  
**为什么重要**:
- 展示核心创新：**auth 和 mcp_authz 字段的添加**
- 说明如何在 JSON-RPC 请求中注入安全信息
- 体现协议兼容性设计

**核心代码块**:
```go
// MCPServerClient 结构的初始化
// enhanceRequest 方法展示：
// 1. 克隆原始请求
// 2. 添加 auth 字段 (token + dpop_proof)
// 3. 添加 mcp_authz 字段 (signature + gateway_id + scopes)
// 4. 保持原始字段完全不变
```

**分量**: ~60 行

---

### 4️⃣ **OAuth 2.1 + DPoP 授权引擎** ⭐⭐
**文件**: `gateway/authz/authz.go`  
**行号**: 1-100 (AuthorizationEngine 结构初始化)  
**为什么重要**:
- 展示 OAuth 2.1 + DPoP 的集成
- 说明如何使用 DPoP 绑定 token
- 体现"受控能力凭证"概念

**核心代码块**:
```go
// ProtectedRequestContext 结构
// AuthorizationEngine 初始化：
// 1. OAuth Client 创建
// 2. Token Store 初始化
// 3. DPoP KeyPair 生成
// 4. DPoP Verifier 创建
```

**分量**: ~50 行

---

### 5️⃣ **Manifest 工具认证** ⭐⭐
**文件**: `gateway/manifest/manifest.go`  
**行号**: 1-80 (ManifestVerifier 和 Manifest 结构)  
**为什么重要**:
- 展示工具身份验证机制
- 说明如何防止工具身份伪造
- 体现 Profile 管理

**核心代码块**:
```go
// Manifest 结构：
// - ToolID, Profile, Capabilities
// - Publisher 信息和数字签名
// ManifestVerifier 的创建和缓存机制
```

**分量**: ~40 行

---

### 6️⃣ **DPoP 证明生成** ⭐⭐
**文件**: `gateway/authz/dpop/dpop.go`  
**行号**: 需要查看该文件  
**为什么重要**:
- 展示 DPoP 的具体实现
- 说明 Ed25519 签名机制
- 体现防重放和防盗用机制

**分量**: ~60-80 行

---

### 7️⃣ **审计日志记录** ⭐
**文件**: `gateway/audit/recorder.go`  
**行号**: 需要查看该文件  
**为什么重要**:
- 展示安全审计的实现
- 说明如何记录所有授权决策
- 体现安全可追溯性

**分量**: ~50-70 行

---

## 📊 代码总量估计

| 部分 | 行数 | 优先级 | 说明 |
|------|------|--------|------|
| Gateway 核心 | 50 | ⭐⭐⭐ | 必须 |
| 策略引擎 | 80 | ⭐⭐⭐ | 必须 |
| 请求扩展 | 60 | ⭐⭐⭐ | 必须 |
| OAuth + DPoP | 50 | ⭐⭐ | 强烈推荐 |
| Manifest | 40 | ⭐⭐ | 推荐 |
| DPoP 实现 | 70 | ⭐⭐ | 推荐 |
| 审计日志 | 60 | ⭐ | 可选 |
| **总计** | **~410** | | 核心 3 个~290 行 |

---

## 🎨 论文附录组织建议

### 附录 A: 网关核心架构（~150 行）
```
A.1 Gateway 请求处理入口
    └─ HandleRequest() 方法
    
A.2 授权决策引擎
    └─ PolicyEngine.Evaluate() 方法
    
A.3 Profile 策略规则
    └─ evaluateTrustedProfile/SandboxProfile/UntrustedProfile
```

### 附录 B: 协议扩展机制（~100 行）
```
B.1 请求字段增强
    └─ enhanceRequest() 方法
    
B.2 新增字段结构
    └─ auth 和 mcp_authz 字段定义
```

### 附录 C: 安全机制（~150 行）
```
C.1 OAuth 2.1 + DPoP 授权
    └─ AuthorizationEngine 初始化
    
C.2 DPoP 证明生成
    └─ GenerateDPoPProof() 方法
    
C.3 Manifest 工具认证
    └─ ManifestVerifier.LoadManifest()
    
C.4 审计日志
    └─ AuditRecorder 实现
```

---

## ✅ 各部分代码的核心说明文字

### 💡 Gateway 部分说明
**说明**：此处是 MCP-AuthZ 相比原始 MCP 的**关键创新点**。原始 MCP 没有网关层，所有请求直接转发到后端服务器。MCP-AuthZ 在此处引入了安全边界，对每个请求执行授权检查，实现了从"无条件信任"到"零信任"的转变。

### 💡 策略引擎部分说明
**说明**：基于工具 Profile 的分级授权策略。将工具分为三个等级（A/B/C，即 Trusted/Sandbox/Untrusted），对不同等级的工具应用不同的访问控制规则。这体现了"最小权限原则"在 MCP 安全中的应用。

### 💡 协议扩展部分说明
**说明**：为了在保持 MCP 协议兼容性的前提下增加安全信息，MCP-AuthZ 使用"字段扩展"而非"协议修改"的方案。添加了两个可选字段（auth 和 mcp_authz），既为授权提供了必要的上下文信息，又保证了与现有 MCP 系统的向后兼容性。

### 💡 OAuth 2.1 + DPoP 部分说明
**说明**：采用业界标准的 OAuth 2.1 框架和 DPoP（Demonstration of Proof-of-Possession）机制，实现了令牌持有证明。这防止了令牌被盗后被第三方滥用的风险。

---

## 📍 如何获取完整代码

### 方法 1: 直接从源文件复制
```bash
# 查看 Gateway 核心代码
cat gateway/gateway/gateway.go | head -150

# 查看策略引擎代码
cat gateway/policy/policy.go | head -150

# 查看请求扩展代码
cat gateway/proxy/client.go | sed -n '1,50p; 140,180p'
```

### 方法 2: 在 VS Code 中逐个查看并复制

### 方法 3: 导出为单个文件
可以创建一个 `appendix_code.md` 文件，集中放置所有代码片段。

---

## 🎯 最终建议

### 如果篇幅有限（只能选 3 个模块）
**必选**:
1. ✅ Gateway 核心（说明安全边界）
2. ✅ 策略引擎（说明授权决策）
3. ✅ 请求字段扩展（说明协议创新）

### 如果篇幅充足（选 5-7 个模块）
**推荐完整组合**:
1. ✅ Gateway 核心
2. ✅ 策略引擎
3. ✅ 请求字段扩展
4. ✅ OAuth 2.1 + DPoP
5. ✅ Manifest 认证
6. ✅ DPoP 实现（如果要强调密码学）
7. ⭕ 审计日志（可选）

---

## 📝 下一步

1. **确定论文篇幅**: 还有多少页可以放附录？
2. **选择优先级**: 3 个必选还是 5-7 个完整？
3. **需要我生成完整代码文件吗?** 我可以导出精选的代码片段到一个文件中

要我现在为你准备这些代码片段吗？
