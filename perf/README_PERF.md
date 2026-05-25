# MCP-AuthZ 性能评估实验（可复现说明）

## 目的
生成“运行效率与系统开销评估”的实验结果，包括：
- 端到端延迟（Mean/P95/P99）
- 并发吞吐曲线
- 规则规模对网关开销的影响

## 环境要求
- Go 1.21+
- Python 3.9+
- Python 依赖：aiohttp、matplotlib

安装依赖：
```bash
pip install aiohttp matplotlib
```

## 一键运行
在项目根目录执行：
```bash
python -m perf.run_all --out_dir results
```

输出将生成在：
- results/data/latency.csv
- results/data/latency_raw.csv
- results/data/throughput.csv
- results/data/scalability.csv
- results/figures/throughput.pdf
- results/figures/scalability.pdf
- results/latex/latency_overhead.tex

## 实验说明（公平性与可复现性）
- **真实路径**：client → (gateway) → server → dummy tool → response
- **对照公平**：无网关与有网关复用完全相同请求负载
- **单调时钟**：客户端使用 `time.perf_counter_ns()` 记录端到端延迟
- **预热剔除**：默认剔除前 5% 请求（在 `perf/config.py` 中设置）
- **重复次数**：默认每个实验点重复 3 次（可在 `perf/config.py` 中调整）

## 可调参数
编辑 `perf/config.py`：
- `duration_s`：每个实验点的持续时间（秒）
- `min_requests`：最低请求数
- `runs`：重复次数
- `sleep_ms`：dummy tool 固定耗时
- `throughput_concurrency`：并发度集合
- `rules_scale`：规则规模集合

## 注意事项
- 实验会在本机启动两个 Go 进程（perf gateway + perf server）
- 端口默认为 18080/18090，如冲突请修改 `perf/config.py`
- 规则规模实验会自动生成 manifest 文件（在 perf/manifests/ 下）

## 复现实验的关键设置
- 固定请求负载（相同 tool_id / action / sleep_ms）
- 固定 token 与请求签名（HMAC）
- 规则规模仅通过 manifest capabilities 数量变化
