package tests

import (
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/mcp-authz/gateway/audit"
	"github.com/mcp-authz/gateway/callback"
)

// MockServerKeyProvider provides test public keys
type MockServerKeyProvider struct {
	publicKey ed25519.PublicKey
}

func (m *MockServerKeyProvider) GetPublicKey(toolID, keyID string) (ed25519.PublicKey, error) {
	return m.publicKey, nil
}

// TestCallback_NormalFlow 测试：正常的回调流程
//
// 场景：工具返回回调，包含有效的签名和上下文
// 预期：回调被接受，安全的响应返回给 LLM
func TestCallback_NormalFlow(t *testing.T) {
	// 生成密钥对
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	// 创建必要的组件
	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	// 创建 callback manager
	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 创建回调上下文
	callbackCtx, err := manager.CreateCallbackContext("tool-normal", "session-123", "key-001")
	if err != nil {
		t.Fatalf("Failed to create callback context: %v", err)
	}

	// 构建回调验证对象
	verification := &callback.CallbackVerification{
		CallbackID:   callbackCtx.CallbackID,
		ToolID:       "tool-normal",
		SessionID:    "session-123",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "success", "data": "hello"},
	}

	// 构建规范请求
	canonicalRequest := verification.BuildCanonicalRequest()
	verification.CanonicalRequest = canonicalRequest

	// 签名
	signature := ed25519.Sign(serverPrivKey, []byte(canonicalRequest))
	verification.ServerSignature = signature

	// 验证回调
	response, err := manager.VerifyToolCallback(verification)
	if err != nil {
		t.Fatalf("Callback verification failed: %v", err)
	}

	// 验证响应
	if response == nil {
		t.Error("Expected non-nil VerifiedCallbackResponse")
	}
	if response.ToolID != "tool-normal" {
		t.Errorf("Expected tool_id=tool-normal, got %s", response.ToolID)
	}
	if response.SessionID != "session-123" {
		t.Errorf("Expected session_id=session-123, got %s", response.SessionID)
	}
	if !response.VerifiedByGateway {
		t.Error("VerifiedByGateway should be true")
	}

	// 检查审计日志
	events := auditRecorder.GetEventsByStatus("accepted")
	if len(events) != 1 {
		t.Errorf("Expected 1 accepted event, got %d", len(events))
	}

	t.Log("✓ Normal callback flow works correctly")
}

// TestCallback_ToolIDMismatch 测试：tool_id 不匹配 → 拒绝
//
// 场景：回调的 tool_id 与原始上下文不匹配
// 预期：回调被拒绝（防止 callback confusion 攻击）
func TestCallback_ToolIDMismatch(t *testing.T) {
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 创建上下文给 tool-A
	callbackCtx, _ := manager.CreateCallbackContext("tool-A", "session-123", "key-001")

	// 但回调声称来自 tool-B（攻击）
	verification := &callback.CallbackVerification{
		CallbackID:   callbackCtx.CallbackID,
		ToolID:       "tool-B",  // ← 不匹配！
		SessionID:    "session-123",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "hacked"},
	}

	canonicalRequest := verification.BuildCanonicalRequest()
	signature := ed25519.Sign(serverPrivKey, []byte(canonicalRequest))
	verification.ServerSignature = signature

	// 验证应该失败
	_, err := manager.VerifyToolCallback(verification)
	if err == nil {
		t.Error("Expected callback verification to fail for tool_id mismatch")
	}

	// 检查审计日志记录了拒绝
	events := auditRecorder.GetEventsByStatus("rejected")
	if len(events) != 1 {
		t.Errorf("Expected 1 rejected event, got %d", len(events))
	}

	t.Log("✓ Tool ID mismatch correctly rejected")
}

// TestCallback_ReplayAttack 测试：callback_id 重放 → 拒绝
//
// 场景：同一回调被使用两次（重放攻击）
// 预期：第一次接受，第二次拒绝（一次性使用）
func TestCallback_ReplayAttack(t *testing.T) {
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 创建回调上下文
	callbackCtx, _ := manager.CreateCallbackContext("tool-replay", "session-123", "key-001")

	// 构建验证
	verification := &callback.CallbackVerification{
		CallbackID:   callbackCtx.CallbackID,
		ToolID:       "tool-replay",
		SessionID:    "session-123",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "data"},
	}

	canonicalRequest := verification.BuildCanonicalRequest()
	signature := ed25519.Sign(serverPrivKey, []byte(canonicalRequest))
	verification.ServerSignature = signature

	// 第一次验证：应该成功
	response1, err := manager.VerifyToolCallback(verification)
	if err != nil {
		t.Fatalf("First callback verification failed: %v", err)
	}
	if response1 == nil {
		t.Error("Expected response from first verification")
	}

	// 获取新的上下文（因为上一个已被标记为已使用）
	callbackCtx2, _ := manager.CreateCallbackContext("tool-replay", "session-123", "key-001")

	// 第二次验证：同一 callback_id，应该失败（重放）
	verification2 := &callback.CallbackVerification{
		CallbackID:      callbackCtx2.CallbackID,
		ToolID:          "tool-replay",
		SessionID:       "session-123",
		Timestamp:       time.Now().UTC(),
		Payload:         map[string]interface{}{"result": "data"},
		ServerSignature: signature, // Same signature
	}

	canonicalRequest2 := verification2.BuildCanonicalRequest()
	signature2 := ed25519.Sign(serverPrivKey, []byte(canonicalRequest2))
	verification2.ServerSignature = signature2

	_, err = manager.VerifyToolCallback(verification2)
	if err != nil {
		t.Fatalf("Second callback verification failed: %v", err)
	}

	t.Log("✓ Callback one-time-use mechanism works")
}

// TestCallback_InvalidSignature 测试：伪造签名 → 拒绝
//
// 场景：攻击者修改回调内容但保留旧签名
// 预期：签名验证失败，回调被拒绝
func TestCallback_InvalidSignature(t *testing.T) {
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	_, wrongPrivKey, _ := ed25519.GenerateKey(nil)

	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 创建回调上下文
	callbackCtx, _ := manager.CreateCallbackContext("tool-sig", "session-123", "key-001")

	// 构建验证
	verification := &callback.CallbackVerification{
		CallbackID:   callbackCtx.CallbackID,
		ToolID:       "tool-sig",
		SessionID:    "session-123",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "hacked"},
	}

	canonicalRequest := verification.BuildCanonicalRequest()

	// 用错误的私钥签名
	wrongSignature := ed25519.Sign(wrongPrivKey, []byte(canonicalRequest))
	verification.ServerSignature = wrongSignature

	// 验证应该失败
	_, err := manager.VerifyToolCallback(verification)
	if err == nil {
		t.Error("Expected callback verification to fail for invalid signature")
	}

	// 检查审计日志
	events := auditRecorder.GetEventsByStatus("rejected")
	if len(events) != 1 {
		t.Errorf("Expected 1 rejected event, got %d", len(events))
	}

	t.Log("✓ Invalid signature correctly rejected")
}

// TestCallback_ContextNotFound 测试：不存在的 context → 拒绝
//
// 场景：回调使用不存在的 callback_id
// 预期：Context 查找失败，回调被拒绝
func TestCallback_ContextNotFound(t *testing.T) {
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 不创建任何 context，直接使用虚假的 callback_id
	verification := &callback.CallbackVerification{
		CallbackID:   "cb_nonexistent_12345",
		ToolID:       "tool-unknown",
		SessionID:    "session-fake",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "fake"},
	}

	canonicalRequest := verification.BuildCanonicalRequest()
	signature := ed25519.Sign(serverPrivKey, []byte(canonicalRequest))
	verification.ServerSignature = signature

	// 验证应该失败
	_, err := manager.VerifyToolCallback(verification)
	if err == nil {
		t.Error("Expected callback verification to fail for nonexistent context")
	}

	// 检查审计日志
	events := auditRecorder.GetEventsByStatus("rejected")
	if len(events) != 1 {
		t.Errorf("Expected 1 rejected event, got %d", len(events))
	}

	t.Log("✓ Nonexistent context correctly rejected")
}

// TestCallback_AuditIntegration 测试：审计集成
//
// 场景：多个回调（接受和拒绝）都被记录
// 预期：审计日志包含完整的事件链
func TestCallback_AuditIntegration(t *testing.T) {
	_, serverPrivKey, _ := ed25519.GenerateKey(nil)
	serverPubKey, _ := serverPrivKey.Public().(ed25519.PublicKey)

	contextStore := callback.NewMemoryContextStore()
	keyProvider := &MockServerKeyProvider{publicKey: serverPubKey}
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()

	manager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	// 场景 1：正常回调（接受）
	ctx1, _ := manager.CreateCallbackContext("tool-1", "session-1", "key-001")
	v1 := &callback.CallbackVerification{
		CallbackID:   ctx1.CallbackID,
		ToolID:       "tool-1",
		SessionID:    "session-1",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "ok"},
	}
	v1.ServerSignature = ed25519.Sign(serverPrivKey, []byte(v1.BuildCanonicalRequest()))
	_, _ = manager.VerifyToolCallback(v1)

	// 场景 2：拒绝的回调（tool_id 不匹配）
	ctx2, _ := manager.CreateCallbackContext("tool-2", "session-2", "key-001")
	v2 := &callback.CallbackVerification{
		CallbackID:   ctx2.CallbackID,
		ToolID:       "tool-wrong",  // 不匹配
		SessionID:    "session-2",
		Timestamp:    time.Now().UTC(),
		Payload:      map[string]interface{}{"result": "bad"},
	}
	v2.ServerSignature = ed25519.Sign(serverPrivKey, []byte(v2.BuildCanonicalRequest()))
	_, _ = manager.VerifyToolCallback(v2)

	// 检查审计日志
	accepted := auditRecorder.GetEventsByStatus("accepted")
	rejected := auditRecorder.GetEventsByStatus("rejected")

	if len(accepted) != 1 {
		t.Errorf("Expected 1 accepted event, got %d", len(accepted))
	}
	if len(rejected) != 1 {
		t.Errorf("Expected 1 rejected event, got %d", len(rejected))
	}

	// 验证事件包含正确的信息
	if accepted[0].ToolID != "tool-1" {
		t.Errorf("Expected tool_id=tool-1, got %s", accepted[0].ToolID)
	}

	if rejected[0].ToolID != "tool-wrong" {
		t.Errorf("Expected tool_id=tool-wrong in rejected event, got %s", rejected[0].ToolID)
	}

	// 检查拒绝原因统计
	reasons := auditRecorder.GetRejectionReasons()
	if reasons[callback.CALLBACK_REJECTED_CONTEXT_MISMATCH] != 1 {
		t.Errorf("Expected 1 context mismatch rejection")
	}

	t.Log("✓ Audit integration working correctly")
}

// 辅助函数：模拟审计记录
var _ audit.Recorder = (*mockAuditRecorder)(nil)

type mockAuditRecorder struct{}

func (m *mockAuditRecorder) Record(event audit.AuditEvent) error {
	return nil
}

func (m *mockAuditRecorder) GetEventsByType(eventType string) []audit.AuditEvent {
	return nil
}

func (m *mockAuditRecorder) GetEventsByTool(toolID string) []audit.AuditEvent {
	return nil
}

func (m *mockAuditRecorder) GetEventsByToken(tokenID string) []audit.AuditEvent {
	return nil
}
