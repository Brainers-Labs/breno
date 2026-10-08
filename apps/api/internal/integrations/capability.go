package integrations

import (
	"sync"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/providers"
)

// What connecting an app does is derived, never hand-written: a Nango
// provider ingests only when syncProviders maps it to a native provider that
// can read through Nango's proxy and declares content kinds (which the
// providers' catalog-honesty tests verify against its real Sync* methods).
// Everything else in the catalog connects only (actions, MCP sign-in).

var (
	nativeOnce sync.Once
	nativeCaps map[string]domain.SourceCapability // native provider → proxy capability
)

func proxyCapabilityOf(native string) domain.SourceCapability {
	nativeOnce.Do(func() {
		nativeCaps = map[string]domain.SourceCapability{}
		for _, f := range providers.All() {
			p := f()
			nativeCaps[p.Manifest().ProviderName] = domain.ProxyCapability(p)
		}
	})
	if c, ok := nativeCaps[native]; ok {
		return c
	}
	return domain.ConnectsOnly()
}

// Capability is what connecting a Nango provider (e.g. "google-drive") does.
func Capability(nangoProvider string) domain.SourceCapability {
	native, ok := syncProviders[nangoProvider]
	if !ok {
		return domain.ConnectsOnly()
	}
	return proxyCapabilityOf(native)
}

// syncNative is the native provider that syncs a Nango provider, when its
// sync really ingests.
func syncNative(nangoProvider string) (string, bool) {
	native, ok := syncProviders[nangoProvider]
	if !ok || !Capability(nangoProvider).Ingests {
		return "", false
	}
	return native, true
}
