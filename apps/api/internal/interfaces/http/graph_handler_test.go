package http

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/domain/graph"
	"github.com/google/uuid"
)

func newTestGraphHandler() *GraphHandler {
	return NewGraphHandler(
		appGraph.NewExplorerService(nil),
		appGraph.NewSearchService(nil),
		appGraph.NewStatisticsService(nil),
		appGraph.NewTwinService(nil),
		slog.Default(),
	)
}

// The read endpoints below (GetGraph, GetNodes, Search, GetStatistics, ...)
// don't check identity in the handler at all — but every Neo4jRepository
// method they eventually reach calls orgScope(ctx) as its first line, which
// fails closed with no Neo4j session ever opened if there's no authenticated
// identity (infrastructure/graph/neo4j_repository.go). So the handler-level
// gap here isn't a data leak — it's a wrong status code (500 instead of 401)
// on the same failure. Not tested at this layer (that enforcement lives in
// infrastructure/graph, a different package); covered here are the methods
// that DO check identity in the handler itself, plus the pure helpers.

func TestGraphHandler_RunDiscovery_NotWiredWithoutService(t *testing.T) {
	h := newTestGraphHandler() // discoverySvc unset
	req := httptest.NewRequest(http.MethodPost, "/api/v1/graph/discovery/run", nil)
	rec := httptest.NewRecorder()

	h.RunDiscovery(rec, req)

	if rec.Code != http.StatusNotImplemented {
		t.Errorf("expected 501 when discovery isn't wired, got %d", rec.Code)
	}
}

func TestGraphHandler_RunDiscovery_RequiresIdentity(t *testing.T) {
	h := newTestGraphHandler()
	h.SetDiscoveryService(appGraph.NewDiscoveryService(nil, nil, slog.Default()))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/graph/discovery/run", nil)
	rec := httptest.NewRecorder()

	h.RunDiscovery(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestGraphHandler_ListMergeCandidates_NotWiredWithoutService(t *testing.T) {
	h := newTestGraphHandler() // mergeSvc unset
	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/merge-candidates", nil)
	rec := httptest.NewRecorder()

	h.ListMergeCandidates(rec, req)

	if rec.Code != http.StatusNotImplemented {
		t.Errorf("expected 501 when the merge queue isn't wired, got %d", rec.Code)
	}
}

func TestGraphHandler_DecideMergeCandidate_InvalidDecision(t *testing.T) {
	h := newTestGraphHandler()
	h.SetMergeService(appGraph.NewMergeService(nil, slog.Default()))
	req := withIdentity(withURLParam(withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/graph/merge-candidates/x/y", nil), "id", "cand-1"), "decision", "maybe"), uuid.New())
	rec := httptest.NewRecorder()

	h.DecideMergeCandidate(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a decision other than approve/reject, got %d", rec.Code)
	}
}

func TestGraphHandler_GetGraphDiff_RequiresIdentity(t *testing.T) {
	h := newTestGraphHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/diff", nil)
	rec := httptest.NewRecorder()

	h.GetGraphDiff(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestGraphHandler_GetGraphHealth_RequiresIdentity(t *testing.T) {
	h := newTestGraphHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/health", nil)
	rec := httptest.NewRecorder()

	h.GetGraphHealth(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestGraphHandler_GetGraphHealthHistory_RequiresIdentity(t *testing.T) {
	h := newTestGraphHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/health/history", nil)
	rec := httptest.NewRecorder()

	h.GetGraphHealthHistory(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestGraphHandler_GetRelationshipsAsOf_NotWiredWithoutRepo(t *testing.T) {
	h := newTestGraphHandler() // relRepo unset
	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/relationships/as-of", nil)
	rec := httptest.NewRecorder()

	h.GetRelationshipsAsOf(rec, req)

	if rec.Code != http.StatusNotImplemented {
		t.Errorf("expected 501 when temporal queries aren't wired, got %d", rec.Code)
	}
}

func TestGraphHandler_GetRelationshipsAsOf_InvalidTimestamp(t *testing.T) {
	h := newTestGraphHandler()
	h.SetRelationshipRepo(fakeRelationRepoForProcessing{})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/api/v1/graph/relationships/as-of?t=not-a-timestamp", nil), uuid.New())
	rec := httptest.NewRecorder()

	h.GetRelationshipsAsOf(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a non-RFC3339 t param, got %d", rec.Code)
	}
}

func TestGraphHandler_Search_InvalidJSONBody(t *testing.T) {
	h := newTestGraphHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/graph/search", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.Search(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestGraphHandler_QuerySemanticGraph_InvalidJSONBody(t *testing.T) {
	h := newTestGraphHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/graph/semantic-query", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.QuerySemanticGraph(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestGraphHandler_GetQueryInt(t *testing.T) {
	h := newTestGraphHandler()
	cases := []struct {
		query      string
		key        string
		defaultVal int
		want       int
	}{
		{"", "limit", 200, 200},
		{"?limit=50", "limit", 200, 50},
		{"?limit=abc", "limit", 200, 200},
		{"?limit=-5", "limit", 200, -5}, // no range clamp — negative passes through as-is
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/x"+c.query, nil)
		if got := h.getQueryInt(req, c.key, c.defaultVal); got != c.want {
			t.Errorf("getQueryInt(%q): got %d, want %d", c.query, got, c.want)
		}
	}
}

func TestGraphHandler_MapNode(t *testing.T) {
	h := newTestGraphHandler()
	now := time.Now()
	entity := &graph.Entity{
		ID: "e1", OrgID: "org1", Type: "Person", Name: "Ada",
		CanonicalName: "ada lovelace", Confidence: 0.9, DocCount: 3,
		EvidenceCount: 5, Status: graph.ProjectionStatus("active"),
		CreatedAt: now, UpdatedAt: now, ProcessingVersion: "2",
	}
	dto := h.mapNode(entity)
	if dto.ID != "e1" || dto.OrgID != "org1" || dto.Name != "Ada" || dto.Status != "active" {
		t.Errorf("mapNode did not preserve fields: %+v", dto)
	}
}

func TestGraphHandler_MapEdge(t *testing.T) {
	h := newTestGraphHandler()
	now := time.Now()
	rel := &graph.Relationship{
		ID: "r1", Type: "WORKS_WITH", Confidence: 0.8,
		FromEntityID: "a", ToEntityID: "b", DocCount: 2,
		Status: graph.ProjectionStatus("active"), CreatedAt: now, UpdatedAt: now,
	}
	dto := h.mapEdge(rel)
	if dto.ID != "r1" || dto.SourceNodeID != "a" || dto.TargetNodeID != "b" || dto.Type != "WORKS_WITH" {
		t.Errorf("mapEdge did not preserve fields: %+v", dto)
	}
}
