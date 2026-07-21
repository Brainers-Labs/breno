package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"

	"company-brain/api/internal/domain/repositories"
)

// tagDocRepo records UpdateTags calls; everything else comes from the
// embedded nil interface (panics if the stage touches more than it should).
type tagDocRepo struct {
	repositories.DocumentRepository
	savedDocID string
	savedOrgID string
	savedTags  []string
	updateErr  error
	calls      int
}

func (r *tagDocRepo) UpdateTags(ctx context.Context, id, orgID string, tags []string) error {
	r.calls++
	if r.updateErr != nil {
		return r.updateErr
	}
	r.savedDocID, r.savedOrgID, r.savedTags = id, orgID, tags
	return nil
}

func newTagPipeline(p *briefProvider, repo *tagDocRepo) *AIPipelineService {
	return &AIPipelineService{
		provider: p,
		docRepo:  repo,
		log:      slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}
}

func TestAutoTag_TagsAnUntaggedDocumentFromItsBrief(t *testing.T) {
	p := &briefProvider{reply: `{"tags": ["machine learning", "neural networks"]}`}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", nil, "Intro to ML", "A primer on neural networks.", "raw text")

	if p.calls != 1 {
		t.Fatalf("provider called %d times, want 1", p.calls)
	}
	if !p.lastPr.JSONMode {
		t.Error("the tagging call must request JSON mode")
	}
	if !strings.Contains(p.lastPr.UserPrompt, "A primer on neural networks.") {
		t.Error("expected the brief to be the tagging input when it exists")
	}
	if repo.savedDocID != "doc-1" || repo.savedOrgID != "org-1" {
		t.Errorf("tags saved against doc=%q org=%q, want doc-1/org-1", repo.savedDocID, repo.savedOrgID)
	}
	if !reflect.DeepEqual(repo.savedTags, []string{"machine learning", "neural networks"}) {
		t.Errorf("saved tags = %v", repo.savedTags)
	}
}

// A user who tagged at capture curated their library deliberately — the
// machine must not edit their filing system.
func TestAutoTag_NeverTouchesAUserTaggedDocument(t *testing.T) {
	p := &briefProvider{reply: `{"tags": ["should never be used"]}`}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", []string{"my-tag"}, "T", "brief", "raw")

	if p.calls != 0 {
		t.Error("a document with existing tags must not even cost a model call")
	}
	if repo.calls != 0 {
		t.Error("a document with existing tags must never be re-tagged")
	}
}

func TestAutoTag_FallsBackToRawTextWhenThereIsNoBrief(t *testing.T) {
	p := &briefProvider{reply: `{"tags": ["cooking"]}`}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", nil, "Pasta", "", "A recipe for carbonara with guanciale.")

	if !strings.Contains(p.lastPr.UserPrompt, "carbonara") {
		t.Error("with no brief, the raw text head should be the tagging input")
	}
	if len(repo.savedTags) != 1 {
		t.Errorf("saved tags = %v, want the parsed tag", repo.savedTags)
	}
}

func TestAutoTag_SkipsEntirelyWithNoUsableInput(t *testing.T) {
	p := &briefProvider{reply: `{"tags": ["x"]}`}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", nil, "T", "", "   ")

	if p.calls != 0 || repo.calls != 0 {
		t.Error("no brief and no text must mean no call and no write")
	}
}

func TestAutoTag_SkipsWithoutAnOrgID(t *testing.T) {
	p := &briefProvider{reply: `{"tags": ["x"]}`}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "", "doc-1", nil, "T", "brief", "raw")

	if repo.calls != 0 {
		t.Error("an org-scoped write must not happen without an org id")
	}
}

// A tagging blip must never matter to the pipeline — the document just stays
// untagged, exactly as if the stage didn't exist.
func TestAutoTag_ModelFailureLeavesTheDocumentUntagged(t *testing.T) {
	p := &briefProvider{err: fmt.Errorf("rate limit exceeded")}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", nil, "T", "brief", "raw")

	if repo.calls != 0 {
		t.Error("a failed model call must not write anything")
	}
}

func TestAutoTag_GarbageReplyLeavesTheDocumentUntagged(t *testing.T) {
	p := &briefProvider{reply: "I think good tags would be: ml, ai"}
	repo := &tagDocRepo{}
	svc := newTagPipeline(p, repo)

	svc.autoTagDocument(context.Background(), "org-1", "doc-1", nil, "T", "brief", "raw")

	if repo.calls != 0 {
		t.Error("an unparseable reply must not write anything")
	}
}

func TestParseTagsReply_ToleratesAMarkdownFence(t *testing.T) {
	got := parseTagsReply("```json\n{\"tags\": [\"history\", \"rome\"]}\n```")
	if !reflect.DeepEqual(got, []string{"history", "rome"}) {
		t.Errorf("got %v", got)
	}
}

func TestNormalizeTags_EnforcesTheTagForm(t *testing.T) {
	got := normalizeTags([]string{
		"  Machine   Learning ",       // case, outer + inner whitespace
		"#finance",                    // leading hash
		"machine learning",            // duplicate after normalization
		"",                            // empty
		strings.Repeat("x", 41),       // over length cap
		"one", "two", "three", "four", // pushes past the count cap
	})
	want := []string{"machine learning", "finance", "one", "two", "three"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
