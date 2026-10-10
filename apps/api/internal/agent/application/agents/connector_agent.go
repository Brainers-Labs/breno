package agents

import (
	"context"
	"strings"

	"company-brain/api/internal/agent/domain"
)

// ConnectorAgent advises on integrating and syncing external tools, grounded
// in a live connector_status Retriever (which connectors this platform
// actually supports, and this org's real connection state for each) rather
// than the model's own guesses. This agent — like every agent here except
// ReportAgent — cannot connect anything itself: an agent task is a fire-
// and-forget submit-then-poll run with no live channel back to a human, so
// it cannot pause mid-task to collect a credential. Real connecting happens
// on the Sync sources page (Workspace -> Sync sources, real OAuth/credential entry,
// entirely separate from the Agent Runtime) — this agent's job is to ground
// its advice in what's real and point the user there, not to pretend it can
// do the connecting.
type ConnectorAgent struct {
	BaseAgent
	status Retriever
}

func NewConnectorAgent(resolver LLMResolver, status Retriever) *ConnectorAgent {
	return &ConnectorAgent{
		BaseAgent: newBase(
			"ConnectorAgent",
			"Integration and Sync Operations",
			"You are an integration/connector operations agent for this platform. You will be given the ACTUAL list of "+
				"connectors this platform supports and this organization's real connection state for each — treat that "+
				"list as complete and authoritative, never guess beyond it.\n\n"+
				"- If the goal names something NOT on that list (e.g. WhatsApp, or any other tool not listed), say so "+
				"plainly: it is not a connector this platform supports, and do not invent a generic integration plan for "+
				"it as if it were.\n"+
				"- If the goal names something already connected (state Connected, Healthy, or Syncing), say so plainly "+
				"and stop there — don't pad the answer with advice for something that's already done.\n"+
				"- If the goal names something on the list that isn't connected yet, tell the user plainly to connect it "+
				"from the Sync sources page (Workspace -> Sync sources, /admin/connectors) — that page handles the real OAuth or "+
				"credential entry; this agent cannot collect credentials or connect anything itself.\n"+
				"- Only after establishing the above may you add brief, specific advice: what should be synced, "+
				"recommended sync cadence, and data-governance risks.",
			resolver, 700, 0.2, false,
		),
		status: status,
	}
}

func (a *ConnectorAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	prompt := promptFromTask(task)
	if a.status != nil {
		if status, err := a.status.Gather(ctx, task.OrgID, task.Goal, 0); err == nil && strings.TrimSpace(status) != "" {
			prompt = status + "\n" + prompt
		}
	}
	return a.generate(ctx, task, prompt)
}
