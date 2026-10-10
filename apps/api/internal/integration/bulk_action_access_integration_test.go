package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	dochttp "company-brain/api/internal/interfaces/http"

	"github.com/google/uuid"
)

// Bulk actions must apply the shared read rule (spaces + sensitivity): an
// item the caller can't read is rejected as not found, before anything runs.
func TestBulkActionRespectsReadAccess(t *testing.T) {
	f := seedReadAccess(t)
	h := dochttp.NewProcessingHandler(nil,
		postgres.NewDocumentRepository(f.client), postgres.NewProcessingJobRepository(f.client),
		nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.SetAccess(access.NewChecker(f.pool))

	run := func(user uuid.UUID) map[string]dochttp.BulkActionResult {
		body, _ := json.Marshal(map[string]any{
			"action": "summarize",
			"ids":    []string{f.docConf.String(), f.docS.String()},
		})
		req := httptest.NewRequest(http.MethodPost, "/documents/bulk-action", bytes.NewReader(body)).WithContext(f.httpCtx(user))
		rec := httptest.NewRecorder()
		h.BulkAction(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", f.name(user), rec.Code, rec.Body.String())
		}
		var env struct {
			Data []dochttp.BulkActionResult `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode: %v", err)
		}
		out := map[string]dochttp.BulkActionResult{}
		for _, r := range env.Data {
			out[r.DocumentID] = r
		}
		return out
	}

	for id, r := range run(f.plain) {
		if r.Status != "rejected" || r.Error != "document not found" {
			t.Errorf("plain user, doc %s: got %+v, want rejected as not found", id, r)
		}
	}
	// The granted user passes the access check; with no processing job seeded
	// the item then stops at the job lookup, which proves access let it through.
	for id, r := range run(f.granted) {
		if r.Error == "document not found" {
			t.Errorf("granted user, doc %s: rejected by access check: %+v", id, r)
		}
	}
}
