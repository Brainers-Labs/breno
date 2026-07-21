package manager

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeManifest(t *testing.T, dir string, m map[string]interface{}) string {
	t.Helper()
	pluginDir := filepath.Join(dir, m["name"].(string))
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatalf("failed to create plugin dir: %v", err)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("failed to marshal manifest: %v", err)
	}
	path := filepath.Join(pluginDir, "plugin.json")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("failed to write manifest: %v", err)
	}
	return path
}

func TestPluginLoader_LoadAll_MissingDirIsNotAnError(t *testing.T) {
	reg := NewPluginRegistry()
	loader := NewPluginLoader(filepath.Join(t.TempDir(), "does-not-exist"), reg)
	if err := loader.LoadAll(); err != nil {
		t.Errorf("expected a missing plugins directory to be a graceful no-op, got: %v", err)
	}
}

func TestPluginLoader_LoadAll_RegistersEveryValidPlugin(t *testing.T) {
	dir := t.TempDir()
	writeManifest(t, dir, map[string]interface{}{
		"name": "plugin-a", "version": "1.0.0", "executable": "bin-a",
		"requires": map[string]string{"brainers": ">=1.0.0"},
	})
	writeManifest(t, dir, map[string]interface{}{
		"name": "plugin-b", "version": "1.0.0", "executable": "bin-b",
		"requires": map[string]string{"brainers": ">=1.0.0"},
	})

	reg := NewPluginRegistry()
	loader := NewPluginLoader(dir, reg)
	if err := loader.LoadAll(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(reg.List()) != 2 {
		t.Errorf("expected both valid plugins to be registered, got %d", len(reg.List()))
	}
}

func TestPluginLoader_LoadAll_SkipsAnInvalidManifestButLoadsTheRest(t *testing.T) {
	dir := t.TempDir()
	// Missing "executable" — fails manifest.ValidateManifest.
	writeManifest(t, dir, map[string]interface{}{
		"name": "broken-plugin", "version": "1.0.0",
		"requires": map[string]string{"brainers": ">=1.0.0"},
	})
	writeManifest(t, dir, map[string]interface{}{
		"name": "good-plugin", "version": "1.0.0", "executable": "bin",
		"requires": map[string]string{"brainers": ">=1.0.0"},
	})

	reg := NewPluginRegistry()
	loader := NewPluginLoader(dir, reg)
	if err := loader.LoadAll(); err != nil {
		t.Fatalf("LoadAll itself should not fail just because one plugin is invalid: %v", err)
	}
	if _, ok := reg.Get("broken-plugin"); ok {
		t.Error("expected the invalid manifest to be rejected, not registered")
	}
	if _, ok := reg.Get("good-plugin"); !ok {
		t.Error("expected the valid manifest alongside it to still load")
	}
}

func TestPluginLoader_LoadPlugin_RejectsInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.json")
	if err := os.WriteFile(path, []byte("not json"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	reg := NewPluginRegistry()
	loader := NewPluginLoader(dir, reg)
	if err := loader.LoadPlugin(path); err == nil {
		t.Error("expected an error loading a manifest file that isn't valid JSON")
	}
}

func TestPluginLoader_LoadPlugin_ResolvesExecutableToAnAbsolutePathNextToTheManifest(t *testing.T) {
	dir := t.TempDir()
	path := writeManifest(t, dir, map[string]interface{}{
		"name": "my-plugin", "version": "1.0.0", "executable": "my-bin",
		"requires": map[string]string{"brainers": ">=1.0.0"},
	})

	reg := NewPluginRegistry()
	loader := NewPluginLoader(dir, reg)
	if err := loader.LoadPlugin(path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := reg.Get("my-plugin")
	if !ok {
		t.Fatal("expected the plugin to be registered")
	}
	wantSuffix := filepath.Join(filepath.Dir(path), "my-bin")
	if p.Manifest.Executable != wantSuffix {
		t.Errorf("Executable = %q, want the path resolved next to the manifest (%q)", p.Manifest.Executable, wantSuffix)
	}
}
