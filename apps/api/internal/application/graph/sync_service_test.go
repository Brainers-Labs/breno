package graph_test

import (
	"company-brain/api/internal/application/graph"
	"testing"
)

func TestSimpleCanonicalizer(t *testing.T) {
	c := graph.NewSimpleCanonicalizer()
	tests := []struct {
		input    string
		expected string
	}{
		{"  Jane Smith  ", "JANE SMITH"},
		{"google", "GOOGLE"},
		{"TechCorp", "TECHCORP"},
		{"\n  clean \t", "CLEAN"},
	}

	for _, tt := range tests {
		got := c.Canonicalize(tt.input)
		if got != tt.expected {
			t.Errorf("Canonicalize(%q) = %q; expected %q", tt.input, got, tt.expected)
		}
	}
}
