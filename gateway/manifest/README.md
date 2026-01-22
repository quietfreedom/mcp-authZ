# Manifest 模块

## 模块职责

Manifest 模块负责防止工具身份伪造，验证工具的 Signed Manifest 及其来源。

### 核心功能：

1. **加载 Manifest**：从 JSON 文件读取工具清单
2. **验证签名**：校验 manifest 的数字签名（占位实现）
3. **tool_id 绑定验证**：确保 tool_id 与公钥绑定（占位实现）
4. **Registry 来源验证**：验证 manifest 是否来自受信 Registry（占位实现）
5. **Profile 一致性检查**：验证 Profile 与 capabilities 的一致性
6. **Manifest 缓存**：缓存已验证的 manifest 提高性能

## 模块边界（重要）

### Manifest 模块负责：
- ✅ 加载和解析 manifest JSON 文件
- ✅ 验证必填字段（tool_id、profile、capabilities）
- ✅ 验证 Profile 类型（A/B/C）
- ✅ 检查 Profile 与 capabilities 的一致性
- ✅ 缓存已验证的 manifest
- ✅ 提供工具信息查询接口

### Manifest 模块不负责：
- ❌ OAuth 授权流程
- ❌ 请求签名和完整性校验
- ❌ 授权决策（ALLOW/DENY）
- ❌ Token 管理

## 核心结构

### ManifestVerifier

```go
type ManifestVerifier struct {
    trustedRegistries []string              // 受信任的 Registry 列表
    publicKeyCache    map[string]string     // 公钥缓存
    manifestCache     map[string]*Manifest  // Manifest 缓存
    cacheMutex        sync.RWMutex          // 缓存锁
}
```

### Manifest

```go
type Manifest struct {
    // 基本信息
    ToolID      string   // 工具唯一标识
    Name        string   // 工具名称
    Version     string   // 版本号
    Description string   // 工具描述
    
    // Profile 和安全策略
    Profile      string   // Profile 类型: A/B/C
    Capabilities []string // 能力列表 (read, write, execute)
    Scopes       []string // 授权 scope 列表
    
    // 发布者和签名信息
    Publisher    Publisher // 发布者信息
    Signature    string    // 数字签名
    ServerKeys   []string  // 服务器公钥列表
    
    // Registry 信息
    RegistryURL  string    // 来源 Registry URL
    PublishedAt  time.Time // 发布时间
    
    // 内部字段
    RawJSON      []byte    // 原始 JSON（用于签名验证）
    Verified     bool      // 是否已验证
}
```

## Profile 类型约束

### A-profile（低风险）
- 只读操作、公共资源
- **Capabilities**: read
- **要求**: 可选签名，允许 Host 级 API Key

### B-profile（中风险）
- 私有只读、高隐私
- **Capabilities**: read
- **要求**: 用户级 OAuth token，建议 PoP/mTLS 绑定

### C-profile（高风险）
- 写操作或执行操作
- **Capabilities**: write 或 execute（必须至少有一个）
- **要求**: 强制 PoP/mTLS token，请求签名，HITL

## 公共 API

### 创建验证器

```go
verifier := manifest.NewManifestVerifier([]string{
    "https://registry.mcp-authz.io",
    "https://trusted-tools.example.com",
})
```

### 验证工具

```go
verified, err := verifier.VerifyTool(toolID, manifestFile)
if err != nil {
    log.Fatalf("Verification failed: %v", err)
}
```

### 获取工具信息

```go
// 获取 Profile
profile, err := verifier.GetManifestProfile(toolID)

// 获取 Capabilities
capabilities, err := verifier.GetManifestCapabilities(toolID)

// 获取 Scopes
scopes, err := verifier.GetManifestScopes(toolID)

// 获取缓存的 manifest
manifest, exists := verifier.GetCachedManifest(toolID)
```

## Manifest 文件格式

示例 manifest JSON：

```json
{
  "tool_id": "file-reader-tool-001",
  "name": "File Reader Tool",
  "version": "1.0.0",
  "description": "A simple file reading tool",
  "profile": "A",
  "capabilities": ["read"],
  "scopes": ["files:read", "config:read"],
  "publisher": {
    "name": "Publisher Name",
    "email": "publisher@example.com",
    "public_key": "-----BEGIN PUBLIC KEY-----\n...\n-----END PUBLIC KEY-----"
  },
  "signature": "Base64EncodedSignature==",
  "server_keys": ["server-key-1"],
  "registry_url": "https://registry.mcp-authz.io",
  "published_at": "2026-01-15T10:00:00Z"
}
```

## 使用示例

参见 [examples/manifest_demo.go](../examples/manifest_demo.go)：

```go
// 创建验证器
verifier := manifest.NewManifestVerifier(nil)

// 验证工具
verified, err := verifier.VerifyTool("file-reader-tool-001", "path/to/manifest.json")

// 获取工具信息
if verified {
    profile, _ := verifier.GetManifestProfile("file-reader-tool-001")
    fmt.Printf("Profile: %s\n", profile)
}
```

## 测试

运行所有测试：

```bash
go test ./tests -v -run "^Test.*Manifest"
```

### 测试覆盖

当前测试覆盖的场景：

- ✅ 创建 ManifestVerifier
- ✅ 加载有效的 manifest 文件
- ✅ 加载不存在的文件（错误处理）
- ✅ 加载无效 JSON（错误处理）
- ✅ 缺少必填字段（tool_id、profile、capabilities）
- ✅ 无效的 Profile 类型
- ✅ 成功验证 manifest
- ✅ Profile 一致性检查（C-profile 需要 write/execute）
- ✅ VerifyTool 公共接口
- ✅ tool_id 不匹配检测
- ✅ 获取 Profile、Capabilities、Scopes
- ✅ Manifest 缓存功能

**测试结果**: 10/10 tests passed

## 安全检查清单

### 已实现（占位）

1. ✅ **必填字段验证**：tool_id、profile、capabilities
2. ✅ **Profile 类型验证**：只允许 A/B/C
3. ✅ **Profile 一致性检查**：C-profile 必须有 write/execute
4. ✅ **Manifest 缓存**：避免重复加载
5. ✅ **tool_id 冲突检测**：同一 tool_id 不能对应不同公钥

### 待完整实现（TODO）

1. ⏳ **数字签名验证**：使用发布者公钥验证签名
2. ⏳ **tool_id 绑定验证**：验证 tool_id 与公钥的绑定关系
3. ⏳ **Registry 来源验证**：通过 HTTPS 验证 manifest 确实来自 Registry
4. ⏳ **公钥管理**：从受信 CA 或 Registry 获取公钥
5. ⏳ **Manifest 撤销检查**：检查 manifest 是否被撤销
6. ⏳ **时间戳验证**：验证 published_at 时间有效性

## 与其他模块的集成

### Transport 模块
- Transport 接收请求后，从 params 中提取 tool_id
- 调用 Manifest.VerifyTool() 验证工具身份

### Policy 模块
- Policy 需要获取工具的 Profile 和 Capabilities
- 调用 GetManifestProfile() 和 GetManifestCapabilities()

### Authz 模块
- Authz 需要工具的 Scopes 信息
- 调用 GetManifestScopes() 获取授权范围

## 示例 Manifest 文件

项目提供了三个示例 manifest 文件：

- [examples/manifests/profile-a-tool.json](../examples/manifests/profile-a-tool.json) - A-profile 工具
- [examples/manifests/profile-b-tool.json](../examples/manifests/profile-b-tool.json) - B-profile 工具
- [examples/manifests/profile-c-tool.json](../examples/manifests/profile-c-tool.json) - C-profile 工具

## 后续开发

1. **实现完整签名验证**：支持 RSA、ECDSA、Ed25519 算法
2. **实现 tool_id 绑定**：基于公钥哈希生成 tool_id
3. **集成 Registry 服务**：从远程 Registry 拉取 manifest
4. **支持 Manifest 更新**：检测新版本并更新缓存
5. **实现 Manifest 撤销列表**：定期检查撤销状态
6. **添加 Manifest 过期机制**：基于 published_at 的有效期

## 安全注意事项

⚠️ **当前实现是占位版本**，用于验证架构设计，生产环境需要：

1. 实现完整的数字签名验证
2. 验证 tool_id 与公钥的加密绑定
3. 强制要求所有 manifest 来自受信 Registry
4. 实现 manifest 撤销检查机制
5. 添加时间戳验证防止重放攻击
