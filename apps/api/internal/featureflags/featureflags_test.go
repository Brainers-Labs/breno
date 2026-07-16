package featureflags

import (
	"context"
	"testing"
)

type mapStore map[string]flag

func (m mapStore) lookup(ctx context.Context, orgID, flagKey string) (flag, bool) {
	key := flagKey + "|" + orgID
	if v, ok := m[key]; ok {
		return v, true
	}
	return flag{}, false
}

// orgPlan reports no plan by default; plan-gated tests use planStore.
func (m mapStore) orgPlan(ctx context.Context, orgID string) string { return "" }

// planStore pairs flags with a per-org plan.
type planStore struct {
	flags mapStore
	plans map[string]string
}

func (p planStore) lookup(ctx context.Context, orgID, flagKey string) (flag, bool) {
	return p.flags.lookup(ctx, orgID, flagKey)
}
func (p planStore) orgPlan(ctx context.Context, orgID string) string { return p.plans[orgID] }

func TestIsEnabled_UnknownFlagFailsClosed(t *testing.T) {
	s := NewServiceWithStore(mapStore{})
	if s.IsEnabled(context.Background(), "org1", "missing") {
		t.Error("unknown flag must be off")
	}
}

func TestIsEnabled_OrgOverridesGlobal(t *testing.T) {
	s := NewServiceWithStore(mapStore{
		"beta|":     {enabled: false, pct: 100}, // global default off
		"beta|org1": {enabled: true, pct: 100},  // org override on
	})
	if !s.IsEnabled(context.Background(), "org1", "beta") {
		t.Error("org override should enable the flag")
	}
	if s.IsEnabled(context.Background(), "org2", "beta") {
		t.Error("org without override should fall to the global default (off)")
	}
}

func TestIsEnabled_GlobalDefault(t *testing.T) {
	s := NewServiceWithStore(mapStore{"ga|": {enabled: true, pct: 100}})
	if !s.IsEnabled(context.Background(), "any-org", "ga") {
		t.Error("global-enabled flag should be on for all orgs")
	}
}

// A flag with no minimum plan is unaffected by the org's plan — every flag
// that existed before plan gates keeps its behaviour.
func TestIsEnabled_NoMinPlanIgnoresPlan(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"ga|": {enabled: true, pct: 100}},
		plans: map[string]string{"org1": "free"},
	})
	if !s.IsEnabled(context.Background(), "org1", "ga") {
		t.Error("a flag without a min plan must stay on for a free org")
	}
}

func TestIsEnabled_MinPlanGates(t *testing.T) {
	flags := mapStore{"pro_only|": {enabled: true, pct: 100, minPlan: "pro"}}
	s := NewServiceWithStore(planStore{
		flags: flags,
		plans: map[string]string{
			"free-org":  "free",
			"basic-org": "basic",
			"pro-org":   "pro",
		},
	})
	for org, want := range map[string]bool{
		"free-org":  false,
		"basic-org": false,
		"pro-org":   true,
	} {
		if got := s.IsEnabled(context.Background(), org, "pro_only"); got != want {
			t.Errorf("pro_only for %s = %v, want %v", org, got, want)
		}
	}
}

// "basic" means paid: it excludes the personal free tier but admits both paid
// tiers across editions.
func TestIsEnabled_BasicMinPlanAdmitsPaidTiers(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"paid|": {enabled: true, pct: 100, minPlan: "basic"}},
		plans: map[string]string{"f": "free", "b": "basic", "p": "pro"},
	})
	if s.IsEnabled(context.Background(), "f", "paid") {
		t.Error("free must not reach a basic-gated feature")
	}
	for _, org := range []string{"b", "p"} {
		if !s.IsEnabled(context.Background(), org, "paid") {
			t.Errorf("%s should reach a basic-gated feature", org)
		}
	}
}

// A feature sold with a plan must not switch on because the plan could not be
// read.
func TestIsEnabled_UnknownPlanFailsClosed(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"pro_only|": {enabled: true, pct: 100, minPlan: "pro"}},
		plans: map[string]string{}, // org has no readable plan
	})
	if s.IsEnabled(context.Background(), "ghost-org", "pro_only") {
		t.Error("an unreadable plan must fail closed on a plan-gated flag")
	}
}

func TestIsEnabled_UnknownMinPlanFailsClosed(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"weird|": {enabled: true, pct: 100, minPlan: "platinum"}},
		plans: map[string]string{"org1": "pro"},
	})
	if s.IsEnabled(context.Background(), "org1", "weird") {
		t.Error("an unrecognised min_plan must fail closed")
	}
}

// A disabled flag stays off regardless of plan.
func TestIsEnabled_DisabledFlagStaysOffOnProPlan(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"off|": {enabled: false, pct: 100, minPlan: "free"}},
		plans: map[string]string{"org1": "pro"},
	})
	if s.IsEnabled(context.Background(), "org1", "off") {
		t.Error("a disabled flag must stay off even for pro")
	}
}

func TestRollout_DeterministicAndBounded(t *testing.T) {
	// 0% is off for everyone, 100% on for everyone, and a partial rollout is
	// stable per org and lands somewhere in between across many orgs.
	if inRollout("o", "f", 0) {
		t.Error("0% rollout must exclude everyone")
	}
	if !inRollout("o", "f", 100) {
		t.Error("100% rollout must include everyone")
	}
	first := inRollout("org-x", "flag-y", 50)
	if first != inRollout("org-x", "flag-y", 50) {
		t.Error("rollout membership must be stable for the same org+flag")
	}

	in := 0
	const n = 1000
	for i := 0; i < n; i++ {
		if inRollout(string(rune(i))+"-org", "f", 30) {
			in++
		}
	}
	// ~30% expected; allow a wide band for the small hash space.
	if in < n*15/100 || in > n*45/100 {
		t.Errorf("30%% rollout landed at %d/%d, outside a reasonable band", in, n)
	}
}
