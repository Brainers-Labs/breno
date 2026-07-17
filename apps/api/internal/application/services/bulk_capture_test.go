package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
)

// cappingMeter allows a fixed number of saves, then reports the cap as reached —
// what a Free org hits part-way through a bookmarks import.
type cappingMeter struct {
	allowance int
	used      int
}

func (m *cappingMeter) CheckCap(ctx context.Context, orgID string, action string) (bool, int, error) {
	if m.used >= m.allowance {
		return false, 0, nil
	}
	m.used++
	return true, m.allowance - m.used, nil
}
func (m *cappingMeter) Record(ctx context.Context, orgID, metric string, quantity int64) {}

func bulkURLs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("https://en.wikipedia.org/wiki/Article_%d", i)
	}
	return out
}

func newBulkService(m usageMeter) (*CaptureService, *mockDocRepo) {
	docRepo := &mockDocRepo{}
	return NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, m, &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil))), docRepo
}

// A whole bookmarks file is queued in one call — the point of the endpoint.
func TestQueueCaptureBulkQueuesEveryURL(t *testing.T) {
	svc, docRepo := newBulkService(&spyMeter{capAllowed: true})

	results, err := svc.QueueCaptureBulk(context.Background(), "org1", bulkURLs(200), "concise")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 200 {
		t.Fatalf("got %d results, want 200", len(results))
	}
	for _, r := range results {
		if r.Status != "queued" {
			t.Fatalf("%s was %s: %s", r.URL, r.Status, r.Error)
		}
	}
	if len(docRepo.docs) != 200 {
		t.Errorf("stored %d documents, want 200", len(docRepo.docs))
	}
}

// Reaching the plan cap half way through must not fail the request: the caller
// needs to see exactly which links were saved and which were not.
func TestQueueCaptureBulkReportsPlanLimitPerURL(t *testing.T) {
	svc, _ := newBulkService(&cappingMeter{allowance: 100})

	results, err := svc.QueueCaptureBulk(context.Background(), "org1", bulkURLs(200), "concise")
	if err != nil {
		t.Fatalf("a cap reached mid-batch must not fail the request: %v", err)
	}

	queued, limited := 0, 0
	for _, r := range results {
		switch {
		case r.Status == "queued":
			queued++
		case r.Code == "PLAN_LIMIT":
			limited++
		}
	}
	if queued != 100 {
		t.Errorf("queued %d, want 100 (the allowance)", queued)
	}
	if limited != 100 {
		t.Errorf("plan-limited %d, want 100 (the remainder)", limited)
	}
	// The message must name the limit, since it is what the UI shows.
	for _, r := range results {
		if r.Code == "PLAN_LIMIT" && r.Error == "" {
			t.Error("a plan-limited result carried no message")
		}
	}
}

// Un-capturable links are rejected individually, not fatally.
func TestQueueCaptureBulkIsolatesBadURLs(t *testing.T) {
	svc, _ := newBulkService(&spyMeter{capAllowed: true})

	results, err := svc.QueueCaptureBulk(context.Background(), "org1", []string{
		"https://en.wikipedia.org/wiki/Good",
		"https://open.spotify.com/episode/abc",
		"http://127.0.0.1/admin",
		"https://en.wikipedia.org/wiki/AlsoGood",
	}, "concise")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if results[0].Status != "queued" || results[3].Status != "queued" {
		t.Error("valid URLs must still queue alongside rejected ones")
	}
	if results[1].Code != "SOURCE_UNSUPPORTED" {
		t.Errorf("spotify: code=%q status=%q", results[1].Code, results[1].Status)
	}
	if results[2].Status != "rejected" {
		t.Errorf("an SSRF target must be rejected, got %q", results[2].Status)
	}
}

func TestQueueCaptureBulkBounds(t *testing.T) {
	svc, _ := newBulkService(&spyMeter{capAllowed: true})

	if _, err := svc.QueueCaptureBulk(context.Background(), "org1", nil, "concise"); err == nil {
		t.Error("an empty batch must be rejected")
	}
	if _, err := svc.QueueCaptureBulk(context.Background(), "org1", bulkURLs(MaxBulkCaptureURLs+1), "concise"); err == nil {
		t.Errorf("a batch over %d must be rejected", MaxBulkCaptureURLs)
	}
}
