package repositories

import (
	"company-brain/api/internal/domain/entities"
	"context"
	"time"
)

type DocumentRepository interface {
	Create(ctx context.Context, doc *entities.Document) error
	// GetByID is unscoped and reserved for internal pipeline use; HTTP
	// handlers must use GetByIDForOrg so tenants cannot read across orgs.
	GetByID(ctx context.Context, id string) (*entities.Document, error)
	GetByIDForOrg(ctx context.Context, id string, orgID string) (*entities.Document, error)
	// GetBySourceURL finds an org's existing capture of a URL, so re-capturing
	// the same link returns the original document instead of a duplicate.
	// Returns (nil, nil) when the org has not captured that URL.
	GetBySourceURL(ctx context.Context, sourceURL string, orgID string) (*entities.Document, error)
	ListByOrg(ctx context.Context, orgID string) ([]*entities.Document, error)
	// ListByOrgPage returns a bounded page (limit/offset) at the DB level.
	ListByOrgPage(ctx context.Context, orgID string, limit, offset int) ([]*entities.Document, error)
	// ListByOrgPaginated prepares cursor-based pagination stubs
	ListByOrgPaginated(ctx context.Context, orgID string, cursor string, limit int) ([]*entities.Document, string, error)
	Update(ctx context.Context, doc *entities.Document) error
	// UpdateTags sets a document's tag list in isolation from its other fields.
	UpdateTags(ctx context.Context, id string, orgID string, tags []string) error
	Delete(ctx context.Context, id string) error
	// CreateShare mints (or returns the existing) public share token for a
	// document — mirrors the quiz package's CreateShare/GetSharedQuiz.
	CreateShare(ctx context.Context, docID string) (token string, err error)
	// GetByShareToken resolves a public share token with no org scoping —
	// the token itself is the entire access control, same tradeoff as
	// quiz_shares.
	GetByShareToken(ctx context.Context, token string) (*entities.Document, error)

	// CreateLink adds a manual link between two documents in the same org.
	// idA/idB do not need to be pre-ordered — the implementation canonicalizes
	// them so a link is exactly one row regardless of call order.
	CreateLink(ctx context.Context, orgID, createdBy, idA, idB string) error
	// DeleteLink removes a manual link between two documents, in either order.
	DeleteLink(ctx context.Context, orgID, idA, idB string) error
	// LinkedDocumentIDs returns the ids of every document manually linked to docID.
	LinkedDocumentIDs(ctx context.Context, orgID, docID string) ([]string, error)
}

// DocumentHashLookup is the content-hash dedupe lookup. It is always scoped to
// one org: a hash match in another workspace is not a duplicate, and must
// never leak that workspace's document id. Kept off DocumentRepository so the
// many test fakes of that interface don't all need a stub.
type DocumentHashLookup interface {
	// GetByHashForOrg returns orgID's live (not soft-deleted) document with
	// this SHA-256, preferring a non-failed one, or ErrNotFound.
	GetByHashForOrg(ctx context.Context, hash string, orgID string) (*entities.Document, error)
}

// DocumentDedupeCandidates lists every live copy of a hash / source URL in one
// org, in dedupe preference order, so the dedupe seam can skip copies the
// caller may not read and still find one they can. Optional (like
// DocumentHashLookup) so test fakes need no stub.
type DocumentDedupeCandidates interface {
	DedupeCandidatesByHash(ctx context.Context, hash string, orgID string) ([]*entities.Document, error)
	DedupeCandidatesByURL(ctx context.Context, sourceURL string, orgID string) ([]*entities.Document, error)
}

// DocumentListFilter narrows a document listing. Empty fields don't filter.
type DocumentListFilter struct {
	SourceType string // upload|note|link|meeting|voice|photo|import|connector
	Status     string // queued|processing|completed|failed
	SpaceID    string
	Tag        string
	CreatedBy  string // owner user id
	Query      string // case-insensitive title substring
	// UpdatedSince keeps items changed at or after this time.
	UpdatedSince *time.Time
}

// IsZero reports whether no filter is set.
func (f DocumentListFilter) IsZero() bool {
	return f == (DocumentListFilter{})
}

// DocumentFilteredLister lists a filtered page at the DB level. Optional
// (like DocumentHashLookup) so test fakes need no stub; without it filters
// are refused rather than silently ignored.
type DocumentFilteredLister interface {
	ListByOrgFiltered(ctx context.Context, orgID string, f DocumentListFilter, limit, offset int) ([]*entities.Document, error)
}
