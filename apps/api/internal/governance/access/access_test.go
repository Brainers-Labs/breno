package access

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"company-brain/api/internal/shared/types"
	"github.com/google/uuid"
)

func TestDocReadPredicateComposesSpacesAndLabels(t *testing.T) {
	p := DocReadPredicate("d", 4, 5)
	for _, want := range []string{
		"km.user_id = $4::uuid",          // space membership
		"ks.visibility = 'open'",         // open spaces
		"IN ('public', 'internal')",      // always-readable tiers
		"lg.user_id = $4::uuid",          // user grant
		"lg.role_id = ANY($5::uuid[])",   // role grant
		"lg.workspace_id = d.org_id",     // grants are workspace-scoped
		"kl.sensitivity = d.sensitivity", // grant must match the doc's label
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("predicate missing %q:\n%s", want, p)
		}
	}
}

func TestCallerFromIdentityCarriesRoleIDs(t *testing.T) {
	u, o := uuid.New(), uuid.New()
	c := CallerFromIdentity(&types.Identity{UserID: u, OrganizationID: o, Roles: []types.Role{{Name: "member", ID: StandardUserRoleID}, {Name: "x"}}})
	if c.UserID != u.String() || c.OrgID != o.String() || len(c.RoleIDs) != 1 || c.RoleIDs[0] != StandardUserRoleID.String() {
		t.Fatalf("caller = %+v", c)
	}
	if got := (Caller{}).UserArg(); got != "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("anonymous must bind the nil uuid, got %q", got)
	}
	if got := (Caller{RoleIDs: []string{"bad"}}).RolesArg(); len(got) != 0 {
		t.Fatalf("malformed role ids must be dropped: %v", got)
	}
}

func TestMembershipRoleIDs(t *testing.T) {
	if RoleIDForMembership("Admin") != OrgOwnerRoleID || RoleIDForMembership("viewer") != StandardUserRoleID || RoleIDForMembership("weird") != StandardUserRoleID {
		t.Fatal("membership role mapping wrong")
	}
	if ids := MembershipRoleIDs("", true); len(ids) != 1 || ids[0] != SuperAdminRoleID {
		t.Fatalf("super admin only: %v", ids)
	}
	if ids := MembershipRoleIDs("", false); len(ids) != 0 {
		t.Fatalf("non-member gets no roles: %v", ids)
	}
}

// TestReadSeamsApplyTheRule is the conformance check: every seam that feeds
// retrieval, answers, citations or export must apply the shared rule.
func TestReadSeamsApplyTheRule(t *testing.T) {
	// Each seam names the tokens it must contain. A file that resolves ids
	// through more than one shape of the rule (the export does: items,
	// memory records and decisions) names each one, so deleting any single
	// call site fails this test rather than being masked by the others.
	seams := map[string][]string{
		"../../application/search/keyword_retriever.go":               {"access.DocReadPredicate("},
		"../../application/search/metadata_retriever.go":              {"access.DocReadPredicate("},
		"../../infrastructure/search/postgres_similarity_provider.go": {"access.DocReadPredicate("},
		"../../infrastructure/search/postgres_catalog_provider.go":    {"access.DocReadPredicate("},
		"../../application/search/context_builder.go":                 {"access.DocReadPredicate("},
		"../../application/graph/graph_reasoner.go":                   {"access.DocReadPredicate("},
		"../../application/graph/entity_resolver.go":                  {"access.DocReadPredicate("},
		"../../application/search/graph_retriever.go":                 {"ReadableEvidence("},
		"../../application/search/context_orchestrator.go":            {"FilterMemory("},
		"../../application/portability/service.go":                    {"ReadableDocs("},
		"../../interfaces/mcp/tools/knowledge.go":                     {"ReadableDocs("},
		"../../application/knowledgeapi/service.go":                   {"access.DocReadPredicate("},
		// The v2 export: items, memory and decisions each resolve through the
		// shared rule, and an export is only as safe as its weakest seam.
		"../../application/portability/collect.go": {
			"ReadableDocs(", "FilterMemory(", "FilterDecisions(",
		},
	}
	for seam, want := range seams {
		b, err := os.ReadFile(filepath.Clean(seam))
		if err != nil {
			t.Fatalf("read %s: %v", seam, err)
		}
		for _, token := range want {
			if !strings.Contains(string(b), token) {
				t.Errorf("%s does not apply %s — read-access seam unenforced", seam, token)
			}
		}
	}
}
