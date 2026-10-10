package integration

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	memdomain "company-brain/api/internal/intelligence/memory/domain"
	meminfra "company-brain/api/internal/intelligence/memory/infrastructure"
	"github.com/google/uuid"
)

// TestPostgresMemoryRepository_MemoryRecords covers the memory_records
// CRUD path: save-as-upsert (ON CONFLICT org_id/layer/key), both lookup
// forms, listing, and delete — against a live Postgres, not a mock, since
// this repository is pure SQL with no logic to unit-test in isolation.
func TestPostgresMemoryRepository_MemoryRecords(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	ctx := context.Background()
	repo := meminfra.NewPostgresMemoryRepository(pool)

	// Maintenance enumerates workspaces from organizations, so the record's
	// org must exist.
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'memory repo test')`, orgID); err != nil {
		t.Fatalf("seed org: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM memory_records WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
	})

	now := time.Now().UTC().Truncate(time.Millisecond)
	rec := &memdomain.MemoryRecord{
		ID: uuid.New(), OrgID: orgID, Layer: memdomain.LayerWorking, Key: "user.timezone",
		Value: json.RawMessage(`"America/New_York"`), Status: memdomain.StatusObserved,
		Confidence: 0.8, Corroboration: 1, Freshness: 1.0, Authority: 0.5, Recency: 1.0,
		UsageCount: 0, ConflictScore: 0, DecayScore: 1.0,
		Provenance:     memdomain.Provenance{Reason: "onboarding"},
		LastAccessedAt: now, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.SaveRecord(ctx, rec); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}

	t.Run("GetRecord finds it by org+layer+key and round-trips provenance", func(t *testing.T) {
		got, err := repo.GetRecord(ctx, orgID, memdomain.LayerWorking, "user.timezone")
		if err != nil {
			t.Fatalf("GetRecord: %v", err)
		}
		if string(got.Value) != `"America/New_York"` {
			t.Errorf("Value = %s, want the saved value", got.Value)
		}
		if got.Provenance.Reason != "onboarding" {
			t.Errorf("Provenance.Reason = %q, want it to round-trip through the JSONB column", got.Provenance.Reason)
		}
	})

	t.Run("GetRecordByID finds the same row by primary key", func(t *testing.T) {
		got, err := repo.GetRecordByID(ctx, rec.OrgID, rec.ID)
		if err != nil {
			t.Fatalf("GetRecordByID: %v", err)
		}
		if got.Key != "user.timezone" {
			t.Errorf("Key = %q, want user.timezone", got.Key)
		}
	})

	t.Run("SaveRecord upserts on org+layer+key rather than duplicating", func(t *testing.T) {
		updated := *rec
		updated.Value = json.RawMessage(`"Europe/London"`)
		updated.Confidence = 0.95
		if err := repo.SaveRecord(ctx, &updated); err != nil {
			t.Fatalf("SaveRecord (update): %v", err)
		}
		list, err := repo.ListRecords(ctx, orgID, memdomain.LayerWorking)
		if err != nil {
			t.Fatalf("ListRecords: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("expected the upsert to keep exactly 1 row for this org+layer+key, got %d", len(list))
		}
		if string(list[0].Value) != `"Europe/London"` || list[0].Confidence != 0.95 {
			t.Errorf("expected the upsert to overwrite value/confidence, got %+v", list[0])
		}
	})

	t.Run("ListOrgIDs includes this org", func(t *testing.T) {
		ids, err := repo.ListOrgIDs(ctx)
		if err != nil {
			t.Fatalf("ListOrgIDs: %v", err)
		}
		found := false
		for _, id := range ids {
			if id == orgID {
				found = true
			}
		}
		if !found {
			t.Error("expected ListOrgIDs to include the org that just saved a record")
		}
	})

	t.Run("DeleteRecord removes it", func(t *testing.T) {
		if err := repo.DeleteRecord(ctx, orgID, memdomain.LayerWorking, "user.timezone"); err != nil {
			t.Fatalf("DeleteRecord: %v", err)
		}
		if _, err := repo.GetRecord(ctx, orgID, memdomain.LayerWorking, "user.timezone"); err == nil {
			t.Error("expected the record to be gone after DeleteRecord")
		}
	})
}

func TestPostgresMemoryRepository_Decisions(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	ctx := context.Background()
	repo := meminfra.NewPostgresMemoryRepository(pool)

	orgID := seedOrg(t, pool, "memory repo decisions")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM decision_memory WHERE org_id = $1`, orgID)
	})

	now := time.Now().UTC().Truncate(time.Millisecond)
	d := &memdomain.DecisionMemory{
		ID: uuid.New(), OrgID: orgID, DecisionName: "Adopt Postgres", Rationale: "team expertise",
		Alternatives:         []memdomain.DecisionAlternative{{Name: "MySQL", Description: "considered"}},
		RejectedAlternatives: []memdomain.DecisionAlternative{{Name: "MongoDB", Description: "rejected: no ACID"}},
		EvidenceRefs:         []string{"doc-1", "doc-2"},
		CreatedAt:            now, UpdatedAt: now,
	}
	if err := repo.SaveDecision(ctx, d); err != nil {
		t.Fatalf("SaveDecision: %v", err)
	}

	got, err := repo.GetDecision(ctx, orgID, d.ID)
	if err != nil {
		t.Fatalf("GetDecision: %v", err)
	}
	if len(got.Alternatives) != 1 || got.Alternatives[0].Name != "MySQL" {
		t.Errorf("expected Alternatives to round-trip through JSONB, got %+v", got.Alternatives)
	}
	if len(got.RejectedAlternatives) != 1 || len(got.EvidenceRefs) != 2 {
		t.Errorf("expected rejected alternatives and evidence refs to round-trip, got %+v / %+v", got.RejectedAlternatives, got.EvidenceRefs)
	}

	list, err := repo.ListDecisions(ctx, orgID)
	if err != nil {
		t.Fatalf("ListDecisions: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("expected exactly 1 decision for this org, got %d", len(list))
	}

	// SaveDecision upserts on id (ON CONFLICT (id) DO UPDATE).
	d.ActualOutcome = "worked well"
	if err := repo.SaveDecision(ctx, d); err != nil {
		t.Fatalf("SaveDecision (update): %v", err)
	}
	got2, _ := repo.GetDecision(ctx, orgID, d.ID)
	if got2.ActualOutcome != "worked well" {
		t.Errorf("expected the upsert to update ActualOutcome, got %q", got2.ActualOutcome)
	}
}

func TestPostgresMemoryRepository_Executions(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	repo := meminfra.NewPostgresMemoryRepository(pool)

	orgID := seedOrg(t, pool, "memory repo executions")
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM execution_memory WHERE org_id = $1`, orgID)
	})

	now := time.Now().UTC().Truncate(time.Millisecond)
	e := &memdomain.ExecutionMemory{
		ID: uuid.New(), OrgID: orgID, AgentName: "researcher", ActionTaken: "searched web",
		Status: "succeeded", Goal: "find facts",
		Plan:     []memdomain.ExecutionPlanStep{{Step: "search", Desc: "query the web"}},
		Failures: []string{"timeout once"},
		Retries:  1, DurationMS: 250, Cost: 0.02, CreatedAt: now,
	}
	if err := repo.SaveExecution(ctx, e); err != nil {
		t.Fatalf("SaveExecution: %v", err)
	}

	list, err := repo.ListExecutions(ctx, orgID, "researcher")
	if err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 execution, got %d", len(list))
	}
	if len(list[0].Plan) != 1 || list[0].Plan[0].Step != "search" {
		t.Errorf("expected Plan to round-trip through JSONB, got %+v", list[0].Plan)
	}
	if len(list[0].Failures) != 1 || list[0].Failures[0] != "timeout once" {
		t.Errorf("expected Failures to round-trip, got %+v", list[0].Failures)
	}

	otherAgent, err := repo.ListExecutions(ctx, orgID, "a-different-agent")
	if err != nil {
		t.Fatalf("ListExecutions (other agent): %v", err)
	}
	if len(otherAgent) != 0 {
		t.Errorf("expected no executions for an unrelated agent name, got %d", len(otherAgent))
	}
}

func TestPostgresMemoryRepository_Conversations(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	repo := meminfra.NewPostgresMemoryRepository(pool)

	orgID, sessionID, userID := seedOrg(t, pool, "memory repo conversations"), uuid.New(), uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM conversation_memory WHERE org_id = $1`, orgID)
	})

	now := time.Now().UTC().Truncate(time.Millisecond)
	c := &memdomain.ConversationMemory{
		ID: uuid.New(), OrgID: orgID, SessionID: sessionID, UserID: userID,
		Messages: json.RawMessage(`[{"role":"user","content":"hi"}]`),
		Turns:    []memdomain.ConversationTurn{{Speaker: "user", Message: "hi", Timestamp: now}},
		Topics:   []string{"greeting"}, ReferencedEntities: []string{"entity-1"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.SaveConversation(ctx, c); err != nil {
		t.Fatalf("SaveConversation: %v", err)
	}

	got, err := repo.GetConversation(ctx, orgID, sessionID)
	if err != nil {
		t.Fatalf("GetConversation: %v", err)
	}
	if len(got.Turns) != 1 || got.Turns[0].Message != "hi" {
		t.Errorf("expected Turns to round-trip through JSONB, got %+v", got.Turns)
	}
	if len(got.Topics) != 1 || len(got.ReferencedEntities) != 1 {
		t.Errorf("expected topics/referenced entities to round-trip, got %+v / %+v", got.Topics, got.ReferencedEntities)
	}

	// SaveConversation upserts on id.
	c.Summaries = "a friendly greeting"
	if err := repo.SaveConversation(ctx, c); err != nil {
		t.Fatalf("SaveConversation (update): %v", err)
	}
	got2, _ := repo.GetConversation(ctx, orgID, sessionID)
	if got2.Summaries != "a friendly greeting" {
		t.Errorf("expected the upsert to update Summaries, got %q", got2.Summaries)
	}
}

func TestPostgresMemoryRepository_Signals(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	repo := meminfra.NewPostgresMemoryRepository(pool)

	orgID, entityID := seedOrg(t, pool, "memory repo signals"), uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM knowledge_signals WHERE org_id = $1`, orgID)
	})

	s := &memdomain.KnowledgeSignal{
		ID: uuid.New(), OrgID: orgID, EntityID: entityID, SignalType: memdomain.SignalConfirmed,
		Question: "is this accurate?", RawScore: 1.0, DecayedScore: 1.0, CreatedAt: time.Now().UTC(),
	}
	if err := repo.SaveSignal(ctx, s); err != nil {
		t.Fatalf("SaveSignal: %v", err)
	}

	list, err := repo.ListSignals(ctx, orgID, entityID)
	if err != nil {
		t.Fatalf("ListSignals: %v", err)
	}
	if len(list) != 1 || list[0].SignalType != memdomain.SignalConfirmed {
		t.Errorf("expected 1 signal with type Confirmed, got %+v", list)
	}

	otherEntity, err := repo.ListSignals(ctx, orgID, uuid.New())
	if err != nil {
		t.Fatalf("ListSignals (other entity): %v", err)
	}
	if len(otherEntity) != 0 {
		t.Errorf("expected no signals for an unrelated entity, got %d", len(otherEntity))
	}
}

// TestPostgresMemoryRepository_ApplyTimeDecay proves the actual decay math,
// not just that the query runs: a signal created "long ago" (via a directly
// backdated created_at) should end up with a materially lower decayed_score
// after one half-life than a signal created just now.
func TestPostgresMemoryRepository_ApplyTimeDecay(t *testing.T) {
	if os.Getenv("TEST_PG_DSN") == "" {
		t.Skip("TEST_PG_DSN not set; skipping integration test")
	}
	pool := testPool(t)
	repo := meminfra.NewPostgresMemoryRepository(pool)

	orgID, entityID := seedOrg(t, pool, "memory repo decay"), uuid.New()
	ctx := orgScope(orgID)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM knowledge_signals WHERE org_id = $1`, orgID)
		_, _ = pool.Exec(orgScope(orgID), `DELETE FROM memory_records WHERE org_id = $1`, orgID)
	})

	freshID, oldID := uuid.New(), uuid.New()
	mustExec(t, orgScope(orgID), pool, `INSERT INTO knowledge_signals (id, org_id, entity_id, signal_type, raw_score, decayed_score, created_at)
		VALUES ($1, $2, $3, 'Confirmed', 1.0, 1.0, NOW())`, freshID, orgID, entityID)
	// Backdated by exactly one half-life (1 day, with halfLifeDays=1 below) —
	// decayed_score should end up at ~raw_score/2.
	mustExec(t, orgScope(orgID), pool, `INSERT INTO knowledge_signals (id, org_id, entity_id, signal_type, raw_score, decayed_score, created_at)
		VALUES ($1, $2, $3, 'Confirmed', 1.0, 1.0, NOW() - INTERVAL '1 day')`, oldID, orgID, entityID)

	if err := repo.ApplyTimeDecay(ctx, 1.0); err != nil {
		t.Fatalf("ApplyTimeDecay: %v", err)
	}

	var freshScore, oldScore float64
	if err := pool.QueryRow(ctx, `SELECT decayed_score FROM knowledge_signals WHERE id = $1`, freshID).Scan(&freshScore); err != nil {
		t.Fatalf("scan fresh: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT decayed_score FROM knowledge_signals WHERE id = $1`, oldID).Scan(&oldScore); err != nil {
		t.Fatalf("scan old: %v", err)
	}

	if freshScore < 0.99 {
		t.Errorf("a signal created just now should barely decay, got decayed_score=%v", freshScore)
	}
	if oldScore > 0.6 || oldScore < 0.4 {
		t.Errorf("a signal exactly one half-life old should land near 0.5, got decayed_score=%v", oldScore)
	}
	if !(oldScore < freshScore) {
		t.Errorf("expected the older signal to have decayed more than the fresh one: old=%v fresh=%v", oldScore, freshScore)
	}
}
