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
		plans: map[string]string{"org1": "solo"},
	})
	if !s.IsEnabled(context.Background(), "org1", "ga") {
		t.Error("a flag without a min plan must stay on for a solo workspace")
	}
}

func TestIsEnabled_MinPlanGates(t *testing.T) {
	flags := mapStore{"org_only|": {enabled: true, pct: 100, minPlan: "organization"}}
	s := NewServiceWithStore(planStore{
		flags: flags,
		plans: map[string]string{
			"s": "solo",
			"t": "team",
			"o": "organization",
			"e": "enterprise",
		},
	})
	for org, want := range map[string]bool{"s": false, "t": false, "o": true, "e": true} {
		if got := s.IsEnabled(context.Background(), org, "org_only"); got != want {
			t.Errorf("org_only for %s = %v, want %v", org, got, want)
		}
	}
}

// "team" means paid: it excludes Solo and admits every plan above it.
func TestIsEnabled_TeamMinPlanAdmitsPaidTiers(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"paid|": {enabled: true, pct: 100, minPlan: "team"}},
		plans: map[string]string{"s": "solo", "t": "team", "o": "organization"},
	})
	if s.IsEnabled(context.Background(), "s", "paid") {
		t.Error("solo must not reach a team-gated feature")
	}
	for _, org := range []string{"t", "o"} {
		if !s.IsEnabled(context.Background(), org, "paid") {
			t.Errorf("%s should reach a team-gated feature", org)
		}
	}
}

// Pre-075 plan names are not on the ladder and must never unlock a gated
// feature.
func TestIsEnabled_LegacyPlanNamesFailClosed(t *testing.T) {
	s := NewServiceWithStore(planStore{
		flags: mapStore{"paid|": {enabled: true, pct: 100, minPlan: "team"}},
		plans: map[string]string{"legacy": "pro"},
	})
	if s.IsEnabled(context.Background(), "legacy", "paid") {
		t.Error("unknown plan must fail closed")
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
