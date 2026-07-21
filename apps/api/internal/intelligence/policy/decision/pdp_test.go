package decision

import (
	"context"
	"testing"
)

func TestPDP_Decide(t *testing.T) {
	pdp := NewPDP()
	ctx := context.Background()

	cases := []struct {
		name           string
		userRole       string
		location       string
		classification string
		payload        string
		wantRisk       int
		wantDecision   string
	}{
		{"clean request permits", "Analyst", "US", "Public", "hello", 0, "Permit"},
		{"confidential blocked for non-privileged role", "Analyst", "US", "Confidential", "data", 40, "Redact"},
		{"confidential allowed for Admin", "Admin", "US", "Confidential", "data", 0, "Permit"},
		{"confidential allowed for Legal", "Legal", "US", "Confidential", "data", 0, "Permit"},
		{"EU data residency violation outside EU", "Analyst", "US", "Public", "contains EU-SECRET marker", 50, "Redact"},
		{"EU data residency fine inside EU", "Analyst", "EU", "Public", "contains EU-SECRET marker", 0, "Permit"},
		{"both violations compound to Deny", "Analyst", "US", "Confidential", "contains EU-SECRET marker", 90, "Deny"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := pdp.Decide(ctx, nil, c.userRole, c.location, c.classification, c.payload)
			if res.RiskScore != c.wantRisk {
				t.Errorf("RiskScore = %d, want %d", res.RiskScore, c.wantRisk)
			}
			if res.Decision != c.wantDecision {
				t.Errorf("Decision = %q, want %q", res.Decision, c.wantDecision)
			}
		})
	}
}

func TestPDP_Decide_CleanRequestExplanation(t *testing.T) {
	pdp := NewPDP()
	res := pdp.Decide(context.Background(), nil, "Analyst", "US", "Public", "hello")
	if res.Explanation != "Permitted all checks." {
		t.Errorf("expected the clean-pass explanation, got %q", res.Explanation)
	}
}

func TestPDP_Decide_CombinedViolationsJoinReasons(t *testing.T) {
	pdp := NewPDP()
	res := pdp.Decide(context.Background(), nil, "Analyst", "US", "Confidential", "contains EU-SECRET marker")
	want := "User role is not authorized for Confidential assets; EU data residency violation"
	if res.Explanation != want {
		t.Errorf("Explanation = %q, want %q", res.Explanation, want)
	}
}

// The two rules stack: risk from role AND location violations compounds
// rather than the decision short-circuiting at the first hit — this is
// what pushes a request all the way to Deny instead of Redact.
func TestPDP_Decide_DenyThresholdRequiresCompoundedRisk(t *testing.T) {
	pdp := NewPDP()
	// Confidential alone is 40 (Redact) — not enough alone to Deny.
	single := pdp.Decide(context.Background(), nil, "Analyst", "US", "Confidential", "clean")
	if single.Decision != "Redact" {
		t.Errorf("a single 40-risk violation should Redact, not %s", single.Decision)
	}
	// Confidential + EU-SECRET outside EU: 40+50=90, crosses the 80 Deny line.
	both := pdp.Decide(context.Background(), nil, "Analyst", "US", "Confidential", "contains EU-SECRET marker")
	if both.Decision != "Deny" {
		t.Errorf("compounded 90-risk violations should Deny, not %s", both.Decision)
	}
}
