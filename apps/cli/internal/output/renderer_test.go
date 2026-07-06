package output

import (
	"bytes"
	"strings"
	"testing"
)

type dummyTabular struct{}

func (d dummyTabular) Headers() []string {
	return []string{"Name", "Role"}
}

func (d dummyTabular) Rows() [][]string {
	return [][]string{
		{"Alice", "Admin"},
		{"Bob", "User"},
	}
}

func TestJSONRenderer(t *testing.T) {
	var stdout, stderr bytes.Buffer
	r := NewRenderer(&stdout, &stderr, "json")

	data := map[string]string{"foo": "bar"}
	r.Render(data, nil)

	expected := "{\n  \"foo\": \"bar\"\n}"
	actual := strings.TrimSpace(stdout.String())

	if actual != expected {
		t.Errorf("expected JSON output %q, got %q", expected, actual)
	}
}

func TestTableRenderer(t *testing.T) {
	var stdout, stderr bytes.Buffer
	r := NewRenderer(&stdout, &stderr, "table")

	data := dummyTabular{}
	r.Render(data, nil)

	output := stdout.String()

	if !strings.Contains(output, "NAME") || !strings.Contains(output, "ROLE") {
		t.Errorf("expected table output to contain headers, got %q", output)
	}

	if !strings.Contains(output, "Alice") || !strings.Contains(output, "Bob") {
		t.Errorf("expected table output to contain row data, got %q", output)
	}
}
