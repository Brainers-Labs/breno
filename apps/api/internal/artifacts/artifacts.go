// Package artifacts stores the web pages, reports and dashboards agents
// publish (and people save). An artifact is private to its workspace until
// someone shares it; sharing mints an unguessable link that anyone can open
// read-only, and unsharing revokes it at once. Agents publish through the
// governed action "breno:artifact_publish" (low risk), so every publish is
// an audited action under the agent's policy.
package artifacts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/actions"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Kinds.
const (
	KindPage      = "page"
	KindReport    = "report"
	KindDashboard = "dashboard"
)

// MaxHTML caps an artifact's document (2 MiB, matching the table check).
const MaxHTML = 2 << 20

// Artifact is one published page.
type Artifact struct {
	ID                uuid.UUID  `json:"id"`
	Title             string     `json:"title"`
	Kind              string     `json:"kind"`
	Description       string     `json:"description"`
	ContentHTML       string     `json:"content_html,omitempty"`
	CreatedBy         *uuid.UUID `json:"created_by,omitempty"`
	CreatorName       string     `json:"creator_name"`
	AgentDefinitionID *uuid.UUID `json:"agent_definition_id,omitempty"`
	AgentName         string     `json:"agent_name"`
	ShareToken        string     `json:"share_token,omitempty"`
	SharedAt          *time.Time `json:"shared_at,omitempty"`
	ViewCount         int        `json:"view_count"`
	SizeBytes         int        `json:"size_bytes"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	CanChange         bool       `json:"can_change"`
}

// Input creates or updates an artifact.
type Input struct {
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	HTML        string `json:"html"`
}

func (in *Input) normalize(partial bool) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Kind = strings.TrimSpace(strings.ToLower(in.Kind))
	if !partial || in.Title != "" {
		if in.Title == "" || utf8.RuneCountInString(in.Title) > 160 {
			return httpx.Invalid("title must be 1–160 characters")
		}
	}
	if in.Kind == "" {
		in.Kind = KindPage
	}
	if in.Kind != KindPage && in.Kind != KindReport && in.Kind != KindDashboard {
		return httpx.Invalid("kind must be page, report or dashboard")
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return httpx.Invalid("description must be at most 500 characters")
	}
	if !partial || in.HTML != "" {
		if strings.TrimSpace(in.HTML) == "" {
			return httpx.Invalid("html is required")
		}
		if len(in.HTML) > MaxHTML {
			return httpx.Invalid("the page is larger than 2 MiB")
		}
	}
	return nil
}

// Service manages artifacts.
type Service struct {
	pool  httpx.Pool
	audit *httpx.Audit
	now   func() time.Time
}

func NewService(pool httpx.Pool) *Service {
	return &Service{pool: pool, audit: httpx.NewAudit(pool), now: time.Now}
}

const cols = `a.id, a.title, a.kind, a.description, a.created_by, COALESCE(u.name, ''), a.agent_definition_id,
	COALESCE(d.name, ''), COALESCE(a.share_token, ''), a.shared_at, a.view_count, octet_length(a.content_html), a.created_at, a.updated_at`

const from = ` FROM artifacts a
	LEFT JOIN users u ON u.id = a.created_by
	LEFT JOIN agent_definitions d ON d.id = a.agent_definition_id`

func scan(row pgx.Row, withHTML bool) (*Artifact, error) {
	var x Artifact
	dest := []any{&x.ID, &x.Title, &x.Kind, &x.Description, &x.CreatedBy, &x.CreatorName, &x.AgentDefinitionID,
		&x.AgentName, &x.ShareToken, &x.SharedAt, &x.ViewCount, &x.SizeBytes, &x.CreatedAt, &x.UpdatedAt}
	if withHTML {
		dest = append(dest, &x.ContentHTML)
	}
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("artifact")
		}
		return nil, err
	}
	return &x, nil
}

func (s *Service) canChange(a httpx.Actor, x *Artifact) bool {
	return a.IsManager() || (x.CreatedBy != nil && *x.CreatedBy == a.UserID)
}

// List returns the workspace's artifacts, newest first.
func (s *Service) List(ctx context.Context, a httpx.Actor, kind, q string) ([]*Artifact, error) {
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	rows, err := s.pool.Query(ctx, `SELECT `+cols+from+`
		WHERE a.org_id = $1 AND ($2 = '' OR a.kind = $2) AND ($3 = '' OR a.title ILIKE '%' || $3 || '%' OR a.description ILIKE '%' || $3 || '%')
		ORDER BY a.created_at DESC LIMIT 200`, a.OrgID, kind, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Artifact{}
	for rows.Next() {
		x, err := scan(rows, false)
		if err != nil {
			return nil, err
		}
		x.CanChange = s.canChange(a, x)
		out = append(out, x)
	}
	return out, rows.Err()
}

// Get returns one artifact with its document.
func (s *Service) Get(ctx context.Context, a httpx.Actor, id uuid.UUID) (*Artifact, error) {
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	x, err := scan(s.pool.QueryRow(ctx, `SELECT `+cols+`, a.content_html`+from+` WHERE a.org_id = $1 AND a.id = $2`, a.OrgID, id), true)
	if err != nil {
		return nil, err
	}
	x.CanChange = s.canChange(a, x)
	return x, nil
}

// Create stores a new artifact. agentID/taskID attribute agent publishes.
func (s *Service) Create(ctx context.Context, a httpx.Actor, in Input, agentID, taskID *uuid.UUID) (*Artifact, error) {
	if a.Role == "viewer" {
		return nil, httpx.Forbidden("viewers can't publish artifacts")
	}
	if err := in.normalize(false); err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	var id uuid.UUID
	var by any
	if a.UserID != uuid.Nil {
		by = a.UserID
	}
	err := s.pool.QueryRow(ctx, `INSERT INTO artifacts (org_id, title, kind, description, content_html, created_by, agent_definition_id, task_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		a.OrgID, in.Title, in.Kind, in.Description, in.HTML, by, agentID, taskID).Scan(&id)
	if err != nil {
		return nil, err
	}
	details := map[string]any{"title": in.Title, "kind": in.Kind}
	if agentID != nil {
		details["agent_definition_id"] = agentID.String()
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "artifact.published", "artifact", id.String(), details)
	return s.Get(ctx, a, id)
}

// Update edits title, description, kind or the document.
func (s *Service) Update(ctx context.Context, a httpx.Actor, id uuid.UUID, in Input) (*Artifact, error) {
	cur, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if !cur.CanChange {
		return nil, httpx.Forbidden("only its creator or a workspace manager can change this artifact")
	}
	if in.Kind == "" {
		in.Kind = cur.Kind
	}
	if err := in.normalize(true); err != nil {
		return nil, err
	}
	if in.Title == "" {
		in.Title = cur.Title
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	_, err = s.pool.Exec(ctx, `UPDATE artifacts SET title = $3, kind = $4, description = $5,
		content_html = CASE WHEN $6 = '' THEN content_html ELSE $6 END, updated_at = NOW()
		WHERE org_id = $1 AND id = $2`, a.OrgID, id, in.Title, in.Kind, in.Description, in.HTML)
	if err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "artifact.updated", "artifact", id.String(), map[string]any{"title": in.Title})
	return s.Get(ctx, a, id)
}

// Delete removes an artifact (and with it any share link).
func (s *Service) Delete(ctx context.Context, a httpx.Actor, id uuid.UUID) error {
	cur, err := s.Get(ctx, a, id)
	if err != nil {
		return err
	}
	if !cur.CanChange {
		return httpx.Forbidden("only its creator or a workspace manager can delete this artifact")
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	if _, err := s.pool.Exec(ctx, `DELETE FROM artifact_share_links WHERE artifact_id = $1`, id); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM artifacts WHERE org_id = $1 AND id = $2`, a.OrgID, id); err != nil {
		return err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "artifact.deleted", "artifact", id.String(), map[string]any{"title": cur.Title})
	return nil
}

func newToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Share makes the artifact readable by anyone with its link.
func (s *Service) Share(ctx context.Context, a httpx.Actor, id uuid.UUID) (*Artifact, error) {
	cur, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if !cur.CanChange {
		return nil, httpx.Forbidden("only its creator or a workspace manager can share this artifact")
	}
	if cur.ShareToken != "" {
		return cur, nil
	}
	token, err := newToken()
	if err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	if _, err := s.pool.Exec(ctx, `UPDATE artifacts SET share_token = $3, shared_at = NOW(), shared_by = $4 WHERE org_id = $1 AND id = $2`,
		a.OrgID, id, token, a.UserID); err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO artifact_share_links (token, org_id, artifact_id) VALUES ($1, $2, $3)`, token, a.OrgID, id); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "artifact.shared", "artifact", id.String(), map[string]any{"title": cur.Title})
	return s.Get(ctx, a, id)
}

// Unshare revokes the link immediately.
func (s *Service) Unshare(ctx context.Context, a httpx.Actor, id uuid.UUID) (*Artifact, error) {
	cur, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if !cur.CanChange {
		return nil, httpx.Forbidden("only its creator or a workspace manager can stop sharing this artifact")
	}
	ctx = postgres.ScopeToOrg(ctx, a.OrgID)
	if _, err := s.pool.Exec(ctx, `DELETE FROM artifact_share_links WHERE artifact_id = $1`, id); err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE artifacts SET share_token = NULL, shared_at = NULL, shared_by = NULL WHERE org_id = $1 AND id = $2`, a.OrgID, id); err != nil {
		return nil, err
	}
	s.audit.Write(ctx, a.OrgID, a.UserID, "artifact.unshared", "artifact", id.String(), nil)
	return s.Get(ctx, a, id)
}

// Public is what a share link shows.
type Public struct {
	Title       string    `json:"title"`
	Kind        string    `json:"kind"`
	Description string    `json:"description"`
	ContentHTML string    `json:"content_html"`
	Workspace   string    `json:"workspace"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GetShared resolves a share link. The token is the whole access control.
func (s *Service) GetShared(ctx context.Context, token string) (*Public, error) {
	if len(token) != 48 {
		return nil, httpx.NotFound("shared artifact")
	}
	var orgID, id uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT org_id, artifact_id FROM artifact_share_links WHERE token = $1`, token).Scan(&orgID, &id); err != nil {
		return nil, httpx.NotFound("shared artifact")
	}
	ctx = postgres.WithOrgID(ctx, orgID)
	var p Public
	err := s.pool.QueryRow(ctx, `SELECT a.title, a.kind, a.description, a.content_html, o.name, a.updated_at
		FROM artifacts a JOIN organizations o ON o.id = a.org_id
		WHERE a.org_id = $1 AND a.id = $2 AND a.share_token = $3 AND o.deletion_scheduled_for IS NULL`, orgID, id, token).
		Scan(&p.Title, &p.Kind, &p.Description, &p.ContentHTML, &p.Workspace, &p.UpdatedAt)
	if err != nil {
		return nil, httpx.NotFound("shared artifact")
	}
	_, _ = s.pool.Exec(ctx, `UPDATE artifacts SET view_count = view_count + 1 WHERE org_id = $1 AND id = $2`, orgID, id)
	return &p, nil
}

/* ------------------------------------------------------------ agent publish */

// ConnectorKey / Action name the governed tool agents propose.
const (
	ConnectorKey  = "breno"
	ActionPublish = "artifact_publish"
)

// Executor runs "breno:artifact_publish" for agents (actions.ActionExecutor).
type Executor struct {
	svc   *Service
	roles interface {
		MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error)
	}
}

func NewExecutor(svc *Service, roles interface {
	MemberRole(ctx context.Context, userID, workspaceID uuid.UUID) (string, error)
}) *Executor {
	return &Executor{svc: svc, roles: roles}
}

func (e *Executor) SupportsAction(action string) bool { return action == ActionPublish }

func (e *Executor) ExecuteAction(ctx context.Context, workspaceID, actorID uuid.UUID, action string, payload json.RawMessage) (json.RawMessage, error) {
	var in Input
	if err := json.Unmarshal(payload, &in); err != nil {
		return nil, httpx.Invalid("artifact payload must be {title, kind, description, html}")
	}
	role := "member"
	if e.roles != nil {
		if r, err := e.roles.MemberRole(ctx, actorID, workspaceID); err == nil && r != "" {
			role = r
		}
	}
	var agentID *uuid.UUID
	if act := actions.FromContext(ctx); act != nil {
		agentID = act.AgentDefinitionID
	}
	x, err := e.svc.Create(ctx, httpx.Actor{OrgID: workspaceID, UserID: actorID, Role: role}, in, agentID, nil)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"artifact_id": x.ID, "title": x.Title, "path": "/artifacts/" + x.ID.String()})
}
