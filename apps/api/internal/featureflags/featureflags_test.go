package featureflags

import (
	"context"
	"testing"
)

type mapStore map[string]struct {
	enabled bool
	pct     int
}

func (m mapStore) lookup(ctx context.Context, orgID, flagKey string) (bool, int, bool) {
	key := flagKey + "|" + orgID
	if v, ok := m[key]; ok {
		return v.enabled, v.pct, true
	}
	return false, 0, false
}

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
