// Package mcpcapture implements the two-phase gate for knowledge proposed by
// a connected model over MCP. `capture_note` files a draft here and files an
// approval (subject `mcp_capture`) beside it; knowledge is created only by an
// explicit confirm — from the same MCP session (`capture_confirm`) or from a
// member with authority deciding the approval on the web. The draft record is
// the exact thing the user reviews; nothing is executed until a person said
// yes.
package mcpcapture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Statuses of a draft.
const (
	StatusProposed  = "proposed"
	StatusConfirmed = "confirmed"
	StatusRejected  = "rejected"
	StatusExpired   = "expired"
)

// maxNoteChars matches the old one-shot MCP capture cap: a note arriving over
// MCP is text a model wrote, so a far smaller bound than uploads applies.
const maxNoteChars = 200000

// TTL is how long a proposed draft can wait for a decision.
const TTL = actionpolicy.DefaultTTL // 24h — also the approval's TTL

// Errors the service returns; the MCP tool surfaces them as isError results.
var (
	ErrDraftNotFound     = errors.New("mcpcapture: draft not found")
	ErrDraftNotProposed  = errors.New("mcpcapture: draft is no longer proposed")
	ErrAlreadyConfirmed  = errors.New("mcpcapture: draft was already confirmed")
	ErrDraftExpired      = errors.New("mcpcapture: draft expired")
	ErrInvalidInput      = errors.New("mcpcapture: invalid draft")
	ErrIngestUnavailable = errors.New("mcpcapture: ingestion is not wired")
)

// NoteIngestor is the real ingestion pipeline
// (*services.DocumentIngestionService): validate → hash → dedupe → store →
// extract → queue, with ingestion billing.
type NoteIngestor interface {
	Ingest(ctx context.Context, source sources.DocumentSource) (*dto.UploadResponse, error)
}

// MemberRole reads the user's live workspace role ("" when not a member).
type MemberRole func(ctx context.Context, orgID, userID uuid.UUID) (string, error)

// ApprovalGateway is the slice of the approval system the drafts use:
// filing the pending review, and cancelling it once the MCP path confirmed.
type ApprovalGateway interface {
	Request(ctx context.Context, req approvals.Request) (*approvals.Approval, error)
	Cancel(ctx context.Context, orgID, id uuid.UUID) error
}

// Draft is one proposed capture, exactly as the user should review it.
type Draft struct {
	ID         uuid.UUID `json:"id"`
	OrgID      uuid.UUID `json:"org_id"`
	UserID     uuid.UUID `json:"user_id"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Visibility string    `json:"visibility"`
	Status     string    `json:"status"`
	// ClientHint is who proposed it through the wire (e.g. the connecting
	// agent's client info). Empty until provenance threading lands
	// (backflow §1); never invented.
	ClientHint string     `json:"client_hint"`
	ApprovalID *uuid.UUID `json:"approval_id,omitempty"`
	DocumentID *uuid.UUID `json:"document_id,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// ExecutionResult is what confirming produced.
type ExecutionResult struct {
	DocumentID string
	Status     string
	Duplicate  bool
	Visibility string
	// AlreadyConfirmed is true when the draft had been confirmed before and
	// the earlier item is returned again (retry-safe for clients).
	AlreadyConfirmed bool
}

// Repository stores drafts.
type Repository interface {
	Create(ctx context.Context, d *Draft) error
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	SetApproval(ctx context.Context, orgID, draftID, approvalID uuid.UUID) error
	SetDocument(ctx context.Context, orgID, draftID uuid.UUID, docID *uuid.UUID) error
	// Claim atomically flips proposed→confirmed and returns the row; the
	// returned error classifies why a claim could not happen.
	Claim(ctx context.Context, orgID, id uuid.UUID, now time.Time) (*Draft, error)
	// Release rolls a claim back to proposed (ingest failed).
	Release(ctx context.Context, orgID, id uuid.UUID) error
	// SetStatus records rejected/expired on a still-proposed draft.
	SetStatus(ctx context.Context, orgID, id uuid.UUID, status string) error
	// Get reads one draft regardless of status (classification and
	// idempotent confirm replies).
	Get(ctx context.Context, orgID, id uuid.UUID) (*Draft, error)
}

// Service is the two-phase capture gate.
type Service struct {
	repo      Repository
	notes     NoteIngestor
	role      MemberRole
	approvals ApprovalGateway
	now       func() time.Time
	log       *slog.Logger
}

// Note: role is the (unnamed) membership reader; the tools package's own
// MemberRole value is assignable to it.
func NewService(repo Repository, notes NoteIngestor, role func(ctx context.Context, orgID, userID uuid.UUID) (string, error), approvalSvc ApprovalGateway, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, notes: notes, role: role, approvals: approvalSvc, now: time.Now, log: log}
}

// SetClock replaces time.Now (tests).
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Wrap implements approvals.SubjectHandler so a web decision reaches the
// draft: approved → the note is ingested (unless it was already confirmed
// through MCP); rejected/expired → the draft is closed too.
func (s *Service) OnApproved(ctx context.Context, a *approvals.Approval, decidedBy uuid.UUID) error {
	d, err := s.get(ctx, a.OrgID, a.SubjectID)
	if err != nil {
		return err
	}
	switch d.Status {
	case StatusConfirmed:
		return nil // already executed through MCP; nothing to redo
	case StatusRejected, StatusExpired:
		return nil // a later confirm beat the decision to it; nothing to undo
	}
	if _, err := s.execute(ctx, d); err != nil {
		return err
	}
	return nil
}

func (s *Service) OnRejected(ctx context.Context, a *approvals.Approval, decidedBy uuid.UUID) error {
	d, err := s.get(ctx, a.OrgID, a.SubjectID)
	if err != nil {
		return err
	}
	if d.Status != StatusProposed {
		return nil // confirmed through MCP already; the veto came too late
	}
	return s.repo.SetStatus(ctx, a.OrgID, d.ID, StatusRejected)
}

func (s *Service) OnExpired(ctx context.Context, a *approvals.Approval) error {
	d, err := s.get(ctx, a.OrgID, a.SubjectID)
	if err != nil {
		return err
	}
	if d.Status != StatusProposed {
		return nil
	}
	return s.repo.SetStatus(ctx, a.OrgID, d.ID, StatusExpired)
}

// Propose files a draft and the matching approval. The draft passes the same
// checks the old one-shot tool did: a live member who is not a viewer,
// bounded content, a real visibility.
func (s *Service) Propose(ctx context.Context, orgID, userID uuid.UUID, title, content, visibility, clientHint string) (*Draft, error) {
	if err := s.mustBeMember(ctx, orgID, userID); err != nil {
		return nil, err
	}
	title, content = strings.TrimSpace(title), strings.TrimSpace(content)
	if title == "" || content == "" {
		return nil, fmt.Errorf("%w: a title and content are required", ErrInvalidInput)
	}
	if utf8.RuneCountInString(content) > maxNoteChars {
		return nil, fmt.Errorf("%w: the note is too long (max %d characters) — split it into several notes", ErrInvalidInput, maxNoteChars)
	}
	vis, ok := docattr.NormalizeVisibility(visibility)
	if !ok {
		return nil, fmt.Errorf("%w: visibility must be \"workspace\" or \"private\"", ErrInvalidInput)
	}
	now := s.now()
	d := &Draft{
		ID: uuid.New(), OrgID: orgID, UserID: userID,
		Title: title, Content: content, Visibility: vis,
		Status: StatusProposed, ClientHint: clientHint,
		ExpiresAt: now.Add(TTL), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.Create(ctx, d); err != nil {
		return nil, err
	}
	if s.approvals == nil {
		return d, nil
	}
	// The web mirror of the in-chat gate: workspace owner/admin may decide
	// it there; the proposing user may too. The approval carries the full
	// payload — the exact thing that will be stored — so reviewing it on
	// the web is as complete as reviewing it in the chat.
	payload, err := json.Marshal(map[string]interface{}{
		"title":        d.Title,
		"content":      d.Content,
		"visibility":   d.Visibility,
		"proposed_via": "mcp",
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	ap, err := s.approvals.Request(ctx, approvals.Request{
		OrgID: orgID, SubjectID: d.ID,
		SubjectType:     approvals.SubjectMcpCapture,
		Title:           "Knowledge proposed by a connected AI: " + d.Title,
		RequestedBy:     &userID,
		RequestedByKind: actionpolicy.KindUser,
		Reason:          "a connected model proposed writing this into the workspace's knowledge",
		Payload:         payload,
		Decision: actionpolicy.Decision{
			Outcome:             actionpolicy.Approve,
			Risk:                actionpolicy.RiskMedium,
			Reason:              "model-written content enters the knowledge base",
			ApproverRoles:       []string{actionpolicy.RoleOwner, actionpolicy.RoleAdmin},
			RequesterMayApprove: true,
			TTL:                 TTL,
		},
	})
	if err != nil {
		// No draft without its gate: undo the draft instead of leaving an
		// ungated proposal behind.
		_ = s.repo.Delete(ctx, orgID, d.ID)
		return nil, fmt.Errorf("open approval: %w", err)
	}
	if err := s.repo.SetApproval(ctx, orgID, d.ID, ap.ID); err != nil {
		return nil, err
	}
	d.ApprovalID = &ap.ID
	return d, nil
}

// Result of Confirm (the MCP path).
type ConfirmResult struct {
	Execution *ExecutionResult
	// Draft is the draft as it stands after the confirm — for idempotent
	// replies (AlreadyConfirmed) the tool echoes the stored item.
	Draft *Draft
}

// Confirm claims the draft (the only path from proposed to knowledge over
// MCP) and runs it through the real ingestion pipeline. Concurrent confirms —
// MCP vs a web decision — are serialized by the single-row claim.
func (s *Service) Confirm(ctx context.Context, orgID, userID, draftID uuid.UUID) (*ConfirmResult, error) {
	if err := s.mustBeMember(ctx, orgID, userID); err != nil {
		return nil, err
	}
	d, err := s.repo.Claim(ctx, orgID, draftID, s.now())
	if err != nil {
		// Classify for the client: a confirm raced with another decision.
		got, gerr := s.get(ctx, orgID, draftID)
		switch {
		case gerr != nil:
			return nil, gerr
		case got.Status == StatusConfirmed && got.DocumentID != nil:
			return &ConfirmResult{Draft: got, Execution: &ExecutionResult{
				DocumentID: got.DocumentID.String(), AlreadyConfirmed: true,
				Status: StatusConfirmed, Visibility: got.Visibility,
			}}, nil
		case got.Status == StatusConfirmed:
			return nil, fmt.Errorf("%w and its ingestion is still in flight", ErrAlreadyConfirmed)
		case got.Status == StatusRejected:
			return nil, fmt.Errorf("%w: it was rejected on the web", ErrDraftNotProposed)
		case got.Status == StatusExpired:
			return nil, ErrDraftExpired
		case got.Status == StatusProposed && got.ExpiresAt.Before(s.now()):
			// Still marked proposed but its time ran out — the sweeper has
			// not stamped it yet; the answer to the client is the same.
			return nil, ErrDraftExpired
		default:
			return nil, err
		}
	}
	res, err := s.execute(ctx, d)
	if err != nil {
		// Release so the draft can be retried (the claim succeeded but
		// ingestion did not — swallowing that would lose the draft).
		_ = s.repo.Release(ctx, orgID, draftID)
		return nil, err
	}
	return &ConfirmResult{Draft: d, Execution: res}, nil
}

// execute runs a claimed draft's content through the real ingestion pipeline
// (validate → hash → dedupe → store → extract → queue, with billing) and
// records the item back on the draft. Claimed first, executed afterwards.
func (s *Service) execute(ctx context.Context, d *Draft) (*ExecutionResult, error) {
	if s.repo == nil || s.notes == nil {
		return nil, ErrIngestUnavailable
	}
	body := d.Content
	if !strings.HasPrefix(strings.TrimSpace(body), "#") {
		body = "# " + d.Title + "\n\n" + body
	}
	ictx := docattr.WithCreator(ctx, d.UserID.String())
	ictx = docattr.WithVisibility(ictx, d.Visibility)
	ictx = docattr.WithSourceType(ictx, docattr.SourceNote)
	src := sources.NewUploadSource(d.OrgID.String(), noteFilename(d.Title), "text/markdown", int64(len(body)), strings.NewReader(body))
	res, err := s.notes.Ingest(ictx, src)
	if err != nil {
		s.log.Warn("mcp capture draft ingestion failed", "draft_id", d.ID, "error", err)
		return nil, fmt.Errorf("could not save the note: %v", err)
	}
	docID, err := uuid.Parse(res.ID)
	if err != nil {
		return nil, fmt.Errorf("could not record the saved note: %v", err)
	}
	if err := s.repo.SetDocument(ctx, d.OrgID, d.ID, &docID); err != nil {
		return nil, err
	}
	s.cancelApproval(ctx, d)
	return &ExecutionResult{
		DocumentID: res.ID, Status: res.Status, Duplicate: res.Duplicate, Visibility: d.Visibility,
	}, nil
}

// cancelApproval mirrors the confirm on the web: a draft executed through MCP
// does not need a pending approval on top of it. Best-effort — if the approver
// already decided, the decision stands in the audit log either way.
func (s *Service) cancelApproval(ctx context.Context, d *Draft) {
	if s.approvals == nil || d.ApprovalID == nil {
		return
	}
	if err := s.approvals.Cancel(ctx, d.OrgID, *d.ApprovalID); err != nil {
		s.log.Warn("mcp capture draft approval cancel failed", "draft_id", d.ID, "error", err)
	}
}

// mustBeMember is the same live-membership rule the tool surface applies: the
// requester is still in the workspace, and can still write to it.
func (s *Service) mustBeMember(ctx context.Context, orgID, userID uuid.UUID) error {
	if s.role == nil {
		return nil
	}
	roleGot, err := s.role(ctx, orgID, userID)
	if err != nil {
		return fmt.Errorf("could not verify workspace membership")
	}
	switch strings.ToLower(roleGot) {
	case "":
		return fmt.Errorf("the token's owner is no longer a member of this workspace")
	case "viewer":
		return fmt.Errorf("viewers can't add knowledge to this workspace")
	}
	return nil
}

// get reads a draft, wrapping not-found errors.
func (s *Service) get(ctx context.Context, orgID, draftID uuid.UUID) (*Draft, error) {
	d, err := s.repo.Get(ctx, orgID, draftID)
	switch {
	case err != nil:
		return nil, err
	case d == nil:
		return nil, ErrDraftNotFound
	}
	return d, nil
}

// noteFilename makes a safe .md filename from a title (the title becomes the
// item's name) — identical to the tool's old one-shot filename.
func noteFilename(title string) string {
	r := strings.NewReplacer("/", "-", "\\", "-", "\x00", "", "\n", " ", "\r", " ")
	t := strings.TrimSpace(r.Replace(title))
	if utf8.RuneCountInString(t) > 120 {
		t = string([]rune(t)[:120])
	}
	if t == "" {
		t = "Note"
	}
	return t + ".md"
}
