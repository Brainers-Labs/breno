package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	root := GetRootCmd()
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	root.SetArgs([]string{"version"})
	err := root.Execute()
	if err != nil {
		t.Fatalf("failed to execute version command: %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "BrainersOS CLI") {
		t.Errorf("expected version output to contain 'BrainersOS CLI', got %q", output)
	}
}

func TestStubCommandsRegistration(t *testing.T) {
	root := GetRootCmd()

	// Verify a few future stubs exist in command tree
	expectedStubs := []string{"ask", "analyze", "ingest", "sync", "learn", "watch", "serve"}
	for _, stub := range expectedStubs {
		found := false
		for _, cmd := range root.Commands() {
			if cmd.Name() == stub {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected command tree to contain stub %q, but it was not found", stub)
		}
	}
}
