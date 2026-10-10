package application

import (
	"context"
	"encoding/json"
	"strings"

	"company-brain/api/internal/agent/domain"

	"github.com/google/uuid"
)

// Governed workflow steps: a step whose agent_name is "agent:<definition
// id>" runs that workspace agent's current version — its instructions,
// skills, tool grants and approval policy — exactly like a run launched from
// the agent's chat, and its proposed actions go through the same policy
// (ProposalSink). The run's trigger_source carries the person who started
// it, who is the requester for approvals.

// GovernedAgentPrefix marks a step that runs a workspace agent.
const GovernedAgentPrefix = "agent:"

// GovernedAgents resolves a definition to its runtime and current version.
type GovernedAgents interface {
	Current(ctx context.Context, orgID, definitionID uuid.UUID) (runtime string, version int, err error)
}

// SetGovernedAgents enables "agent:<id>" steps; sink applies their proposals.
func (e *WorkflowEngine) SetGovernedAgents(g GovernedAgents, sink ProposalSink) {
	e.governed = g
	e.sink = sink
}

// GovernedDefinitionID parses an "agent:<id>" step name.
func GovernedDefinitionID(agentName string) (uuid.UUID, bool) {
	if !strings.HasPrefix(agentName, GovernedAgentPrefix) {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(strings.TrimPrefix(agentName, GovernedAgentPrefix))
	return id, err == nil
}

func triggeredBy(run *domain.WorkflowRun) *uuid.UUID {
	if run == nil || len(run.TriggerSource) == 0 {
		return nil
	}
	var src struct {
		UserID string `json:"user_id"`
	}
	if json.Unmarshal(run.TriggerSource, &src) != nil {
		return nil
	}
	id, err := uuid.Parse(src.UserID)
	if err != nil {
		return nil
	}
	return &id
}

// applyStepProposals hands a governed step's proposed actions to policy and
// records each outcome in the step output.
func (e *WorkflowEngine) applyStepProposals(ctx context.Context, t *domain.Task, result *domain.TaskResult) {
	if e.sink == nil || t.AgentDefinitionID == nil || t.UserID == nil || result == nil || len(result.Outputs) == 0 {
		return
	}
	var out map[string]json.RawMessage
	if json.Unmarshal(result.Outputs, &out) != nil {
		return
	}
	var proposals []domain.ActionProposal
	if json.Unmarshal(out["proposed_actions"], &proposals) != nil || len(proposals) == 0 {
		return
	}
	outcomes := e.sink.HandleProposals(ctx, t, proposals)
	if b, err := json.Marshal(outcomes); err == nil {
		out["action_outcomes"] = b
		if merged, err := json.Marshal(out); err == nil {
			result.Outputs = merged
		}
	}
}
