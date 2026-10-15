package askbreno

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/ai/providers"
)

type fakeModel struct {
	got  providers.GenerateRequest
	out  string
	err  error
	call int
}

func (f *fakeModel) Generate(_ context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	f.call++
	f.got = req
	return providers.GenerateResponse{Content: f.out}, f.err
}
func (f *fakeModel) Health(context.Context) error { return nil }
func (f *fakeModel) Name() string                 { return "fake" }

func user(s string) []Message { return []Message{{Role: "user", Content: s}} }

func TestSearchFindsTheRightPage(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(k.chunks) < 100 || k.brief == "" {
		t.Fatalf("knowledge not loaded: %d chunks, brief %d bytes", len(k.chunks), len(k.brief))
	}
	for q, want := range map[string]string{
		"how do I create a personal token":   "/docs/connect-ai/tokens",
		"what is the rate limit for the API": "/docs/api/rate-limits",
		"how do I export everything":         "/docs/guides/export-your-knowledge",
		"which MCP tools are there":          "/docs/connect-ai/mcp-server",
		"how do I restore a deleted item":    "/docs/guides/organize-knowledge", // its Trash and restore section
	} {
		hits := k.Search(q, 4)
		found := false
		for _, h := range hits {
			if h.URL == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: %s not in the top results %v", q, want, hits)
		}
	}
}

func TestAnswerIsGroundedAndSourced(t *testing.T) {
	m := &fakeModel{out: "Open Connect AI and create a token."}
	s, err := New(m, 10)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Ask(context.Background(), Public, user("how do I create a token?"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Answer == "" || len(a.Sources) == 0 || len(a.Sources) > maxSources {
		t.Fatalf("answer %+v", a)
	}
	if !strings.Contains(m.got.UserPrompt, "DOCUMENTATION EXCERPTS") || !strings.Contains(m.got.UserPrompt, "/docs/connect-ai/tokens") {
		t.Errorf("the prompt did not carry the documentation: %q", m.got.UserPrompt[:200])
	}
	if !strings.Contains(m.got.SystemPrompt, "Never use the phrases") {
		t.Error("the rules are not in the system prompt")
	}
}

func TestAdminGuideIsOnlyForAdmins(t *testing.T) {
	m := &fakeModel{out: "ok"}
	s, _ := New(m, 10)
	if _, err := s.Ask(context.Background(), Public, user("what does the admin portal show")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.got.SystemPrompt+m.got.UserPrompt, "ADMIN PORTAL GUIDE") || strings.Contains(m.got.SystemPrompt+m.got.UserPrompt, "step-up") {
		t.Error("the public audience saw the admin guide")
	}
	if _, err := s.Ask(context.Background(), Admin, user("what does the inbox do")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.got.SystemPrompt, "ADMIN PORTAL GUIDE") {
		t.Error("the admin audience did not get the admin guide")
	}
}

func TestPriorTurnsReachRetrieval(t *testing.T) {
	m := &fakeModel{out: "ok"}
	s, _ := New(m, 10)
	msgs := []Message{
		{Role: "user", Content: "how do I create a personal token"},
		{Role: "assistant", Content: "Open Connect AI."},
		{Role: "user", Content: "and how long does it last?"},
	}
	if _, err := s.Ask(context.Background(), Public, msgs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.got.UserPrompt, "/docs/connect-ai/tokens") || !strings.Contains(m.got.UserPrompt, "CONVERSATION SO FAR") {
		t.Error("a follow-up lost the topic of the conversation")
	}
}

func TestValidate(t *testing.T) {
	long := strings.Repeat("a", MaxMessageSize+1)
	for name, msgs := range map[string][]Message{
		"empty":         nil,
		"blank":         user("   "),
		"too long":      user(long),
		"bad role":      {{Role: "system", Content: "x"}},
		"ends with bot": {{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"}},
		"too many turns": append(make([]Message, 0), func() []Message {
			var l []Message
			for i := 0; i < MaxMessages+1; i++ {
				l = append(l, Message{Role: "user", Content: "x"})
			}
			return l
		}()...),
	} {
		if Validate(msgs) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestNoModelIsRefusedNotFaked(t *testing.T) {
	s, _ := New(nil, 10)
	if _, err := s.Ask(context.Background(), Public, user("hello")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	m := &fakeModel{err: errors.New("down")}
	s2, _ := New(m, 10)
	if _, err := s2.Ask(context.Background(), Public, user("hello")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	m2 := &fakeModel{out: "   "}
	s3, _ := New(m2, 10)
	if _, err := s3.Ask(context.Background(), Public, user("hello")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("an empty reply was passed on: %v", err)
	}
}

func TestDailyCapStopsSpendAndResets(t *testing.T) {
	m := &fakeModel{out: "ok"}
	s, _ := New(m, 2)
	now := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if _, err := s.Ask(context.Background(), Public, user("hello")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Ask(context.Background(), Public, user("hello")); !errors.Is(err, ErrBusy) {
		t.Fatalf("third answer was not refused: %v", err)
	}
	if m.call != 2 {
		t.Fatalf("the model was called %d times", m.call)
	}
	now = now.Add(24 * time.Hour)
	if _, err := s.Ask(context.Background(), Public, user("hello")); err != nil {
		t.Fatalf("the cap did not reset: %v", err)
	}
}

func TestHandlerStatuses(t *testing.T) {
	post := func(h http.Handler, body string) int {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("POST", "/", bytes.NewBufferString(body)))
		return rr.Code
	}
	ok, _ := New(&fakeModel{out: "hi"}, 5)
	if c := post(ok.Handler(Public), `{"messages":[{"role":"user","content":"hello"}]}`); c != 200 {
		t.Errorf("ok = %d", c)
	}
	if c := post(ok.Handler(Public), `{"messages":[]}`); c != 400 {
		t.Errorf("empty = %d", c)
	}
	if c := post(ok.Handler(Public), `not json`); c != 400 {
		t.Errorf("garbage = %d", c)
	}
	none, _ := New(nil, 5)
	if c := post(none.Handler(Public), `{"messages":[{"role":"user","content":"hello"}]}`); c != 503 {
		t.Errorf("no model = %d", c)
	}
	capped, _ := New(&fakeModel{out: "hi"}, 1)
	post(capped.Handler(Public), `{"messages":[{"role":"user","content":"hello"}]}`)
	if c := post(capped.Handler(Public), `{"messages":[{"role":"user","content":"hello"}]}`); c != 429 {
		t.Errorf("over the cap = %d", c)
	}
}

func TestTidyDropsInventedHosts(t *testing.T) {
	in := "See [docs](https://docs.breno.ng/docs/api/overview) and https://docs.example.com/docs/guides/x, or https://breno.ng/pricing."
	got := tidy(in)
	if strings.Contains(got, "docs.breno.ng") || strings.Contains(got, "docs.example.com") || !strings.Contains(got, "(/docs/api/overview)") {
		t.Errorf("tidy = %q", got)
	}
	if !strings.Contains(got, "https://breno.ng/pricing") {
		t.Error("tidy touched a link that is not a docs path")
	}
}

func TestAStalledModelIsRetriedOnce(t *testing.T) {
	m := &stallThenAnswer{}
	s, _ := New(m, 5)
	a, err := s.Ask(context.Background(), Public, user("hello"))
	if err != nil || a.Answer != "second try" || m.calls != 2 {
		t.Fatalf("answer %q err %v calls %d", a.Answer, err, m.calls)
	}
}

type stallThenAnswer struct{ calls int }

func (f *stallThenAnswer) Generate(ctx context.Context, _ providers.GenerateRequest) (providers.GenerateResponse, error) {
	f.calls++
	if f.calls == 1 {
		return providers.GenerateResponse{}, errors.New("timeout")
	}
	return providers.GenerateResponse{Content: "second try"}, nil
}
func (f *stallThenAnswer) Health(context.Context) error { return nil }
func (f *stallThenAnswer) Name() string                 { return "stall" }
