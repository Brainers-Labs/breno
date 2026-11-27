// Package apidocs holds the OpenAPI validity + drift gate (H4.1). The spec at
// docs/openapi.yaml must (1) be a valid OpenAPI 3 document and (2) document
// every resource group registered in the router, so a new feature area cannot
// ship without an API contract.
package apidocs

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	// test runs in apps/api/internal/apidocs; the repo root is four up.
	wd, _ := os.Getwd()
	return filepath.Clean(filepath.Join(wd, "..", "..", "..", ".."))
}

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	specPath := filepath.Join(repoRoot(t), "docs", "openapi.yaml")
	doc, err := openapi3.NewLoader().LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	return doc
}

func TestOpenAPI_IsValid(t *testing.T) {
	doc := loadSpec(t)
	if err := doc.Validate(openapi3.NewLoader().Context); err != nil {
		t.Fatalf("openapi.yaml is not a valid OpenAPI 3 document: %v", err)
	}
	if len(doc.Paths.Map()) < 30 {
		t.Errorf("spec suspiciously small (%d paths); it should cover the real API", len(doc.Paths.Map()))
	}
}

var routeGroupRe = regexp.MustCompile(`r\.Route\("(/[a-z0-9/_-]+)"`)

// TestOpenAPI_NoUndocumentedRouteGroups is the drift gate: every r.Route group
// in bootstrap.go must have at least one path in the spec under that prefix.
// Adding a new feature area without documenting it fails CI.
func TestOpenAPI_NoUndocumentedRouteGroups(t *testing.T) {
	root := repoRoot(t)
	bootstrapDir := filepath.Join(root, "apps", "api", "internal", "bootstrap")
	entries, err := os.ReadDir(bootstrapDir)
	if err != nil {
		t.Fatalf("read bootstrap dir: %v", err)
	}
	var src []byte
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(bootstrapDir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		src = append(append(src, b...), '\n')
	}

	groups := map[string]bool{}
	for _, m := range routeGroupRe.FindAllStringSubmatch(string(src), -1) {
		g := m[1]
		if g == "/api/v1" || g == "/webhooks" { // versioning mount; webhooks are unauthenticated ingress
			continue
		}
		groups[g] = true
	}
	if len(groups) == 0 {
		t.Fatal("no route groups extracted; regexp or source drifted")
	}

	doc := loadSpec(t)
	documented := func(prefix string) bool {
		for p := range doc.Paths.Map() {
			if p == prefix || strings.HasPrefix(p, prefix+"/") || strings.HasPrefix(p, prefix+"{") {
				return true
			}
		}
		return false
	}

	var missing []string
	for g := range groups {
		if !documented(g) {
			missing = append(missing, g)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("route groups registered but undocumented in docs/openapi.yaml: %v", missing)
	}
}
