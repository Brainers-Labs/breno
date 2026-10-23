package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/application/validators"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/infrastructure/extractor"
	"company-brain/api/internal/infrastructure/storage"
	"company-brain/api/internal/security"
	"github.com/google/uuid"
)

// Meter records per-org usage for billing (H5.4). Kept as a narrow interface
// so this package takes no dependency on the metering package.
type Meter interface {
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

// Billing charges the coin wallet for ingestion (ADR-014: "per page at cost
// × margin"). Narrow interface (satisfied structurally by *billing.Service)
// so this package takes no dependency on billing. orgID is a string here to
// match this package's own convention (sources.DocumentSource.OrgID);
// parsed to a uuid.UUID at the one call site below.
type Billing interface {
	Debit(ctx context.Context, orgID uuid.UUID, coins int64, idempotencyKey, reason string) error
}

// ingestionCoinsPerPage is provisional (ADR-014 flags the whole rate card
// as "to be tuned with real cost data") — 1 coin/page until real usage data
// justifies a different number. A doc with no detected page count (e.g. a
// plain text note) is charged the 1-coin minimum.
const ingestionCoinsPerPage = 1

// DocumentIngestionService orchestrates the full document acquisition pipeline.
// It delegates each responsibility to a focused sub-service.
type DocumentIngestionService struct {
	docRepo       repositories.DocumentRepository
	evRepo        repositories.EvidenceRepository
	validationSvc *DocumentValidationService
	dupSvc        *DuplicateDetectionService
	metaSvc       *MetadataService
	jobSvc        *ProcessingJobService
	extractorReg  extractor.Registry
	storageSvc    storage.Storage
	scanner       security.Scanner
	meter         Meter
	billing       Billing
	log           *slog.Logger
}

// SetReadAccess applies the shared read rule to hash dedupe (*access.Checker).
func (s *DocumentIngestionService) SetReadAccess(r DedupeReader) { s.dupSvc.reader = r }

// SetMeter enables usage metering on the ingestion path.
func (s *DocumentIngestionService) SetMeter(m Meter) { s.meter = m }

// SetBilling enables coin charging on the ingestion path — safe to never
// call (billing stays off, same as every other optional integration).
func (s *DocumentIngestionService) SetBilling(b Billing) { s.billing = b }

func NewDocumentIngestionService(
	docRepo repositories.DocumentRepository,
	evRepo repositories.EvidenceRepository,
	jobSvc *ProcessingJobService,
	extractorReg extractor.Registry,
	storageSvc storage.Storage,
	scanner security.Scanner,
	log *slog.Logger,
) *DocumentIngestionService {
	return &DocumentIngestionService{
		docRepo:       docRepo,
		evRepo:        evRepo,
		validationSvc: NewDocumentValidationService(),
		dupSvc:        NewDuplicateDetectionService(hashLookupFor(docRepo)),
		metaSvc:       NewMetadataService(),
		jobSvc:        jobSvc,
		extractorReg:  extractorReg,
		storageSvc:    storageSvc,
		scanner:       scanner,
		log:           log,
	}
}

// Ingest runs the full pipeline: validate → hash → deduplicate → store → extract → persist → queue
func (s *DocumentIngestionService) Ingest(ctx context.Context, source sources.DocumentSource) (*dto.UploadResponse, error) {
	// 1. Acquire from source (upload, future: gdrive, slack, notion)
	req, err := source.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("source acquisition failed: %w", err)
	}

	s.log.Info("ingestion started",
		"source", req.Source,
		"filename", req.Filename,
		"mime", req.ContentType,
		"size", req.Size,
	)

	// 2. Validate (filename, extension, size, MIME)
	if err := s.validationSvc.Validate(req); err != nil {
		s.log.Warn("document validation failed", "filename", req.Filename, "error", err)
		return nil, fmt.Errorf("validation error: %w", err)
	}

	// 3. Validate server-side MIME using magic bytes
	headerBuf := make([]byte, 512)
	n, _ := io.ReadFull(req.Reader, headerBuf)
	headerBuf = headerBuf[:n]
	detectedMIME, err := validators.DetectMIME(headerBuf, req.Filename)
	if err != nil {
		return nil, fmt.Errorf("magic bytes MIME validation failed: %w", err)
	}
	req.ContentType = detectedMIME

	// Reconstruct the reader with header bytes prepended
	fullReader := io.MultiReader(bytes.NewReader(headerBuf), req.Reader)

	// 4. Read the full stream into memory once for SHA-256 hashing
	fileBytes, err := io.ReadAll(fullReader)
	if err != nil {
		return nil, fmt.Errorf("failed to read file stream: %w", err)
	}

	// 5. Scan for malware (no-op in MVP; reserves ClamAV hook)
	safe, err := s.scanner.Scan(ctx, bytes.NewReader(fileBytes))
	if err != nil || !safe {
		return nil, fmt.Errorf("security scan failed or file is unsafe")
	}

	// 6. Compute SHA-256 hash for deduplication
	hash := fmt.Sprintf("%x", sha256.Sum256(fileBytes))
	s.log.Info("content hash computed", "hash", hash)

	// 7. Duplicate detection — within this org only. A synced item with
	// provenance is identified by (connection, external id), never by its
	// bytes: two different source items with the same text stay two items
	// (the connector sink handles re-syncs of the same item).
	prov, synced := docattr.ProvenanceFrom(ctx)
	dupResult := &DuplicateResult{}
	if !synced {
		if dupResult, err = s.dupSvc.Detect(ctx, req.OrgID, hash); err != nil {
			return nil, fmt.Errorf("duplicate detection failed: %w", err)
		}
	}
	// Detect only matches items the caller may read (private items of
	// others, restricted spaces, labels they lack never match), so an
	// unreadable copy is stored separately rather than leaked.
	attr := docattr.From(ctx)
	if dupResult.IsDuplicate && dupResult.Document.Status == "failed" {
		// Re-uploading a document whose processing failed is a retry, not a
		// duplicate: re-queue the existing document rather than pointing the
		// user back at the failure.
		return s.reprocessFailed(ctx, req, dupResult.Document, fileBytes, hash)
	}
	if dupResult.IsDuplicate {
		s.log.Info("duplicate document detected — returning existing record",
			"existing_id", dupResult.Document.ID,
			"hash", hash,
		)
		return &dto.UploadResponse{
			ID:        dupResult.Document.ID,
			Status:    dupResult.Document.Status,
			Duplicate: true,
			Metadata: dto.DocumentMetadataResponse{
				Filename:    req.Filename,
				MIMEType:    req.ContentType,
				ContentHash: hash,
				Size:        req.Size,
			},
			CreatedAt: dupResult.Document.CreatedAt,
		}, nil
	}

	// 8. Generate storage path and persist file
	storagePath := s.storageSvc.GeneratePath(req.Filename)
	written, err := s.storageSvc.Save(ctx, storagePath, bytes.NewReader(fileBytes))
	if err != nil {
		return nil, fmt.Errorf("storage write failed: %w", err)
	}
	s.log.Info("file stored", "path", storagePath, "bytes_written", written)

	// 9. Extract text using extractor registry
	ext, err := s.extractorReg.Resolve(req.ContentType)
	if err != nil {
		return nil, fmt.Errorf("no extractor available for MIME %s: %w", req.ContentType, err)
	}

	startExtract := time.Now()
	// Slow formats (a scanned PDF, a recording) are not read inside the upload
	// request: the extractor says so with ErrDeferred and the background worker
	// extracts the stored file, so a 100-page scan can't time the upload out.
	extracted, err := ext.Extract(extractor.WithDeferSlow(ctx), bytes.NewReader(fileBytes))
	deferred := errors.Is(err, extractor.ErrDeferred)
	if err != nil && !deferred {
		return nil, fmt.Errorf("text extraction failed: %w", err)
	}
	// A malformed PDF's font encoding — or its Info dict's Title/Author
	// strings — can make extraction produce text that isn't valid UTF-8;
	// sanitize both before they reach Postgres, which would otherwise reject
	// the whole insert (the raw text here, the title/author via metaSvc.Build
	// below feeding doc.Title).
	extracted.RawText = extractor.SanitizeText(extracted.RawText)
	for k, v := range extracted.Metadata {
		extracted.Metadata[k] = extractor.SanitizeText(v)
	}
	s.log.Info("text extracted",
		"words", extracted.WordCount,
		"chars", extracted.CharacterCount,
		"duration_ms", time.Since(startExtract).Milliseconds(),
	)

	// 10. Build metadata
	meta := s.metaSvc.Build(req, storagePath, hash, extracted)

	// 11. Persist document record — with who added it, how, and the
	// original file's name, type and size.
	docID := uuid.New().String()
	now := time.Now()
	sourceType := attr.SourceTypeOr(sourceTypeFor(req.Source))
	size := int64(len(fileBytes))
	doc := &entities.Document{
		ID:               docID,
		OrgID:            req.OrgID,
		Title:            meta.Title,
		ContentHash:      hash,
		StoragePath:      storagePath,
		Status:           initialStatus(deferred),
		CreatedAt:        now,
		UpdatedAt:        now,
		CreatedBy:        attr.CreatedByPtr(),
		Visibility:       attr.Visibility,
		OriginalFilename: nonEmpty(req.Filename),
		MimeType:         nonEmpty(req.ContentType),
		SizeBytes:        &size,
		SourceType:       &sourceType,
	}
	if synced {
		applyProvenance(doc, prov)
	}
	if err := s.docRepo.Create(ctx, doc); err != nil {
		return nil, fmt.Errorf("failed to persist document record: %w", err)
	}

	// 12. Persist extracted text evidence (a deferred extraction has none yet:
	// the worker writes it)
	if !deferred {
		ev := &entities.Evidence{
			ID:              uuid.New().String(),
			DocID:           docID,
			ExtractedText:   extracted.RawText,
			ConfidenceScore: 1.0,
			Metadata:        fmt.Sprintf(`{"words":%d,"chars":%d,"pages":%d}`, extracted.WordCount, extracted.CharacterCount, extracted.PageCount),
		}
		if err := s.evRepo.Create(ctx, ev); err != nil {
			return nil, fmt.Errorf("failed to persist extracted evidence: %w", err)
		}
	}

	// 13. Create processing job — INGESTION BOUNDARY
	// AI extraction, knowledge graph construction, and RAG search start in Phase 2.7.
	// This service stops here and only creates the queued job record.
	job, err := s.jobSvc.CreateSized(ctx, docID, req.OrgID, size)
	if err != nil {
		return nil, fmt.Errorf("failed to create processing job: %w", err)
	}

	// 14. Update document status to queued
	doc.Status = "queued"
	doc.UpdatedAt = time.Now()
	if err := s.docRepo.Update(ctx, doc); err != nil {
		s.log.Warn("failed to update document status to queued", "doc_id", docID, "error", err)
	}

	// Meter one billable ingestion for the org (best-effort, never fails the
	// request).
	if s.meter != nil {
		s.meter.Record(ctx, req.OrgID, "document_ingest", 1)
	}
	// Charge after success, best-effort — a failed ingestion above was never
	// persisted or charged. A deferred extraction is charged by the worker once
	// the pages have actually been read.
	if !deferred {
		s.charge(ctx, req.OrgID, docID, extracted.PageCount)
	}

	s.log.Info("ingestion completed",
		"doc_id", docID,
		"job_id", job.ID,
		"hash", hash,
	)

	return &dto.UploadResponse{
		ID:     docID,
		Status: "queued",
		JobID:  job.ID,
		Metadata: dto.DocumentMetadataResponse{
			Filename:       req.Filename,
			MIMEType:       req.ContentType,
			Size:           req.Size,
			ContentHash:    hash,
			WordCount:      extracted.WordCount,
			CharacterCount: extracted.CharacterCount,
			PageCount:      extracted.PageCount,
		},
		CreatedAt: now,
	}, nil
}

func initialStatus(deferred bool) string {
	if deferred {
		return "queued"
	}
	return "text_extracted"
}

// charge debits the wallet for a document's pages. Idempotent per document
// (the key is derived from its id), so a retried extraction never charges twice.
func (s *DocumentIngestionService) charge(ctx context.Context, orgID, docID string, pages int) {
	if s.billing == nil {
		return
	}
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return
	}
	coins := int64(pages) * ingestionCoinsPerPage
	if coins < ingestionCoinsPerPage {
		coins = ingestionCoinsPerPage
	}
	if err := s.billing.Debit(ctx, orgUUID, coins, "ingest_"+docID, "document ingestion"); err != nil {
		s.log.Warn("ingestion: failed to charge for a document", "doc_id", docID, "error", err)
	}
}

// ExtractStored reads the text of a document whose extraction was deferred at
// upload (a scanned PDF, a recording) from its stored file, and saves it as the
// document's evidence. Called by the background worker before the pipeline, so
// the slow reading never runs inside a web request. Safe to repeat: it does
// nothing when the document already has text.
func (s *DocumentIngestionService) ExtractStored(ctx context.Context, doc *entities.Document) error {
	existing, err := s.evRepo.ListByDocument(ctx, doc.ID)
	if err != nil {
		return fmt.Errorf("load evidence: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	if doc.StoragePath == "" || doc.MimeType == nil {
		return errors.New("the original file is not available to read")
	}
	rc, err := s.storageSvc.Get(ctx, doc.StoragePath)
	if err != nil {
		return fmt.Errorf("open the stored file: %w", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return fmt.Errorf("read the stored file: %w", err)
	}
	ext, err := s.extractorReg.Resolve(*doc.MimeType)
	if err != nil {
		return fmt.Errorf("no extractor available for MIME %s: %w", *doc.MimeType, err)
	}
	start := time.Now()
	extracted, err := ext.Extract(ctx, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("text extraction failed: %w", err)
	}
	extracted.RawText = extractor.SanitizeText(extracted.RawText)
	s.log.Info("deferred text extracted", "doc_id", doc.ID, "pages", extracted.PageCount,
		"words", extracted.WordCount, "duration_ms", time.Since(start).Milliseconds())
	ev := &entities.Evidence{
		ID:              uuid.New().String(),
		DocID:           doc.ID,
		ExtractedText:   extracted.RawText,
		ConfidenceScore: 1.0,
		Metadata:        fmt.Sprintf(`{"words":%d,"chars":%d,"pages":%d}`, extracted.WordCount, extracted.CharacterCount, extracted.PageCount),
	}
	if err := s.evRepo.Create(ctx, ev); err != nil {
		return fmt.Errorf("failed to persist extracted evidence: %w", err)
	}
	s.charge(ctx, doc.OrgID, doc.ID, extracted.PageCount)
	return nil
}

// DedupeVisible reports whether an existing document may be handed back as
// "already in your knowledge" to creator: anything but someone else's
// private item.
func DedupeVisible(doc *entities.Document, creator string) bool {
	if doc == nil || doc.Visibility != docattr.VisibilityPrivate {
		return true
	}
	return doc.CreatedBy != nil && creator != "" && *doc.CreatedBy == creator
}

// sourceTypeFor maps an acquisition source to a documents.source_type when
// the entry point did not set one (docattr.WithSourceType).
func sourceTypeFor(source string) string {
	switch source {
	case "upload", "":
		return docattr.SourceUpload
	case "meeting":
		return docattr.SourceMeeting
	case "whatsapp", "digest":
		return docattr.SourceNote
	case "import", "breno", "markdown", "obsidian":
		return docattr.SourceImport
	}
	return docattr.SourceConnector
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// hashLookupFor returns the repository's org-scoped hash lookup, or nil (no
// dedupe) for a repository that doesn't offer one, such as a test fake.
func hashLookupFor(repo repositories.DocumentRepository) repositories.DocumentHashLookup {
	if l, ok := repo.(repositories.DocumentHashLookup); ok {
		return l
	}
	return nil
}

// reprocessFailed re-queues an org's existing document whose processing
// failed, when the same bytes are uploaded again. The extracted text is
// restored from the new upload if the failed document has none, and a fresh
// processing job is created. Not metered or charged again: the original
// ingestion already was.
func (s *DocumentIngestionService) reprocessFailed(ctx context.Context, req *sources.AcquisitionRequest, doc *entities.Document, fileBytes []byte, hash string) (*dto.UploadResponse, error) {
	existing, err := s.evRepo.ListByDocument(ctx, doc.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to load evidence for reprocessing: %w", err)
	}
	var meta dto.DocumentMetadataResponse
	// A document whose reading was deferred has no text yet: the worker reads
	// it from the stored file, so only a document that can be read now is read here.
	if len(existing) == 0 {
		ext, err := s.extractorReg.Resolve(req.ContentType)
		if err != nil {
			return nil, fmt.Errorf("no extractor available for MIME %s: %w", req.ContentType, err)
		}
		extracted, err := ext.Extract(extractor.WithDeferSlow(ctx), bytes.NewReader(fileBytes))
		switch {
		case errors.Is(err, extractor.ErrDeferred):
			// Nothing to save now: the worker reads the stored file.
		case err != nil:
			return nil, fmt.Errorf("text extraction failed: %w", err)
		default:
			extracted.RawText = extractor.SanitizeText(extracted.RawText)
			ev := &entities.Evidence{
				ID:              uuid.New().String(),
				DocID:           doc.ID,
				ExtractedText:   extracted.RawText,
				ConfidenceScore: 1.0,
				Metadata:        fmt.Sprintf(`{"words":%d,"chars":%d,"pages":%d}`, extracted.WordCount, extracted.CharacterCount, extracted.PageCount),
			}
			if err := s.evRepo.Create(ctx, ev); err != nil {
				return nil, fmt.Errorf("failed to persist extracted evidence: %w", err)
			}
			meta.WordCount, meta.CharacterCount, meta.PageCount = extracted.WordCount, extracted.CharacterCount, extracted.PageCount
		}
	}

	job, err := s.jobSvc.Create(ctx, doc.ID, req.OrgID)
	if err != nil {
		return nil, fmt.Errorf("failed to create processing job: %w", err)
	}
	doc.Status = "queued"
	doc.UpdatedAt = time.Now()
	if err := s.docRepo.Update(ctx, doc); err != nil {
		return nil, fmt.Errorf("failed to re-queue document: %w", err)
	}
	s.log.Info("failed document re-uploaded — reprocessing", "doc_id", doc.ID, "job_id", job.ID, "hash", hash)

	meta.Filename, meta.MIMEType, meta.Size, meta.ContentHash = req.Filename, req.ContentType, req.Size, hash
	return &dto.UploadResponse{
		ID:          doc.ID,
		Status:      "queued",
		JobID:       job.ID,
		Reprocessed: true,
		Metadata:    meta,
		CreatedAt:   doc.CreatedAt,
	}, nil
}

// maxTitleLen is documents.title's width.
const maxTitleLen = 500

// applyProvenance records a synced item's source on the new documents row:
// its title at the source, its link, and the provenance columns.
func applyProvenance(doc *entities.Document, p docattr.Provenance) {
	if t := truncateRunes(extractor.SanitizeText(p.Title), maxTitleLen); t != "" {
		doc.Title = t
	}
	if p.SourceURL != "" {
		u := p.SourceURL
		doc.SourceURL = &u
	}
	sp := &entities.SourceProvenance{
		ConnectionID: p.ConnectionID,
		Provider:     p.Provider,
		ObjectType:   p.ObjectType,
		ExternalID:   p.ExternalID,
		Author:       extractor.SanitizeText(p.Author),
	}
	if !p.CreatedAt.IsZero() {
		t := p.CreatedAt
		sp.CreatedAt = &t
	}
	if !p.UpdatedAt.IsZero() {
		t := p.UpdatedAt
		sp.UpdatedAt = &t
	}
	doc.Provenance = sp
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// ReplacedContent is the outcome of ReplaceContent.
type ReplacedContent struct {
	ContentHash string
	StoragePath string
	SizeBytes   int64
	JobID       string
}

// ReplaceContent makes source's bytes the new content of an existing
// document — a synced item edited at its source. It runs the same validate →
// store → extract path as Ingest, overwrites the indexed evidence text and
// queues full re-indexing (chunks are rebuilt and stale ones pruned). The
// caller records the previous text as a version and updates the documents
// row (hash, storage path, provenance). Not metered or charged again.
func (s *DocumentIngestionService) ReplaceContent(ctx context.Context, docID string, source sources.DocumentSource) (*ReplacedContent, error) {
	req, err := source.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("source acquisition failed: %w", err)
	}
	if err := s.validationSvc.Validate(req); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}
	fileBytes, err := io.ReadAll(req.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read file stream: %w", err)
	}
	head := fileBytes
	if len(head) > 512 {
		head = head[:512]
	}
	if req.ContentType, err = validators.DetectMIME(head, req.Filename); err != nil {
		return nil, fmt.Errorf("magic bytes MIME validation failed: %w", err)
	}
	if safe, err := s.scanner.Scan(ctx, bytes.NewReader(fileBytes)); err != nil || !safe {
		return nil, fmt.Errorf("security scan failed or file is unsafe")
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(fileBytes))

	ext, err := s.extractorReg.Resolve(req.ContentType)
	if err != nil {
		return nil, fmt.Errorf("no extractor available for MIME %s: %w", req.ContentType, err)
	}
	extracted, err := ext.Extract(ctx, bytes.NewReader(fileBytes))
	if err != nil {
		return nil, fmt.Errorf("text extraction failed: %w", err)
	}
	extracted.RawText = extractor.SanitizeText(extracted.RawText)

	storagePath := s.storageSvc.GeneratePath(req.Filename)
	if _, err := s.storageSvc.Save(ctx, storagePath, bytes.NewReader(fileBytes)); err != nil {
		return nil, fmt.Errorf("storage write failed: %w", err)
	}
	if err := s.evRepo.UpdateContent(ctx, docID, extracted.RawText, "null"); err != nil {
		return nil, fmt.Errorf("failed to replace extracted evidence: %w", err)
	}
	job, err := s.jobSvc.Create(ctx, docID, req.OrgID)
	if err != nil {
		return nil, fmt.Errorf("failed to queue re-indexing: %w", err)
	}
	s.log.Info("source update re-ingested", "doc_id", docID, "job_id", job.ID, "hash", hash)
	return &ReplacedContent{ContentHash: hash, StoragePath: storagePath, SizeBytes: int64(len(fileBytes)), JobID: job.ID}, nil
}

// ExtractedText returns the text a document is currently indexed with (its
// newest evidence row), "" when it has none.
func (s *DocumentIngestionService) ExtractedText(ctx context.Context, docID string) (string, error) {
	text, _, err := s.evRepo.GetContentByDocument(ctx, docID)
	if err != nil {
		return "", err
	}
	return text, nil
}
