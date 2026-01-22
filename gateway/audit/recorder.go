package audit

// Recorder defines the interface for recording audit events.
type Recorder interface {
	// Record adds an event to the audit log.
	Record(event AuditEvent) error
	// GetEventsByType retrieves events filtered by type.
	GetEventsByType(eventType string) []AuditEvent
	// GetEventsByTool retrieves events filtered by tool ID.
	GetEventsByTool(toolID string) []AuditEvent
	// GetEventsByToken retrieves events filtered by token ID.
	GetEventsByToken(tokenID string) []AuditEvent
}