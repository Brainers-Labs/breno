package events

import (
	"time"

	"github.com/google/uuid"
)

// EventType represents the taxonomy family pattern
type EventType string

const (
	// System events
	SystemBooted EventType = "System.Booted"
	SystemError  EventType = "System.Error"

	// Memory events
	MemoryRecordCreated EventType = "Memory.RecordCreated"
	MemoryDecayed       EventType = "Memory.Decayed"
	MemoryReinforced    EventType = "Memory.Reinforced"
	MemoryForgotten     EventType = "Memory.Forgotten"

	// Graph events
	GraphNodeCreated         EventType = "Graph.NodeCreated"
	GraphNodeUpdated         EventType = "Graph.NodeUpdated"
	GraphRelationshipCreated EventType = "Graph.RelationshipCreated"
	GraphRelationshipUpdated EventType = "Graph.RelationshipUpdated"

	// Workflow events
	WorkflowCreated   EventType = "Workflow.Created"
	WorkflowStarted   EventType = "Workflow.Started"
	WorkflowCompleted EventType = "Workflow.Completed"
	WorkflowFailed    EventType = "Workflow.Failed"

	// Document events
	DocumentUploaded  EventType = "Document.Uploaded"
	DocumentIngested  EventType = "Document.Ingested"
	DocumentDeleted   EventType = "Document.Deleted"

	// Connector events
	ConnectorAdded         EventType = "Connector.Added"
	ConnectorSyncStarted   EventType = "Connector.SyncStarted"
	ConnectorSyncCompleted EventType = "Connector.SyncCompleted"

	// Policy & Decision events
	PolicyCreated    EventType = "Policy.Created"
	PolicyUpdated    EventType = "Policy.Updated"
	DecisionLogged   EventType = "Decision.Logged"
	DecisionApproved EventType = "Decision.Approved"

	// Reasoning & Learning events
	ReasoningStarted  EventType = "Reasoning.Started"
	ReasoningFinished EventType = "Reasoning.Finished"
	LearningApplied   EventType = "Learning.Applied"

	// User events
	UserActive EventType = "User.Active"
)

// CloudEvent represents a CNCF-compliant CloudEvent wrapper
type CloudEvent struct {
	SpecVersion     string      `json:"specversion"`
	ID              string      `json:"id"`
	Source          string      `json:"source"`
	Type            EventType   `json:"type"`
	Subject         string      `json:"subject,omitempty"`
	Time            time.Time   `json:"time"`
	Data            interface{} `json:"data"`
	DataContentType string      `json:"datacontenttype,omitempty"`

	// Rich Metadata (Correlation Tracking)
	OrgID         uuid.UUID              `json:"org_id"`
	CausationID   uuid.UUID              `json:"causation_id,omitempty"`
	CorrelationID uuid.UUID              `json:"correlation_id,omitempty"`
	TraceID       uuid.UUID              `json:"trace_id,omitempty"`
	Actor         string                 `json:"actor,omitempty"`
	Metadata      map[string]interface{} `json:"metadata,omitempty"`
}

// AggregateRoot represents a domain model that raises events
type AggregateRoot struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Version int       `json:"version"`
	OrgID   uuid.UUID `json:"org_id"`
}
