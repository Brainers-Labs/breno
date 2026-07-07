package lifecycle

import (
	"errors"

	"company-brain/api/internal/plugin/manager"
)

func EnablePlugin(reg *manager.PluginRegistry, name string) error {
	p, ok := reg.Get(name)
	if !ok {
		return errors.New("plugin not found")
	}
	p.State = manager.StateHealthy
	return nil
}

func DisablePlugin(reg *manager.PluginRegistry, name string) error {
	p, ok := reg.Get(name)
	if !ok {
		return errors.New("plugin not found")
	}
	p.State = manager.StateDisabled
	return nil
}
