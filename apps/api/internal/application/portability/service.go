// Package portability implements PE Phase C: exporting an org's knowledge to a
// portable bundle, importing a bundle back, and sharing selected documents into
// another organization the caller belongs to.
//
// Sharing across the org wall is deliberately a COPY, not a live cross-tenant
// grant: RLS isolates every org (personal included), and re-homing the content
// under the target org keeps that invariant intact while satisfying "share my
// knowledge to an org". Import and share both re-ingest text through the normal
// pipeline, so the target org gets its own freshly-extracted graph + citations
// rather than transplanted rows that would need cross-graph ID remapping.
package portability

import (
	"company-brain/api/internal/application/docattr"
	"context"
	"errors"
	"strings"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/domain/repositories"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/infrastructure/storage"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// BundleVersion is the on-disk format version. Bump on breaking changes.
const BundleVersion = "1.0"

var (
	// ErrNotAMemberOfTarget: sharing requires membership in the destination org.
	ErrNotAMemberOfTarget = errors.New("you are not a member of the destination organization")
	// ErrNothingToExport: no matching documents.
	ErrNothingToExport = errors.New("no documents to export")
	// ErrEmptyBundle: an import/share with no usable documents.
	ErrEmptyBundle = errors.New("bundle contains no importable documents")
)

// textIngestor re-ingests raw text into an org through the normal pipeline.
// ConnectorContentSink satisfies this; kept as an interface to avoid a services
// import cycle.
type textIngestor interface {
	IngestText(ctx context.Context, orgID, provider, filename, content string) error
}

// Bundle is the portable export format.
type Bundle struct {
	BundleVersion string           `json:"bundle_version"`
	ExportedAt    time.Time        `json:"exported_at"`
	Source        BundleSource     `json:"source"`
	Documents     []BundleDocument `json:"documents"`
}

type BundleSource struct {
	OrgID string `json:"org_id"`
}

type BundleDocument struct {
	Title         string           `json:"title"`
	SourceURL     string           `json:"source_url,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	Summary       string           `json:"summary,omitempty"`
	Content       string           `json:"content"`
	Entities      []BundleEntity   `json:"entities,omitempty"`
	Relationships []BundleRelation `json:"relationships,omitempty"`
	Citations     []BundleCitation `json:"citations,omitempty"`
}

type BundleEntity struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

type BundleRelation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

type BundleCitation struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence,omitempty"`
}

// ImportResult reports the per-document outcome of an import or share.
type ImportResult struct {
	Title string `json:"title"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type Service struct {
	pg         *postgres.Client
	docs       repositories.DocumentRepository
	evidence   repositories.EvidenceRepository
	entitiesR  repositories.AIEntityRepository
	relationsR repositories.AIRelationshipRepository
	analysisR  repositories.AIAnalysisResultRepository
	ingestor   textIngestor
	access     *access.Checker

	// Dependencies of the v2 archive (format.go, writer.go, collect.go). They
	// are optional so that a Service built for the v1 API keeps working; an
	// export that needs one of them reports it rather than pretending.
	memoryRepo memDomain.Repository
	storage    storage.Storage
	account    accountExporter
}

// accountExporter is the compliance DSR service's user-export half. Kept as an
// interface so portability does not import compliance (and so a Service built
// without one simply cannot produce a data export).
type accountExporter interface {
	ExportUser(ctx context.Context, orgID, userID uuid.UUID) (map[string]interface{}, error)
}

// SetAccountExporter wires the source of the "download my data" account
// member. Optional: without it, a data export fails with a clear error instead
// of silently shipping knowledge alone.
func (s *Service) SetAccountExporter(a accountExporter) { s.account = a }

// SetArchiveDeps supplies the dependencies the v2 export needs beyond the v1
// set: the memory/decision store and the object storage holding original
// uploads. Both may be nil — the collector degrades to "no memory records"
// and "no original files" rather than failing, which keeps an export possible
// in a deployment without them.
func (s *Service) SetArchiveDeps(memory memDomain.Repository, store storage.Storage) {
	s.memoryRepo = memory
	s.storage = store
}

func NewService(
	pg *postgres.Client,
	docs repositories.DocumentRepository,
	evidence repositories.EvidenceRepository,
	entitiesR repositories.AIEntityRepository,
	relationsR repositories.AIRelationshipRepository,
	analysisR repositories.AIAnalysisResultRepository,
	ingestor textIngestor,
) *Service {
	s := &Service{pg: pg, docs: docs, evidence: evidence, entitiesR: entitiesR, relationsR: relationsR, analysisR: analysisR, ingestor: ingestor}
	if pg != nil {
		s.access = access.NewChecker(pg.Pool)
	}
	return s
}

// Export assembles a bundle of the documents caller may read in caller.OrgID
// (access.DocReadPredicate: spaces AND sensitivity labels). When docIDs is
// empty every readable document is exported; otherwise only those ids that
// are readable (org-scoped, so a caller cannot export another tenant's
// document by id). Unreadable ids are skipped silently — no existence leak.
func (s *Service) Export(ctx context.Context, caller access.Caller, docIDs []string) (*Bundle, error) {
	orgID := caller.OrgID
	var docs []*entities.Document
	if len(docIDs) == 0 {
		all, err := s.docs.ListByOrg(ctx, orgID)
		if err != nil {
			return nil, err
		}
		docs = all
	} else {
		for _, id := range docIDs {
			d, err := s.docs.GetByIDForOrg(ctx, id, orgID)
			if err != nil || d == nil {
				continue // skip ids that aren't the caller's
			}
			docs = append(docs, d)
		}
	}
	if s.access == nil {
		return nil, errors.New("portability: read-access checker not configured")
	}
	ids := make([]string, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	readable, err := s.access.ReadableDocs(ctx, caller, ids)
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
	if len(docs) == 0 {
		return nil, ErrNothingToExport
	}

	bundle := &Bundle{
		BundleVersion: BundleVersion,
		ExportedAt:    time.Now().UTC(),
		Source:        BundleSource{OrgID: orgID},
		Documents:     make([]BundleDocument, 0, len(docs)),
	}
	for _, d := range docs {
		bundle.Documents = append(bundle.Documents, s.exportOne(ctx, d))
	}
	return bundle, nil
}

func (s *Service) exportOne(ctx context.Context, d *entities.Document) BundleDocument {
	bd := BundleDocument{Title: d.Title, CreatedAt: d.CreatedAt}
	if d.SourceURL != nil {
		bd.SourceURL = *d.SourceURL
	}

	if a, err := s.analysisR.GetByDocument(ctx, d.ID); err == nil && a != nil {
		bd.Summary = a.Summary
	}

	// Citations + reconstructed content come from the extracted evidence spans —
	// the substantive text sirmX actually knows about this document.
	if evs, err := s.evidence.ListByDocument(ctx, d.ID); err == nil {
		var b strings.Builder
		for _, e := range evs {
			if strings.TrimSpace(e.ExtractedText) == "" {
				continue
			}
			bd.Citations = append(bd.Citations, BundleCitation{Text: e.ExtractedText, Confidence: e.ConfidenceScore})
			b.WriteString(e.ExtractedText)
			b.WriteString("\n\n")
		}
		bd.Content = strings.TrimSpace(b.String())
	}
	if bd.Content == "" {
		bd.Content = bd.Summary // fall back so the doc is still importable
	}

	// Entities, and relationships with their endpoints resolved to names.
	nameByID := map[string]string{}
	if ents, err := s.entitiesR.ListByDocument(ctx, d.ID); err == nil {
		for _, e := range ents {
			nameByID[e.ID] = e.Name
			bd.Entities = append(bd.Entities, BundleEntity{Name: e.Name, Type: e.EntityType, Description: e.Description})
		}
	}
	if rels, err := s.relationsR.ListByDocument(ctx, d.ID); err == nil {
		for _, r := range rels {
			from, to := nameByID[r.FromEntityID], nameByID[r.ToEntityID]
			if from == "" || to == "" {
				continue
			}
			bd.Relationships = append(bd.Relationships, BundleRelation{From: from, To: to, Type: r.RelationType})
		}
	}
	return bd
}

// Import re-ingests a bundle's documents into orgID via the normal pipeline.
func (s *Service) Import(ctx context.Context, orgID string, bundle *Bundle) ([]ImportResult, error) {
	return s.ingestDocs(ctx, orgID, "import", bundle.Documents)
}

// ShareToOrg copies selected documents from caller.OrgID into targetOrgID,
// which the caller must belong to. It is export-then-import across the org
// wall, so only documents the caller may read in the source are copied.
func (s *Service) ShareToOrg(ctx context.Context, caller access.Caller, targetOrgID string, docIDs []string) ([]ImportResult, error) {
	userID, err := uuid.Parse(caller.UserID)
	if err != nil {
		return nil, ErrNotAMemberOfTarget
	}
	if err := s.assertMember(ctx, userID, targetOrgID); err != nil {
		return nil, err
	}
	bundle, err := s.Export(ctx, caller, docIDs)
	if err != nil {
		return nil, err
	}
	return s.ingestDocs(ctx, targetOrgID, "shared", bundle.Documents)
}

func (s *Service) ingestDocs(ctx context.Context, orgID, provider string, docs []BundleDocument) ([]ImportResult, error) {
	results := make([]ImportResult, 0, len(docs))
	any := false
	// Imported items belong to the importing user (request identity).
	ctx = docattr.WithSourceType(ctx, docattr.SourceImport)
	for _, d := range docs {
		content := strings.TrimSpace(d.Content)
		if content == "" {
			results = append(results, ImportResult{Title: d.Title, OK: false, Error: "no content to import"})
			continue
		}
		title := d.Title
		if title == "" {
			title = "Imported document"
		}
		// The ingestion pipeline validates the filename extension, so the bundle's
		// text is handed over as a Markdown file named after the document.
		filename := title
		if !strings.HasSuffix(strings.ToLower(filename), ".md") {
			filename += ".md"
		}
		if err := s.ingestor.IngestText(ctx, orgID, provider, filename, content); err != nil {
			results = append(results, ImportResult{Title: title, OK: false, Error: err.Error()})
			continue
		}
		any = true
		results = append(results, ImportResult{Title: title, OK: true})
	}
	if !any {
		return results, ErrEmptyBundle
	}
	return results, nil
}

// assertMember confirms the user actively belongs to orgID.
func (s *Service) assertMember(ctx context.Context, userID uuid.UUID, orgID string) error {
	oid, err := uuid.Parse(orgID)
	if err != nil {
		return ErrNotAMemberOfTarget
	}
	var ok bool
	if err := s.pg.Pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM organization_members WHERE org_id=$1 AND user_id=$2 AND deleted_at IS NULL)`,
		oid, userID).Scan(&ok); err != nil || !ok {
		return ErrNotAMemberOfTarget
	}
	return nil
}
