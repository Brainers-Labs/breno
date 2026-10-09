package trust

import (
	"context"
	"os"
	"testing"
	"time"

	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/domain/trust"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testDB(t *testing.T) *postgres.Client {
	// When TEST_PG_DSN is set (CI), the database is provided on purpose: an
	// unreachable DB is a real failure, not a reason to skip — skipping here is
	// how a red suite masquerades as green. Only skip when no DSN is configured
	// (local dev without a test database).
	dsn := os.Getenv("TEST_PG_DSN")
	required := dsn != ""
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/company_brain_dev"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fail := t.Skipf
	if required {
		fail = t.Fatalf
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fail("Postgres DSN not available: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		fail("Postgres DB not reachable: %v", err)
	}

	return &postgres.Client{Pool: pool}
}

// testOrg creates the workspace a test's tenant-scoped rows belong to. Since
// migration 097 every table carrying org_id has a foreign key to organizations
// with ON DELETE CASCADE, so a test that invents an org id writes a row the
// database will not accept.
func testOrg(t *testing.T, db *postgres.Client, name string) uuid.UUID {
	t.Helper()
	org := uuid.New()
	if _, err := db.Pool.Exec(context.Background(), `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, name); err != nil {
		t.Fatalf("seed org: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return org
}

func TestTrustEngine_SaveAndGetTrustScore(t *testing.T) {
	db := testDB(t)
	engine := NewTrustEngine(db, nil, nil)
	ctx := context.Background()

	entityID := uuid.New().String()
	score := &trust.TrustScore{
		EntityID:            entityID,
		EntityType:          "chunk",
		SemanticConfidence:  0.9,
		RetrievalConfidence: 0.85,
		GroundingScore:      0.95,
		FreshnessScore:      0.7,
		AuthorityScore:      0.9,
		ConsensusScore:      0.8,
		ReasoningConfidence: 0.85,
		OverallTrust:        0.88,
		LastSeen:            time.Now(),
		LastModified:        time.Now(),
	}

	err := engine.SaveTrustScore(ctx, score)
	if err != nil {
		t.Fatalf("failed to save trust score: %v", err)
	}

	retrieved, err := engine.GetTrustScore(ctx, entityID, "chunk")
	if err != nil {
		t.Fatalf("failed to retrieve trust score: %v", err)
	}

	if retrieved.OverallTrust != 0.88 {
		t.Errorf("expected overall trust to be 0.88, got %f", retrieved.OverallTrust)
	}
}

func TestTrustEngine_GroundingAuditAndAlerts(t *testing.T) {
	db := testDB(t)
	engine := NewTrustEngine(db, nil, nil)
	ctx := context.Background()

	historyID := uuid.New().String()
	answer := "Project Apollo is delivering on time. Muhammad is leading it."
	chunks := []*domainSearch.RetrievalCandidate{
		{
			ChunkID:       "chunk-1",
			DocumentID:    "doc-1",
			Text:          "Project Apollo status is on track and Muhammad is the lead developer.",
			SemanticScore: 0.85,
		},
	}

	audit, err := engine.AuditGrounding(ctx, historyID, answer, chunks)
	if err != nil {
		t.Fatalf("failed to audit grounding: %v", err)
	}

	if audit.Score != 1.0 {
		t.Errorf("expected grounding score to be 1.0, got %f", audit.Score)
	}

	// Test hallucination detection under 0.6 threshold
	badAnswer := "We are launching a new office in Mars tomorrow."
	badAudit, err := engine.AuditGrounding(ctx, uuid.New().String(), badAnswer, chunks)
	if err != nil {
		t.Fatalf("failed bad grounding: %v", err)
	}

	if badAudit.Score >= 0.6 {
		t.Errorf("expected low grounding score, got %f", badAudit.Score)
	}
}

func TestTrustEngine_ConflictDetection(t *testing.T) {
	db := testDB(t)
	engine := NewTrustEngine(db, nil, nil)
	// Conflicts are tenant-scoped (migration 032): an org-less context fails
	// closed, so the test binds one the way the auth middleware does.
	orgID := testOrg(t, db, "trust engine conflicts")
	ctx := postgres.WithOrgID(context.Background(), orgID)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM knowledge_conflicts WHERE org_id=$1", orgID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM trust_alerts WHERE org_id=$1", orgID)
	})

	entityID := "policy-vacation"
	err := engine.DetectAndLogConflict(ctx, entityID, "policy", "allowance", "20 days", "slack-msg-1", "slack", "30 days", "pdf-doc-1", "pdf")
	if err != nil {
		t.Fatalf("failed to detect/log conflict: %v", err)
	}

	conflicts, err := engine.GetConflicts(ctx)
	if err != nil {
		t.Fatalf("failed to get conflicts: %v", err)
	}

	found := false
	var targetID string
	for _, c := range conflicts {
		if c.EntityID == entityID && c.PropertyName == "allowance" {
			found = true
			targetID = c.ID
			break
		}
	}

	if !found {
		t.Error("expected logged conflict to be returned")
	}

	// Test Resolve conflict
	err = engine.ResolveConflict(ctx, targetID, "Confirmed 30 days is the official HR policy", "Admin User")
	if err != nil {
		t.Fatalf("failed to resolve conflict: %v", err)
	}
}
