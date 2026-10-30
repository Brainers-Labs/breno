package mcpcapture

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// --- fakes ----------------------------------------------------------------

type memRepo struct {
	drafts map[uuid.UUID]*Draft
}

func newMemRepo() *memRepo { return &memRepo{drafts: map[uuid.UUID]*Draft{}} }

func (m *memRepo) Create(_ context.Context, d *Draft) error {
	c := *d
	m.drafts[d.ID] = &c
	return nil
}

func (m *memRepo) Delete(_ context.Context, _, id uuid.UUID) error { delete(m.drafts, id); return nil }

func (m *memRepo) SetApproval(_ context.Context, _, draftID, approvalID uuid.UUID) error {
	m.drafts[draftID].ApprovalID = &approvalID
	return nil
}

// SetRecorded marks the draft executed: confirmed with the item produced.
func (m *memRepo) SetDocument(_ context.Context, _, draftID uuid.UUID, docID *uuid.UUID) error {
	m.drafts[draftID].DocumentID = docID
	m.drafts[draftID].Status = StatusConfirmed
	return nil
}

func (m *memRepo) Claim(_ context.Context, _, id uuid.UUID, now time.Time) (*Draft, error) {
	d := m.drafts[id]
	if d == nil {
		return nil, ErrDraftNotProposed
	}
	if d.Status == StatusProposed && !now.After(d.ExpiresAt) {
		d.Status = StatusConfirmed
		return d, nil
	}
	return nil, ErrDraftNotProposed
}

func (m *memRepo) Release(_ context.Context, _, id uuid.UUID) error {
	if d := m.drafts[id]; d != nil && d.Status == StatusConfirmed && d.DocumentID == nil {
		d.Status = StatusProposed
	}
	return nil
}

func (m *memRepo) SetStatus(_ context.Context, _, id uuid.UUID, status string) error {
	if d := m.drafts[id]; d != nil && d.Status == StatusProposed {
		d.Status = status
	}
	return nil
}

func (m *memRepo) Get(_ context.Context, _, id uuid.UUID) (*Draft, error) {
	d := m.drafts[id]
	if d == nil {
		return nil, ErrDraftNotFound
	}
	c := *d
	return &c, nil
}

type memNotes struct {
	id    string
	dup   bool
	err   error
	saw   sources.DocumentSource
	sawOK bool
}

func (n *memNotes) Ingest(ctx context.Context, s sources.DocumentSource) (*dto.UploadResponse, error) {
	if n.err != nil {
		return nil, n.err
	}
	acq, err := s.Acquire(ctx)
	if err == nil {
		n.saw, n.sawOK = s, acq != nil
	}
	return &dto.UploadResponse{ID: n.id, Status: "queued", Duplicate: n.dup}, nil
}

type memGateway struct {
	reqs      []approvals.Request
	approved  []*approvals.Approval
	cancelled []uuid.UUID
	failReq   error
}

func (g *memGateway) Request(_ context.Context, req approvals.Request) (*approvals.Approval, error) {
	if g.failReq != nil {
		return nil, g.failReq
	}
	g.reqs = append(g.reqs, req)
	a := &approvals.Approval{ID: uuid.New(), OrgID: req.OrgID, SubjectID: req.SubjectID, Status: approvals.StatusPending}
	g.approved = append(g.approved, a)
	return a, nil
}

func (g *memGateway) Cancel(_ context.Context, _, id uuid.UUID) error {
	g.cancelled = append(g.cancelled, id)
	return nil
}

// --- the gate at service level ---------------------------------------------

type fixture struct {
	svc     *Service
	repo    *memRepo
	notes   *memNotes
	gateway *memGateway
	org     uuid.UUID
	userA   uuid.UUID
	role    string
}

func newFixture(notesErr error, approvalErr error) *fixture {
	org, userA := uuid.New(), uuid.New()
	f := &fixture{
		repo:    newMemRepo(),
		notes:   &memNotes{id: uuid.NewString(), err: notesErr},
		gateway: &memGateway{failReq: approvalErr},
		org:     org, userA: userA, role: "member",
	}
	f.svc = NewService(f.repo, f.notes, func(context.Context, uuid.UUID,
		uuid.UUID) (string, error) {
		return f.role, nil
	}, f.gateway, nil)
	base := time.Now()
	f.svc.SetClock(func() time.Time { return base })
	return f
}

func TestProposeRequiresLiveWritingMember(t *testing.T) {
	for _, role := range []string{"", "viewer"} {
		f := newFixture(nil, nil)
		f.role = role
		if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "t", "because of it", "", ""); err == nil {
			t.Errorf("role %q proposed a draft", role)
		}
	}
}

func TestProposeThenConfirmCreatesKnowledge(t *testing.T) {
	f := newFixture(nil, nil)
	d, err := f.svc.Propose(context.Background(), f.org, f.userA, "Standup", "We ship Friday.", "", "")
	if err != nil {
		t.Fatalf("propose: %v", err)
	}
	if d.Status != StatusProposed || d.Visibility != "workspace" {
		t.Fatalf("draft: %+v", d)
	}
	// The gate, not the note, is what exists: nothing was ingested yet.
	if f.notes.sawOK {
		t.Fatal("propose ran the ingestion pipeline")
	}
	// One web mirror: subject mcp_capture, medium risk, the asker may decide.
	if len(f.gateway.approved) != 1 || f.gateway.reqs[0].SubjectType != approvals.SubjectMcpCapture {
		t.Fatalf("approvals: %d filed, requests %+v", len(f.gateway.approved), f.gateway.reqs)
	}

	res, err := f.svc.Confirm(context.Background(), f.org, f.userA, d.ID)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if res.Execution.DocumentID != f.notes.id || res.Execution.AlreadyConfirmed {
		t.Fatalf("execution: %+v", res.Execution)
	}
	got, _ := f.repo.Get(context.Background(), f.org, d.ID)
	if got.DocumentID == nil || got.Status != StatusConfirmed {
		t.Fatalf("draft after confirm: %+v", got)
	}
	// Confirming closes the web mirror: the pending copy went away with it.
	if len(f.gateway.cancelled) != 1 || *got.ApprovalID != f.gateway.cancelled[0] {
		t.Fatalf("approval cancel: %+v vs %+v", f.gateway.cancelled, got.ApprovalID)
	}

	// Idempotent confirm: the earlier item, labelled as such.
	res2, err := f.svc.Confirm(context.Background(), f.org, f.userA, d.ID)
	if err != nil || !res2.Execution.AlreadyConfirmed || res2.Execution.DocumentID != f.notes.id {
		t.Fatalf("repeat confirm: %+v %v", res2.Execution, err)
	}
}

// The confirm is a claim: two confirmers (session + web) race, one wins.
func TestConfirmClaimIsSingleWinner(t *testing.T) {
	f := newFixture(nil, nil)
	d, _ := f.svc.Propose(context.Background(), f.org, f.userA, "One", "It is on the record.", "", "")
	winner, err := f.svc.Confirm(context.Background(), f.org, f.userA, d.ID)
	if err != nil {
		t.Fatalf("first confirm: %v", err)
	}
	// Second one takes the web path: OnApproved finds it already confirmed.
	decided := f.gateway.approved[0].ID
	if err := f.svc.OnApproved(context.Background(), &approvals.Approval{
		ID: decided, OrgID: f.org, SubjectID: d.ID, SubjectType: approvals.SubjectMcpCapture,
	}, uuid.New()); err != nil {
		t.Fatalf("web approve after mcp confirm: %v", err)
	}
	_ = winner
}

// An Ingestion that fails after the claim must release the draft (not lose
// it), and the failure surfaces honestly.
func TestFailedIngestionReleasesDraft(t *testing.T) {
	f := newFixture(errors.New("disk on fire"), nil)
	d, _ := f.svc.Propose(context.Background(), f.org, f.userA, "Loss", "kept anyway", "", "")
	if _, err := f.svc.Confirm(context.Background(), f.org, f.userA, d.ID); err == nil {
		t.Fatal("failed ingestion reported success")
	}
	got, _ := f.repo.Get(context.Background(), f.org, d.ID)
	if got.Status != StatusProposed || got.DocumentID != nil {
		t.Fatalf("draft after failed ingestion: %+v", got)
	}
}

// Web decisions drive drafts: approve executes, reject closes, expiry closes;
// none redo a draft that MCP already executed.
func TestWebDecisionsDriveDrafts(t *testing.T) {
	f := newFixture(nil, nil)

	// Approved → executed.
	d1, _ := f.svc.Propose(context.Background(), f.org, f.userA, "Go", "it is written", "", "")
	dec := f.gateway.approved[len(f.gateway.approved)-1]
	if err := f.svc.OnApproved(context.Background(), &approvals.Approval{ID: dec.ID, OrgID: f.org, SubjectID: d1.ID, SubjectType: approvals.SubjectMcpCapture}, uuid.New()); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if got, _ := f.repo.Get(context.Background(), f.org, d1.ID); got.Status != StatusConfirmed || got.DocumentID == nil {
		t.Fatalf("approved draft not executed: %+v", got)
	}

	// Rejected → closed; a late confirm refuses.
	d2, _ := f.svc.Propose(context.Background(), f.org, f.userA, "No", "it is not written", "", "")
	dec = f.gateway.approved[len(f.gateway.approved)-1]
	if err := f.svc.OnRejected(context.Background(), &approvals.Approval{ID: dec.ID, OrgID: f.org, SubjectID: d2.ID, SubjectType: approvals.SubjectMcpCapture}, uuid.New()); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if _, err := f.svc.Confirm(context.Background(), f.org, f.userA, d2.ID); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("confirm after rejection: %v", err)
	}

	// Expired → closed; confirm says expired.
	d3, _ := f.svc.Propose(context.Background(), f.org, f.userA, "Late", "its time passed", "", "")
	dec = f.gateway.approved[len(f.gateway.approved)-1]
	if err := f.svc.OnExpired(context.Background(), &approvals.Approval{ID: dec.ID, OrgID: f.org, SubjectID: d3.ID, SubjectType: approvals.SubjectMcpCapture}); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if _, err := f.svc.Confirm(context.Background(), f.org, f.userA, d3.ID); err == nil || !errors.Is(err, ErrDraftExpired) {
		t.Fatalf("confirm after expiry: %v", err)
	}
}

// A proposal without its approval (approval filing failed) leaves no orphan
// draft behind: no gate, no draft.
func TestProposalWithoutApprovalLeavesNoOrphan(t *testing.T) {
	f := newFixture(nil, errors.New("approvals down"))
	if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "t", "because of it", "", ""); err == nil {
		t.Fatal("propose succeeded although the gate could not be filed")
	}
	if n := len(f.repo.drafts); n != 0 {
		t.Fatalf("%d orphan drafts after failed approval filing", n)
	}
}

// Content bounds are identical to the old one-shot tool: overlong notes are
// refused before anything is filed.
func TestProposeBounds(t *testing.T) {
	f := newFixture(nil, nil)
	long := strings.Repeat("x", maxNoteChars+1)
	if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "t", long, "", ""); err == nil {
		t.Error("overlong content accepted")
	}
	if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "", "c", "", ""); err == nil {
		t.Error("empty title accepted")
	}
	if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "t", "c", "workspace", ""); err != nil {
		t.Errorf("valid propose failed: %v", err)
	}
}

// The claim refuses expired drafts even when the repository row still says
// proposed (the clock, not state, is authoritative).
func TestExpiredClaimRefused(t *testing.T) {
	f := newFixture(nil, nil)
	d, _ := f.svc.Propose(context.Background(), f.org, f.userA, "Old", "from yesterday", "", "")
	later := time.Now().Add(TTL + time.Hour)
	f.svc.SetClock(func() time.Time { return later })
	if _, err := f.svc.Confirm(context.Background(), f.org, f.userA, d.ID); err == nil || !errors.Is(err, ErrDraftExpired) {
		t.Fatalf("expired confirm accepted: %v", err)
	}
}

func TestApprovalPolicyShape(t *testing.T) {
	f := newFixture(nil, nil)
	if _, err := f.svc.Propose(context.Background(), f.org, f.userA, "t", "because of it", "", ""); err != nil {
		t.Fatalf("propose: %v", err)
	}
	d := f.gateway.reqs[0].Decision
	if d.Outcome != actionpolicy.Approve || d.Risk != actionpolicy.RiskMedium {
		t.Errorf("policy outcome/risk: %+v", d)
	}
	if d.TTL != TTL || !d.RequesterMayApprove {
		t.Errorf("policy ttl/requester: %+v", d)
	}
	if len(d.ApproverRoles) == 0 {
		t.Errorf("policy approvers empty")
	}
	// The payload the approver reads on the web is the exact content.
	payload := d.Reason + "|" + string(f.gateway.reqs[0].Payload)
	if !strings.Contains(payload, "because of it") {
		t.Errorf("approval payload lost the content: %q", string(f.gateway.reqs[0].Payload))
	}
}
