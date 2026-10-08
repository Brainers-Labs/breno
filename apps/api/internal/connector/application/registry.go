package application

import (
	"fmt"
	"sort"
	"sync"

	"company-brain/api/internal/connector/domain"
)

// ConnectorRegistry is a thread-safe, runtime registry of connector provider adapters.
// Registering a new connector requires only implementing domain.ConnectorProvider
// and calling Register() — no other code changes are needed.
//
// Providers keep per-connection state (token, repository, site) once
// Initialize/Authenticate run, so a registered constructor is required for
// anything that syncs: Resolve then returns a fresh instance per use. A
// shared instance would let two workspaces' syncs overwrite each other's
// credentials mid-run.
type ConnectorRegistry struct {
	mu        sync.RWMutex
	providers map[string]domain.ConnectorProvider
	factories map[string]func() domain.ConnectorProvider
}

// NewConnectorRegistry creates an empty registry.
func NewConnectorRegistry() *ConnectorRegistry {
	return &ConnectorRegistry{
		providers: make(map[string]domain.ConnectorProvider),
		factories: make(map[string]func() domain.ConnectorProvider),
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

// RegisterFactory registers a provider by constructor. The constructed
// instance supplies the manifest; every Resolve builds a new one.
func (r *ConnectorRegistry) RegisterFactory(newProvider func() domain.ConnectorProvider) {
	proto := newProvider()
	r.Register(proto)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[proto.Manifest().ProviderName] = newProvider
}

// Resolve returns the provider for the given name — a fresh instance when it
// was registered with a constructor — or an error if not found.
func (r *ConnectorRegistry) Resolve(providerName string) (domain.ConnectorProvider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if f, ok := r.factories[providerName]; ok {
		return f(), nil
	}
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

// CatalogEntry is a native provider's manifest plus what connecting it does
// (connects / ingests / ingest_kinds / deletion_sync, derived from the
// provider's own declarations — see domain.NativeCapability).
type CatalogEntry struct {
	domain.ConnectorManifest
	domain.SourceCapability
}

// ListCatalog returns every registered provider's catalog entry, sorted by
// display name.
func (r *ConnectorRegistry) ListCatalog() []CatalogEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]CatalogEntry, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, CatalogEntry{ConnectorManifest: p.Manifest(), SourceCapability: domain.NativeCapability(p)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out
}
