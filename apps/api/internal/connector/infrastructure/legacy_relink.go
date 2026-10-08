package infrastructure

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connector items synced before provenance (migration 091) carry no
// connection, so a later sync can neither update nor trash them — it adds a
// fresh copy instead. RelinkLegacyItems links such an item to its connection
// only when that is certain:
//
//   - it is a connector item (source_type 'connector'), live, unlinked;
//   - its stored filename is "<external id>.md" in a format whose id
//     alphabet the old filename sanitizer left intact (so the filename IS the
//     external id the provider reports today) — e.g. gdrive-<file id>,
//     jira-<KEY-n>, notion-<uuid>; ids that may contain '/', ':' or '!'
//     (GitHub, GitLab, Dropbox, OneDrive, Outlook, Slack digests) are left
//     alone;
//   - the workspace has exactly one connection of that provider ever
//     (native or through Nango, deleted ones included), it is live, and it
//     existed when the item was synced;
//   - no other unlinked item has the same external id (an edited source
//     item used to be re-ingested as a second copy — which copy is current
//     can't be known), and no linked live item already has it.
//
// Everything else is left untouched and counted. Idempotent: only unlinked
// rows are ever touched, so re-running it changes nothing.

// legacyFormat is an external-id format the relink trusts.
type legacyFormat struct {
	re         *regexp.Regexp
	provider   string
	objectType string
}

var legacyFormats = []legacyFormat{
	{regexp.MustCompile(`^gdrive-[A-Za-z0-9_-]+$`), "google_drive", "documents"},
	{regexp.MustCompile(`^notion-[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}$`), "notion", "documents"},
	{regexp.MustCompile(`^confluence-[0-9]+$`), "confluence", "documents"},
	{regexp.MustCompile(`^jira-[A-Z][A-Z0-9_]*-[0-9]+$`), "jira", "issues"},
	{regexp.MustCompile(`^asana-[0-9]+$`), "asana", "issues"},
	{regexp.MustCompile(`^clickup-[0-9a-z]+$`), "clickup", "issues"},
	{regexp.MustCompile(`^zendesk-[0-9]+$`), "zendesk", "issues"},
	{regexp.MustCompile(`^linear-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`), "linear", "issues"},
	{regexp.MustCompile(`^gmail-[0-9a-f]+$`), "gmail", "messages"},
	{regexp.MustCompile(`^hubspot-contact-[0-9]+$`), "hubspot", "documents"},
	{regexp.MustCompile(`^salesforce-account-[A-Za-z0-9]{15,18}$`), "salesforce", "documents"},
}

// RelinkStats counts what a relink pass did.
type RelinkStats struct {
	Candidates          int
	Linked              int
	UnknownFormat       int
	AmbiguousConnection int
	DuplicateCopies     int
	AlreadyLinked       int
}

// RelinkLegacyItems runs the relink over every workspace with connections.
// nangoToNative maps a Nango provider to the native provider that syncs it.
func RelinkLegacyItems(ctx context.Context, pool *pgxpool.Pool, nangoToNative map[string]string, log *slog.Logger) RelinkStats {
	var total RelinkStats
	rows, err := pool.Query(ctx, `SELECT DISTINCT org_id::text FROM connectors`)
	if err != nil {
		log.Warn("legacy relink: list workspaces", "error", err)
		return total
	}
	var orgs []string
	for rows.Next() {
		var o string
		if rows.Scan(&o) == nil {
			orgs = append(orgs, o)
		}
	}
	rows.Close()
	for _, org := range orgs {
		st, err := RelinkLegacyItemsForOrg(ctx, pool, org, nangoToNative)
		if err != nil {
			log.Warn("legacy relink failed for a workspace", "org_id", org, "error", err)
			continue
		}
		total.Candidates += st.Candidates
		total.Linked += st.Linked
		total.UnknownFormat += st.UnknownFormat
		total.AmbiguousConnection += st.AmbiguousConnection
		total.DuplicateCopies += st.DuplicateCopies
		total.AlreadyLinked += st.AlreadyLinked
	}
	if total.Candidates > 0 {
		log.Info("legacy connector items re-linked to their connections",
			"candidates", total.Candidates, "linked", total.Linked, "left_unknown_id_format", total.UnknownFormat,
			"left_ambiguous_connection", total.AmbiguousConnection, "left_duplicate_copies", total.DuplicateCopies,
			"left_already_linked_elsewhere", total.AlreadyLinked)
	}
	return total
}

type relinkConn struct {
	id, native string
	created    time.Time
	deleted    bool
}

// RelinkLegacyItemsForOrg relinks one workspace's items (tenant-scoped, so
// it works under row-level security).
func RelinkLegacyItemsForOrg(ctx context.Context, pool *pgxpool.Pool, orgID string, nangoToNative map[string]string) (RelinkStats, error) {
	var st RelinkStats
	tx, err := pool.Begin(ctx)
	if err != nil {
		return st, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_org', $1, true)`, orgID); err != nil {
		return st, err
	}

	// The workspace's connections, by the native provider that syncs them.
	byProvider := map[string][]relinkConn{}
	crows, err := tx.Query(ctx, `SELECT id::text, provider_name, auth_backend, created_at, deleted_at IS NOT NULL
		FROM connectors WHERE org_id = $1`, orgID)
	if err != nil {
		return st, err
	}
	for crows.Next() {
		var c relinkConn
		var provider, backend string
		if err := crows.Scan(&c.id, &provider, &backend, &c.created, &c.deleted); err != nil {
			crows.Close()
			return st, err
		}
		c.native = provider
		if backend == "nango" {
			c.native = nangoToNative[provider]
		}
		if c.native != "" {
			byProvider[c.native] = append(byProvider[c.native], c)
		}
	}
	crows.Close()

	type cand struct {
		id, ext string
		format  legacyFormat
		created time.Time
	}
	drows, err := tx.Query(ctx, `SELECT id::text, original_filename, created_at FROM documents
		WHERE org_id = $1 AND connection_id IS NULL AND deleted_at IS NULL AND source_type = 'connector'
		  AND original_filename LIKE '%.md'`, orgID)
	if err != nil {
		return st, err
	}
	var cands []cand
	stems := map[string]int{}
	for drows.Next() {
		var c cand
		var filename string
		if err := drows.Scan(&c.id, &filename, &c.created); err != nil {
			drows.Close()
			return st, err
		}
		st.Candidates++
		c.ext = strings.TrimSuffix(filename, ".md")
		matched := false
		for _, f := range legacyFormats {
			if f.re.MatchString(c.ext) {
				c.format, matched = f, true
				break
			}
		}
		if !matched {
			st.UnknownFormat++
			continue
		}
		stems[c.ext]++
		cands = append(cands, c)
	}
	drows.Close()

	for _, c := range cands {
		if stems[c.ext] > 1 {
			st.DuplicateCopies++
			continue
		}
		conns := byProvider[c.format.provider]
		if len(conns) != 1 || conns[0].deleted || conns[0].created.After(c.created) {
			st.AmbiguousConnection++
			continue
		}
		tag, err := tx.Exec(ctx, `UPDATE documents d SET connection_id = $3, source_provider = $4, source_object_type = $5,
			    external_id = $6, sync_state = 'synced', updated_at = now()
			WHERE d.id = $1 AND d.org_id = $2 AND d.connection_id IS NULL
			  AND NOT EXISTS (SELECT 1 FROM documents o WHERE o.org_id = $2 AND o.connection_id = $3
			                  AND o.external_id = $6 AND o.deleted_at IS NULL)`,
			c.id, orgID, conns[0].id, c.format.provider, c.format.objectType, c.ext)
		if err != nil {
			return st, err
		}
		if tag.RowsAffected() == 0 {
			st.AlreadyLinked++
			continue
		}
		st.Linked++
	}
	return st, tx.Commit(ctx)
}
