# MCP-AuthZ Gateway 实现说明（学术验证版）

本项目是 MCP-AuthZ 设计的**参考实现（Reference Implementation）**，
目标是验证论文中提出的安全架构在工程上的可行性，并用于对比原始 MCP 的安全缺陷。

⚠️ 本项目不是生产系统，设计优先级如下：
1. 协议语义清晰 > 性能
2. 模块边界清晰 > 功能完整性
3. 可测试、可解释 > 工程优化

实现原则：
- 所有安全机制必须“显式建模”，不得隐藏在工具函数中
- Gateway 必须作为唯一的 Policy Enforcement Point（PEP）
- 不允许 MCP Server / Host 自行做授权决策
- 所有关键步骤必须有单元测试或 mock 对比

