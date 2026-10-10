package actionpolicy

import (
	"regexp"
	"sort"
)

// toolRisk is the integration registry: the risk of every connector action
// Breno can execute. An action missing here cannot run (Decide denies an
// unregistered risk).
var toolRisk = map[string]Risk{
	// Breno-native: publishing an artifact keeps it private to the
	// workspace (sharing it is a separate, human step) — low risk.
	"breno:artifact_publish": RiskLow,
	// Posting where the team works or filing a tracker issue creates
	// non-sensitive records (medium).
	"slack:slack_post":           RiskMedium,
	"github:github_issue_create": RiskMedium,
	"jira:jira_issue_create":     RiskMedium,
	"calendar:calendar_create":   RiskMedium,
	// Messages leave the organization (high).
	"gmail:email_send":       RiskHigh,
	"email:email_send":       RiskHigh,
	"whatsapp:whatsapp_send": RiskHigh,
}

// ToolKey is the registry key for a connector action.
func ToolKey(connectorKey, action string) string { return connectorKey + ":" + action }

// ToolRisk returns a connector action's registered risk.
func ToolRisk(connectorKey, action string) (Risk, bool) {
	r, ok := toolRisk[ToolKey(connectorKey, action)]
	return r, ok
}

// Tools lists the registry, sorted by key.
func Tools() []ToolInfo {
	out := make([]ToolInfo, 0, len(toolRisk))
	for k, r := range toolRisk {
		out = append(out, ToolInfo{Key: k, Risk: r})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// ToolInfo is one registry entry.
type ToolInfo struct {
	Key  string `json:"key"`
	Risk Risk   `json:"risk"`
}

// runtimeRisk is the risk of running an agent runtime itself (not of the
// actions it may propose, which are decided one by one). Runtimes that only
// read, summarize or notify the person who asked are low; one that writes
// into the shared knowledge base is medium.
var runtimeRisk = map[string]Risk{
	"SearchAgent":       RiskLow,
	"DocumentAgent":     RiskLow,
	"ReportAgent":       RiskLow,
	"QuizAgent":         RiskLow,
	"NotificationAgent": RiskLow,
	"ComplianceAgent":   RiskLow,
	"ConnectorAgent":    RiskLow,
	"ExecutiveAgent":    RiskLow,
	"Custom":            RiskLow,
	"DigestResearcher":  RiskLow,
	"DigestWriter":      RiskLow,
	"DigestCritic":      RiskLow,
	"DigestMemory":      RiskLow,
	"DigestPublisher":   RiskMedium,
}

// RuntimeRisk returns an agent runtime's registered risk.
func RuntimeRisk(runtime string) (Risk, bool) {
	r, ok := runtimeRisk[runtime]
	return r, ok
}

// Elevate raises risk one level for confidential or restricted content
// ("sending sensitive external communication" is high, docs 08 §4). It stops
// at high: critical is reserved for registered destructive or privileged
// operations, not inferred from content.
func Elevate(r Risk, sensitivity string) Risk {
	if sensitivity != "confidential" && sensitivity != "restricted" {
		return r
	}
	switch r {
	case RiskLow:
		return RiskMedium
	case RiskMedium:
		return RiskHigh
	default:
		return r
	}
}

// mcpToolKey matches a workspace MCP tool key, "mcp:<server slug>/<tool>".
// Those are registered per workspace (ADR-017), not in toolRisk: their risk
// comes from the workspace's review of the tool.
var mcpToolKey = regexp.MustCompile(`^mcp:[a-z0-9][a-z0-9-]{0,39}/[A-Za-z0-9_.\-]{1,128}$`)

// IsMCPToolKey reports whether key names a workspace MCP tool.
func IsMCPToolKey(key string) bool { return mcpToolKey.MatchString(key) }
