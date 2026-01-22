package audit

import (
	"time"
)

// Query provides an interface for querying audit events.
type Query interface {
	GetEvents() []AuditEvent
	FilterByTimeRange(start, end time.Time) []AuditEvent
	FilterByEventType(eventType string) []AuditEvent
}

// SimpleQuery implements the Query interface for MemoryRecorder.
type SimpleQuery struct {
	recorder *MemoryRecorder
}

// NewSimpleQuery creates a new query instance.
func NewSimpleQuery(recorder *MemoryRecorder) *SimpleQuery {
	return &SimpleQuery{recorder: recorder}
}

// GetEvents returns all events.
func (sq *SimpleQuery) GetEvents() []AuditEvent {
	return sq.recorder.GetAllEvents()
}

// FilterByTimeRange returns events within the specified time range.
func (sq *SimpleQuery) FilterByTimeRange(start, end time.Time) []AuditEvent {
	events := sq.GetEvents()
	var result []AuditEvent
	for _, event := range events {
		if event.Timestamp.After(start) && event.Timestamp.Before(end) {
			result = append(result, event)
		}
	}
	return result
}

// FilterByEventType returns events of the specified type.
func (sq *SimpleQuery) FilterByEventType(eventType string) []AuditEvent {
	return sq.recorder.GetEventsByType(eventType)
}