package application

import (
	"encoding/json"
	"strings"
	"testing"
)

// The native catalog says per provider whether it ingests, flattened next to
// the manifest fields.
func TestListCatalogCarriesCapability(t *testing.T) {
	r := NewConnectorRegistry()
	r.Register(&issuesOnlyProvider{})
	entries := r.ListCatalog()
	if len(entries) != 1 || !entries[0].Connects || !entries[0].Ingests || strings.Join(entries[0].IngestKinds, ",") != "issues" {
		t.Fatalf("entries %+v", entries)
	}
	b, _ := json.Marshal(entries[0])
	for _, k := range []string{`"provider_name":"issues-only"`, `"ingests":true`, `"ingest_kinds":["issues"]`, `"deletion_sync":false`, `"connects":true`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("missing %s in %s", k, b)
		}
	}
}
