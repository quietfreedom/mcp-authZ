package integration_test

import (
	"testing"
	"time"

	"github.com/mcp-authz/gateway/audit"
	"github.com/mcp-authz/gateway/revoke"
)

// TestAuditAndRevokeIntegration tests the integration between audit and revoke modules
func TestAuditAndRevokeIntegration(t *testing.T) {
	// Initialize audit recorder
	auditRecorder := audit.NewMemoryRecorder()
	query := audit.NewSimpleQuery(auditRecorder)

	// Initialize revocation engine and store
	revokeEngine := revoke.NewEngine()
	revokeStore := revoke.NewStore()
	revokeAPI := revoke.NewDefaultAPI(revokeEngine, revokeStore)

	// Scenario: Track token lifecycle with audit and revocation

	// 1. Issue a token and log the event
	tokenID := "user123_token456"
	issueEvent := audit.NewAuditEvent(audit.TOKEN_ISSUED, "auth-tool", "user:123", "Token issued for user")
	issueEvent.TokenID = tokenID
	auditRecorder.Record(*issueEvent)

	// 2. Use the token and log the event
	useEvent := audit.NewAuditEvent(audit.TOKEN_USED, "api-tool", "user:123", "Token used for API call")
	useEvent.TokenID = tokenID
	auditRecorder.Record(*useEvent)

	// 3. Detect unauthorized access and deny it
	denyEvent := audit.NewAuditEvent(audit.AUTHZ_DENIED, "authz-tool", "admin:all", "Unauthorized access attempt")
	denyEvent.TokenID = tokenID
	auditRecorder.Record(*denyEvent)

	// 4. Revoke the token
	if err := revokeAPI.RevokeToken(tokenID); err != nil {
		t.Fatalf("Failed to revoke token: %v", err)
	}

	revokeEvent := audit.NewAuditEvent(audit.TOKEN_REVOKED, "revoke-tool", "user:123", "Token revoked due to security incident")
	revokeEvent.TokenID = tokenID
	auditRecorder.Record(*revokeEvent)

	// Verify audit trail
	allEvents := query.GetEvents()
	if len(allEvents) != 4 {
		t.Errorf("Expected 4 audit events, got %d", len(allEvents))
	}

	tokenEvents := auditRecorder.GetEventsByToken(tokenID)
	if len(tokenEvents) != 4 {
		t.Errorf("Expected 4 events for token, got %d", len(tokenEvents))
	}

	// Verify revocation
	if !revokeAPI.CheckTokenRevoked(tokenID) {
		t.Error("Token should be revoked")
	}

	// Verify audit types distribution
	issuedCount := len(auditRecorder.GetEventsByType(audit.TOKEN_ISSUED))
	usedCount := len(auditRecorder.GetEventsByType(audit.TOKEN_USED))
	deniedCount := len(auditRecorder.GetEventsByType(audit.AUTHZ_DENIED))
	revokedCount := len(auditRecorder.GetEventsByType(audit.TOKEN_REVOKED))

	if issuedCount != 1 || usedCount != 1 || deniedCount != 1 || revokedCount != 1 {
		t.Errorf("Event counts: issued=%d, used=%d, denied=%d, revoked=%d", issuedCount, usedCount, deniedCount, revokedCount)
	}
}

// TestScopeBasedRevocationWithAudit tests scope-based revocation with audit logging
func TestScopeBasedRevocationWithAudit(t *testing.T) {
	auditRecorder := audit.NewMemoryRecorder()
	revokeEngine := revoke.NewEngine()
	revokeStore := revoke.NewStore()
	revokeAPI := revoke.NewDefaultAPI(revokeEngine, revokeStore)

	// Log revocation at scope level
	scopeRevokeEvent := audit.NewAuditEvent(audit.AUTHZ_DENIED, "policy-tool", "admin:read", "Revoking all admin:read scope access")
	auditRecorder.Record(*scopeRevokeEvent)

	// Revoke the scope
	if err := revokeAPI.RevokeScope("admin:read"); err != nil {
		t.Fatalf("Failed to revoke scope: %v", err)
	}

	// Any token should now fail for admin:read scope
	if !revokeAPI.CheckTokenRevoked("any-token") {
		t.Error("Any token should be revoked for admin:read scope")
	}

	// Verify audit log
	events := auditRecorder.GetAllEvents()
	if len(events) != 1 {
		t.Errorf("Expected 1 audit event, got %d", len(events))
	}
}

// TestTemporalRevocationWithAudit tests time-based revocation with audit trail
func TestTemporalRevocationWithAudit(t *testing.T) {
	auditRecorder := audit.NewMemoryRecorder()
	revokeStore := revoke.NewStore()

	tokenID := "temp-token-xyz"
	now := time.Now().UTC()
	expiryTime := now.Add(1 * time.Hour)

	// Log authorization grant
	grantEvent := audit.NewAuditEvent(audit.AUTHZ_GRANTED, "temp-auth-tool", "session:temporary", "Temporary session token granted")
	grantEvent.TokenID = tokenID
	auditRecorder.Record(*grantEvent)

	// Create temporal revocation rule (will expire in 1 hour)
	tempRule := revoke.NewRevocationRule("", "session:temporary", tokenID, expiryTime, now)
	if err := revokeStore.SaveRevocation(*tempRule); err != nil {
		t.Fatalf("Failed to save temporal revocation rule: %v", err)
	}

	// Log temporal revocation setup
	tempRevokeEvent := audit.NewAuditEvent(audit.TOKEN_REVOKED, "revoke-tool", "session:temporary", "Temporary revocation rule set to expire in 1 hour")
	tempRevokeEvent.TokenID = tokenID
	auditRecorder.Record(*tempRevokeEvent)

	// Verify audit trail has both events
	events := auditRecorder.GetEventsByToken(tokenID)
	if len(events) != 2 {
		t.Errorf("Expected 2 events for token, got %d", len(events))
	}

	// Check that rule will check revocation at current time (should be revoked)
	if !tempRule.IsTokenRevoked(tokenID, now) {
		t.Error("Token should be revoked at current time")
	}

	// Check that rule will not revoke after expiry time
	if tempRule.IsTokenRevoked(tokenID, expiryTime.Add(1*time.Second)) {
		t.Error("Token should not be revoked after expiry time")
	}
}

// TestConcurrentAuditAndRevocation tests concurrent operations on both modules
func TestConcurrentAuditAndRevocation(t *testing.T) {
	auditRecorder := audit.NewMemoryRecorder()
	revokeEngine := revoke.NewEngine()
	revokeStore := revoke.NewStore()
	revokeAPI := revoke.NewDefaultAPI(revokeEngine, revokeStore)

	done := make(chan bool)

	// Concurrent audit logging
	for i := 0; i < 50; i++ {
		go func(idx int) {
			event := audit.NewAuditEvent(audit.TOKEN_USED, "api-tool", "user:default", "Token used")
			event.TokenID = "token-" + string(rune(idx%10))
			auditRecorder.Record(*event)
			done <- true
		}(i)
	}

	// Concurrent token revocation
	for i := 0; i < 50; i++ {
		go func(idx int) {
			revokeAPI.RevokeToken("token-" + string(rune(idx%10)))
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 100; i++ {
		<-done
	}

	// Verify results
	allEvents := auditRecorder.GetAllEvents()
	if len(allEvents) != 50 {
		t.Errorf("Expected 50 audit events, got %d", len(allEvents))
	}

	// All tokens should be revoked (at least multiple times)
	for i := 0; i < 10; i++ {
		tokenID := "token-" + string(rune(i))
		if !revokeAPI.CheckTokenRevoked(tokenID) {
			t.Errorf("Token %s should be revoked", tokenID)
		}
	}
}

// TestComplianceAudit demonstrates compliance audit scenario
func TestComplianceAudit(t *testing.T) {
	auditRecorder := audit.NewMemoryRecorder()
	query := audit.NewSimpleQuery(auditRecorder)

	// Log a series of authorization decisions for compliance
	decisions := []struct {
		eventType string
		toolID    string
		scope     string
		reason    string
	}{
		{audit.AUTHZ_GRANTED, "tool1", "read:data", "User has read permission"},
		{audit.AUTHZ_GRANTED, "tool1", "write:data", "User has write permission"},
		{audit.AUTHZ_DENIED, "tool2", "admin:config", "User lacks admin role"},
		{audit.AUTHZ_GRANTED, "tool3", "delete:archive", "User has archive delete permission"},
	}

	for _, decision := range decisions {
		event := audit.NewAuditEvent(decision.eventType, decision.toolID, decision.scope, decision.reason)
		if err := auditRecorder.Record(*event); err != nil {
			t.Fatalf("Failed to record event: %v", err)
		}
	}

	// Query for compliance report
	grantedCount := len(query.FilterByEventType(audit.AUTHZ_GRANTED))
	deniedCount := len(query.FilterByEventType(audit.AUTHZ_DENIED))

	if grantedCount != 3 {
		t.Errorf("Expected 3 granted authorizations, got %d", grantedCount)
	}

	if deniedCount != 1 {
		t.Errorf("Expected 1 denied authorization, got %d", deniedCount)
	}

	// Get all events for compliance report
	allEvents := query.GetEvents()
	if len(allEvents) != 4 {
		t.Errorf("Expected 4 total events, got %d", len(allEvents))
	}
}
