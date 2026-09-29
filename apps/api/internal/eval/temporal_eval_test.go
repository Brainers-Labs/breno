package eval

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/contextengine"
	memDomain "company-brain/api/internal/intelligence/memory/domain"

	"github.com/google/uuid"
)

// The temporal/decision eval (Phase 3 acceptance): for "what was true then",
// "what changed since" and "why did we decide" questions, the context packet
// must carry the supporting fact or decision and must not carry the one
// that would make the answer wrong (e.g. today's policy for a March
// question). Deterministic — no model — so it runs in CI.

type temporalGolden struct {
	Now   string `json:"now"`
	Facts []struct {
		Key        string `json:"key"`
		Text       string `json:"text"`
		ValidFrom  string `json:"valid_from"`
		ValidUntil string `json:"valid_until"`
	} `json:"facts"`
	Decisions []struct {
		Name      string   `json:"name"`
		Rationale string   `json:"rationale"`
		DecidedAt string   `json:"decided_at"`
		Rejected  []string `json:"rejected"`
	} `json:"decisions"`
	Cases []struct {
		Q      string   `json:"q"`
		Intent string   `json:"intent"`
		Expect []string `json:"expect"`
		Forbid []string `json:"forbid"`
	} `json:"cases"`
}

type goldenSources struct {
	recs      []*memDomain.MemoryRecord
	decisions []*memDomain.DecisionMemory
}

func (g goldenSources) Recall(_ context.Context, _ uuid.UUID, q string) []*memDomain.MemoryRecord {
	lq := strings.ToLower(q)
	var out []*memDomain.MemoryRecord
	for _, r := range g.recs {
		for _, w := range strings.Fields(strings.ToLower(memDomain.BaseKey(r.Key) + " " + contextengine.FactText(r.Value))) {
			w = strings.Trim(w, `"{}:,.%`)
			if len(w) > 3 && strings.Contains(lq, w) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}
func (g goldenSources) ListValidAt(_ context.Context, _ uuid.UUID, t time.Time, _ int) ([]*memDomain.MemoryRecord, error) {
	var out []*memDomain.MemoryRecord
	for _, r := range g.recs {
		if r.ValidAt(t) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (g goldenSources) ListChangedSince(_ context.Context, _ uuid.UUID, s time.Time, _ int) ([]*memDomain.MemoryRecord, error) {
	var out []*memDomain.MemoryRecord
	for _, r := range g.recs {
		if !r.ValidFrom.Before(s) || (r.ValidUntil != nil && !r.ValidUntil.Before(s)) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (g goldenSources) ListDecisions(context.Context, uuid.UUID) ([]*memDomain.DecisionMemory, error) {
	return g.decisions, nil
}

func mustDay(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func loadTemporal(t *testing.T) (temporalGolden, goldenSources) {
	t.Helper()
	raw, err := os.ReadFile("testdata/temporal_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g temporalGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	var src goldenSources
	byKey := map[string]*memDomain.MemoryRecord{}
	for _, f := range g.Facts {
		val, _ := json.Marshal(map[string]string{"text": f.Text})
		r := &memDomain.MemoryRecord{ID: uuid.New(), Key: f.Key, Value: val, Status: memDomain.StatusObserved, ValidFrom: mustDay(t, f.ValidFrom), Layer: memDomain.LayerLongTerm}
		if f.ValidUntil != "" {
			u := mustDay(t, f.ValidUntil)
			r.ValidUntil, r.Status = &u, memDomain.StatusSuperseded
			r.Key = f.Key + "@" + r.ID.String()
		}
		if prev, ok := byKey[f.Key]; ok && prev.ValidUntil != nil {
			r.Supersedes, prev.SupersededBy = &prev.ID, &r.ID
		}
		byKey[f.Key] = r
		src.recs = append(src.recs, r)
	}
	for _, d := range g.Decisions {
		dm := &memDomain.DecisionMemory{ID: uuid.New(), DecisionName: d.Name, Rationale: d.Rationale, DecidedAt: mustDay(t, d.DecidedAt), Status: "active", SourceType: "user"}
		for _, r := range d.Rejected {
			dm.RejectedAlternatives = append(dm.RejectedAlternatives, memDomain.DecisionAlternative{Name: r})
		}
		src.decisions = append(src.decisions, dm)
	}
	return g, src
}

func TestTemporalAndDecisionEval(t *testing.T) {
	g, src := loadTemporal(t)
	now, _ := time.Parse(time.RFC3339, g.Now)
	b := contextengine.NewBuilder(src)
	b.SetClock(func() time.Time { return now })

	supported := 0
	for _, c := range g.Cases {
		p := b.Build(context.Background(), uuid.New(), c.Q)
		ok := true
		if string(p.Intent.Kind) != c.Intent {
			t.Errorf("[%s] intent %s, want %s", c.Q, p.Intent.Kind, c.Intent)
			ok = false
		}
		// Later versions are rendered as "NOT true at the time"; judge the
		// part of the context the answer must come from.
		out := contextengine.Render(p, 0)
		answerPart := out
		if i := strings.Index(out, "Later versions (NOT true"); i >= 0 {
			answerPart = out[:i]
		}
		for _, e := range c.Expect {
			if !strings.Contains(answerPart, e) {
				t.Errorf("[%s] context lacks %q:\n%s", c.Q, e, out)
				ok = false
			}
		}
		for _, f := range c.Forbid {
			if strings.Contains(strings.ToLower(answerPart), strings.ToLower(f)) {
				t.Errorf("[%s] context wrongly offers %q as the answer:\n%s", c.Q, f, out)
				ok = false
			}
		}
		if ok {
			supported++
		}
	}
	rate := float64(supported) / float64(len(g.Cases))
	t.Logf("temporal/decision eval: %d/%d cases supported (%.0f%%)", supported, len(g.Cases), rate*100)
	if rate < 1 {
		t.Fatalf("evidence-supported rate %.2f < 1.00", rate)
	}
}
