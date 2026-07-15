package agents

import (
	"context"

	"company-brain/api/internal/agent/domain"
)

// ConnectorAgent advises on integrating and syncing external tools.
type ConnectorAgent struct{ BaseAgent }

func NewConnectorAgent(resolver LLMResolver) *ConnectorAgent {
	return &ConnectorAgent{newBase(
		"ConnectorAgent",
		"Integration and Sync Operations",
		"You are an integration/connector operations agent. For the described goal, advise which external "+
			"connectors (Slack, GitHub, Google Drive, Jira, Notion, Confluence, etc.) are relevant, what should be "+
			"synced, the recommended sync cadence, and any data-governance risks. Be specific and actionable.",
		resolver, 700, 0.2, false,
	)}
}

func (a *ConnectorAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return a.generate(ctx, task, promptFromTask(task))
}
