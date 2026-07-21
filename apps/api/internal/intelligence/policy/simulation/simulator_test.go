package simulation

import (
	"context"
	"testing"

	"company-brain/api/internal/intelligence/policy/decision"
)

// Simulate exists specifically to let an admin dry-run a policy change
// without writing an audit trail — it must produce the exact same verdict
// the real enforcement path would, just without side effects.
func TestPolicySimulator_MatchesDirectPDPDecision(t *testing.T) {
	pdp := decision.NewPDP()
	sim := NewPolicySimulator(pdp)
	ctx := context.Background()

	direct := pdp.Decide(ctx, nil, "Analyst", "US", "Confidential", "contains EU-SECRET marker")
	simulated := sim.Simulate(ctx, nil, "Analyst", "US", "Confidential", "contains EU-SECRET marker")

	if simulated != direct {
		t.Errorf("Simulate() = %+v, want it to match Decide() = %+v", simulated, direct)
	}
}
