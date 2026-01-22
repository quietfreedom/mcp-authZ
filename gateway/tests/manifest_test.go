package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mcp-authz/gateway/manifest"
)

// TestNewManifestVerifier 测试创建 Manifest 校验器
func TestNewManifestVerifier(t *testing.T) {
	verifier := manifest.NewManifestVerifier(nil)
	
	if verifier == nil {
		t.Fatal("Failed to create ManifestVerifier")
	}
}

// TestLoadManifest_ValidFile 测试加载有效的 manifest 文件
func TestLoadManifest_ValidFile(t *testing.T) {
	// 创建临时 manifest 文件
	manifestData := map[string]interface{}{
		"tool_id":     "test-tool-001",
		"name":        "Test Tool",
		"version":     "1.0.0",
		"description": "A test tool",
		"profile":     "A",
		"capabilities": []string{"read"},
		"scopes":      []string{"files:read"},
		"publisher": map[string]string{
			"name":       "Test Publisher",
			"email":      "test@example.com",
			"public_key": "test-public-key",
		},
		"signature":     "test-signature",
		"server_keys":   []string{"key1", "key2"},
		"registry_url":  "https://registry.mcp-authz.io",
		"published_at":  time.Now().Format(time.RFC3339),
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	// 测试加载
	verifier := manifest.NewManifestVerifier(nil)
	m, err := verifier.LoadManifest(tmpFile)
	
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	
	// 验证字段
	if m.ToolID != "test-tool-001" {
		t.Errorf("Expected tool_id test-tool-001, got %s", m.ToolID)
	}
	
	if m.Profile != "A" {
		t.Errorf("Expected profile A, got %s", m.Profile)
	}
	
	if len(m.Capabilities) != 1 || m.Capabilities[0] != "read" {
		t.Errorf("Expected capabilities [read], got %v", m.Capabilities)
	}
	
	if len(m.RawJSON) == 0 {
		t.Error("RawJSON should not be empty")
	}
}

// TestLoadManifest_InvalidFile 测试加载不存在的文件
func TestLoadManifest_InvalidFile(t *testing.T) {
	verifier := manifest.NewManifestVerifier(nil)
	_, err := verifier.LoadManifest("/nonexistent/manifest.json")
	
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

// TestLoadManifest_InvalidJSON 测试加载无效的 JSON
func TestLoadManifest_InvalidJSON(t *testing.T) {
	// 创建无效 JSON 文件
	tmpFile := filepath.Join(os.TempDir(), "invalid-manifest.json")
	os.WriteFile(tmpFile, []byte("{invalid json}"), 0644)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	_, err := verifier.LoadManifest(tmpFile)
	
	if err == nil {
		t.Error("Expected error for invalid JSON")
	}
}

// TestLoadManifest_MissingRequiredFields 测试缺少必填字段
func TestLoadManifest_MissingRequiredFields(t *testing.T) {
	testCases := []struct {
		name    string
		missing string
		data    map[string]interface{}
	}{
		{
			name:    "Missing tool_id",
			missing: "tool_id",
			data: map[string]interface{}{
				"profile":      "A",
				"capabilities": []string{"read"},
			},
		},
		{
			name:    "Missing profile",
			missing: "profile",
			data: map[string]interface{}{
				"tool_id":      "test-tool",
				"capabilities": []string{"read"},
			},
		},
		{
			name:    "Missing capabilities",
			missing: "capabilities",
			data: map[string]interface{}{
				"tool_id": "test-tool",
				"profile": "A",
			},
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tmpFile := createTempManifest(t, tc.data)
			defer os.Remove(tmpFile)
			
			verifier := manifest.NewManifestVerifier(nil)
			_, err := verifier.LoadManifest(tmpFile)
			
			if err == nil {
				t.Errorf("Expected error for missing %s", tc.missing)
			}
		})
	}
}

// TestLoadManifest_InvalidProfile 测试无效的 Profile 类型
func TestLoadManifest_InvalidProfile(t *testing.T) {
	manifestData := map[string]interface{}{
		"tool_id":      "test-tool",
		"profile":      "X", // 无效的 profile
		"capabilities": []string{"read"},
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	_, err := verifier.LoadManifest(tmpFile)
	
	if err == nil {
		t.Error("Expected error for invalid profile")
	}
}

// TestVerifyManifest_Success 测试成功验证 manifest
func TestVerifyManifest_Success(t *testing.T) {
	manifestData := map[string]interface{}{
		"tool_id":     "test-tool-002",
		"name":        "Test Tool 2",
		"version":     "1.0.0",
		"profile":     "B",
		"capabilities": []string{"read"},
		"scopes":      []string{"user:read"},
		"publisher": map[string]string{
			"name":       "Publisher",
			"email":      "pub@example.com",
			"public_key": "public-key-123",
		},
		"signature":    "signature-123",
		"registry_url": "https://registry.mcp-authz.io",
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	m, err := verifier.LoadManifest(tmpFile)
	if err != nil {
		t.Fatalf("Failed to load manifest: %v", err)
	}
	
	// 验证 manifest
	err = verifier.VerifyManifest(m)
	if err != nil {
		t.Fatalf("Failed to verify manifest: %v", err)
	}
	
	// 检查是否已标记为已验证
	if !m.Verified {
		t.Error("Manifest should be marked as verified")
	}
}

// TestVerifyManifest_ProfileConsistency 测试 Profile 一致性检查
func TestVerifyManifest_ProfileConsistency(t *testing.T) {
	testCases := []struct {
		name         string
		profile      string
		capabilities []string
		shouldFail   bool
	}{
		{
			name:         "C-profile with write",
			profile:      "C",
			capabilities: []string{"read", "write"},
			shouldFail:   false,
		},
		{
			name:         "C-profile with execute",
			profile:      "C",
			capabilities: []string{"execute"},
			shouldFail:   false,
		},
		{
			name:         "C-profile without write/execute",
			profile:      "C",
			capabilities: []string{"read"},
			shouldFail:   true,
		},
		{
			name:         "A-profile with read only",
			profile:      "A",
			capabilities: []string{"read"},
			shouldFail:   false,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			manifestData := map[string]interface{}{
				"tool_id":      "test-tool-profile",
				"profile":      tc.profile,
				"capabilities": tc.capabilities,
				"publisher": map[string]string{
					"public_key": "key",
				},
			}
			
			tmpFile := createTempManifest(t, manifestData)
			defer os.Remove(tmpFile)
			
			verifier := manifest.NewManifestVerifier(nil)
			m, err := verifier.LoadManifest(tmpFile)
			if err != nil {
				t.Fatalf("Failed to load manifest: %v", err)
			}
			
			err = verifier.VerifyManifest(m)
			
			if tc.shouldFail && err == nil {
				t.Error("Expected verification to fail")
			}
			if !tc.shouldFail && err != nil {
				t.Errorf("Expected verification to succeed, got error: %v", err)
			}
		})
	}
}

// TestVerifyTool_Success 测试 VerifyTool 公共接口
func TestVerifyTool_Success(t *testing.T) {
	toolID := "test-tool-003"
	manifestData := map[string]interface{}{
		"tool_id":      toolID,
		"profile":      "B",
		"capabilities": []string{"read"},
		"publisher": map[string]string{
			"public_key": "key",
		},
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	verified, err := verifier.VerifyTool(toolID, tmpFile)
	
	if err != nil {
		t.Fatalf("VerifyTool failed: %v", err)
	}
	
	if !verified {
		t.Error("Tool should be verified")
	}
}

// TestVerifyTool_ToolIDMismatch 测试 tool_id 不匹配
func TestVerifyTool_ToolIDMismatch(t *testing.T) {
	manifestData := map[string]interface{}{
		"tool_id":      "actual-tool-id",
		"profile":      "A",
		"capabilities": []string{"read"},
		"publisher": map[string]string{
			"public_key": "key",
		},
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	verified, err := verifier.VerifyTool("expected-tool-id", tmpFile)
	
	if err == nil {
		t.Error("Expected error for tool_id mismatch")
	}
	
	if verified {
		t.Error("Tool should not be verified")
	}
}

// TestGetManifestProfile 测试获取工具 Profile
func TestGetManifestProfile(t *testing.T) {
	toolID := "test-tool-profile"
	manifestData := map[string]interface{}{
		"tool_id":      toolID,
		"profile":      "C",
		"capabilities": []string{"write"},
		"publisher": map[string]string{
			"public_key": "key",
		},
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	verifier.VerifyTool(toolID, tmpFile)
	
	// 获取 Profile
	profile, err := verifier.GetManifestProfile(toolID)
	if err != nil {
		t.Fatalf("Failed to get profile: %v", err)
	}
	
	if profile != "C" {
		t.Errorf("Expected profile C, got %s", profile)
	}
}

// TestManifestCaching 测试 manifest 缓存
func TestManifestCaching(t *testing.T) {
	toolID := "cached-tool"
	manifestData := map[string]interface{}{
		"tool_id":      toolID,
		"profile":      "A",
		"capabilities": []string{"read"},
		"publisher": map[string]string{
			"public_key": "key",
		},
	}
	
	tmpFile := createTempManifest(t, manifestData)
	defer os.Remove(tmpFile)
	
	verifier := manifest.NewManifestVerifier(nil)
	
	// 第一次验证（加载文件）
	verifier.VerifyTool(toolID, tmpFile)
	
	// 检查缓存
	cached, exists := verifier.GetCachedManifest(toolID)
	if !exists {
		t.Error("Manifest should be cached")
	}
	
	if cached.ToolID != toolID {
		t.Errorf("Cached manifest tool_id mismatch: expected %s, got %s", toolID, cached.ToolID)
	}
	
	// 第二次验证（使用缓存）
	verified, err := verifier.VerifyTool(toolID, tmpFile)
	if err != nil {
		t.Fatalf("Second verification failed: %v", err)
	}
	
	if !verified {
		t.Error("Cached tool should be verified")
	}
}

// Helper: 创建临时 manifest 文件
func createTempManifest(t *testing.T, data map[string]interface{}) string {
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal test data: %v", err)
	}
	
	tmpFile := filepath.Join(os.TempDir(), "test-manifest-"+time.Now().Format("20060102150405")+".json")
	
	if err := os.WriteFile(tmpFile, jsonData, 0644); err != nil {
		t.Fatalf("Failed to write temp file: %v", err)
	}
	
	return tmpFile
}

// TODO: 添加更多测试用例
// - 测试签名验证（需要实现签名逻辑后）
// - 测试 tool_id 与公钥绑定验证
// - 测试 Registry 来源验证
// - 测试并发访问缓存
// - 测试攻击场景（伪造签名、篡改 manifest 等）
