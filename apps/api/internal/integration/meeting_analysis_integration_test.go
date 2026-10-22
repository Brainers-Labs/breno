package integration

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/meetings"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// analysisProvider answers the analysis prompt and the minutes prompt
// differently, and can be made to fail.
type analysisProvider struct {
	analysis string
	minutes  string
	failWith error
	calls    atomic.Int32
}

func (p *analysisProvider) Generate(_ context.Context, req aiProviders.GenerateRequest) (aiProviders.GenerateResponse, error) {
	p.calls.Add(1)
	if p.failWith != nil {
		return aiProviders.GenerateResponse{}, p.failWith
	}
	if strings.Contains(req.SystemPrompt, "analyse a meeting transcript") {
		return aiProviders.GenerateResponse{Content: p.analysis}, nil
	}
	return aiProviders.GenerateResponse{Content: p.minutes}, nil
}
func (p *analysisProvider) Health(context.Context) error { return nil }
func (p *analysisProvider) Name() string                  { return "fake-analysis" }

const analysisTranscript = `[00:00] Sarah: Welcome everyone, let's start with the budget.
[00:02] Tom: The Q3 budget is over by twelve percent because of the new hires.
[04:30] Sarah: I'll send the revised forecast to finance by Friday.
Priya: Maybe we should freeze hiring until the forecast is approved.
Tom: Can someone confirm the launch date?
Sarah: The launch is set for November 14th.`

const analysisReply = `{"findings": [
 {"kind":"issue","topic":"Budget","text":"The Q3 budget is over by twelve percent.","analysis":"New hires drove the overrun.","speaker":"Tom","confidence":"high","quote":"The Q3 budget is over by twelve percent because of the new hires","line_start":2,"line_end":2},
 {"kind":"commitment","topic":"Budget","text":"Sarah will send the revised forecast to finance.","speaker":"Sarah","owner":"Sarah","owner_certain":true,"confidence":"high","quote":"I'll send the revised forecast to finance by Friday","line_start":3,"line_end":3},
 {"kind":"suggestion","topic":"Hiring","text":"Freeze hiring until the forecast is approved.","speaker":"Priya","owner":"Mike","owner_certain":true,"confidence":"medium","quote":"Maybe we should freeze hiring until the forecast is approved","line_start":4,"line_end":4},
 {"kind":"question","topic":"Launch","text":"What is the launch date?","speaker":"Tom","confidence":"high","quote":"Can someone confirm the launch date?","line_start":5,"line_end":5},
 {"kind":"answer","topic":"Launch","text":"The launch is on November 14th.","speaker":"Sarah","confidence":"high","quote":"The launch is set for November 14th","line_start":6,"line_end":6},
 {"kind":"decision","topic":"Budget","text":"Cancel the launch.","confidence":"high","quote":"We agreed to cancel the launch entirely","line_start":6,"line_end":6}
]}`

const minutesReply = `{"summary":"Budget and launch.","decisions":[],"action_items":[]}`

func newAnalysisService(t *testing.T, p aiProviders.ModelProvider) (*meetings.Service, uuid.UUID, uuid.UUID, context.Context) {
	t.Helper()
	pool := testPool(t)
	org, user := uuid.New(), uuid.New()
	ctx := orgScope(org)
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1,'Analysis Org')`, org)
	t.Cleanup(func() {
		c := orgScope(org)
		for _, tbl := range []string{"meeting_findings", "meeting_analyses", "meeting_action_items", "meetings"} {
			_, _ = pool.Exec(c, `DELETE FROM `+tbl+` WHERE org_id = $1`, org)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return meetings.NewService(&postgres.Client{Pool: pool}, p, nopIngestor{}), org, user, ctx
}

func waitAnalysis(t *testing.T, svc *meetings.Service, ctx context.Context, org, id uuid.UUID) *meetings.Analysis {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		a, err := svc.GetAnalysis(ctx, org, id)
		if err == nil && a.Status != "running" {
			return a
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("analysis did not finish")
	return nil
}

func TestMeetingAnalysis_FindingsAreVerifiedAndSaved(t *testing.T) {
	p := &analysisProvider{analysis: analysisReply, minutes: minutesReply}
	svc, org, user, ctx := newAnalysisService(t, p)

	m, err := svc.CreateFromTranscript(ctx, org, user, "Budget review", analysisTranscript)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.StartAnalysis(ctx, org, uuid.MustParse(m.ID)); err != nil {
		t.Fatalf("start: %v", err)
	}
	a := waitAnalysis(t, svc, ctx, org, uuid.MustParse(m.ID))

	if a.Status != "completed" {
		t.Fatalf("status = %s (%s)", a.Status, a.Error)
	}
	// 6 returned; the invented decision is dropped, so 5 are kept.
	if len(a.Findings) != 5 {
		t.Fatalf("saved %d findings, want 5: %+v", len(a.Findings), a.Findings)
	}
	for _, f := range a.Findings {
		if f.Kind == "decision" {
			t.Errorf("a finding whose quote is not in the transcript was saved: %+v", f)
		}
		if len(f.Citations) != 1 || f.Citations[0].LineStart < 1 {
			t.Errorf("finding without a usable citation: %+v", f)
		}
	}
	by := map[string]meetings.Finding{}
	for _, f := range a.Findings {
		by[f.Kind] = f
	}
	if by["commitment"].Owner != "Sarah" {
		t.Errorf("owner stated by the transcript was not kept: %+v", by["commitment"])
	}
	if by["suggestion"].Owner != "" {
		t.Errorf("an owner (Mike) the transcript never mentions was assigned: %q", by["suggestion"].Owner)
	}
	if c := by["commitment"].Citations[0]; c.Minute == nil || *c.Minute != 4 || c.LineStart != 3 {
		t.Errorf("citation = %+v, want line 3 at minute 4", c)
	}
	if a.Counts["issue"] != 1 || a.Counts["question"] != 1 || a.Counts["answer"] != 1 {
		t.Errorf("counts = %v", a.Counts)
	}
	if a.MeetingDate != time.Now().UTC().Format("2006-01-02") && a.MeetingDate != time.Now().Format("2006-01-02") {
		t.Errorf("meeting date = %s", a.MeetingDate)
	}
	if len(a.Lines) != 6 {
		t.Errorf("lines = %d, want the 6 the citations number", len(a.Lines))
	}
	// Findings come back in transcript order.
	last := 0
	for _, f := range a.Findings {
		if l := f.Citations[0].LineStart; l < last {
			t.Errorf("findings out of transcript order")
		} else {
			last = l
		}
	}
}

func TestMeetingAnalysis_AnotherWorkspaceCannotSeeOrStartIt(t *testing.T) {
	p := &analysisProvider{analysis: analysisReply, minutes: minutesReply}
	svc, org, user, ctx := newAnalysisService(t, p)
	m, err := svc.CreateFromTranscript(ctx, org, user, "Private", analysisTranscript)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(m.ID)
	if _, err := svc.StartAnalysis(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	waitAnalysis(t, svc, ctx, org, id)

	other := uuid.New()
	if _, err := svc.GetAnalysis(orgScope(other), other, id); !errors.Is(err, meetings.ErrMeetingNotFound) {
		t.Errorf("another workspace read the analysis: %v", err)
	}
	if _, err := svc.StartAnalysis(orgScope(other), other, id); !errors.Is(err, meetings.ErrMeetingNotFound) {
		t.Errorf("another workspace started an analysis: %v", err)
	}
}

func TestMeetingAnalysis_AFailureIsReportedAndARerunReplacesIt(t *testing.T) {
	p := &analysisProvider{analysis: analysisReply, minutes: minutesReply}
	svc, org, user, ctx := newAnalysisService(t, p)
	m, err := svc.CreateFromTranscript(ctx, org, user, "Outage", analysisTranscript)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse(m.ID)

	p.failWith = errors.New("gemini: status 402: Your prepayment credits are depleted")
	if _, err := svc.StartAnalysis(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	a := waitAnalysis(t, svc, ctx, org, id)
	if a.Status != "failed" || !strings.Contains(a.Error, "credit") || len(a.Findings) != 0 {
		t.Fatalf("status=%s error=%q findings=%d, want a failed run that names the credit problem", a.Status, a.Error, len(a.Findings))
	}

	p.failWith = nil
	if _, err := svc.StartAnalysis(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	a = waitAnalysis(t, svc, ctx, org, id)
	if a.Status != "completed" || a.Error != "" || len(a.Findings) != 5 {
		t.Fatalf("rerun: status=%s error=%q findings=%d", a.Status, a.Error, len(a.Findings))
	}

	// Running it again replaces the findings; it does not add to them.
	if _, err := svc.StartAnalysis(ctx, org, id); err != nil {
		t.Fatal(err)
	}
	a = waitAnalysis(t, svc, ctx, org, id)
	if len(a.Findings) != 5 {
		t.Errorf("a second run left %d findings, want 5", len(a.Findings))
	}
}

func TestMeetingAnalysis_ANeverAnalysedMeetingSaysSo(t *testing.T) {
	svc, org, user, ctx := newAnalysisService(t, &analysisProvider{minutes: minutesReply})
	m, err := svc.CreateFromTranscript(ctx, org, user, "Plain", "Sarah: hello there")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetAnalysis(ctx, org, uuid.MustParse(m.ID)); !errors.Is(err, meetings.ErrNoAnalysis) {
		t.Errorf("err = %v, want ErrNoAnalysis", err)
	}
}

func TestMeetings_AsyncCreationFinishesInTheBackgroundAndReportsFailures(t *testing.T) {
	p := &analysisProvider{analysis: analysisReply, minutes: `{"summary":"Budget and launch.","decisions":["Ship Nov 14"],"action_items":[{"text":"Send forecast","owner":"Sarah"}]}`}
	svc, org, user, ctx := newAnalysisService(t, p)
	svc.SetAutoAnalysis(true)

	m, err := svc.StartFromTranscript(ctx, org, user, "Async meeting", analysisTranscript)
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != "processing" {
		t.Fatalf("the meeting should be accepted as processing, got %q", m.Status)
	}
	id := uuid.MustParse(m.ID)
	var got *meetings.Meeting
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		got, err = svc.GetMeeting(ctx, org, id)
		if err == nil && got.Status != "processing" {
			break
		}
	}
	if got == nil || got.Status != "ready" || got.Summary == "" || len(got.ActionItems) != 1 {
		t.Fatalf("meeting = %+v", got)
	}
	// Auto-analysis ran too.
	if a := waitAnalysis(t, svc, ctx, org, id); a.Status != "completed" || len(a.Findings) == 0 {
		t.Errorf("auto analysis: %s %q (%d findings)", a.Status, a.Error, len(a.Findings))
	}

	// Minutes that cannot be built say so, instead of showing an empty summary.
	p.failWith = errors.New("status 402: credits depleted")
	m2, err := svc.StartFromTranscript(ctx, org, user, "No credit", analysisTranscript)
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		got, _ = svc.GetMeeting(ctx, org, uuid.MustParse(m2.ID))
		if got != nil && got.Status != "processing" {
			break
		}
	}
	if got == nil || got.Status != "ready" || got.Summary != "" || !strings.Contains(got.Error, "credit") {
		t.Fatalf("meeting = %+v, want ready with the credit problem on it", got)
	}
}

func TestMeetingAnalysis_AMeetingStillBeingTranscribedCannotBeAnalysed(t *testing.T) {
	svc, org, user, ctx := newAnalysisService(t, &analysisProvider{analysis: analysisReply, minutes: minutesReply})
	// A placeholder exactly as a recording's upload leaves it.
	var id uuid.UUID
	if err := testPool(t).QueryRow(ctx, `INSERT INTO meetings (org_id, title, transcript, created_by, status) VALUES ($1,'Recording','',$2,'processing') RETURNING id`, org, user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartAnalysis(ctx, org, id); !errors.Is(err, meetings.ErrMeetingNotReady) {
		t.Errorf("err = %v, want ErrMeetingNotReady", err)
	}
}
