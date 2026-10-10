package services

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// Link captures (single and bulk) record who captured them, as a "link",
// with the requested visibility.
func TestQueueCapture_RecordsCreatorSourceAndVisibility(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
	}))
	defer srv.Close()
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, &spyMeter{capAllowed: true}, &mockTranscriber{},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.newClient = func(timeout time.Duration) *http.Client { c := srv.Client(); c.Timeout = timeout; return c }
	svc.checkURL = func(*url.URL) error { return nil }

	user := uuid.New()
	ctx := types.ToContext(context.Background(), &types.RequestContext{Identity: &types.Identity{UserID: user}})
	org := uuid.NewString()

	if _, _, err := svc.QueueCapture(ctx, org, srv.URL+"/single", "detailed", nil); err != nil {
		t.Fatalf("single capture: %v", err)
	}
	if _, err := svc.QueueCaptureBulk(docattr.WithVisibility(ctx, docattr.VisibilityPrivate), org, []string{srv.URL + "/bulk"}, "detailed"); err != nil {
		t.Fatalf("bulk capture: %v", err)
	}
	if len(docRepo.docs) != 2 {
		t.Fatalf("created %d documents, want 2", len(docRepo.docs))
	}
	for i, wantVis := range []string{"workspace", "private"} {
		d := docRepo.docs[i]
		if d.CreatedBy == nil || *d.CreatedBy != user.String() {
			t.Errorf("doc %d: created_by = %v, want %s", i, d.CreatedBy, user)
		}
		if d.SourceType == nil || *d.SourceType != docattr.SourceLink {
			t.Errorf("doc %d: source_type = %v, want link", i, d.SourceType)
		}
		if d.Visibility != wantVis {
			t.Errorf("doc %d: visibility = %q, want %q", i, d.Visibility, wantVis)
		}
	}

	// No identity (a background path that set no creator): no owner, and
	// "private" cannot stick to an ownerless item.
	docRepo.docs = nil
	if _, err := svc.QueueCaptureBulk(docattr.WithVisibility(context.Background(), docattr.VisibilityPrivate), org, []string{srv.URL + "/anon"}, "detailed"); err != nil {
		t.Fatal(err)
	}
	if d := docRepo.docs[0]; d.CreatedBy != nil || d.Visibility != "workspace" {
		t.Errorf("anonymous capture: created_by=%v visibility=%q, want nil/workspace", d.CreatedBy, d.Visibility)
	}
}
