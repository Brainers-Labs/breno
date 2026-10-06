// Package access is the single read-access rule for organizational knowledge:
// a caller may retrieve, be answered from, cite or export a document only if
// they can READ it — the ADR-010 space rule (spaces.DocReadPredicate) AND the
// Phase 3 sensitivity-label rule (labels: public/internal always, confidential
// and restricted only with a user or role grant).
//
// SQL seams compose DocReadPredicate; non-SQL seams (graph triples, memory
// records, export lists) resolve ids through Checker, which runs the same
// predicate. Grep for "access.DocReadPredicate(" / "access.NewChecker(" to
// enumerate where the rule is enforced.
package access

import (
	"context"
	"fmt"
	"strings"

	"company-brain/api/internal/application/spaces"
	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

// Seeded RBAC roles (migrations 009/017). Label grants may target these.
var (
	SuperAdminRoleID   = uuid.MustParse("00000000-0000-0000-0000-000000000010")
	OrgOwnerRoleID     = uuid.MustParse("00000000-0000-0000-0000-000000000011")
	StandardUserRoleID = uuid.MustParse("00000000-0000-0000-0000-000000000012")
)

// RoleIDForMembership maps a workspace membership role (owner/admin/member/
// viewer) to the RBAC role whose policies — and label grants — apply inside
// that workspace. Unknown values never escalate.
func RoleIDForMembership(role string) uuid.UUID {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "super_admin", "admin", "organization owner":
		return OrgOwnerRoleID
	default:
		return StandardUserRoleID
	}
}

// MembershipRoleIDs returns every RBAC role that applies to a membership.
func MembershipRoleIDs(role string, platformSuperAdmin bool) []uuid.UUID {
	var ids []uuid.UUID
	if strings.TrimSpace(role) != "" {
		ids = append(ids, RoleIDForMembership(role))
	}
	if platformSuperAdmin {
		ids = append(ids, SuperAdminRoleID)
	}
	return ids
}

// Caller is who is reading. An empty UserID is an anonymous/internal reader:
// commons + open spaces and public/internal sensitivity only (fail-closed).
type Caller struct {
	OrgID   string
	UserID  string
	RoleIDs []string
}

// UserArg is the value bound to DocReadPredicate's user placeholder.
func (c Caller) UserArg() string { return spaces.UserOrNil(c.UserID) }

// RolesArg is the value bound to DocReadPredicate's roles placeholder (never nil).
func (c Caller) RolesArg() []string {
	out := make([]string, 0, len(c.RoleIDs))
	for _, r := range c.RoleIDs {
		if _, err := uuid.Parse(r); err == nil {
			out = append(out, r)
		}
	}
	return out
}

// RoleUUIDs returns RoleIDs parsed, skipping malformed values.
func (c Caller) RoleUUIDs() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(c.RoleIDs))
	for _, r := range c.RoleIDs {
		if id, err := uuid.Parse(r); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// RoleStrings renders role UUIDs for Caller.RoleIDs.
func RoleStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil {
			out = append(out, id.String())
		}
	}
	return out
}

// SensitivityPredicate is the label half of the rule as SQL. `alias` is the
// documents alias; userArg/rolesArg are 1-based placeholders bound to
// Caller.UserArg() and Caller.RolesArg().
func SensitivityPredicate(alias string, userArg, rolesArg int) string {
	return fmt.Sprintf(`(COALESCE(NULLIF(%[1]s.sensitivity, ''), 'internal') IN ('public', 'internal')
		OR EXISTS (SELECT 1 FROM label_grants lg
		           JOIN knowledge_labels kl ON kl.id = lg.label_id
		           WHERE lg.workspace_id = %[1]s.org_id
		             AND kl.sensitivity = %[1]s.sensitivity
		             AND (lg.user_id = $%[2]d::uuid OR lg.role_id = ANY($%[3]d::uuid[]))))`, alias, userArg, rolesArg)
}

// DocReadPredicate is the full read rule (space visibility AND sensitivity) as
// a SQL fragment over the documents alias. Every SQL seam that feeds
// retrieval, answers, citations or export MUST compose it.
func DocReadPredicate(alias string, userArg, rolesArg int) string {
	return "(" + spaces.DocReadPredicate(alias, userArg) + " AND " + SensitivityPredicate(alias, userArg, rolesArg) + ")"
}

type ctxKey struct{}

// WithCaller pins the reader for every downstream seam (answer pipeline,
// catalog, memory recall, citations). Non-HTTP entry points (MCP) use it.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, ctxKey{}, c)
}

// FromContext returns the pinned caller, else one derived from the
// authenticated request identity, else the anonymous (fail-closed) caller.
func FromContext(ctx context.Context) Caller {
	if c, ok := ctx.Value(ctxKey{}).(Caller); ok {
		return c
	}
	if rc := types.FromContext(ctx); rc != nil && rc.Identity != nil {
		return CallerFromIdentity(rc.Identity)
	}
	return Caller{}
}

// CallerFromIdentity builds a Caller from an authenticated identity.
func CallerFromIdentity(id *types.Identity) Caller {
	if id == nil {
		return Caller{}
	}
	c := Caller{}
	if id.OrganizationID != uuid.Nil {
		c.OrgID = id.OrganizationID.String()
	}
	if id.UserID != uuid.Nil {
		c.UserID = id.UserID.String()
	}
	for _, r := range id.Roles {
		if r.ID != uuid.Nil {
			c.RoleIDs = append(c.RoleIDs, r.ID.String())
		}
	}
	return c
}
