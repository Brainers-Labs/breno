package integration

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/trust"
)

// TestTrust_ConflictsAndAlertsAreOrgScoped is the P2.1 backend gate: before
// the trust screen ships, conflicts and alerts written by one tenant must be
// invisible — and unresolvable — from another (migration 032).
func TestTrust_ConflictsAndAlertsAreOrgScoped(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	client := &postgres.Client{Pool: pool}
	engine := trust.NewTrustEngine(client, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	orgA := seedOrg(t, pool, "trust org A")
	orgB := seedOrg(t, pool, "trust org B")
	ctxA := postgres.WithOrgID(ctx, orgA)
	ctxB := postgres.WithOrgID(ctx, orgB)
	entityID := uuid.New().String()

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM knowledge_conflicts WHERE org_id IN ($1,$2)", orgA, orgB)
		_, _ = pool.Exec(ctx, "DELETE FROM trust_alerts WHERE org_id IN ($1,$2)", orgA, orgB)
		_, _ = pool.Exec(ctx, "DELETE FROM trust_scores WHERE entity_id = $1", entityID)
	})

	// Org A logs a conflict (which also raises an alert).
	if err := engine.DetectAndLogConflict(ctxA, entityID, "chunk", "status", "active", "doc1", "document", "archived", "doc2", "document"); err != nil {
		t.Fatalf("detect conflict: %v", err)
	}

	// Org A sees it; org B does not.
	conflictsA, err := engine.GetConflicts(ctxA)
	if err != nil {
		t.Fatalf("get conflicts A: %v", err)
	}
	if len(conflictsA) != 1 {
		t.Fatalf("org A should see exactly its conflict, got %d", len(conflictsA))
	}
	conflictsB, err := engine.GetConflicts(ctxB)
	if err != nil {
		t.Fatalf("get conflicts B: %v", err)
	}
	if len(conflictsB) != 0 {
		t.Errorf("org B sees org A's conflicts: %d rows", len(conflictsB))
	}

	// Alerts are scoped the same way.
	alertsA, _ := engine.GetAlerts(ctxA)
	if len(alertsA) != 1 {
		t.Errorf("org A should see its conflict alert, got %d", len(alertsA))
	}
	alertsB, _ := engine.GetAlerts(ctxB)
	if len(alertsB) != 0 {
		t.Errorf("org B sees org A's alerts: %d rows", len(alertsB))
	}

	// Org B cannot resolve org A's conflict; org A can.
	conflictID := conflictsA[0].ID
	if err := engine.ResolveConflict(ctxB, conflictID, "hijack", "attacker"); err == nil {
		t.Error("cross-org conflict resolution should fail")
	}
	if err := engine.ResolveConflict(ctxA, conflictID, "verified doc2 stale", "admin"); err != nil {
		t.Errorf("in-org resolution failed: %v", err)
	}

	// Metrics counts reflect only the caller's org.
	metricsB, err := engine.GetMetricsSummary(ctxB)
	if err != nil {
		t.Fatalf("metrics B: %v", err)
	}
	if metricsB["alert_count"].(int) != 0 {
		t.Errorf("org B alert_count should be 0, got %v", metricsB["alert_count"])
	}
}
