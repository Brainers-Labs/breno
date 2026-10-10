package mcpgateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Server is a workspace's registered MCP server.
type Server struct {
	ID               uuid.UUID       `json:"id"`
	OrgID            uuid.UUID       `json:"-"`
	Name             string          `json:"name"`
	Slug             string          `json:"slug"`
	URL              string          `json:"url"`
	AuthMode         string          `json:"auth_mode"`
	ConnectorID      *uuid.UUID      `json:"connector_id,omitempty"`
	Status           string          `json:"status"`
	LastError        string          `json:"last_error,omitempty"`
	ServerInfo       json.RawMessage `json:"server_info"`
	ToolsRefreshedAt *time.Time      `json:"tools_refreshed_at,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	Tools            []*ToolRecord   `json:"tools"`
}

// ToolRecord is a discovered tool and its review state.
type ToolRecord struct {
	ID                 uuid.UUID       `json:"id"`
	ServerID           uuid.UUID       `json:"server_id"`
	Name               string          `json:"name"`
	Title              string          `json:"title,omitempty"`
	Description        string          `json:"description"`
	InputSchema        json.RawMessage `json:"input_schema"`
	Annotations        json.RawMessage `json:"annotations"`
	DefinitionHash     string          `json:"-"`
	Enabled            bool            `json:"enabled"`
	Risk               string          `json:"risk"`
	ReviewedAt         *time.Time      `json:"reviewed_at,omitempty"`
	ChangedSinceReview bool            `json:"changed_since_review"`
	RemovedAt          *time.Time      `json:"removed_at,omitempty"`
	DiscoveredAt       time.Time       `json:"discovered_at"`
}

// Server states.
const (
	StatusActive   = "active"
	StatusError    = "error"
	StatusDisabled = "disabled"
)

// Auth modes.
const (
	AuthNone  = "none"
	AuthNango = "nango"
)

// ErrNotFound: no such server or tool in the workspace.
var ErrNotFound = errors.New("not found")

// definitionHash covers everything a reviewer approved: what the tool says
// it does and what it accepts.
func definitionHash(t Tool) string {
	b, _ := json.Marshal([]any{t.Name, t.Title, t.Description, canonical(t.InputSchema), canonical(t.Annotations)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// canonical re-encodes JSON so key order and spacing don't change the hash.
func canonical(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	return v
}

// Pool is the subset of pgxpool used here.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository stores servers and tools (tenant-isolated by RLS).
type Repository struct{ pool Pool }

func NewRepository(pool Pool) *Repository { return &Repository{pool: pool} }

const serverCols = `id, org_id, name, slug, url, auth_mode, connector_id, status, last_error, server_info, tools_refreshed_at, created_at`

func scanServer(row interface{ Scan(...any) error }) (*Server, error) {
	var s Server
	err := row.Scan(&s.ID, &s.OrgID, &s.Name, &s.Slug, &s.URL, &s.AuthMode, &s.ConnectorID, &s.Status, &s.LastError, &s.ServerInfo, &s.ToolsRefreshedAt, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &s, err
}

const toolCols = `id, server_id, name, title, description, input_schema, annotations, definition_hash, enabled, risk, reviewed_at, changed_since_review, removed_at, discovered_at`

func scanTool(row interface{ Scan(...any) error }) (*ToolRecord, error) {
	var t ToolRecord
	err := row.Scan(&t.ID, &t.ServerID, &t.Name, &t.Title, &t.Description, &t.InputSchema, &t.Annotations, &t.DefinitionHash, &t.Enabled, &t.Risk, &t.ReviewedAt, &t.ChangedSinceReview, &t.RemovedAt, &t.DiscoveredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &t, err
}

func (r *Repository) ListServers(ctx context.Context, orgID uuid.UUID) ([]*Server, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+serverCols+` FROM mcp_servers WHERE org_id = $1 ORDER BY created_at`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Server{}
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetServer(ctx context.Context, orgID, id uuid.UUID) (*Server, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return scanServer(r.pool.QueryRow(ctx, `SELECT `+serverCols+` FROM mcp_servers WHERE org_id = $1 AND id = $2`, orgID, id))
}

func (r *Repository) GetServerBySlug(ctx context.Context, orgID uuid.UUID, slug string) (*Server, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return scanServer(r.pool.QueryRow(ctx, `SELECT `+serverCols+` FROM mcp_servers WHERE org_id = $1 AND slug = $2`, orgID, slug))
}

func (r *Repository) SlugTaken(ctx context.Context, orgID uuid.UUID, slug string) (bool, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM mcp_servers WHERE org_id = $1 AND slug = $2`, orgID, slug).Scan(&n)
	return n > 0, err
}

func (r *Repository) CreateServer(ctx context.Context, s *Server, by uuid.UUID) error {
	ctx = postgres.ScopeToOrg(ctx, s.OrgID)
	return r.pool.QueryRow(ctx, `INSERT INTO mcp_servers (org_id, name, slug, url, auth_mode, connector_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, status, server_info, created_at`,
		s.OrgID, s.Name, s.Slug, s.URL, s.AuthMode, s.ConnectorID, by).Scan(&s.ID, &s.Status, &s.ServerInfo, &s.CreatedAt)
}

// SetServerState records the outcome of talking to the server.
func (r *Repository) SetServerState(ctx context.Context, orgID, id uuid.UUID, status, lastError string, info json.RawMessage, refreshed bool) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	if len(info) == 0 {
		info = json.RawMessage(`{}`)
	}
	_, err := r.pool.Exec(ctx, `UPDATE mcp_servers SET status = $3, last_error = $4,
		server_info = CASE WHEN $5::jsonb = '{}'::jsonb THEN server_info ELSE $5::jsonb END,
		tools_refreshed_at = CASE WHEN $6 THEN NOW() ELSE tools_refreshed_at END, updated_at = NOW()
		WHERE org_id = $1 AND id = $2`, orgID, id, status, lastError, info, refreshed)
	return err
}

func (r *Repository) DeleteServer(ctx context.Context, orgID, id uuid.UUID) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	tag, err := r.pool.Exec(ctx, `DELETE FROM mcp_servers WHERE org_id = $1 AND id = $2`, orgID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ListTools returns a server's tools, removed ones included (so the UI can
// show that they went away).
func (r *Repository) ListTools(ctx context.Context, orgID, serverID uuid.UUID) ([]*ToolRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT `+toolCols+` FROM mcp_tools WHERE org_id = $1 AND server_id = $2
		ORDER BY removed_at NULLS FIRST, name`, orgID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ToolRecord{}
	for rows.Next() {
		t, err := scanTool(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) GetTool(ctx context.Context, orgID, id uuid.UUID) (*ToolRecord, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	return scanTool(r.pool.QueryRow(ctx, `SELECT `+toolCols+` FROM mcp_tools WHERE org_id = $1 AND id = $2`, orgID, id))
}

// SyncResult counts what a refresh changed.
type SyncResult struct {
	Added   []string `json:"added"`
	Changed []string `json:"changed"` // disabled until reviewed again
	Removed []string `json:"removed"`
}

// SyncTools makes the stored tools match what the server now offers. A tool
// whose definition changed is disabled until someone reviews it again; one
// that disappeared is marked removed (and disabled).
func (r *Repository) SyncTools(ctx context.Context, orgID, serverID uuid.UUID, tools []Tool) (*SyncResult, error) {
	existing, err := r.ListTools(ctx, orgID, serverID)
	if err != nil {
		return nil, err
	}
	ctx = postgres.ScopeToOrg(ctx, orgID)
	byName := map[string]*ToolRecord{}
	for _, t := range existing {
		byName[t.Name] = t
	}
	res := &SyncResult{Added: []string{}, Changed: []string{}, Removed: []string{}}
	seen := map[string]bool{}
	for _, t := range tools {
		if t.Name == "" || seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		hash := definitionHash(t)
		schema, ann := orEmpty(t.InputSchema), orEmpty(t.Annotations)
		cur, ok := byName[t.Name]
		switch {
		case !ok:
			_, err = r.pool.Exec(ctx, `INSERT INTO mcp_tools (org_id, server_id, name, title, description, input_schema, annotations, definition_hash)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, orgID, serverID, t.Name, t.Title, t.Description, schema, ann, hash)
			res.Added = append(res.Added, t.Name)
		case cur.DefinitionHash != hash:
			_, err = r.pool.Exec(ctx, `UPDATE mcp_tools SET title = $3, description = $4, input_schema = $5, annotations = $6,
				definition_hash = $7, enabled = FALSE, changed_since_review = (reviewed_hash IS NOT NULL), removed_at = NULL, updated_at = NOW()
				WHERE org_id = $1 AND id = $2`, orgID, cur.ID, t.Title, t.Description, schema, ann, hash)
			res.Changed = append(res.Changed, t.Name)
		case cur.RemovedAt != nil:
			_, err = r.pool.Exec(ctx, `UPDATE mcp_tools SET removed_at = NULL, updated_at = NOW() WHERE org_id = $1 AND id = $2`, orgID, cur.ID)
			res.Added = append(res.Added, t.Name)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, cur := range existing {
		if !seen[cur.Name] && cur.RemovedAt == nil {
			if _, err := r.pool.Exec(ctx, `UPDATE mcp_tools SET removed_at = NOW(), enabled = FALSE, updated_at = NOW()
				WHERE org_id = $1 AND id = $2`, orgID, cur.ID); err != nil {
				return nil, err
			}
			res.Removed = append(res.Removed, cur.Name)
		}
	}
	return res, nil
}

func orEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

// SetTool records a review: enabling pins the reviewed definition.
func (r *Repository) SetTool(ctx context.Context, orgID, id uuid.UUID, enabled bool, risk string, by uuid.UUID) error {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	var tag pgconn.CommandTag
	var err error
	if enabled {
		tag, err = r.pool.Exec(ctx, `UPDATE mcp_tools SET enabled = TRUE, risk = $3, reviewed_hash = definition_hash,
			reviewed_by = $4, reviewed_at = NOW(), changed_since_review = FALSE, updated_at = NOW()
			WHERE org_id = $1 AND id = $2 AND removed_at IS NULL`, orgID, id, risk, by)
	} else {
		tag, err = r.pool.Exec(ctx, `UPDATE mcp_tools SET enabled = FALSE, risk = $3, updated_at = NOW()
			WHERE org_id = $1 AND id = $2`, orgID, id, risk)
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// EnabledTool returns an enabled tool on an active server, by slug and name.
func (r *Repository) EnabledTool(ctx context.Context, orgID uuid.UUID, slug, name string) (*Server, *ToolRecord, error) {
	s, err := r.GetServerBySlug(ctx, orgID, slug)
	if err != nil {
		return nil, nil, err
	}
	if s.Status == StatusDisabled {
		return nil, nil, ErrNotFound
	}
	ctx = postgres.ScopeToOrg(ctx, orgID)
	t, err := scanTool(r.pool.QueryRow(ctx, `SELECT `+toolCols+` FROM mcp_tools
		WHERE org_id = $1 AND server_id = $2 AND name = $3 AND enabled AND removed_at IS NULL`, orgID, s.ID, name))
	if err != nil {
		return nil, nil, err
	}
	return s, t, nil
}

// EnabledTools lists every enabled tool in the workspace with its server slug.
func (r *Repository) EnabledTools(ctx context.Context, orgID uuid.UUID) ([]EnabledTool, error) {
	ctx = postgres.ScopeToOrg(ctx, orgID)
	rows, err := r.pool.Query(ctx, `SELECT s.slug, s.name, t.name, t.description, t.input_schema, t.risk
		FROM mcp_tools t JOIN mcp_servers s ON s.id = t.server_id
		WHERE t.org_id = $1 AND t.enabled AND t.removed_at IS NULL AND s.status <> 'disabled'
		ORDER BY s.slug, t.name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EnabledTool{}
	for rows.Next() {
		var e EnabledTool
		if err := rows.Scan(&e.Server, &e.ServerName, &e.Tool, &e.Description, &e.InputSchema, &e.Risk); err != nil {
			return nil, err
		}
		e.Key = ToolKey(e.Server, e.Tool)
		out = append(out, e)
	}
	return out, rows.Err()
}

// EnabledTool is a callable tool as policy and agents see it.
type EnabledTool struct {
	Key         string          `json:"key"` // "mcp:<server>/<tool>"
	Server      string          `json:"server"`
	ServerName  string          `json:"server_name"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
	Risk        string          `json:"risk"`
}
