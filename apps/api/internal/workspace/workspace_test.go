package workspace

import (
	"testing"

	"github.com/google/uuid"
)

func TestFromOrgAccountType(t *testing.T) {
	cases := []struct {
		in   string
		want Type
	}{
		{"personal", TypePersonal},
		{"organization", TypeOrganization},
		{"", TypePersonal},
		{"unknown", Type("unknown")},
	}
	for _, c := range cases {
		if got := fromOrgAccountType(c.in); got != c.want {
			t.Fatalf("fromOrgAccountType(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestWorkspaceScope(t *testing.T) {
	if (Workspace{Type: TypePersonal}).Scope() != "personal" {
		t.Fatal("personal scope")
	}
	if (Workspace{Type: TypeOrganization}).Scope() != "organization" {
		t.Fatal("org scope")
	}
	if !(Workspace{Type: TypePersonal}).IsPersonal() {
		t.Fatal("IsPersonal")
	}
	if !(Workspace{Type: TypeOrganization}).IsOrganization() {
		t.Fatal("IsOrganization")
	}
	if (Workspace{Type: TypePersonal}).IsOrganization() {
		t.Fatal("personal should not be org")
	}
}

func TestWorkspaceIsolationInvariant(t *testing.T) {
	// Personal workspace must not equal organization workspace even for same user.
	personal := Workspace{ID: uuid.New(), Type: TypePersonal, Name: "Alice Brain"}
	org := Workspace{ID: uuid.New(), Type: TypeOrganization, Name: "Acme Inc"}
	if personal.ID == org.ID {
		t.Fatal("distinct workspaces must have distinct IDs")
	}
	if personal.Scope() == org.Scope() {
		t.Fatal("scopes must differ for isolation")
	}
	if personal.IsPersonal() == org.IsPersonal() {
		t.Fatal("type check must distinguish")
	}
}

func TestSummaryTypeMapping(t *testing.T) {
	s := Summary{Type: fromOrgAccountType("personal")}
	if s.Type != TypePersonal {
		t.Fatal("summary type mapping")
	}
}
