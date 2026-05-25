# secperf 安全实验扩展

本目录用于实现《安全性实验.md》的额外实验代码，目标是给出 `baseline`（不启用网关）与 `protected`（启用网关）下攻击成功与否的直接对比。

## 当前实现（Phase 1）

已实现 **实验 A（执行主体绑定语义）** 的自动化对比：

- baseline：请求直接打到 perf_server（无网关检查）
- protected：请求打到 perf_gateway（Manifest + Capability + Policy + 回调校验）
- 攻击请求：`client-a-tool` 使用自己的 token 发起 `delete_data` 调用（越权）

预期：

- baseline：攻击可成功（被接受）
- protected：攻击失败（被拒绝）

## 目录结构

- [secperf/security_experiment.py](secperf/security_experiment.py)：实验执行器（主入口）
- [secperf/manifests/client_a_manifest.json](secperf/manifests/client_a_manifest.json)：Client A 清单（仅 `read_data`）
- [secperf/manifests/client_b_manifest.json](secperf/manifests/client_b_manifest.json)：Client B 清单（`delete_data`）

## 运行方式

在仓库根目录运行：

```bash
python secperf/security_experiment.py --attack A --attempts 20
```

## 结果输出

输出目录： [results/security](results/security)

- `attack_A_results.json`：结构化总结果
- `attack_A_attempts.csv`：逐次攻击记录
- `attack_A_summary.md`：可读化摘要
- `logs/`：实验过程日志

## 说明

当前先落地“某类攻击”的对比结果（实验 A）。
后续可按同样框架扩展实验 B/C。