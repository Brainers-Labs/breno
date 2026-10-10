// Package httpx holds the small request/response helpers shared by the
// workspace-surface modules (artifacts, brands, business brains, AI
// accounts, workspace security, …): who is calling, typed errors that map
// to HTTP statuses, JSON decoding with a size cap, and an audit writer.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"company-brain/api/internal/governance/actionpolicy"
	"company-brain/api/internal/infrastructure/database/postgres"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Pool is the subset of pgxpool the modules use.
type Pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Actor is the authenticated caller inside the active workspace.
type Actor struct {
	OrgID     uuid.UUID
	UserID    uuid.UUID
	SessionID uuid.UUID
	// Role is the workspace membership role (owner | super_admin | admin |
	// member | viewer).
	Role string
}

// IsManager: owner, super admin or admin.
func (a Actor) IsManager() bool { return actionpolicy.IsManager(a.Role) }

// IsOwner: the workspace owner.
func (a Actor) IsOwner() bool { return a.Role == actionpolicy.RoleOwner }

// ActorFrom reads the caller from the request, answering 401 when absent.
func ActorFrom(w http.ResponseWriter, r *http.Request) (Actor, bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user required", nil)
		return Actor{}, false
	}
	a := Actor{OrgID: rc.Identity.OrganizationID, UserID: rc.Identity.UserID, SessionID: rc.Identity.SessionID}
	if len(rc.Identity.Roles) > 0 {
		a.Role = rc.Identity.Roles[0].Name
	}
	return a, true
}

// Error is a failure with its HTTP status and stable code.
type Error struct {
	Status int
	Code   string
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func Forbidden(format string, a ...any) error {
	return &Error{http.StatusForbidden, "FORBIDDEN", fmt.Sprintf(format, a...)}
}
func NotFound(what string) error {
	return &Error{http.StatusNotFound, "NOT_FOUND", what + " not found"}
}
func Invalid(format string, a ...any) error {
	return &Error{http.StatusBadRequest, "INVALID_REQUEST", fmt.Sprintf(format, a...)}
}
func Conflict(format string, a ...any) error {
	return &Error{http.StatusConflict, "CONFLICT", fmt.Sprintf(format, a...)}
}
func Unavailable(format string, a ...any) error {
	return &Error{http.StatusServiceUnavailable, "UNAVAILABLE", fmt.Sprintf(format, a...)}
}
func Upstream(format string, a ...any) error {
	return &Error{http.StatusBadGateway, "UPSTREAM_FAILED", fmt.Sprintf(format, a...)}
}

// WriteErr answers with err's status, or a generic 500 for unexpected errors
// (logged, never echoed).
func WriteErr(w http.ResponseWriter, err error) {
	var e *Error
	if errors.As(err, &e) {
		response.Error(w, e.Status, e.Code, e.Msg, nil)
		return
	}
	if insufficientCoins(err) {
		response.Error(w, http.StatusPaymentRequired, "INSUFFICIENT_COINS", "This workspace is out of credits — top up under Billing to continue.", nil)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "not found", nil)
		return
	}
	slog.Error("request failed", "error", err)
	response.Error(w, http.StatusInternalServerError, "INTERNAL", "something went wrong", nil)
}

// insufficientCoins recognizes billing.ErrInsufficientBalance anywhere in
// err's chain (by message: billing builds on this package, so it can't be
// imported here).
func insufficientCoins(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if e.Error() == "insufficient coin balance" {
			return true
		}
	}
	return false
}

// IDParam parses a UUID path parameter, answering 400 when malformed.
func IDParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_ID", "invalid "+name, nil)
		return uuid.Nil, false
	}
	return id, true
}

// Decode reads a JSON body of at most max bytes into v.
func Decode(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, max)).Decode(v); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return false
	}
	return true
}

// Audit writes events to audit_logs.
type Audit struct{ pool Pool }

func NewAudit(pool Pool) *Audit { return &Audit{pool: pool} }

// Write records one event; failures are logged, never surfaced.
func (a *Audit) Write(ctx context.Context, orgID, userID uuid.UUID, action, resourceType, resourceID string, details map[string]any) {
	if a == nil || a.pool == nil {
		return
	}
	body, _ := json.Marshal(details)
	var uid any
	if userID != uuid.Nil {
		uid = userID
	}
	_, err := a.pool.Exec(postgres.ScopeToOrg(ctx, orgID), `INSERT INTO audit_logs (org_id, user_id, actor_name, action, resource_type, resource_id, outcome, after_state)
		VALUES ($1, $2, $3, $4, $5, $6, 'success', $7)`, orgID, uid, userID.String(), action, resourceType, resourceID, body)
	if err != nil {
		slog.Warn("audit write failed", "action", action, "error", err)
	}
}
