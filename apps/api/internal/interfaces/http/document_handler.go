package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"company-brain/api/internal/ai/prompts"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/lifecycle"
	"company-brain/api/internal/application/provenance"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/governance/labels"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	commitmentPkg "company-brain/api/internal/intelligence/memory/commitment"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/metering"
	appErrors "company-brain/api/internal/shared/errors"
	"company-brain/api/internal/shared/pagination"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const maxUploadMemory = 10 << 20 // 10 MB

// noteExtensions are the storage-path extensions eligible for the block
// editor: manually created notes, individually uploaded .md/.txt files, and
// bulk-imported files all land here.
var noteExtensions = map[string]bool{".md": true, ".markdown": true, ".txt": true}

// contentEditable reports whether a document's content can be edited with
// the block editor. Scoped to plain markdown/text-sourced documents only —
// PDFs, DOCX, and URL captures stay read-only, since editing someone else's
// captured content would silently diverge from its source.
func contentEditable(doc *entities.Document) bool {
	if doc.SourceURL != nil && *doc.SourceURL != "" {
		return false
	}
	return noteExtensions[strings.ToLower(filepath.Ext(doc.StoragePath))]
}

type DocumentHandler struct {
	ingestionSvc  *services.DocumentIngestionService
	docRepo       repositories.DocumentRepository
	jobRepo       repositories.ProcessingJobRepository
	analysisRepo  repositories.AIAnalysisResultRepository // optional — card summaries
	evidenceRepo  repositories.EvidenceRepository         // optional — the Reader tab's full text
	entityRepo    repositories.AIEntityRepository         // optional — the Library card list's connection-count sort
	spaces        *spaces.Service                         // optional — ADR-010 space visibility on reads
	modelProvider aiProviders.ModelProvider               // optional — "Write with Breno" note assist
	graphRepo     repositories.KnowledgeGraphRepository   // optional — manual document links in the Knowledge Map
	labelEnforcer *labels.Enforcer                        // optional — Phase 3 sensitivity gate (arch §3)
	memEngine     *memoryApp.MemoryEngine                 // optional — P1 Personal Memory Auto-Ingestion
	meterSvc      *metering.Service
	log           *slog.Logger
	publicBaseURL string
	lifecycle     *lifecycle.Service // optional — trash/restore, rename/sensitivity/visibility, versions, owners
	provenance    *provenance.Store  // optional — where synced items came from (M5)
	readAccess    *access.Checker    // optional — label clearance for sensitivity changes, trash listing
}

// SetLifecycle enables trash/restore, metadata changes, note versions and
// owner names on document responses. Without it DELETE soft-deletes
// directly and the lifecycle routes answer 503.
func (h *DocumentHandler) SetLifecycle(l *lifecycle.Service) { h.lifecycle = l }

// SetProvenance enables the "source" block on document responses.
func (h *DocumentHandler) SetProvenance(p *provenance.Store) { h.provenance = p }

// SetReadAccess supplies the shared read rule (label clearance for setting a
// sensitivity, readable trash).
func (h *DocumentHandler) SetReadAccess(c *access.Checker) { h.readAccess = c }

// SetMemoryEngine supplies the personal intelligence memory engine for auto-recording captures.
func (h *DocumentHandler) SetMemoryEngine(eng *memoryApp.MemoryEngine) { h.memEngine = eng }

// SetPublicBaseURL supplies the frontend origin for building share URLs.
func (h *DocumentHandler) SetPublicBaseURL(url string) { h.publicBaseURL = url }

// SetSpaces enables ADR-010 space-visibility enforcement on document reads.
func (h *DocumentHandler) SetSpaces(s *spaces.Service) { h.spaces = s }

// SetAnalysisRepo supplies the summaries a card shows. Without it cards still
// render, just without their brief.
func (h *DocumentHandler) SetAnalysisRepo(r repositories.AIAnalysisResultRepository) {
	h.analysisRepo = r
}

// SetEntityRepo supplies each card's extracted-entity count for the Library
// list's connection-count sort. Without it cards still render, just without
// that sort axis (word_count/updated_at/title sorting is unaffected).
func (h *DocumentHandler) SetEntityRepo(r repositories.AIEntityRepository) {
	h.entityRepo = r
}

// SetEvidenceRepo supplies the extracted text the Reader tab renders.
func (h *DocumentHandler) SetEvidenceRepo(r repositories.EvidenceRepository) {
	h.evidenceRepo = r
}

// SetModelProvider enables "Write with Breno" in the note editor. Without it,
// WriteAssist degrades to a 503 rather than the whole handler failing to
// construct.
func (h *DocumentHandler) SetModelProvider(p aiProviders.ModelProvider) {
	h.modelProvider = p
}

// SetGraphRepo enables manual document links to also register as a
// (:Document)-[:LINKED_TO]->(:Document) edge in the Knowledge Map. Without
// it, links still work in the Connections tab (Postgres is the source of
// truth for CreateLink/ListLinks) — they just won't appear in the graph view.
func (h *DocumentHandler) SetGraphRepo(g repositories.KnowledgeGraphRepository) {
	h.graphRepo = g
}

// SetLabelEnforcer enables Phase 3 sensitivity checks on document reads.
// Without it reads degrade to org-only isolation (pre-070 compat).
func (h *DocumentHandler) SetLabelEnforcer(e *labels.Enforcer) { h.labelEnforcer = e }

func NewDocumentHandler(
	ingestionSvc *services.DocumentIngestionService,
	docRepo repositories.DocumentRepository,
	jobRepo repositories.ProcessingJobRepository,
	meterSvc *metering.Service,
	log *slog.Logger,
) *DocumentHandler {
	return &DocumentHandler{
		ingestionSvc: ingestionSvc,
		docRepo:      docRepo,
		jobRepo:      jobRepo,
		meterSvc:     meterSvc,
		log:          log,
	}
}

// Upload handles POST /api/v1/documents/upload
func (h *DocumentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	extendUploadReadDeadline(w)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30) // hard cap: 1 GiB per upload request

	if err := r.ParseMultipartForm(maxUploadMemory); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_FORM", "invalid multipart form data", nil)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "MISSING_FILE", "missing 'file' field in form data", nil)
		return
	}
	defer file.Close()

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	if allowed, _, err := h.meterSvc.CheckCap(ctx, orgID, "upload"); err != nil {
		h.log.Error("failed to check upload cap", "error", err, "org_id", orgID)
	} else if !allowed {
		response.Error(w, http.StatusTooManyRequests, "PLAN_LIMIT", "You have reached the monthly upload limit on the Solo plan. Move to the Team plan for unlimited uploads.", nil)
		return
	}

	ctx, ok = withCreateAttribution(w, r, ctx, r.FormValue("visibility"), r.FormValue("source_type"))
	if !ok {
		return
	}

	uploadSource := sources.NewUploadSource(
		orgID,
		header.Filename,
		header.Header.Get("Content-Type"),
		header.Size,
		io.Reader(file),
	)

	result, err := h.ingestionSvc.Ingest(ctx, uploadSource)
	if err != nil {
		h.log.Error("ingestion failed", "error", err, "filename", header.Filename)
		response.Error(w, http.StatusBadRequest, "INGESTION_FAILED", err.Error(), nil)
		return
	}

	// Personal Memory Auto-Ingestion & Commitment Detection (P1 MVP)
	if h.memEngine != nil && h.evidenceRepo != nil {
		go func(docID, filename, mimeType string, reqCtx *types.RequestContext) { // #nosec G118 -- detached background work intentionally outlives the request
			bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			extractedText, _, err := h.evidenceRepo.GetContentByDocument(bgCtx, docID)
			if err != nil || strings.TrimSpace(extractedText) == "" {
				return
			}

			orgUUID, _ := uuid.Parse(orgID)
			var userUUID uuid.UUID
			if reqCtx != nil && reqCtx.Identity != nil {
				userUUID = reqCtx.Identity.UserID
			}

			// 1. Natural Language Commitment Detection
			detected, due := commitmentPkg.DetectCommitment(extractedText)
			if detected {
				env := memoryDom.Envelope{
					WorkspaceID: orgUUID,
					OwnerID:     &userUUID,
					Scope:       memoryDom.ScopePrivate,
					Category:    memoryDom.CategoryWhatIPromised,
					Sensitivity: "internal",
				}
				prov := memoryDom.Provenance{
					CreatedBy:   userUUID,
					DocumentID:  docID,
					Reason:      "document_commitment_detection",
					ConnectorID: "upload",
				}
				_, _ = commitmentPkg.StoreCommitmentWithArtifact(bgCtx, h.memEngine, env, extractedText, due, prov, docID, filename)
			} else {
				// 2. Personal Memory Taxonomy Auto-Classification (defaults to what_i_know for screenshots/docs)
				category := memoryDom.CategoryWhatIKnow
				env := memoryDom.Envelope{
					WorkspaceID: orgUUID,
					OwnerID:     &userUUID,
					Scope:       memoryDom.ScopePrivate,
					Category:    category,
					Sensitivity: "internal",
				}
				prov := memoryDom.Provenance{
					CreatedBy:   userUUID,
					DocumentID:  docID,
					Reason:      "document_capture",
					ConnectorID: "upload",
				}
				val, _ := json.Marshal(map[string]any{
					"filename":  filename,
					"mime_type": mimeType,
					"text":      extractedText,
					"doc_id":    docID,
				})
				key := "doc:" + docID
				_ = h.memEngine.ObserveWithEnvelope(bgCtx, orgUUID, memoryDom.LayerLongTerm, key, val, prov, env)
			}
		}(result.ID, header.Filename, header.Header.Get("Content-Type"), types.FromContext(ctx))
	}

	response.JSON(w, http.StatusCreated, result, nil)
}

// uploadSourceTypes are the source types a client may claim for an upload:
// the web/mobile capture page saves notes, voice transcripts and photo
// descriptions through the upload path.
var uploadSourceTypes = map[string]bool{
	docattr.SourceUpload: true, docattr.SourceNote: true, docattr.SourceVoice: true, docattr.SourcePhoto: true,
}

// withCreateAttribution validates the optional create-time visibility and
// source_type a client sent and pins them (plus the request user as
// creator, by default) on ctx for the ingestion services. Writes a 400 and
// returns ok=false for invalid values.
func withCreateAttribution(w http.ResponseWriter, r *http.Request, ctx context.Context, visibility, sourceType string) (context.Context, bool) {
	vis, ok := docattr.NormalizeVisibility(visibility)
	if !ok {
		response.Error(w, http.StatusBadRequest, "INVALID_VISIBILITY", "visibility must be 'workspace' or 'private'", nil)
		return ctx, false
	}
	if vis == docattr.VisibilityPrivate && userIDFromRequest(r) == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_VISIBILITY", "a private item needs a signed-in owner", nil)
		return ctx, false
	}
	ctx = docattr.WithVisibility(ctx, vis)
	if st := strings.TrimSpace(sourceType); st != "" {
		if !uploadSourceTypes[st] {
			response.Error(w, http.StatusBadRequest, "INVALID_SOURCE_TYPE", "source_type must be one of upload, note, voice, photo", nil)
			return ctx, false
		}
		ctx = docattr.WithSourceType(ctx, st)
	}
	return ctx, true
}

// roleIDsFromRequest extracts role UUIDs from the authenticated identity.
func roleIDsFromRequest(r *http.Request) []uuid.UUID {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return nil
	}
	var out []uuid.UUID
	for _, ro := range reqCtx.Identity.Roles {
		if ro.ID != uuid.Nil {
			out = append(out, ro.ID)
		}
	}
	return out
}

// enforceDocumentSensitivity checks Phase 3 label grant for doc.Sensitivity.
// Returns true if allowed, false + 403 already written is caller's choice.
// For existence-leak safety, confidential+ denied returns 404, not 403, unless
// the doc is public/internal (which are always readable).
func (h *DocumentHandler) enforceDocumentSensitivity(w http.ResponseWriter, r *http.Request, doc *entities.Document) bool {
	if h.labelEnforcer == nil || doc == nil {
		return true
	}
	sens := doc.Sensitivity
	if sens == "" {
		sens = "internal"
	}
	if sens == "public" || sens == "internal" {
		return true
	}
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return false
	}
	wsID := reqCtx.Identity.OrganizationID
	if wsID == uuid.Nil {
		if parsed, err := uuid.Parse(doc.OrgID); err == nil {
			wsID = parsed
		}
	}
	if err := h.labelEnforcer.EnforceRead(r.Context(), wsID, reqCtx.Identity.UserID, roleIDsFromRequest(r), sens); err != nil {
		response.Error(w, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
		return false
	}
	return true
}

// GetDocument handles GET /api/v1/documents/{id}
func (h *DocumentHandler) GetDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	if !h.enforceDocumentSensitivity(w, r, doc) {
		return
	}

	// ADR-010: restricted-space documents 404 for non-members — existence is
	// not leaked.
	role, manager := workspaceRole(r), isOrgAdmin(r)
	access := spaces.DocAccess{Found: true, Readable: true}
	if h.spaces != nil {
		a, serr := h.spaces.DocumentAccess(ctx, orgID, id, userIDFromRequest(r), role, manager)
		if serr != nil || !a.Readable {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
		access = a
	} else {
		access = fallbackDocAccess(r, doc, role, manager)
		if !access.Readable {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
			return
		}
	}

	response.JSON(w, http.StatusOK, h.documentResponse(ctx, orgID, doc, access), nil)
}

// documentResponse renders one document with what the caller may do to it.
func (h *DocumentHandler) documentResponse(ctx context.Context, orgID string, doc *entities.Document, access spaces.DocAccess) dto.DocumentResponse {
	resp := dto.DocumentResponse{
		ID:              doc.ID,
		OrgID:           doc.OrgID,
		Title:           doc.Title,
		Status:          doc.Status,
		ContentHash:     doc.ContentHash,
		CreatedAt:       doc.CreatedAt,
		UpdatedAt:       doc.UpdatedAt,
		Tags:            doc.Tags,
		ContentEditable: contentEditable(doc),
		CanEdit:         access.Writable,
		CanDelete:       access.Deletable,
		IsOwner:         access.IsCreator,
		DocumentMeta:    h.documentMeta(ctx, []*entities.Document{doc})[doc.ID],
	}
	if resp.Tags == nil {
		resp.Tags = []string{}
	}
	resp.ProcessingInfo = processingInfo(doc, nil)
	if h.jobRepo != nil {
		if job, jerr := h.jobRepo.GetByDocumentID(ctx, doc.ID); jerr == nil && job.OrgID == orgID {
			resp.ProcessingInfo = processingInfo(doc, job)
		}
	}
	if doc.SourceURL != nil {
		resp.SourceURL = *doc.SourceURL
	}
	if doc.ThumbnailURL != nil {
		resp.ThumbnailURL = *doc.ThumbnailURL
	}
	if h.provenance != nil {
		if srcs, err := h.provenance.Lookup(ctx, orgID, []string{doc.ID}); err != nil {
			h.log.Warn("could not load document provenance", "doc_id", doc.ID, "error", err)
		} else if src, ok := srcs[doc.ID]; ok {
			resp.Source = src.Ref()
		}
	}
	return resp
}

// documentMeta is each document's ownership, visibility, sensitivity, space
// and original file metadata, with owner names resolved in one query.
func (h *DocumentHandler) documentMeta(ctx context.Context, docs []*entities.Document) map[string]dto.DocumentMeta {
	out := make(map[string]dto.DocumentMeta, len(docs))
	var owners map[string]lifecycle.Owner
	if h.lifecycle != nil {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			if d.CreatedBy != nil {
				ids = append(ids, *d.CreatedBy)
			}
		}
		if len(ids) > 0 {
			var err error
			if owners, err = h.lifecycle.Owners(ctx, ids); err != nil {
				h.log.Warn("could not resolve document owners", "error", err)
			}
		}
	}
	for _, d := range docs {
		m := dto.DocumentMeta{
			Visibility:       d.Visibility,
			Sensitivity:      d.Sensitivity,
			SourceType:       deref(d.SourceType),
			OriginalFilename: deref(d.OriginalFilename),
			MimeType:         deref(d.MimeType),
			SizeBytes:        d.SizeBytes,
			SpaceID:          deref(d.SpaceID),
		}
		if m.Visibility == "" {
			m.Visibility = docattr.VisibilityWorkspace
		}
		if m.Sensitivity == "" {
			m.Sensitivity = "internal"
		}
		if d.CreatedBy != nil {
			o := &dto.OwnerRef{ID: *d.CreatedBy}
			if named, ok := owners[*d.CreatedBy]; ok {
				o.Name = named.Name
			}
			m.Owner = o
		}
		out[d.ID] = m
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// GetText handles GET /api/v1/documents/{id}/text — the Reader tab's full
// extracted text, as opposed to the Notebook tab's AI-written summary.
func (h *DocumentHandler) GetText(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	if !h.enforceDocumentSensitivity(w, r, doc) {
		return
	}

	if h.evidenceRepo == nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "text": ""}, nil)
		return
	}

	evidence, err := h.evidenceRepo.ListByDocument(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load document text", nil)
		return
	}

	var sb strings.Builder
	for i, e := range evidence {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		sb.WriteString(e.ExtractedText)
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "text": sb.String()}, nil)
}

// GetContent handles GET /api/v1/documents/{id}/content — the block
// editor's load path. Distinct from GetText: this returns the saved block
// JSON (when present) alongside the plain-text fallback so the editor can
// parse markdown into blocks the first time a note is opened. 403s for
// documents the block editor doesn't apply to (see contentEditable).
func (h *DocumentHandler) GetContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	if !h.enforceDocumentSensitivity(w, r, doc) {
		return
	}
	if !contentEditable(doc) {
		response.Error(w, http.StatusForbidden, "NOT_EDITABLE", "this item's content is not editable", nil)
		return
	}

	if h.evidenceRepo == nil {
		response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "plain_text": "", "content_json": nil}, nil)
		return
	}

	plainText, contentJSON, err := h.evidenceRepo.GetContentByDocument(ctx, id)
	if err != nil {
		if errors.Is(err, appErrors.ErrNotFound) {
			response.JSON(w, http.StatusOK, map[string]interface{}{"document_id": id, "plain_text": "", "content_json": nil}, nil)
			return
		}
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load document content", nil)
		return
	}

	var rawJSON json.RawMessage
	if contentJSON != nil {
		rawJSON = json.RawMessage(*contentJSON)
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{
		"document_id":  id,
		"plain_text":   plainText,
		"content_json": rawJSON,
	}, nil)
}

// UpdateContent handles PATCH /api/v1/documents/{id}/content — the block
// editor's save path. Saving re-queues AI processing so embeddings, tags,
// and the summary catch up to the edit; the pipeline reruns against the
// same evidence row and is safe to repeat (entities/relations are cleared
// and rebuilt per document, embeddings upsert by chunk index) — skipped
// entirely for a blank note so clearing content doesn't queue a doomed run.
func (h *DocumentHandler) UpdateContent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	if !h.enforceDocumentSensitivity(w, r, doc) {
		return
	}
	if !contentEditable(doc) {
		response.Error(w, http.StatusForbidden, "NOT_EDITABLE", "this item's content is not editable", nil)
		return
	}
	// An access token edits only notes its owner created; teammates' notes
	// need a signed-in session.
	if rc := types.FromContext(ctx); rc != nil && rc.Identity != nil && rc.Identity.APIToken != nil {
		if doc.CreatedBy == nil || *doc.CreatedBy != rc.Identity.UserID.String() {
			response.Error(w, http.StatusForbidden, "TOKEN_OWN_NOTES_ONLY", "an access token can only edit notes its owner created", nil)
			return
		}
	}

	var req struct {
		PlainText   string          `json:"plain_text"`
		ContentJSON json.RawMessage `json:"content_json"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	if h.evidenceRepo == nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "content storage unavailable", nil)
		return
	}

	contentJSON := "null"
	if len(req.ContentJSON) > 0 {
		contentJSON = string(req.ContentJSON)
	}
	version, err := h.saveContent(ctx, orgID, id, userIDFromRequest(r), req.PlainText, contentJSON)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to save content", nil)
		return
	}
	out := map[string]interface{}{"id": id, "updated_at": time.Now()}
	if version > 0 {
		out["previous_version"] = version
	}
	response.JSON(w, http.StatusOK, out, nil)
}

// saveContent replaces a note's text (the newest evidence row — the one the
// processing pipeline indexes), keeping the text it replaces as a version
// when it changed, and re-queues full re-indexing (chunks are rebuilt and
// stale ones pruned). Returns the saved version number (0: none saved).
func (h *DocumentHandler) saveContent(ctx context.Context, orgID, id, editorID, plainText, contentJSON string) (int, error) {
	version := 0
	if h.lifecycle != nil {
		prevText, prevJSON, err := h.evidenceRepo.GetContentByDocument(ctx, id)
		if err != nil && !errors.Is(err, appErrors.ErrNotFound) {
			return 0, err
		}
		if err == nil && prevText != plainText {
			pj := ""
			if prevJSON != nil {
				pj = *prevJSON
			}
			if version, err = h.lifecycle.SaveVersion(ctx, orgID, id, editorID, prevText, pj); err != nil {
				return 0, err
			}
		}
	}
	if err := h.evidenceRepo.UpdateContent(ctx, id, plainText, contentJSON); err != nil {
		return 0, err
	}
	if strings.TrimSpace(plainText) != "" && h.jobRepo != nil {
		now := time.Now()
		job := &entities.ProcessingJob{
			ID:        uuid.New().String(),
			DocID:     id,
			OrgID:     orgID,
			Status:    "queued",
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := h.jobRepo.Create(ctx, job); err != nil {
			h.log.Warn("failed to queue reprocessing after content edit", "doc_id", id, "error", err)
		}
	}
	return version, nil
}

// maxWriteAssistInstruction bounds the one-line instruction "Write with
// Breno" sends — this is a quick note-writing nudge, not a chat turn, so an
// unbounded prompt isn't a use case worth paying the token cost for.
const maxWriteAssistInstruction = 500

// WriteAssist handles POST /api/v1/documents/{id}/write-assist — "Write with
// Breno" in the note editor. Takes a one-line instruction, generates
// Markdown grounded in whatever the note already contains, and returns it as
// plain markdown for the frontend to parse into real BlockNote blocks
// (headings/lists/checklists) via tryParseMarkdownToBlocks, rather than a
// flat paragraph of text.
func (h *DocumentHandler) WriteAssist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}
	if !contentEditable(doc) {
		response.Error(w, http.StatusForbidden, "NOT_EDITABLE", "this item's content is not editable", nil)
		return
	}

	var req struct {
		Instruction string `json:"instruction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}
	instruction := strings.TrimSpace(req.Instruction)
	if instruction == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "instruction is required", nil)
		return
	}
	if len(instruction) > maxWriteAssistInstruction {
		instruction = instruction[:maxWriteAssistInstruction]
	}

	if h.modelProvider == nil {
		response.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "the writing assistant is not configured", nil)
		return
	}

	var existing string
	if h.evidenceRepo != nil {
		if plainText, _, cerr := h.evidenceRepo.GetContentByDocument(ctx, id); cerr == nil {
			existing = plainText
		}
	}

	p := prompts.BuildNoteWriterPrompt(instruction, existing)
	resp, err := h.modelProvider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		MaxTokens:    1200,
		Temperature:  0.6,
	})
	if err != nil {
		h.log.Error("write-assist generation failed", "doc_id", id, "error", err)
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not generate content", nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{"content": resp.Content}, nil)
}

// UpdateTags handles PATCH /api/v1/documents/{id}/tags.
func (h *DocumentHandler) UpdateTags(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	var req struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "unable to parse request JSON", nil)
		return
	}

	if err := h.docRepo.UpdateTags(ctx, id, orgID, req.Tags); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	if req.Tags == nil {
		req.Tags = []string{}
	}
	response.JSON(w, http.StatusOK, map[string]interface{}{"id": id, "tags": req.Tags}, nil)
}

// readableDocs drops documents the requester may not read (ADR-010). Pages can
// come back short — correctness over cosmetic pagination.
//
// Every listing route goes through here rather than repeating the filter: a
// second copy is how one of them eventually forgets to filter at all.
func (h *DocumentHandler) readableDocs(ctx context.Context, r *http.Request, orgID string, docs []*entities.Document) ([]*entities.Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}
	if h.spaces != nil {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		readable, err := h.spaces.FilterReadable(ctx, orgID, userIDFromRequest(r), ids)
		if err != nil {
			return nil, err
		}
		visible := docs[:0]
		for _, d := range docs {
			if readable[d.ID] {
				visible = append(visible, d)
			}
		}
		docs = visible
	} else {
		visible := docs[:0]
		for _, d := range docs {
			if d.Visibility != "private" || isDocCreator(r, d) {
				visible = append(visible, d)
			}
		}
		docs = visible
	}
	return h.filterBySensitivity(r, docs), nil
}

func (h *DocumentHandler) filterBySensitivity(r *http.Request, docs []*entities.Document) []*entities.Document {
	if h.labelEnforcer == nil {
		return docs
	}
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		return docs
	}
	wsID := reqCtx.Identity.OrganizationID
	if wsID == uuid.Nil {
		return docs
	}
	roleIDs := roleIDsFromRequest(r)
	out := docs[:0]
	for _, d := range docs {
		sens := d.Sensitivity
		if sens == "" {
			sens = "internal"
		}
		if sens == "public" || sens == "internal" {
			out = append(out, d)
			continue
		}
		if err := h.labelEnforcer.EnforceRead(r.Context(), wsID, reqCtx.Identity.UserID, roleIDs, sens); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// CardResponse is one card on the personal home: the saved thing, as something
// to look at rather than a row in a file table.
type CardResponse struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Status          string    `json:"status"`
	Summary         string    `json:"summary,omitempty"`
	SourceURL       string    `json:"source_url,omitempty"`
	ThumbnailURL    string    `json:"thumbnail_url,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	WordCount       int       `json:"word_count,omitempty"`
	ConnectionCount int       `json:"connection_count,omitempty"`
	Tags            []string  `json:"tags"`
	dto.DocumentMeta
	dto.ProcessingInfo
}

// ListCards handles GET /api/v1/documents/cards.
//
// It is the documents list plus the one thing a card cannot be drawn without:
// its summary. Summaries are fetched for the whole page in one query, because a
// card list asking per card would issue a query per tile.
func (h *DocumentHandler) ListCards(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	page := pagination.Parse(r)
	docs, ok := h.listPage(w, r, orgID, page)
	if !ok {
		return
	}
	scanned := len(docs)

	docs, err := h.readableDocs(ctx, r, orgID, docs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to apply space visibility", nil)
		return
	}

	summaries := map[string]string{}
	if h.analysisRepo != nil && len(docs) > 0 {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		// A card without its summary is still a card; failing the page would
		// be worse than showing it thin.
		if found, serr := h.analysisRepo.SummariesForDocs(ctx, ids); serr == nil {
			summaries = found
		} else {
			h.log.Warn("could not load card summaries", "error", serr)
		}
	}

	wordCounts := map[string]int{}
	if h.evidenceRepo != nil && len(docs) > 0 {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		// A card without a read-time estimate is still a card — same
		// degrade-gracefully shape as the summary lookup above.
		if found, werr := h.evidenceRepo.WordCountsForDocs(ctx, ids); werr == nil {
			wordCounts = found
		} else {
			h.log.Warn("could not load card word counts", "error", werr)
		}
	}

	connectionCounts := map[string]int{}
	if h.entityRepo != nil && len(docs) > 0 {
		ids := make([]string, 0, len(docs))
		for _, d := range docs {
			ids = append(ids, d.ID)
		}
		if found, cerr := h.entityRepo.CountsForDocs(ctx, ids); cerr == nil {
			connectionCounts = found
		} else {
			h.log.Warn("could not load card connection counts", "error", cerr)
		}
	}

	jobs := h.latestJobs(ctx, docs)
	meta := h.documentMeta(ctx, docs)

	cards := make([]CardResponse, 0, len(docs))
	for _, d := range docs {
		tags := d.Tags
		if tags == nil {
			tags = []string{}
		}
		c := CardResponse{
			ID:              d.ID,
			Title:           d.Title,
			Status:          d.Status,
			Summary:         summaries[d.ID],
			CreatedAt:       d.CreatedAt,
			UpdatedAt:       d.UpdatedAt,
			WordCount:       wordCounts[d.ID],
			ConnectionCount: connectionCounts[d.ID],
			Tags:            tags,
			DocumentMeta:    meta[d.ID],
			ProcessingInfo:  processingInfo(d, jobs[d.ID]),
		}
		if d.SourceURL != nil {
			c.SourceURL = *d.SourceURL
		}
		if d.ThumbnailURL != nil {
			c.ThumbnailURL = *d.ThumbnailURL
		}
		cards = append(cards, c)
	}
	response.JSON(w, http.StatusOK, cards, pageMeta(page, scanned, len(cards)))
}

// ListDocuments handles GET /api/v1/documents
func (h *DocumentHandler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	page := pagination.Parse(r)
	docs, ok := h.listPage(w, r, orgID, page)
	if !ok {
		return
	}
	scanned := len(docs)

	docs, err := h.readableDocs(ctx, r, orgID, docs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to apply space visibility", nil)
		return
	}

	jobs := h.latestJobs(ctx, docs)
	meta := h.documentMeta(ctx, docs)
	results := make([]dto.DocumentResponse, 0, len(docs))
	for _, doc := range docs {
		tags := doc.Tags
		if tags == nil {
			tags = []string{}
		}
		item := dto.DocumentResponse{
			ID:              doc.ID,
			OrgID:           doc.OrgID,
			Title:           doc.Title,
			Status:          doc.Status,
			ContentHash:     doc.ContentHash,
			CreatedAt:       doc.CreatedAt,
			UpdatedAt:       doc.UpdatedAt,
			Tags:            tags,
			ContentEditable: contentEditable(doc),
			IsOwner:         isDocCreator(r, doc),
			DocumentMeta:    meta[doc.ID],
			ProcessingInfo:  processingInfo(doc, jobs[doc.ID]),
		}
		if doc.SourceURL != nil {
			item.SourceURL = *doc.SourceURL
		}
		results = append(results, item)
	}
	response.JSON(w, http.StatusOK, results, pageMeta(page, scanned, len(results)))
}

// DeleteDocument handles DELETE /api/v1/documents/{id}
func (h *DocumentHandler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	// Ownership check before mutation — Delete itself is not org-scoped.
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found or already deleted", nil)
		return
	}

	// Moves the item to the trash (restorable for 30 days, then purged).
	if h.lifecycle != nil {
		if err := h.lifecycle.Trash(ctx, orgID, id, userIDFromRequest(r)); err != nil {
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found or already deleted", nil)
			return
		}
	} else if err := h.docRepo.Delete(ctx, id); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found or already deleted", nil)
		return
	}

	response.JSON(w, http.StatusOK, dto.DeleteResponse{Message: "Moved to trash — restorable for 30 days"}, nil)
}

// CreateShare handles POST /api/v1/documents/{id}/share — mints (or returns
// the existing) public share link for a library item, mirroring the quiz
// package's "Share Challenge" pattern exactly.
func (h *DocumentHandler) CreateShare(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	token, err := h.docRepo.CreateShare(ctx, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not create share link", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{
		"token": token,
		"url":   h.publicBaseURL + "/library/shared/" + token,
	}, nil)
}

// linkedDocSummary is what ListLinks returns per linked item — enough for
// the Connections tab's "Linked by you" section to render a clickable card
// without a second round trip per item.
type linkedDocSummary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// CreateLink handles POST /api/v1/documents/{id}/links {target_id} — a
// user-curated link between two of their own library items, distinct from
// the AI-inferred Connections a document already shows.
func (h *DocumentHandler) CreateLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	var req struct {
		TargetID string `json:"target_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetID == "" {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "target_id is required", nil)
		return
	}
	if req.TargetID == id {
		response.Error(w, http.StatusBadRequest, "INVALID_BODY", "a document cannot be linked to itself", nil)
		return
	}
	// The target must belong to the same org too — 404, not 403, so a
	// cross-tenant id doesn't confirm its own existence.
	if _, err := h.docRepo.GetByIDForOrg(ctx, req.TargetID, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "target document not found", nil)
		return
	}

	userID := userIDFromRequest(r)
	if err := h.docRepo.CreateLink(ctx, orgID, userID, id, req.TargetID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not create link", nil)
		return
	}
	if h.graphRepo != nil {
		if err := h.graphRepo.CreateDocumentLink(ctx, id, req.TargetID); err != nil {
			h.log.Warn("document link created in postgres but not neo4j", "doc_id", id, "target_id", req.TargetID, "error", err)
		}
	}
	response.JSON(w, http.StatusCreated, map[string]string{"target_id": req.TargetID}, nil)
}

// DeleteLink handles DELETE /api/v1/documents/{id}/links/{target_id}.
func (h *DocumentHandler) DeleteLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	targetID := chi.URLParam(r, "target_id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	if err := h.docRepo.DeleteLink(ctx, orgID, id, targetID); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not remove link", nil)
		return
	}
	if h.graphRepo != nil {
		if err := h.graphRepo.DeleteDocumentLink(ctx, id, targetID); err != nil {
			h.log.Warn("document link removed in postgres but not neo4j", "doc_id", id, "target_id", targetID, "error", err)
		}
	}
	response.JSON(w, http.StatusOK, map[string]string{"target_id": targetID}, nil)
}

// ListLinks handles GET /api/v1/documents/{id}/links — the manually-linked
// items the Connections tab's "Linked by you" section renders.
func (h *DocumentHandler) ListLinks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}
	if _, err := h.docRepo.GetByIDForOrg(ctx, id, orgID); err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	ids, err := h.docRepo.LinkedDocumentIDs(ctx, orgID, id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not load links", nil)
		return
	}

	summaries := make([]linkedDocSummary, 0, len(ids))
	for _, linkedID := range ids {
		doc, err := h.docRepo.GetByIDForOrg(ctx, linkedID, orgID)
		if err != nil {
			continue // a deleted-but-not-yet-unlinked document is skipped, not fatal
		}
		summaries = append(summaries, linkedDocSummary{ID: doc.ID, Title: doc.Title})
	}
	response.JSON(w, http.StatusOK, summaries, nil)
}

// GetSharedDocument handles GET /api/v1/documents/shared/{token} — public,
// no-auth read of a shared library item. The token is the entire access
// control (no org scoping on this read), same documented tradeoff as the
// quiz package's GetSharedQuiz.
func (h *DocumentHandler) GetSharedDocument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	token := chi.URLParam(r, "token")

	doc, err := h.docRepo.GetByShareToken(ctx, token)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "shared item not found", nil)
		return
	}

	text := ""
	if h.evidenceRepo != nil {
		if extractedText, _, cerr := h.evidenceRepo.GetContentByDocument(ctx, doc.ID); cerr == nil {
			text = extractedText
		}
	}

	tags := doc.Tags
	if tags == nil {
		tags = []string{}
	}
	response.JSON(w, http.StatusOK, dto.SharedDocumentResponse{
		Title:     doc.Title,
		Tags:      tags,
		CreatedAt: doc.CreatedAt,
		Text:      text,
	}, nil)
}

// GetDocumentStatus handles GET /api/v1/documents/{id}/status
func (h *DocumentHandler) GetDocumentStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "id")

	orgID, ok := orgFromRequest(r)
	if !ok {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Missing tenant identity", nil)
		return
	}

	doc, err := h.docRepo.GetByIDForOrg(ctx, id, orgID)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "document not found", nil)
		return
	}

	statusResp := dto.StatusResponse{
		DocumentID: doc.ID,
		Status:     doc.Status,
	}

	// Optionally attach the associated job ID if one exists
	job, jobErr := h.jobRepo.GetByDocumentID(ctx, id)
	if jobErr == nil && job != nil {
		statusResp.JobID = job.ID
		statusResp.LastError = job.ErrorMessage
		info := processingInfo(doc, job)
		statusResp.FailureReason = info.FailureReason
		statusResp.EnrichmentWarning = info.EnrichmentWarning
		statusResp.RetryAt = info.RetryAt
		statusResp.Attempts, statusResp.MaxAttempts = info.Attempts, info.MaxAttempts
	}

	response.JSON(w, http.StatusOK, statusResp, nil)
}

// pageMeta is the page block for a list whose rows were filtered by the
// read rule after the DB page: has_more and next_offset follow the rows
// scanned, so a page shortened by access filtering never ends paging early.
func pageMeta(page pagination.Params, scanned, returned int) pagination.Meta {
	m := page.NewMeta(scanned)
	m.Count = returned
	return m
}

// parseDocFilter reads the list filters: source_type, status, space_id, tag,
// owner (a user id or "me"), q (title contains) and updated_since (RFC 3339).
func parseDocFilter(r *http.Request) (repositories.DocumentListFilter, string) {
	q := r.URL.Query()
	f := repositories.DocumentListFilter{
		SourceType: strings.TrimSpace(q.Get("source_type")),
		Status:     strings.TrimSpace(q.Get("status")),
		SpaceID:    strings.TrimSpace(q.Get("space_id")),
		Tag:        strings.TrimSpace(q.Get("tag")),
		Query:      strings.TrimSpace(q.Get("q")),
	}
	if f.SpaceID != "" {
		if _, err := uuid.Parse(f.SpaceID); err != nil {
			return f, "space_id must be a UUID"
		}
	}
	if owner := strings.TrimSpace(q.Get("owner")); owner != "" {
		if owner == "me" {
			owner = userIDFromRequest(r)
		}
		if _, err := uuid.Parse(owner); err != nil {
			return f, "owner must be a user id or \"me\""
		}
		f.CreatedBy = owner
	}
	if v := strings.TrimSpace(q.Get("updated_since")); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return f, "updated_since must be an RFC 3339 timestamp"
		}
		f.UpdatedSince = &t
	}
	return f, ""
}

// listPage loads one DB page of documents, filtered when filters are given.
// Writes the error response and returns ok=false on failure.
func (h *DocumentHandler) listPage(w http.ResponseWriter, r *http.Request, orgID string, page pagination.Params) ([]*entities.Document, bool) {
	f, msg := parseDocFilter(r)
	if msg != "" {
		response.Error(w, http.StatusBadRequest, "INVALID_FILTER", msg, nil)
		return nil, false
	}
	var docs []*entities.Document
	var err error
	if fl, ok := h.docRepo.(repositories.DocumentFilteredLister); ok {
		docs, err = fl.ListByOrgFiltered(r.Context(), orgID, f, page.Limit, page.Offset)
	} else if f.IsZero() {
		docs, err = h.docRepo.ListByOrgPage(r.Context(), orgID, page.Limit, page.Offset)
	} else {
		response.Error(w, http.StatusBadRequest, "INVALID_FILTER", "filters are not supported here", nil)
		return nil, false
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list documents", nil)
		return nil, false
	}
	return docs, true
}
