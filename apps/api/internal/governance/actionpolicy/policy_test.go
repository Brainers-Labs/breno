package actionpolicy

import (
	"errors"
	"testing"
	"time"
)

func supervised(t *testing.T, grants ...string) *AgentPolicy {
	t.Helper()
	p, err := Preset(PresetSupervised)
	if err != nil {
		t.Fatal(err)
	}
	p.ToolGrants = grants
	return &p
}

func TestDecide(t *testing.T) {
	sup := supervised(t, "slack:slack_post", "gmail:email_send")
	trusted, _ := Preset(PresetTrusted)
	trusted.ToolGrants = []string{"slack:slack_post"}
	observe, _ := Preset(PresetObserve)
	observe.ToolGrants = []string{"slack:slack_post"}
	agentAs := func(role string) Requester { return Requester{Kind: KindAgent, Role: role} }
	user := func(role string) Requester { return Requester{Kind: KindUser, Role: role} }

	cases := []struct {
		name         string
		in           Input
		want         Outcome
		requesterMay bool
	}{
		{"person confirms own medium action", Input{Risk: RiskMedium, Requester: user(RoleMember)}, Approve, true},
		{"person confirms own high action", Input{Risk: RiskHigh, Requester: user(RoleMember)}, Approve, true},
		{"person's critical action needs a second approver", Input{Risk: RiskCritical, Requester: user(RoleOwner)}, Approve, false},
		{"viewer is denied", Input{Risk: RiskLow, Requester: user(RoleViewer)}, Deny, false},
		{"non-member is denied", Input{Risk: RiskLow, Requester: user("")}, Deny, false},
		{"unregistered risk is denied", Input{Risk: "", Requester: user(RoleOwner)}, Deny, false},

		{"supervised agent runs low-risk steps", Input{Risk: RiskLow, Requester: agentAs(RoleMember), Agent: sup}, Allow, false},
		{"supervised agent: medium needs approval", Input{Risk: RiskMedium, Requester: agentAs(RoleMember), Agent: sup, Tool: "slack:slack_post"}, Approve, true},
		{"supervised agent: high needs an approver role", Input{Risk: RiskHigh, Requester: agentAs(RoleMember), Agent: sup, Tool: "gmail:email_send"}, Approve, false},
		{"supervised agent: critical denied", Input{Risk: RiskCritical, Requester: agentAs(RoleOwner), Agent: sup}, Deny, false},
		{"agent without the tool grant is denied", Input{Risk: RiskMedium, Requester: agentAs(RoleOwner), Agent: sup, Tool: "jira:jira_issue_create"}, Deny, false},
		{"trusted agent runs medium steps", Input{Risk: RiskMedium, Requester: agentAs(RoleMember), Agent: &trusted, Tool: "slack:slack_post"}, Allow, false},
		{"observe agent can't act", Input{Risk: RiskMedium, Requester: agentAs(RoleOwner), Agent: &observe, Tool: "slack:slack_post"}, Deny, false},
		{"agent launched by a viewer is denied", Input{Risk: RiskLow, Requester: agentAs(RoleViewer), Agent: sup}, Deny, false},
		{"agent without a policy is denied", Input{Risk: RiskLow, Requester: agentAs(RoleOwner)}, Deny, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Decide(c.in)
			if d.Outcome != c.want {
				t.Fatalf("outcome = %s (%s), want %s", d.Outcome, d.Reason, c.want)
			}
			if d.RequesterMayApprove != c.requesterMay {
				t.Fatalf("requester_may_approve = %v, want %v", d.RequesterMayApprove, c.requesterMay)
			}
			if d.Reason == "" {
				t.Fatal("every decision must explain itself")
			}
			if d.Outcome == Approve && d.TTL <= 0 {
				t.Fatal("approvals must expire")
			}
		})
	}
}

func TestCriticalAllowIsNeverHonored(t *testing.T) {
	p := AgentPolicy{
		MaxRisk: RiskCritical, TTL: time.Hour, ApproverRoles: []string{RoleOwner},
		PerRisk: map[Risk]Outcome{RiskCritical: Allow},
	}
	if err := p.Validate(); !errors.Is(err, ErrCriticalAllow) {
		t.Fatalf("Validate() = %v, want ErrCriticalAllow", err)
	}
	// Even if such a policy reached Decide (e.g. edited in the database).
	d := Decide(Input{Risk: RiskCritical, Requester: Requester{Kind: KindAgent, Role: RoleOwner}, Agent: &p})
	if d.Outcome != Approve {
		t.Fatalf("outcome = %s, want approve", d.Outcome)
	}
}

func TestValidate(t *testing.T) {
	for _, name := range []string{PresetObserve, PresetSupervised, PresetTrusted} {
		p, err := Preset(name)
		if err != nil || p.Validate() != nil {
			t.Fatalf("preset %s invalid: %v / %v", name, err, p.Validate())
		}
	}
	base := *supervised(t)
	bad := []struct {
		name string
		mut  func(*AgentPolicy)
		want error
	}{
		{"unknown risk ceiling", func(p *AgentPolicy) { p.MaxRisk = "extreme" }, ErrInvalidRisk},
		{"unknown outcome", func(p *AgentPolicy) { p.PerRisk = map[Risk]Outcome{RiskLow: "maybe"} }, ErrInvalidOutcome},
		{"approval without approvers", func(p *AgentPolicy) { p.ApproverRoles = nil }, ErrNoApprovers},
		{"viewer as approver", func(p *AgentPolicy) { p.ApproverRoles = []string{RoleViewer} }, ErrInvalidRole},
		{"ttl too short", func(p *AgentPolicy) { p.TTL = time.Minute }, ErrInvalidTTL},
		{"unregistered tool", func(p *AgentPolicy) { p.ToolGrants = []string{"bank:wire_transfer"} }, ErrInvalidToolGrant},
	}
	for _, c := range bad {
		p := base
		p.PerRisk = map[Risk]Outcome{RiskLow: Allow, RiskMedium: Approve}
		c.mut(&p)
		if err := p.Validate(); !errors.Is(err, c.want) {
			t.Errorf("%s: Validate() = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestMayDecide(t *testing.T) {
	medium := Pending{Risk: RiskMedium, RequestedBy: "u1", ApproverRoles: []string{RoleOwner, RoleAdmin}, RequesterMayApprove: true}
	high := Pending{Risk: RiskHigh, RequestedBy: "u1", ApproverRoles: []string{RoleOwner, RoleAdmin}}
	own := Pending{Risk: RiskHigh, RequestedBy: "u1", RequesterMayApprove: true}
	critical := Pending{Risk: RiskCritical, RequestedBy: "u1", ApproverRoles: []string{RoleOwner, RoleAdmin}, RequesterMayApprove: true}

	cases := []struct {
		name string
		p    Pending
		user string
		role string
		want bool
	}{
		{"requester signs off medium", medium, "u1", RoleMember, true},
		{"other admin signs off medium", medium, "u2", RoleAdmin, true},
		{"other member can't", medium, "u2", RoleMember, false},
		{"member requester can't sign off high", high, "u1", RoleMember, false},
		{"admin requester can sign off high", high, "u1", RoleAdmin, true},
		{"only the author confirms their own action", own, "u2", RoleOwner, false},
		{"author confirms their own action", own, "u1", RoleMember, true},
		{"critical: never the requester", critical, "u1", RoleOwner, false},
		{"critical: another owner", critical, "u2", RoleOwner, true},
		{"viewer never decides", medium, "u1", RoleViewer, false},
	}
	for _, c := range cases {
		if got := MayDecide(c.p, c.user, c.role); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRegistry(t *testing.T) {
	if r, ok := ToolRisk("gmail", "email_send"); !ok || r != RiskHigh {
		t.Fatalf("email risk = %s, %v", r, ok)
	}
	if _, ok := ToolRisk("bank", "wire_transfer"); ok {
		t.Fatal("unregistered tool must not have a risk")
	}
	if Elevate(RiskMedium, "confidential") != RiskHigh || Elevate(RiskHigh, "restricted") != RiskHigh || Elevate(RiskMedium, "internal") != RiskMedium {
		t.Fatal("sensitivity elevation wrong")
	}
	if r, ok := RuntimeRisk("DigestPublisher"); !ok || r != RiskMedium {
		t.Fatal("publishing into the knowledge base is medium risk")
	}
}
