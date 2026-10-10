package domain

import (
	"context"

	"github.com/google/uuid"
)

type Repository interface {
	// Records (Working, Long-Term, Org)
	SaveRecord(ctx context.Context, r *MemoryRecord) error
	GetRecord(ctx context.Context, orgID uuid.UUID, layer MemoryLayer, key string) (*MemoryRecord, error)
	// GetRecordByID is tenant-scoped: a record belonging to another org is
	// reported as not found, never returned.
	GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*MemoryRecord, error)
	DeleteRecord(ctx context.Context, orgID uuid.UUID, layer MemoryLayer, key string) error
	ListRecords(ctx context.Context, orgID uuid.UUID, layer MemoryLayer) ([]*MemoryRecord, error)
	ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer MemoryLayer, allowedSensitivities []string) ([]*MemoryRecord, error)
	ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category PersonalCategory, limit int) ([]*MemoryRecord, error)
	GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[PersonalCategory]int, error)
	ListOrgIDs(ctx context.Context) ([]uuid.UUID, error)

	// Decisions
	SaveDecision(ctx context.Context, d *DecisionMemory) error
	GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*DecisionMemory, error)
	ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*DecisionMemory, error)

	// Executions
	SaveExecution(ctx context.Context, e *ExecutionMemory) error
	ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*ExecutionMemory, error)

	// Conversations
	SaveConversation(ctx context.Context, c *ConversationMemory) error
	GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*ConversationMemory, error)

	// Signals
	SaveSignal(ctx context.Context, s *KnowledgeSignal) error
	ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*KnowledgeSignal, error)

	// Decayer
	ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error
}
