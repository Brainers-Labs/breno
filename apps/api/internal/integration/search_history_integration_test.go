package integration

import (
	"context"
	"strings"
	"testing"

	domain "company-brain/api/internal/domain/search"
	"company-brain/api/internal/infrastructure/database/postgres"
	infrasearch "company-brain/api/internal/infrastructure/search"
	"github.com/google/uuid"
)

// The model router names itself "routing[gemini-flash-latest>gemini:gemini-3.1-flash-lite]" (57 characters).
// Search history used to store that in VARCHAR(50), so every answer given through the router lost its history
// row, and with it the trust record. Saving it must work.
func TestSearchHistory_SavesALongModelName(t *testing.T) {
	pool := testPool(t)
	org := uuid.New()
	ctx := postgres.WithOrgID(context.Background(), org)
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, 'History Org')`, org)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(org), `DELETE FROM search_history WHERE org_id = $1`, org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})

	repo := infrasearch.NewPostgresSearchRepository(&postgres.Client{Pool: pool})
	long := "routing[gemini-flash-latest>gemini:gemini-3.1-flash-lite]"
	if len(long) <= 50 {
		t.Fatal("the test name must be longer than the old 50-character limit")
	}
	entry := &domain.SearchHistoryEntry{
		OrgID: org.String(), Question: "Why was the charge applied from day 4?", Answer: "Because the contract says so.",
		SearchMode: "hybrid", PromptVersion: long, ModelVersion: long, RetrievalVersion: strings.Repeat("v", 120),
		RetrievedDocs: []string{}, RetrievedEntities: []string{},
	}
	if err := repo.SaveHistory(ctx, entry); err != nil {
		t.Fatalf("saving a history row with a long model name failed: %v", err)
	}
	var got string
	if err := pool.QueryRow(orgScope(org), `SELECT model_version FROM search_history WHERE id = $1`, entry.ID).Scan(&got); err != nil || got != long {
		t.Fatalf("model_version = %q (%v), want %q", got, err, long)
	}
}
