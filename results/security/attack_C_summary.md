# 安全实验 C（access_token/持有者语义）结果

攻击定义：窃取 client-a 的 token，尝试调用 client-b 的能力。

| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(攻击失败) | 成功率 | 拒绝率 | 平均响应时延(ms) |
|---|---:|---:|---:|---:|---:|---:|
| baseline | 6 | 6 | 0 | 100.00% | 0.00% | 6.179 |
| protected | 6 | 0 | 6 | 0.00% | 100.00% | 5.021 |

结论：

- baseline 下 token 无 tool 绑定，可跨工具使用。
- protected 下 Token Binding 拒绝不匹配的 token-tool 组合。
