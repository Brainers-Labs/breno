package models

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// specProperties reads components/schemas/<name>/properties keys from the
// API's OpenAPI document (docs/openapi.yaml), using its fixed layout.
func specProperties(t *testing.T, spec, name string) []string {
	t.Helper()
	lines := strings.Split(spec, "\n")
	start := -1
	inSchemas := false
	for i, l := range lines {
		if l == "  schemas:" {
			inSchemas = true
			continue
		}
		if inSchemas && l == "    "+name+":" {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("schema %s not in spec", name)
	}
	key := regexp.MustCompile(`^        ([a-z_]+):`)
	var out []string
	inProps := false
	for _, l := range lines[start+1:] {
		if strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "      ") {
			break
		}
		if l == "      properties:" {
			inProps = true
			continue
		}
		if inProps && strings.HasPrefix(l, "      ") && !strings.HasPrefix(l, "       ") {
			inProps = false
		}
		if m := key.FindStringSubmatch(l); inProps && m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func jsonFields(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if f.Anonymous && name == "" {
			out = append(out, jsonFields(f.Type)...)
			continue
		}
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	return out
}

// TestModelsMatchSpec keeps every SDK model's JSON fields identical to the
// OpenAPI schema it mirrors. Skipped when the spec isn't checked out
// alongside the SDK.
func TestModelsMatchSpec(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Skip("docs/openapi.yaml not present")
	}
	// Normalize CRLF else every equality against innate "\n"-only lines
	// fails on checkouts with Windows line endings.
	spec := strings.ReplaceAll(string(b), "\r\n", "\n")
	for name, v := range map[string]any{
		"Document": Document{}, "DocumentCard": DocumentCard{}, "SourceRef": SourceRef{}, "OwnerRef": OwnerRef{},
		"PageMeta": PageMeta{}, "DocumentText": DocumentText{}, "DocumentContent": DocumentContent{},
		"ContentUpdate": ContentUpdate{}, "ContentUpdateResult": ContentUpdateResult{},
		"SearchQueryRequest": SearchQueryRequest{}, "SearchResult": SearchResult{}, "SearchFilters": SearchFilters{},
		"AskRequest": AskRequest{}, "Answer": Answer{}, "ExportRequest": ExportRequest{},
		"ExportBundle": ExportBundle{}, "BundleDocument": BundleDocument{},
		"UploadResult": UploadResult{}, "CaptureRequest": CaptureRequest{}, "CaptureResult": CaptureResult{},
		"Connector": Connector{}, "Connection": Connection{},
	} {
		got := jsonFields(reflect.TypeOf(v))
		want := specProperties(t, spec, name)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s drifted from the spec:\n sdk:  %v\n spec: %v", name, got, want)
		}
	}
}
