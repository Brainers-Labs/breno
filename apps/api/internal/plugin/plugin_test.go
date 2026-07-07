package plugin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/plugin/manifest"
	"company-brain/api/internal/plugin/permissions"
	"company-brain/api/internal/plugin/sandbox"
)

func TestManifestValidation(t *testing.T) {
	m := &manifest.PluginManifest{
		Name:       "Test Plugin",
		Version:    "1.0.0",
		Executable: "bin/test",
		Requires: manifest.PluginRequires{
			Brainers: ">=1.2",
		},
	}

	if err := manifest.ValidateManifest(m); err != nil {
		t.Fatalf("expected valid manifest, got error: %v", err)
	}

	invalid := &manifest.PluginManifest{}
	if err := manifest.ValidateManifest(invalid); err == nil {
		t.Fatalf("expected validation error for empty manifest, got nil")
	}
}

func TestPermissionsChecking(t *testing.T) {
	perms := []string{"memory.read", "graph.write"}

	err := permissions.CheckPermission(perms, permissions.ScopeMemoryRead)
	if err != nil {
		t.Errorf("expected permission check success, got error: %v", err)
	}

	err = permissions.CheckPermission(perms, permissions.ScopeEventsPublish)
	if err == nil {
		t.Errorf("expected permission check block on missing scope, got success")
	}
}

func TestUnsignedSignatureVerification(t *testing.T) {
	m := &manifest.PluginManifest{
		Name:    "Unsigned Plugin",
		Version: "1.0.0",
	}

	_, err := manifest.VerifySignature(m, "0000000000000000000000000000000000000000000000000000000000000000")
	if err == nil {
		t.Fatalf("expected unsigned error, got success")
	}
}

func TestProcessSandboxLimits_SetBeforeStart(t *testing.T) {
	sb := sandbox.NewProcessSandbox("non-existent-binary", 1*time.Second)
	if err := sb.EnforceLimits(sandbox.ResourceLimits{MaxMemoryBytes: 64 * 1024 * 1024}); err != nil {
		t.Fatalf("EnforceLimits before start should succeed, got: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sb.Start(ctx); err == nil {
		t.Fatalf("expected start on cancelled context to fail")
	}
}

// TestProcessSandbox_DoesNotLeakParentSecrets is the security acceptance
// test for H0.6: a plugin must not see the parent process's environment.
// We plant a fake secret in the parent, run a plugin that echoes its own
// env, and assert the secret is absent.
func TestProcessSandbox_DoesNotLeakParentSecrets(t *testing.T) {
	t.Setenv("JWT_SECRET", "super-secret-parent-value-should-not-leak")
	t.Setenv("DB_PASSWORD", "parent-db-password-should-not-leak")

	// Plugin: a shell script that prints its environment as a JSON-RPC
	// response, then exits.
	dir := t.TempDir()
	pluginPath := filepath.Join(dir, "envdump.sh")
	script := "#!/bin/sh\nread line\nprintf '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":\"%s\"}\\n' \"$(env | tr '\\n' ' ')\"\n"
	if err := os.WriteFile(pluginPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	sb := sandbox.NewProcessSandbox(pluginPath, 5*time.Second)
	ctx := context.Background()
	if err := sb.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer sb.Stop()

	res, err := sb.Call("ping", nil)
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	env := string(res)
	if strings.Contains(env, "should-not-leak") {
		t.Fatalf("SECURITY FAILURE: parent secret leaked into plugin env: %s", env)
	}
}
