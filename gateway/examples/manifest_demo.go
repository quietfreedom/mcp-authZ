package main

import (
	"fmt"
	"log"
	"path/filepath"

	"github.com/mcp-authz/gateway/manifest"
)

func main() {
	log.Println("=== MCP Manifest 验证演示 ===\n")
	
	// 创建 Manifest 验证器
	verifier := manifest.NewManifestVerifier(nil)
	
	// 测试 manifest 文件列表
	manifestFiles := []struct {
		toolID string
		file   string
		desc   string
	}{
		{
			toolID: "file-reader-tool-001",
			file:   "examples/manifests/profile-a-tool.json",
			desc:   "A-profile (低风险只读工具)",
		},
		{
			toolID: "database-connector-001",
			file:   "examples/manifests/profile-b-tool.json",
			desc:   "B-profile (私有只读工具)",
		},
		{
			toolID: "system-admin-tool-001",
			file:   "examples/manifests/profile-c-tool.json",
			desc:   "C-profile (高风险写操作工具)",
		},
	}
	
	// 验证每个工具
	for _, test := range manifestFiles {
		fmt.Printf("\n--- 验证工具: %s ---\n", test.desc)
		fmt.Printf("Tool ID: %s\n", test.toolID)
		fmt.Printf("Manifest 文件: %s\n\n", test.file)
		
		// 获取绝对路径
		absPath, err := filepath.Abs(test.file)
		if err != nil {
			log.Printf("❌ 无法获取文件路径: %v\n", err)
			continue
		}
		
		// 验证工具
		verified, err := verifier.VerifyTool(test.toolID, absPath)
		
		if err != nil {
			log.Printf("❌ 验证失败: %v\n", err)
			continue
		}
		
		if verified {
			log.Printf("✅ 验证成功\n")
			
			// 获取工具详细信息
			profile, _ := verifier.GetManifestProfile(test.toolID)
			capabilities, _ := verifier.GetManifestCapabilities(test.toolID)
			scopes, _ := verifier.GetManifestScopes(test.toolID)
			
			fmt.Printf("\n工具信息:\n")
			fmt.Printf("  Profile: %s\n", profile)
			fmt.Printf("  Capabilities: %v\n", capabilities)
			fmt.Printf("  Scopes: %v\n", scopes)
		} else {
			log.Printf("❌ 验证失败（未知原因）\n")
		}
	}
	
	// 演示缓存功能
	fmt.Printf("\n\n--- 测试缓存功能 ---\n")
	toolID := "file-reader-tool-001"
	if cached, exists := verifier.GetCachedManifest(toolID); exists {
		fmt.Printf("✅ 工具 %s 已缓存\n", toolID)
		fmt.Printf("   缓存的 Profile: %s\n", cached.Profile)
		fmt.Printf("   已验证: %v\n", cached.Verified)
	}
	
	fmt.Println("\n=== 演示完成 ===")
}
