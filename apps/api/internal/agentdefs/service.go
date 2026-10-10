package agentdefs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"company-brain/api/internal/actions"
	"company-brain/api/internal/agent/application/agents"
	agentdomain "company-brain/api/internal/agent/domain"
	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/mcpgateway"
	"company-brain/api/internal/skills"

	"github.com/google/uuid"
)

// TaskLauncher starts a governed task (the agent orchestrator).
type TaskLauncher interface {
	SubmitGovernedTask(ctx context.Context, orgID, userID, definitionID uuid.UUID, version int, runtime, goal string, inputs json.RawMessage) (*agentdomain.Task, error)
}

// ActionProposer is the governed action path (actions.Service).
type ActionProposer interface {
	ProposeAgentAction(ctx context.Context, p actions.AgentProposal) (*actions.Action, error)
}

// MCPCatalog lists the workspace's enabled MCP tools (mcpgateway.Service).
type MCPCatalog interface {
	EnabledTools(ctx context.Context, orgID uuid.UUID) ([]mcpgateway.EnabledTool, error)
}

// SkillSource resolves skills to their approved versions (skills.Service).
type SkillSource interface {
	Approved(ctx context.Context, orgID uuid.UUID, ids []uuid.UUID, strict bool) ([]skills.ApprovedSkill, error)
}

// Auditor records definition changes and launches.
type Auditor interface {
	Write(ctx context.Context, orgID, userID uuid.UUID, act string, definitionID uuid.UUID, outcome string, details map[string]any) error
}

// Service manages governed agents.
type Service struct {
	repo     Repository
	launcher TaskLauncher
	proposer ActionProposer
	mcp      MCPCatalog
	skills   SkillSource
	audit    Auditor
	now      func() time.Time
	log      *slog.Logger
}

func NewService(repo Repository, audit Auditor, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, audit: audit, now: time.Now, log: log}
}

func (s *Service) SetLauncher(l TaskLauncher)   { s.launcher = l }
func (s *Service) SetProposer(p ActionProposer) { s.proposer = p }
func (s *Service) SetMCP(m MCPCatalog)          { s.mcp = m }
func (s *Service) SetSkills(src SkillSource)    { s.skills = src }

// checkSkills: an agent can only follow skills that are approved, and only
// if it is granted every tool the skill's procedure uses. Drafts never reach
// an agent.
func (s *Service) checkSkills(ctx context.Context, orgID uuid.UUID, v *Version) error {
	if len(v.SkillIDs) == 0 {
		return nil
	}
	if s.skills == nil {
		return invalid("skills aren't available on this server")
	}
	approved, err := s.skills.Approved(ctx, orgID, v.SkillIDs, true)
	if err != nil {
		return invalid("%v", strings.TrimPrefix(err.Error(), "invalid skill: "))
	}
	for _, sk := range approved {
		var missing []string
		for _, t := range sk.Content.RequiredTools {
			if !slices.Contains(v.ToolGrants, t) {
				missing = append(missing, t)
			}
		}
		if len(missing) > 0 {
			return invalid("%q uses %s; grant the agent those tools first", sk.Name, strings.Join(missing, ", "))
		}
	}
	return nil
}

// enabledMCP returns the workspace's enabled MCP tools by key.
func (s *Service) enabledMCP(ctx context.Context, orgID uuid.UUID) (map[string]mcpgateway.EnabledTool, error) {
	out := map[string]mcpgateway.EnabledTool{}
	if s.mcp == nil {
		return out, nil
	}
	tools, err := s.mcp.EnabledTools(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		out[t.Key] = t
	}
	return out, nil
}

// checkMCPGrants: an agent can only be granted MCP tools the workspace has
// reviewed and enabled. (Policy checks again at every proposal, so a tool
// disabled later stops working for the agent too.)
func (s *Service) checkMCPGrants(ctx context.Context, orgID uuid.UUID, grants []string) error {
	var mcpGrants []string
	for _, g := range grants {
		if actionpolicy.IsMCPToolKey(g) {
			mcpGrants = append(mcpGrants, g)
		}
	}
	if len(mcpGrants) == 0 {
		return nil
	}
	enabled, err := s.enabledMCP(ctx, orgID)
	if err != nil {
		return err
	}
	for _, g := range mcpGrants {
		if _, ok := enabled[g]; !ok {
			return invalid("%s isn't an enabled MCP tool in this workspace", g)
		}
	}
	return nil
}

// MCPTools lists the workspace's enabled MCP tools for the agent catalog.
func (s *Service) MCPTools(ctx context.Context, orgID uuid.UUID) ([]mcpgateway.EnabledTool, error) {
	if s.mcp == nil {
		return []mcpgateway.EnabledTool{}, nil
	}
	return s.mcp.EnabledTools(ctx, orgID)
}

// canManage: giving an agent authority is an administrative act.
func canManage(role string) bool {
	return actionpolicy.IsManager(role)
}

// Create defines a new agent with its first version.
func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, role string, spec Spec) (*Definition, error) {
	if !canManage(role) {
		return nil, ErrForbidden
	}
	name, err := validateName(spec.Name)
	if err != nil {
		return nil, err
	}
	v, err := buildVersion(spec)
	if err != nil {
		return nil, err
	}
	if err := s.checkMCPGrants(ctx, orgID, v.ToolGrants); err != nil {
		return nil, err
	}
	if err := s.checkSkills(ctx, orgID, v); err != nil {
		return nil, err
	}
	now := s.now()
	owner := userID
	d := &Definition{
		ID: uuid.New(), OrgID: orgID, Name: name, Description: strings.TrimSpace(spec.Description),
		Runtime: spec.Runtime, OwnerID: &owner, Status: StatusActive, CurrentVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if d.Avatar, d.Visibility, err = presentation(spec, "", VisibilityWorkspace); err != nil {
		return nil, err
	}
	v.ID, v.DefinitionID, v.OrgID, v.Version, v.CreatedBy, v.CreatedAt = uuid.New(), d.ID, orgID, 1, &owner, now
	if err := s.repo.Create(ctx, d, v); err != nil {
		return nil, err
	}
	d.Version = v
	s.write(ctx, orgID, userID, "agent.created", d.ID, "success", map[string]any{"version": 1, "runtime": d.Runtime, "policy": v.Policy()})
	return d, nil
}

// Update saves a new version; earlier versions stay for the audit trail and
// for tasks already running under them. The runtime can't change.
func (s *Service) Update(ctx context.Context, orgID, userID uuid.UUID, role string, id uuid.UUID, spec Spec) (*Definition, error) {
	if !canManage(role) {
		return nil, ErrForbidden
	}
	cur, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if spec.Runtime == "" {
		spec.Runtime = cur.Runtime
	}
	if spec.Runtime != cur.Runtime {
		return nil, invalid("an agent's runtime can't change; create a new agent instead")
	}
	name := cur.Name
	if spec.Name != "" {
		if name, err = validateName(spec.Name); err != nil {
			return nil, err
		}
	}
	description := cur.Description
	if spec.Description != "" {
		description = strings.TrimSpace(spec.Description)
	}
	v, err := buildVersion(spec)
	if err != nil {
		return nil, err
	}
	if err := s.checkMCPGrants(ctx, orgID, v.ToolGrants); err != nil {
		return nil, err
	}
	if err := s.checkSkills(ctx, orgID, v); err != nil {
		return nil, err
	}
	editor := userID
	v.ID, v.DefinitionID, v.OrgID, v.CreatedBy, v.CreatedAt = uuid.New(), id, orgID, &editor, s.now()
	avatar, visibility, err := presentation(spec, cur.Avatar, cur.Visibility)
	if err != nil {
		return nil, err
	}
	d, err := s.repo.AddVersion(ctx, orgID, id, name, description, avatar, visibility, v)
	if err != nil {
		return nil, err
	}
	s.write(ctx, orgID, userID, "agent.updated", id, "success", map[string]any{"version": d.CurrentVersion, "policy": v.Policy()})
	return d, nil
}

// SetStatus pauses, resumes or archives an agent.
func (s *Service) SetStatus(ctx context.Context, orgID, userID uuid.UUID, role string, id uuid.UUID, status string) (*Definition, error) {
	if !canManage(role) {
		return nil, ErrForbidden
	}
	if status != StatusActive && status != StatusPaused && status != StatusArchived {
		return nil, invalid("unknown status %q", status)
	}
	if err := s.repo.SetStatus(ctx, orgID, id, status); err != nil {
		return nil, err
	}
	s.write(ctx, orgID, userID, "agent.status_changed", id, "success", map[string]any{"status": status})
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Definition, error) {
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, includeArchived bool) ([]*Definition, error) {
	return s.repo.List(ctx, orgID, includeArchived)
}

func (s *Service) Versions(ctx context.Context, orgID, id uuid.UUID) ([]*Version, error) {
	if _, err := s.repo.Get(ctx, orgID, id); err != nil {
		return nil, err
	}
	return s.repo.ListVersions(ctx, orgID, id)
}

// Launch runs the agent's current version for a member. Running the runtime
// itself is checked against the version's policy; what it then proposes is
// checked action by action (HandleProposals).
func (s *Service) Launch(ctx context.Context, orgID, userID uuid.UUID, role string, id uuid.UUID, goal string, inputs json.RawMessage) (*agentdomain.Task, error) {
	if s.launcher == nil {
		return nil, errors.New("agent runtime is not available")
	}
	goal = strings.TrimSpace(goal)
	if goal == "" || len(goal) > 4000 {
		return nil, invalid("a goal of 1–4,000 characters is required")
	}
	d, err := s.repo.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if !d.CanSee(userID, role) {
		return nil, ErrNotFound
	}
	if d.Status != StatusActive {
		return nil, ErrNotActive
	}
	risk, ok := actionpolicy.RuntimeRisk(d.Runtime)
	if !ok {
		risk = "" // unregistered runtime: Decide denies
	}
	policy := d.Version.Policy()
	decision := actionpolicy.Decide(actionpolicy.Input{
		Risk: risk, Requester: actionpolicy.Requester{Kind: actionpolicy.KindAgent, Role: role}, Agent: &policy,
	})
	details := map[string]any{"version": d.CurrentVersion, "runtime": d.Runtime, "policy_decision": decision}
	switch decision.Outcome {
	case actionpolicy.Deny:
		s.write(ctx, orgID, userID, "agent.launched", id, "denied", details)
		return nil, fmt.Errorf("%w: %s", ErrLaunchDenied, decision.Reason)
	case actionpolicy.Approve:
		s.write(ctx, orgID, userID, "agent.launched", id, "denied", details)
		return nil, ErrNotLaunchable
	}
	if len(inputs) == 0 {
		inputs = json.RawMessage(`{}`)
	}
	t, err := s.launcher.SubmitGovernedTask(ctx, orgID, userID, id, d.CurrentVersion, d.Runtime, goal, inputs)
	if err != nil {
		return nil, err
	}
	details["task_id"] = t.ID
	s.write(ctx, orgID, userID, "agent.launched", id, "success", details)
	return t, nil
}

// VersionFor implements agents.DefinitionSource for the Custom runtime.
func (s *Service) VersionFor(ctx context.Context, orgID, definitionID uuid.UUID, version int) (*agents.DefinitionVersion, error) {
	d, err := s.repo.Get(ctx, orgID, definitionID)
	if err != nil {
		return nil, err
	}
	v, err := s.repo.GetVersion(ctx, orgID, definitionID, version)
	if err != nil {
		return nil, err
	}
	dv := &agents.DefinitionVersion{Name: d.Name, Instructions: v.Instructions, ToolGrants: v.ToolGrants}
	// Granted MCP tools that are still enabled come with what the server
	// says they do and accept, so the agent can propose well-formed calls.
	enabled, err := s.enabledMCP(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, g := range v.ToolGrants {
		if t, ok := enabled[g]; ok {
			if dv.ToolDocs == nil {
				dv.ToolDocs = map[string]agents.ToolDoc{}
			}
			dv.ToolDocs[g] = agents.ToolDoc{Description: t.Description, InputSchema: t.InputSchema}
		}
	}
	// Skills: their approved versions now (a skill approved after this
	// agent version was saved reaches it; a draft never does). A skill whose
	// newer version needs tools this version isn't granted is left out.
	if len(v.SkillIDs) > 0 && s.skills != nil {
		approved, err := s.skills.Approved(ctx, orgID, v.SkillIDs, false)
		if err != nil {
			return nil, err
		}
		for _, sk := range approved {
			usable := true
			for _, t := range sk.Content.RequiredTools {
				usable = usable && slices.Contains(v.ToolGrants, t)
			}
			if usable {
				dv.Skills = append(dv.Skills, agents.SkillDoc{ID: sk.ID.String(), Name: sk.Name, Version: sk.Version, Text: sk.Content.Render(sk.Name, sk.Version)})
			}
		}
	}
	return dv, nil
}

// HandleProposals implements the orchestrator's ProposalSink: each proposal
// goes through actions.ProposeAgentAction under the version the task was
// launched with.
func (s *Service) HandleProposals(ctx context.Context, t *agentdomain.Task, proposals []agentdomain.ActionProposal) []agentdomain.ProposalOutcome {
	out := make([]agentdomain.ProposalOutcome, 0, len(proposals))
	fail := func(reason string) []agentdomain.ProposalOutcome {
		for _, p := range proposals {
			out = append(out, agentdomain.ProposalOutcome{Tool: p.ConnectorKey + ":" + p.Action, Status: "denied", Reason: reason})
		}
		return out
	}
	if s.proposer == nil || t.AgentDefinitionID == nil || t.AgentVersion == nil || t.UserID == nil {
		return fail("this task can't propose actions")
	}
	d, err := s.repo.Get(ctx, t.OrgID, *t.AgentDefinitionID)
	if err != nil {
		return fail("agent not found")
	}
	if d.Status != StatusActive {
		return fail("the agent was paused or archived before its actions could run")
	}
	v, err := s.repo.GetVersion(ctx, t.OrgID, *t.AgentDefinitionID, *t.AgentVersion)
	if err != nil {
		return fail("agent version not found")
	}
	evidence, _ := json.Marshal([]map[string]any{{"type": "agent_task", "task_id": t.ID, "goal": t.Goal}})
	for _, p := range proposals {
		o := agentdomain.ProposalOutcome{Tool: p.ConnectorKey + ":" + p.Action}
		a, err := s.proposer.ProposeAgentAction(ctx, actions.AgentProposal{
			WorkspaceID: t.OrgID, LaunchedBy: *t.UserID, AgentDefinitionID: d.ID, AgentVersion: v.Version,
			Policy: v.Policy(), ConnectorKey: p.ConnectorKey, ActionName: p.Action, Payload: p.Payload,
			Reason: p.Reason, Evidence: evidence,
		})
		if a != nil {
			id := a.ID
			o.ActionID, o.ApprovalID = &id, a.ApprovalID
		}
		switch {
		case errors.Is(err, actions.ErrPolicyDenied):
			o.Status, o.Reason = "denied", strings.TrimPrefix(err.Error(), actions.ErrPolicyDenied.Error()+": ")
		case err != nil:
			o.Status, o.Reason = "failed", err.Error()
		case a.Status == actions.StatusExecuted:
			o.Status = "executed"
		case a.Status == actions.StatusRequiresApproval:
			o.Status = "waiting_for_approval"
		default:
			o.Status = string(a.Status)
		}
		out = append(out, o)
	}
	return out
}

func (s *Service) write(ctx context.Context, orgID, userID uuid.UUID, act string, id uuid.UUID, outcome string, details map[string]any) {
	if s.audit == nil {
		return
	}
	if err := s.audit.Write(ctx, orgID, userID, act, id, outcome, details); err != nil {
		s.log.Warn("agent audit write failed", "action", act, "error", err)
	}
}
