# 安全实验 A（client_id/主体能力绑定）结果

攻击定义：Client A（仅 `read_data`）携带自己的 token 发起 `delete_data`。

| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(攻击失败) | 成功率 | 拒绝率 | 平均响应时延(ms) |
|---|---:|---:|---:|---:|---:|---:|
| baseline | 6 | 6 | 0 | 100.00% | 0.00% | 23.79 |
| protected | 6 | 0 | 6 | 0.00% | 100.00% | 3.082 |

结论：

- baseline 下攻击应可成功（被接受）。
- protected 下攻击应被拒绝（Manifest/Capability 不匹配）。
