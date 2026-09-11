package actions

import "testing"

func TestIsValidStatus(t *testing.T) {
	cases := []struct {
		s    string
		want bool
	}{
		{string(StatusPending), true},
		{string(StatusRequiresApproval), true},
		{string(StatusApproved), true},
		{string(StatusExecuted), true},
		{string(StatusDenied), true},
		{"unknown", false},
		{"", false},
	}
	for _, c := range cases {
		if got := IsValidStatus(c.s); got != c.want {
			t.Fatalf("IsValidStatus(%q)=%v want %v", c.s, got, c.want)
		}
	}
}

func TestActionRequiresApproval(t *testing.T) {
	a := &Action{LadderLevel: 1}
	if a.RequiresApproval() {
		t.Fatal("level 1 should not require approval")
	}
	a.LadderLevel = 2
	if !a.RequiresApproval() {
		t.Fatal("level 2 should require approval")
	}
	a.LadderLevel = 3
	if !a.RequiresApproval() {
		t.Fatal("level 3 should require approval")
	}
}
