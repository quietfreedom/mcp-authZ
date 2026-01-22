package callback

import (
	"sync"
	"time"
)

// CallbackEventType represents the type of callback event
type CallbackEventType string

const (
	// CALLBACK_ACCEPTED: Callback passed all verifications
	// This means:
	// - Context was found and not expired
	// - tool_id/session_id matched
	// - Server signature was valid
	// - Timestamp was fresh
	// - Callback was one-time-use
	// Result: Callback can be safely injected into LLM context
	CALLBACK_ACCEPTED CallbackEventType = "CALLBACK_ACCEPTED"

	// CALLBACK_REJECTED_INVALID_SIGNATURE: MCP Server signature verification failed
	// This indicates:
	// - Callback came from attacker (not the tool)
	// - Payload may be forged
	// - Signature check is the cryptographic proof of origin
	CALLBACK_REJECTED_INVALID_SIGNATURE CallbackEventType = "CALLBACK_REJECTED_INVALID_SIGNATURE"

	// CALLBACK_REJECTED_CONTEXT_MISMATCH: Context binding verification failed
	// This indicates:
	// - tool_id/session_id/callback_id don't match context
	// - Possible callback confusion attack (Tool A response in Tool B context)
	// - Or someone trying to use callback for wrong session
	CALLBACK_REJECTED_CONTEXT_MISMATCH CallbackEventType = "CALLBACK_REJECTED_CONTEXT_MISMATCH"

	// CALLBACK_REJECTED_EXPIRED_CONTEXT: Callback context has expired
	// This indicates:
	// - Too much time passed since callback context was created
	// - Prevents indefinite callback acceptance window
	// - Default expiry: 15 minutes
	CALLBACK_REJECTED_EXPIRED_CONTEXT CallbackEventType = "CALLBACK_REJECTED_EXPIRED_CONTEXT"

	// CALLBACK_REPLAY_DETECTED: Callback is being replayed
	// This indicates:
	// - Same callback_id being used twice (same response replayed)
	// - Or same nonce being used (same request replayed)
	// - Replay attack mitigation: one-time-use contexts
	CALLBACK_REPLAY_DETECTED CallbackEventType = "CALLBACK_REPLAY_DETECTED"

	// CALLBACK_OAUTH_CSRF_ATTACK: OAuth state/nonce mismatch detected
	// This indicates:
	// - CSRF attack (OAuth callback with wrong state)
	// - Or OAuth callback tampering attempt
	CALLBACK_OAUTH_CSRF_ATTACK CallbackEventType = "CALLBACK_OAUTH_CSRF_ATTACK"

	// CALLBACK_TIMESTAMP_INVALID: Callback timestamp is invalid
	// This indicates:
	// - Timestamp is too old (possible replay)
	// - Timestamp is in future (clock skew or tampering)
	CALLBACK_TIMESTAMP_INVALID CallbackEventType = "CALLBACK_TIMESTAMP_INVALID"

	// CALLBACK_CONTEXT_NOT_FOUND: Callback context doesn't exist
	// This indicates:
	// - callback_id is not in gateway's context store
	// - Either wrong callback_id or someone forged a callback
	CALLBACK_CONTEXT_NOT_FOUND CallbackEventType = "CALLBACK_CONTEXT_NOT_FOUND"
)

// CallbackAuditEvent represents a callback verification event for audit trail
type CallbackAuditEvent struct {
	// event_id: Unique identifier for this audit event
	EventID string

	// event_type: Type of callback event
	EventType CallbackEventType

	// callback_id: Identifies the callback
	CallbackID string

	// tool_id: Which tool provided the callback
	ToolID string

	// session_id: Which session/conversation
	SessionID string

	// status: "accepted" or "rejected"
	Status string

	// reason: Human-readable reason for decision
	// Examples:
	// - "Signature verification passed"
	// - "Server signature invalid: callback tampering detected"
	// - "Tool ID mismatch: callback confusion attack prevented"
	// - "Callback replay detected: same callback_id used twice"
	Reason string

	// timestamp: When event occurred
	Timestamp time.Time

	// server_key_id: The key used to verify signature
	ServerKeyID string

	// client_ip: Source IP of callback
	ClientIP string
}

// MemoryAuditRecorder implements AuditRecorder with in-memory storage
type MemoryAuditRecorder struct {
	events []CallbackAuditEvent
	lock   sync.RWMutex
}

// NewMemoryAuditRecorder creates a new in-memory audit recorder
func NewMemoryAuditRecorder() *MemoryAuditRecorder {
	return &MemoryAuditRecorder{
		events: make([]CallbackAuditEvent, 0),
	}
}

// RecordCallbackAccepted records a successful callback verification
func (m *MemoryAuditRecorder) RecordCallbackAccepted(toolID, sessionID, callbackID string) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	event := CallbackAuditEvent{
		EventID:    generateCallbackID(),
		EventType:  CALLBACK_ACCEPTED,
		CallbackID: callbackID,
		ToolID:     toolID,
		SessionID:  sessionID,
		Status:     "accepted",
		Reason:     "Callback passed all verification checks",
		Timestamp:  time.Now().UTC(),
	}

	m.events = append(m.events, event)
	return nil
}

// RecordCallbackRejected records a failed callback verification
func (m *MemoryAuditRecorder) RecordCallbackRejected(toolID, sessionID, callbackID, reason string) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	// Determine event type based on reason
	eventType := CALLBACK_REJECTED_INVALID_SIGNATURE // Default
	if reason == "Callback replay attack detected (callback_id already used)" {
		eventType = CALLBACK_REPLAY_DETECTED
	} else if reason == "Callback context expired or already used" {
		eventType = CALLBACK_REJECTED_EXPIRED_CONTEXT
	} else if reason == "Callback context not found in gateway storage" {
		eventType = CALLBACK_CONTEXT_NOT_FOUND
	} else if reason == "OAuth state parameter mismatch (CSRF attack detected)" {
		eventType = CALLBACK_OAUTH_CSRF_ATTACK
	} else if reason == "Tool ID mismatch" || reason == "Session ID mismatch" || reason == "Callback ID mismatch" {
		eventType = CALLBACK_REJECTED_CONTEXT_MISMATCH
	}

	event := CallbackAuditEvent{
		EventID:    generateCallbackID(),
		EventType:  eventType,
		CallbackID: callbackID,
		ToolID:     toolID,
		SessionID:  sessionID,
		Status:     "rejected",
		Reason:     reason,
		Timestamp:  time.Now().UTC(),
	}

	m.events = append(m.events, event)
	return nil
}

// GetEvents returns all audit events (for testing)
func (m *MemoryAuditRecorder) GetEvents() []CallbackAuditEvent {
	m.lock.RLock()
	defer m.lock.RUnlock()

	// Return copy of events
	eventsCopy := make([]CallbackAuditEvent, len(m.events))
	copy(eventsCopy, m.events)
	return eventsCopy
}

// GetEventsByStatus returns events filtered by status
func (m *MemoryAuditRecorder) GetEventsByStatus(status string) []CallbackAuditEvent {
	m.lock.RLock()
	defer m.lock.RUnlock()

	var result []CallbackAuditEvent
	for _, event := range m.events {
		if event.Status == status {
			result = append(result, event)
		}
	}
	return result
}

// GetEventsByToolID returns events for a specific tool
func (m *MemoryAuditRecorder) GetEventsByToolID(toolID string) []CallbackAuditEvent {
	m.lock.RLock()
	defer m.lock.RUnlock()

	var result []CallbackAuditEvent
	for _, event := range m.events {
		if event.ToolID == toolID {
			result = append(result, event)
		}
	}
	return result
}

// GetEventsBySessionID returns events for a specific session
func (m *MemoryAuditRecorder) GetEventsBySessionID(sessionID string) []CallbackAuditEvent {
	m.lock.RLock()
	defer m.lock.RUnlock()

	var result []CallbackAuditEvent
	for _, event := range m.events {
		if event.SessionID == sessionID {
			result = append(result, event)
		}
	}
	return result
}

// GetRejectionReasons returns summary of rejection reasons (for security analysis)
func (m *MemoryAuditRecorder) GetRejectionReasons() map[CallbackEventType]int {
	m.lock.RLock()
	defer m.lock.RUnlock()

	reasons := make(map[CallbackEventType]int)
	for _, event := range m.events {
		if event.Status == "rejected" {
			reasons[event.EventType]++
		}
	}
	return reasons
}
