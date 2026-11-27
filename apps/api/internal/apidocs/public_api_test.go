package apidocs

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"company-brain/api/internal/application/dto"
	"company-brain/api/internal/application/portability"
	"company-brain/api/internal/connector/domain"
	connIface "company-brain/api/internal/connector/interfaces"
	"company-brain/api/internal/integrations"
	dochttp "company-brain/api/internal/interfaces/http"
	"company-brain/api/internal/middleware"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
)

// publicRouter mounts the route tables the server mounts for the public
// API, at the prefixes bootstrap.go mounts them (checked below), so the
// drift test sees the real registrations rather than a copy.
func publicRouter(t *testing.T) map[string]bool {
	t.Helper()
	pass := func(h http.Handler) http.Handler { return h }
	var (
		search *dochttp.SearchHandler
		port   *dochttp.PortabilityHandler
		integ  *integrations.Handler
		conn   *connIface.ConnectorHandler
	)
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		dochttp.KnowledgeRoutes{
			Documents:    &dochttp.DocumentHandler{},
			UploadLimits: &dochttp.UploadLimitsHandler{},
			Manage:       pass,
		}.Mount(r)
		r.Route("/search", func(r chi.Router) { search.RegisterRoutes(r) })
		r.Route("/knowledge", func(r chi.Router) { port.RegisterRoutes(r) })
		r.Route("/integrations", func(r chi.Router) { integ.RegisterRoutes(r) })
		r.Route("/connectors", func(r chi.Router) { conn.RegisterRoutes(r, pass) })
	})
	routes := map[string]bool{}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.ReplaceAll(route, "/*/", "/")
		route = strings.TrimSuffix(route, "/")
		routes[method+" "+route] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The same tables must be what the bootstrap package mounts at these
	// prefixes. The route table is split across bootstrap/*.go.
	bootstrapDir := filepath.Join(repoRoot(t), "apps", "api", "internal", "bootstrap")
	entries, err := os.ReadDir(bootstrapDir)
	if err != nil {
		t.Fatal(err)
	}
	var src []byte
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(bootstrapDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		src = append(append(src, b...), '\n')
	}
	for _, want := range []string{
		"dochttp.KnowledgeRoutes{",
		"searchHandler.RegisterRoutes(r)",
		"portabilityHandler.RegisterRoutes(r)",
		`r.Route("/search"`, `r.Route("/knowledge"`, `r.Route("/integrations"`, `r.Route("/connectors"`,
		"integrationsHandler.RegisterRoutes(r)",
		"connectorHandler.RegisterRoutes(r, middleware.RequireManager)",
		"authMiddleware.SetAPITokens(",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("bootstrap.go no longer contains %q; update the public-API drift test", want)
		}
	}
	return routes
}

func opKey(method, path string) string { return strings.ToUpper(method) + " " + path }

// specPublicOps returns the operations that accept personal access tokens
// (bearerToken in their security) with their x-token-scope.
func specPublicOps(t *testing.T, doc *openapi3.T) map[string]*openapi3.Operation {
	t.Helper()
	out := map[string]*openapi3.Operation{}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if op.Security == nil {
				continue
			}
			for _, req := range *op.Security {
				if _, ok := req["bearerToken"]; ok {
					out[opKey(method, "/api/v1"+path)] = op
				}
			}
		}
	}
	return out
}

// TestPublicAPI_SpecMatchesRouter is the drift gate for the public REST API:
// the token allowlist (middleware.PublicAPIRoutes), the router and the spec's
// bearerToken operations must describe the same set, with the same scopes,
// and every public operation must carry full schemas. Fails on drift in
// either direction.
func TestPublicAPI_SpecMatchesRouter(t *testing.T) {
	routes := publicRouter(t)
	doc := loadSpec(t)
	spec := specPublicOps(t, doc)

	allow := map[string]middleware.PublicRoute{}
	for _, rt := range middleware.PublicAPIRoutes {
		k := opKey(rt.Method, rt.Pattern)
		allow[k] = rt
		if !routes[k] {
			t.Errorf("public route %s is not registered in the router", k)
		}
		op, ok := spec[k]
		if !ok {
			t.Errorf("public route %s is missing from docs/openapi.yaml (or lacks bearerToken security)", k)
			continue
		}
		if got, _ := op.Extensions["x-token-scope"].(string); got != rt.Scope {
			t.Errorf("%s: spec x-token-scope %q, router requires %q", k, got, rt.Scope)
		}
	}
	var extra []string
	for k := range spec {
		if _, ok := allow[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		t.Errorf("spec marks %s as token-accessible, but the router refuses tokens there", k)
	}

	for k, op := range spec {
		if !hasTag(op, "public-api") {
			t.Errorf("%s: public operation not tagged public-api", k)
		}
		if op.OperationID == "" {
			t.Errorf("%s: public operation has no operationId", k)
		}
		ok2xx := false
		for code, resp := range op.Responses.Map() {
			if !strings.HasPrefix(code, "2") || resp.Value == nil {
				continue
			}
			for _, mt := range resp.Value.Content {
				if mt.Schema != nil {
					ok2xx = true
				}
			}
		}
		if !ok2xx {
			t.Errorf("%s: no 2xx response schema", k)
		}
		for _, code := range []string{"401", "403", "429"} {
			if op.Responses.Value(code) == nil {
				t.Errorf("%s: no %s response", k, code)
			}
		}
		method := strings.SplitN(k, " ", 2)[0]
		if (method == "PATCH" || k == "POST /api/v1/search/query" || k == "POST /api/v1/search/ask" ||
			k == "POST /api/v1/documents/upload" || k == "POST /api/v1/documents/capture") &&
			(op.RequestBody == nil || op.RequestBody.Value == nil || len(op.RequestBody.Value.Content) == 0) {
			t.Errorf("%s: no request body schema", k)
		}
	}
}

func hasTag(op *openapi3.Operation, tag string) bool {
	for _, t := range op.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// jsonFields lists a struct's JSON field names, flattening embedded structs.
func jsonFields(t reflect.Type) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		name := strings.Split(tag, ",")[0]
		if f.Anonymous && name == "" {
			out = append(out, jsonFields(f.Type)...)
			continue
		}
		if !f.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out = append(out, name)
	}
	return out
}

// TestPublicAPI_SchemasMatchServerTypes keeps each public schema's property
// names identical to the JSON the server actually writes.
func TestPublicAPI_SchemasMatchServerTypes(t *testing.T) {
	doc := loadSpec(t)
	pairs := map[string]any{
		"Document":           dto.DocumentResponse{},
		"DocumentCard":       dochttp.CardResponse{},
		"SourceRef":          dto.SourceRef{},
		"OwnerRef":           dto.OwnerRef{},
		"SearchResult":       dto.CandidateDTO{},
		"SearchFilters":      dto.SearchFilters{},
		"SearchQueryRequest": dto.SearchQueryRequest{},
		"AskRequest":         dto.SearchAskRequest{},
		"Answer":             dto.SearchAnswerData{},
		"ExportBundle":       portability.Bundle{},
		"BundleDocument":     portability.BundleDocument{},
		"UploadResult":       dto.UploadResponse{},
		"CaptureRequest":     dochttp.CaptureRequest{},
		"Connector":          domain.Connector{},
		"Connection":         integrations.Connection{},
	}
	for name, v := range pairs {
		ref := doc.Components.Schemas[name]
		if ref == nil || ref.Value == nil {
			t.Errorf("schema %s missing from components", name)
			continue
		}
		var spec []string
		for p := range ref.Value.Properties {
			spec = append(spec, p)
		}
		got := jsonFields(reflect.TypeOf(v))
		if d := diff(got, spec); d != "" {
			t.Errorf("schema %s drifted from %T: %s", name, v, d)
		}
	}
}

func diff(server, spec []string) string {
	s1, s2 := map[string]bool{}, map[string]bool{}
	for _, f := range server {
		s1[f] = true
	}
	for _, f := range spec {
		s2[f] = true
	}
	var missing, extra []string
	for f := range s1 {
		if !s2[f] {
			missing = append(missing, f)
		}
	}
	for f := range s2 {
		if !s1[f] {
			extra = append(extra, f)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) == 0 && len(extra) == 0 {
		return ""
	}
	return "server-only " + strings.Join(missing, ",") + "; spec-only " + strings.Join(extra, ",")
}
