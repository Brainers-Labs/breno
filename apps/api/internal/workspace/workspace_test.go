package workspace

import (
	"encoding/json"
	"strings"
	"testing"
)

// One product: a workspace carries no edition. Guard against the edition
// split creeping back into the API shape.
func TestWorkspaceHasNoEdition(t *testing.T) {
	for _, v := range []any{Workspace{Plan: "solo"}, Summary{Plan: "team", MemberCount: 3}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"account_type", "\"type\"", "personal"} {
			if strings.Contains(string(b), banned) {
				t.Errorf("%T JSON %s must not contain %s", v, b, banned)
			}
		}
	}
}
