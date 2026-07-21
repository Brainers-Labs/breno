package manager

import (
	"testing"

	"company-brain/api/internal/plugin/manifest"
)

func TestPluginRegistry_RegisterAndGet(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "my-plugin", Version: "1.0.0"})

	p, ok := reg.Get("my-plugin")
	if !ok {
		t.Fatal("expected the registered plugin to be found")
	}
	if p.State != StateHealthy {
		t.Errorf("expected a freshly registered plugin to start Healthy, got %q", p.State)
	}
	if p.Manifest.Version != "1.0.0" {
		t.Errorf("expected the manifest to be stored as-is, got version %q", p.Manifest.Version)
	}
}

func TestPluginRegistry_GetMissingReportsNotFound(t *testing.T) {
	reg := NewPluginRegistry()
	if _, ok := reg.Get("nonexistent"); ok {
		t.Error("expected a plugin that was never registered to report not found")
	}
}

func TestPluginRegistry_RegisterCapabilitiesAndPermissions(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Register(manifest.PluginManifest{
		Name:         "my-plugin",
		Capabilities: manifest.PluginCapabilities{Tools: []string{"search", "summarize"}},
		Permissions:  []string{"memory.read"},
	})
	p, _ := reg.Get("my-plugin")
	if len(p.Capabilities) != 2 || p.Capabilities[0] != "search" {
		t.Errorf("expected capabilities to carry over from manifest.Capabilities.Tools, got %v", p.Capabilities)
	}
	if len(p.Permissions) != 1 || p.Permissions[0] != "memory.read" {
		t.Errorf("expected permissions to carry over from the manifest, got %v", p.Permissions)
	}
}

func TestPluginRegistry_List(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "a"})
	reg.Register(manifest.PluginManifest{Name: "b"})

	list := reg.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 registered plugins, got %d", len(list))
	}
}

func TestPluginRegistry_RegisterTwiceOverwrites(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "my-plugin", Version: "1.0.0"})
	reg.Register(manifest.PluginManifest{Name: "my-plugin", Version: "2.0.0"})

	if len(reg.List()) != 1 {
		t.Fatalf("expected re-registering the same name to overwrite, not add a second entry, got %d entries", len(reg.List()))
	}
	p, _ := reg.Get("my-plugin")
	if p.Manifest.Version != "2.0.0" {
		t.Errorf("expected the newer registration to win, got version %q", p.Manifest.Version)
	}
}

func TestPluginRegistry_Remove(t *testing.T) {
	reg := NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "my-plugin"})
	reg.Remove("my-plugin")

	if _, ok := reg.Get("my-plugin"); ok {
		t.Error("expected the plugin to be gone after Remove")
	}
}
