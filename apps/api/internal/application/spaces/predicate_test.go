package spaces

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocReadPredicateShape(t *testing.T) {
	p := DocReadPredicate("d", 4)

	for _, want := range []string{
		"d.space_id IS NULL",          // commons stays visible
		"ks.visibility = 'open'",      // open spaces are org-visible
		"km.user_id = $4::uuid",       // membership binds the caller
		"sh.subject_id = $4::uuid",    // per-object shares bind the caller
		"sh.object_type = 'document'", // shares are typed
		"ks.deleted_at IS NULL",       // deleted spaces grant nothing
		// private items: their creator only (migration 090)
		"d.visibility IS DISTINCT FROM 'private' OR d.created_by = $4::uuid",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("predicate missing %q:\n%s", want, p)
		}
	}

	if got := DocReadPredicate("docs", 2); !strings.Contains(got, "docs.space_id") || !strings.Contains(got, "$2::uuid") {
		t.Fatalf("alias/arg not threaded: %s", got)
	}
}

func TestUserOrNil(t *testing.T) {
	if UserOrNil("") != NilUserID {
		t.Fatal("empty identity must bind the nil uuid (fail-closed)")
	}
	if UserOrNil("abc") != "abc" {
		t.Fatal("identity must pass through")
	}
}

// TestReadSeamsUseThePredicate is the ADR-010 conformance check: every SQL
// read seam that feeds answers must compose DocReadPredicate. If a seam is
// added or an existing one drops the predicate, this fails.
func TestReadSeamsUseThePredicate(t *testing.T) {
	seams := []string{
		"../search/keyword_retriever.go",
		"../search/metadata_retriever.go",
		"../../infrastructure/search/postgres_similarity_provider.go",
	}
	for _, seam := range seams {
		b, err := os.ReadFile(filepath.Clean(seam))
		if err != nil {
			t.Fatalf("read %s: %v", seam, err)
		}
		// access.DocReadPredicate composes spaces.DocReadPredicate with the
		// sensitivity-label rule; either form enforces ADR-010.
		if !strings.Contains(string(b), "spaces.DocReadPredicate(") && !strings.Contains(string(b), "access.DocReadPredicate(") {
			t.Errorf("%s does not apply spaces.DocReadPredicate — ADR-010 read seam unenforced", seam)
		}
	}
}
