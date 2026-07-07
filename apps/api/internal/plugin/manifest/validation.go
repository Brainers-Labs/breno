package manifest

import (
	"fmt"
)

func ValidateManifest(m *PluginManifest) error {
	if m.Name == "" {
		return fmt.Errorf("plugin name is required")
	}
	if m.Version == "" {
		return fmt.Errorf("plugin version is required")
	}
	if m.Executable == "" {
		return fmt.Errorf("plugin executable name is required")
	}
	if m.Requires.Brainers == "" {
		return fmt.Errorf("requires.brainers compatibility bounds required")
	}
	return nil
}
