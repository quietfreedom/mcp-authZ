package tests

import (
	"testing"
	"time"

	"github.com/mcp-authz/gateway/audit"
	"github.com/mcp-authz/gateway/revoke"
)

// TestRevocationRule_Creation 测试：创建撤销规则
//
// 场景：为特定 Token 创建撤销规则
// 预期：规则包含正确的 ID、时间戳和参数
func TestRevocationRule_Creation(t *testing.T) {
	before := time.Now().Add(24 * time.Hour)
	after := time.Now()

	rule := revoke.NewRevocationRule("tool1", "scope1", "token1", before, after)

	if rule.RuleID == "" {
		t.Error("RuleID should not be empty")
	}
	if rule.ToolID != "tool1" {
		t.Errorf("Expected ToolID tool1, got %s", rule.ToolID)
	}
	if rule.CreatedAt.IsZero() {
		t.Error("CreatedAt should not be zero")
	}

	t.Log("✓ RevocationRule created successfully")
}

// TestRevocationRule_Validation 测试：撤销规则验证
//
// 场景：验证规则必须包含至少一个撤销条件
// 预期：空规则返回错误，有效规则通过验证
func TestRevocationRule_Validation(t *testing.T) {
	tests := []struct {
		name    string
		rule    *revoke.RevocationRule
		wantErr bool
	}{
		{
			name: "Valid rule with ToolID",
			rule: &revoke.RevocationRule{
				RuleID: "rule1",
				ToolID: "tool1",
			},
			wantErr: false,
		},
		{
			name: "Valid rule with TokenID",
			rule: &revoke.RevocationRule{
				RuleID:  "rule1",
				TokenID: "token1",
			},
			wantErr: false,
		},
		{
			name: "Invalid rule - all fields empty",
			rule: &revoke.RevocationRule{
				RuleID: "rule1",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.rule.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	t.Log("✓ RevocationRule validation working correctly")
}

// TestRevocationEngine_AddAndCheck 测试：撤销引擎
//
// 场景：向引擎添加撤销规则并检查 Token 是否被撤销
// 预期：匹配规则的 Token 被标记为已撤销
func TestRevocationEngine_AddAndCheck(t *testing.T) {
	engine := revoke.NewEngine()

	// 创建一个撤销规则
	rule := revoke.NewRevocationRule("", "", "token1", time.Time{}, time.Time{})
	err := engine.AddRule(*rule)
	if err != nil {
		t.Fatalf("AddRule() error = %v", err)
	}

	// token1 应该被撤销
	if !engine.CheckRevocation("token1") {
		t.Error("Expected token1 to be revoked")
	}

	// token2 不应该被撤销
	if engine.CheckRevocation("token2") {
		t.Error("Expected token2 to NOT be revoked")
	}

	t.Log("✓ RevocationEngine correctly identifies revoked tokens")
}

// TestRevocationEngine_TimeBasedRevocation 测试：基于时间的撤销
//
// 场景：创建有时间限制的撤销规则
// 预期：Token 在时间范围内被撤销，超出范围后不被撤销
func TestRevocationEngine_TimeBasedRevocation(t *testing.T) {
	engine := revoke.NewEngine()
	now := time.Now().UTC()
	before := now.Add(1 * time.Hour)
	after := now.Add(-1 * time.Hour)

	rule := revoke.NewRevocationRule("", "", "token1", before, after)
	engine.AddRule(*rule)

	// 在有效时间范围内应该被撤销
	if !engine.CheckRevocationAtTime("token1", now) {
		t.Error("Expected token1 to be revoked at current time")
	}

	// 在过期时间后应该不被撤销
	futureTime := before.Add(1 * time.Second)
	if engine.CheckRevocationAtTime("token1", futureTime) {
		t.Error("Expected token1 to NOT be revoked after expiry")
	}

	t.Log("✓ Time-based revocation working correctly")
}

// TestRevocationStore_SaveAndRetrieve 测试：撤销规则存储
//
// 场景：保存和检索撤销规则
// 预期：规则被正确存储和检索
func TestRevocationStore_SaveAndRetrieve(t *testing.T) {
	store := revoke.NewStore()

	rule1 := revoke.NewRevocationRule("tool1", "scope1", "", time.Time{}, time.Time{})
	rule2 := revoke.NewRevocationRule("tool2", "scope2", "", time.Time{}, time.Time{})

	err := store.SaveRevocation(*rule1)
	if err != nil {
		t.Fatalf("SaveRevocation() error = %v", err)
	}

	err = store.SaveRevocation(*rule2)
	if err != nil {
		t.Fatalf("SaveRevocation() error = %v", err)
	}

	// 检索规则
	retrieved, err := store.GetRevocation(rule1.RuleID)
	if err != nil {
		t.Fatalf("GetRevocation() error = %v", err)
	}

	if retrieved.RuleID != rule1.RuleID {
		t.Errorf("Expected RuleID %s, got %s", rule1.RuleID, retrieved.RuleID)
	}

	// 列出所有规则
	rules := store.ListRevocations()
	if len(rules) != 2 {
		t.Errorf("Expected 2 rules, got %d", len(rules))
	}

	t.Log("✓ RevocationStore save and retrieve working correctly")
}

// TestRevocationAPI_RevokeToken 测试：撤销 Token API
//
// 场景：通过 API 撤销特定 Token
// 预期：Token 被立即标记为已撤销
func TestRevocationAPI_RevokeToken(t *testing.T) {
	engine := revoke.NewEngine()
	store := revoke.NewStore()
	api := revoke.NewDefaultAPI(engine, store)

	tokenID := "user123_token"

	// 初始不被撤销
	if api.CheckTokenRevoked(tokenID) {
		t.Error("Token should not be revoked initially")
	}

	// 撤销 Token
	err := api.RevokeToken(tokenID)
	if err != nil {
		t.Fatalf("RevokeToken() error = %v", err)
	}

	// 现在应该被撤销
	if !api.CheckTokenRevoked(tokenID) {
		t.Error("Expected token to be revoked after RevokeToken()")
	}

	t.Log("✓ RevokeToken API working correctly")
}

// TestRevocationAPI_RevokeScope 测试：按 Scope 撤销
//
// 场景：撤销特定 scope 下的所有 Token
// 预期：该 scope 下的所有 Token 都被标记为已撤销
func TestRevocationAPI_RevokeScope(t *testing.T) {
	engine := revoke.NewEngine()
	store := revoke.NewStore()
	api := revoke.NewDefaultAPI(engine, store)

	scope := "admin-scope"

	// 撤销 scope
	err := api.RevokeScope(scope)
	if err != nil {
		t.Fatalf("RevokeScope() error = %v", err)
	}

	// 该 scope 中的任何 Token 都应该被撤销
	if !api.CheckTokenRevoked("any-token") {
		t.Error("Expected any-token in admin-scope to be revoked")
	}

	// 验证规则存储
	rules := store.ListRevocationsByScope(scope)
	if len(rules) != 1 {
		t.Errorf("Expected 1 rule for scope, got %d", len(rules))
	}

	t.Log("✓ RevokeScope API working correctly")
}

// TestRevocationStore_PurgeExpired 测试：清理过期规则
//
// 场景：清理已过期的撤销规则
// 预期：只有过期的规则被移除
func TestRevocationStore_PurgeExpired(t *testing.T) {
	store := revoke.NewStore()
	now := time.Now().UTC()

	// 创建已过期的规则（before 时间已过）
	// 参数顺序: toolID, scope, tokenID, before, after
	expiredRule := revoke.NewRevocationRule("tool1", "scope1", "", now.Add(-30*time.Minute), now.Add(-1*time.Hour))

	// 创建有效的规则（before 时间未来）
	activeRule := revoke.NewRevocationRule("tool2", "scope1", "", now.Add(1*time.Hour), now.Add(-30*time.Minute))

	store.SaveRevocation(*expiredRule)
	store.SaveRevocation(*activeRule)

	if len(store.ListRevocations()) != 2 {
		t.Errorf("Expected 2 rules before purge, got %d", len(store.ListRevocations()))
	}

	// 清理过期规则
	purged := store.PurgeExpiredRevocations()
	if purged != 1 {
		t.Errorf("Expected 1 rule to be purged, got %d", purged)
	}

	remaining := store.ListRevocations()
	if len(remaining) != 1 {
		t.Errorf("Expected 1 rule after purge, got %d", len(remaining))
	}

	t.Log("✓ Purge expired revocations working correctly")
}

// TestRevocationEngine_MultipleRules 测试：多个撤销规则
//
// 场景：引擎包含多个规则，检查 Token 是否匹配任何规则
// 预期：只要匹配任何规则，Token 就被标记为已撤销
func TestRevocationEngine_MultipleRules(t *testing.T) {
	engine := revoke.NewEngine()

	// 按 Token 撤销
	rule1 := revoke.NewRevocationRule("", "", "token1", time.Time{}, time.Time{})
	// 按 Scope 撤销
	rule2 := revoke.NewRevocationRule("", "scope2", "", time.Time{}, time.Time{})
	// 按 Tool 撤销
	rule3 := revoke.NewRevocationRule("tool3", "", "", time.Time{}, time.Time{})

	engine.AddRule(*rule1)
	engine.AddRule(*rule2)
	engine.AddRule(*rule3)

	// token1 匹配 rule1
	if !engine.CheckRevocation("token1") {
		t.Error("Expected token1 to be revoked (rule1)")
	}

	// 任何 token 都匹配 rule2 和 rule3
	if !engine.CheckRevocation("token-any") {
		t.Error("Expected token-any to be revoked (rule2/rule3)")
	}

	rules := engine.GetRules()
	if len(rules) != 3 {
		t.Errorf("Expected 3 rules, got %d", len(rules))
	}

	t.Log("✓ Multiple rules in engine working correctly")
}

// TestAuditAndRevoke_Integration 测试：审计和撤销联动
//
// 场景：记录 Token 撤销事件到审计日志，同时更新撤销引擎
// 预期：撤销操作被记录，Token 状态更新
func TestAuditAndRevoke_Integration(t *testing.T) {
	// 初始化审计记录器
	recorder := audit.NewMemoryRecorder()
	if recorder == nil {
		t.Fatal("Failed to create MemoryRecorder")
	}

	// 初始化撤销引擎和 API
	engine := revoke.NewEngine()
	store := revoke.NewStore()
	api := revoke.NewDefaultAPI(engine, store)

	tokenID := "integration_test_token"

	// 1. 记录 Token 发行事件
	issuanceEvent := audit.NewAuditEvent(audit.TOKEN_ISSUED, "tool1", "scope1", "Token issued")
	issuanceEvent.TokenID = tokenID
	recorder.Record(*issuanceEvent)

	// 2. 撤销 Token
	err := api.RevokeToken(tokenID)
	if err != nil {
		t.Fatalf("RevokeToken() error = %v", err)
	}

	// 3. 记录 Token 撤销事件
	revocationEvent := audit.NewAuditEvent(audit.TOKEN_REVOKED, "tool1", "scope1", "Token revoked")
	revocationEvent.TokenID = tokenID
	recorder.Record(*revocationEvent)

	// 4. 验证撤销状态
	if !api.CheckTokenRevoked(tokenID) {
		t.Error("Expected token to be revoked")
	}

	// 5. 验证审计日志
	tokenEvents := recorder.GetEventsByToken(tokenID)
	if len(tokenEvents) != 2 {
		t.Errorf("Expected 2 events for token, got %d", len(tokenEvents))
	}

	// 验证事件类型
	if tokenEvents[0].EventType != audit.TOKEN_ISSUED {
		t.Errorf("Expected first event to be TOKEN_ISSUED, got %s", tokenEvents[0].EventType)
	}

	if tokenEvents[1].EventType != audit.TOKEN_REVOKED {
		t.Errorf("Expected second event to be TOKEN_REVOKED, got %s", tokenEvents[1].EventType)
	}

	// 6. 验证撤销规则存储
	rules := store.ListRevocations()
	if len(rules) == 0 {
		t.Error("Expected revocation rules to be stored")
	}

	t.Log("✓ Audit and Revoke integration working correctly")
}
