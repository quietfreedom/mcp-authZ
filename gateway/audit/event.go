package audit

import (
	"fmt"
	"time"
)

// AuditEvent represents an event in the audit log.
type AuditEvent struct {
	EventID    string    `json:"event_id"`
	Timestamp  time.Time `json:"timestamp"`
	EventType  string    `json:"event_type"`
	ToolID     string    `json:"tool_id"`
	TokenID    string    `json:"token_id,omitempty"`
	Scope      string    `json:"scope"`
	Reason     string    `json:"reason"`
	Status     string    `json:"status,omitempty"`
}

const (
	AUTHZ_GRANTED = "AUTHZ_GRANTED"
	AUTHZ_DENIED  = "AUTHZ_DENIED"
	TOKEN_ISSUED  = "TOKEN_ISSUED"
	TOKEN_USED    = "TOKEN_USED"
	TOKEN_REVOKED = "TOKEN_REVOKED"
)

// NewAuditEvent creates a new audit event with the current timestamp.
func NewAuditEvent(eventType, toolID, scope, reason string) *AuditEvent {
	return &AuditEvent{
		EventID:   fmt.Sprintf("evt_%d", time.Now().UnixNano()),
		Timestamp: time.Now().UTC(),
		EventType: eventType,
		ToolID:    toolID,
		Scope:     scope,
		Reason:    reason,
	}
}

// Validate checks if the AuditEvent has all required fields.
func (ae *AuditEvent) Validate() error {
	if ae.EventType == "" {
		return fmt.Errorf("event type is required")
	}
	if ae.ToolID == "" {
		return fmt.Errorf("tool id is required")
	}
	if ae.Scope == "" {
		return fmt.Errorf("scope is required")
	}
	return nil
}