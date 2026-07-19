package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"company-brain/api/internal/application/dto"
	appGraph "company-brain/api/internal/application/graph"
	"company-brain/api/internal/domain/graph"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
)

type GraphHandler struct {
	explorerSvc  *appGraph.ExplorerService
	searchSvc    *appGraph.SearchService
	statsSvc     *appGraph.StatisticsService
	twinSvc      *appGraph.TwinService
	relRepo      repositories.AIRelationshipRepository // optional — temporal queries (036)
	mergeSvc     *appGraph.MergeService                // optional — entity merge queue (035/037)
	discoverySvc *appGraph.DiscoveryService            // optional — relationship discovery (038)
	log          *slog.Logger
}

// userIDFromRequest returns the authenticated user id ("" when absent) for
// decided_by attribution on merge decisions.
func userIDFromRequest(r *http.Request) string {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return ""
	}
	return reqCtx.Identity.UserID.String()
}

// SetDiscoveryService enables relationship-discovery endpoints (P4.5).
func (h *GraphHandler) SetDiscoveryService(d *appGraph.DiscoveryService) { h.discoverySvc = d }

// RunDiscovery executes one discovery pass for the org.
func (h *GraphHandler) RunDiscovery(w http.ResponseWriter, r *http.Request) {
	if h.discoverySvc == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "discovery not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	report, err := h.discoverySvc.Discover(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, report, nil)
}

// ListRelationshipCandidates returns pending proposals for review.
func (h *GraphHandler) ListRelationshipCandidates(w http.ResponseWriter, r *http.Request) {
	if h.discoverySvc == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "discovery not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	items, err := h.discoverySvc.ListPending(r.Context(), orgID, h.getQueryInt(r, "limit", 100))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(items), "candidates": items}, nil)
}

// DecideRelationshipCandidate approves or rejects one proposal.
func (h *GraphHandler) DecideRelationshipCandidate(w http.ResponseWriter, r *http.Request) {
	if h.discoverySvc == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "discovery not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	id := chi.URLParam(r, "id")
	decision := chi.URLParam(r, "decision")
	if err := h.discoverySvc.Decide(r.Context(), orgID, id, decision, userIDFromRequest(r)); err != nil {
		response.Error(w, http.StatusConflict, "DISCOVERY_DECISION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"id": id, "decision": decision}, nil)
}

// SetMergeService enables the entity merge-candidate endpoints.
func (h *GraphHandler) SetMergeService(m *appGraph.MergeService) { h.mergeSvc = m }

// ListMergeCandidates returns pending near-duplicate pairs for human review.
func (h *GraphHandler) ListMergeCandidates(w http.ResponseWriter, r *http.Request) {
	if h.mergeSvc == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "merge queue not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	items, err := h.mergeSvc.ListPending(r.Context(), orgID, h.getQueryInt(r, "limit", 100))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"count": len(items), "candidates": items}, nil)
}

// DecideMergeCandidate approves or rejects one candidate:
// POST /graph/merge-candidates/{id}/{decision} where decision ∈ approve|reject.
func (h *GraphHandler) DecideMergeCandidate(w http.ResponseWriter, r *http.Request) {
	if h.mergeSvc == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "merge queue not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	id := chi.URLParam(r, "id")
	decision := chi.URLParam(r, "decision")
	var err error
	switch decision {
	case "approve":
		err = h.mergeSvc.Approve(r.Context(), orgID, id, userIDFromRequest(r))
	case "reject":
		err = h.mergeSvc.Reject(r.Context(), orgID, id, userIDFromRequest(r))
	default:
		response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "decision must be approve or reject", nil)
		return
	}
	if err != nil {
		response.Error(w, http.StatusConflict, "MERGE_DECISION_FAILED", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"id": id, "decision": decision + "d"}, nil)
}

// SetRelationshipRepo enables the point-in-time relationship query (036).
func (h *GraphHandler) SetRelationshipRepo(r repositories.AIRelationshipRepository) {
	h.relRepo = r
}

func NewGraphHandler(
	explorerSvc *appGraph.ExplorerService,
	searchSvc *appGraph.SearchService,
	statsSvc *appGraph.StatisticsService,
	twinSvc *appGraph.TwinService,
	log *slog.Logger,
) *GraphHandler {
	return &GraphHandler{
		explorerSvc: explorerSvc,
		searchSvc:   searchSvc,
		statsSvc:    statsSvc,
		twinSvc:     twinSvc,
		log:         log,
	}
}

func (h *GraphHandler) GetGraph(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit := h.getQueryInt(r, "limit", 200)
	offset := h.getQueryInt(r, "offset", 0)

	nodes, edges, err := h.explorerSvc.GetGraph(ctx, nil, limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range nodes {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}

	var edgeDTOs []*dto.GraphEdgeDTO
	for _, e := range edges {
		edgeDTOs = append(edgeDTOs, h.mapEdge(e))
	}

	response.JSON(w, http.StatusOK, dto.GraphResponse{
		Nodes: nodeDTOs,
		Edges: edgeDTOs,
	}, nil)
}

func (h *GraphHandler) GetNodes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit := h.getQueryInt(r, "limit", 200)
	offset := h.getQueryInt(r, "offset", 0)
	entityType := r.URL.Query().Get("type")

	filters := make(map[string]interface{})
	if entityType != "" {
		filters["type"] = entityType
	}

	nodes, _, err := h.explorerSvc.GetGraph(ctx, filters, limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range nodes {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}

	response.JSON(w, http.StatusOK, nodeDTOs, nil)
}

func (h *GraphHandler) GetEdges(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit := h.getQueryInt(r, "limit", 200)
	offset := h.getQueryInt(r, "offset", 0)

	_, edges, err := h.explorerSvc.GetGraph(ctx, nil, limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var edgeDTOs []*dto.GraphEdgeDTO
	for _, e := range edges {
		edgeDTOs = append(edgeDTOs, h.mapEdge(e))
	}

	response.JSON(w, http.StatusOK, edgeDTOs, nil)
}

func (h *GraphHandler) GetNodeByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	node, err := h.explorerSvc.GetNodeByID(ctx, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "node not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, h.mapNode(node), nil)
}

func (h *GraphHandler) GetNodeRelationships(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	edges, err := h.explorerSvc.GetNodeRelationships(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var edgeDTOs []*dto.GraphEdgeDTO
	for _, e := range edges {
		edgeDTOs = append(edgeDTOs, h.mapEdge(e))
	}

	response.JSON(w, http.StatusOK, edgeDTOs, nil)
}

func (h *GraphHandler) GetNodeEvidence(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	evidenceList, err := h.explorerSvc.GetNodeEvidence(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var dtos []*dto.EvidenceDTO
	for _, ev := range evidenceList {
		var charRange *dto.CharacterRangeDTO
		if ev.CharacterRange != nil {
			charRange = &dto.CharacterRangeDTO{
				Start: ev.CharacterRange.Start,
				End:   ev.CharacterRange.End,
			}
		}
		dtos = append(dtos, &dto.EvidenceDTO{
			ID:             ev.ID,
			SourceType:     ev.SourceType,
			DocumentID:     ev.DocumentID,
			ChunkID:        ev.ChunkID,
			CharacterRange: charRange,
			SourceText:     ev.SourceText,
			Confidence:     ev.Confidence,
			ExtractionRun:  ev.ExtractionRun,
			PromptVersion:  ev.PromptVersion,
			ModelVersion:   ev.ModelVersion,
			CreatedAt:      ev.CreatedAt,
		})
	}

	response.JSON(w, http.StatusOK, dtos, nil)
}

// GetDocumentEntities handles GET /api/v1/graph/document/{id}/entities — the
// personal edition's Connections tab. A document root can't use GetSubgraph
// (documents aren't :Entity nodes), so this is the direct reverse traversal.
func (h *GraphHandler) GetDocumentEntities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	nodes, err := h.explorerSvc.GetDocumentEntities(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range nodes {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}

	response.JSON(w, http.StatusOK, nodeDTOs, nil)
}

func (h *GraphHandler) Search(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req dto.GraphSearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid search json payload", nil)
		return
	}

	if req.Limit <= 0 {
		req.Limit = 200
	}

	nodes, err := h.searchSvc.Search(ctx, req.Query, req.Types, req.Limit, req.Offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var dtos []*dto.GraphNodeDTO
	for _, n := range nodes {
		dtos = append(dtos, h.mapNode(n))
	}

	response.JSON(w, http.StatusOK, dto.GraphSearchResponse{Nodes: dtos}, nil)
}

func (h *GraphHandler) GetStatistics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := h.statsSvc.GetStatistics(ctx)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, dto.GraphStatisticsDTO{
		TotalEntities:           stats.TotalEntities,
		TotalRelationships:      stats.TotalRelationships,
		AverageNodeDegree:       stats.AverageNodeDegree,
		ConnectedComponents:     stats.ConnectedComponents,
		IsolatedNodes:           stats.IsolatedNodes,
		GraphDensity:            stats.GraphDensity,
		LargestEntityType:       stats.LargestEntityType,
		LargestRelationshipType: stats.LargestRelationshipType,
		AverageEvidencePerNode:  stats.AverageEvidencePerNode,
		ProcessingSuccessRate:   stats.ProcessingSuccessRate,
		DocumentsProcessed:      stats.DocumentsProcessed,
	}, nil)
}

func (h *GraphHandler) GetSubgraph(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.URL.Query().Get("id")
	depth := h.getQueryInt(r, "depth", 2)

	if id == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "missing root node id parameter", nil)
		return
	}

	nodes, edges, err := h.explorerSvc.GetSubgraph(ctx, id, depth)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range nodes {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}

	var edgeDTOs []*dto.GraphEdgeDTO
	for _, e := range edges {
		edgeDTOs = append(edgeDTOs, h.mapEdge(e))
	}

	response.JSON(w, http.StatusOK, dto.GraphResponse{
		Nodes: nodeDTOs,
		Edges: edgeDTOs,
	}, nil)
}

func (h *GraphHandler) getQueryInt(r *http.Request, key string, defaultVal int) int {
	valStr := r.URL.Query().Get(key)
	if valStr == "" {
		return defaultVal
	}
	val, err := strconv.Atoi(valStr)
	if err != nil {
		return defaultVal
	}
	return val
}

func (h *GraphHandler) mapNode(n *graph.Entity) *dto.GraphNodeDTO {
	return &dto.GraphNodeDTO{
		ID:                n.ID,
		OrgID:             n.OrgID,
		Type:              n.Type,
		Name:              n.Name,
		CanonicalName:     n.CanonicalName,
		Description:       n.Description,
		Confidence:        n.Confidence,
		DocCount:          n.DocCount,
		EvidenceCount:     n.EvidenceCount,
		Status:            string(n.Status),
		CreatedAt:         n.CreatedAt,
		UpdatedAt:         n.UpdatedAt,
		ProcessingVersion: n.ProcessingVersion,
	}
}

func (h *GraphHandler) mapEdge(e *graph.Relationship) *dto.GraphEdgeDTO {
	return &dto.GraphEdgeDTO{
		ID:                 e.ID,
		Type:               e.Type,
		Confidence:         e.Confidence,
		SourceNodeID:       e.FromEntityID,
		TargetNodeID:       e.ToEntityID,
		SupportingEvidence: e.SupportingEvidence,
		DocIDs:             e.DocIDs,
		DocCount:           e.DocCount,
		Status:             string(e.Status),
		CreatedAt:          e.CreatedAt,
		UpdatedAt:          e.UpdatedAt,
	}
}

// ─── G7 Organizational Digital Twin Handlers ─────────────────────────────────

func (h *GraphHandler) GetGraphDiff(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		from = time.Now().AddDate(0, 0, -30)
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		to = time.Now()
	}

	diff, err := h.twinSvc.GetGraphDiff(r.Context(), orgID, from, to)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, diff, nil)
}

func (h *GraphHandler) GetBlastRadius(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	res, err := h.twinSvc.GetBlastRadius(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
}

func (h *GraphHandler) GetGDSRunMetrics(w http.ResponseWriter, r *http.Request) {
	orgID := r.URL.Query().Get("org_id")
	if orgID == "" {
		orgID = "00000000-0000-0000-0000-000000000001"
	}
	res, err := h.twinSvc.GetMetricsCache(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
}

func (h *GraphHandler) GetGraphHealth(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}

	res, err := h.twinSvc.CalculateHealthScore(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
}

// GetEntityDistribution returns the org's entity counts grouped by type for the
// dashboard's distribution chart.
func (h *GraphHandler) GetEntityDistribution(w http.ResponseWriter, r *http.Request) {
	dist, err := h.statsSvc.GetEntityDistribution(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if dist == nil {
		dist = []graph.EntityTypeCount{}
	}
	response.JSON(w, http.StatusOK, dist, nil)
}

// GetGraphHealthHistory returns the org's recent health scores (oldest-first)
// for the knowledge-health trend chart.
func (h *GraphHandler) GetGraphHealthHistory(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgUUIDFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}

	limit := h.getQueryInt(r, "limit", 30)
	history, err := h.twinSvc.GetHealthScoreHistory(r.Context(), orgID, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	if history == nil {
		history = []*graph.GraphHealthScore{}
	}
	response.JSON(w, http.StatusOK, history, nil)
}

func (h *GraphHandler) QuerySemanticGraph(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}

	res, err := h.twinSvc.QuerySemanticGraph(r.Context(), req.Query)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"query_result": res}, nil)
}

func (h *GraphHandler) GetNodePath(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	nodes, edges, err := h.twinSvc.GetNodePath(r.Context(), from, to)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range nodes {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}

	var edgeDTOs []*dto.GraphEdgeDTO
	for _, e := range edges {
		edgeDTOs = append(edgeDTOs, h.mapEdge(e))
	}

	response.JSON(w, http.StatusOK, dto.GraphResponse{
		Nodes: nodeDTOs,
		Edges: edgeDTOs,
	}, nil)
}

// GetRelationshipsAsOf answers "what did the graph know at time T?" (036).
// GET /graph/relationships/as-of?t=RFC3339 — t defaults to now. Edges are
// filtered by their validity interval: valid_from <= t < valid_to.
func (h *GraphHandler) GetRelationshipsAsOf(w http.ResponseWriter, r *http.Request) {
	if h.relRepo == nil {
		response.Error(w, http.StatusNotImplemented, "NOT_WIRED", "temporal queries not enabled", nil)
		return
	}
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated organization required", nil)
		return
	}
	asOf := time.Now().UTC()
	if raw := r.URL.Query().Get("t"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "BAD_REQUEST", "t must be RFC3339 (e.g. 2026-07-11T00:00:00Z)", nil)
			return
		}
		asOf = parsed.UTC()
	}
	limit := h.getQueryInt(r, "limit", 200)

	rels, err := h.relRepo.ListValidAt(r.Context(), orgID, asOf, limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"as_of":         asOf,
		"count":         len(rels),
		"relationships": rels,
	}, nil)
}

func (h *GraphHandler) GetTemporalTimeline(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	res, err := h.twinSvc.GetTemporalTimeline(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	var nodeDTOs []*dto.GraphNodeDTO
	for _, n := range res {
		nodeDTOs = append(nodeDTOs, h.mapNode(n))
	}
	response.JSON(w, http.StatusOK, nodeDTOs, nil)
}
