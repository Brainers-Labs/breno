package application

import (
	"fmt"
	"sync"

	"company-brain/api/internal/connector/domain"
)

// ConnectorRegistry is a thread-safe, runtime registry of connector provider adapters.
// Registering a new connector requires only implementing domain.ConnectorProvider
// and calling Register() — no other code changes are needed.
type ConnectorRegistry struct {
	mu        sync.RWMutex
	providers map[string]domain.ConnectorProvider
}

// NewConnectorRegistry creates an empty registry.
func NewConnectorRegistry() *ConnectorRegistry {
	return &ConnectorRegistry{
		providers: make(map[string]domain.ConnectorProvider),
	}
}

// Register adds a provider to the registry using its manifest provider name as the key.
// Panics on duplicate registration to surface misconfiguration at startup.
func (r *ConnectorRegistry) Register(provider domain.ConnectorProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := provider.Manifest().ProviderName
	if _, exists := r.providers[name]; exists {
		panic(fmt.Sprintf("connector: duplicate provider registration: %q", name))
	}
	r.providers[name] = provider
}

// Resolve returns the provider for the given name, or an error if not found.
func (r *ConnectorRegistry) Resolve(providerName string) (domain.ConnectorProvider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.providers[providerName]
	if !ok {
		return nil, fmt.Errorf("connector: provider %q is not registered", providerName)
	}
	return p, nil
}

// ListManifests returns the manifests of all registered providers, enabling the connector catalog UI.
func (r *ConnectorRegistry) ListManifests() []domain.ConnectorManifest {
	r.mu.RLock()
	defer r.mu.RUnlock()

	manifests := make([]domain.ConnectorManifest, 0, len(r.providers))
	for _, p := range r.providers {
		manifests = append(manifests, p.Manifest())
	}
	return manifests
}

// ListNames returns all registered provider names.
func (r *ConnectorRegistry) ListNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.providers))
	for k := range r.providers {
		names = append(names, k)
	}
	return names
}

// IsRegistered returns true if a provider with the given name is registered.
func (r *ConnectorRegistry) IsRegistered(providerName string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.providers[providerName]
	return ok
}
