// Package agentdefs holds governed agent definitions: who owns an agent, what
// it is told to do, which runtime executes it, which tools it may propose,
// its autonomy ceiling and its approval policy — versioned, so every task
// and every action records the exact policy it ran under (ADR-013).
package agentdefs

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

// Definition statuses.
const (
	StatusActive   = "active"
	StatusPaused   = "paused"
	StatusArchived = "archived"
)

// RuntimeCustom is the instruction-driven runtime that can propose actions.
const RuntimeCustom = "Custom"

// launchableRuntimes are the coded runtimes a workspace may put behind a
// definition. Digest* and ExecutiveAgent are workflow building blocks.
var launchableRuntimes = []string{
	RuntimeCustom, "SearchAgent", "DocumentAgent", "ReportAgent", "QuizAgent",
	"NotificationAgent", "ComplianceAgent", "ConnectorAgent",
}

// Runtimes lists the runtimes a definition can use.
func Runtimes() []string { return slices.Clone(launchableRuntimes) }

// Definition is a governed agent.
type Definition struct {
	ID             uuid.UUID  `json:"id"`
	OrgID          uuid.UUID  `json:"org_id"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	Runtime        string     `json:"runtime"`
	OwnerID        *uuid.UUID `json:"owner_id,omitempty"`
	Status         string     `json:"status"`
	CurrentVersion int        `json:"current_version"`
	// Avatar is an emoji or short mark shown with the agent; Visibility is
	// "workspace" or "private" (its owner and workspace managers only).
	Avatar     string `json:"avatar"`
	Visibility string `json:"visibility"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	// Version is the current version (filled on reads).
	Version *Version `json:"version,omitempty"`
}

// Version is one immutable revision of an agent's instructions and policy.
type Version struct {
	ID                 uuid.UUID                                  `json:"id"`
	DefinitionID       uuid.UUID                                  `json:"definition_id"`
	OrgID              uuid.UUID                                  `json:"org_id"`
	Version            int                                        `json:"version"`
	Instructions       string                                     `json:"instructions"`
	ToolGrants         []string                                   `json:"tool_grants"`
	MaxRisk            actionpolicy.Risk                          `json:"max_risk"`
	ApprovalPolicy     map[actionpolicy.Risk]actionpolicy.Outcome `json:"approval_policy"`
	ApproverRoles      []string                                   `json:"approver_roles"`
	ApprovalTTLMinutes int                                        `json:"approval_ttl_minutes"`
	// SkillIDs are the skills the agent follows (their approved versions).
	SkillIDs  []uuid.UUID `json:"skill_ids"`
	CreatedBy *uuid.UUID  `json:"created_by,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
}

// Policy is the version's governance, as actionpolicy sees it.
func (v *Version) Policy() actionpolicy.AgentPolicy {
	return actionpolicy.AgentPolicy{
		MaxRisk: v.MaxRisk, PerRisk: v.ApprovalPolicy, ApproverRoles: v.ApproverRoles,
		TTL: time.Duration(v.ApprovalTTLMinutes) * time.Minute, ToolGrants: v.ToolGrants,
	}
}

// Spec is what a person submits to create or revise an agent. Policy fields
// left empty come from Preset (default "supervised").
type Spec struct {
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	Runtime            string            `json:"runtime"`
	Instructions       string            `json:"instructions"`
	Preset             string            `json:"preset"`
	ToolGrants         []string          `json:"tool_grants"`
	MaxRisk            string            `json:"max_risk"`
	ApprovalPolicy     map[string]string `json:"approval_policy"`
	ApproverRoles      []string          `json:"approver_roles"`
	ApprovalTTLMinutes int               `json:"approval_ttl_minutes"`
	SkillIDs           []uuid.UUID       `json:"skill_ids"`
	Avatar             string            `json:"avatar"`
	Visibility         string            `json:"visibility"`
}

// Errors.
var (
	ErrNotFound      = errors.New("agent not found")
	ErrForbidden     = errors.New("only workspace owners and admins can create or change agents")
	ErrInvalid       = errors.New("invalid agent")
	ErrNameTaken     = errors.New("an agent with this name already exists")
	ErrNotActive     = errors.New("this agent is paused or archived")
	ErrLaunchDenied  = errors.New("policy doesn't allow this agent to run")
	ErrNotLaunchable = errors.New("this agent's runtime needs an approval to run; use it in a workflow with an approval step")
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// buildVersion validates spec and turns it into version fields.
func buildVersion(spec Spec) (*Version, error) {
	if !slices.Contains(launchableRuntimes, spec.Runtime) {
		return nil, invalid("unknown runtime %q", spec.Runtime)
	}
	if utf8.RuneCountInString(spec.Instructions) > 8000 {
		return nil, invalid("instructions are limited to 8,000 characters")
	}
	if spec.Runtime == RuntimeCustom && strings.TrimSpace(spec.Instructions) == "" {
		return nil, invalid("a custom agent needs instructions")
	}
	preset := spec.Preset
	if preset == "" {
		preset = actionpolicy.PresetSupervised
	}
	p, err := actionpolicy.Preset(preset)
	if err != nil {
		return nil, invalid("%v", err)
	}
	if spec.MaxRisk != "" {
		p.MaxRisk = actionpolicy.Risk(spec.MaxRisk)
	}
	if len(spec.ApprovalPolicy) > 0 {
		per := map[actionpolicy.Risk]actionpolicy.Outcome{}
		for r, o := range spec.ApprovalPolicy {
			per[actionpolicy.Risk(r)] = actionpolicy.Outcome(o)
		}
		p.PerRisk = per
	}
	if spec.ApproverRoles != nil {
		p.ApproverRoles = spec.ApproverRoles
	}
	if spec.ApprovalTTLMinutes != 0 {
		p.TTL = time.Duration(spec.ApprovalTTLMinutes) * time.Minute
	}
	grants := dedupe(spec.ToolGrants)
	if len(grants) > 0 && spec.Runtime != RuntimeCustom {
		return nil, invalid("only custom agents can be granted tools")
	}
	p.ToolGrants = grants
	if err := p.Validate(); err != nil {
		return nil, invalid("%v", err)
	}
	skills := []uuid.UUID{}
	for _, id := range spec.SkillIDs {
		if !slices.Contains(skills, id) {
			skills = append(skills, id)
		}
	}
	if len(skills) > 0 && spec.Runtime != RuntimeCustom {
		return nil, invalid("only custom agents can follow skills")
	}
	if len(skills) > 10 {
		return nil, invalid("an agent can follow at most 10 skills")
	}
	return &Version{
		SkillIDs:     skills,
		Instructions: strings.TrimSpace(spec.Instructions), ToolGrants: grants, MaxRisk: p.MaxRisk,
		ApprovalPolicy: p.PerRisk, ApproverRoles: p.ApproverRoles, ApprovalTTLMinutes: int(p.TTL / time.Minute),
	}, nil
}

func validateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return "", invalid("name must be 1–80 characters")
	}
	return name, nil
}

func dedupe(in []string) []string {
	out := []string{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
