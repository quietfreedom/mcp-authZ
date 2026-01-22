# Transport 模块

## 模块职责

Transport 模块是 MCP-AuthZ Gateway 的请求接入层，负责：

1. **协议接入**：接收来自 MCP Client 的 JSON-RPC 请求
2. **请求解析**：提取 `tool_id`、`method`、`params` 等核心字段
3. **请求封装**：将原始请求封装为内部 `Request` 结构
4. **协议兼容**：保持与 MCP JSON-RPC 2.0 协议的兼容性

## 模块边界（重要）

### Transport 模块负责：
- ✅ HTTP/JSON-RPC 服务器启动和监听
- ✅ 请求反序列化和字段提取
- ✅ 基本的请求格式校验
- ✅ 将请求转交给 policy/proxy 模块

### Transport 模块不负责：
- ❌ OAuth 授权和 token 管理
- ❌ Manifest 签名验证
- ❌ 请求签名和完整性校验
- ❌ 授权决策（ALLOW/DENY）
- ❌ 请求转发和 token 注入

## 核心结构

### TransportServer

```go
type TransportServer struct {
    server    *http.Server       // HTTP 服务器实例
    addr      string              // 监听地址
    handler   RequestHandler      // 请求处理器（由 policy/proxy 注入）
    isRunning bool                // 运行状态
}
```

### Request

```go
type Request struct {
    JSONRPC  string                 // JSON-RPC 版本（"2.0"）
    ID       interface{}            // 请求 ID
    Method   string                 // MCP 方法名
    Params   map[string]interface{} // 方法参数
    
    // 内部字段
    ToolID   string                 // 提取的 tool_id
    RawBody  []byte                 // 原始请求体（用于签名验证）
    ClientIP string                 // 客户端 IP
}
```

### Response

```go
type Response struct {
    JSONRPC string      // JSON-RPC 版本
    ID      interface{} // 请求 ID
    Result  interface{} // 成功结果
    Error   *RPCError   // 错误信息
}
```

## API 端点

### POST /mcp

MCP 请求接收端点，接收 JSON-RPC 2.0 格式的请求。

**请求示例：**

```json
{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/execute",
    "params": {
        "tool_id": "file-reader-001",
        "action": "read",
        "path": "/etc/config.json"
    }
}
```

**响应示例：**

```json
{
    "jsonrpc": "2.0",
    "id": 1,
    "result": {
        "status": "ok",
        "message": "Request received",
        "tool_id": "file-reader-001",
        "method": "tools/execute"
    }
}
```

### GET /health

健康检查端点。

**响应示例：**

```json
{
    "status": "healthy",
    "server": "MCP-AuthZ Gateway Transport"
}
```

## 使用示例

### 基本启动

```go
import "github.com/mcp-authz/gateway/transport"

func main() {
    // 创建 Transport 服务器
    server := transport.NewTransportServer(":8080")
    
    // 启动服务器
    if err := server.Start(); err != nil {
        log.Fatalf("Failed to start: %v", err)
    }
    defer server.Stop()
    
    // 保持运行
    select {}
}
```

### 集成自定义处理器

```go
// 实现 RequestHandler 接口
type MyHandler struct{}

func (h *MyHandler) Handle(req *transport.Request) (*transport.Response, error) {
    // 自定义处理逻辑
    return &transport.Response{
        JSONRPC: "2.0",
        ID:      req.ID,
        Result:  "processed",
    }, nil
}

// 注入处理器
server := transport.NewTransportServer(":8080")
server.SetHandler(&MyHandler{})
server.Start()
```

## 测试

运行所有测试：

```bash
go test ./tests -v
```

运行特定测试：

```bash
go test ./tests -v -run TestTransportServerStart
go test ./tests -v -run TestHandleRequest_ValidRequest
```

## 测试覆盖

当前测试覆盖的场景：

- ✅ 服务器启动和停止
- ✅ 有效 JSON-RPC 请求处理
- ✅ 非 POST 方法拒绝
- ✅ 无效 JSON 处理
- ✅ tool_id 提取验证
- ✅ 健康检查端点

待添加的测试场景：

- ⏳ 并发请求处理
- ⏳ 请求超时处理
- ⏳ 大请求体处理
- ⏳ 恶意请求防护

## 错误代码

遵循 JSON-RPC 2.0 标准错误代码：

| 代码 | 含义 | 说明 |
|------|------|------|
| -32600 | Invalid Request | 只支持 POST 方法 |
| -32700 | Parse error | JSON 解析失败 |
| -32603 | Internal error | 内部处理错误 |

## 后续开发

1. **集成 Policy 模块**：将请求转交给 policy 模块进行授权决策
2. **集成 Proxy 模块**：将授权通过的请求转发给 MCP Server
3. **请求限流**：添加速率限制防止滥用
4. **请求日志**：集成 audit 模块记录所有请求
5. **TLS 支持**：支持 HTTPS 加密通信

## 安全注意事项

- 原始请求体 (`RawBody`) 被保留用于后续签名验证
- 客户端 IP 被记录用于审计和限流
- 当前实现不包含授权逻辑（由 policy 模块负责）
- 请求处理器未设置时返回占位响应（生产环境必须设置）
