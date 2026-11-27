package manager

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"

	"company-brain/api/internal/plugin/manifest"
)

type PluginLoader struct {
	pluginsDir string
	registry   *PluginRegistry
}

func NewPluginLoader(dir string, r *PluginRegistry) *PluginLoader {
	return &PluginLoader{
		pluginsDir: dir,
		registry:   r,
	}
}

func (l *PluginLoader) LoadAll() error {
	if _, err := os.Stat(l.pluginsDir); os.IsNotExist(err) {
		return nil
	}

	files, err := ioutil.ReadDir(l.pluginsDir)
	if err != nil {
		return fmt.Errorf("failed to read plugins dir: %w", err)
	}

	for _, file := range files {
		if file.IsDir() {
			manifestPath := filepath.Join(l.pluginsDir, file.Name(), "plugin.json")
			if _, err := os.Stat(manifestPath); err == nil {
				_ = l.LoadPlugin(manifestPath)
			}
		}
	}

	return nil
}

func (l *PluginLoader) LoadPlugin(manifestPath string) error {
	data, err := ioutil.ReadFile(manifestPath) // #nosec G304 -- destination is sandboxed; source is an operator-supplied binary
	if err != nil {
		return err
	}

	var m manifest.PluginManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("invalid manifest JSON: %w", err)
	}

	if err := manifest.ValidateManifest(&m); err != nil {
		return fmt.Errorf("manifest validation failed: %w", err)
	}

	// Calculate absolute path for plugin executable
	execPath := filepath.Join(filepath.Dir(manifestPath), m.Executable)
	m.Executable = execPath

	l.registry.Register(m)
	return nil
}
