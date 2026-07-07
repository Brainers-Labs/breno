package manager

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"company-brain/api/internal/plugin/sandbox"
)

type PluginManager struct {
	pluginsDir string
	registry   *PluginRegistry
	loader     *PluginLoader
	installer  *PluginInstaller
	watcher    *sandbox.PluginWatcher
	log        *slog.Logger
}

func NewPluginManager(log *slog.Logger) *PluginManager {
	if log == nil {
		log = slog.Default()
	}

	home, _ := os.UserHomeDir()
	pluginsDir := filepath.Join(home, ".brainers", "plugins")

	reg := NewPluginRegistry()
	loader := NewPluginLoader(pluginsDir, reg)
	inst := NewPluginInstaller(pluginsDir)

	pm := &PluginManager{
		pluginsDir: pluginsDir,
		registry:   reg,
		loader:     loader,
		installer:  inst,
		log:        log,
	}

	// Instantiate watcher with reload callback
	pm.watcher = sandbox.NewPluginWatcher(pluginsDir, func() {
		_ = pm.loader.LoadAll()
	}, log)

	return pm
}

func (m *PluginManager) Start(ctx context.Context) error {
	m.log.Info("Bootstrapping Plugin and Extension Platform manager...")
	if err := m.loader.LoadAll(); err != nil {
		return err
	}
	m.watcher.Start(ctx)
	return nil
}

func (m *PluginManager) GetRegistry() *PluginRegistry {
	return m.registry
}

func (m *PluginManager) GetInstaller() *PluginInstaller {
	return m.installer
}
