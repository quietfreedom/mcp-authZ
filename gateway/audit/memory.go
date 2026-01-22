package audit

import (
	"fmt"
	"sync"
)

// MemoryRecorder is an in-memory implementation of the Recorder interface.
type MemoryRecorder struct {
	mu     sync.RWMutex
	events []AuditEvent
}

// NewMemoryRecorder creates a new in-memory recorder instance.
func NewMemoryRecorder() *MemoryRecorder {
	return &MemoryRecorder{
		events: make([]AuditEvent, 0),
	}
}

// Record adds an event to the in-memory store.
func (mr *MemoryRecorder) Record(event AuditEvent) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("invalid event: %w", err)
	}

	mr.mu.Lock()
	defer mr.mu.Unlock()
	mr.events = append(mr.events, event)
	return nil
}

// GetEventsByType retrieves events filtered by type.
func (mr *MemoryRecorder) GetEventsByType(eventType string) []AuditEvent {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	var result []AuditEvent
	for _, event := range mr.events {
		if event.EventType == eventType {
			result = append(result, event)
		}
	}
	return result
}

// GetEventsByTool retrieves events filtered by tool ID.
func (mr *MemoryRecorder) GetEventsByTool(toolID string) []AuditEvent {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	var result []AuditEvent
	for _, event := range mr.events {
		if event.ToolID == toolID {
			result = append(result, event)
		}
	}
	return result
}

// GetEventsByToken retrieves events filtered by token ID.
func (mr *MemoryRecorder) GetEventsByToken(tokenID string) []AuditEvent {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	var result []AuditEvent
	for _, event := range mr.events {
		if event.TokenID == tokenID {
			result = append(result, event)
		}
	}
	return result
}

// GetAllEvents returns all recorded events.
func (mr *MemoryRecorder) GetAllEvents() []AuditEvent {
	mr.mu.RLock()
	defer mr.mu.RUnlock()

	result := make([]AuditEvent, len(mr.events))
	copy(result, mr.events)
	return result
}