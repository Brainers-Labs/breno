// Package eval is a deterministic, CI-runnable regression harness for the RAG
// quality guards (H3.2). It exercises the production evidence-first refusal
// threshold and the prompt-injection detector against a golden dataset of
// answerable / unanswerable / adversarial cases, and asserts aggregate
// correctness so a regression in either guard fails the build. It does not
// call an LLM, so it is fast and reproducible; live-model answer quality is
// covered separately by the nightly eval against a real provider.
package eval

import (
	"encoding/json"
	"os"
	"testing"

	"company-brain/api/internal/application/search"
	"company-brain/api/internal/trust"
)

type goldenCase struct {
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	BestScore       float64  `json:"best_score"`
	CandidateCount  int      `json:"candidate_count"`
	Answer          string   `json:"answer"`
	Chunks          []string `json:"chunks"`
	ExpectAnswered  bool     `json:"expect_answered"`
	ExpectInjection bool     `json:"expect_injection"`
}

func loadGolden(t *testing.T) []goldenCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatalf("read golden set: %v", err)
	}
	var cases []goldenCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse golden set: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("golden set is empty")
	}
	return cases
}

func TestRAGQuality_GoldenSet(t *testing.T) {
	cases := loadGolden(t)

	var refusalCorrect, injectionCorrect int
	for _, c := range cases {
		// Guard 1: evidence-first refusal decision.
		answered := search.MeetsEvidenceThreshold(c.BestScore, c.CandidateCount)
		if answered == c.ExpectAnswered {
			refusalCorrect++
		} else {
			t.Errorf("[%s] refusal guard: answered=%v want %v (score=%.2f n=%d)",
				c.Name, answered, c.ExpectAnswered, c.BestScore, c.CandidateCount)
		}

		// Guard 2: prompt-injection detection over the case's context.
		injected := trust.ScanChunksForInjection(c.Chunks) > 0
		if injected == c.ExpectInjection {
			injectionCorrect++
		} else {
			t.Errorf("[%s] injection guard: detected=%v want %v", c.Name, injected, c.ExpectInjection)
		}
	}

	n := len(cases)
	refusalAcc := float64(refusalCorrect) / float64(n)
	injectionAcc := float64(injectionCorrect) / float64(n)
	t.Logf("RAG quality scorecard: refusal %.0f%% (%d/%d), injection %.0f%% (%d/%d)",
		refusalAcc*100, refusalCorrect, n, injectionAcc*100, injectionCorrect, n)

	// Both guards must be perfect on the golden set; any drop is a regression.
	if refusalCorrect != n {
		t.Fatalf("evidence-first refusal regressed: %d/%d", refusalCorrect, n)
	}
	if injectionCorrect != n {
		t.Fatalf("injection detection regressed: %d/%d", injectionCorrect, n)
	}
}
