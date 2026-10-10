package middleware

import "testing"

func TestRoleIDForMembership(t *testing.T) {
	cases := map[string]string{
		"owner":       orgOwnerRoleID.String(),
		"admin":       orgOwnerRoleID.String(),
		"Admin":       orgOwnerRoleID.String(),
		"member":      standardUserRoleID.String(),
		"viewer":      standardUserRoleID.String(),
		"":            standardUserRoleID.String(),
		"super admin": standardUserRoleID.String(), // platform role never comes from a membership row
		"superadmin":  standardUserRoleID.String(), // unrecognised spellings never escalate
	}
	for role, want := range cases {
		if got := roleIDForMembership(role).String(); got != want {
			t.Errorf("roleIDForMembership(%q) = %s, want %s", role, got, want)
		}
	}
}

func TestViewerMayWrite(t *testing.T) {
	allowed := []string{"/api/v1/search/ask", "/api/v1/auth/logout", "/api/v1/me", "/api/v1/notifications/abc/read", "/api/v1/intelligence/memory/recall", "/api/v1/graph/search"}
	for _, p := range allowed {
		if !viewerMayWrite(p) {
			t.Errorf("viewer should be allowed to POST %s", p)
		}
	}
	denied := []string{"/api/v1/documents/upload", "/api/v1/intelligence/memory/remember", "/api/v1/actions/request", "/api/v1/meeting", "/api/v1/mes"}
	for _, p := range denied {
		if viewerMayWrite(p) {
			t.Errorf("viewer must not be allowed to POST %s", p)
		}
	}
}
