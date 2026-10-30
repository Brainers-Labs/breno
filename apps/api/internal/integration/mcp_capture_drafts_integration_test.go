package integration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/interfaces/mcp/mcptest"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
	"company-brain/api/internal/mcpcapture"
	"github.com/google/uuid"
)

// newCaptureDraftService wires the real two-phase gate (drafts + approvals
// over the same pool, real ingestion) for the MCP endpoint fixture.
func newCaptureDraftService(t *testing.T, f *readAccessFixture, ingest *services.DocumentIngestionService) *mcpcapture.Service {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	apSvc := approvals.NewService(approvals.NewPGRepository(f.pool), approvals.NewPGAudit(f.pool), log)
	svc := mcpcapture.NewService(mcpcapture.NewPGRepository(f.pool), ingest, mcpTools.MemberRoleFromDB(f.pool), apSvc, log)
	apSvc.Handle(approvals.SubjectMcpCapture, svc)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM mcp_capture_drafts WHERE org_id = $1`, f.org)
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM approvals WHERE org_id = $1 AND subject_type = $2`, f.org, approvals.SubjectMcpCapture)
	})
	return svc
}

// TestMCPCaptureDrafts_TwoPhases drives capture_note → capture_confirm end to
// end over the real MCP transport and real ingestion: a propose saves
// nothing, files exactly one pending approval, and only a confirm executes —
// with web rejection closing the door on the confirm.
func TestMCPCaptureDrafts_TwoPhases(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	ctx := orgScope(f.org)
	c := &mcptest.Client{URL: e.url, Token: e.token(t, f.plain, "write", "read")}
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}

	// 1. Propose: nothing in documents yet; one pending draft + approval.
	body := "Quarterly okapi plan " + uuid.NewString()
	res, err := c.CallTool("capture_note", map[string]interface{}{"title": "Okapi plan", "content": body, "visibility": "private"})
	if err != nil || res.IsError {
		t.Fatalf("capture_note: %+v %v", res, err)
	}
	var prop struct {
		DraftID   string `json:"draft_id"`
		Status    string `json:"status"`
		ID        string `json:"id"`
		ExpiresAt string `json:"expires_at"`
	}
	_ = json.Unmarshal([]byte(res.Text), &prop)
	if prop.DraftID == "" || prop.Status != "proposed" || prop.ID != "" || prop.ExpiresAt == "" {
		t.Fatalf("propose result: %s", res.Text)
	}
	draftID := uuid.MustParse(prop.DraftID)

	var status, vis string
	var approvalID *uuid.UUID
	var docID *uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT status, visibility, approval_id, document_id FROM mcp_capture_drafts
		WHERE org_id = $1 AND id = $2`, f.org, draftID).Scan(&status, &vis, &approvalID, &docID); err != nil {
		t.Fatal(err)
	}
	if status != "proposed" || vis != "private" || approvalID == nil || docID != nil {
		t.Fatalf("draft row: status=%s vis=%s approval=%v doc=%v", status, vis, approvalID, docID)
	}
	var subjectType, apprStatus, payload string
	if err := f.pool.QueryRow(ctx, `SELECT subject_type, status, payload::text FROM approvals
		WHERE org_id = $1 AND id = $2`, f.org, *approvalID).Scan(&subjectType, &apprStatus, &payload); err != nil {
		t.Fatal(err)
	}
	if subjectType != approvals.SubjectMcpCapture || apprStatus != "pending" {
		t.Fatalf("approval: %s/%s", subjectType, apprStatus)
	}
	if !strings.Contains(payload, body) {
		t.Errorf("approval payload does not carry the exact content for review")
	}
	// The gated past is still visible in MCP results: the draft is not an item.
	if r, _ := c.CallTool("fetch", map[string]interface{}{"id": draftID.String()}); !r.IsError {
		t.Errorf("the draft is fetchable as knowledge: %s", r.Text)
	}

	// 2. Confirm: knowledge exists, owned by the token's user.
	res, err = c.CallTool("capture_confirm", map[string]interface{}{"draft_id": draftID.String()})
	if err != nil || res.IsError {
		t.Fatalf("capture_confirm: %+v %v", res, err)
	}
	var out struct {
		ID         string `json:"id"`
		Duplicate  bool   `json:"duplicate"`
		Visibility string `json:"visibility"`
		Message    string `json:"message"`
	}
	_ = json.Unmarshal([]byte(res.Text), &out)
	if out.ID == "" || out.Duplicate || out.Visibility != "private" {
		t.Fatalf("confirm result: %s", res.Text)
	}
	var owner, srcType string
	if err := f.pool.QueryRow(ctx, `SELECT COALESCE(created_by::text,''), COALESCE(source_type,'') FROM documents
		WHERE id = $1`, uuid.MustParse(out.ID)).Scan(&owner, &srcType); err != nil {
		t.Fatal(err)
	}
	if owner != f.plain.String() || srcType != "note" {
		t.Errorf("captured row: owner=%s type=%s", owner, srcType)
	}
	// Confirming closes the web mirror.
	var apprStatusString string
	if err := f.pool.QueryRow(ctx, `SELECT status FROM approvals WHERE id = $1`, *approvalID).Scan(&apprStatusString); err != nil {
		t.Fatal(err)
	}
	if apprStatusString != "cancelled" {
		t.Errorf("approval after mcp confirm: %s", apprStatusString)
	}

	// 3. Idempotent: confirming again returns the saved item.
	res, _ = c.CallTool("capture_confirm", map[string]interface{}{"draft_id": draftID.String()})
	var again struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal([]byte(res.Text), &again)
	if again.ID != out.ID || again.Message == "" {
		t.Errorf("repeat confirm: %s (first %s)", res.Text, out.ID)
	}

	// 4. The same note re-proposed and confirmed dedupes to the first item.
	res, _ = c.CallTool("capture_note", map[string]interface{}{"title": "Okapi plan", "content": body, "visibility": "private"})
	_ = json.Unmarshal([]byte(res.Text), &prop)
	res, _ = c.CallTool("capture_confirm", map[string]interface{}{"draft_id": prop.DraftID})
	var dup struct {
		Duplicate bool `json:"duplicate"`
	}
	_ = json.Unmarshal([]byte(res.Text), &dup)
	if !dup.Duplicate {
		t.Errorf("repeat proposal did not converge: %s", res.Text)
	}

	// 5. A web rejection closes the draft; the confirm refuses honestly.
	res, _ = c.CallTool("capture_note", map[string]interface{}{"title": "Vetoed", "content": "nope " + uuid.NewString()})
	_ = json.Unmarshal([]byte(res.Text), &prop)
	var appr struct {
		ID *uuid.UUID `json:"approval_id"`
	}
	if err := f.pool.QueryRow(ctx, `SELECT approval_id FROM mcp_capture_drafts WHERE id = $1`, uuid.MustParse(prop.DraftID)).Scan(&appr.ID); err != nil || appr.ID == nil {
		t.Fatalf("vetoed draft has no approval: %v", err)
	}
	// The admin decides on the web (the fixture's admin member); the tokens
	// never see any of it.
	fApSvc := approvals.NewService(approvals.NewPGRepository(f.pool), approvals.NewPGAudit(f.pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := fApSvc.Decide(ctx, f.org, *appr.ID, f.admin, "admin", false, "not for knowledge"); err != nil {
		t.Fatalf("web rejection: %v", err)
	}
	if r, _ := c.CallTool("capture_confirm", map[string]interface{}{"draft_id": prop.DraftID}); !r.IsError || !strings.Contains(r.Text, "rejected") {
		t.Errorf("confirm of a rejected draft: %+v", r)
	}

	// 6. Scope and role gates: a read-only token cannot propose; a viewer
	// can neither propose nor confirm.
	ro := &mcptest.Client{URL: e.url, Token: e.token(t, f.plain, "read")}
	if _, err := ro.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	if r, _ := ro.CallTool("capture_note", map[string]interface{}{"title": "x", "content": "y"}); !r.IsError || !strings.Contains(r.Text, "write") {
		t.Errorf("read-only token proposed: %+v", r)
	}
}

// TestMCPCaptureDrafts_ViewerAndMissingDraft: the role and membership checks
// run at both ends of the gate, and unknown/expired drafts refuse clearly.
func TestMCPCaptureDrafts_ViewerAndMissingDraft(t *testing.T) {
	e := newMCPEndpoint(t)
	f := e.f
	c := &mcptest.Client{URL: e.url, Token: e.token(t, f.plain, "write", "read")}
	if _, err := c.Initialize("2025-06-18"); err != nil {
		t.Fatal(err)
	}
	// Unknown draft id: an honest refusal, not success.
	if r, _ := c.CallTool("capture_confirm", map[string]interface{}{"draft_id": uuid.NewString()}); !r.IsError || !strings.Contains(r.Text, "draft not found") {
		t.Errorf("confirm of a foreign draft id: %+v", r)
	}
	// Demote to viewer: propose refused.
	if _, err := f.pool.Exec(context.Background(), `UPDATE organization_members SET role = 'viewer' WHERE org_id = $1 AND user_id = $2`, f.org, f.plain); err != nil {
		t.Fatal(err)
	}
	if r, _ := c.CallTool("capture_note", map[string]interface{}{"title": "x", "content": "viewer " + uuid.NewString()}); !r.IsError || !strings.Contains(r.Text, "iewer") {
		t.Errorf("viewer proposed: %+v", r)
	}
	// Membership removal: the token itself is rejected with a 401 challenge.
	if _, err := f.pool.Exec(context.Background(), `UPDATE organization_members SET deleted_at = NOW() WHERE org_id = $1 AND user_id = $2`, f.org, f.plain); err != nil {
		t.Fatal(err)
	}
	if resp, _ := c.Request("tools/list", nil); resp.Status != http.StatusUnauthorized {
		t.Errorf("removed member's token: %d %q", resp.Status, resp.Header.Get("WWW-Authenticate"))
	}
}
