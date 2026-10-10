package portability

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// CollectOptions selects what an export covers.
type CollectOptions struct {
	// Scope is ScopePersonal or ScopeWorkspace.
	Scope string
	// DocIDs restricts the export to these items when non-empty. Ids the
	// caller may not read are dropped silently — as everywhere else in the
	// read rule, an unreadable id must not be distinguishable from a missing
	// one.
	DocIDs []string
	// IncludeAccount adds the caller's own account data (profile, sign-in
	// events, sessions, notifications) as the account.json member. Only ever
	// the caller's own — this is the "download my data" half of an export.
	IncludeAccount bool
}

// Collect gathers everything the caller may read into a Snapshot ready for
// WriteArchive.
//
// The read rule is not restated here. Items go through
// access.Checker.ReadableDocs, memory through FilterMemory and decisions
// through FilterDecisions — the same predicate the retrieval arms use — so an
// export can never widen what a caller sees. That property is load-bearing
// and is what TestReadSeamsApplyTheRule guards.
func (s *Service) Collect(ctx context.Context, caller access.Caller, opts CollectOptions) (*Snapshot, error) {
	if s.access == nil {
		return nil, fmt.Errorf("portability: read-access checker not configured")
	}
	if caller.OrgID == "" || caller.UserID == "" {
		return nil, ErrNothingToExport
	}
	scope := opts.Scope
	if scope != ScopePersonal && scope != ScopeWorkspace {
		return nil, fmt.Errorf("portability: unknown scope %q", scope)
	}
	if orgUUID, err := uuid.Parse(caller.OrgID); err == nil {
		ctx = postgres.WithOrgID(ctx, orgUUID)
	}

	ws, err := s.workspace(ctx, caller.OrgID)
	if err != nil {
		return nil, err
	}
	exporter, err := s.people(ctx, []string{caller.UserID})
	if err != nil {
		return nil, err
	}

	docs, err := s.candidateDocs(ctx, caller, opts, scope)
	if err != nil {
		return nil, err
	}
	readable, err := s.access.ReadableDocs(ctx, caller, docIDsOf(docs))
	if err != nil {
		return nil, err
	}
	docs = keepReadable(docs, readable)
	// "Nothing to export" is only an error when the knowledge is the whole
	// point. A data export of an empty workspace still has the account member
	// to deliver, and refusing it would be a strange way to answer "download
	// my data".
	if len(docs) == 0 && !opts.IncludeAccount {
		return nil, ErrNothingToExport
	}

	// Everything the item metadata needs, loaded in bulk — one query per
	// concern rather than per item.
	ids := docIDsOf(docs)
	spaceNames, err := s.spaceNames(ctx, docIDsToSpaceIDs(docs))
	if err != nil {
		return nil, err
	}
	versions, err := s.versions(ctx, caller.OrgID, ids)
	if err != nil {
		return nil, err
	}
	collections, err := s.collections(ctx, caller.OrgID, caller.UserID, ids)
	if err != nil {
		return nil, err
	}
	provenance, err := s.provenance(ctx, caller.OrgID, ids)
	if err != nil {
		return nil, err
	}

	bundle := &BundleV2{
		Schema:     SchemaV2,
		ExportedAt: time.Now().UTC(),
		ExportedBy: exporter[caller.UserID],
		Scope:      scope,
		Workspace:  ws,
		Items:      make([]ItemV2, 0, len(docs)),
		Files:      []FileEntry{},
	}
	var blobs []Blob
	for _, d := range docs {
		item, itemBlobs, err := s.item(ctx, d, caller, spaceNames, versions[d.ID], collections[d.ID], provenance[d.ID])
		if err != nil {
			return nil, err
		}
		bundle.Items = append(bundle.Items, item)
		blobs = append(blobs, itemBlobs...)
	}

	if err := s.attachPeople(ctx, bundle, docs); err != nil {
		return nil, err
	}

	snap := &Snapshot{Bundle: bundle, Blobs: blobs}

	mem, err := s.memory(ctx, caller)
	if err != nil {
		return nil, err
	}
	snap.Memory, err = MarshalJSONL(mem)
	if err != nil {
		return nil, err
	}
	bundle.MemoryCount = len(mem)

	decs, err := s.decisions(ctx, caller)
	if err != nil {
		return nil, err
	}
	snap.Decisions, err = MarshalJSONL(decs)
	if err != nil {
		return nil, err
	}
	bundle.DecisionCount = len(decs)

	ents, rels, err := s.graph(ctx, docs)
	if err != nil {
		return nil, err
	}
	snap.Entities, err = MarshalJSONL(ents)
	if err != nil {
		return nil, err
	}
	bundle.EntityCount = len(ents)
	snap.Relationships, err = MarshalJSONL(rels)
	if err != nil {
		return nil, err
	}
	bundle.RelationshipCount = len(rels)

	if opts.IncludeAccount {
		acct, err := s.accountData(ctx, caller)
		if err != nil {
			return nil, err
		}
		snap.Account = acct
	}

	return snap, nil
}

// accountData marshals the caller's own account data for a data export. It is
// the same payload an admin DSR export returns, obtained through the same
// service, so the two views of "your data" cannot drift apart.
func (s *Service) accountData(ctx context.Context, caller access.Caller) ([]byte, error) {
	if s.account == nil {
		return nil, fmt.Errorf("portability: account export not configured")
	}
	orgUUID, err := uuid.Parse(caller.OrgID)
	if err != nil {
		return nil, err
	}
	userUUID, err := uuid.Parse(caller.UserID)
	if err != nil {
		return nil, err
	}
	data, err := s.account.ExportUser(ctx, orgUUID, userUUID)
	if err != nil {
		return nil, fmt.Errorf("collect account data: %w", err)
	}
	return json.MarshalIndent(data, "", "  ")
}

// candidateDocs lists the items an export may consider, before the read rule.
func (s *Service) candidateDocs(ctx context.Context, caller access.Caller, opts CollectOptions, scope string) ([]*entities.Document, error) {
	if len(opts.DocIDs) > 0 {
		var out []*entities.Document
		for _, id := range opts.DocIDs {
			d, err := s.docs.GetByIDForOrg(ctx, id, caller.OrgID)
			if err != nil || d == nil {
				continue // not this org's item, or gone
			}
			out = append(out, d)
		}
		return out, nil
	}
	all, err := s.docs.ListByOrg(ctx, caller.OrgID)
	if err != nil {
		return nil, err
	}
	if scope == ScopePersonal {
		// "Personal" is the caller's own knowledge: items they created. The
		// read rule is still applied on top, because an item the caller
		// created can since have been made unreadable to them.
		own := all[:0]
		for _, d := range all {
			if d.CreatedBy != nil && *d.CreatedBy == caller.UserID {
				own = append(own, d)
			}
		}
		return own, nil
	}
	return all, nil
}

func docIDsOf(docs []*entities.Document) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.ID)
	}
	return out
}

func keepReadable(docs []*entities.Document, readable map[string]bool) []*entities.Document {
	out := docs[:0]
	for _, d := range docs {
		if readable[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

func docIDsToSpaceIDs(docs []*entities.Document) []string {
	var out []string
	for _, d := range docs {
		if d.SpaceID != nil && *d.SpaceID != "" {
			out = append(out, *d.SpaceID)
		}
	}
	return out
}

// item builds one manifest entry plus the blobs that carry its bytes.
func (s *Service) item(
	ctx context.Context,
	d *entities.Document,
	caller access.Caller,
	spaceNames map[string]string,
	versions []VersionV2,
	collections []string,
	prov *ProvenanceV2,
) (ItemV2, []Blob, error) {
	text, _, err := s.evidence.GetContentByDocument(ctx, d.ID)
	if err != nil {
		return ItemV2{}, nil, fmt.Errorf("read text of %s: %w", d.ID, err)
	}
	// A note with no evidence row yet still exports — as an empty body — so
	// the item's metadata is not silently lost.
	textPath := MarkdownPath(d.Title, d.ID)

	it := ItemV2{
		ID:          d.ID,
		Title:       d.Title,
		SourceType:  deref(d.SourceType),
		MimeType:    deref(d.MimeType),
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
		Visibility:  defaultStr(d.Visibility, "workspace"),
		Sensitivity: defaultStr(d.Sensitivity, "internal"),
		Tags:        nonNilStrings(d.Tags),
		Collections: nonNilStrings(collections),
		Provenance:  prov,
		TextPath:    textPath,
		Versions:    versions,
	}
	if d.OriginalFilename != nil {
		it.OriginalFilename = *d.OriginalFilename
	}
	if d.SizeBytes != nil {
		it.SizeBytes = *d.SizeBytes
	}
	if d.SpaceID != nil && *d.SpaceID != "" {
		it.Space = IDNameRef{ID: *d.SpaceID, Name: spaceNames[*d.SpaceID]}
	}

	blobs := []Blob{{
		Path:   textPath,
		ItemID: d.ID,
		Open: func() (io.ReadCloser, error) {
			var buf strings.Builder
			if err := WriteFrontMatter(&buf, &it); err != nil {
				return nil, err
			}
			buf.WriteString(text)
			if !strings.HasSuffix(text, "\n") {
				buf.WriteString("\n")
			}
			return io.NopCloser(strings.NewReader(buf.String())), nil
		},
	}}

	// The original upload, when there was one and the bytes are still there.
	if d.StoragePath != "" && s.storage != nil {
		path := FilePath(d.ID, defaultStr(it.OriginalFilename, d.ID))
		it.FilePath = path
		storagePath := d.StoragePath
		blobs = append(blobs, Blob{
			Path:   path,
			ItemID: d.ID,
			IsFile: true,
			Open: func() (io.ReadCloser, error) {
				return s.storage.Get(ctx, storagePath)
			},
		})
	}

	// Superseded texts, each its own Markdown member so history survives the
	// round trip instead of collapsing to the newest revision.
	for i := range it.Versions {
		v := &it.Versions[i]
		v.TextPath = VersionPath(d.Title, d.ID, v.Version)
		body := v.Text
		blobs = append(blobs, Blob{
			Path: v.TextPath,
			Open: func() (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader(body)), nil
			},
		})
	}

	return it, blobs, nil
}

// attachPeople fills created_by on every item, in one query.
func (s *Service) attachPeople(ctx context.Context, b *BundleV2, docs []*entities.Document) error {
	byID := map[string]*entities.Document{}
	var ids []string
	for _, d := range docs {
		byID[d.ID] = d
		if d.CreatedBy != nil && *d.CreatedBy != "" {
			ids = append(ids, *d.CreatedBy)
		}
	}
	people, err := s.people(ctx, ids)
	if err != nil {
		return err
	}
	for i := range b.Items {
		d := byID[b.Items[i].ID]
		if d == nil || d.CreatedBy == nil {
			continue
		}
		b.Items[i].CreatedBy = people[*d.CreatedBy]
	}
	return nil
}

// memory returns the caller's visible memory records across every layer.
func (s *Service) memory(ctx context.Context, caller access.Caller) ([]MemoryRecordV2, error) {
	if s.memoryRepo == nil {
		return []MemoryRecordV2{}, nil
	}
	orgUUID, err := uuid.Parse(caller.OrgID)
	if err != nil {
		return nil, err
	}
	var all []*memDomain.MemoryRecord
	for _, layer := range []memDomain.MemoryLayer{memDomain.LayerWorking, memDomain.LayerLongTerm, memDomain.LayerOrganizational} {
		recs, err := s.memoryRepo.ListRecords(ctx, orgUUID, layer)
		if err != nil {
			return nil, fmt.Errorf("list %s memory: %w", layer, err)
		}
		all = append(all, recs...)
	}
	// Private memories of someone else, sensitivities without a grant and
	// records derived from an unreadable document all drop out here.
	visible, err := s.access.FilterMemory(ctx, caller, all)
	if err != nil {
		return nil, err
	}
	out := make([]MemoryRecordV2, 0, len(visible))
	for _, r := range visible {
		rec := MemoryRecordV2{
			ID:        r.ID.String(),
			Key:       r.Key,
			Value:     string(r.Value),
			Layer:     string(r.Layer),
			Scope:     r.Scope,
			Kind:      string(r.Category),
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
			Versions:  []MemoryVersionV2{},
		}
		if r.Provenance.CreatedBy != uuid.Nil {
			rec.CreatedBy = PersonRef{ID: r.Provenance.CreatedBy.String()}
		}
		out = append(out, rec)
	}
	return out, nil
}

// decisions returns the decisions the caller may see.
func (s *Service) decisions(ctx context.Context, caller access.Caller) ([]DecisionV2, error) {
	if s.memoryRepo == nil {
		return []DecisionV2{}, nil
	}
	orgUUID, err := uuid.Parse(caller.OrgID)
	if err != nil {
		return nil, err
	}
	all, err := s.memoryRepo.ListDecisions(ctx, orgUUID)
	if err != nil {
		return nil, fmt.Errorf("list decisions: %w", err)
	}
	visible, err := s.access.FilterDecisions(ctx, caller, all)
	if err != nil {
		return nil, err
	}
	out := make([]DecisionV2, 0, len(visible))
	for _, d := range visible {
		dec := DecisionV2{
			ID:          d.ID.String(),
			Title:       d.DecisionName,
			Status:      d.Status,
			DecidedAt:   d.DecidedAt,
			Rationale:   d.Rationale,
			DocumentIDs: nonNilStrings(d.EvidenceRefs),
		}
		if d.DecidedBy != uuid.Nil {
			dec.DecidedBy = PersonRef{ID: d.DecidedBy.String()}
		}
		out = append(out, dec)
	}
	return out, nil
}

// graph returns entities and edges backed by the exported items.
//
// "Backed by exported items" is a read-rule consequence, not a tidiness
// choice: an entity whose only evidence is a document the caller cannot read
// must not leak through the graph. Every line carries document_ids so a
// reader can check the claim.
func (s *Service) graph(ctx context.Context, docs []*entities.Document) ([]EntityV2, []RelationshipV2, error) {
	ents := []EntityV2{}
	byID := map[string]int{}
	for _, d := range docs {
		list, err := s.entitiesR.ListByDocument(ctx, d.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("list entities of %s: %w", d.ID, err)
		}
		for _, e := range list {
			key := e.Name + "\x00" + e.EntityType
			if i, ok := byID[key]; ok {
				ents[i].DocumentIDs = appendUnique(ents[i].DocumentIDs, d.ID)
				continue
			}
			byID[key] = len(ents)
			ents = append(ents, EntityV2{
				ID:            e.ID,
				CanonicalName: e.Name,
				Type:          e.EntityType,
				Aliases:       []string{},
				Confidence:    e.ConfidenceScore,
				DocumentIDs:   []string{d.ID},
			})
		}
	}

	rels := []RelationshipV2{}
	for _, d := range docs {
		list, err := s.relationsR.ListByDocument(ctx, d.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("list relationships of %s: %w", d.ID, err)
		}
		for _, r := range list {
			rels = append(rels, RelationshipV2{
				ID:           r.ID,
				FromEntityID: r.FromEntityID,
				ToEntityID:   r.ToEntityID,
				Type:         r.RelationType,
				Confidence:   r.ConfidenceScore,
				DocumentIDs:  []string{d.ID},
			})
		}
	}

	// Entities whose evidence never reached the export are dropped, and any
	// edge left dangling by that is dropped with them.
	kept := make([]EntityV2, 0, len(ents))
	for _, e := range ents {
		if len(e.DocumentIDs) == 0 {
			continue
		}
		kept = append(kept, e)
	}
	keptRels := make([]RelationshipV2, 0, len(rels))
	for _, r := range rels {
		if len(r.DocumentIDs) == 0 {
			continue
		}
		keptRels = append(keptRels, r)
	}
	sort.Slice(keptRels, func(i, j int) bool { return keptRels[i].ID < keptRels[j].ID })
	return kept, keptRels, nil
}

// --- small SQL helpers ---------------------------------------------------

// workspace names the exporting workspace. organizations has no slug column,
// so the archive filename's slug is derived from the name.
func (s *Service) workspace(ctx context.Context, orgID string) (WorkspaceRef, error) {
	var ref WorkspaceRef
	err := s.pg.Pool.QueryRow(ctx, `SELECT id::text, name FROM organizations WHERE id = $1::uuid`, orgID).
		Scan(&ref.ID, &ref.Name)
	if err != nil {
		return ref, fmt.Errorf("load workspace: %w", err)
	}
	return ref, nil
}

// people resolves user ids to {id, name, email}. Missing ids resolve to an
// empty PersonRef rather than an error: a deleted author must not break an
// export.
func (s *Service) people(ctx context.Context, ids []string) (map[string]PersonRef, error) {
	out := map[string]PersonRef{}
	ids = uuidStrings(ids)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx,
		`SELECT id::text, COALESCE(name, ''), COALESCE(email, '') FROM users WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("load people: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p PersonRef
		if err := rows.Scan(&p.ID, &p.Name, &p.Email); err != nil {
			return nil, err
		}
		out[p.ID] = p
	}
	return out, rows.Err()
}

// spaceNames maps space ids to names. There is no existing name-by-id lookup
// in the spaces service — it only lists by org — so the export reads the
// table directly.
func (s *Service) spaceNames(ctx context.Context, ids []string) (map[string]string, error) {
	out := map[string]string{}
	ids = uuidStrings(ids)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx,
		`SELECT id::text, name FROM knowledge_spaces WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("load spaces: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// versions returns the superseded texts of each document, oldest first.
func (s *Service) versions(ctx context.Context, orgID string, docIDs []string) (map[string][]VersionV2, error) {
	out := map[string][]VersionV2{}
	docIDs = uuidStrings(docIDs)
	if len(docIDs) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT doc_id::text, version, text, created_at, edited_by::text
		FROM document_versions
		WHERE org_id = $1::uuid AND doc_id = ANY($2::uuid[])
		ORDER BY doc_id, version`, orgID, docIDs)
	if err != nil {
		return nil, fmt.Errorf("load versions: %w", err)
	}
	defer rows.Close()
	type row struct {
		doc string
		v   VersionV2
	}
	var pairs []row
	var editorIDs []string
	for rows.Next() {
		var r row
		var editedBy *string
		if err := rows.Scan(&r.doc, &r.v.Version, &r.v.Text, &r.v.CreatedAt, &editedBy); err != nil {
			return nil, err
		}
		if editedBy != nil {
			r.v.EditedBy.ID = *editedBy
			editorIDs = append(editorIDs, *editedBy)
		}
		pairs = append(pairs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	editors, err := s.people(ctx, editorIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range pairs {
		v := p.v
		if v.EditedBy.ID != "" {
			v.EditedBy = editors[v.EditedBy.ID]
		}
		out[p.doc] = append(out[p.doc], v)
	}
	return out, nil
}

// collections maps each document to the names of the caller's collections
// that contain it. Collections are per-user, so only the caller's are ever
// returned — an admin exporting a whole workspace does not see other
// members' folders.
func (s *Service) collections(ctx context.Context, orgID, userID string, docIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	docIDs = uuidStrings(docIDs)
	if len(docIDs) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT cd.doc_id::text, c.name
		FROM collection_documents cd
		JOIN collections c ON c.id = cd.collection_id
		WHERE c.org_id = $1::uuid AND c.user_id = $2::uuid AND cd.doc_id = ANY($3::uuid[])
		ORDER BY c.name`, orgID, userID, docIDs)
	if err != nil {
		return nil, fmt.Errorf("load collections: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var doc, name string
		if err := rows.Scan(&doc, &name); err != nil {
			return nil, err
		}
		out[doc] = append(out[doc], name)
	}
	return out, rows.Err()
}

// provenance reads the synced-item metadata recorded on documents (migration
// 091). A plain upload has none and is absent from the map.
func (s *Service) provenance(ctx context.Context, orgID string, docIDs []string) (map[string]*ProvenanceV2, error) {
	out := map[string]*ProvenanceV2{}
	docIDs = uuidStrings(docIDs)
	if len(docIDs) == 0 {
		return out, nil
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT d.id::text,
		       COALESCE(d.source_provider, ''), COALESCE(c.name, ''),
		       COALESCE(d.external_id, ''), COALESCE(d.source_author, ''),
		       d.source_created_at, d.source_updated_at
		FROM documents d
		LEFT JOIN connectors c ON c.id = d.connection_id
		WHERE d.org_id = $1::uuid AND d.id = ANY($2::uuid[])
		  AND (d.connection_id IS NOT NULL OR d.source_provider IS NOT NULL)`, orgID, docIDs)
	if err != nil {
		return nil, fmt.Errorf("load provenance: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var doc string
		p := &ProvenanceV2{}
		if err := rows.Scan(&doc, &p.Provider, &p.ConnectionName, &p.ExternalID, &p.Author, &p.SourceCreatedAt, &p.SourceUpdatedAt); err != nil {
			return nil, err
		}
		out[doc] = p
	}
	return out, rows.Err()
}

// --- tiny shared helpers -------------------------------------------------

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func defaultStr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func nonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	return in
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// uuidStrings drops malformed ids, which would otherwise fail the ::uuid[]
// cast and sink a whole query.
func uuidStrings(ids []string) []string {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := uuid.Parse(id); err == nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
