package platform

import (
	"strings"
	"testing"
)

func TestRolePredicates(t *testing.T) {
	for _, r := range []string{RoleSuperAdmin, RoleAdmin, RoleMember, RoleViewer} {
		if !AssignableRole(r) {
			t.Fatalf("%s should be assignable", r)
		}
	}
	if AssignableRole(RoleOwner) || AssignableRole("nope") {
		t.Fatal("owner and unknown roles must not be assignable")
	}
	for _, r := range []string{RoleAdmin, RoleMember, RoleViewer} {
		if !InvitableRole(r) {
			t.Fatalf("%s should be invitable", r)
		}
	}
	if InvitableRole(RoleOwner) || InvitableRole(RoleSuperAdmin) {
		t.Fatal("owner/super_admin must not be invitable")
	}
	if roleRank(RoleOwner) <= roleRank(RoleSuperAdmin) || roleRank(RoleAdmin) <= roleRank(RoleMember) || roleRank("") != 0 {
		t.Fatal("role rank order is wrong")
	}
}

func TestNormalizePlan(t *testing.T) {
	cases := map[string]string{
		"":             PlanSolo,
		"solo":         PlanSolo,
		"individual":   PlanSolo,
		"free":         PlanSolo,
		"team":         PlanTeam,
		"basic":        PlanTeam,
		"organization": PlanOrganization,
		"business":     PlanOrganization,
		"pro":          PlanOrganization,
		"enterprise":   PlanEnterprise,
		"  TEAM  ":     PlanTeam,
	}
	for in, want := range cases {
		got, err := NormalizePlan(in)
		if err != nil || got != want {
			t.Fatalf("NormalizePlan(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizePlan("platinum"); err == nil {
		t.Fatal("unknown plan must error")
	}
}

func TestDefaultWorkspaceName(t *testing.T) {
	if got := defaultWorkspaceName("Ada", "ada@example.com"); got != "Ada's workspace" {
		t.Fatalf("got %q", got)
	}
	if got := defaultWorkspaceName("", "ada@example.com"); got != "ada's workspace" {
		t.Fatalf("got %q", got)
	}
	if got := defaultWorkspaceName("", ""); got != "My workspace" {
		t.Fatalf("got %q", got)
	}
}

func TestCleanClientName(t *testing.T) {
	if got := cleanClientName("  Claude   Desktop\n"); got != "Claude Desktop" {
		t.Fatalf("got %q", got)
	}
	if got := cleanClientName("\x00\x01"); got != "MCP client" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("x", 150)
	if got := cleanClientName(long); len([]rune(got)) != 100 {
		t.Fatalf("long name length = %d", len([]rune(got)))
	}
}

func TestRedirectWith(t *testing.T) {
	got := redirectWith("https://example.com/cb?existing=1", map[string]string{"code": "abc", "empty": ""})
	if !strings.Contains(got, "code=abc") || !strings.Contains(got, "existing=1") || strings.Contains(got, "empty=") {
		t.Fatalf("got %q", got)
	}
}

func TestHashHelpers(t *testing.T) {
	if sha256Hex("x") == "" || sha256Hex("x") == sha256Hex("y") {
		t.Fatal("sha256Hex is wrong")
	}
	if !hashEqual("a", "a") || hashEqual("a", "b") {
		t.Fatal("hashEqual is wrong")
	}
}
