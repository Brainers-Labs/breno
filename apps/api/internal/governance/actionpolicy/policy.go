// Package actionpolicy decides, deterministically, whether a consequential
// step may run on its own, needs a human approval, or must not run at all.
//
// "The model proposes. Policy authorizes. Systems execute." Nothing here
// consults an LLM: the inputs are the step's registered risk, who (or which
// agent) is asking, the agent's versioned policy and the requester's role in
// the workspace. See docs/adr/adr-013-governed-agents-and-approvals.md.
package actionpolicy

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Risk of a step, from the registry (docs 08 §4).
type Risk string

const (
	RiskLow      Risk = "low"
	RiskMedium   Risk = "medium"
	RiskHigh     Risk = "high"
	RiskCritical Risk = "critical"
)

var riskRank = map[Risk]int{RiskLow: 1, RiskMedium: 2, RiskHigh: 3, RiskCritical: 4}

// Valid reports whether r is a known risk level.
func (r Risk) Valid() bool { return riskRank[r] > 0 }

// AtMost reports whether r is no riskier than ceiling.
func (r Risk) AtMost(ceiling Risk) bool { return riskRank[r] <= riskRank[ceiling] }

// Risks lists every level, lowest first.
func Risks() []Risk { return []Risk{RiskLow, RiskMedium, RiskHigh, RiskCritical} }

// Outcome of a decision.
type Outcome string

const (
	Allow   Outcome = "allow"
	Approve Outcome = "approve"
	Deny    Outcome = "deny"
)

// Requester kinds.
const (
	KindUser     = "user"
	KindAgent    = "agent"
	KindWorkflow = "workflow"
)

// Workspace roles (ADR-011).
const (
	RoleOwner = "owner"
	// RoleSuperAdmin is everything except billing and ownership: appointed
	// (and removed) by the owner only; may promote members to admin.
	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleMember     = "member"
	RoleViewer     = "viewer"
)

// IsManager reports whether a workspace role runs the workspace (agents,
// connected apps, workflows, team roles): owner, super admin or admin.
func IsManager(role string) bool {
	return role == RoleOwner || role == RoleSuperAdmin || role == RoleAdmin
}

// HasRole reports whether role is in roles. A super admin holds every
// authority an admin does, so a list naming admin also admits super admins.
func HasRole(roles []string, role string) bool {
	if slices.Contains(roles, role) {
		return true
	}
	return role == RoleSuperAdmin && slices.Contains(roles, RoleAdmin)
}

// DefaultTTL is how long an approval stays open unless a policy says otherwise.
const DefaultTTL = 24 * time.Hour

// AgentPolicy is the governance part of an agent version.
type AgentPolicy struct {
	// MaxRisk is the autonomy ceiling: anything riskier is denied outright.
	MaxRisk Risk `json:"max_risk"`
	// PerRisk says what happens at each level up to MaxRisk.
	PerRisk map[Risk]Outcome `json:"approval_policy"`
	// ApproverRoles may decide this agent's approvals.
	ApproverRoles []string `json:"approver_roles"`
	// TTL of the approvals it creates.
	TTL time.Duration `json:"-"`
	// ToolGrants are the "connector:action" pairs the agent may propose.
	ToolGrants []string `json:"tool_grants"`
}

// Presets offered when creating an agent.
const (
	PresetObserve    = "observe"
	PresetSupervised = "supervised"
	PresetTrusted    = "trusted"
)

// Preset returns a named policy. Observe reads and reports only; Supervised
// needs a human for anything above low risk; Trusted also runs medium-risk
// steps on its own. Critical is denied in every preset.
func Preset(name string) (AgentPolicy, error) {
	p := AgentPolicy{ApproverRoles: []string{RoleOwner, RoleAdmin}, TTL: DefaultTTL}
	switch name {
	case PresetObserve:
		p.MaxRisk = RiskLow
		p.PerRisk = map[Risk]Outcome{RiskLow: Allow, RiskMedium: Deny, RiskHigh: Deny, RiskCritical: Deny}
	case PresetSupervised:
		p.MaxRisk = RiskHigh
		p.PerRisk = map[Risk]Outcome{RiskLow: Allow, RiskMedium: Approve, RiskHigh: Approve, RiskCritical: Deny}
	case PresetTrusted:
		p.MaxRisk = RiskHigh
		p.PerRisk = map[Risk]Outcome{RiskLow: Allow, RiskMedium: Allow, RiskHigh: Approve, RiskCritical: Deny}
	default:
		return AgentPolicy{}, fmt.Errorf("unknown preset %q", name)
	}
	return p, nil
}

// Validation errors.
var (
	ErrInvalidRisk      = errors.New("invalid risk level")
	ErrInvalidOutcome   = errors.New("approval policy outcome must be allow, approve or deny")
	ErrCriticalAllow    = errors.New("critical steps can never run without approval")
	ErrNoApprovers      = errors.New("a policy that asks for approval needs at least one approver role")
	ErrInvalidRole      = errors.New("approver roles must be owner, admin or member")
	ErrInvalidTTL       = errors.New("approvals must stay open between 5 minutes and 7 days")
	ErrInvalidToolGrant = errors.New("tool grants must be registered connector:action pairs or workspace MCP tools")
)

// Validate rejects a policy that could let an agent do more than intended.
func (p AgentPolicy) Validate() error {
	if !p.MaxRisk.Valid() {
		return ErrInvalidRisk
	}
	needsApprover := false
	for r, o := range p.PerRisk {
		if !r.Valid() {
			return ErrInvalidRisk
		}
		switch o {
		case Allow:
			if r == RiskCritical {
				return ErrCriticalAllow
			}
		case Approve:
			needsApprover = true
		case Deny:
		default:
			return ErrInvalidOutcome
		}
	}
	for _, role := range p.ApproverRoles {
		if role != RoleOwner && role != RoleSuperAdmin && role != RoleAdmin && role != RoleMember {
			return ErrInvalidRole
		}
	}
	if needsApprover && len(p.ApproverRoles) == 0 {
		return ErrNoApprovers
	}
	if p.TTL < 5*time.Minute || p.TTL > 7*24*time.Hour {
		return ErrInvalidTTL
	}
	for _, g := range p.ToolGrants {
		if _, ok := toolRisk[g]; !ok && !IsMCPToolKey(g) {
			return fmt.Errorf("%w: %q", ErrInvalidToolGrant, g)
		}
	}
	return nil
}

// Requester is who is asking for the step.
type Requester struct {
	Kind string
	// Role of the human behind the request (the person who asked, or who
	// launched the agent) in this workspace; empty when not a member.
	Role string
}

// Input to Decide.
type Input struct {
	Risk      Risk
	Requester Requester
	// Agent is the requesting agent version's policy; nil for a person.
	Agent *AgentPolicy
	// Tool is the "connector:action" being proposed; empty for an agent run.
	Tool string
}

// Decision is the policy's answer, recorded with every approval and audit event.
type Decision struct {
	Outcome Outcome `json:"outcome"`
	Risk    Risk    `json:"risk"`
	Reason  string  `json:"reason"`
	// ApproverRoles may decide the approval (Outcome == Approve).
	ApproverRoles []string `json:"approver_roles,omitempty"`
	// RequesterMayApprove lets the person behind the request decide it too.
	RequesterMayApprove bool          `json:"requester_may_approve"`
	TTL                 time.Duration `json:"-"`
}

func deny(r Risk, reason string) Decision { return Decision{Outcome: Deny, Risk: r, Reason: reason} }

// Decide is the single authorization rule for consequential steps.
func Decide(in Input) Decision {
	r := in.Risk
	if !r.Valid() {
		return deny(r, "the step has no registered risk level")
	}
	switch in.Requester.Role {
	case RoleOwner, RoleSuperAdmin, RoleAdmin, RoleMember:
	case RoleViewer:
		return deny(r, "viewers can't start actions in this workspace")
	default:
		return deny(r, "the requester is not a member of this workspace")
	}

	if in.Requester.Kind == KindAgent {
		return decideForAgent(in)
	}

	// A person asking for their own action: they are the author, so they
	// confirm it before it runs — except critical steps, which always need a
	// second person with authority (four eyes).
	if r == RiskCritical {
		return Decision{
			Outcome: Approve, Risk: r, TTL: DefaultTTL,
			Reason:        "critical steps need a second approver",
			ApproverRoles: []string{RoleOwner, RoleAdmin},
		}
	}
	return Decision{
		Outcome: Approve, Risk: r, TTL: DefaultTTL,
		Reason:              "confirm before it runs",
		RequesterMayApprove: true,
	}
}

func decideForAgent(in Input) Decision {
	r := in.Risk
	p := in.Agent
	if p == nil {
		return deny(r, "the agent has no governing policy")
	}
	if in.Tool != "" && !slices.Contains(p.ToolGrants, in.Tool) {
		return deny(r, fmt.Sprintf("the agent isn't granted %s", in.Tool))
	}
	if !r.AtMost(p.MaxRisk) {
		return deny(r, fmt.Sprintf("%s risk is above the agent's %s ceiling", r, p.MaxRisk))
	}
	outcome, ok := p.PerRisk[r]
	if !ok {
		outcome = Approve // unspecified levels fail safe
	}
	if r == RiskCritical && outcome == Allow {
		outcome = Approve
	}
	ttl := p.TTL
	if ttl == 0 {
		ttl = DefaultTTL
	}
	switch outcome {
	case Allow:
		return Decision{Outcome: Allow, Risk: r, TTL: ttl, Reason: fmt.Sprintf("the agent's policy allows %s-risk steps", r)}
	case Deny:
		return deny(r, fmt.Sprintf("the agent's policy denies %s-risk steps", r))
	default:
		return Decision{
			Outcome: Approve, Risk: r, TTL: ttl,
			Reason:        fmt.Sprintf("the agent's policy requires approval for %s-risk steps", r),
			ApproverRoles: slices.Clone(p.ApproverRoles),
			// The person who launched the agent may sign off its routine
			// (medium) proposals; anything riskier needs an approver role.
			RequesterMayApprove: r.AtMost(RiskMedium),
		}
	}
}

// Pending describes an open approval for an eligibility check.
type Pending struct {
	Risk                Risk
	RequestedBy         string
	ApproverRoles       []string
	RequesterMayApprove bool
}

// MayDecide reports whether a member with role may approve or reject p.
func MayDecide(p Pending, userID, role string) bool {
	if role == RoleViewer || role == "" {
		return false
	}
	isRequester := userID != "" && userID == p.RequestedBy
	if isRequester && p.Risk == RiskCritical {
		return false // four eyes for critical, whatever the policy says
	}
	if isRequester && p.RequesterMayApprove {
		return true
	}
	return HasRole(p.ApproverRoles, role)
}
