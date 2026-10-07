package services

import (
	"context"
	"fmt"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/domain/entities"
	"company-brain/api/internal/governance/access"
	"github.com/google/uuid"
)

// DedupeReader is the read rule dedupe applies before pointing a caller at an
// existing item (satisfied by *access.Checker). A duplicate the caller cannot
// read — a restricted space they are not in, a sensitivity label they lack,
// someone else's private item — is not a duplicate for them: answering with
// its id would leak that it exists and swallow their capture into an item
// they cannot open, so a separate item is created instead.
type DedupeReader interface {
	ReadableDocs(ctx context.Context, caller access.Caller, docIDs []string) (map[string]bool, error)
	ResolveRoles(ctx context.Context, orgID, userID uuid.UUID) ([]uuid.UUID, error)
}

// dedupeActor resolves who an ingest/capture is for. system=true means no
// person is pointed at the result (connector sync, an anonymous background
// path), so any non-private match may dedupe.
func dedupeActor(ctx context.Context, reader DedupeReader, orgID string) (caller access.Caller, system bool, err error) {
	attr := docattr.From(ctx)
	if attr.SourceType == docattr.SourceConnector {
		return access.Caller{}, true, nil
	}
	caller = access.FromContext(ctx)
	if attr.CreatedBy != "" && attr.CreatedBy != caller.UserID {
		// An explicit creator (extension token, WhatsApp, meetings) is the
		// person the item is for.
		caller = access.Caller{UserID: attr.CreatedBy}
	}
	if caller.UserID == "" {
		return access.Caller{}, true, nil
	}
	if len(caller.RoleIDs) == 0 && reader != nil {
		// Identities without roles (tokens, explicit creators) get the roles
		// of their membership in this workspace.
		org, oerr := uuid.Parse(orgID)
		uid, uerr := uuid.Parse(caller.UserID)
		if oerr == nil && uerr == nil {
			roles, rerr := reader.ResolveRoles(ctx, org, uid)
			if rerr != nil {
				return access.Caller{}, false, rerr
			}
			caller.RoleIDs = access.RoleStrings(roles)
		}
	}
	caller.OrgID = orgID
	return caller, false, nil
}

// firstDedupeMatch returns the first candidate (in the caller's preference
// order) that the actor may be pointed at, or nil.
func firstDedupeMatch(ctx context.Context, reader DedupeReader, orgID string, cands []*entities.Document) (*entities.Document, error) {
	if len(cands) == 0 {
		return nil, nil
	}
	caller, system, err := dedupeActor(ctx, reader, orgID)
	if err != nil {
		return nil, fmt.Errorf("dedupe access: %w", err)
	}
	creator := docattr.From(ctx).CreatedBy
	visible := make([]*entities.Document, 0, len(cands))
	for _, d := range cands {
		if d != nil && DedupeVisible(d, creator) {
			visible = append(visible, d)
		}
	}
	if len(visible) == 0 {
		return nil, nil
	}
	if system {
		return visible[0], nil
	}
	if reader == nil {
		// No read rule wired: fail closed to the caller's own items.
		for _, d := range visible {
			if d.CreatedBy != nil && caller.UserID != "" && *d.CreatedBy == caller.UserID {
				return d, nil
			}
		}
		return nil, nil
	}
	ids := make([]string, 0, len(visible))
	for _, d := range visible {
		ids = append(ids, d.ID)
	}
	readable, err := reader.ReadableDocs(ctx, caller, ids)
	if err != nil {
		return nil, fmt.Errorf("dedupe access: %w", err)
	}
	for _, d := range visible {
		if readable[d.ID] {
			return d, nil
		}
	}
	return nil, nil
}
