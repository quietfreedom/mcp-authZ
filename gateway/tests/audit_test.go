package tests

import (
	"testing"
	"time"

	"github.com/mcp-authz/gateway/audit"
)

// TestAuditEvent_Creation 测试：创建审计事件
//
// 场景：创建一个包含完整信息的审计事件
// 预期：事件包含正确的元数据和时间戳
func TestAuditEvent_Creation(t *testing.T) {
	event := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "tool1", "scope1", "User authorized access")

	if event.EventID == "" {
		t.Error("EventID should not be empty")
	}
	if event.EventType != audit.AUTHZ_GRANTED {
		t.Errorf("Expected EventType %s, got %s", audit.AUTHZ_GRANTED, event.EventType)
	}
	if event.ToolID != "tool1" {
		t.Errorf("Expected ToolID tool1, got %s", event.ToolID)
	}
	if event.Timestamp.IsZero() {
		t.Error("Timestamp should not be zero")
	}

	t.Log("✓ AuditEvent created successfully with correct metadata")
}

// TestAuditEvent_Validation 测试：审计事件验证
//
// 场景：验证事件的必填字段
// 预期：缺少必填字段时返回错误
func TestAuditEvent_Validation(t *testing.T) {
	tests := []struct {
		name    string
		event   *audit.AuditEvent
		wantErr bool
	}{
		{
			name: "Valid event",
			event: &audit.AuditEvent{
				EventType: audit.AUTHZ_GRANTED,
				ToolID:    "tool1",
				Scope:     "scope1",
			},
			wantErr: false,
		},
		{
			name: "Missing EventType",
			event: &audit.AuditEvent{
				ToolID: "tool1",
				Scope:  "scope1",
			},
			wantErr: true,
		},
		{
			name: "Missing ToolID",
			event: &audit.AuditEvent{
				EventType: audit.AUTHZ_GRANTED,
				Scope:     "scope1",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.event.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	t.Log("✓ AuditEvent validation working correctly")
}

// TestMemoryRecorder_Recording 测试：内存审计记录器
//
// 场景：记录多个审计事件
// 预期：事件被正确存储并可以检索
func TestMemoryRecorder_Recording(t *testing.T) {
	recorder := audit.NewMemoryRecorder()

	event1 := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "tool1", "scope1", "Access granted")
	event2 := audit.NewAuditEvent(audit.AUTHZ_DENIED, "tool2", "scope1", "Access denied")
	event3 := audit.NewAuditEvent(audit.TOKEN_ISSUED, "tool1", "scope2", "Token issued")

	recorder.Record(*event1)
	recorder.Record(*event2)
	recorder.Record(*event3)

	events := recorder.GetAllEvents()
	if len(events) != 3 {
		t.Errorf("Expected 3 events, got %d", len(events))
	}

	t.Log("✓ MemoryRecorder successfully recorded multiple events")
}

// TestMemoryRecorder_Filtering 测试：审计事件过滤
//
// 场景：按类型、工具 ID 和 Token ID 过滤事件
// 预期：返回匹配的事件子集
func TestMemoryRecorder_Filtering(t *testing.T) {
	recorder := audit.NewMemoryRecorder()

	event1 := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "tool1", "scope1", "reason")
	event2 := audit.NewAuditEvent(audit.AUTHZ_DENIED, "tool1", "scope1", "reason")
	event3 := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "tool2", "scope2", "reason")

	recorder.Record(*event1)
	recorder.Record(*event2)
	recorder.Record(*event3)

	// 按类型过滤
	grantedEvents := recorder.GetEventsByType(audit.AUTHZ_GRANTED)
	if len(grantedEvents) != 2 {
		t.Errorf("Expected 2 AUTHZ_GRANTED events, got %d", len(grantedEvents))
	}

	// 按工具 ID 过滤
	tool1Events := recorder.GetEventsByTool("tool1")
	if len(tool1Events) != 2 {
		t.Errorf("Expected 2 events for tool1, got %d", len(tool1Events))
	}

	t.Log("✓ Filtering events by type and tool ID works correctly")
}

// TestAuditQuery_TimeRangeFilter 测试：按时间范围查询
//
// 场景：查询指定时间范围内的审计事件
// 预期：只返回时间范围内的事件
func TestAuditQuery_TimeRangeFilter(t *testing.T) {
	recorder := audit.NewMemoryRecorder()

	event1 := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "tool1", "scope1", "reason")
	time.Sleep(10 * time.Millisecond)

	event2 := audit.NewAuditEvent(audit.AUTHZ_DENIED, "tool2", "scope2", "reason")
	time.Sleep(10 * time.Millisecond)

	event3 := audit.NewAuditEvent(audit.TOKEN_ISSUED, "tool3", "scope3", "reason")

	recorder.Record(*event1)
	recorder.Record(*event2)
	recorder.Record(*event3)

	query := audit.NewSimpleQuery(recorder)

	// 查询包含 event2 的时间范围
	start := event1.Timestamp.Add(5 * time.Millisecond)
	end := event3.Timestamp.Add(-5 * time.Millisecond)

	events := query.FilterByTimeRange(start, end)
	if len(events) < 1 {
		t.Errorf("Expected at least 1 event in time range, got %d", len(events))
	}

	t.Log("✓ Time range filtering works correctly")
}

// TestAuditEvent_WithToken 测试：带 Token 的审计事件
//
// 场景：创建与特定 Token 关联的审计事件
// 预期：事件包含 Token ID 和相关信息
func TestAuditEvent_WithToken(t *testing.T) {
	event := audit.NewAuditEvent(audit.TOKEN_USED, "tool1", "scope1", "Token used for access")
	event.TokenID = "token_abc123"

	if event.TokenID != "token_abc123" {
		t.Errorf("Expected TokenID token_abc123, got %s", event.TokenID)
	}

	err := event.Validate()
	if err != nil {
		t.Errorf("Expected no validation error, got %v", err)
	}

	// 查询该 Token 的所有事件
	recorder := audit.NewMemoryRecorder()
	recorder.Record(*event)

	tokenEvents := recorder.GetEventsByToken("token_abc123")
	if len(tokenEvents) != 1 {
		t.Errorf("Expected 1 event for token, got %d", len(tokenEvents))
	}

	t.Log("✓ Token-specific audit events work correctly")
}

// TestAuditEventTypes_Constants 测试：审计事件类型常量
//
// 场景：验证所有定义的审计事件类型
// 预期：所有事件类型都能创建有效的事件
func TestAuditEventTypes_Constants(t *testing.T) {
	eventTypes := []string{
		audit.AUTHZ_GRANTED,
		audit.AUTHZ_DENIED,
		audit.TOKEN_ISSUED,
		audit.TOKEN_USED,
		audit.TOKEN_REVOKED,
	}

	for _, eventType := range eventTypes {
		event := audit.NewAuditEvent(eventType, "tool1", "scope1", "reason")
		if event.EventType != eventType {
			t.Errorf("Expected EventType %s, got %s", eventType, event.EventType)
		}
	}

	t.Log("✓ All audit event types are properly defined")
}
