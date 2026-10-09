package providers

import (
	"encoding/json"
	"strings"

	"company-brain/api/internal/connector/domain"
)

// Resumable paging for incremental listings (backfill, M5).
//
// Most providers list "items changed since <checkpoint>" over several pages
// and used to stop after a fixed number of pages, saving the newest
// timestamp they had seen as the checkpoint — so a large source lost every
// item on the pages it never reached. A pagedCursor keeps the listing
// resumable instead: while pages remain, the checkpoint records the filter
// the listing started from (Since), where to continue (Page: offset, page
// number, cursor or next link) and the newest timestamp seen so far
// (Newest); the provider reports HasMore and the sync engine runs another
// batch from it. When the listing is exhausted the checkpoint becomes plain
// Newest again, exactly what it was before.

const pagedPrefix = "pc1:"

type pagedCursor struct {
	Since  string `json:"s,omitempty"`
	Page   string `json:"p,omitempty"`
	Newest string `json:"n,omitempty"`
}

// parsePaged reads a checkpoint: a paged cursor, or a plain (legacy) "since"
// value.
func parsePaged(v string) pagedCursor {
	if strings.HasPrefix(v, pagedPrefix) {
		var c pagedCursor
		if json.Unmarshal([]byte(v[len(pagedPrefix):]), &c) == nil {
			return c
		}
		return pagedCursor{}
	}
	return pagedCursor{Since: v}
}

// newestOf returns the later of the cursor's Newest/Since (string compare:
// RFC3339 UTC or fixed-width numbers).
func (c pagedCursor) newestOf() string {
	if c.Newest > c.Since {
		return c.Newest
	}
	return c.Since
}

// next returns the checkpoint after a batch: a paged cursor to continue
// from nextPage when there is one, otherwise the plain newest value.
func (c pagedCursor) next(nextPage, newest string) (checkpoint string, hasMore bool) {
	if nextPage == "" {
		return newest, false
	}
	b, _ := json.Marshal(pagedCursor{Since: c.Since, Page: nextPage, Newest: newest})
	return pagedPrefix + string(b), true
}

// Resumable delete-reconciliation listings.
//
// A provider that reconciles deletions by enumerating its live items lists
// them over several pages; a batch caps how many pages it reads, so a source
// larger than the cap used to abandon the listing — the ids gathered so far
// were thrown away and reconciliation was silently disabled for exactly the
// sources that need it most. A listCursor carries the half-finished listing
// through the sync checkpoint instead: Base is the content checkpoint to
// restore once the listing ends, Next is where the next batch continues
// listing, and IDs is every id enumerated so far (the listing is only
// complete, and only then reconciled, when all pages have been folded in).
//
// The listing pass runs alone on the batches it spans: content is already
// finished when a listing starts, so no content is missed while it continues.

const listCursorPrefix = "lc1:"

type listCursor struct {
	Base string   `json:"b,omitempty"`
	Next string   `json:"n,omitempty"`
	IDs  []string `json:"i,omitempty"`
}

// parseListCursor reads a checkpoint that is mid-way through a listing pass.
func parseListCursor(v string) (*listCursor, bool) {
	if !strings.HasPrefix(v, listCursorPrefix) {
		return nil, false
	}
	var c listCursor
	if json.Unmarshal([]byte(strings.TrimPrefix(v, listCursorPrefix)), &c) != nil || c.Next == "" {
		return nil, false
	}
	return &c, true
}

func encodeListCursor(c listCursor) string {
	b, _ := json.Marshal(c)
	return listCursorPrefix + string(b)
}

// listingBatch assembles the SyncResult for one page-limited slice of a
// reconciliation listing. While pages remain it hands back a resumable
// cursor (HasMore, not ListingComplete: the unlisted items must never be
// read as deleted); on the last page it marks the listing complete and
// restores the content checkpoint the listing was started from.
func listingBatch(objectType, base, next string, ids []string) *domain.SyncResult {
	res := &domain.SyncResult{ObjectType: objectType}
	if next == "" {
		res.ListingComplete, res.ListedIDs, res.NewCheckpoint = true, ids, base
		return res
	}
	res.HasMore = true
	res.NewCheckpoint = encodeListCursor(listCursor{Base: base, Next: next, IDs: ids})
	return res
}
