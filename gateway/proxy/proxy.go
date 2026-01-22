package proxy

// ProxyHandler MCP 请求转发处理器
// 职责：安全转发 MCP 请求，注入 token，生成请求级签名，保证完整性和防重放
// TODO: 实现安全请求转发逻辑
type ProxyHandler struct {
	// TODO: 添加字段
	// - HTTP 客户端
	// - 签名密钥
	// - Nonce 管理器
}

// NewProxyHandler 创建代理处理器实例
// TODO: 初始化 HTTP 客户端和签名组件
func NewProxyHandler() *ProxyHandler {
	return &ProxyHandler{}
}

// ForwardRequest 转发 MCP 请求到后端 MCP Server
// TODO: 实现请求转发逻辑
func (p *ProxyHandler) ForwardRequest() error {
	// TODO: 注入 Gateway 颁发的 token
	// TODO: 生成请求级签名（nonce + timestamp）
	// TODO: 对 MCP 请求进行 canonicalization
	// TODO: 确保请求完整性和防重放
	// TODO: 隐藏真实 OAuth token 细节
	return nil
}

// SignRequest 对请求进行签名
// TODO: 实现请求签名逻辑
func (p *ProxyHandler) SignRequest(request interface{}, nonce string, timestamp int64) (string, error) {
	// TODO: 生成请求的规范化表示
	// TODO: 添加 nonce 和 timestamp
	// TODO: 使用私钥签名
	// TODO: C-profile 每次调用必须带请求签名
	return "", nil
}

// VerifyResponse 验证响应完整性
// TODO: 实现响应验证逻辑
func (p *ProxyHandler) VerifyResponse(response interface{}) error {
	// TODO: 验证响应签名
	// TODO: 防止响应篡改
	return nil
}

// InjectToken 注入 Token 到请求头
// TODO: 根据 Profile 选择注入方式
func (p *ProxyHandler) InjectToken(token string, profile string) error {
	// TODO: A-profile: API Key 方式
	// TODO: B-profile: Bearer Token
	// TODO: C-profile: PoP Token with signature
	return nil
}
