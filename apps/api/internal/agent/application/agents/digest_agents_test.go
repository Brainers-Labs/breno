package agents

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"company-brain/api/internal/agent/domain"

	"github.com/google/uuid"
)

func digestTask(inputs map[string]interface{}) *domain.Task {
	raw, _ := json.Marshal(inputs)
	return &domain.Task{ID: uuid.New(), OrgID: uuid.New(), Goal: "digest test", Inputs: raw}
}

// Degradation is honest: an outage or an unparseable reply produces
// verdict "degraded" with a reason — the fact the HumanApproval gate shows
// whoever decides the digest's publication — never "pass".
func TestDigestCritic_DegradationIsHonest(t *testing.T) {
	c := NewDigestCriticAgent(&fakeProvider{err: errors.New("provider down")})
	res, err := c.Execute(context.Background(), digestTask(map[string]interface{}{
		"research_findings": `{"documents_added_7d": 5}`, "write_digest": "# Weekly",
	}))
	if err != nil || res.Status != domain.StatusSucceeded {
		t.Fatalf("critic on outage: %v %v", res, err)
	}
	var out struct {
		Verdict string `json:"verdict"`
		Reason  string `json:"reason"`
	}
	if err := json.Unmarshal(res.Outputs, &out); err != nil {
		t.Fatalf("outputs: %v %s", err, res.Outputs)
	}
	if out.Verdict != "degraded" || !strings.Contains(out.Reason, "provider down") {
		t.Errorf("outage verdict: %s %q", out.Verdict, out.Reason)
	}

	p := &fakeProvider{content: "this is not json"}
	c = NewDigestCriticAgent(p)
	res, err = c.Execute(context.Background(), digestTask(map[string]interface{}{
		"research_findings": `{}`, "write_digest": "# Weekly",
	}))
	if err != nil || res.Status != domain.StatusSucceeded {
		t.Fatalf("critic on garbage reply: %v %v", res, err)
	}
	if err := json.Unmarshal(res.Outputs, &out); err != nil {
		t.Fatalf("outputs: %v %s", err, res.Outputs)
	}
	if out.Verdict != "degraded" || !strings.Contains(out.Reason, "verification JSON") {
		t.Errorf("garbage-reply verdict: %s %q", out.Verdict, out.Reason)
	}
}

// A working critic still gates: a real violation fails the step and stops
// the run before approval; a genuine pass stamps "pass".
func TestDigestCritic_FailClosedAndPass(t *testing.T) {
	c := NewDigestCriticAgent(&fakeProvider{content: `{"pass": false, "critique": "invented the number 42"}`})
	res, err := c.Execute(context.Background(), digestTask(map[string]interface{}{
		"research_findings": `{}`, "write_digest": "# Weekly",
	}))
	if err != nil || res.Status != domain.StatusFailed {
		t.Fatalf("violating digest: %v %v", res, err)
	}
	if !strings.Contains(res.ErrorMsg, "invented") {
		t.Errorf("failure reason: %q", res.ErrorMsg)
	}

	c = NewDigestCriticAgent(&fakeProvider{content: `{"pass": true, "critique": ""}`})
	res, err = c.Execute(context.Background(), digestTask(map[string]interface{}{
		"research_findings": `{}`, "write_digest": "# Weekly",
	}))
	if err != nil || res.Status != domain.StatusSucceeded {
		t.Fatalf("clean digest: %v %v", res, err)
	}
	var out struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal(res.Outputs, &out); err != nil {
		t.Fatalf("outputs: %v %s", err, res.Outputs)
	}
	if out.Verdict != "pass" {
		t.Errorf("clean verdict: %s", out.Verdict)
	}
}

// The writer fails honestly on a provider outage instead of publishing a
// pretend digest.
func TestDigestWriter_ProviderErrorFails(t *testing.T) {
	w := NewDigestWriterAgent(&fakeProvider{err: errors.New("provider down")})
	res, err := w.Execute(context.Background(), digestTask(map[string]interface{}{
		"research_findings": `{"documents_added_7d": 5}`,
	}))
	if err == nil {
		t.Errorf("provider outage succeeded: %v", res)
	} else if !strings.Contains(err.Error(), "provider down") {
		t.Errorf("outage error: %v", err)
	}
}
