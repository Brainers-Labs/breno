// Package knowledgeapi is the read side of Breno's knowledge that external
// clients (MCP tools, and any token-authenticated API) are served from:
// retrieval search WITHOUT the LLM, full-text fetch with provenance, document
// listing with filters, and connected sources with their sync status.
//
// Every query composes access.DocReadPredicate for the caller, so private
// items, restricted spaces and confidential/restricted labels the caller has
// no grant for never appear — not in results, not in counts, not as "found
// but forbidden" (an unreadable id is reported exactly like a missing one).
package knowledgeapi

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	domain "company-brain/api/internal/domain/search"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// ErrNotFound covers missing, deleted and unreadable items alike.
var ErrNotFound = errors.New("document not found")

// Retriever is the hybrid retrieval stage (*search.HybridRetriever).
type Retriever interface {
	Retrieve(ctx context.Context, sq *domain.StructuredQuery) ([]*domain.RetrievalCandidate, error)
}

// Ranker scores and orders candidates (*search.RankingService).
type Ranker interface {
	Rank(ctx context.Context, orgID string, candidates []*domain.RetrievalCandidate) ([]*domain.RetrievalCandidate, error)
}

// Analyzer turns a query into a structured query (*search.QueryAnalyzer).
type Analyzer interface {
	Analyze(ctx context.Context, query string) (*domain.StructuredQuery, error)
}

// Service answers knowledge reads for one caller at a time.
type Service struct {
	pg        *postgres.Client
	analyzer  Analyzer
	retriever Retriever
	ranker    Ranker
	// itemURL builds the Breno link for an item without a source URL.
	itemURL func(id string) string
}

// New builds the service. appBaseURL is the web app origin used for item
// links (e.g. https://app.example.com → https://app.example.com/knowledge/<id>).
func New(pg *postgres.Client, analyzer Analyzer, retriever Retriever, ranker Ranker, appBaseURL string) *Service {
	base := strings.TrimRight(appBaseURL, "/")
	return &Service{pg: pg, analyzer: analyzer, retriever: retriever, ranker: ranker,
		itemURL: func(id string) string {
			if base == "" {
				return ""
			}
			return base + "/knowledge/" + id
		}}
}

// ItemURL is the Breno link for a document.
func (s *Service) ItemURL(id string) string { return s.itemURL(id) }

// Filters narrow search and listing. Zero values mean "any".
type Filters struct {
	// Source is a provider (slack, google_drive…) or a source type
	// (upload, note, link, meeting, voice, photo, import, connector) —
	// deliberately one loose field, because an MCP client should not have to
	// know which of the two a given connector is. It is matched against all
	// three places a source lives, so unlike the typed fields below it cannot
	// be expressed as a single SQL predicate; see Domain.
	Source      string
	SourceTypes []string
	// SourceProviders matches documents.source_provider only.
	SourceProviders []string
	MimeTypes       []string
	Tags            []string
	OwnerIDs        []string
	Visibility      []string
	SpaceID         string
	Since           *time.Time
	Until           *time.Time
}

func (f Filters) validate() error {
	if f.SpaceID != "" {
		if _, err := uuid.Parse(f.SpaceID); err != nil {
			return fmt.Errorf("space_id must be a UUID")
		}
	}
	for _, id := range f.OwnerIDs {
		if _, err := uuid.Parse(id); err != nil {
			return fmt.Errorf("owner_id must be a UUID")
		}
	}
	if f.Since != nil && f.Until != nil && f.Until.Before(*f.Since) {
		return fmt.Errorf("until is before since")
	}
	return nil
}

// Domain renders the typed filters for the retrieval arms, so each arm's
// top-K is computed after filtering rather than trimmed after ranking.
//
// Source is absent on purpose: it ORs three columns (source_provider,
// source_type and the connection's provider name), and the arm predicate has
// no such disjunction. It stays a post-retrieval filter in sql() — the
// behaviour every existing MCP client already relies on. A caller that wants
// the narrower pre-top-K behaviour names source_type or source_provider.
func (f Filters) Domain() *domain.Filters {
	out := &domain.Filters{
		SourceTypes:     f.SourceTypes,
		SourceProviders: f.SourceProviders,
		MimeTypes:       f.MimeTypes,
		Tags:            f.Tags,
		OwnerIDs:        f.OwnerIDs,
		Visibility:      f.Visibility,
		DateFrom:        f.Since,
		DateTo:          f.Until,
	}
	if f.SpaceID != "" {
		out.SpaceIDs = []string{f.SpaceID}
	}
	if out.IsZero() {
		return nil
	}
	return out
}

// sql appends the filter clauses over alias d, starting at placeholder n.
func (f Filters) sql(args []any) (string, []any) {
	var b strings.Builder
	if f.Source != "" {
		args = append(args, strings.ToLower(strings.TrimSpace(f.Source)))
		n := len(args)
		fmt.Fprintf(&b, ` AND (lower(COALESCE(d.source_provider, '')) = $%[1]d OR lower(COALESCE(d.source_type, '')) = $%[1]d
			OR EXISTS (SELECT 1 FROM connectors fc WHERE fc.id = d.connection_id AND lower(fc.provider_name) = $%[1]d))`, n)
	}
	if f.SpaceID != "" {
		args = append(args, f.SpaceID)
		fmt.Fprintf(&b, ` AND d.space_id = $%d::uuid`, len(args))
	}
	if f.Since != nil {
		args = append(args, *f.Since)
		fmt.Fprintf(&b, ` AND COALESCE(d.source_updated_at, d.updated_at, d.created_at) >= $%d`, len(args))
	}
	if f.Until != nil {
		args = append(args, *f.Until)
		fmt.Fprintf(&b, ` AND COALESCE(d.source_updated_at, d.updated_at, d.created_at) <= $%d`, len(args))
	}
	return b.String(), args
}

// Provenance is where an item came from.
type Provenance struct {
	SourceType     string     `json:"source_type,omitempty"`
	Provider       string     `json:"provider,omitempty"`
	ConnectionID   string     `json:"connection_id,omitempty"`
	ConnectionName string     `json:"connection_name,omitempty"`
	SourceURL      string     `json:"source_url,omitempty"`
	Author         string     `json:"author,omitempty"`
	SourceUpdated  *time.Time `json:"source_updated_at,omitempty"`
	SyncedAt       *time.Time `json:"synced_at,omitempty"`
}

// DocumentInfo is one item's listing metadata.
type DocumentInfo struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	Status      string     `json:"status"`
	Sensitivity string     `json:"sensitivity"`
	Visibility  string     `json:"visibility"`
	SpaceID     string     `json:"space_id,omitempty"`
	OwnerID     string     `json:"owner_id,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Provenance  Provenance `json:"provenance"`
}

const docColumns = `d.id::text, d.title, d.status, COALESCE(NULLIF(d.sensitivity, ''), 'internal'),
	COALESCE(NULLIF(d.visibility, ''), 'workspace'), COALESCE(d.space_id::text, ''), COALESCE(d.created_by::text, ''),
	COALESCE(d.tags, '{}'), d.created_at, d.updated_at,
	COALESCE(d.source_type, ''), COALESCE(d.source_provider, c.provider_name, ''), COALESCE(d.connection_id::text, ''),
	COALESCE(c.name, ''), COALESCE(d.source_url, ''), COALESCE(d.source_author, ''), d.source_updated_at, d.source_synced_at`

const docFrom = ` FROM documents d LEFT JOIN connectors c ON c.id = d.connection_id AND c.org_id = d.org_id `

type scanner interface{ Scan(dest ...any) error }

func (s *Service) scanDoc(row scanner) (*DocumentInfo, error) {
	var d DocumentInfo
	p := &d.Provenance
	if err := row.Scan(&d.ID, &d.Title, &d.Status, &d.Sensitivity, &d.Visibility, &d.SpaceID, &d.OwnerID,
		&d.Tags, &d.CreatedAt, &d.UpdatedAt, &p.SourceType, &p.Provider, &p.ConnectionID, &p.ConnectionName,
		&p.SourceURL, &p.Author, &p.SourceUpdated, &p.SyncedAt); err != nil {
		return nil, err
	}
	d.URL = p.SourceURL
	if d.URL == "" {
		d.URL = s.itemURL(d.ID)
	}
	return &d, nil
}

func scoped(ctx context.Context, orgID string) context.Context {
	if id, err := uuid.Parse(orgID); err == nil {
		return postgres.WithOrgID(ctx, id)
	}
	return ctx
}

// ListPage is one page of documents.
type ListPage struct {
	Documents  []*DocumentInfo `json:"documents"`
	NextOffset int             `json:"next_offset,omitempty"`
	HasMore    bool            `json:"has_more"`
}

// ListDocuments lists readable, non-deleted documents, newest first.
func (s *Service) ListDocuments(ctx context.Context, caller access.Caller, f Filters, limit, offset int) (*ListPage, error) {
	if err := f.validate(); err != nil {
		return nil, err
	}
	limit = clamp(limit, 20, 1, 100)
	if offset < 0 {
		offset = 0
	}
	args := []any{caller.OrgID, caller.UserArg(), caller.RolesArg()}
	where, args := f.sql(args)
	args = append(args, limit+1, offset)
	q := `SELECT ` + docColumns + docFrom + `
		WHERE d.org_id = $1::uuid AND d.deleted_at IS NULL AND ` + access.DocReadPredicate("d", 2, 3) + where +
		fmt.Sprintf(` ORDER BY d.created_at DESC, d.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err := s.pg.Pool.Query(scoped(ctx, caller.OrgID), q, args...)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	page := &ListPage{Documents: []*DocumentInfo{}}
	for rows.Next() {
		d, err := s.scanDoc(rows)
		if err != nil {
			return nil, err
		}
		page.Documents = append(page.Documents, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(page.Documents) > limit {
		page.Documents = page.Documents[:limit]
		page.HasMore = true
		page.NextOffset = offset + limit
	}
	return page, nil
}

// Document returns one readable document's metadata, or ErrNotFound.
func (s *Service) Document(ctx context.Context, caller access.Caller, id string) (*DocumentInfo, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	q := `SELECT ` + docColumns + docFrom + `
		WHERE d.org_id = $1::uuid AND d.id = $4::uuid AND d.deleted_at IS NULL AND ` + access.DocReadPredicate("d", 2, 3)
	d, err := s.scanDoc(s.pg.Pool.QueryRow(scoped(ctx, caller.OrgID), q, caller.OrgID, caller.UserArg(), caller.RolesArg(), id))
	if err != nil {
		return nil, ErrNotFound
	}
	return d, nil
}

// Hit is one ranked search result (one per document).
type Hit struct {
	*DocumentInfo
	Snippet string  `json:"snippet"`
	Score   float64 `json:"score"`
	ChunkID string  `json:"chunk_id,omitempty"`
}

// Search runs hybrid retrieval (keyword, semantic, graph, metadata) and
// ranking — no generation — and returns the best passage per document.
func (s *Service) Search(ctx context.Context, caller access.Caller, query string, f Filters, limit int) ([]*Hit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("a query is required")
	}
	if err := f.validate(); err != nil {
		return nil, err
	}
	limit = clamp(limit, 10, 1, 50)
	sq, err := s.analyzer.Analyze(ctx, query)
	if err != nil {
		return nil, err
	}
	sq.OrgID = caller.OrgID
	sq.UserID = caller.UserID
	sq.RoleIDs = caller.RoleIDs
	// Filters ride on the structured query so the arms narrow before their
	// LIMIT; the metadata query below re-applies them as the metadata source
	// for each hit, and both together can only narrow.
	sq.Filters = f.Domain()
	ctx = access.WithCaller(ctx, caller)
	cands, err := s.retriever.Retrieve(ctx, sq)
	if err != nil {
		return nil, err
	}
	if s.ranker != nil {
		if cands, err = s.ranker.Rank(ctx, caller.OrgID, cands); err != nil {
			return nil, err
		}
	} else {
		sort.Slice(cands, func(i, j int) bool { return cands[i].FinalScore > cands[j].FinalScore })
	}

	// Best candidate per document, in rank order.
	best := map[string]*domain.RetrievalCandidate{}
	var order []string
	for _, c := range cands {
		if c.DocumentID == "" {
			continue
		}
		if _, ok := best[c.DocumentID]; !ok {
			best[c.DocumentID] = c
			order = append(order, c.DocumentID)
		}
	}
	if len(order) == 0 {
		return []*Hit{}, nil
	}

	// Re-check readability and apply filters in one query (the arms already
	// applied the read rule; this is the belt to their braces, and the
	// metadata for each hit).
	args := []any{caller.OrgID, caller.UserArg(), caller.RolesArg(), order}
	where, args := f.sql(args)
	q := `SELECT ` + docColumns + docFrom + `
		WHERE d.org_id = $1::uuid AND d.id = ANY($4::uuid[]) AND d.deleted_at IS NULL AND ` +
		access.DocReadPredicate("d", 2, 3) + where
	rows, err := s.pg.Pool.Query(scoped(ctx, caller.OrgID), q, args...)
	if err != nil {
		return nil, fmt.Errorf("search metadata: %w", err)
	}
	defer rows.Close()
	meta := map[string]*DocumentInfo{}
	for rows.Next() {
		d, err := s.scanDoc(rows)
		if err != nil {
			return nil, err
		}
		meta[d.ID] = d
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hits := []*Hit{}
	for _, id := range order {
		d, ok := meta[id]
		if !ok {
			continue
		}
		c := best[id]
		hits = append(hits, &Hit{DocumentInfo: d, Snippet: Snippet(c.Text, query, 320), Score: round3(c.FinalScore), ChunkID: c.ChunkID})
		if len(hits) == limit {
			break
		}
	}
	return hits, nil
}

// Content is a window of a document's full text.
type Content struct {
	*DocumentInfo
	Text       string `json:"text"`
	Offset     int    `json:"offset"`
	TotalChars int    `json:"total_chars"`
	NextOffset int    `json:"next_offset,omitempty"`
	Truncated  bool   `json:"truncated"`
}

// Fetch returns the document's extracted text from offset (in characters),
// at most maxChars of it.
func (s *Service) Fetch(ctx context.Context, caller access.Caller, id string, offset, maxChars int) (*Content, error) {
	d, err := s.Document(ctx, caller, id)
	if err != nil {
		return nil, err
	}
	maxChars = clamp(maxChars, 100000, 1000, 200000)
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pg.Pool.Query(scoped(ctx, caller.OrgID),
		`SELECT extracted_text FROM evidence WHERE doc_id = $1::uuid AND deleted_at IS NULL ORDER BY created_at, id`, d.ID)
	if err != nil {
		return nil, fmt.Errorf("fetch text: %w", err)
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		if t = strings.TrimSpace(t); t != "" {
			parts = append(parts, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	full := []rune(strings.Join(parts, "\n\n"))
	out := &Content{DocumentInfo: d, Offset: offset, TotalChars: len(full)}
	if offset > len(full) {
		offset = len(full)
		out.Offset = offset
	}
	end := offset + maxChars
	if end < len(full) {
		out.Truncated = true
		out.NextOffset = end
	} else {
		end = len(full)
	}
	out.Text = string(full[offset:end])
	return out, nil
}

// Source is one connected source and its sync status.
type Source struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Provider     string     `json:"provider"`
	Backend      string     `json:"backend"`
	State        string     `json:"state"`
	Enabled      bool       `json:"enabled"`
	SyncPolicy   string     `json:"sync_policy"`
	LastSyncAt   *time.Time `json:"last_sync_at,omitempty"`
	SyncFailures int        `json:"consecutive_failures"`
	LastJobState string     `json:"last_sync_state,omitempty"`
	LastJobError string     `json:"last_sync_error,omitempty"`
	LastJobEnded *time.Time `json:"last_sync_finished_at,omitempty"`
	// Items counts only the items from this source the caller may read.
	Items     int       `json:"items"`
	CreatedAt time.Time `json:"created_at"`
}

// ListSources lists the workspace's connected sources with sync status.
func (s *Service) ListSources(ctx context.Context, caller access.Caller) ([]*Source, error) {
	q := `SELECT c.id::text, c.name, c.provider_name, COALESCE(c.auth_backend, 'native'), c.state::text, c.enabled,
			c.sync_policy, c.last_sync_at, c.sync_failures,
			COALESCE(j.state, ''), COALESCE(j.error_message, ''), j.finished_at,
			(SELECT COUNT(*) FROM documents d WHERE d.org_id = c.org_id AND d.connection_id = c.id
			   AND d.deleted_at IS NULL AND ` + access.DocReadPredicate("d", 2, 3) + `),
			c.created_at
		FROM connectors c
		LEFT JOIN LATERAL (SELECT state, error_message, finished_at FROM sync_jobs
		                   WHERE connector_id = c.id ORDER BY created_at DESC LIMIT 1) j ON TRUE
		WHERE c.org_id = $1::uuid AND c.deleted_at IS NULL
		ORDER BY c.created_at DESC`
	rows, err := s.pg.Pool.Query(scoped(ctx, caller.OrgID), q, caller.OrgID, caller.UserArg(), caller.RolesArg())
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer rows.Close()
	out := []*Source{}
	for rows.Next() {
		var src Source
		if err := rows.Scan(&src.ID, &src.Name, &src.Provider, &src.Backend, &src.State, &src.Enabled, &src.SyncPolicy,
			&src.LastSyncAt, &src.SyncFailures, &src.LastJobState, &src.LastJobError, &src.LastJobEnded, &src.Items,
			&src.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &src)
	}
	return out, rows.Err()
}

func clamp(v, def, lo, hi int) int {
	if v <= 0 {
		v = def
	}
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return v
}

func round3(f float64) float64 { return float64(int(f*1000+0.5)) / 1000 }

// Snippet returns up to max characters of text centred on the first query
// term found, collapsed to single spaces.
func Snippet(text, query string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	lower := strings.ToLower(text)
	pos := -1
	for _, term := range append([]string{strings.ToLower(query)}, strings.Fields(strings.ToLower(query))...) {
		if len(term) < 3 {
			continue
		}
		if i := strings.Index(lower, term); i >= 0 {
			pos = i
			break
		}
	}
	runes := []rune(text)
	start := 0
	if pos > 0 {
		start = utf8.RuneCountInString(text[:pos]) - max/3
		if start < 0 {
			start = 0
		}
	}
	end := start + max
	if end > len(runes) {
		end = len(runes)
		start = end - max
		if start < 0 {
			start = 0
		}
	}
	s := string(runes[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(runes) {
		s += "…"
	}
	return s
}
