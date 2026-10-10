// Package compliance implements GDPR data-subject requests (export + erasure)
// and audit-log export (H5.5). All operations are org-scoped so an admin can
// only act on subjects within their own tenant.
package compliance

import (
	"context"
	"fmt"
	"time"

	"company-brain/api/internal/application/platform"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// ExportUser gathers a user's personal data across the system for a GDPR
// access request. Scoped to the org: the user must be a member. Returns a
// structured document suitable for JSON serialization.
func (s *Service) ExportUser(ctx context.Context, orgID, userID uuid.UUID) (map[string]interface{}, error) {
	// Membership check keeps this org-scoped.
	var member bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM organization_members WHERE user_id=$1 AND org_id=$2 AND deleted_at IS NULL)`,
		userID, orgID).Scan(&member); err != nil {
		return nil, err
	}
	if !member {
		return nil, fmt.Errorf("user is not a member of this organization")
	}

	out := map[string]interface{}{"user_id": userID.String(), "exported_at": time.Now().UTC()}

	var email, name, status string
	var createdAt, lastLogin *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT email, name, status, created_at, last_login FROM users WHERE id=$1`, userID).
		Scan(&email, &name, &status, &createdAt, &lastLogin)
	if err != nil {
		return nil, err
	}
	out["profile"] = map[string]interface{}{
		"email": email, "name": name, "status": status,
		"created_at": createdAt, "last_login": lastLogin,
	}

	out["authentication_events"] = s.collect(ctx,
		`SELECT event_type, ip_address, user_agent, created_at FROM authentication_events WHERE user_id=$1 ORDER BY created_at`, userID)
	out["sessions"] = s.collect(ctx,
		`SELECT device_name, browser, ip_address, country, created_at, expires_at FROM sessions WHERE user_id=$1 ORDER BY created_at`, userID)
	out["notifications"] = s.collect(ctx,
		`SELECT title, message, read_at, created_at FROM notifications WHERE user_id=$1 ORDER BY created_at`, userID)

	return out, nil
}

// collect runs a query and returns rows as generic maps. Best effort — a
// missing table or column yields an empty slice rather than failing the whole
// export.
func (s *Service) collect(ctx context.Context, query string, args ...interface{}) []map[string]interface{} {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return []map[string]interface{}{}
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	var result []map[string]interface{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			continue
		}
		m := make(map[string]interface{}, len(fields))
		for i, f := range fields {
			m[string(f.Name)] = vals[i]
		}
		result = append(result, m)
	}
	if result == nil {
		result = []map[string]interface{}{}
	}
	return result
}

// EraseUser fulfils a GDPR erasure request by anonymizing the user's PII and
// deleting session/notification data, within a transaction. It does NOT delete
// the row (foreign keys and audit integrity), and it preserves the audit trail
// with the user id retained but personal identifiers scrubbed — the accepted
// GDPR posture of anonymization over destruction.
//
// It is the administrator's path, so it asserts that the user is a member of
// the workspace the administrator is acting in. Self-service account deletion
// has no such tenant to assert against and calls EraseAccount instead.
func (s *Service) EraseUser(ctx context.Context, orgID, userID uuid.UUID) error {
	var member bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM organization_members WHERE user_id=$1 AND org_id=$2)`,
		userID, orgID).Scan(&member); err != nil {
		return err
	}
	if !member {
		return fmt.Errorf("user is not a member of this organization")
	}
	return s.EraseAccount(ctx, userID)
}

// EraseAccount anonymizes an account outright — the self-service path behind
// DELETE /me, where the person is erasing themselves and there is no workspace
// whose membership could be asserted. The erasure itself is identical: the row
// stays so audit and history keep their foreign keys, with every personal
// identifier scrubbed.
func (s *Service) EraseAccount(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	anon := "erased+" + userID.String() + "@anonymized.invalid"
	if _, err := tx.Exec(ctx,
		`UPDATE users SET email=$1, name='Erased User', password_hash='', mfa_secret=NULL, backup_codes=NULL, status='erased', deleted_at=NOW() WHERE id=$2`,
		anon, userID); err != nil {
		return err
	}
	// Scrub PII in the authentication audit trail but keep the (now
	// anonymized) events for security forensics.
	if _, err := tx.Exec(ctx, `UPDATE authentication_events SET email=$1, ip_address=NULL, user_agent=NULL WHERE user_id=$2`, anon, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM notifications WHERE user_id=$1`, userID); err != nil {
		return err
	}
	// The account is erased everywhere, so every external MCP token it ever
	// minted — in any workspace — stops working now.
	if _, err := tx.Exec(ctx, platform.RevokeUserTokensSQL, userID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// ExportAuditLogs returns the org's audit trail since a timestamp, for SOC 2
// evidence and audit exports.
func (s *Service) ExportAuditLogs(ctx context.Context, orgID uuid.UUID, since time.Time) []map[string]interface{} {
	return s.collect(ctx,
		`SELECT action, resource_type, resource_id, actor_name, endpoint, http_method, outcome, created_at
		 FROM audit_logs WHERE org_id=$1 AND created_at >= $2 ORDER BY created_at DESC LIMIT 10000`,
		orgID, since)
}
