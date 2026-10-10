package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"company-brain/api/internal/application/collections"
	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/application/services"
	"company-brain/api/internal/application/sources"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/storage"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// Ingestor is the slice of the ingestion service an import needs. It is an
// interface so the importer can be tested without a pipeline, and so this
// package depends on the *behaviour* of ingestion — make an item, say whether
// the org already had it — rather than on its whole surface.
type Ingestor interface {
	Ingest(ctx context.Context, source sources.DocumentSource) (*dto.UploadResponse, error)
	ReplaceContent(ctx context.Context, docID string, source sources.DocumentSource) (*services.ReplacedContent, error)
}

// Service turns uploaded archives into knowledge.
type Service struct {
	pg          *postgres.Client
	ingest      Ingestor
	docs        repositories.DocumentRepository
	collections *collections.Service
	memory      memDomain.Repository
	access      *access.Checker
	storage     storage.Storage
}

// NewService wires the importer. Every dependency is optional at construction
// and checked where it is used, so a deployment without object storage says so
// rather than panicking.
func NewService(
	pg *postgres.Client,
	ingest Ingestor,
	docs repositories.DocumentRepository,
	colls *collections.Service,
	memory memDomain.Repository,
	store storage.Storage,
) *Service {
	s := &Service{pg: pg, ingest: ingest, docs: docs, collections: colls, memory: memory, storage: store}
	if pg != nil {
		s.access = access.NewChecker(pg.Pool)
	}
	return s
}

// SetStorage supplies the object store later, for the deployments that build
// the storage service after the handlers.
func (s *Service) SetStorage(store storage.Storage) { s.storage = store }

// Report is the outcome of one import.
type Report struct {
	Created  int
	Updated  int
	Skipped  int
	Failed   int
	Warnings []string
}

// materialise turns a parsed archive into documents in the target workspace.
//
// The order is deliberate. Items first, because a link needs both of its ends
// to exist; then links; then the workspace-level material (memory, decisions)
// whose document references point at the items just created.
func (s *Service) materialise(ctx context.Context, job *Job, caller access.Caller, a *Archive, log *slog.Logger) (*Report, error) {
	rep := &Report{Warnings: append([]string(nil), a.Warnings...)}

	orgID := job.OrgID
	if _, err := uuid.Parse(orgID); err != nil {
		return nil, services.Permanent(fmt.Errorf("bad org id %q", orgID))
	}

	// Every item this import creates is marked as an import and attributed to
	// the importer; what the archive says about the original author is applied
	// per item below, in the stamp.
	ctx = docattr.WithSourceType(ctx, docattr.SourceImport)
	ctx = docattr.WithCreator(ctx, caller.UserID)

	allowed, err := s.allowedSensitivities(ctx, caller)
	if err != nil {
		return nil, err
	}
	importer, err := s.lookupUser(ctx, orgID, caller.UserID)
	if err != nil {
		return nil, err
	}
	m := &materialiser{
		svc:           s,
		ctx:           ctx,
		orgID:         orgID,
		caller:        caller,
		allowed:       allowed,
		importer:      importer,
		report:        rep,
		spaces:        map[string]string{},
		spaceMiss:     map[string]bool{},
		ownerBy:       map[string]string{},
		docByKey:      map[string]string{},
		docBySourceID: map[string]string{},
	}

	// Collections are per user, so the ones this import needs are resolved once
	// against the importer's own list rather than re-listed per item.
	if s.collections != nil {
		list, err := s.collections.List(ctx, orgID, caller.UserID)
		if err == nil {
			m.collectionIDs = map[string]string{}
			for _, c := range list {
				m.collectionIDs[strings.ToLower(c.Name)] = c.ID
			}
		}
	}

	for i := range a.Items {
		item := &a.Items[i]
		docID, err := m.putItem(item)
		if err != nil {
			// One item that will not go in does not sink the import: the other
			// ten thousand still belong in the workspace. It is named in the
			// warnings, and the count says how many there were.
			rep.Failed++
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s: %v", item.Title, err))
			continue
		}
		m.docByKey[item.SourceKey] = docID
		// Decisions name the items they rest on by the source's own document
		// id, not by the archive's source key, so both lookups are kept.
		if item.SourceItemID != "" {
			m.docBySourceID[item.SourceItemID] = docID
		}
	}

	// Links, once every item exists.
	for i := range a.Items {
		item := &a.Items[i]
		from := m.docByKey[item.SourceKey]
		if from == "" {
			continue
		}
		for _, key := range item.Links {
			to := m.docByKey[key]
			if to == "" || to == from {
				continue
			}
			if s.docs == nil {
				break
			}
			if err := s.docs.CreateLink(ctx, orgID, caller.UserID, from, to); err != nil {
				log.Warn("import: could not link items", "from", from, "to", to, "error", err)
			}
		}
	}

	// Memory and decisions are workspace knowledge, not item knowledge, so they
	// come after the items that give them their evidence.
	if err := s.recreateMemory(ctx, job.OrgID, a, m); err != nil {
		log.Warn("import: memory records were not re-created", "job", job.ID, "error", err)
		rep.Warnings = append(rep.Warnings, "memory records could not be re-created")
	}
	if err := s.recreateDecisions(ctx, job.OrgID, a, m); err != nil {
		log.Warn("import: decisions were not re-created", "job", job.ID, "error", err)
		rep.Warnings = append(rep.Warnings, "decisions could not be re-created")
	}
	return rep, nil
}

// materialiser carries the per-import state that must not be recomputed for
// every item: the sensitivity labels this caller may set, the space and user
// lookups, and the collection names that already exist.
type materialiser struct {
	svc      *Service
	ctx      context.Context
	orgID    string
	caller   access.Caller
	allowed  map[string]bool
	importer string // the importing user's id
	report   *Report

	spaces    map[string]string // lower(name) -> id
	spaceMiss map[string]bool
	ownerBy   map[string]string // lower(email) -> user id
	docByKey  map[string]string // SourceKey -> document id
	// docBySourceID is SourceItemID -> document id: the identity a decision's
	// evidence refs use, which is the source document's own id rather than the
	// archive's path-shaped source key.
	docBySourceID map[string]string

	collectionIDs map[string]string
}

// putItem creates or updates the document for one item and returns its id.
func (m *materialiser) putItem(item *Item) (string, error) {
	if item.SourceKey == "" {
		return "", fmt.Errorf("item has no source key")
	}
	existing, err := m.findImported(item)
	if err != nil {
		return "", err
	}

	created := false
	docID := existing
	if docID == "" {
		resp, err := m.svc.ingest.Ingest(m.ctx, m.source(item))
		if err != nil {
			return "", err
		}
		if resp.Duplicate || resp.Reprocessed {
			// The workspace already held these exact bytes under another item.
			// Nothing is created, and nothing is stamped: the existing item is
			// not this import's to rewrite.
			if resp.Reprocessed {
				m.report.Updated++
			} else {
				m.report.Skipped++
			}
			return resp.ID, nil
		}
		docID = resp.ID
		created = true
	} else if changed, err := m.textChanged(docID, item); err != nil {
		return "", err
	} else if changed && m.svc.ingest != nil {
		if _, err := m.svc.ingest.ReplaceContent(m.ctx, docID, m.source(item)); err != nil {
			return "", err
		}
	}

	if err := m.stamp(docID, item); err != nil {
		return "", err
	}
	if err := m.saveVersions(docID, item); err != nil {
		return "", err
	}
	if err := m.addToCollections(docID, item); err != nil {
		return "", err
	}
	if created {
		m.report.Created++
	} else {
		m.report.Updated++
	}
	return docID, nil
}

// source builds the ingestion source for an item: its original file when it has
// one — so extraction and embeddings are regenerated in this workspace — and
// its text otherwise.
func (m *materialiser) source(item *Item) sources.DocumentSource {
	if item.File != nil && len(item.File.Bytes) > 0 {
		ct := item.File.MimeType
		if ct == "" {
			ct = "application/octet-stream"
		}
		name := item.File.Name
		if name == "" {
			name = item.Title
		}
		return sources.NewUploadSource(m.orgID, name, ct, int64(len(item.File.Bytes)), bytes.NewReader(item.File.Bytes))
	}
	name := item.Title
	if !strings.HasSuffix(strings.ToLower(name), ".md") {
		name += ".md"
	}
	return sources.NewUploadSource(m.orgID, name, "text/markdown", int64(len(item.Text)), strings.NewReader(item.Text))
}

// findImported returns the document this item already became, if it has been
// imported before. This is what makes importing the same archive twice a no-op.
func (m *materialiser) findImported(item *Item) (string, error) {
	if item.SourceItemID == "" {
		return "", nil
	}
	var workspace *string
	if item.SourceWorkspaceID != "" {
		w := item.SourceWorkspaceID
		workspace = &w
	}
	var id string
	err := m.svc.pg.Pool.QueryRow(m.ctx, `
		SELECT id::text FROM documents
		WHERE org_id = $1::uuid AND deleted_at IS NULL
		  AND imported_from_item_id = $2
		  AND imported_from_workspace_id IS NOT DISTINCT FROM $3::uuid`,
		m.orgID, item.SourceItemID, workspace).Scan(&id)
	if err != nil {
		return "", nil // no row is the ordinary answer, not a failure
	}
	return id, nil
}

// textChanged reports whether an already-imported item's text differs from what
// the archive carries. Identical text is the common case on a re-import, and
// re-running the whole extraction to arrive at the same answer is waste.
func (m *materialiser) textChanged(docID string, item *Item) (bool, error) {
	if item.File != nil {
		return false, nil // the file is the content; it was re-read above
	}
	var current string
	err := m.svc.pg.Pool.QueryRow(m.ctx, `
		SELECT COALESCE(extracted_text, '') FROM evidence
		WHERE doc_id = $1::uuid AND deleted_at IS NULL
		ORDER BY created_at DESC LIMIT 1`, docID).Scan(&current)
	if err != nil {
		return true, nil // no evidence row: let the pipeline make one
	}
	return strings.TrimSpace(current) != strings.TrimSpace(item.Text), nil
}

// stamp writes everything the archive says about the item onto the document:
// its title, tags, labels, timestamps, origin and where it came from. It is one
// statement because it is one decision — the archive is the authority for these
// fields, and ingestion's guesses at them are not.
func (m *materialiser) stamp(docID string, item *Item) error {
	owner := m.ownerID(item.OwnerEmail)
	if owner == "" {
		owner = m.importer
	}
	// A person who is not a member of this workspace, and a space this caller
	// cannot write to, are both "not set" rather than an empty string: the
	// columns they feed are uuids, and '' is not one.
	var ownerArg, spaceArg *string
	if owner != "" {
		ownerArg = &owner
	}
	visibility := docattr.VisibilityWorkspace
	if item.Visibility == docattr.VisibilityPrivate {
		// A private item is only ever handed to the person importing it. A
		// private item belonging to someone else cannot come out of a
		// workspace export, so this is a guard rather than a branch.
		if item.OwnerEmail == "" || m.ownerID(item.OwnerEmail) == m.importer {
			visibility = docattr.VisibilityPrivate
		} else {
			m.report.Warnings = append(m.report.Warnings,
				fmt.Sprintf("%s: was private to %s, imported as workspace knowledge", item.Title, item.OwnerEmail))
		}
	}
	sensitivity := m.sensitivityFor(item)
	if space := m.spaceID(item.SpaceName); space != "" {
		spaceArg = &space
	}

	var sourceURL, origName, mime string
	var sizeBytes *int64
	var provProvider, provExternal, provAuthor string
	var provCreated, provUpdated *time.Time
	if item.Provenance != nil {
		provProvider = item.Provenance.Provider
		provExternal = item.Provenance.ExternalID
		provAuthor = item.Provenance.Author
		provCreated = item.Provenance.SourceCreatedAt
		provUpdated = item.Provenance.SourceUpdatedAt
		sourceURL = item.Provenance.URL
	}
	if item.File != nil {
		name := item.File.Name
		if name == "" {
			name = item.OriginalFilename
		}
		origName = name
		mime = item.File.MimeType
		n := int64(len(item.File.Bytes))
		sizeBytes = &n
	} else if item.OriginalFilename != "" {
		origName = item.OriginalFilename
	}

	var workspace *string
	if item.SourceWorkspaceID != "" {
		w := item.SourceWorkspaceID
		workspace = &w
	}
	var created, updated *time.Time
	if !item.CreatedAt.IsZero() {
		t := item.CreatedAt
		created = &t
	}
	if !item.UpdatedAt.IsZero() {
		t := item.UpdatedAt
		updated = &t
	}

	_, err := m.svc.pg.Pool.Exec(m.ctx, `
		UPDATE documents SET
		    title = $2,
		    tags = $3::text[],
		    sensitivity = $4,
		    visibility = $5,
		    created_by = COALESCE($6::uuid, created_by),
		    space_id = COALESCE($7::uuid, space_id),
		    source_url = COALESCE(NULLIF($8, ''), source_url),
		    original_filename = COALESCE(NULLIF($9, ''), original_filename),
		    mime_type = COALESCE(NULLIF($10, ''), mime_type),
		    size_bytes = COALESCE($11, size_bytes),
		    source_type = 'import',
		    created_at = COALESCE($12, created_at),
		    updated_at = COALESCE($13, updated_at),
		    source_provider = COALESCE(NULLIF($14, ''), source_provider),
		    external_id = COALESCE(NULLIF($15, ''), external_id),
		    source_author = COALESCE(NULLIF($16, ''), source_author),
		    source_created_at = COALESCE($17, source_created_at),
		    source_updated_at = COALESCE($18, source_updated_at),
		    imported_from_workspace_id = $19::uuid,
		    imported_from_item_id = $20
		WHERE id = $1::uuid AND org_id = $21::uuid`,
		docID, item.Title, item.Tags, sensitivity, visibility, ownerArg, spaceArg,
		sourceURL, origName, mime, sizeBytes, created, updated,
		provProvider, provExternal, provAuthor, provCreated, provUpdated,
		workspace, item.SourceItemID, m.orgID)
	if err != nil {
		return fmt.Errorf("record what the archive said: %w", err)
	}
	return nil
}

// sensitivityFor maps the archive's label onto one this caller may set. A label
// above the caller's own access is downgraded to the highest they hold — an
// import must never be a way to grant yourself access you were not given.
func (m *materialiser) sensitivityFor(item *Item) string {
	want := NormaliseSensitivity(item.Sensitivity)
	if m.allowed[want] {
		return want
	}
	best := DefaultSensitivity
	bestRank := SensitivityRank(DefaultSensitivity)
	for _, label := range SensitivityLadder {
		if !m.allowed[label] {
			continue
		}
		if r := SensitivityRank(label); r > bestRank {
			best, bestRank = label, r
		}
	}
	if item.Sensitivity != "" && strings.ToLower(strings.TrimSpace(item.Sensitivity)) != want {
		m.report.Warnings = append(m.report.Warnings,
			fmt.Sprintf("%s: sensitivity %q is not a label this build knows; imported as %s", item.Title, item.Sensitivity, want))
	} else {
		m.report.Warnings = append(m.report.Warnings,
			fmt.Sprintf("%s: you do not have access to %s items; imported as %s", item.Title, want, best))
	}
	return best
}

// ownerID resolves an item's original author to a member of this workspace.
func (m *materialiser) ownerID(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	if id, ok := m.ownerBy[email]; ok {
		return id
	}
	id, err := m.svc.lookupUser(m.ctx, m.orgID, email)
	if err != nil {
		id = ""
	}
	if id == "" {
		m.report.Warnings = append(m.report.Warnings,
			fmt.Sprintf("%s is not a member of this workspace; their items are attributed to you", email))
	}
	m.ownerBy[email] = id
	return id
}

// spaceID maps a space name onto a space in this workspace the importer may
// write to. A name that does not resolve, or a space the importer is not in,
// leaves the item without a space and says so — a space is an access-control
// boundary and an import may not put knowledge inside one on a name alone.
func (m *materialiser) spaceID(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	key := strings.ToLower(name)
	if id, ok := m.spaces[key]; ok {
		return id
	}
	if m.spaceMiss[key] {
		return ""
	}
	var id string
	err := m.svc.pg.Pool.QueryRow(m.ctx, `
		SELECT sp.id::text FROM knowledge_spaces sp
		WHERE sp.org_id = $1::uuid AND sp.deleted_at IS NULL AND lower(sp.name) = lower($2)
		  AND (sp.visibility = 'open'
		       OR EXISTS (SELECT 1 FROM knowledge_space_members ksm
		                  WHERE ksm.space_id = sp.id AND ksm.user_id = $3::uuid))
		ORDER BY sp.created_at LIMIT 1`, m.orgID, name, m.caller.UserID).Scan(&id)
	if err != nil || id == "" {
		m.spaceMiss[key] = true
		m.report.Warnings = append(m.report.Warnings,
			fmt.Sprintf("the space %q does not exist here, or you cannot write to it; its items were imported without a space", name))
		return ""
	}
	m.spaces[key] = id
	return id
}

// saveVersions stores the superseded texts the archive carried, so history
// survives the round trip instead of being flattened to the newest revision.
func (m *materialiser) saveVersions(docID string, item *Item) error {
	for _, v := range item.Versions {
		if strings.TrimSpace(v.Text) == "" {
			continue
		}
		editedBy := m.ownerID(v.EditedByEmail)
		var editor *string
		if editedBy != "" {
			editor = &editedBy
		}
		var at *time.Time
		if !v.CreatedAt.IsZero() {
			t := v.CreatedAt
			at = &t
		}
		if _, err := m.svc.pg.Pool.Exec(m.ctx, `
			INSERT INTO document_versions (org_id, doc_id, version, text, edited_by, created_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid, COALESCE($6, CURRENT_TIMESTAMP))
			ON CONFLICT (doc_id, version) DO NOTHING`,
			m.orgID, docID, v.Number, v.Text, editor, at); err != nil {
			return fmt.Errorf("store version %d: %w", v.Number, err)
		}
	}
	return nil
}

// addToCollections puts the item in each of its collections, creating the ones
// that do not exist yet. Collections belong to the importing user, so a
// collection an export names becomes theirs.
func (m *materialiser) addToCollections(docID string, item *Item) error {
	if m.svc.collections == nil || len(item.Collections) == 0 {
		return nil
	}
	for _, name := range item.Collections {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		id, ok := m.collectionIDs[key]
		if !ok {
			c, err := m.svc.collections.Create(m.ctx, m.orgID, m.caller.UserID, name)
			if err != nil {
				return fmt.Errorf("create collection %q: %w", name, err)
			}
			id = c.ID
			if m.collectionIDs == nil {
				m.collectionIDs = map[string]string{}
			}
			m.collectionIDs[key] = id
		}
		if err := m.svc.collections.AddDocument(m.ctx, m.orgID, m.caller.UserID, id, docID); err != nil {
			return fmt.Errorf("add to collection %q: %w", name, err)
		}
	}
	return nil
}

// allowedSensitivities is the set of labels the caller may read, which is also
// the set they may set on an import.
func (s *Service) allowedSensitivities(ctx context.Context, caller access.Caller) (map[string]bool, error) {
	if s.access == nil {
		return map[string]bool{"public": true, "internal": true}, nil
	}
	return s.access.AllowedSensitivities(ctx, caller)
}

// lookupUser resolves a user id or an email to the id of an active member of
// the workspace. An id that is already a member is returned as itself.
func (s *Service) lookupUser(ctx context.Context, orgID, who string) (string, error) {
	if strings.TrimSpace(who) == "" {
		return "", nil
	}
	var id string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT u.id::text FROM users u
		JOIN organization_members om ON om.user_id = u.id
		WHERE om.org_id = $1::uuid AND om.deleted_at IS NULL AND u.deleted_at IS NULL
		  AND (lower(u.email) = lower($2) OR u.id::text = $2)
		LIMIT 1`, orgID, who).Scan(&id)
	if err != nil {
		return "", nil // not a member — the caller decides what to do about it
	}
	return id, nil
}

// recreateMemory re-creates the archive's memory records in the target
// workspace. SaveRecord upserts on (org, layer, key), so importing the same
// archive twice leaves the same records rather than a second set.
func (s *Service) recreateMemory(ctx context.Context, orgID string, a *Archive, m *materialiser) error {
	if s.memory == nil || len(bytes.TrimSpace(a.Memory)) == 0 {
		return nil
	}
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return err
	}
	lines, err := decodeJSONL[portability.MemoryRecordV2](a.Memory)
	if err != nil {
		return err
	}
	for _, r := range lines {
		value := strings.TrimSpace(r.Value)
		if value == "" {
			continue
		}
		if !json.Valid([]byte(value)) {
			// Memory values are JSON by construction; a bare string is the one
			// shape worth accepting from a hand-written archive.
			value = strconv_Quote(value)
		}
		owner := m.ownerID(r.CreatedBy.Email)
		if owner == "" {
			owner = m.importer
		}
		ownerUUID, _ := uuid.Parse(owner)
		rec := &memDomain.MemoryRecord{
			ID:          uuid.New(),
			OrgID:       orgUUID,
			WorkspaceID: orgUUID,
			Layer:       memoryLayer(r.Layer),
			Key:         r.Key,
			Value:       json.RawMessage(value),
			Scope:       r.Scope,
			Category:    memDomain.PersonalCategory(r.Kind),
			Source:      "import",
			Status:      memDomain.StatusObserved,
			Confidence:  1.0,
			CreatedAt:   r.CreatedAt,
			UpdatedAt:   r.UpdatedAt,
		}
		if ownerUUID != uuid.Nil {
			rec.OwnerID = &ownerUUID
			rec.Provenance = memDomain.Provenance{CreatedBy: ownerUUID}
		}
		if rec.CreatedAt.IsZero() {
			rec.CreatedAt = time.Now().UTC()
		}
		if rec.UpdatedAt.IsZero() {
			rec.UpdatedAt = rec.CreatedAt
		}
		if err := s.memory.SaveRecord(ctx, rec); err != nil {
			return fmt.Errorf("save memory %q: %w", r.Key, err)
		}
	}
	return nil
}

// recreateDecisions re-creates the archive's decisions, with their evidence
// refs remapped to the items this import created — the ids travelled with the
// archive, but the documents they name did not.
func (s *Service) recreateDecisions(ctx context.Context, orgID string, a *Archive, m *materialiser) error {
	if s.memory == nil || len(bytes.TrimSpace(a.Decisions)) == 0 {
		return nil
	}
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return err
	}
	lines, err := decodeJSONL[portability.DecisionV2](a.Decisions)
	if err != nil {
		return err
	}
	for _, d := range lines {
		if strings.TrimSpace(d.Title) == "" {
			continue
		}
		decidedBy := m.ownerID(d.DecidedBy.Email)
		decidedUUID, _ := uuid.Parse(decidedBy)
		refs := make([]string, 0, len(d.DocumentIDs))
		for _, ref := range d.DocumentIDs {
			if id := m.docBySourceID[ref]; id != "" {
				refs = append(refs, id)
			}
		}
		// The archive's own id becomes the decision's source id, which is what
		// makes a second import of the same archive update this decision rather
		// than add a twin of it. Without it the row conflicts on a freshly
		// generated primary key and never matches anything. An archive that
		// carries no id gets no idempotency — the same rule documents follow
		// when an item has no source key.
		dec := &memDomain.DecisionMemory{
			ID:           uuid.New(),
			OrgID:        orgUUID,
			DecisionName: d.Title,
			Status:       d.Status,
			DecidedAt:    d.DecidedAt,
			DecidedBy:    decidedUUID,
			Rationale:    d.Rationale,
			EvidenceRefs: refs,
			SourceType:   "import",
			SourceID:     strings.TrimSpace(d.ID),
			CreatedAt:    d.DecidedAt,
			UpdatedAt:    d.DecidedAt,
		}
		if dec.Status == "" {
			dec.Status = "active"
		}
		if dec.DecidedAt.IsZero() {
			dec.DecidedAt = time.Now().UTC()
			dec.CreatedAt = dec.DecidedAt
			dec.UpdatedAt = dec.DecidedAt
		}
		if err := s.memory.SaveDecision(ctx, dec); err != nil {
			return fmt.Errorf("save decision %q: %w", d.Title, err)
		}
	}
	return nil
}

// memoryLayer maps the archive's layer name back onto the domain's. An unknown
// or absent layer becomes long-term, which is where a record with no better
// claim belongs.
func memoryLayer(s string) memDomain.MemoryLayer {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(memDomain.LayerWorking):
		return memDomain.LayerWorking
	case string(memDomain.LayerOrganizational):
		return memDomain.LayerOrganizational
	default:
		return memDomain.LayerLongTerm
	}
}

// decodeJSONL reads one JSON object per line, skipping blank lines.
func decodeJSONL[T any](data []byte) ([]T, error) {
	var out []T
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var v T
		if err := dec.Decode(&v); err != nil {
			if err.Error() == "EOF" {
				break
			}
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// strconv_Quote is a local alias so the JSON fallback above reads as what it
// is: a JSON string literal, not a Go quoted string that happens to look like
// one.
func strconv_Quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
