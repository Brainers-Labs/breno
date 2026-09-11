package contextbridge

import "testing"

func TestContainsAcme(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"meeting with Acme investor tomorrow", true},
		{"ACME", true},
		{"acme lowercase", true},
		{"no match here", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := ContainsAcme(tc.input); got != tc.want {
			t.Fatalf("ContainsAcme(%q)=%v want %v", tc.input, got, tc.want)
		}
	}
}

func TestProposalMessage(t *testing.T) {
	m := ProposalMessage("Acme Workspace")
	if m == "" {
		t.Fatal("empty message")
	}
	if !ContainsAcme("Acme") {
		t.Fatal("helper broken")
	}
}

func TestBridgeRequestIsConsented(t *testing.T) {
	b := &BridgeRequest{Status: StatusPending}
	if b.IsConsented() {
		t.Fatal("pending should not be consented")
	}
	b.Status = StatusConsented
	if !b.IsConsented() {
		t.Fatal("consented should be true")
	}
}
