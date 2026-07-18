package server

// scopeForTool maps a tool name to the token scope that unlocks it for an
// EXTERNAL (scoped) session. This is a deliberate allow-list: any tool absent
// from this map — including the internal demo/simulation tools — is invisible
// and uncallable from outside, no matter what scopes a token carries. Only
// tools backed by real org data belong here.
var scopeForTool = map[string]string{
	// scope "read" — list and read the org's captured knowledge.
	"list_documents": "read",
	"read_document":  "read",
	// scope "ask" — grounded Q&A over the knowledge base.
	"ask_knowledge": "ask",
	// scope "export" — portable knowledge bundles.
	"export_knowledge": "export",
}

// scoped reports whether the session is an external, scope-limited one.
func (s *Session) scoped() bool { return len(s.Scopes) > 0 }

// AllowsTool decides whether this session may call the named tool. Unscoped
// (internal) sessions keep full access; scoped sessions require the tool to be
// allow-listed AND its scope granted.
func (s *Session) AllowsTool(name string) bool {
	if !s.scoped() {
		return true
	}
	need, listed := scopeForTool[name]
	if !listed {
		return false
	}
	for _, sc := range s.Scopes {
		if sc == need {
			return true
		}
	}
	return false
}
