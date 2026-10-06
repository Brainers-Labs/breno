package spaces

import "testing"

func TestWriteRule(t *testing.T) {
	cases := []struct {
		name          string
		role          string
		manager       bool
		inSpace       bool
		spaceRole     string
		write, delete bool
	}{
		{"manager, commons", "admin", true, false, "", true, true},
		{"manager, space without role", "owner", true, true, "", true, true},
		{"member, commons", "member", false, false, "", true, false},
		{"member, space owner", "member", false, true, "owner", true, true},
		{"member, space contributor", "member", false, true, "contributor", true, true},
		{"member, space viewer", "member", false, true, "viewer", false, false},
		{"member, open space no role", "member", false, true, "", false, false},
		{"viewer, commons", "viewer", false, false, "", false, false},
		{"viewer, space contributor", "viewer", false, true, "contributor", false, false},
	}
	for _, c := range cases {
		w, d := WriteRule(c.role, c.manager, c.inSpace, c.spaceRole)
		if w != c.write || d != c.delete {
			t.Errorf("%s: WriteRule = (%v, %v), want (%v, %v)", c.name, w, d, c.write, c.delete)
		}
	}
}
