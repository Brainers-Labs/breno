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
		{string(StatusExpired), true},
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
	for status, want := range map[Status]bool{
		StatusPending: true, StatusRequiresApproval: true,
		StatusApproved: false, StatusExecuted: false, StatusDenied: false, StatusExpired: false,
	} {
		if got := (&Action{Status: status}).RequiresApproval(); got != want {
			t.Errorf("%s: RequiresApproval() = %v, want %v", status, got, want)
		}
	}
	if !(&Action{Status: StatusExpired}).IsTerminal() {
		t.Fatal("an expired action is final")
	}
}
