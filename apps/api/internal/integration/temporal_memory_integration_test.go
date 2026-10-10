package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/contextengine"
	"company-brain/api/internal/infrastructure/database/postgres"
	memApp "company-brain/api/internal/intelligence/memory/application"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	memInfra "company-brain/api/internal/intelligence/memory/infrastructure"

	"github.com/google/uuid"
)

// engineSources adapts the real memory engine to the context engine.
type engineSources struct{ e *memApp.MemoryEngine }

func (s engineSources) Recall(ctx context.Context, org uuid.UUID, q string) []*memDomain.MemoryRecord {
	var out []*memDomain.MemoryRecord
	for _, w := range strings.Fields(strings.ToLower(q)) {
		w = strings.Trim(w, "?.,")
		if len(w) < 4 {
			continue
		}
		recs, _ := s.e.Recall(ctx, org, memDomain.LayerLongTerm, w)
		out = append(out, recs...)
	}
	return out
}
func (s engineSources) ListValidAt(ctx context.Context, org uuid.UUID, t time.Time, n int) ([]*memDomain.MemoryRecord, error) {
	return s.e.ValidAt(ctx, org, t, n)
}
func (s engineSources) ListChangedSince(ctx context.Context, org uuid.UUID, t time.Time, n int) ([]*memDomain.MemoryRecord, error) {
	return s.e.ChangedSince(ctx, org, t, n)
}
func (s engineSources) ListDecisions(ctx context.Context, org uuid.UUID) ([]*memDomain.DecisionMemory, error) {
	return s.e.ListDecisions(ctx, org)
}

// Phase 3 against real Postgres as brainers_app with RLS enforced: a fact
// that changes is superseded (never overwritten), each version keeps its
// validity window, historical questions see the version true then, change
// feeds and decisions work, and nothing crosses workspaces or private scope.
func TestTemporalMemoryAndDecisionLineage(t *testing.T) {
	admin := testPool(t)
	app := appClient(t)
	a, b := newTeam(t, admin), newTeam(t, admin)
	t.Cleanup(func() {
		for _, org := range []uuid.UUID{a.org, b.org} {
			_, _ = admin.Exec(context.Background(), `UPDATE memory_records SET supersedes = NULL, superseded_by = NULL WHERE org_id = $1`, org)
			_, _ = admin.Exec(context.Background(), `DELETE FROM decision_memory WHERE org_id = $1`, org)
		}
	})
	engine := memApp.NewMemoryEngine(memInfra.NewPostgresMemoryRepository(app.Pool), nil, memApp.NewEventBus(), 30.0)
	asOwner := memDomain.WithViewer(postgres.WithOrgID(context.Background(), a.org), a.owner)
	asMember := memDomain.WithViewer(postgres.WithOrgID(context.Background(), a.org), a.member)
	env := memDomain.Envelope{WorkspaceID: a.org, OwnerID: &a.owner, Scope: memDomain.ScopeWorkspace}
	prov := memDomain.Provenance{CreatedBy: a.owner, Reason: "test"}
	jan, mar, jun15, jul := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)

	policyA := json.RawMessage(`{"text":"Pricing Policy A: 10% annual discount"}`)
	policyB := json.RawMessage(`{"text":"Pricing Policy B: 20% annual discount"}`)
	res, err := engine.RememberFact(asOwner, a.org, memDomain.LayerLongTerm, "policy:pricing", policyA, prov, env, &jan)
	if err != nil || res.Outcome != memApp.RememberCreated {
		t.Fatalf("create: %v %+v", err, res)
	}
	if res, err = engine.RememberFact(asOwner, a.org, memDomain.LayerLongTerm, "policy:pricing", policyA, prov, env, nil); err != nil || res.Outcome != memApp.RememberCorroborated {
		t.Fatalf("same value must corroborate, not duplicate: %v %+v", err, res)
	}
	res, err = engine.RememberFact(asOwner, a.org, memDomain.LayerLongTerm, "policy:pricing", policyB, prov, env, &jul)
	if err != nil || res.Outcome != memApp.RememberSuperseded || res.Previous == nil {
		t.Fatalf("a different value must supersede: %v %+v", err, res)
	}
	if _, err := engine.RememberFact(asOwner, a.org, memDomain.LayerLongTerm, "policy:pricing", json.RawMessage(`{"text":"C"}`), prov, env, &mar); !errors.Is(err, memDomain.ErrInvalidValidity) {
		t.Fatalf("a version can't start before the one it replaces: %v", err)
	}

	versions, err := engine.History(asMember, a.org, memDomain.LayerLongTerm, "policy:pricing")
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions: %v %d", err, len(versions))
	}
	old, cur := versions[0], versions[1]
	if old.Status != memDomain.StatusSuperseded || old.ValidUntil == nil || !old.ValidUntil.Equal(jul) || old.SupersededBy == nil || *old.SupersededBy != cur.ID {
		t.Fatalf("old version: %+v", old)
	}
	if cur.Supersedes == nil || *cur.Supersedes != old.ID || cur.Key != "policy:pricing" || !cur.ValidFrom.Equal(jul) {
		t.Fatalf("current version: %+v", cur)
	}

	inMarch, _ := engine.ValidAt(asMember, a.org, mar, 50)
	if len(inMarch) != 1 || inMarch[0].ID != old.ID {
		t.Fatalf("true in March: %+v", inMarch)
	}
	changed, _ := engine.ChangedSince(asMember, a.org, jun15, 50)
	if len(changed) != 2 {
		t.Fatalf("changed since June 15: %d", len(changed))
	}

	// Private facts stay private; other workspaces see nothing.
	privEnv := memDomain.Envelope{WorkspaceID: a.org, OwnerID: &a.owner, Scope: memDomain.ScopePrivate}
	if _, err := engine.RememberFact(asOwner, a.org, memDomain.LayerLongTerm, "note:salary", json.RawMessage(`{"text":"my pricing notes"}`), prov, privEnv, &jan); err != nil {
		t.Fatal(err)
	}
	if recs, _ := engine.ValidAt(asMember, a.org, time.Now(), 50); len(recs) != 1 {
		t.Fatalf("a member saw a private fact: %d records", len(recs))
	}
	asB := memDomain.WithViewer(postgres.WithOrgID(context.Background(), b.org), b.owner)
	if v, _ := engine.History(asB, b.org, memDomain.LayerLongTerm, "policy:pricing"); len(v) != 0 {
		t.Fatal("another workspace read the history")
	}

	// Meeting decisions are recorded once per meeting; a later decision
	// supersedes an earlier one.
	meeting := uuid.New().String()
	for i := 0; i < 2; i++ {
		if err := engine.RecordDecision(asOwner, &memDomain.DecisionMemory{
			ID: uuid.New(), OrgID: a.org, DecisionName: "Move annual discount to 20%", DecidedBy: a.owner,
			Rationale: "Annual churn was 3x monthly", DecidedAt: jun15, CreatedAt: time.Now(),
			Status: "active", SourceType: "meeting", SourceID: meeting, EvidenceRefs: []string{"meeting:" + meeting},
		}); err != nil {
			t.Fatal(err)
		}
	}
	decisions, _ := engine.ListDecisions(asOwner, a.org)
	if len(decisions) != 1 || decisions[0].SourceType != "meeting" || !decisions[0].DecidedAt.Equal(jun15) {
		t.Fatalf("decisions: %+v", decisions)
	}
	later := &memDomain.DecisionMemory{ID: uuid.New(), OrgID: a.org, DecisionName: "Return annual discount to 15%", DecidedBy: a.owner, DecidedAt: time.Now(), CreatedAt: time.Now()}
	if err := engine.RecordDecision(asOwner, later); err != nil {
		t.Fatal(err)
	}
	if err := engine.SupersedeDecision(asOwner, a.org, decisions[0].ID, later.ID); err != nil {
		t.Fatal(err)
	}
	if d, _ := engine.GetDecision(asOwner, a.org, decisions[0].ID); d.Status != "superseded" || d.SupersededBy == nil {
		t.Fatalf("superseded decision: %+v", d)
	}

	// The context packet over real data answers the historical question with A.
	p := contextengine.NewBuilder(engineSources{engine}).Build(asMember, a.org, "What was our pricing policy in March 2026?")
	if len(p.Facts) != 1 || !strings.Contains(p.Facts[0].Text, "Policy A") || len(p.LaterVersions) != 1 {
		t.Fatalf("packet: %+v", p)
	}
	why := contextengine.NewBuilder(engineSources{engine}).Build(asMember, a.org, "Why did we move the annual discount to 20%?")
	if len(why.Decisions) == 0 || !strings.Contains(contextengine.Render(why, 0), "Annual churn was 3x monthly") {
		t.Fatalf("why packet: %+v", why.Decisions)
	}
}
