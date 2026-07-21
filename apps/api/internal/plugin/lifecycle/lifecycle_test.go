package lifecycle

import (
	"testing"

	"company-brain/api/internal/plugin/manager"
	"company-brain/api/internal/plugin/manifest"
)

func TestEnablePlugin_SetsStateHealthy(t *testing.T) {
	reg := manager.NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "my-plugin"})
	p, _ := reg.Get("my-plugin")
	p.State = manager.StateDisabled

	if err := EnablePlugin(reg, "my-plugin"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.State != manager.StateHealthy {
		t.Errorf("expected state Healthy after EnablePlugin, got %q", p.State)
	}
}

func TestEnablePlugin_UnknownPluginReportsNotFound(t *testing.T) {
	reg := manager.NewPluginRegistry()
	if err := EnablePlugin(reg, "nonexistent"); err == nil {
		t.Error("expected an error enabling a plugin that was never registered")
	}
}

func TestDisablePlugin_SetsStateDisabled(t *testing.T) {
	reg := manager.NewPluginRegistry()
	reg.Register(manifest.PluginManifest{Name: "my-plugin"})

	if err := DisablePlugin(reg, "my-plugin"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, _ := reg.Get("my-plugin")
	if p.State != manager.StateDisabled {
		t.Errorf("expected state Disabled after DisablePlugin, got %q", p.State)
	}
}

func TestDisablePlugin_UnknownPluginReportsNotFound(t *testing.T) {
	reg := manager.NewPluginRegistry()
	if err := DisablePlugin(reg, "nonexistent"); err == nil {
		t.Error("expected an error disabling a plugin that was never registered")
	}
}
