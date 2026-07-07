package policy

import (
	"context"
	"testing"

	"company-brain/api/internal/intelligence/policy/decision"
	"company-brain/api/internal/intelligence/policy/simulation"
)

func TestPolicyPDPScoringAndABAC(t *testing.T) {
	pdp := decision.NewPDP()

	// 1. Valid user permit check
	resPermit := pdp.Decide(context.Background(), nil, "Admin", "EU", "Confidential", "Standard payload info")
	if resPermit.Decision != "Permit" {
		t.Errorf("expected Permit, got %s (explanation: %s)", resPermit.Decision, resPermit.Explanation)
	}

	// 2. Insufficient Clearance Level Role checks
	resDenyClearance := pdp.Decide(context.Background(), nil, "Guest", "EU", "Confidential", "Standard payload info")
	if resDenyClearance.RiskScore < 40 {
		t.Errorf("expected risk increment for clearance violation, got %d", resDenyClearance.RiskScore)
	}

	// 3. Geographic Data Residency violation checks
	resRedactGeog := pdp.Decide(context.Background(), nil, "Admin", "US", "Public", "Secret EU-RESTRICTED data containing EU-SECRET patterns")
	if resRedactGeog.Decision != "Redact" {
		t.Errorf("expected Redact decision on residency check, got %s", resRedactGeog.Decision)
	}
}

func TestSimulatorDryRun(t *testing.T) {
	pdp := decision.NewPDP()
	sim := simulation.NewPolicySimulator(pdp)

	res := sim.Simulate(context.Background(), nil, "Guest", "EU", "Confidential", "Confidential payload data")
	if res.RiskScore != 40 {
		t.Errorf("expected simulation risk score 40, got %d", res.RiskScore)
	}
}
