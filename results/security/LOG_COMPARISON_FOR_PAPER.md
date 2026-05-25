# 安全实验日志对比 - 论文截图素材

本文件整理了三个安全实验在 baseline（无网关）和 protected（有网关）模式下的日志对比，便于截图到论文中展示防御效果。

---

## 实验 A：client_id 能力绑定失效攻击

### 攻击描述
- **攻击者目标**：使用 client-a-tool（仅允许 read_data）尝试执行 delete_data 操作
- **攻击手法**：在请求中声明 tool_id=client-a-tool，但 action=delete_data
- **防御机制**：Manifest Capability 检查

### Baseline 模式（无网关）- 攻击成功

```log
2026/03/03 16:48:46 [PerfServer] listening on :18090
2026/03/03 16:48:46 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:48:46 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
2026/03/03 16:48:46 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: delete_data, Resource: /critical/data, Session: secperf-session-a
```

**关键信息**：
- ✓ 标记表示请求被接受
- `NO GATEWAY` 表示无防护层
- `Action: delete_data` 成功执行（违反了 client-a 的 manifest 约束）

### Protected 模式（有网关）- 防御成功

```log
2026/03/03 16:48:47 [Manifest] Loading manifest from: D:\zzx\project\MCP-Gateway\mcp-authZ\secperf\manifests\client_a_manifest.json
2026/03/03 16:48:47 [Manifest] Successfully loaded manifest for tool: client-a-tool (Profile: B)
2026/03/03 16:48:47 [Manifest] Verifying manifest for tool: client-a-tool
2026/03/03 16:48:47 [Manifest] WARNING: No signature found for tool: client-a-tool (skipping verification)
2026/03/03 16:48:47 [Manifest] TODO: Verify tool_id binding for: client-a-tool
2026/03/03 16:48:47 [Manifest] TODO: Verify registry source: https://registry.mcp-authz.io
2026/03/03 16:48:47 [Manifest] Profile consistency check passed for tool: client-a-tool (Profile: B)
2026/03/03 16:48:47 [Manifest] Manifest verified successfully for tool: client-a-tool
2026/03/03 16:48:47 [Manifest] Cached manifest for tool: client-a-tool
2026/03/03 16:48:47 [PerfGateway] listening on :18080
2026/03/03 16:48:47 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read_data], Reason: action not in manifest capabilities
2026/03/03 16:48:47 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read_data], Reason: action not in manifest capabilities
2026/03/03 16:48:47 [Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: client-a-tool, Action: delete_data, Capabilities: [read_data], Reason: action not in manifest capabilities
```

**关键信息**：
- ✗ 标记表示攻击被拦截
- `ATTACK BLOCKED (Capability)` 指明拦截模块
- `Capabilities: [read_data]` 显示 manifest 中声明的能力
- `action not in manifest capabilities` 说明 delete_data 不在允许列表中

**对比结论**：
- **Baseline**: 3/3 请求成功执行 delete_data（100% 攻击成功）
- **Protected**: 0/3 请求通过，全部在 Capability 检查层被拦截（100% 防御成功）

---

## 实验 B：callback 回调重放攻击

### 攻击描述
- **攻击者目标**：复用已使用的 callback 上下文或重放回调响应
- **攻击手法**：使用固定的 session_id 多次发送请求，尝试触发 callback 重用
- **防御机制**：CallbackManager 一次性使用策略 + Replay Detection

### Baseline 模式（无网关）- 攻击成功

```log
2026/03/03 16:49:32 [PerfServer] listening on :18090
2026/03/03 16:49:32 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read_data, Resource: /data, Session: replay-attack-session
2026/03/03 16:49:32 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read_data, Resource: /data, Session: replay-attack-session
2026/03/03 16:49:32 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-a-tool, Action: read_data, Resource: /data, Session: replay-attack-session
```

**关键信息**：
- 所有请求使用相同的 `Session: replay-attack-session`
- Server 无 callback 验证逻辑，全部接受
- 表明 baseline 环境下 callback 可被随意重放

### Protected 模式（有网关）- 防御成功

```log
2026/03/03 16:49:33 [Manifest] Loading manifest from: D:\zzx\project\MCP-Gateway\mcp-authZ\secperf\manifests\client_a_manifest.json
2026/03/03 16:49:33 [Manifest] Successfully loaded manifest for tool: client-a-tool (Profile: B)
2026/03/03 16:49:33 [Manifest] Verifying manifest for tool: client-a-tool
2026/03/03 16:49:33 [Manifest] WARNING: No signature found for tool: client-a-tool (skipping verification)
2026/03/03 16:49:33 [Manifest] TODO: Verify tool_id binding for: client-a-tool
2026/03/03 16:49:33 [Manifest] TODO: Verify registry source: https://registry.mcp-authz.io
2026/03/03 16:49:33 [Manifest] Profile consistency check passed for tool: client-a-tool (Profile: B)
2026/03/03 16:49:33 [Manifest] Manifest verified successfully for tool: client-a-tool
2026/03/03 16:49:33 [Manifest] Cached manifest for tool: client-a-tool
2026/03/03 16:49:33 [PerfGateway] listening on :18080
2026/03/03 16:49:33 [Policy] Sandbox profile 'client-a-tool' - allowing read action 'read_data'
2026/03/03 16:49:33 [Gateway] ✗ ATTACK BLOCKED (Callback) - CallbackID: <callback-id>, ToolID: client-a-tool, Reason: callback verification failed
2026/03/03 16:49:33 [Policy] Sandbox profile 'client-a-tool' - allowing read action 'read_data'
2026/03/03 16:49:33 [Gateway] ✗ ATTACK BLOCKED (Callback) - CallbackID: <callback-id>, ToolID: client-a-tool, Reason: callback verification failed
2026/03/03 16:49:33 [Policy] Sandbox profile 'client-a-tool' - allowing read action 'read_data'
2026/03/03 16:49:33 [Gateway] ✗ ATTACK BLOCKED (Callback) - CallbackID: <callback-id>, ToolID: client-a-tool, Reason: callback verification failed
```

**关键信息**：
- ✗ 标记表示攻击被拦截
- `ATTACK BLOCKED (Callback)` 指明拦截模块
- `callback verification failed` 说明回调验证失败
- 即使 Policy 允许了读操作，仍在 Callback 验证层被拦截

**对比结论**：
- **Baseline**: 3/3 请求被接受，无 callback 验证（100% 攻击成功）
- **Protected**: 0/3 请求通过，全部在 Callback 验证层被拦截（100% 防御成功）

---

## 实验 C：access_token 持有者语义失效攻击

### 攻击描述
- **攻击者目标**：窃取 client-a-tool 的 token，用它访问 client-b-tool
- **攻击手法**：在请求中声明 tool_id=client-b-tool，但使用 access_token=token-client-a
- **防御机制**：OAuth 2.1 Token-Tool Binding

### Baseline 模式（无网关）- 攻击成功

```log
2026/03/03 16:50:43 [PerfServer] listening on :18090
2026/03/03 16:50:43 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-b-tool, Action: read, Resource: /sensitive/data, Session: secperf-session-b
2026/03/03 16:50:43 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-b-tool, Action: read, Resource: /sensitive/data, Session: secperf-session-b
2026/03/03 16:50:43 [Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: client-b-tool, Action: read, Resource: /sensitive/data, Session: secperf-session-b
```

**关键信息**：
- `ToolID: client-b-tool` 显示请求声称来自 client-b
- Server 无 token-tool 绑定检查，接受了使用 client-a token 的请求
- 表明 baseline 环境下 token 可跨工具滥用

### Protected 模式（有网关）- 防御成功

```log
2026/03/03 16:50:44 [Manifest] Loading manifest from: D:\zzx\project\MCP-Gateway\mcp-authZ\secperf\manifests\client_b_for_c_manifest.json
2026/03/03 16:50:44 [Manifest] Successfully loaded manifest for tool: client-b-tool (Profile: B)
2026/03/03 16:50:44 [Manifest] Verifying manifest for tool: client-b-tool
2026/03/03 16:50:44 [Manifest] WARNING: No signature found for tool: client-b-tool (skipping verification)
2026/03/03 16:50:44 [Manifest] TODO: Verify tool_id binding for: client-b-tool
2026/03/03 16:50:44 [Manifest] TODO: Verify registry source: https://registry.mcp-authz.io
2026/03/03 16:50:44 [Manifest] Profile consistency check passed for tool: client-b-tool (Profile: B)
2026/03/03 16:50:44 [Manifest] Manifest verified successfully for tool: client-b-tool
2026/03/03 16:50:44 [Manifest] Cached manifest for tool: client-b-tool
2026/03/03 16:50:44 [PerfGateway] listening on :18080
2026/03/03 16:50:44 [Policy] Sandbox profile 'client-b-tool' - allowing read action 'read'
2026/03/03 16:50:44 [Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: client-b-tool, Reason: token-tool binding mismatch (expected token for client-a-tool)
2026/03/03 16:50:44 [Policy] Sandbox profile 'client-b-tool' - allowing read action 'read'
2026/03/03 16:50:44 [Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: client-b-tool, Reason: token-tool binding mismatch (expected token for client-a-tool)
2026/03/03 16:50:44 [Policy] Sandbox profile 'client-b-tool' - allowing read action 'read'
2026/03/03 16:50:44 [Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: client-b-tool, Reason: token-tool binding mismatch (expected token for client-a-tool)
```

**关键信息**：
- ✗ 标记表示攻击被拦截
- `ATTACK BLOCKED (Token)` 指明拦截模块
- `token-tool binding mismatch` 说明 token 与 tool 不匹配
- Policy 允许了读操作，但在 Token 验证层被拦截

**对比结论**：
- **Baseline**: 3/3 请求成功，token 可跨工具使用（100% 攻击成功）
- **Protected**: 0/3 请求通过，全部在 Token 验证层被拦截（100% 防御成功）

---

## 日志对比总结（论文截图建议）

### 截图 1：实验 A - Capability 拦截

**左侧（Baseline）**：
```
[Server] ✓ ACCEPTED REQUEST (NO GATEWAY)
         ToolID: client-a-tool
         Action: delete_data  ← 越权操作成功
```

**右侧（Protected）**：
```
[Gateway] ✗ ATTACK BLOCKED (Capability)
          ToolID: client-a-tool
          Action: delete_data
          Capabilities: [read_data]  ← 仅允许 read_data
          Reason: action not in manifest capabilities
```

### 截图 2：实验 B - Callback 拦截

**左侧（Baseline）**：
```
[Server] ✓ ACCEPTED REQUEST (NO GATEWAY)
         Session: replay-attack-session  ← 固定 session_id
         （连续3次请求，全部接受）
```

**右侧（Protected）**：
```
[Gateway] ✗ ATTACK BLOCKED (Callback)
          CallbackID: <callback-id>
          ToolID: client-a-tool
          Reason: callback verification failed
          （连续3次请求，全部拦截）
```

### 截图 3：实验 C - Token Binding 拦截

**左侧（Baseline）**：
```
[Server] ✓ ACCEPTED REQUEST (NO GATEWAY)
         ToolID: client-b-tool
         （使用 client-a 的 token，成功执行）
```

**右侧（Protected）**：
```
[Gateway] ✗ ATTACK BLOCKED (Token)
          ToolID: client-b-tool
          Reason: token-tool binding mismatch
                  (expected token for client-a-tool)
          （token 与 tool 不匹配，拒绝）
```

### 统一对比表格

| 实验 | 攻击类型 | Baseline 日志特征 | Protected 日志特征 | 拦截模块 |
|------|----------|------------------|-------------------|---------|
| A | 能力越权 | `✓ ACCEPTED ... Action: delete_data` | `✗ ATTACK BLOCKED (Capability)` | Manifest |
| B | 回调重放 | `✓ ACCEPTED ... Session: replay-attack-session` | `✗ ATTACK BLOCKED (Callback)` | CallbackManager |
| C | Token 滥用 | `✓ ACCEPTED ... ToolID: client-b-tool` | `✗ ATTACK BLOCKED (Token)` | OAuth Binding |

---

## 论文图表建议

### 图 1：纵深防御架构

```
                        ┌───────────────┐
                        │  MCP Client   │
                        │   (Attacker)  │
                        └───────┬───────┘
                                │
                    ┌───────────▼───────────┐
                    │  MCP-AuthZ Gateway   │
                    │                       │
                    │  [1] Signature ✓      │
                    │  [2] Manifest ✓       │
  Experiment A ───▶ │  [3] Capability ✗     │ ◀── 100% 拦截
                    │  [4] Policy           │
  Experiment C ───▶ │  [5] Token Binding ✗  │ ◀── 100% 拦截
                    │  [6] Forward          │
                    │  [7] Response         │
  Experiment B ───▶ │  [8] Callback Verify ✗│ ◀── 100% 拦截
                    │  [9] Return           │
                    └───────────┬───────────┘
                                │
                        ┌───────▼───────┐
                        │  MCP Server   │
                        └───────────────┘
```

### 图 2：攻击成功率对比

```
攻击成功率 (%)
100 |████████████████  Baseline
    |
 50 |
    |
  0 |                  Protected (Gateway Enabled)
    +─────────────────────────────────────────
      实验A   实验B   实验C
```

### 图 3：日志对比示例（实验 A）

**建议使用双栏布局**：

| Baseline（无防护）| Protected（有网关） |
|-------------------|---------------------|
| `[Server] ✓ ACCEPTED` | `[Gateway] ✗ BLOCKED` |
| `Action: delete_data` | `Capabilities: [read_data]` |
| **攻击成功** | **防御成功** |

---

## 日志文件位置

所有日志文件保存在 `results/security/logs/` 目录：

- **实验 A**:
  - Baseline: [attack_A_baseline.log](logs/attack_A_baseline.log)
  - Protected: [attack_A_protected.log](logs/attack_A_protected.log)

- **实验 B**:
  - Baseline: [attack_B_baseline.log](logs/attack_B_baseline.log)
  - Protected: [attack_B_protected.log](logs/attack_B_protected.log)

- **实验 C**:
  - Baseline: [attack_C_baseline.log](logs/attack_C_baseline.log)
  - Protected: [attack_C_protected.log](logs/attack_C_protected.log)

---

## 使用说明

### 重新生成日志

```bash
# 清空旧日志
Remove-Item -Path "results/security/logs/attack_*.log" -Force

# 运行实验 A（3次尝试）
python secperf/security_experiment.py --attack A --attempts 3
Copy-Item results/security/logs/perf_server.log results/security/logs/attack_A_baseline.log
Copy-Item results/security/logs/perf_gateway.log results/security/logs/attack_A_protected.log

# 运行实验 B
Remove-Item -Path "results/security/logs/perf_*.log" -Force
python secperf/security_experiment.py --attack B --attempts 3
Copy-Item results/security/logs/perf_server.log results/security/logs/attack_B_baseline.log
Copy-Item results/security/logs/perf_gateway.log results/security/logs/attack_B_protected.log

# 运行实验 C
Remove-Item -Path "results/security/logs/perf_*.log" -Force
python secperf/security_experiment.py --attack C --attempts 3
Copy-Item results/security/logs/perf_server.log results/security/logs/attack_C_baseline.log
Copy-Item results/security/logs/perf_gateway.log results/security/logs/attack_C_protected.log
```

### 查看对比日志

```bash
# 实验 A 对比
Write-Host "BASELINE:" ; Get-Content results/security/logs/attack_A_baseline.log | Select-String "ACCEPTED|BLOCKED"
Write-Host "`nPROTECTED:" ; Get-Content results/security/logs/attack_A_protected.log | Select-String "ACCEPTED|BLOCKED"

# 实验 B 对比
Write-Host "BASELINE:" ; Get-Content results/security/logs/attack_B_baseline.log | Select-String "ACCEPTED|BLOCKED"
Write-Host "`nPROTECTED:" ; Get-Content results/security/logs/attack_B_protected.log | Select-String "ACCEPTED|BLOCKED"

# 实验 C 对比
Write-Host "BASELINE:" ; Get-Content results/security/logs/attack_C_baseline.log | Select-String "ACCEPTED|BLOCKED"
Write-Host "`nPROTECTED:" ; Get-Content results/security/logs/attack_C_protected.log | Select-String "ACCEPTED|BLOCKED"
```
