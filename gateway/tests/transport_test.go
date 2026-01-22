package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mcp-authz/gateway/transport"
)

// TestTransportServerStart 测试服务器启动
func TestTransportServerStart(t *testing.T) {
	server := transport.NewTransportServer(":18080")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	defer server.Stop()
	
	// 验证服务器已启动
	if !server.IsRunning() {
		t.Error("Server should be running")
	}
	
	// 等待服务器完全启动
	time.Sleep(200 * time.Millisecond)
	
	// 测试健康检查端点
	resp, err := http.Get("http://localhost:18080/health")
	if err != nil {
		t.Fatalf("Failed to access health endpoint: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
}

// TestTransportServerStop 测试服务器停止
func TestTransportServerStop(t *testing.T) {
	server := transport.NewTransportServer(":18081")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	
	// 停止服务器
	if err := server.Stop(); err != nil {
		t.Fatalf("Failed to stop server: %v", err)
	}
	
	// 验证服务器已停止
	if server.IsRunning() {
		t.Error("Server should not be running")
	}
}

// TestHandleRequest_ValidRequest 测试处理有效请求
func TestHandleRequest_ValidRequest(t *testing.T) {
	server := transport.NewTransportServer(":18082")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	defer server.Stop()
	
	// 等待服务器完全启动
	time.Sleep(200 * time.Millisecond)
	
	// 构造 MCP JSON-RPC 请求
	reqBody := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/execute",
		"params": map[string]interface{}{
			"tool_id": "test-tool-001",
			"action":  "read",
		},
	}
	
	jsonData, _ := json.Marshal(reqBody)
	
	// 发送请求
	resp, err := http.Post(
		"http://localhost:18082/mcp",
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		t.Fatalf("Failed to send request: %v", err)
	}
	defer resp.Body.Close()
	
	// 验证响应状态
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
	
	// 解析响应
	var response map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	
	// 验证响应格式
	if response["jsonrpc"] != "2.0" {
		t.Errorf("Expected jsonrpc 2.0, got %v", response["jsonrpc"])
	}
	
	if response["id"].(float64) != 1 {
		t.Errorf("Expected id 1, got %v", response["id"])
	}
	
	// 验证结果中包含 tool_id
	if result, ok := response["result"].(map[string]interface{}); ok {
		if result["tool_id"] != "test-tool-001" {
			t.Errorf("Expected tool_id test-tool-001, got %v", result["tool_id"])
		}
	}
}

// TestHandleRequest_InvalidMethod 测试非 POST 请求
func TestHandleRequest_InvalidMethod(t *testing.T) {
	server := transport.NewTransportServer(":18083")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	defer server.Stop()
	
	// 等待服务器完全启动
	time.Sleep(200 * time.Millisecond)
	
	// 发送 GET 请求（应该被拒绝）
	resp, err := http.Get("http://localhost:18083/mcp")
	if err != nil {
		t.Fatalf("Failed to send request: %v", err)
	}
	defer resp.Body.Close()
	
	// 验证响应状态
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 (with error in body), got %d", resp.StatusCode)
	}
	
	// 解析响应
	var response map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	
	// 验证错误响应
	if _, ok := response["error"]; !ok {
		t.Error("Expected error in response")
	}
}

// TestHandleRequest_InvalidJSON 测试无效 JSON
func TestHandleRequest_InvalidJSON(t *testing.T) {
	server := transport.NewTransportServer(":18084")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	defer server.Stop()
	
	// 等待服务器完全启动
	time.Sleep(200 * time.Millisecond)
	
	// 发送无效 JSON
	invalidJSON := []byte("{invalid json")
	
	resp, err := http.Post(
		"http://localhost:18084/mcp",
		"application/json",
		bytes.NewBuffer(invalidJSON),
	)
	if err != nil {
		t.Fatalf("Failed to send request: %v", err)
	}
	defer resp.Body.Close()
	
	// 解析响应
	var response map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	
	// 验证错误码
	if errorObj, ok := response["error"].(map[string]interface{}); ok {
		code := errorObj["code"].(float64)
		if code != -32700 {
			t.Errorf("Expected error code -32700, got %v", code)
		}
	} else {
		t.Error("Expected error in response")
	}
}

// TestParseRequest_ToolIDExtraction 测试 tool_id 提取
func TestParseRequest_ToolIDExtraction(t *testing.T) {
	server := transport.NewTransportServer(":18085")
	
	// 启动服务器
	if err := server.Start(); err != nil {
		t.Fatalf("Failed to start server: %v", err)
	}
	defer server.Stop()
	
	// 等待服务器完全启动
	time.Sleep(200 * time.Millisecond)
	
	testCases := []struct {
		name     string
		toolID   string
		method   string
	}{
		{
			name:   "Read operation",
			toolID: "file-system-tool",
			method: "fs/read",
		},
		{
			name:   "Write operation",
			toolID: "database-tool",
			method: "db/write",
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reqBody := map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      1,
				"method":  tc.method,
				"params": map[string]interface{}{
					"tool_id": tc.toolID,
				},
			}
			
			jsonData, _ := json.Marshal(reqBody)
			
			resp, err := http.Post(
				"http://localhost:18085/mcp",
				"application/json",
				bytes.NewBuffer(jsonData),
			)
			if err != nil {
				t.Fatalf("Failed to send request: %v", err)
			}
			defer resp.Body.Close()
			
			var response map[string]interface{}
			json.NewDecoder(resp.Body).Decode(&response)
			
			// 验证 tool_id 被正确提取
			if result, ok := response["result"].(map[string]interface{}); ok {
				if result["tool_id"] != tc.toolID {
					t.Errorf("Expected tool_id %s, got %v", tc.toolID, result["tool_id"])
				}
				if result["method"] != tc.method {
					t.Errorf("Expected method %s, got %v", tc.method, result["method"])
				}
			}
		})
	}
}

// TODO: 添加更多测试用例
// - 测试并发请求处理
// - 测试请求超时
// - 测试大请求体处理
// - 测试攻击场景（恶意请求、DOS 攻击等）
