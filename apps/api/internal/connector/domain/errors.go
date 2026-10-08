package domain

import "errors"

// ErrCredentialExpired is returned by a provider's Sync*/Validate methods
// when the live API rejects the current credential specifically because it
// expired (an HTTP 401, or the provider's equivalent) — as opposed to any
// other failure (network error, rate limit, malformed request). The sync
// engine treats this sentinel specially: refresh the credential via
// RefreshCredentials and retry once, rather than burning the normal
// exponential-backoff retry budget on a request that cannot succeed until
// the token is refreshed.
var ErrCredentialExpired = errors.New("connector: credential expired")

// ErrNotImplemented marks a sync (or auth) path a provider does not
// implement. The sync engine never retries it: nothing about the request
// changes between attempts (catalog-honesty rule, M3).
var ErrNotImplemented = errors.New("connector: not implemented")
