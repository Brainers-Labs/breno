package application

import (
	"testing"

	"company-brain/api/internal/connector/domain"
)

// fakeProvider implements domain.ConnectorProvider by embedding the (nil)
// interface and overriding only Manifest — the only method the registry
// itself calls.
type fakeProvider struct {
	domain.ConnectorProvider
	name string
}

func (f fakeProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{ProviderName: f.name}
}

func TestConnectorRegistry_RegisterAndResolve(t *testing.T) {
	r := NewConnectorRegistry()
	r.Register(fakeProvider{name: "slack"})

	p, err := r.Resolve("slack")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Manifest().ProviderName != "slack" {
		t.Errorf("resolved wrong provider: %+v", p.Manifest())
	}
}

func TestConnectorRegistry_ResolveUnknownProvider(t *testing.T) {
	r := NewConnectorRegistry()
	if _, err := r.Resolve("does-not-exist"); err == nil {
		t.Error("expected an error resolving an unregistered provider")
	}
}

func TestConnectorRegistry_IsRegistered(t *testing.T) {
	r := NewConnectorRegistry()
	r.Register(fakeProvider{name: "notion"})

	if !r.IsRegistered("notion") {
		t.Error("expected notion to be registered")
	}
	if r.IsRegistered("nope") {
		t.Error("expected an unregistered name to report false")
	}
}

func TestConnectorRegistry_ListNamesAndManifests(t *testing.T) {
	r := NewConnectorRegistry()
	r.Register(fakeProvider{name: "slack"})
	r.Register(fakeProvider{name: "notion"})

	names := r.ListNames()
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d: %v", len(names), names)
	}

	manifests := r.ListManifests()
	if len(manifests) != 2 {
		t.Fatalf("expected 2 manifests, got %d", len(manifests))
	}
}

// Duplicate registration is a startup misconfiguration and must panic loudly
// rather than silently overwrite — this is the documented contract.
func TestConnectorRegistry_Register_PanicsOnDuplicate(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected a panic on duplicate provider registration")
		}
	}()
	r := NewConnectorRegistry()
	r.Register(fakeProvider{name: "slack"})
	r.Register(fakeProvider{name: "slack"})
}
