package domain

import "net/http"

// Content object types a sync can bring into knowledge. Structural types
// ("channels", "users", "repositories") only discover what to read.
var ContentKinds = []string{"documents", "messages", "issues", "comments", "attachments"}

// IsContentKind reports whether objectType carries knowledge content.
func IsContentKind(objectType string) bool {
	for _, k := range ContentKinds {
		if k == objectType {
			return true
		}
	}
	return false
}

// DeclaresKind reports whether caps declares objectType as ingested.
func (c ConnectorCapabilities) DeclaresKind(objectType string) bool {
	for _, k := range c.IngestKinds {
		if k == objectType {
			return true
		}
	}
	return false
}

// SourceCapability is the honest answer to "what does connecting this
// source do?" — shown in the catalog for every provider (Nango key or native
// connector kind).
type SourceCapability struct {
	// Connects: an account can be connected (credentials accepted).
	Connects bool `json:"connects"`
	// Ingests: a sync brings content into Breno's knowledge.
	Ingests bool `json:"ingests"`
	// IngestKinds: which content object types it brings in.
	IngestKinds []string `json:"ingest_kinds"`
	// DeletionSync: deletions in the source are propagated.
	DeletionSync bool `json:"deletion_sync"`
}

// ConnectsOnly is a source that can be connected but brings nothing in.
func ConnectsOnly() SourceCapability {
	return SourceCapability{Connects: true, IngestKinds: []string{}}
}

func declaredContentKinds(caps ConnectorCapabilities) []string {
	out := []string{}
	for _, k := range caps.IngestKinds {
		if IsContentKind(k) {
			out = append(out, k)
		}
	}
	return out
}

// NativeCapability is what connecting p as a native connector does: only an
// implemented provider connects, and only one declaring content kinds
// ingests.
func NativeCapability(p ConnectorProvider) SourceCapability {
	caps := p.Capabilities()
	c := SourceCapability{Connects: p.Manifest().Implemented, IngestKinds: []string{}}
	if kinds := declaredContentKinds(caps); c.Connects && len(kinds) > 0 {
		c.Ingests, c.IngestKinds, c.DeletionSync = true, kinds, caps.DeletionSync
	}
	return c
}

// proxyCapable is a provider that can read through a Nango proxy client
// (providers.Proxied).
type proxyCapable interface {
	UseProxy(client *http.Client, opts map[string]string) error
}

// ProxyCapability is what syncing a Nango connection through p does: it
// ingests only when p can read through the proxy and declares content kinds.
func ProxyCapability(p ConnectorProvider) SourceCapability {
	c := ConnectsOnly()
	if p == nil {
		return c
	}
	if _, ok := p.(proxyCapable); !ok {
		return c
	}
	if kinds := declaredContentKinds(p.Capabilities()); len(kinds) > 0 {
		c.Ingests, c.IngestKinds, c.DeletionSync = true, kinds, p.Capabilities().DeletionSync
	}
	return c
}
