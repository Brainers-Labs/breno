package zoom

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrAccountNotLinked: no workspace has linked this Zoom account; its
	// recordings are rejected rather than routed to a default workspace.
	ErrAccountNotLinked = errors.New("zoom account is not linked to a workspace")
	// ErrAccountTaken: the Zoom account is already linked to another workspace.
	ErrAccountTaken = errors.New("this Zoom account is already linked to another workspace")
	// ErrInvalidAccountID: blank or implausible account id.
	ErrInvalidAccountID = errors.New("enter the Zoom account ID (Zoom → Admin → Account Profile)")
)

// MaxAccountIDLength bounds an account id (Zoom's are ~22 characters).
const MaxAccountIDLength = 128

// AccountStore maps Zoom account ids to workspaces (zoom_accounts, migration
// 089). One Zoom account belongs to one workspace and a workspace links at
// most one Zoom account. The table is not under RLS: the webhook resolves the
// tenant from the account id before any tenant context exists; every
// settings read/write is filtered by the caller's org.
type AccountStore struct {
	pool *pgxpool.Pool
}

func NewAccountStore(pool *pgxpool.Pool) *AccountStore { return &AccountStore{pool: pool} }

// NormalizeAccountID trims and validates an account id.
func NormalizeAccountID(accountID string) (string, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" || len(accountID) > MaxAccountIDLength || strings.ContainsAny(accountID, " \t\r\n") {
		return "", ErrInvalidAccountID
	}
	return accountID, nil
}

// OrgForAccount returns the workspace that linked accountID.
func (s *AccountStore) OrgForAccount(ctx context.Context, accountID string) (uuid.UUID, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return uuid.Nil, ErrAccountNotLinked
	}
	var org uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT org_id FROM zoom_accounts WHERE account_id = $1`, accountID).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrAccountNotLinked
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("look up zoom account: %w", err)
	}
	return org, nil
}

// AccountForOrg returns the workspace's linked Zoom account id ("" if none).
func (s *AccountStore) AccountForOrg(ctx context.Context, orgID uuid.UUID) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT account_id FROM zoom_accounts WHERE org_id = $1`, orgID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load zoom account: %w", err)
	}
	return id, nil
}

// SetAccount links accountID to orgID, replacing the workspace's previous
// link. An empty accountID unlinks.
func (s *AccountStore) SetAccount(ctx context.Context, orgID uuid.UUID, accountID string, by uuid.UUID) error {
	if strings.TrimSpace(accountID) == "" {
		_, err := s.pool.Exec(ctx, `DELETE FROM zoom_accounts WHERE org_id = $1`, orgID)
		return err
	}
	accountID, err := NormalizeAccountID(accountID)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var owner uuid.UUID
	err = tx.QueryRow(ctx, `SELECT org_id FROM zoom_accounts WHERE account_id = $1 FOR UPDATE`, accountID).Scan(&owner)
	switch {
	case err == nil && owner != orgID:
		return ErrAccountTaken
	case err == nil:
		return tx.Commit(ctx) // already linked to this workspace
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM zoom_accounts WHERE org_id = $1`, orgID); err != nil {
		return err
	}
	var createdBy any
	if by != uuid.Nil {
		createdBy = by
	}
	if _, err := tx.Exec(ctx, `INSERT INTO zoom_accounts (account_id, org_id, created_by) VALUES ($1, $2, $3)`, accountID, orgID, createdBy); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrAccountTaken // lost a race with another workspace
		}
		return err
	}
	return tx.Commit(ctx)
}
