// Package pagination provides a uniform limit/offset paging contract for list
// endpoints (H4.3), so responses are bounded and clients can page
// deterministically.
package pagination

import (
	"net/http"
	"strconv"
)

const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Params holds a validated page request.
type Params struct {
	Limit  int
	Offset int
}

// Parse reads limit/offset from the query string, clamping to safe bounds.
// Invalid values fall back to defaults rather than erroring, so a malformed
// page param never breaks a list call.
func Parse(r *http.Request) Params {
	limit := DefaultLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return Params{Limit: limit, Offset: offset}
}

// Meta is the pagination block returned alongside a page of results.
type Meta struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	Count   int  `json:"count"`
	HasMore bool `json:"has_more"`
}

// NewMeta builds a Meta for a returned page. hasMore is true when the page was
// filled to the limit (a cheap next-page hint without a full count).
func (p Params) NewMeta(returned int) Meta {
	return Meta{
		Limit:   p.Limit,
		Offset:  p.Offset,
		Count:   returned,
		HasMore: returned >= p.Limit,
	}
}
