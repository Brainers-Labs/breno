package providers

import (
	"encoding/json"
	"strings"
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
