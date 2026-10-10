package contextbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	domain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// fakes

type fakeMembership struct {
	members map[string]bool
}

func (f *fakeMembership) IsMember(_ context.Context, userID, workspaceID uuid.UUID) (bool, error) {
	k := userID.String() + ":" + workspaceID.String()
	return f.members[k], nil
}

type fakeMemory struct {
	records []*domain.MemoryRecord
}

func (f *fakeMemory) Recall(_ context.Context, orgID uuid.UUID, _ domain.MemoryLayer, query string) ([]*domain.MemoryRecord, error) {
	var out []*domain.MemoryRecord
	for _, r := range f.records {
		if r.WorkspaceID == orgID || r.OrgID == orgID {
			// simple contains match like engine.Recall
			if query == "" {
				out = append(out, r)
			} else {
				if containsFold(r.Key, query) || containsFold(string(r.Value), query) {
					out = append(out, r)
				}
			}
		}
	}
	return out, nil
}

func containsFold(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	ls := toLower(s)
	lsub := toLower(sub)
	return len(ls) >= len(lsub) && search(ls, lsub)
}
func toLower(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		b[i] = c
	}
	return string(b)
}
func search(s, sub string) bool {
	if len(sub) > len(s) {
		return false
	}
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

type fakeEnforcer struct {
	allowed map[string]struct{}
}

func (f *fakeEnforcer) FilterMemoryRecords(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ []uuid.UUID, records []*domain.MemoryRecord) ([]*domain.MemoryRecord, error) {
	out := make([]*domain.MemoryRecord, 0, len(records))
	for _, r := range records {
		s := r.Sensitivity
		if s == "" {
			s = "internal"
		}
		if s == "public" || s == "internal" {
			out = append(out, r)
			continue
		}
		if _, ok := f.allowed[s]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

type fakeAudit struct {
	entries []auditEntry
}
type auditEntry struct {
	orgID, actorID                            uuid.UUID
	action, resourceType, resourceID, outcome string
}

func (f *fakeAudit) WriteAudit(_ context.Context, orgID, actorID uuid.UUID, action, resourceType, resourceID, outcome string) error {
	f.entries = append(f.entries, auditEntry{orgID, actorID, action, resourceType, resourceID, outcome})
	return nil
}

type memRepo struct {
	store map[uuid.UUID]*BridgeRequest
}

func newMemRepo() *memRepo { return &memRepo{store: make(map[uuid.UUID]*BridgeRequest)} }
func (m *memRepo) Create(_ context.Context, b *BridgeRequest) error {
	c := *b
	m.store[b.ID] = &c
	return nil
}
func (m *memRepo) Get(_ context.Context, id uuid.UUID) (*BridgeRequest, error) {
	b, ok := m.store[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	c := *b
	return &c, nil
}
func (m *memRepo) ListByActor(_ context.Context, actorID uuid.UUID) ([]*BridgeRequest, error) {
	var out []*BridgeRequest
	for _, b := range m.store {
		if b.ActorID == actorID {
			c := *b
			out = append(out, &c)
		}
	}
	return out, nil
}
func (m *memRepo) UpdateStatus(_ context.Context, id uuid.UUID, status Status, consentedAt *time.Time) error {
	b, ok := m.store[id]
	if !ok {
		return fmt.Errorf("not found")
	}
	b.Status = status
	b.UpdatedAt = time.Now()
	if consentedAt != nil {
		b.ConsentedAt = consentedAt
	}
	return nil
}

// helpers

func mustUUID() uuid.UUID { return uuid.New() }

func setupService(members map[string]bool, mem *fakeMemory, enf *fakeEnforcer, audit *fakeAudit) (*Service, *memRepo) {
	repo := newMemRepo()
	ms := &fakeMembership{members: members}
	if mem == nil {
		mem = &fakeMemory{}
	}
	if audit == nil {
		audit = &fakeAudit{}
	}
	svc := NewService(repo, ms, enf, mem, audit, nil)
	return svc, repo
}

func TestRequestBridgeDualMembershipFailure(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		// missing tgt
	}
	svc, _ := setupService(members, nil, nil, nil)
	_, err := svc.RequestBridge(context.Background(), src, tgt, actor, "need acme")
	if err == nil {
		t.Fatal("expected error when not member in target")
	}
}

func TestRequestBridgeSuccessPending(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	audit := &fakeAudit{}
	svc, repo := setupService(members, nil, nil, audit)
	b, err := svc.RequestBridge(context.Background(), src, tgt, actor, "acme meeting")
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != StatusPending {
		t.Fatalf("want pending got %s", b.Status)
	}
	if len(audit.entries) != 1 || audit.entries[0].action != "bridge.requested" {
		t.Fatalf("audit missing %+v", audit.entries)
	}
	// verify stored
	got, _ := repo.Get(context.Background(), b.ID)
	if got.Status != StatusPending {
		t.Fatal("stored status")
	}
}

func TestRequestBridgeSameWorkspace(t *testing.T) {
	ws := mustUUID()
	actor := mustUUID()
	members := map[string]bool{actor.String() + ":" + ws.String(): true}
	svc, _ := setupService(members, nil, nil, nil)
	_, err := svc.RequestBridge(context.Background(), ws, ws, actor, "x")
	if err != ErrSameWorkspace {
		t.Fatalf("want ErrSameWorkspace got %v", err)
	}
}

func TestConfirmBridgeWithoutConsentDeniedRetrieval(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	mem := &fakeMemory{records: []*domain.MemoryRecord{
		{ID: mustUUID(), OrgID: tgt, WorkspaceID: tgt, Key: "acme deal", Value: json.RawMessage(`"acme confidential"`), Sensitivity: "internal"},
	}}
	svc, _ := setupService(members, mem, &fakeEnforcer{allowed: map[string]struct{}{}}, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "acme")
	_, err := svc.RetrieveWithBridge(context.Background(), b.ID, actor, nil, "acme")
	if err != ErrNotConsented {
		t.Fatalf("want ErrNotConsented got %v", err)
	}
}

func TestConfirmBridgeWithConsentAllowed(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	mem := &fakeMemory{records: []*domain.MemoryRecord{
		{ID: mustUUID(), OrgID: tgt, WorkspaceID: tgt, Key: "acme", Value: json.RawMessage(`"acme org context"`), Sensitivity: "internal"},
	}}
	audit := &fakeAudit{}
	svc, _ := setupService(members, mem, &fakeEnforcer{allowed: map[string]struct{}{}}, audit)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "acme")
	_, err := svc.ConfirmBridge(context.Background(), b.ID, actor)
	if err != nil {
		t.Fatal(err)
	}
	records, err := svc.RetrieveWithBridge(context.Background(), b.ID, actor, nil, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("want 1 got %d", len(records))
	}
	// audit should have requested, consented, retrieved
	found := map[string]bool{}
	for _, e := range audit.entries {
		found[e.action] = true
	}
	for _, act := range []string{"bridge.requested", "bridge.consented", "bridge.retrieved"} {
		if !found[act] {
			t.Fatalf("missing audit %s %+v", act, audit.entries)
		}
	}
}

func TestDualMembershipBothDirections(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	// only target member
	members := map[string]bool{actor.String() + ":" + tgt.String(): true}
	svc, _ := setupService(members, nil, nil, nil)
	_, err := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	if err == nil {
		t.Fatal("should fail source membership")
	}
	members2 := map[string]bool{actor.String() + ":" + src.String(): true}
	svc2, _ := setupService(members2, nil, nil, nil)
	_, err = svc2.RequestBridge(context.Background(), src, tgt, actor, "r")
	if err == nil {
		t.Fatal("should fail target membership")
	}
}

func TestSensitivityGrantDeniedEvenIfConsented(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	// org has confidential record, actor not granted confidential
	mem := &fakeMemory{records: []*domain.MemoryRecord{
		{ID: mustUUID(), OrgID: tgt, WorkspaceID: tgt, Key: "acme salary", Value: json.RawMessage(`"acme salary data"`), Sensitivity: "confidential"},
		{ID: mustUUID(), OrgID: tgt, WorkspaceID: tgt, Key: "acme public", Value: json.RawMessage(`"public acme"`), Sensitivity: "public"},
	}}
	// no grant
	enf := &fakeEnforcer{allowed: map[string]struct{}{}}
	svc, _ := setupService(members, mem, enf, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "acme")
	_, _ = svc.ConfirmBridge(context.Background(), b.ID, actor)
	records, err := svc.RetrieveWithBridge(context.Background(), b.ID, actor, nil, "acme")
	if err != nil {
		t.Fatal(err)
	}
	// confidential should be filtered, only public remains
	if len(records) != 1 {
		t.Fatalf("want 1 public record, got %d", len(records))
	}
	if records[0].Sensitivity != "public" {
		t.Fatalf("want public, got %s", records[0].Sensitivity)
	}
	// now grant confidential
	enf2 := &fakeEnforcer{allowed: map[string]struct{}{"confidential": {}}}
	svc2, _ := setupService(members, mem, enf2, nil)
	// reuse same bridge store? Create new bridge
	b2, _ := svc2.RequestBridge(context.Background(), src, tgt, actor, "acme")
	_, _ = svc2.ConfirmBridge(context.Background(), b2.ID, actor)
	records2, _ := svc2.RetrieveWithBridge(context.Background(), b2.ID, actor, nil, "acme")
	if len(records2) != 2 {
		t.Fatalf("grant confidential should yield 2, got %d", len(records2))
	}
}

func TestRetrieveWithoutConsentReturnsZero(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, &fakeMemory{}, nil, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "acme")
	_, err := svc.RetrieveWithBridge(context.Background(), b.ID, actor, nil, "")
	if err != ErrNotConsented {
		t.Fatalf("want ErrNotConsented, got %v", err)
	}
}

func TestE2EAcmeScenario(t *testing.T) {
	personal := mustUUID()
	org := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + personal.String(): true,
		actor.String() + ":" + org.String():      true,
	}
	// personal calendar event with Acme
	content := "meeting with Acme investor tomorrow"
	if !ContainsAcme(content) {
		t.Fatal("should contain acme")
	}
	msg := ProposalMessage("Acme Workspace")
	if msg == "" {
		t.Fatal("proposal empty")
	}
	// org memory with Acme entity
	orgRecord := &domain.MemoryRecord{ID: mustUUID(), OrgID: org, WorkspaceID: org, Key: "Acme investor", Value: json.RawMessage(`"Acme Series A details"`), Sensitivity: "internal"}
	mem := &fakeMemory{records: []*domain.MemoryRecord{orgRecord}}
	audit := &fakeAudit{}
	svc, _ := setupService(members, mem, &fakeEnforcer{allowed: map[string]struct{}{}}, audit)
	// flow: request bridge
	b, err := svc.RequestBridge(context.Background(), personal, org, actor, content)
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != StatusPending {
		t.Fatal("pending")
	}
	// confirm
	cb, err := svc.ConfirmBridge(context.Background(), b.ID, actor)
	if err != nil {
		t.Fatal(err)
	}
	if cb.Status != StatusConsented {
		t.Fatal("consented")
	}
	// retrieve
	records, err := svc.RetrieveWithBridge(context.Background(), b.ID, actor, nil, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("want 1 acme context got %d", len(records))
	}
	// audit log exists for all three acts
	actions := map[string]int{}
	for _, e := range audit.entries {
		actions[e.action]++
	}
	if actions["bridge.requested"] != 1 || actions["bridge.consented"] != 1 || actions["bridge.retrieved"] != 1 {
		t.Fatalf("audit %+v", actions)
	}
}

func TestConfirmRequiresSameActor(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	other := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
		other.String() + ":" + src.String(): true,
		other.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	_, err := svc.ConfirmBridge(context.Background(), b.ID, other)
	if err != ErrNotOwner {
		t.Fatalf("want ErrNotOwner got %v", err)
	}
}

func TestIsConsentedHelper(t *testing.T) {
	src := mustUUID()
	tgt := mustUUID()
	actor := mustUUID()
	members := map[string]bool{
		actor.String() + ":" + src.String(): true,
		actor.String() + ":" + tgt.String(): true,
	}
	svc, _ := setupService(members, nil, nil, nil)
	b, _ := svc.RequestBridge(context.Background(), src, tgt, actor, "r")
	ok, _ := svc.IsConsented(context.Background(), b.ID)
	if ok {
		t.Fatal("should not be consented")
	}
	_, _ = svc.ConfirmBridge(context.Background(), b.ID, actor)
	ok, _ = svc.IsConsented(context.Background(), b.ID)
	if !ok {
		t.Fatal("should be consented")
	}
}
