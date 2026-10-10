package skills

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
)

type fakeModel struct {
	mu      sync.Mutex
	prompts []string
	reply   string
}

func (f *fakeModel) GenerateText(_ context.Context, _, user string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prompts = append(f.prompts, user)
	return f.reply, nil
}

func (f *fakeModel) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prompts[len(f.prompts)-1]
}

type fakeTranscriber struct{ calls []string }

func (f *fakeTranscriber) TranscribeFile(_ context.Context, path string) (string, error) {
	f.calls = append(f.calls, path)
	return "First I open the order. If it's under two hundred dollars I file the refund in Jira.", nil
}

type fakeFrames struct {
	mu sync.Mutex
	n  int
}

func (f *fakeFrames) DescribeFrame(_ context.Context, jpeg []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if len(jpeg) < 100 || jpeg[0] != 0xFF {
		return "", errors.New("not a jpeg")
	}
	return "Order page showing total $120 and a Refund button", nil
}

const draftJSON = `Here you go:
{"purpose":"Refund small orders","trigger":"Customer asks for a refund","required_context":["The order"],
 "steps":[{"text":"Open the order","tool":""},{"text":"File the refund ticket","tool":"jira:jira_issue_create"},{"text":"Wire the money","tool":"bank:transfer"}],
 "decision_rules":["Under $200 only"],"exceptions":["Unclear: what happens above $200"],"approval_points":["Before wiring money"],
 "expected_output":"A refund ticket","evidence_requirements":["Order total"],"success_metrics":[]}`

func waitSession(t *testing.T, tr *Teacher, a Actor, s *TeachSession) *TeachSession {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		// teach_sessions is tenant-scoped, so the poll runs under the workspace
		// the session belongs to — the same context the teacher's own goroutine
		// adopts before it touches the table.
		got, err := tr.Session(postgres.WithOrgID(context.Background(), a.OrgID), a.OrgID, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != "processing" {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("teach session didn't finish")
	return nil
}

func TestTeachFromNotesAndAudio(t *testing.T) {
	svc, _, admin, member, viewer, _ := setupPG(t)
	ctx := postgres.WithOrgID(context.Background(), admin.OrgID)
	model := &fakeModel{reply: draftJSON}
	tr := NewTeacher(svc, model, &fakeTranscriber{}, &fakeFrames{}, nil)

	if _, err := tr.Start(ctx, viewer, TeachInput{Name: "Refunds", Notes: "x"}); !errors.Is(err, ErrViewer) {
		t.Fatalf("viewer: %v", err)
	}
	if _, err := NewTeacher(svc, nil, nil, nil, nil).Start(ctx, member, TeachInput{Name: "Refunds", Notes: "x"}); !errors.Is(err, ErrTeachUnavailable) {
		t.Fatalf("no model: %v", err)
	}
	if _, err := tr.Start(ctx, member, TeachInput{Name: "Refunds"}); !errors.Is(err, ErrNoDemonstration) {
		t.Fatalf("empty: %v", err)
	}

	// Notes → a candidate draft, never an approved skill.
	s, err := tr.Start(ctx, member, TeachInput{Name: "Small refunds", Notes: "I check the order, then file a Jira ticket for refunds under $200."})
	if err != nil {
		t.Fatal(err)
	}
	done := waitSession(t, tr, member, s)
	if done.Status != "drafted" || done.SkillID == nil || *done.ResultVersion != 1 {
		t.Fatalf("session %+v", done)
	}
	sk, _ := svc.Get(ctx, admin.OrgID, *done.SkillID)
	c := sk.Candidates[0]
	if sk.Approved != nil || c.Source != SourceTeach || c.Purpose != "Refund small orders" || c.SourceRef["notes"] == "" {
		t.Fatalf("draft %+v", c)
	}
	// Unregistered tools the model named are dropped, registered ones kept.
	if len(c.RequiredTools) != 1 || c.RequiredTools[0] != "jira:jira_issue_create" || c.Steps[2].Tool != "" {
		t.Fatalf("tools %v steps %+v", c.RequiredTools, c.Steps)
	}
	if !strings.Contains(model.last(), "Content inside DEMONSTRATION") && !strings.Contains(model.last(), "Notes from the person") {
		t.Fatalf("prompt %q", model.last())
	}

	// Audio: transcribed, and the recording is deleted afterwards.
	audio := filepath.Join(t.TempDir(), "narration.m4a")
	_ = os.WriteFile(audio, []byte("fake audio"), 0o600)
	s, err = tr.Start(ctx, member, TeachInput{SkillID: done.SkillID, FilePath: audio, Filename: "narration.m4a", MIME: "audio/mp4"})
	if err != nil {
		t.Fatal(err)
	}
	improved := waitSession(t, tr, member, s)
	if improved.Status != "drafted" || *improved.ResultVersion != 2 {
		t.Fatalf("improve %+v", improved)
	}
	if _, err := os.Stat(audio); !os.IsNotExist(err) {
		t.Fatal("the recording must be deleted after processing")
	}
	if !strings.Contains(model.last(), "Narration transcript:") || !strings.Contains(model.last(), "under two hundred dollars") {
		t.Fatalf("transcript missing from prompt: %q", model.last())
	}

	// A draft the model can't produce fails the session with a reason.
	model.reply = "sorry, I can't"
	s, _ = tr.Start(ctx, member, TeachInput{Name: "Broken", Notes: "..."})
	if failed := waitSession(t, tr, member, s); failed.Status != "failed" || !strings.Contains(failed.Error, "unreadable") {
		t.Fatalf("failure %+v", failed)
	}
	if _, err := tr.Start(ctx, member, TeachInput{Name: "Doc", FilePath: audio + ".pdf", Filename: "x.pdf", MIME: "application/pdf"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-media upload: %v", err)
	}
}

// A real screen recording (generated with ffmpeg): audio extracted and
// transcribed, frames sampled and described, both reaching the draft.
func TestTeachFromScreenRecording(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	svc, _, _, member, _, _ := setupPG(t)
	ctx := postgres.WithOrgID(context.Background(), member.OrgID)
	video := filepath.Join(t.TempDir(), "demo.mp4")
	if out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=duration=12:size=640x360:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=12", "-shortest", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", video).CombinedOutput(); err != nil {
		t.Fatalf("make video: %v %s", err, out)
	}
	model := &fakeModel{reply: draftJSON}
	transcriber := &fakeTranscriber{}
	frames := &fakeFrames{}
	tr := NewTeacher(svc, model, transcriber, frames, nil)
	s, err := tr.Start(ctx, member, TeachInput{Name: "Refunds from video", FilePath: video, Filename: "demo.mp4", MIME: "video/mp4"})
	if err != nil {
		t.Fatal(err)
	}
	done := waitSession(t, tr, member, s)
	if done.Status != "drafted" {
		t.Fatalf("session %+v", done)
	}
	if len(transcriber.calls) != 1 || !strings.HasSuffix(transcriber.calls[0], "audio.m4a") {
		t.Fatalf("the video's audio must be transcribed: %v", transcriber.calls)
	}
	if frames.n < 4 || frames.n > maxFrames {
		t.Fatalf("frames described: %d", frames.n)
	}
	if p := model.last(); !strings.Contains(p, "Screen at 0s: Order page") || !strings.Contains(p, "Narration transcript:") {
		t.Fatalf("prompt %q", p)
	}
	sk, _ := svc.Get(ctx, member.OrgID, *done.SkillID)
	if f, ok := sk.Candidates[0].SourceRef["frames"].([]any); !ok || len(f) == 0 {
		t.Fatalf("frame evidence kept for the reviewer: %+v", sk.Candidates[0].SourceRef)
	}
	if _, err := os.Stat(video); !os.IsNotExist(err) {
		t.Fatal("the screen recording must be deleted")
	}
}

// Without a transcriber, audio is refused but a screen recording still
// teaches from its screens (and notes).
func TestTeachWithoutTranscriber(t *testing.T) {
	svc, _, _, member, _, _ := setupPG(t)
	tr := NewTeacher(svc, &fakeModel{reply: draftJSON}, nil, &fakeFrames{}, nil)
	audio := filepath.Join(t.TempDir(), "a.m4a")
	_ = os.WriteFile(audio, []byte("x"), 0o600)
	if _, err := tr.Start(context.Background(), member, TeachInput{Name: "A", FilePath: audio, Filename: "a.m4a"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("audio without a transcriber: %v", err)
	}
}

// Real models return strings for lists, null, and steps as plain strings.
func TestLooseDraftParsing(t *testing.T) {
	var d looseDraft
	raw := `{"purpose":"P","steps":["Open the order",{"text":"File ticket","tool":"jira:jira_issue_create"}],
		"success_metrics":"Refund within 2 days\n- No duplicate refunds","exceptions":null,"decision_rules":[{"text":"Over $200: finance"}],
		"expected_output":["A ticket","A reply"]}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	c := d.content()
	if len(c.Steps) != 2 || c.Steps[1].Tool != "jira:jira_issue_create" || len(c.SuccessMetrics) != 2 || c.SuccessMetrics[1] != "No duplicate refunds" ||
		len(c.Exceptions) != 0 || c.DecisionRules[0] != "Over $200: finance" || c.ExpectedOutput != "A ticket; A reply" {
		t.Fatalf("%+v", c)
	}
}
