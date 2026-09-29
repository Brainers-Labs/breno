package mcpgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// ConnectorKey is the action connector key for every MCP tool; the action
// name is "<server slug>/<tool name>".
const ConnectorKey = "mcp"

// ToolKey is a tool's policy key, e.g. "mcp:linear/create_issue".
func ToolKey(slug, tool string) string { return actionpolicy.ToolKey(ConnectorKey, slug+"/"+tool) }

// SplitAction parses "<slug>/<tool>".
func SplitAction(action string) (slug, tool string, ok bool) {
	slug, tool, ok = strings.Cut(action, "/")
	return slug, tool, ok && slug != "" && tool != ""
}

// Errors.
var (
	ErrForbidden     = errors.New("only workspace owners and admins can manage MCP servers")
	ErrInvalid       = errors.New("invalid request")
	ErrToolDisabled  = errors.New("that MCP tool isn't enabled for this workspace")
	ErrToolFailed    = errors.New("the MCP tool reported an error")
	ErrNoCredentials = errors.New("the MCP server's connection is missing — reconnect it under Integrations")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Store is the repository as the service uses it.
type Store interface {
	ListServers(ctx context.Context, orgID uuid.UUID) ([]*Server, error)
	GetServer(ctx context.Context, orgID, id uuid.UUID) (*Server, error)
	SlugTaken(ctx context.Context, orgID uuid.UUID, slug string) (bool, error)
	CreateServer(ctx context.Context, s *Server, by uuid.UUID) error
	SetServerState(ctx context.Context, orgID, id uuid.UUID, status, lastError string, info json.RawMessage, refreshed bool) error
	DeleteServer(ctx context.Context, orgID, id uuid.UUID) error
	ListTools(ctx context.Context, orgID, serverID uuid.UUID) ([]*ToolRecord, error)
	GetTool(ctx context.Context, orgID, id uuid.UUID) (*ToolRecord, error)
	SyncTools(ctx context.Context, orgID, serverID uuid.UUID, tools []Tool) (*SyncResult, error)
	SetTool(ctx context.Context, orgID, id uuid.UUID, enabled bool, risk string, by uuid.UUID) error
	EnabledTool(ctx context.Context, orgID uuid.UUID, slug, name string) (*Server, *ToolRecord, error)
	EnabledTools(ctx context.Context, orgID uuid.UUID) ([]EnabledTool, error)
}

// MCP is the client as the service uses it.
type MCP interface {
	CheckURL(raw string) (*url.URL, error)
	Discover(ctx context.Context, endpoint, token string) (*ServerInfo, []Tool, error)
	Call(ctx context.Context, endpoint, token, tool string, args json.RawMessage) (*CallResult, error)
}

// Tokens resolves a workspace connection (a Nango-backed connectors row) to
// a bearer token for one request.
type Tokens interface {
	Token(ctx context.Context, orgID, connectorID uuid.UUID) (string, error)
}

// Auditor records gateway events.
type Auditor interface {
	Write(ctx context.Context, orgID, userID uuid.UUID, act, resourceID string, details map[string]any) error
}

// Actor is who is asking.
type Actor struct {
	OrgID, UserID uuid.UUID
	Role          string
}

func (a Actor) canManage() bool {
	return a.Role == actionpolicy.RoleOwner || a.Role == actionpolicy.RoleAdmin
}

// Service manages a workspace's MCP servers and runs their enabled tools.
type Service struct {
	store  Store
	mcp    MCP
	tokens Tokens
	audit  Auditor
}

func NewService(store Store, mcp MCP, tokens Tokens, audit Auditor) *Service {
	return &Service{store: store, mcp: mcp, tokens: tokens, audit: audit}
}

// List returns the workspace's servers with their tools.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]*Server, error) {
	servers, err := s.store.ListServers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, srv := range servers {
		if srv.Tools, err = s.store.ListTools(ctx, orgID, srv.ID); err != nil {
			return nil, err
		}
	}
	return servers, nil
}

// AddInput registers a server.
type AddInput struct {
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	AuthMode    string     `json:"auth_mode"`
	ConnectorID *uuid.UUID `json:"connector_id,omitempty"`
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	s := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 32 {
		s = strings.Trim(s[:32], "-")
	}
	if s == "" {
		s = "server"
	}
	return s
}

// AddServer registers a server and discovers its tools. A server that can't
// be reached is still saved (in error state) so it can be fixed and
// refreshed; none of its tools are enabled either way.
func (s *Service) AddServer(ctx context.Context, a Actor, in AddInput) (*Server, error) {
	if !a.canManage() {
		return nil, ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil, invalid("name must be 1–80 characters")
	}
	u, err := s.mcp.CheckURL(in.URL)
	if err != nil {
		return nil, invalid("%v", err)
	}
	srv := &Server{OrgID: a.OrgID, Name: name, URL: u.String(), AuthMode: in.AuthMode}
	switch in.AuthMode {
	case "", AuthNone:
		srv.AuthMode = AuthNone
	case AuthNango:
		if in.ConnectorID == nil {
			return nil, invalid("choose the connection that signs in to this server")
		}
		// The connection must be this workspace's: resolving it proves that.
		if _, err := s.tokens.Token(ctx, a.OrgID, *in.ConnectorID); err != nil {
			return nil, invalid("%v", err)
		}
		srv.ConnectorID = in.ConnectorID
	default:
		return nil, invalid("auth_mode must be none or nango")
	}
	base := slugify(name)
	srv.Slug = base
	for i := 2; ; i++ {
		taken, err := s.store.SlugTaken(ctx, a.OrgID, srv.Slug)
		if err != nil {
			return nil, err
		}
		if !taken {
			break
		}
		srv.Slug = fmt.Sprintf("%s-%d", base, i)
	}
	if err := s.store.CreateServer(ctx, srv, a.UserID); err != nil {
		return nil, err
	}
	s.write(ctx, a, "mcp.server_added", srv.ID.String(), map[string]any{"name": srv.Name, "url": srv.URL, "auth_mode": srv.AuthMode})
	if _, err := s.refresh(ctx, a, srv); err != nil {
		srv.Status, srv.LastError = StatusError, err.Error()
	}
	return s.withTools(ctx, a.OrgID, srv.ID)
}

// Refresh re-discovers a server's tools.
func (s *Service) Refresh(ctx context.Context, a Actor, id uuid.UUID) (*Server, *SyncResult, error) {
	if !a.canManage() {
		return nil, nil, ErrForbidden
	}
	srv, err := s.store.GetServer(ctx, a.OrgID, id)
	if err != nil {
		return nil, nil, err
	}
	res, refreshErr := s.refresh(ctx, a, srv)
	out, err := s.withTools(ctx, a.OrgID, id)
	if err != nil {
		return nil, nil, err
	}
	if refreshErr != nil {
		return out, nil, refreshErr
	}
	return out, res, nil
}

func (s *Service) refresh(ctx context.Context, a Actor, srv *Server) (*SyncResult, error) {
	token, err := s.token(ctx, srv)
	if err == nil {
		var info *ServerInfo
		var tools []Tool
		info, tools, err = s.mcp.Discover(ctx, srv.URL, token)
		if err == nil {
			res, err := s.store.SyncTools(ctx, a.OrgID, srv.ID, tools)
			if err != nil {
				return nil, err
			}
			raw, _ := json.Marshal(info)
			status := StatusActive
			if srv.Status == StatusDisabled {
				status = StatusDisabled
			}
			if err := s.store.SetServerState(ctx, a.OrgID, srv.ID, status, "", raw, true); err != nil {
				return nil, err
			}
			s.write(ctx, a, "mcp.tools_refreshed", srv.ID.String(), map[string]any{"added": res.Added, "changed": res.Changed, "removed": res.Removed})
			return res, nil
		}
	}
	_ = s.store.SetServerState(ctx, a.OrgID, srv.ID, StatusError, err.Error(), nil, false)
	return nil, err
}

// RefreshAll re-discovers the tools of a workspace's servers (the periodic
// check). A server that changed a reviewed tool gets it switched off here,
// even if nobody presses Refresh; the change is audited as a system event.
func (s *Service) RefreshAll(ctx context.Context, orgID uuid.UUID) {
	servers, err := s.store.ListServers(ctx, orgID)
	if err != nil {
		return
	}
	for _, srv := range servers {
		if srv.Status != StatusDisabled {
			_, _ = s.refresh(ctx, Actor{OrgID: orgID}, srv)
		}
	}
}

func (s *Service) withTools(ctx context.Context, orgID, id uuid.UUID) (*Server, error) {
	srv, err := s.store.GetServer(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	srv.Tools, err = s.store.ListTools(ctx, orgID, id)
	return srv, err
}

// SetTool enables (with a risk) or disables a tool. Enabling records the
// review of the tool's current definition.
func (s *Service) SetTool(ctx context.Context, a Actor, toolID uuid.UUID, enabled bool, risk string) (*ToolRecord, error) {
	if !a.canManage() {
		return nil, ErrForbidden
	}
	t, err := s.store.GetTool(ctx, a.OrgID, toolID)
	if err != nil {
		return nil, err
	}
	if risk == "" {
		risk = t.Risk
	}
	if !actionpolicy.Risk(risk).Valid() {
		return nil, invalid("risk must be low, medium, high or critical")
	}
	if enabled && t.RemovedAt != nil {
		return nil, invalid("the server no longer offers this tool")
	}
	if err := s.store.SetTool(ctx, a.OrgID, toolID, enabled, risk, a.UserID); err != nil {
		return nil, err
	}
	act := "mcp.tool_disabled"
	if enabled {
		act = "mcp.tool_enabled"
	}
	s.write(ctx, a, act, toolID.String(), map[string]any{"tool": t.Name, "server_id": t.ServerID, "risk": risk})
	return s.store.GetTool(ctx, a.OrgID, toolID)
}

// RemoveServer deletes a server and its tools.
func (s *Service) RemoveServer(ctx context.Context, a Actor, id uuid.UUID) error {
	if !a.canManage() {
		return ErrForbidden
	}
	srv, err := s.store.GetServer(ctx, a.OrgID, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteServer(ctx, a.OrgID, id); err != nil {
		return err
	}
	s.write(ctx, a, "mcp.server_removed", id.String(), map[string]any{"name": srv.Name, "url": srv.URL})
	return nil
}

// ToolRisk is the registered risk of an enabled tool ("<slug>/<tool>"), for
// the action path. Disabled, changed, removed and unknown tools aren't
// registered, so policy never lets them run.
func (s *Service) ToolRisk(ctx context.Context, orgID uuid.UUID, action string) (actionpolicy.Risk, bool, error) {
	slug, name, ok := SplitAction(action)
	if !ok {
		return "", false, nil
	}
	_, t, err := s.store.EnabledTool(ctx, orgID, slug, name)
	if errors.Is(err, ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return actionpolicy.Risk(t.Risk), true, nil
}

// EnabledTools lists the workspace's enabled tools (for agent grants).
func (s *Service) EnabledTools(ctx context.Context, orgID uuid.UUID) ([]EnabledTool, error) {
	return s.store.EnabledTools(ctx, orgID)
}

// CallTool runs an enabled tool. Callers must have gone through policy: this
// is the executor behind an approved action.
func (s *Service) CallTool(ctx context.Context, orgID uuid.UUID, action string, args json.RawMessage) (json.RawMessage, error) {
	slug, name, ok := SplitAction(action)
	if !ok {
		return nil, ErrToolDisabled
	}
	srv, _, err := s.store.EnabledTool(ctx, orgID, slug, name)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrToolDisabled
	}
	if err != nil {
		return nil, err
	}
	token, err := s.token(ctx, srv)
	if err != nil {
		return nil, err
	}
	res, err := s.mcp.Call(ctx, srv.URL, token, name, args)
	if err != nil {
		return nil, err
	}
	text := res.Text()
	if res.IsError {
		if len(text) > 500 {
			text = text[:500]
		}
		return nil, fmt.Errorf("%w: %s", ErrToolFailed, text)
	}
	out := map[string]any{"ok": true, "text": text}
	if len(res.StructuredContent) > 0 {
		out["structured"] = res.StructuredContent
	}
	return json.Marshal(out)
}

func (s *Service) token(ctx context.Context, srv *Server) (string, error) {
	if srv.AuthMode != AuthNango {
		return "", nil
	}
	if srv.ConnectorID == nil || s.tokens == nil {
		return "", ErrNoCredentials
	}
	return s.tokens.Token(ctx, srv.OrgID, *srv.ConnectorID)
}

func (s *Service) write(ctx context.Context, a Actor, act, resource string, details map[string]any) {
	if s.audit != nil {
		_ = s.audit.Write(ctx, a.OrgID, a.UserID, act, resource, details)
	}
}
