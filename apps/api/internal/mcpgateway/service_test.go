package mcpgateway

import (
	"encoding/json"
	"testing"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Linear":                  "linear",
		"  GitHub Copilot MCP!! ": "github-copilot-mcp",
		"Ünïcode":                 "n-code",
		"!!!":                     "server",
		"a very long server name that keeps going": "a-very-long-server-name-that-kee",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitAction(t *testing.T) {
	if s, n, ok := SplitAction("linear/create_issue"); !ok || s != "linear" || n != "create_issue" {
		t.Fatal(s, n, ok)
	}
	for _, bad := range []string{"linear", "/x", "linear/", ""} {
		if _, _, ok := SplitAction(bad); ok {
			t.Fatalf("%q should not parse", bad)
		}
	}
	if ToolKey("linear", "create_issue") != "mcp:linear/create_issue" {
		t.Fatal(ToolKey("linear", "create_issue"))
	}
}

// Formatting doesn't change a definition; content does.
func TestDefinitionHash(t *testing.T) {
	a := Tool{Name: "x", Description: "d", InputSchema: json.RawMessage(`{"type":"object","properties":{"a":{"type":"string"}}}`)}
	b := a
	b.InputSchema = json.RawMessage(`{ "properties": {"a": {"type": "string"}}, "type": "object" }`)
	if definitionHash(a) != definitionHash(b) {
		t.Fatal("key order and spacing must not matter")
	}
	c := a
	c.InputSchema = json.RawMessage(`{"type":"object","properties":{"a":{"type":"number"}}}`)
	if definitionHash(a) == definitionHash(c) {
		t.Fatal("a schema change must change the hash")
	}
	d := a
	d.Description = "d plus new instructions"
	if definitionHash(a) == definitionHash(d) {
		t.Fatal("a description change must change the hash")
	}
}
