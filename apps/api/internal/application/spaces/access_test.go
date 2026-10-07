package spaces

import "testing"

func TestWriteRule(t *testing.T) {
	cases := []struct {
		name          string
		role          string
		manager       bool
		inSpace       bool
		spaceRole     string
		creator       bool
		write, delete bool
	}{
		{"manager, commons", "admin", true, false, "", false, true, true},
		{"manager, space without role", "owner", true, true, "", false, true, true},
		{"member, commons", "member", false, false, "", false, true, false},
		{"member, space owner", "member", false, true, "owner", false, true, true},
		{"member, space contributor", "member", false, true, "contributor", false, true, true},
		{"member, space viewer", "member", false, true, "viewer", false, false, false},
		{"member, open space no role", "member", false, true, "", false, false, false},
		{"viewer, commons", "viewer", false, false, "", false, false, false},
		{"viewer, space contributor", "viewer", false, true, "contributor", false, false, false},
		// Creators: always delete their own item, edits still follow the space role.
		{"member creator, commons", "member", false, false, "", true, true, true},
		{"member creator, space viewer", "member", false, true, "viewer", true, false, true},
		{"member creator, open space no role", "member", false, true, "", true, false, true},
		{"member creator, space contributor", "member", false, true, "contributor", true, true, true},
		{"viewer creator, commons", "viewer", false, false, "", true, false, false},
	}
	for _, c := range cases {
		w, d := WriteRule(c.role, c.manager, c.inSpace, c.spaceRole, c.creator)
		if w != c.write || d != c.delete {
			t.Errorf("%s: WriteRule = (%v, %v), want (%v, %v)", c.name, w, d, c.write, c.delete)
		}
	}
}
