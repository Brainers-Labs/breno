package server

// scopeForTool maps each tool to the token scope that unlocks it. This is a
// deliberate allow-list: a tool absent from this map is invisible and
// uncallable from every session, internal or external, so nothing reaches a
// client unless it has been reviewed and backed by real workspace data.
var scopeForTool = map[string]string{
	// read — find, read and browse the knowledge the token's owner can read.
	"search":           "read",
	"fetch":            "read",
	"list_documents":   "read",
	"read_document":    "read",
	"list_sources":     "read",
	"company_context":  "read",
	"approval_status":  "read",
	"request_approval": "write",
	// ask — cited answers composed by Breno (debits coins).
	"ask_knowledge": "ask",
	// export — portable knowledge bundles.
	"export_knowledge": "export",
	// write — save new knowledge owned by the token's owner. capture_note
	// proposes a draft; capture_confirm executes it after a person saw it.
	"capture_note":    "write",
	"capture_confirm": "write",
	"capture_url":     "write",
}

// ScopeForTool returns the scope a tool requires ("" when not exposed).
func ScopeForTool(name string) string { return scopeForTool[name] }

// scoped reports whether the session is an external, scope-limited one.
func (s *Session) scoped() bool { return s != nil && len(s.Scopes) > 0 }

// ToolVisible reports whether a tool exists for this session at all (it is
// allow-listed), regardless of whether its scope was granted.
func (s *Session) ToolVisible(name string) bool {
	_, listed := scopeForTool[name]
	return listed
}

// HasScope reports whether the session holds scope. Unscoped (internal,
// session-JWT) sessions act with the user's own full permissions.
func (s *Session) HasScope(scope string) bool {
	if s == nil {
		return false
	}
	if !s.scoped() {
		return true
	}
	for _, sc := range s.Scopes {
		if sc == scope {
			return true
		}
	}
	return false
}

// AllowsTool decides whether this session may call the named tool: the tool
// must be allow-listed AND (for scoped sessions) its scope granted.
func (s *Session) AllowsTool(name string) bool {
	need, listed := scopeForTool[name]
	if !listed || s == nil {
		return false
	}
	return s.HasScope(need)
}
