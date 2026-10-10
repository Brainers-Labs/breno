// Package errors is the Breno API's typed error.
package errors

import (
	stderrors "errors"
	"fmt"
	"time"
)

// Error codes the public API returns.
const (
	CodeUnauthorized      = "UNAUTHORIZED"
	CodeInvalidToken      = "INVALID_TOKEN"
	CodeSessionRequired   = "SESSION_REQUIRED"
	CodeInsufficientScope = "INSUFFICIENT_SCOPE"
	CodeOwnNotesOnly      = "TOKEN_OWN_NOTES_ONLY"
	CodeReadOnlyRole      = "READ_ONLY_ROLE"
	CodeNotFound          = "NOT_FOUND"
	CodeRateLimited       = "RATE_LIMIT_EXCEEDED"
	CodeNothingToExport   = "NOTHING_TO_EXPORT"
)

// APIError is an error response from the API (the {success:false, error}
// envelope) or a transport-level non-2xx.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
	// RetryAfter is set on 429 responses.
	RetryAfter time.Duration `json:"-"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("breno: %d %s: %s", e.Status, e.Code, e.Message)
}

// As returns the *APIError in err's chain.
func As(err error) (*APIError, bool) {
	var e *APIError
	ok := stderrors.As(err, &e)
	return e, ok
}

func status(err error, s int) bool {
	e, ok := As(err)
	return ok && e.Status == s
}

// IsUnauthorized: missing, invalid, expired or revoked token (401).
func IsUnauthorized(err error) bool { return status(err, 401) }

// IsForbidden: the token may not do this (403: scope, session-only route, role).
func IsForbidden(err error) bool { return status(err, 403) }

// IsNotFound: no such item, or one the token's owner may not read (404).
func IsNotFound(err error) bool { return status(err, 404) }

// IsRateLimited: slow down and retry after RetryAfter (429).
func IsRateLimited(err error) bool { return status(err, 429) }

// IsInsufficientScope: the token lacks the scope this call needs.
func IsInsufficientScope(err error) bool {
	e, ok := As(err)
	return ok && e.Code == CodeInsufficientScope
}
