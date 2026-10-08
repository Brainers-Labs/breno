package server

import (
	"testing"

	"github.com/google/uuid"
)

func TestSession_AllowsTool(t *testing.T) {
	cases := []struct {
		name    string
		scopes  []string
		tool    string
		allowed bool
	}{
		// Unscoped (internal) sessions keep full access to everything.
		// Unscoped (internal, session-JWT) sessions reach every real tool but
		// nothing outside the allow-list — no demo/simulated tool exists.
		{"internal cannot reach an unlisted tool", nil, "query_knowledge", false},
		{"internal sees real tool", nil, "list_documents", true},
		{"internal sees capture", nil, "capture_note", true},
		// Scoped sessions: only allow-listed real tools their scope grants.
		{"read grants list_documents", []string{"read"}, "list_documents", true},
		{"read grants read_document", []string{"read"}, "read_document", true},
		{"read does not grant ask", []string{"read"}, "ask_knowledge", false},
		{"ask grants ask", []string{"ask"}, "ask_knowledge", true},
		{"export grants export", []string{"export"}, "export_knowledge", true},
		{"multi-scope", []string{"read", "export"}, "export_knowledge", true},
		{"read grants search/fetch/sources", []string{"read"}, "fetch", true},
		{"read grants list_sources", []string{"read"}, "list_sources", true},
		{"read does not grant capture", []string{"read", "ask", "export"}, "capture_note", false},
		{"write grants capture_note", []string{"write"}, "capture_note", true},
		{"write grants capture_url", []string{"write"}, "capture_url", true},
		{"write does not grant search", []string{"write"}, "search", false},
		// Unlisted names are never reachable, whatever the scope.
		{"scoped cannot reach unlisted tool", []string{"read", "ask", "export", "write"}, "query_knowledge", false},
		{"scoped cannot reach graph_impact", []string{"read"}, "graph_impact", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := NewScopedSession(uuid.New(), uuid.New(), c.scopes)
			if c.scopes == nil {
				s = NewSession(uuid.New(), uuid.New())
			}
			if got := s.AllowsTool(c.tool); got != c.allowed {
				t.Fatalf("AllowsTool(%q) with scopes %v = %v, want %v", c.tool, c.scopes, got, c.allowed)
			}
		})
	}
}
