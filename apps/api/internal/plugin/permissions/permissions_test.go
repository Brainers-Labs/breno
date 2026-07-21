package permissions

import "testing"

func TestCheckPermission_AllowsAGrantedScope(t *testing.T) {
	if err := CheckPermission([]string{"memory.read", "graph.write"}, ScopeMemoryRead); err != nil {
		t.Errorf("expected the granted scope to pass, got: %v", err)
	}
}

func TestCheckPermission_RejectsAnUngrantedScope(t *testing.T) {
	if err := CheckPermission([]string{"memory.read"}, ScopeGraphWrite); err == nil {
		t.Error("expected an error for a scope the plugin was never granted")
	}
}

func TestCheckPermission_RejectsAgainstEmptyPermissions(t *testing.T) {
	if err := CheckPermission(nil, ScopeEventsPublish); err == nil {
		t.Error("expected an error when the plugin has no permissions at all")
	}
}

func TestCheckPermission_DoesNotMatchOnSubstring(t *testing.T) {
	// "memory.read" must not satisfy a check for "memory.readwrite" or similar
	// near-miss strings — this is a permission gate, not a prefix match.
	if err := CheckPermission([]string{"memory.readonly"}, ScopeMemoryRead); err == nil {
		t.Error("expected an exact scope match to be required, not a substring/prefix match")
	}
}
