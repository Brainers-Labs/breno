package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	mcpprotocol "company-brain/api/internal/interfaces/mcp/protocol"
	mcpreg "company-brain/api/internal/interfaces/mcp/registry"
	mcpTools "company-brain/api/internal/interfaces/mcp/tools"
)

func mcpDiscoveryRegistry(t *testing.T) *mcpreg.ToolRegistry {
	t.Helper()
	reg := mcpreg.NewToolRegistry()
	reg.Register(mcpreg.Tool{
		Name:        "list_documents",
		Title:       "List documents",
		Description: "list",
		Annotations: &mcpreg.ToolAnnotations{ReadOnlyHint: true},
	})
	reg.Register(mcpreg.Tool{
		Name:        "capture_url",
		Title:       "Capture a link",
		Description: "capture",
		Annotations: &mcpreg.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false},
	})
	reg.RegisterPrompt("propose-capture", "cadence text", nil, nil)
	reg.RegisterResource("breno://documents", "Documents", "", "application/json", nil)
	return reg
}

func getDiscovery(t *testing.T, h http.Handler) (int, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/.well-known/mcp", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var doc map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("discovery body not decodable: %v\n%s", err, rec.Body.String())
	}
	return rec.Code, doc
}

func TestMCPDiscovery_DocumentsTheLiveSurface(t *testing.T) {
	h := NewMCPDiscoveryHandler("https://api.breno.example", "https://api.breno.example/mcp", mcpDiscoveryRegistry(t), mcpTools.ResourceTemplates)
	status, doc := getDiscovery(t, h)
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if doc["product"] != "breno" {
		t.Errorf("product = %v", doc["product"])
	}
	proto, _ := doc["protocol"].(map[string]interface{})
	if len(proto["versions"].([]interface{})) != len(mcpprotocol.SupportedProtocolVersions) {
		t.Errorf("protocol versions = %v", proto["versions"])
	}

	endpoints, _ := doc["endpoints"].(map[string]interface{})
	for k, want := range map[string]string{
		"mcp_oauth":            "https://api.breno.example/mcp",
		"mcp_bearer":           "https://api.breno.example/api/v1/mcp/external",
		"authorization_server": "https://api.breno.example/.well-known/oauth-authorization-server",
		"protected_resource":   "https://api.breno.example/mcp",
	} {
		if endpoints[k] != want {
			t.Errorf("endpoint %s = %v, want %q", k, endpoints[k], want)
		}
	}

	auths, _ := doc["auth"].([]interface{})
	byType := map[string]map[string]interface{}{}
	for _, a := range auths {
		m, _ := a.(map[string]interface{})
		byType[m["type"].(string)] = m
	}
	oauth, ok := byType["oauth2"]
	if !ok || oauth["resource"] != "https://api.breno.example/mcp" {
		t.Errorf("oauth2 entry = %v", oauth)
	}
	token, ok := byType["personal_access_token"]
	if !ok || token["token_prefix"] != "sirmx_mcp_" {
		t.Errorf("personal_access_token entry = %v", token)
	}
	scopes, _ := token["scopes"].([]interface{})
	foundWrite := false
	for _, sc := range scopes {
		if sc == "write" {
			foundWrite = true
		}
	}
	if !foundWrite {
		t.Errorf("scopes missing write: %v", scopes)
	}

	tools, _ := doc["tools"].([]interface{})
	if len(tools) != 2 {
		t.Fatalf("tools = %v", tools)
	}
	for _, ti := range tools {
		info := ti.(map[string]interface{})
		switch info["name"] {
		case "list_documents":
			if info["read_only"] != true {
				t.Errorf("list_documents read_only = %v", info["read_only"])
			}
		case "capture_url":
			if info["read_only"] != false {
				t.Errorf("capture_url read_only = %v", info["read_only"])
			}
		}
	}
	pr, _ := doc["prompts"].([]interface{})
	if len(pr) != 1 || pr[0].(map[string]interface{})["name"] != "propose-capture" {
		t.Errorf("prompts = %v", pr)
	}
	res, _ := doc["resources"].([]interface{})
	if len(res) != 1 || res[0].(map[string]interface{})["uri"] != "breno://documents" {
		t.Errorf("resources = %v", res)
	}
	templates, _ := doc["resource_templates"].([]interface{})
	if len(templates) != len(mcpTools.ResourceTemplates) {
		t.Fatalf("resource_templates = %v", templates)
	}
	tm := templates[0].(map[string]interface{})
	if tm["uriTemplate"] != "breno://document/{id}" || tm["mimeType"] != "text/markdown" {
		t.Errorf("resource template = %v", tm)
	}
}

func TestMCPDiscovery_EmptyRegistryListButNoCrash(t *testing.T) {
	h := NewMCPDiscoveryHandler("https://api.breno.example", "https://api.breno.example/mcp", mcpreg.NewToolRegistry(), mcpTools.ResourceTemplates)
	status, doc := getDiscovery(t, h)
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if tools, ok := doc["tools"].([]interface{}); ok && len(tools) != 0 {
		t.Errorf("tools = %v, want absent/empty", tools)
	}
	// Documented surface stays complete even when nothing is registered.
	if _, ok := doc["endpoints"].(map[string]interface{}); !ok {
		t.Errorf("endpoints missing: %v", doc)
	}
}

func TestMCPDiscovery_CacheHeaders(t *testing.T) {
	h := NewMCPDiscoveryHandler("https://api.breno.example", "https://api.breno.example/mcp", mcpreg.NewToolRegistry(), mcpTools.ResourceTemplates)
	req := httptest.NewRequest(http.MethodGet, "/.well-known/mcp", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("Cache-Control = %q", cc)
	}
}
