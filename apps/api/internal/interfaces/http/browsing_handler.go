package http

import (
	"company-brain/api/internal/application/docattr"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"sort"
	"strings"

	"company-brain/api/internal/application/platform"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/repositories"
	domainSearch "company-brain/api/internal/domain/search"
	"company-brain/api/internal/featureflags"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	infraSearch "company-brain/api/internal/infrastructure/search"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/shared/response"
	"github.com/google/uuid"
)

// AugmentedBrowsingFlag gates the whole feature (PE audit items 5-6). It
// defaults OFF (featureflags.Service fails closed on an unknown key) until a
// privacy policy is published and the flag is explicitly enabled per-org —
// this ships the real implementation now, not a stub, per the decision to
// build now and gate rather than leave a half-built feature.
const AugmentedBrowsingFlag = "augmented_browsing"

const maxExcerptChars = 4000 // bounds one match request; a page body is not a document upload

// browsingTokenVerifier resolves an external bearer token to its org/user —
// the same narrow interface transport.ExternalTransport already depends on,
// so this route reuses the real, already-tested MCP token verification
// rather than a second implementation.
type browsingTokenVerifier interface {
	VerifyToken(ctx context.Context, raw string) (BrowsingIdentity, error)
}

// BrowsingIdentity is the minimal identity the extension's token resolves to.
type BrowsingIdentity struct {
	OrgID  string
	UserID string
}

type browsingIdentityKey struct{}

// RequireExtensionToken authenticates the browser extension with the same
// long-lived sirmx_mcp_* token model as /mcp/external, deliberately not the
// session JWT (the extension is a separate, less-trusted client) — and, like
// /mcp/external, sits outside the standard session middleware group.
func RequireExtensionToken(verifier browsingTokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if raw == "" || raw == r.Header.Get("Authorization") {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "a Bearer sirmx_mcp token is required", nil)
				return
			}
			ident, err := verifier.VerifyToken(r.Context(), raw)
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or revoked token", nil)
				return
			}
			ctx := context.WithValue(r.Context(), browsingIdentityKey{}, ident)
			// Scope the request's database connections to the token's org,
			// as the session middleware does for JWTs — under row-level
			// security a capture with no org context sees and writes nothing.
			if orgUUID, err := uuid.Parse(ident.OrgID); err == nil {
				ctx = postgres.WithOrgID(ctx, orgUUID)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func browsingIdentityFromRequest(r *http.Request) (BrowsingIdentity, bool) {
	ident, ok := r.Context().Value(browsingIdentityKey{}).(BrowsingIdentity)
	return ident, ok
}

// NewMCPBrowsingVerifier adapts platform.MCPTokenService (uuid.UUID-typed
// identity) to the string-typed BrowsingIdentity this package uses.
func NewMCPBrowsingVerifier(svc *platform.MCPTokenService) browsingTokenVerifier {
	return mcpBrowsingVerifierAdapter{svc: svc}
}

type mcpBrowsingVerifierAdapter struct {
	svc *platform.MCPTokenService
}

func (a mcpBrowsingVerifierAdapter) VerifyToken(ctx context.Context, raw string) (BrowsingIdentity, error) {
	ident, err := a.svc.VerifyToken(ctx, raw)
	if err != nil {
		return BrowsingIdentity{}, err
	}
	return BrowsingIdentity{OrgID: ident.OrgID.String(), UserID: ident.UserID.String()}, nil
}

// BrowsingHandler powers the browser extension's "you've saved something
// related to this page" match. No page content is ever persisted server-
// side: the excerpt is embedded in-request and discarded, only match results
// (document id, title, score) return.
type BrowsingHandler struct {
	flags        *featureflags.Service
	embedder     domainSearch.EmbeddingProvider
	similarity   *infraSearch.PostgresSimilarityProvider
	docRepo      repositories.DocumentRepository
	captureSvc   *services.CaptureService
	ingestionSvc *services.DocumentIngestionService
	memEngine    *memoryApp.MemoryEngine
	access       *access.Checker // optional — resolves role ids so role-based label grants apply
	retrier      FailedCaptureRetrier
	visionReady  bool // a vision provider can read screenshots (browsing_screenshot.go)
}

// SetRetrier re-queues a failed URL when the extension captures it again.
func (h *BrowsingHandler) SetRetrier(r FailedCaptureRetrier) { h.retrier = r }

// SetAccess lets similarity matches honour role-based sensitivity grants.
func (h *BrowsingHandler) SetAccess(c *access.Checker) { h.access = c }

func NewBrowsingHandler(
	flags *featureflags.Service,
	embedder domainSearch.EmbeddingProvider,
	similarity *infraSearch.PostgresSimilarityProvider,
	docRepo repositories.DocumentRepository,
) *BrowsingHandler {
	return &BrowsingHandler{flags: flags, embedder: embedder, similarity: similarity, docRepo: docRepo}
}

func (h *BrowsingHandler) SetCaptureService(svc *services.CaptureService) {
	h.captureSvc = svc
}

func (h *BrowsingHandler) SetIngestionService(svc *services.DocumentIngestionService) {
	h.ingestionSvc = svc
}

func (h *BrowsingHandler) SetMemoryEngine(eng *memoryApp.MemoryEngine) {
	h.memEngine = eng
}

type BrowsingCaptureRequest struct {
	URL     string   `json:"url"`
	Depth   string   `json:"depth"` // "concise" | "detailed" | "full-notes"
	Tags    []string `json:"tags,omitempty"`
	Title   string   `json:"title,omitempty"`
	Snippet string   `json:"snippet,omitempty"`
}

// Capture handles POST /api/v1/browsing/capture — invoked by the browser
// extension to save the current page or a highlighted text snippet (JSON),
// or a screenshot of the visible tab (multipart, field "file").
// Authenticated via RequireExtensionToken (sirmx_mcp_* token); everything is
// saved into the token's org. Explicit captures are deliberately not gated
// by the augmented_browsing flag — it covers only Match's passive page
// matching — and every capture kind follows that same rule.
func (h *BrowsingHandler) Capture(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ident, ok := browsingIdentityFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	// The extension authenticates with a token: its user owns what it saves.
	r = r.WithContext(docattr.WithCreator(r.Context(), ident.UserID))
	ctx = r.Context()

	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
		h.captureScreenshot(w, r, ident)
		return
	}

	var req BrowsingCaptureRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}

	if req.URL == "" && req.Snippet == "" {
		response.Error(w, http.StatusBadRequest, "MISSING_CONTENT", "either 'url' or 'snippet' must be provided", nil)
		return
	}

	if req.Depth == "" {
		req.Depth = "detailed"
	}

	// 1. Text snippet / quote capture (e.g. user selected text on page and clicked "Save selection")
	if req.Snippet != "" && h.ingestionSvc != nil {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "Web Snippet"
		}
		var content string
		if req.URL != "" {
			content = fmt.Sprintf("# %s\n\n> %s\n\nSource: %s\n", title, req.Snippet, req.URL)
		} else {
			content = fmt.Sprintf("# %s\n\n> %s\n", title, req.Snippet)
		}

		filename := fmt.Sprintf("%s.md", strings.ReplaceAll(title, "/", "-"))
		src := sources.NewUploadSource(
			ident.OrgID,
			filename,
			"text/markdown",
			int64(len(content)),
			strings.NewReader(content),
		)

		res, err := h.ingestionSvc.Ingest(docattr.WithSourceType(ctx, docattr.SourceNote), src)
		if err != nil {
			response.Error(w, http.StatusInternalServerError, "INGESTION_FAILED", err.Error(), nil)
			return
		}

		if h.memEngine != nil {
			orgUUID, _ := uuid.Parse(ident.OrgID)
			userUUID, _ := uuid.Parse(ident.UserID)
			key := "snippet:" + res.ID
			val, _ := json.Marshal(map[string]string{
				"title":   title,
				"snippet": req.Snippet,
				"url":     req.URL,
			})
			env := memoryDom.Envelope{
				WorkspaceID: orgUUID,
				OwnerID:     &userUUID,
				Scope:       memoryDom.ScopePrivate,
				Category:    memoryDom.CategoryWhatIKnow,
				Sensitivity: "internal",
			}
			prov := memoryDom.Provenance{
				CreatedBy:  userUUID,
				DocumentID: res.ID,
				Reason:     "browser_snippet_capture",
			}
			_ = h.memEngine.ObserveWithEnvelope(ctx, orgUUID, memoryDom.LayerLongTerm, key, val, prov, env)
		}

		response.JSON(w, http.StatusCreated, map[string]interface{}{
			"document_id": res.ID,
			"job_id":      res.JobID,
			"status":      res.Status,
			"type":        "snippet",
		}, nil)
		return
	}

	// 2. Full URL page capture
	if h.captureSvc == nil {
		response.Error(w, http.StatusServiceUnavailable, "CAPTURE_UNAVAILABLE", "capture service not configured", nil)
		return
	}

	doc, job, err := h.captureSvc.QueueCapture(ctx, ident.OrgID, req.URL, req.Depth, req.Tags)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrUploadLimitReached):
			response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", planLimitMessage, nil)
		case errors.Is(err, services.ErrSpotifyUnresolved), errors.Is(err, services.ErrTranscriptionUnavailable), services.IsUnsupportedContent(err):
			response.Error(w, http.StatusUnprocessableEntity, "SOURCE_UNSUPPORTED", err.Error(), nil)
		default:
			response.Error(w, http.StatusInternalServerError, "CAPTURE_FAILED", err.Error(), nil)
		}
		return
	}

	job, status := requeueIfFailed(ctx, h.retrier, ident.OrgID, doc, job)
	jobID := ""
	if job != nil {
		jobID = job.ID
	}
	response.JSON(w, http.StatusAccepted, map[string]interface{}{
		"document_id": doc.ID,
		"job_id":      jobID,
		"status":      status,
		"type":        "url",
	}, nil)
}

type matchResult struct {
	DocumentID string  `json:"document_id"`
	Title      string  `json:"title"`
	Score      float64 `json:"score"`
}

// Match handles POST /api/v1/browsing/match {url, text_excerpt} — the
// extension's content script calls this on navigation (debounced client-
// side) to ask "have I saved anything related to this page". Requires
// RequireExtensionToken to have run first.
func (h *BrowsingHandler) Match(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ident, ok := browsingIdentityFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if !h.flags.IsEnabled(ctx, ident.OrgID, AugmentedBrowsingFlag) {
		response.Error(w, http.StatusForbidden, "FEATURE_DISABLED", "augmented browsing is not enabled for this organization", nil)
		return
	}

	var req struct {
		URL         string `json:"url"`
		TextExcerpt string `json:"text_excerpt"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	excerpt := req.TextExcerpt
	if len(excerpt) > maxExcerptChars {
		excerpt = excerpt[:maxExcerptChars]
	}
	if excerpt == "" {
		response.JSON(w, http.StatusOK, []matchResult{}, nil)
		return
	}

	vector, err := h.embedder.GenerateEmbedding(ctx, excerpt)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not process this page", nil)
		return
	}

	var roleIDs []string
	if h.access != nil {
		orgUUID, oerr := uuid.Parse(ident.OrgID)
		userUUID, uerr := uuid.Parse(ident.UserID)
		if oerr == nil && uerr == nil {
			ids, rerr := h.access.ResolveRoles(ctx, orgUUID, userUUID)
			if rerr != nil {
				response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not check access", nil)
				return
			}
			roleIDs = access.RoleStrings(ids)
		}
	}
	candidates, err := h.similarity.ComputeSimilarity(ctx, vector, ident.OrgID, ident.UserID, roleIDs, nil, 20)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not search your library", nil)
		return
	}

	// Multiple chunks of the same document can each be a candidate — keep
	// only the best-scoring chunk per document before resolving titles.
	// minMatchScore is deliberately stricter than search.EvidenceThreshold
	// (0.35, used to decide whether chat has enough to answer from at all):
	// this banner interrupts a page the user didn't ask anything about, so
	// it should only fire on a genuinely relevant match, not "the closest
	// thing in a small library" noise.
	const minMatchScore = 0.6
	best := map[string]float64{}
	for _, c := range candidates {
		if c.FinalScore >= minMatchScore && c.FinalScore > best[c.DocumentID] {
			best[c.DocumentID] = c.FinalScore
		}
	}
	type scored struct {
		id    string
		score float64
	}
	var ranked []scored
	for id, score := range best {
		ranked = append(ranked, scored{id, score})
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	if len(ranked) > 3 {
		ranked = ranked[:3]
	}

	results := make([]matchResult, 0, len(ranked))
	for _, s := range ranked {
		doc, err := h.docRepo.GetByIDForOrg(ctx, s.id, ident.OrgID)
		if err != nil {
			continue
		}
		results = append(results, matchResult{DocumentID: doc.ID, Title: doc.Title, Score: s.score})
	}
	response.JSON(w, http.StatusOK, results, nil)
}
