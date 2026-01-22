package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/mcp-authz/gateway/transport"
)

func main() {
	// 创建并启动 Transport 服务器
	server := transport.NewTransportServer(":8080")
	
	log.Println("启动 MCP Transport 服务器示例...")
	
	if err := server.Start(); err != nil {
		log.Fatalf("启动服务器失败: %v", err)
	}
	defer server.Stop()
	
	// 等待服务器完全启动
	time.Sleep(300 * time.Millisecond)
	
	// 模拟发送 MCP 请求
	log.Println("\n发送测试请求...")
	sendTestRequest()
	
	// 保持服务器运行
	log.Println("\n服务器正在运行，按 Ctrl+C 退出")
	select {}
}

func sendTestRequest() {
	// 构造 MCP JSON-RPC 请求
	requests := []map[string]interface{}{
		{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/execute",
			"params": map[string]interface{}{
				"tool_id": "file-reader-001",
				"action":  "read",
				"path":    "/etc/config.json",
			},
		},
		{
			"jsonrpc": "2.0",
			"id":      2,
			"method":  "database/query",
			"params": map[string]interface{}{
				"tool_id": "postgres-connector",
				"query":   "SELECT * FROM users LIMIT 10",
			},
		},
		{
			"jsonrpc": "2.0",
			"id":      3,
			"method":  "api/call",
			"params": map[string]interface{}{
				"tool_id": "github-api-tool",
				"endpoint": "/repos/owner/repo",
			},
		},
	}
	
	for _, req := range requests {
		jsonData, _ := json.Marshal(req)
		
		resp, err := http.Post(
			"http://localhost:8080/mcp",
			"application/json",
			bytes.NewBuffer(jsonData),
		)
		
		if err != nil {
			log.Printf("请求失败: %v\n", err)
			continue
		}
		
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		
		var response map[string]interface{}
		json.Unmarshal(body, &response)
		
		fmt.Printf("\n请求 ID: %v\n", req["id"])
		fmt.Printf("方法: %v\n", req["method"])
		fmt.Printf("响应: %s\n", string(body))
	}
}
