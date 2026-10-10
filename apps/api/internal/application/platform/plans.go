package platform

import (
	"fmt"
	"strings"
)

// One product, one plan ladder (Master Documentation, ADR-009 / migration 075):
// a workspace starts Solo and grows into a Team and an Organization. The
// ladder is the only thing that varies by plan; there is no separate edition.
const (
	PlanSolo         = "solo"
	PlanTeam         = "team"
	PlanOrganization = "organization"
	PlanEnterprise   = "enterprise"
)

// NormalizePlan maps a requested plan to the ladder. Empty means Solo. The
// public pricing page ids (individual, business) and pre-075 plan names are
// accepted so older clients keep working.
func NormalizePlan(plan string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "", PlanSolo, "individual", "free":
		return PlanSolo, nil
	case PlanTeam, "basic":
		return PlanTeam, nil
	case PlanOrganization, "business", "pro":
		return PlanOrganization, nil
	case PlanEnterprise:
		return PlanEnterprise, nil
	default:
		return "", fmt.Errorf("unknown plan %q", plan)
	}
}

// defaultWorkspaceName names a new workspace after its creator.
func defaultWorkspaceName(name, email string) string {
	who := strings.TrimSpace(name)
	if who == "" {
		who = strings.SplitN(email, "@", 2)[0]
	}
	if who == "" {
		return "My workspace"
	}
	return who + "'s workspace"
}
