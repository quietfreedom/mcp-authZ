package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// TransportServer MCP 请求接入层
// 职责：接收 MCP Client 请求，协议接入，不处理授权或签名
type TransportServer struct {
	server   *http.Server // HTTP 服务器实例
	addr     string       // 监听地址（如 ":8080"）
	handler  RequestHandler // 请求处理器接口（用于后续接入 policy/proxy 模块）
	isRunning bool        // 服务器运行状态
}

// RequestHandler 请求处理器接口
// TODO: 后续由 policy/proxy 模块实现该接口
type RequestHandler interface {
	Handle(req *Request) (*Response, error)
}

// Request MCP 请求结构
type Request struct {
	JSONRPC string                 `json:"jsonrpc"` // JSON-RPC 版本（"2.0"）
	ID      interface{}            `json:"id"`      // 请求 ID
	Method  string                 `json:"method"`  // MCP 方法名
	Params  map[string]interface{} `json:"params"`  // 方法参数
	
	// 扩展字段（内部使用）
	ToolID   string                 `json:"-"` // 从 params 中提取的 tool_id
	RawBody  []byte                 `json:"-"` // 原始请求体（用于签名验证）
	ClientIP string                 `json:"-"` // 客户端 IP
}

// Response MCP 响应结构
type Response struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError JSON-RPC 错误结构
type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// NewTransportServer 创建传输层服务器实例
func NewTransportServer(addr string) *TransportServer {
	if addr == "" {
		addr = ":8080" // 默认端口
	}
	
	return &TransportServer{
		addr:      addr,
		isRunning: false,
	}
}

// SetHandler 设置请求处理器
// TODO: 后续注入 policy/proxy 模块的处理器
func (t *TransportServer) SetHandler(handler RequestHandler) {
	t.handler = handler
}

// Start 启动传输层服务器
func (t *TransportServer) Start() error {
	if t.isRunning {
		return fmt.Errorf("server is already running")
	}
	
	// 创建 HTTP 路由
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", t.handleHTTP)
	mux.HandleFunc("/health", t.handleHealth)
	
	// 创建 HTTP 服务器
	t.server = &http.Server{
		Addr:         t.addr,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	
	t.isRunning = true
	log.Printf("[Transport] Server starting on %s\n", t.addr)
	
	// 启动服务器（非阻塞方式用于测试）
	go func() {
		if err := t.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[Transport] Server error: %v\n", err)
		}
	}()
	
	// 等待服务器启动
	time.Sleep(100 * time.Millisecond)
	log.Printf("[Transport] Server started successfully\n")
	
	return nil
}

// handleHTTP 处理 HTTP 请求
func (t *TransportServer) handleHTTP(w http.ResponseWriter, r *http.Request) {
	// 只接受 POST 请求
	if r.Method != http.MethodPost {
		t.writeError(w, -32600, "Invalid Request: Only POST method is supported", nil)
		return
	}
	
	// 读取请求体
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.writeError(w, -32700, "Parse error: Failed to read request body", nil)
		return
	}
	defer r.Body.Close()
	
	// 解析 MCP 请求
	req, err := t.parseRequest(body, r)
	if err != nil {
		t.writeError(w, -32700, fmt.Sprintf("Parse error: %v", err), nil)
		return
	}
	
	// 打印请求内容（调试用）
	log.Printf("[Transport] Received request - ID: %v, Method: %s, ToolID: %s, ClientIP: %s\n",
		req.ID, req.Method, req.ToolID, req.ClientIP)
	
	// 处理请求
	// TODO: 后续调用 policy/proxy 模块处理请求
	resp := t.handleRequest(req)
	
	// 返回响应
	t.writeResponse(w, resp)
}

// parseRequest 解析 MCP 请求
func (t *TransportServer) parseRequest(body []byte, r *http.Request) (*Request, error) {
	var req Request
	
	// 解析 JSON-RPC 请求
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	
	// 验证 JSON-RPC 版本
	if req.JSONRPC != "2.0" {
		return nil, fmt.Errorf("unsupported JSON-RPC version: %s", req.JSONRPC)
	}
	
	// 保存原始请求体（用于签名验证）
	req.RawBody = body
	
	// 提取客户端 IP
	req.ClientIP = r.RemoteAddr
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		req.ClientIP = forwarded
	}
	
	// 从 params 中提取 tool_id
	// TODO: 根据实际 MCP 协议调整 tool_id 提取逻辑
	if toolID, ok := req.Params["tool_id"].(string); ok {
		req.ToolID = toolID
	}
	
	return &req, nil
}

// handleRequest 处理单个 MCP 请求
func (t *TransportServer) handleRequest(req *Request) *Response {
	// TODO: 调用注入的 RequestHandler（policy/proxy 模块）
	if t.handler != nil {
		result, err := t.handler.Handle(req)
		if err != nil {
			return &Response{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error: &RPCError{
					Code:    -32603,
					Message: "Internal error",
					Data:    err.Error(),
				},
			}
		}
		return result
	}
	
	// 占位响应（handler 未设置时）
	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]interface{}{
			"status":  "ok",
			"message": "Request received (handler not set)",
			"tool_id": req.ToolID,
			"method":  req.Method,
		},
	}
}

// handleHealth 健康检查端点
func (t *TransportServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "healthy",
		"server": "MCP-AuthZ Gateway Transport",
	})
}

// writeResponse 写入响应
func (t *TransportServer) writeResponse(w http.ResponseWriter, resp *Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("[Transport] Failed to write response: %v\n", err)
	}
}

// writeError 写入错误响应
func (t *TransportServer) writeError(w http.ResponseWriter, code int, message string, data interface{}) {
	resp := &Response{
		JSONRPC: "2.0",
		ID:      nil,
		Error: &RPCError{
			Code:    code,
			Message: message,
			Data:    data,
		},
	}
	t.writeResponse(w, resp)
}

// Stop 停止传输层服务器
func (t *TransportServer) Stop() error {
	if !t.isRunning {
		return fmt.Errorf("server is not running")
	}
	
	log.Printf("[Transport] Shutting down server...\n")
	
	// 优雅关闭，等待最多 5 秒
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	if err := t.server.Shutdown(ctx); err != nil {
		return fmt.Errorf("server shutdown failed: %w", err)
	}
	
	t.isRunning = false
	log.Printf("[Transport] Server stopped\n")
	
	return nil
}

// IsRunning 检查服务器是否运行中
func (t *TransportServer) IsRunning() bool {
	return t.isRunning
}
