package integration

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// bigNote is a markdown note of about 1.2 MB, so its job is heavy.
func bigNote() []byte {
	return []byte("# Big note " + uuid.NewString() + "\n\n" + strings.Repeat("Supplier review paragraph for the planning cycle.\n", 25000))
}

// A big document must not take every worker: the queue runs one heavy job at a
// time, however many are waiting, and keeps serving the small ones.
func TestQueue_OnlyOneHeavyJobRunsAtATime(t *testing.T) {
	pool := testPool(t)
	orgs := dedupeOrgs(t, pool, 1)
	org := orgs[0]
	svc := newIngestionForTest(t, pool)
	client := &postgres.Client{Pool: pool}
	q := postgres.NewProcessingJobRepository(client)
	queue := q.(interface {
		Claim(ctx context.Context, workerID string, limit int, lease time.Duration) ([]*entities.ProcessingJob, error)
	})
	ctx := postgres.WithOrgID(context.Background(), org)

	ingest := func(name string, body []byte) string {
		t.Helper()
		resp, err := svc.Ingest(ctx, sources.NewUploadSource(org.String(), name, "text/markdown", int64(len(body)), bytes.NewReader(body)))
		if err != nil {
			t.Fatalf("ingest %s: %v", name, err)
		}
		return resp.JobID
	}
	// Queue order: heavy A, heavy B, small C, small D.
	a, b := ingest("a.md", bigNote()), ingest("b.md", bigNote())
	c, d := ingest("c.md", uniqueNote()), ingest("d.md", uniqueNote())

	got, err := queue.Claim(context.Background(), "w1", 4, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	heavy := 0
	for _, j := range got {
		ids[j.ID] = true
	}
	for _, id := range []string{a, b} {
		if ids[id] {
			heavy++
		}
	}
	if heavy != 1 || !ids[a] {
		t.Fatalf("one claim took %d heavy job(s) (A claimed: %v), want exactly A", heavy, ids[a])
	}
	if !ids[c] || !ids[d] {
		t.Errorf("the small jobs were kept waiting: claimed %v", ids)
	}

	// While A runs, B is not claimable, however many workers ask.
	for i := 0; i < 3; i++ {
		more, err := queue.Claim(context.Background(), "w2", 4, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		for _, j := range more {
			if j.ID == b {
				t.Fatal("a second heavy job started while the first was still running")
			}
		}
	}

	// A finishes: B is next.
	if _, err := pool.Exec(context.Background(), `UPDATE processing_jobs SET status = 'completed' WHERE id = $1`, a); err != nil {
		t.Fatal(err)
	}
	next, err := queue.Claim(context.Background(), "w3", 4, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 1 || next[0].ID != b {
		t.Fatalf("after A finished, claimed %d job(s); want exactly B", len(next))
	}
}
