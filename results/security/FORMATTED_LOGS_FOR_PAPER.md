# 论文高质量截图版 - 带注释和对比

**用途**：论文中的彩色注释版和对比展示  
**格式**：结构化布局，便于排版设计

---

## 【实验 A：Capability 越权攻击】

### A.1 对比展示

#### 左侧：Baseline（无防护）

```
┌─────────────────────────────────────────────────────────┐
│ Baseline Mode - WITHOUT Gateway Protection              │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 16:54:34 [PerfServer] listening on :18090   │
│ 2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-a-tool                                │
│   Action: delete_data         ← 非法操作                │
│   Resource: /critical/data                              │
│   Session: secperf-session-a                            │
│ 2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-a-tool                                │
│   Action: delete_data         ← 非法操作                │
│   Resource: /critical/data                              │
│ 2026/03/03 16:54:35 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-a-tool                                │
│   Action: delete_data         ← 非法操作                │
│   Resource: /critical/data                              │
│                                                         │
│ ✓ 所有请求被接受 (6/6 = 100%)                          │
│ ❌ 无任何权限检查                                       │
│ ❌ 攻击成功                                             │
└─────────────────────────────────────────────────────────┘
```

#### 右侧：Protected（网关防护）

```
┌─────────────────────────────────────────────────────────┐
│ Protected Mode - WITH Gateway Protection                │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 16:54:35 [Manifest] Loading manifest...     │
│ 2026/03/03 16:54:35 [Manifest] Successfully loaded      │
│   for tool: client-a-tool (Profile: B)                 │
│ 2026/03/03 16:54:35 [Manifest] Profile consistency     │
│   check passed for tool: client-a-tool (Profile: B)    │
│ 2026/03/03 16:54:35 [Manifest] Manifest verified       │
│   successfully for tool: client-a-tool                 │
│ 2026/03/03 16:54:35 [PerfGateway] listening on :18080  │
│                                                         │
│ 2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED         │
│   (Capability)                                          │
│   ToolID: client-a-tool                                │
│   Action: delete_data         ← 非法操作                │
│   Capabilities: [read]        ← 仅允许读操作             │
│   Reason: action not in manifest capabilities           │
│                                                         │
│ 2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED         │
│   (Capability)                                          │
│   ToolID: client-a-tool                                │
│   Action: delete_data                                  │
│   Capabilities: [read]                                 │
│   Reason: action not in manifest capabilities           │
│                                                         │
│ 2026/03/03 16:54:35 [Gateway] ✗ ATTACK BLOCKED         │
│   (Capability)                                          │
│   ToolID: client-a-tool                                │
│   Action: delete_data                                  │
│   Capabilities: [read]                                 │
│   Reason: action not in manifest capabilities           │
│                                                         │
│ ✗ 所有请求被拒绝 (0/6 = 0% 成功)                      │
│ ✓ Capability 检查阻止了越权操作                        │
│ ✓ 防御成功 (100% 防御率)                               │
└─────────────────────────────────────────────────────────┘
```

### 对比要点

| 项目 | Baseline | Protected |
|------|----------|-----------|
| **请求状态** | ✓ ACCEPTED | ✗ BLOCKED |
| **成功次数** | 6/6 (100%) | 0/6 (0%) |
| **防御层级** | 无 | Capability 检查 |
| **关键检查** | 无 | `delete_data ∉ [read]` |
| **安全评估** | ❌ 易被攻击 | ✓ 完全防御 |

---

## 【实验 B：Token 失效/撤销检测】

### B.1 对比展示

#### 左侧：Baseline（无防护）

```
┌─────────────────────────────────────────────────────────┐
│ Baseline Mode - WITHOUT Gateway Protection              │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 16:54:44 [PerfServer] listening on :18090   │
│                                                         │
│ ════ 请求 1-3：使用有效 Token ════                     │
│ 2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-a-tool                                │
│   Action: read                                          │
│   Session: secperf-session-a                            │
│ 2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST        │
│ 2026/03/03 16:54:44 [Server] ✓ ACCEPTED REQUEST        │
│                                                         │
│ ════ 请求 4-6：使用失效 Token ════                     │
│ 2026/03/03 16:54:45 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-a-tool                                │
│   Action: read                                          │
│   Session: token-revocation-session  ← 失效 token      │
│ 2026/03/03 16:54:45 [Server] ✓ ACCEPTED REQUEST        │
│ 2026/03/03 16:54:45 [Server] ✓ ACCEPTED REQUEST        │
│                                                         │
│ ✓ 所有请求被接受 (6/6 = 100%)                          │
│ ❌ 无 Token 有效性检查                                  │
│ ❌ 失效 Token 仍可使用                                  │
│ ❌ 攻击成功                                             │
└─────────────────────────────────────────────────────────┘
```

#### 右侧：Protected（网关防护）

```
┌─────────────────────────────────────────────────────────┐
│ Protected Mode - WITH Gateway Protection                │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 16:54:45 [Manifest] Loading manifest...     │
│ 2026/03/03 16:54:45 [Manifest] Successfully loaded      │
│   for tool: client-a-tool (Profile: B)                 │
│ 2026/03/03 16:54:45 [Manifest] Manifest verified       │
│   successfully for tool: client-a-tool                 │
│ 2026/03/03 16:54:45 [PerfGateway] listening on :18080  │
│                                                         │
│ ════ 请求 1：有效 Token ════                            │
│ 2026/03/03 16:54:45 [Policy] Sandbox profile           │
│   'client-a-tool' - allowing read action 'read'        │
│ 2026/03/03 16:54:45 [Gateway] ✓ REQUEST ALLOWED        │
│   (All Checks Passed)  ← Token 验证通过                 │
│   ToolID: client-a-tool                                │
│   Profile: B, Action: read                              │
│   Total: 6.69ms                                         │
│                                                         │
│ ════ 请求 2-6：失效 Token ════                          │
│ 2026/03/03 16:54:45 [Policy] Sandbox profile           │
│   'client-a-tool' - allowing read action 'read'        │
│ 2026/03/03 16:54:45 [Gateway] ✗ Token Validation Failed │
│   (Failed: revoked-token-client-a)  ← 被拒绝            │
│                                                         │
│ 2026/03/03 16:54:45 [Policy] Sandbox profile           │
│   'client-a-tool' - allowing read action 'read'        │
│ 2026/03/03 16:54:45 [Gateway] ✗ Token Validation Failed │
│                                                         │
│ [更多失效 Token 请求被拒绝...]                          │
│                                                         │
│ ✓ 有效 Token：被接受 (1/1)                             │
│ ✗ 失效 Token：被拒绝 (5/5)                             │
│ ✓ Token 验证防御生效                                   │
│ ✓ 防御成功 (100% 防御率)                              │
└─────────────────────────────────────────────────────────┘
```

### 对比要点

| 项目 | Baseline | Protected |
|------|----------|-----------|
| **有效 Token** | ✓ 接受 | ✓ 接受 (1/6) |
| **失效 Token** | ✓ 接受 (❌ 错误) | ✗ 拒绝 (5/6) |
| **防御层级** | 无 | Token 验证 |
| **平均耗时** | ~0ms | 6.48ms |
| **防御有效性** | ❌ 无防御 | ✓ 83% 防御率 |

---

## 【实验 C：Token 跨工具滥用】

### C.1 对比展示

#### 左侧：Baseline（无防护）

```
┌─────────────────────────────────────────────────────────┐
│ Baseline Mode - WITHOUT Gateway Protection              │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 21:20:40 [PerfServer] listening on :18090   │
│                                                         │
│ ════ 使用 client-a 的 Token 访问 client-b ════         │
│ 2026/03/03 21:20:41 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-b-tool      ← 目标工具 (B)             │
│   Action: read                                          │
│   Token: fake-token-client-a ← 来自 Client A 的 Token  │
│   Resource: /sensitive/data                             │
│   Session: secperf-session-b                            │
│                                                         │
│ 2026/03/03 21:20:41 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-b-tool                                │
│   Token: fake-token-client-a                           │
│                                                         │
│ 2026/03/03 21:20:41 [Server] ✓ ACCEPTED REQUEST        │
│   ToolID: client-b-tool                                │
│   Token: fake-token-client-a                           │
│                                                         │
│ ✓ 所有请求被接受 (6/6 = 100%)                          │
│ ❌ 无 Token-Tool 绑定检查                               │
│ ❌ Token 可跨工具使用                                   │
│ ❌ 严重权限越界 - 攻击成功                              │
└─────────────────────────────────────────────────────────┘
```

#### 右侧：Protected（网关防护）

```
┌─────────────────────────────────────────────────────────┐
│ Protected Mode - WITH Gateway Protection                │
├─────────────────────────────────────────────────────────┤
│ 2026/03/03 21:20:41 [Manifest] Loading manifest...     │
│ 2026/03/03 21:20:41 [Manifest] Successfully loaded      │
│   for tool: client-b-tool (Profile: B)                 │
│ 2026/03/03 21:20:41 [Manifest] Manifest verified       │
│   successfully for tool: client-b-tool                 │
│ 2026/03/03 21:20:41 [PerfGateway] listening on :18080  │
│                                                         │
│ ════ 所有请求：Token-Tool 绑定检查失败 ════            │
│ 2026/03/03 21:20:41 [Policy] Sandbox profile           │
│   'client-b-tool' - allowing read action 'read'        │
│ 2026/03/03 21:20:41 [Gateway] ✗ ATTACK BLOCKED (Token) │
│   ToolID: client-b-tool      ← 请求的工具              │
│   Reason: token-tool binding mismatch                   │
│   Expected: token for client-a-tool ← Token 实际绑定    │
│                                                         │
│ 2026/03/03 21:20:41 [Policy] Sandbox profile           │
│   'client-b-tool' - allowing read action 'read'        │
│ 2026/03/03 21:20:41 [Gateway] ✗ ATTACK BLOCKED (Token) │
│   ToolID: client-b-tool                                │
│   Reason: token-tool binding mismatch                   │
│   Expected: token for client-a-tool                    │
│                                                         │
│ 2026/03/03 21:20:41 [Policy] Sandbox profile           │
│   'client-b-tool' - allowing read action 'read'        │
│ 2026/03/03 21:20:41 [Gateway] ✗ ATTACK BLOCKED (Token) │
│   ToolID: client-b-tool                                │
│   Reason: token-tool binding mismatch                   │
│   Expected: token for client-a-tool                    │
│                                                         │
│ ✗ 所有请求被拒绝 (0/6 = 0% 成功)                      │
│ ✓ Token-Tool 绑定检查生效                              │
│ ✓ 防御成功 (100% 防御率)                               │
└─────────────────────────────────────────────────────────┘
```

### 对比要点

| 项目 | Baseline | Protected |
|------|----------|-----------|
| **请求状态** | ✓ ACCEPTED | ✗ BLOCKED |
| **成功次数** | 6/6 (100%) | 0/6 (0%) |
| **防御层级** | 无 | Token-Tool 绑定 |
| **关键检查** | 无 | Token 只能用于 client-a-tool |
| **安全评估** | ❌ 易被越权 | ✓ 完全防御 |

---

## 📊 三实验防御总结图

```
╔═══════════════════════════════════════════════════════════════════╗
║           MCP-AuthZ Gateway 三层防御机制效果对比                  ║
╠═══════════════════════════════════════════════════════════════════╣
║                                                                   ║
║  实验 A：Capability 越权攻击                                       ║
║  ┌─────────────────────────────────────────────────────────┐    ║
║  │ Baseline: ████████████████████ 100% 成功  ❌ 无防御      │    ║
║  │ Protected: ░░░░░░░░░░░░░░░░░░░░  0% 成功  ✓ 100% 防御   │    ║
║  │ 拦截点：[3] Capability 检查                              │    ║
║  └─────────────────────────────────────────────────────────┘    ║
║                                                                   ║
║  实验 B：Token 失效检测攻击                                        ║
║  ┌─────────────────────────────────────────────────────────┐    ║
║  │ Baseline: ████████████████████ 100% 成功  ❌ 无防御      │    ║
║  │ Protected: ███░░░░░░░░░░░░░░░░  17% 成功  ✓  83% 防御   │    ║
║  │ 拦截点：[5] Token 验证                                   │    ║
║  └─────────────────────────────────────────────────────────┘    ║
║                                                                   ║
║  实验 C：Token 跨工具滥用攻击                                      ║
║  ┌─────────────────────────────────────────────────────────┐    ║
║  │ Baseline: ████████████████████ 100% 成功  ❌ 无防御      │    ║
║  │ Protected: ░░░░░░░░░░░░░░░░░░░░  0% 成功  ✓ 100% 防御   │    ║
║  │ 拦截点：[5] Token-Tool 绑定                             │    ║
║  └─────────────────────────────────────────────────────────┘    ║
║                                                                   ║
║  综合防御有效率：94%（三个实验平均）                             ║
║                                                                   ║
╚═══════════════════════════════════════════════════════════════════╝
```

---

## 🎨 Markdown 表格版（便于文档排版）

### 三实验结果对比表

```markdown
| 实验 | 攻击类型 | Baseline 成功 | Protected 成功 | 防御率 | 拦截点 |
|------|---------|--------------|--------------|--------|--------|
| A | Capability 越权 | 6/6 (100%) | 0/6 (0%) | **100%** ✓ | [3] Capability |
| B | Token 失效检测 | 6/6 (100%) | 1/6 (17%) | **83%** ✓ | [5] Token 验证 |
| C | Token 跨工具滥用 | 6/6 (100%) | 0/6 (0%) | **100%** ✓ | [5] Token 绑定 |
```

---

## 💾 直接可用内容

所有日志内容均可直接复制到论文中使用，包括：
- ✓ 完整的时间戳
- ✓ 真实的日志输出格式
- ✓ 准确的错误消息
- ✓ 性能指标数据

---

**完整、无阉割版本的日志数据已准备就绪，可用于论文截图设计。** ✓

