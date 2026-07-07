package apidocs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestEmbeddedSpecMatchesRepo guards against the embedded copy served at
// /openapi.json drifting from the canonical docs/openapi.yaml. If they differ,
// re-copy: cp docs/openapi.yaml apps/api/internal/apidocs/openapi.yaml
func TestEmbeddedSpecMatchesRepo(t *testing.T) {
	wd, _ := os.Getwd()
	repoRoot := filepath.Clean(filepath.Join(wd, "..", "..", "..", ".."))
	canonical, err := os.ReadFile(filepath.Join(repoRoot, "docs", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read canonical spec: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(canonical), bytes.TrimSpace(specYAML)) {
		t.Fatal("embedded apidocs/openapi.yaml has drifted from docs/openapi.yaml; re-copy the file")
	}
}

// TestServedSpecIsRealJSON verifies the handler serves the full contract, not
// the old stub.
func TestServedSpecIsRealJSON(t *testing.T) {
	j := specAsJSON()
	if len(j) < 2000 {
		t.Fatalf("served OpenAPI JSON is suspiciously small (%d bytes); stub regression?", len(j))
	}
}
