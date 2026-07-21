package enforcement

import (
	"context"
	"testing"

	"company-brain/api/internal/intelligence/policy/administration"
	"company-brain/api/internal/intelligence/policy/decision"
)

// OrgComplianceRate is documented as failing closed to 0 (not an error, not
// a panic) when no org is bound to the context — it must never touch the
// pool in that case, since a nil pool would panic rather than error.
func TestPEP_OrgComplianceRate_NoOrgInContextFailsClosedWithoutTouchingPool(t *testing.T) {
	pep := NewPEP(administration.NewPAP(nil), decision.NewPDP(), nil)

	rate, err := pep.OrgComplianceRate(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rate != 0 {
		t.Errorf("rate = %v, want 0 for a context with no bound org", rate)
	}
}
