package manager

import (
	"sync"

	"company-brain/api/internal/plugin/manifest"
)

type PluginState string

const (
	StateHealthy  PluginState = "Healthy"
	StateDegraded PluginState = "Degraded"
	StateFailed   PluginState = "Failed"
	StateDisabled PluginState = "Disabled"
)

type PluginInstance struct {
	Manifest     manifest.PluginManifest
	State        PluginState
	Capabilities []string
	Permissions  []string
}

type PluginRegistry struct {
	mu      sync.RWMutex
	plugins map[string]*PluginInstance
}

func NewPluginRegistry() *PluginRegistry {
	return &PluginRegistry{
		plugins: make(map[string]*PluginInstance),
	}
}

func (r *PluginRegistry) Register(m manifest.PluginManifest) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.plugins[m.Name] = &PluginInstance{
		Manifest:     m,
		State:        StateHealthy,
		Capabilities: m.Capabilities.Tools,
		Permissions:  m.Permissions,
	}
}

func (r *PluginRegistry) List() []*PluginInstance {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []*PluginInstance
	for _, p := range r.plugins {
		list = append(list, p)
	}
	return list
}

func (r *PluginRegistry) Get(name string) (*PluginInstance, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, exists := r.plugins[name]
	return p, exists
}

func (r *PluginRegistry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.plugins, name)
}
