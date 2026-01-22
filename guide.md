MCP-AuthZ Gateway 项目总体说明（Copilot 指导文档）
1. 项目背景与目标

本项目实现一个 MCP-AuthZ Gateway，用于增强 Model Context Protocol（MCP） 在现实部署中的 OAuth 安全性。

1.1 问题背景

原始 MCP 体系中，存在以下现实安全风险：

工具身份伪造
Host / LLM 可能被 prompt 注入，调用未被信任的 MCP 工具。

权限滥用（Over-privileged Access）
工具往往持有长生命周期、宽权限的访问凭证。

OAuth 回调污染攻击（Callback Confusion / Injection）
在多工具、多回调场景下，回调 URI 被混用或劫持。

长生命周期 Token 滥用
MCP Server 或工具一旦泄露 Token，可长期访问外部资源。

1.2 项目目标

本项目通过 引入一个独立的 MCP-AuthZ Gateway，实现：

OAuth 相关安全能力的集中化与外置化

将 授权、鉴权、Token 管理 从 MCP Server 中剥离

在 不破坏 MCP 协议语义 的前提下增强安全性

为毕业论文提供一个可运行、可测试、可对比的工程实现

2. 系统总体架构
2.1 核心思想

Gateway 是 MCP 调用链路中唯一的安全执行点（PEP, Policy Enforcement Point）

所有 MCP 请求 必须 经过 Gateway，任何 MCP Server 不再直接信任 Host / LLM。

2.2 系统组件
User
  ↓
Host / LLM / MCP Client
  ↓
[MCP-AuthZ Gateway]   ← 本项目实现
  ↓
MCP Server
  ↓
External Resources (API / DB / FS)


控制平面：

MCP-AuthZ Gateway
   ↕
OAuth2.1 / OIDC Authorization Server
   ↕
Manifest Registry / Authority

3. Gateway 的职责边界（非常重要）

Copilot 必须遵守以下边界：

Gateway 负责：

校验工具的 Signed Manifest

执行 OAuth 授权流程（Delegation）

进行 scope 限制、token 绑定、token 生命周期控制

请求级别的安全校验（签名、绑定）

回调校验与防混淆

审计与撤销

Gateway 不负责：

不实现具体业务逻辑（读文件 / 调 API）

不解析用户自然语言

不推理“用户意图是否合理”

不承担 MCP Server 的任何业务功能

4. Profile 是协议级安全约束（必须实现）

Gateway 必须将工具划分为三种 profile：

A-profile（低风险）：只读、公共资源，允许 Host 级 API Key，可选短期 Bearer token，不强制 PoP、请求签名或 HITL。

B-profile（中风险）：私有只读，高隐私，必须使用用户级 OAuth2.1/OIDC token，建议 PoP/mTLS 绑定，可选请求签名与 HITL。

C-profile（高风险）：写操作或执行操作，必须 OAuth2.1/OIDC PoP/mTLS token，每次调用带请求签名（nonce+timestamp），强制 HITL。

Profile 不得仅作为 policy 分支，必须参与：

token 类型与绑定

请求级签名与完整性校验

HITL / 用户确认逻辑

5. Gateway 内部模块划分

Copilot 在生成代码时，必须保持模块清晰隔离。

gateway/
├── cmd/                    # 程序入口
├── config/                 # 配置管理
├── transport/              # MCP 请求接入（HTTP / JSON-RPC）
├── manifest/               # 工具 Manifest 校验
├── authz/                  # OAuth 授权与 token 管理
├── policy/                 # 授权决策与 scope 校验
├── proxy/                  # MCP 请求转发与请求级完整性
├── callback/               # OAuth / MCP 回调处理及来源验证
├── audit/                  # 审计与日志
├── revoke/                 # token 撤销
├── tests/                  # 单元测试
└── pkg/                    # 公共工具

6. 核心模块职责说明
6.1 transport 模块

作用：接收 MCP Client 发来的请求（保持 MCP 协议兼容）。

功能：

仅负责协议接入、反序列化请求

提取 tool_id、method、params

将请求交给 policy / proxy 模块处理

不得包含授权、签名、token 或策略逻辑

6.2 manifest 模块

作用：防止工具身份伪造。

功能：

校验工具 manifest 的数字签名

校验 tool_id 与公钥绑定关系

验证 manifest 是否来自受信 Registry

6.3 authz 模块（OAuth 核心）

作用：处理 OAuth2.1 / OIDC 逻辑。

功能：

与 Authorization Server 通信

执行 authorization_code / device_code 流程

签发 短生命周期、scope 限制、绑定的 token

支持 token introspection / refresh（可选）

不得包含请求级签名或 policy 决策

6.4 policy 模块

作用：授权决策中心（PDP）。

功能：

判断 tool + method 是否允许

scope 是否覆盖当前操作

是否需要用户确认（HITL，可 stub）

输出 ALLOW / DENY 决策

6.5 proxy 模块

作用：安全地将请求转发给 MCP Server。

功能：

注入 Gateway 颁发的 token

请求级签名 / token binding

对 MCP 请求进行 canonicalization

确保请求完整性和防重放

隐藏真实 OAuth token 细节

6.6 callback 模块

作用：防止 OAuth / MCP 回调污染。

功能：

每个授权请求生成唯一 callback context

校验 state / nonce

绑定 tool_id 与 callback

验证 MCP Server callback 的来源与签名完整性

对回调内容进行完整性校验再注入 LLM

6.7 audit / revoke 模块

作用：记录调用并控制 token 生命周期。

功能：

记录每次工具调用

支持 token 撤销

支持按 tool / scope / 时间撤销

支持 token 状态查询（introspect）

7. 技术选型约束（Copilot 必须遵守）

语言：Go（必须）

OAuth：严格遵循 OAuth 2.1

MCP：不修改 MCP 协议，仅扩展

安全逻辑：模块化，易测试

每个模块必须可单元测试

8. 测试策略（Copilot 必须生成）

每个模块至少包含：

正常路径测试

非法输入测试

攻击场景测试（伪造 tool / scope 越权 / 回调污染）

9. 本项目在论文中的定位

本项目不是“完整商业系统”，
而是一个 “可运行的安全设计验证原型（Proof of Feasibility）”

重点在于：

对比 原始 MCP vs MCP-AuthZ

证明 Gateway 架构能系统性解决 OAuth 风险

工程复杂度 可控、可复现、可解释

10. 给 Copilot 的最终指令

你正在实现的是一个 MCP-AuthZ Gateway，
不是普通 API 网关，不是 OAuth Server，不是 MCP Server。

任何代码生成都必须遵循本说明文档中的模块划分与职责边界，并严格实现 Profile、请求完整性、token binding、回调验签等安全机制。