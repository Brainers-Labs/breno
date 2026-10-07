// Package spaces implements ADR-010: intra-org knowledge spaces (blueprint
// 6.1) and per-object sharing (6.4). RLS remains the org wall; this package
// is the single source of the application-layer space-visibility law.
package spaces

import "fmt"

// NilUserID is bound when a read path has no authenticated user. It matches
// no membership or share rows, so anonymous/internal readers see only the
// org commons and open spaces — fail-closed for restricted knowledge.
const NilUserID = "00000000-0000-0000-0000-000000000000"

// DocReadPredicate returns the SQL fragment that decides whether the
// requesting user may read a document (ADR-010 access rule). `alias` is the
// documents table alias in the enclosing query; `userArg` is the 1-based
// placeholder index the caller binds the user id to.
//
// Every read seam MUST compose this predicate rather than re-deriving the
// rule; grep for DocReadPredicate to enumerate where space law is enforced.
//
// Private items (documents.visibility = 'private', migration 090) are
// readable by their creator only — no space role, share or workspace role
// (not even a manager) opens them to anyone else.
func DocReadPredicate(alias string, userArg int) string {
	return PrivatePredicate(alias, userArg) + " AND " + spacePredicate(alias, userArg)
}

// PrivatePredicate is the owner-only half of the read rule.
func PrivatePredicate(alias string, userArg int) string {
	return fmt.Sprintf(`(%[1]s.visibility IS DISTINCT FROM 'private' OR %[1]s.created_by = $%[2]d::uuid)`, alias, userArg)
}

func spacePredicate(alias string, userArg int) string {
	return fmt.Sprintf(`(%[1]s.space_id IS NULL
		OR EXISTS (SELECT 1 FROM knowledge_spaces ks
		           WHERE ks.id = %[1]s.space_id AND ks.visibility = 'open' AND ks.deleted_at IS NULL)
		OR EXISTS (SELECT 1 FROM knowledge_space_members km
		           WHERE km.space_id = %[1]s.space_id AND km.user_id = $%[2]d::uuid)
		OR EXISTS (SELECT 1 FROM knowledge_shares sh
		           WHERE sh.object_type = 'document' AND sh.object_id = %[1]s.id
		             AND sh.subject_type = 'user' AND sh.subject_id = $%[2]d::uuid))`, alias, userArg)
}

// UserOrNil normalizes an identity for binding to DocReadPredicate.
func UserOrNil(userID string) string {
	if userID == "" {
		return NilUserID
	}
	return userID
}
