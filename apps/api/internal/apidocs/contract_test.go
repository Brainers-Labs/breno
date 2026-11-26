package apidocs

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestBFFRoutesHaveBackend is the frontend↔backend contract gate. It parses
// every backend target the Next.js BFF routes call and asserts the Go router
// actually registers a matching path. This is what prevents the class of bug
// the full-stack audit found: pages that compile and render but proxy to
// endpoints (e.g. /auth/register, /users/me) that do not exist.
//
// It is skipped when the frontend tree is not checked out alongside the API
// (e.g. the SDK CI job), so it only runs where both halves are present.
func TestBFFRoutesHaveBackend(t *testing.T) {
	root := repoRoot(t)
	bffDir := filepath.Join(root, "apps", "web", "app", "api")
	if _, err := os.Stat(bffDir); err != nil {
		t.Skip("frontend BFF routes not present; skipping contract test")
	}

	exact, prefixes := backendRoutes(t, root)
	targets := bffTargets(t, bffDir)
	if len(targets) == 0 {
		t.Fatal("found no BFF backend targets to check — extractor likely broken")
	}

	for _, tgt := range targets {
		if !routeCovered(tgt, exact, prefixes) {
			t.Errorf("BFF calls backend path %q, but the Go router registers no matching route", tgt)
		}
	}
}

// backendRoutes parses the bootstrap package into the set of fully-qualified
// method routes (param-normalized) and the set of Route prefixes (covers
// handler sub-registrations like RegisterRoutes). All bootstrap files are
// scanned, because the route table is split across routes_*.go.
func backendRoutes(t *testing.T, root string) (map[string]bool, []string) {
	t.Helper()
	var src []byte
	bootstrapDir := filepath.Join(root, "apps", "api", "internal", "bootstrap")
	entries, err := os.ReadDir(bootstrapDir)
	if err != nil {
		t.Fatalf("read bootstrap dir: %v", err)
	}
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
	// The route table KnowledgeRoutes mounts whole (top-level /documents,
	// /spaces, … prefixes).
	b, err := os.ReadFile(filepath.Join(root, "apps", "api", "internal", "interfaces", "http", "knowledge_routes.go"))
	if err != nil {
		t.Fatalf("read knowledge_routes.go: %v", err)
	}
	src = append(append(src, b...), '\n')

	routeRe := regexp.MustCompile(`r\.Route\("([^"]+)"`)
	// r.Get(…) and guarded r.With(mw).Get(…).
	methodRe := regexp.MustCompile(`(?:r|\))\.(Get|Post|Put|Patch|Delete)\("([^"]+)"`)
	methodFnRe := regexp.MustCompile(`r\.Method\("[A-Z]+",\s*"([^"]+)"`)

	type frame struct {
		prefix string
		depth  int
	}
	var stack []frame
	exact := map[string]bool{}
	prefixSet := map[string]bool{}
	depth := 0

	curPrefix := func() string {
		var b strings.Builder
		for _, f := range stack {
			b.WriteString(f.prefix)
		}
		return b.String()
	}

	for _, line := range strings.Split(string(src), "\n") {
		// Record method routes against the current prefix (before this line's
		// brace/prefix changes take effect). BFF targets are relative to the
		// /api/v1 mount, so strip that prefix to compare.
		for _, m := range methodRe.FindAllStringSubmatch(line, -1) {
			exact[stripAPIV1(normalizePath(curPrefix()+m[2]))] = true
		}
		for _, m := range methodFnRe.FindAllStringSubmatch(line, -1) {
			exact[stripAPIV1(normalizePath(curPrefix()+m[1]))] = true
		}

		var pending string
		if m := routeRe.FindStringSubmatch(line); m != nil {
			pending = m[1]
		}

		depth += strings.Count(line, "{") - strings.Count(line, "}")
		for len(stack) > 0 && stack[len(stack)-1].depth > depth {
			stack = stack[:len(stack)-1]
		}
		if pending != "" {
			stack = append(stack, frame{prefix: pending, depth: depth})
			prefixSet[stripAPIV1(normalizePath(curPrefix()))] = true
		}
	}

	prefixes := make([]string, 0, len(prefixSet))
	for p := range prefixSet {
		prefixes = append(prefixes, p)
	}
	return exact, prefixes
}

// bffTargets extracts every backend path the BFF calls, from backendUrl('…'),
// forward(request, '…', …) and legacy `${API_BASE}/api/v1…` templates.
func bffTargets(t *testing.T, bffDir string) []string {
	t.Helper()
	backendURLRe := regexp.MustCompile("backendUrl\\((?:'|`)([^'`]+)(?:'|`)\\)")
	forwardRe := regexp.MustCompile("forward\\(\\s*request,\\s*(?:'|`)([^'`]+)(?:'|`)")
	legacyRe := regexp.MustCompile("\\$\\{API_BASE\\}/api/v1([^`\"'\\s]*)")

	seen := map[string]bool{}
	_ = filepath.Walk(bffDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, "route.ts") {
			return nil
		}
		data, _ := os.ReadFile(path)
		s := string(data)
		for _, m := range append(backendURLRe.FindAllStringSubmatch(s, -1), forwardRe.FindAllStringSubmatch(s, -1)...) {
			if p := cleanTarget(m[1]); p != "" {
				seen[p] = true
			}
		}
		for _, m := range legacyRe.FindAllStringSubmatch(s, -1) {
			rest := m[1]
			// Skip pure-variable helper targets like ${API_BASE}/api/v1${path}.
			if strings.HasPrefix(rest, "${") || rest == "" {
				continue
			}
			if p := cleanTarget(rest); p != "" {
				seen[p] = true
			}
		}
		return nil
	})

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	return out
}

// cleanTarget strips a query string and normalizes template/param segments.
func cleanTarget(p string) string {
	if i := strings.IndexAny(p, "?"); i >= 0 {
		p = p[:i]
	}
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	return normalizePath(p)
}

// stripAPIV1 removes the leading /api/v1 mount prefix so backend routes compare
// against BFF targets, which are already relative to it. An empty result (the
// mount itself) becomes "/".
func stripAPIV1(p string) string {
	p = strings.TrimPrefix(p, "/api/v1")
	if p == "" {
		return "/"
	}
	return p
}

var tmplVarRe = regexp.MustCompile(`\$\{[^}]*\}`)

// normalizePath lowercases nothing but collapses any param/template segment to
// "{}" so /documents/${id} and /documents/{id} compare equal, and trims a
// trailing slash.
func normalizePath(p string) string {
	p = tmplVarRe.ReplaceAllString(p, "{}")
	segs := strings.Split(p, "/")
	for i, s := range segs {
		if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
			segs[i] = "{}"
		}
	}
	out := strings.Join(segs, "/")
	if len(out) > 1 {
		out = strings.TrimRight(out, "/")
	}
	return out
}

// routeCovered reports whether a BFF target matches a backend method route
// (param-aware) or falls under a registered Route prefix (dynamic sub-routes).
func routeCovered(target string, exact map[string]bool, prefixes []string) bool {
	for path := range exact {
		if segmentsMatch(target, path) {
			return true
		}
	}
	for _, pre := range prefixes {
		if pre != "" && pre != "/" && (target == pre || strings.HasPrefix(target, pre+"/")) {
			return true
		}
	}
	return false
}

func segmentsMatch(a, b string) bool {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	if len(as) != len(bs) {
		return false
	}
	for i := range as {
		if as[i] == "{}" || bs[i] == "{}" {
			continue
		}
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}
