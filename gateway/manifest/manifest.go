package manifest

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

// ManifestVerifier 工具 Manifest 校验器
// 职责：防止工具身份伪造，验证工具 manifest 的数字签名及来源
type ManifestVerifier struct {
	trustedRegistries []string           // 受信任的 Registry 列表
	publicKeyCache    map[string]string  // 公钥缓存 (tool_id -> public_key)
	manifestCache     map[string]*Manifest // Manifest 缓存 (tool_id -> manifest)
	cacheMutex        sync.RWMutex       // 缓存锁
}

// Manifest 工具清单结构
type Manifest struct {
	// 基本信息
	ToolID      string    `json:"tool_id"`      // 工具唯一标识
	Name        string    `json:"name"`         // 工具名称
	Version     string    `json:"version"`      // 版本号
	Description string    `json:"description"`  // 工具描述
	
	// Profile 和安全策略
	Profile      string   `json:"profile"`       // Profile 类型: A/B/C
	Capabilities []string `json:"capabilities"`  // 能力列表 (read, write, execute)
	Scopes       []string `json:"scopes"`        // 授权 scope 列表
	
	// 发布者和签名信息
	Publisher    Publisher `json:"publisher"`     // 发布者信息
	Signature    string    `json:"signature"`     // 数字签名 (Base64)
	ServerKeys   []string  `json:"server_keys"`   // 服务器公钥列表
	
	// Registry 信息
	RegistryURL  string    `json:"registry_url"`  // 来源 Registry URL
	PublishedAt  time.Time `json:"published_at"`  // 发布时间
	
	// 内部字段
	RawJSON      []byte    `json:"-"`             // 原始 JSON（用于签名验证）
	Verified     bool      `json:"-"`             // 是否已验证
}

// Publisher 发布者信息
type Publisher struct {
	Name      string `json:"name"`       // 发布者名称
	Email     string `json:"email"`      // 发布者邮箱
	PublicKey string `json:"public_key"` // 发布者公钥
}

// NewManifestVerifier 创建 Manifest 校验器实例
func NewManifestVerifier(trustedRegistries []string) *ManifestVerifier {
	if trustedRegistries == nil {
		trustedRegistries = []string{
			"https://registry.mcp-authz.io",
			"https://trusted-tools.example.com",
		}
	}
	
	return &ManifestVerifier{
		trustedRegistries: trustedRegistries,
		publicKeyCache:    make(map[string]string),
		manifestCache:     make(map[string]*Manifest),
	}
}

// LoadManifest 从文件加载工具 manifest
func (m *ManifestVerifier) LoadManifest(filePath string) (*Manifest, error) {
	log.Printf("[Manifest] Loading manifest from: %s\n", filePath)
	
	// 读取文件
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read manifest file: %w", err)
	}
	
	// 解析 JSON
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse manifest JSON: %w", err)
	}
	
	// 保存原始 JSON（用于签名验证）
	manifest.RawJSON = data
	
	// 验证必填字段
	if err := m.validateRequiredFields(&manifest); err != nil {
		return nil, fmt.Errorf("manifest validation failed: %w", err)
	}
	
	log.Printf("[Manifest] Successfully loaded manifest for tool: %s (Profile: %s)\n", 
		manifest.ToolID, manifest.Profile)
	
	return &manifest, nil
}

// validateRequiredFields 验证必填字段
func (m *ManifestVerifier) validateRequiredFields(manifest *Manifest) error {
	if manifest.ToolID == "" {
		return fmt.Errorf("tool_id is required")
	}
	if manifest.Profile == "" {
		return fmt.Errorf("profile is required")
	}
	if manifest.Profile != "A" && manifest.Profile != "B" && manifest.Profile != "C" {
		return fmt.Errorf("invalid profile: %s (must be A, B, or C)", manifest.Profile)
	}
	if len(manifest.Capabilities) == 0 {
		return fmt.Errorf("capabilities is required")
	}
	return nil
}

// VerifyManifest 验证工具 manifest 的签名和来源
func (m *ManifestVerifier) VerifyManifest(manifest *Manifest) error {
	log.Printf("[Manifest] Verifying manifest for tool: %s\n", manifest.ToolID)
	
	// TODO: 实现数字签名校验
	// 1. 从 manifest 中提取签名
	// 2. 使用发布者公钥验证签名
	// 3. 验证签名覆盖的内容（RawJSON 的 canonical form）
	if err := m.verifySignature(manifest); err != nil {
		return fmt.Errorf("signature verification failed: %w", err)
	}
	
	// TODO: 验证 tool_id 与公钥绑定关系
	// 确保 tool_id 与声明的公钥匹配
	if err := m.verifyToolIDBinding(manifest); err != nil {
		return fmt.Errorf("tool_id binding verification failed: %w", err)
	}
	
	// TODO: 验证 manifest 是否来自受信 Registry
	if err := m.verifyRegistrySource(manifest); err != nil {
		return fmt.Errorf("registry source verification failed: %w", err)
	}
	
	// TODO: 验证 Profile 与 capabilities 的一致性
	// 例如：C-profile 必须声明 write/execute 能力
	if err := m.verifyProfileConsistency(manifest); err != nil {
		return fmt.Errorf("profile consistency check failed: %w", err)
	}
	
	manifest.Verified = true
	log.Printf("[Manifest] Manifest verified successfully for tool: %s\n", manifest.ToolID)
	
	// 缓存已验证的 manifest
	m.cacheManifest(manifest)
	
	return nil
}

// verifySignature 验证数字签名（占位实现）
func (m *ManifestVerifier) verifySignature(manifest *Manifest) error {
	// TODO: 实现完整的签名验证逻辑
	// 1. 提取签名字段
	// 2. 生成 manifest 的 canonical JSON（排除 signature 字段）
	// 3. 使用 publisher.public_key 验证签名
	// 4. 支持多种签名算法（RSA, ECDSA, Ed25519）
	
	if manifest.Signature == "" {
		log.Printf("[Manifest] WARNING: No signature found for tool: %s (skipping verification)\n", 
			manifest.ToolID)
		return nil // 占位：暂不强制要求签名
	}
	
	if manifest.Publisher.PublicKey == "" {
		return fmt.Errorf("publisher public_key is required for signature verification")
	}
	
	// 安全地打印公钥前缀
	keyPrefix := manifest.Publisher.PublicKey
	if len(keyPrefix) > 20 {
		keyPrefix = keyPrefix[:20]
	}
	log.Printf("[Manifest] TODO: Verify signature with public key: %s...\n", keyPrefix)
	
	return nil
}

// verifyToolIDBinding 验证 tool_id 与公钥绑定（占位实现）
func (m *ManifestVerifier) verifyToolIDBinding(manifest *Manifest) error {
	// TODO: 实现 tool_id 与公钥的绑定验证
	// 1. 计算 tool_id 应有的值（例如：公钥哈希）
	// 2. 验证 manifest 中的 tool_id 与计算值匹配
	// 3. 防止 tool_id 伪造
	
	log.Printf("[Manifest] TODO: Verify tool_id binding for: %s\n", manifest.ToolID)
	
	// 占位：检查缓存中是否已有不同公钥的相同 tool_id
	m.cacheMutex.RLock()
	if cachedKey, exists := m.publicKeyCache[manifest.ToolID]; exists {
		if cachedKey != manifest.Publisher.PublicKey {
			m.cacheMutex.RUnlock()
			return fmt.Errorf("tool_id conflict: different public key for same tool_id")
		}
	}
	m.cacheMutex.RUnlock()
	
	return nil
}

// verifyRegistrySource 验证 Registry 来源（占位实现）
func (m *ManifestVerifier) verifyRegistrySource(manifest *Manifest) error {
	// TODO: 实现 Registry 来源验证
	// 1. 检查 registry_url 是否在受信列表中
	// 2. 可选：通过 HTTPS 请求验证 manifest 确实来自该 Registry
	// 3. 验证 Registry 的证书和身份
	
	if manifest.RegistryURL == "" {
		log.Printf("[Manifest] WARNING: No registry_url specified for tool: %s\n", 
			manifest.ToolID)
		return nil // 占位：暂不强制要求 registry_url
	}
	
	// 检查是否在受信 Registry 列表中
	trusted := false
	for _, trustedURL := range m.trustedRegistries {
		if manifest.RegistryURL == trustedURL {
			trusted = true
			break
		}
	}
	
	if !trusted {
		log.Printf("[Manifest] WARNING: Registry not trusted: %s (tool: %s)\n", 
			manifest.RegistryURL, manifest.ToolID)
		// 占位：暂不拒绝非受信 Registry
	}
	
	log.Printf("[Manifest] TODO: Verify registry source: %s\n", manifest.RegistryURL)
	
	return nil
}

// verifyProfileConsistency 验证 Profile 与 capabilities 的一致性
func (m *ManifestVerifier) verifyProfileConsistency(manifest *Manifest) error {
	// TODO: 实现完整的 Profile 一致性检查
	// A-profile: 只读操作，公共资源
	// B-profile: 私有只读，高隐私
	// C-profile: 写操作或执行操作
	
	hasWrite := false
	hasExecute := false
	
	for _, cap := range manifest.Capabilities {
		if cap == "write" {
			hasWrite = true
		}
		if cap == "execute" {
			hasExecute = true
		}
	}
	
	// C-profile 必须有 write 或 execute 能力
	if manifest.Profile == "C" && !hasWrite && !hasExecute {
		return fmt.Errorf("C-profile requires write or execute capability")
	}
	
	// A-profile 不应该有 write 或 execute 能力
	if manifest.Profile == "A" && (hasWrite || hasExecute) {
		log.Printf("[Manifest] WARNING: A-profile should not have write/execute capability (tool: %s)\n", 
			manifest.ToolID)
	}
	
	log.Printf("[Manifest] Profile consistency check passed for tool: %s (Profile: %s)\n", 
		manifest.ToolID, manifest.Profile)
	
	return nil
}

// cacheManifest 缓存已验证的 manifest
func (m *ManifestVerifier) cacheManifest(manifest *Manifest) {
	m.cacheMutex.Lock()
	defer m.cacheMutex.Unlock()
	
	m.manifestCache[manifest.ToolID] = manifest
	m.publicKeyCache[manifest.ToolID] = manifest.Publisher.PublicKey
	
	log.Printf("[Manifest] Cached manifest for tool: %s\n", manifest.ToolID)
}

// GetCachedManifest 获取缓存的 manifest
func (m *ManifestVerifier) GetCachedManifest(toolID string) (*Manifest, bool) {
	m.cacheMutex.RLock()
	defer m.cacheMutex.RUnlock()
	
	manifest, exists := m.manifestCache[toolID]
	return manifest, exists
}

// VerifyTool 验证工具（对外公共接口）
// 从文件加载并验证工具的 manifest
func (m *ManifestVerifier) VerifyTool(toolID string, manifestFile string) (bool, error) {
	log.Printf("[Manifest] Verifying tool: %s from file: %s\n", toolID, manifestFile)
	
	// 检查缓存
	if cached, exists := m.GetCachedManifest(toolID); exists && cached.Verified {
		log.Printf("[Manifest] Using cached manifest for tool: %s\n", toolID)
		return true, nil
	}
	
	// 加载 manifest
	manifest, err := m.LoadManifest(manifestFile)
	if err != nil {
		return false, fmt.Errorf("failed to load manifest: %w", err)
	}
	
	// 验证 tool_id 匹配
	if manifest.ToolID != toolID {
		return false, fmt.Errorf("tool_id mismatch: expected %s, got %s", 
			toolID, manifest.ToolID)
	}
	
	// 验证 manifest
	if err := m.VerifyManifest(manifest); err != nil {
		return false, fmt.Errorf("manifest verification failed: %w", err)
	}
	
	return true, nil
}

// GetManifestProfile 获取工具的 Profile 类型
func (m *ManifestVerifier) GetManifestProfile(toolID string) (string, error) {
	manifest, exists := m.GetCachedManifest(toolID)
	if !exists {
		return "", fmt.Errorf("manifest not found for tool: %s", toolID)
	}
	return manifest.Profile, nil
}

// GetManifestCapabilities 获取工具的 capabilities
func (m *ManifestVerifier) GetManifestCapabilities(toolID string) ([]string, error) {
	manifest, exists := m.GetCachedManifest(toolID)
	if !exists {
		return nil, fmt.Errorf("manifest not found for tool: %s", toolID)
	}
	return manifest.Capabilities, nil
}

// GetManifestScopes 获取工具的 scopes
func (m *ManifestVerifier) GetManifestScopes(toolID string) ([]string, error) {
	manifest, exists := m.GetCachedManifest(toolID)
	if !exists {
		return nil, fmt.Errorf("manifest not found for tool: %s", toolID)
	}
	return manifest.Scopes, nil
}
