package approvals

import (
	"testing"
	"time"

	"company-brain/api/internal/governance/actionpolicy"

	"github.com/google/uuid"
)

func TestApproval_IsOpen(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	open := &Approval{Status: StatusPending, ExpiresAt: now.Add(time.Hour)}
	if !open.IsOpen(now) {
		t.Fatal("pending, unexpired approval should be open")
	}
	if (&Approval{Status: StatusApproved, ExpiresAt: now.Add(time.Hour)}).IsOpen(now) {
		t.Fatal("approved approval must not be open")
	}
	if (&Approval{Status: StatusPending, ExpiresAt: now}).IsOpen(now) {
		t.Fatal("expired approval must not be open")
	}
}

func TestApproval_MayBeDecidedBy(t *testing.T) {
	owner := uuid.New()
	requester := uuid.New()
	a := &Approval{
		Risk:                actionpolicy.RiskMedium,
		ApproverRoles:       []string{actionpolicy.RoleOwner, actionpolicy.RoleAdmin},
		RequesterMayApprove: true,
	}
	a.RequestedBy = &requester

	if a.MayBeDecidedBy(owner, "viewer") || a.MayBeDecidedBy(owner, "") {
		t.Fatal("viewers and roleless callers must not decide")
	}
	if !a.MayBeDecidedBy(owner, "admin") || !a.MayBeDecidedBy(owner, "owner") {
		t.Fatal("approver roles should decide")
	}
	if a.MayBeDecidedBy(owner, "member") {
		t.Fatal("a non-approver role must not decide")
	}
	if !a.MayBeDecidedBy(requester, "member") {
		t.Fatal("requester may approve a medium-risk request when the policy allows it")
	}
	if a.MayBeDecidedBy(requester, "viewer") {
		t.Fatal("the viewer rule wins over requester-may-approve")
	}

	// Four eyes for critical risk: the requester can never decide.
	a.Risk = actionpolicy.RiskCritical
	if a.MayBeDecidedBy(requester, "owner") {
		t.Fatal("requester must not decide a critical approval")
	}
	if !a.MayBeDecidedBy(owner, "owner") {
		t.Fatal("another owner may decide a critical approval")
	}
}

func TestApproval_MayBeDecidedBy_NoRequester(t *testing.T) {
	a := &Approval{
		Risk:          actionpolicy.RiskLow,
		ApproverRoles: []string{actionpolicy.RoleAdmin},
	}
	if a.MayBeDecidedBy(uuid.New(), "admin") != true {
		t.Fatal("admin should decide when there is no requester")
	}
	if a.MayBeDecidedBy(uuid.New(), "member") {
		t.Fatal("member should not decide")
	}
}
