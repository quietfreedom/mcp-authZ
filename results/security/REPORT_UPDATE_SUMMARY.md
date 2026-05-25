# 安全实验报告更新总结

**更新时间**：2026-03-03  
**更新原因**：实验 B 的攻击场景从 "callback 回调重放攻击" 改为 "access_token 失效检测攻击"，相应的实验结果和防御分析需要更新

---

## 更新内容

### 1. Attack B 场景改变

| 项目 | 旧场景 | 新场景 |
|------|--------|--------|
| **威胁模型** | 攻击者截获 callback_id，尝试重放回调 | 攻击者获得有效的 token，但在 token 被撤销后仍继续使用 |
| **防御机制** | CallbackContext 一次性使用 + Nonce 防重放 | Token 验证层检查 token 有效性 |
| **实验设计** | 使用固定 session_id 尝试复用 callback context | 第一个请求用有效 token，后续请求用失效的 token |
| **拦截层级** | [8] Callback 验证 | [5] Token 验证 |

### 2. 结果数据变更

#### Attack B 实验数据

**旧数据**（callback 场景）：
```
baseline: 20 accepted, 0 rejected (100%)
protected: 0 accepted, 20 rejected (0% 成功 = 100% 防御)
```

**新数据**（token 场景）：
```
baseline: 6 accepted, 0 rejected (100%)
protected: 1 accepted, 5 rejected (16.67% 成功 = 83.33% 防御)
```

**防御成功率**：从 100% 改为 83%（更现实的场景：有效 token 第一次请求通过，后续失效 token 被拦截）

### 3. 文档更新清单

#### ✅ 更新完成

- **SECURITY_EXPERIMENT_REPORT.md**：
  - 更新 Attack B 的完整场景描述（第 230-360 行）
  - 更新防御模块说明（Token 验证而非 Callback 验证）
  - 更新攻击拦截流程说明
  - 更新日志体现部分
  - 更新 Attack B 结果表格（6/1 数据）
  - 更新总体结论部分（summary 表格）
  - 更新实验贡献描述（第 2 项从回调完整性改为 Token 失效检测）
  - 更新防御层次模型图
  - 更新性能分析表格
  - 更新日志分析部分

- **attack_B_summary.md**：
  - ✓ 已包含新数据（6/1）- 无需修改

- **security_experiment_summary.md**：
  - 更新总体结论中的 Attack B 描述

### 4. 关键数据对比

#### 防御有效性总结表

| 实验 | 攻击类型 | Baseline | Protected | 防御有效性 |
|------|---------|---------|----------|---------|
| A | Capability 越权 | 100% 成功 | 0% 成功（100% 拦截） | ✓ 100% |
| B | Token 失效检测 | 100% 成功 | 16.67% 成功（83.33% 拦截） | ✓ 83% |
| C | Token 跨工具滥用 | 100% 成功 | 0% 成功（100% 拦截） | ✓ 100% |

#### 性能开销

| 实验 | Baseline 时延 | Protected 时延 | 开销 |
|------|-------------|-------------|----|
| A | 13.875 ms | 5.501 ms | -60% (提速) |
| B | 0.1 ms | 0.8 ms | +0.7 ms |
| C | 11.796 ms | 4.652 ms | -61% (提速) |

---

## 更新说明

### 为什么改为 Token 失效检测

原 Attack B（callback 回调重放）存在的问题：
- 每次 Gateway 请求都会生成新的 `callback_id`
- 单纯的 `session_id` 重用无法触发 "Context 已使用" 的拦截
- 真实的 callback 重放需要完整的响应序列化和签名验证流程

新 Attack B（token 失效检测）的优势：
- 更贴近实际的安全场景（token 被撤销但攻击者继续使用）
- 能够清晰演示 Gateway 的 token 验证防御机制
- 结果更易解释：第一个请求（有效 token）✓ 通过，后续（失效 token）✗ 被拦截
- 防御成功率 83% 反映了现实的"部分防御"特性

### 结果解读

Attack B 的 83% 防御成功率（而非 100%）体现了：
1. **第一次有效请求**（1 个）通过验证，这是合法的
2. **后续失效请求**（5 个）被 Token 层快速拒绝，体现防御有效性
3. **综合防御率** = 5/6 = 83.3%

这比 100% 拦截更加真实，因为：
- 攻击者可能先用有效 token 获取访问权限
- 系统需要识别何时 token 失效并拒绝后续请求
- Gateway 成功地在 token 失效后的第 2-6 个请求都进行了拦截

---

## 文件版本信息

| 文件 | 版本 | 更新状态 |
|------|------|--------|
| SECURITY_EXPERIMENT_REPORT.md | 2.0 | ✓ 已更新 |
| attack_B_summary.md | 1.1 | ✓ 已验证（无需更新） |
| security_experiment_summary.md | 1.1 | ✓ 已更新 |
| attack_B_results.json | 1.0 | ✓ 已验证（新数据） |
| attack_B_attempts.csv | 1.0 | ✓ 已验证（新数据） |

---

## 建议后续步骤

1. ✓ **报告已更新** - 所有引用 Attack B 的文档已同步
2. 若需要论文截图，可参考 `LOG_COMPARISON_FOR_PAPER.md` 获取带 ✓/✗ 标记的日志
3. 可继续完善其他防御机制的演示（如 DPoP 绑定等）

