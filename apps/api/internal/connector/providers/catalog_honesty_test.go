package providers

import (
	"context"
	"testing"

	"company-brain/api/internal/connector/domain"
)

// allProviders is every provider bootstrap registers (providers.All), so a
// newly registered provider is covered by these invariants automatically.
func allProviders() []domain.ConnectorProvider {
	out := []domain.ConnectorProvider{}
	for _, f := range All() {
		out = append(out, f())
	}
	return out
}

// The catalog-honesty rule (see NotImplementedError, validateCredential in
// connector_handler.go): a provider not marked Implemented in its own
// manifest must never be able to report a successful Authenticate — that's
// the one thing standing between "coming soon" and a connector that looks
// live but silently ingests nothing. The HTTP handler layer already gates
// on Manifest().Implemented before ever calling Authenticate, but this
// tests the provider's own behavior directly, so the invariant holds even
// against a future caller that skips that check.
func TestCatalogHonesty_UnimplementedProvidersNeverAuthenticateSuccessfully(t *testing.T) {
	for _, p := range allProviders() {
		m := p.Manifest()
		t.Run(m.ProviderName, func(t *testing.T) {
			if m.Implemented {
				return // real, working provider — not this test's concern
			}
			if err := p.Authenticate(context.Background(), &domain.ConnectorCredential{}); err == nil {
				t.Errorf("%s: Manifest().Implemented is false, but Authenticate returned nil (no error) — "+
					"this stub would look connectable", m.ProviderName)
			}
		})
	}
}

// A real, Implemented provider is expected to actually attempt a live call
// (and fail without real credentials, which is correct — a nil error would
// mean it isn't really checking anything). This confirms the currently-real
// provider set matches exactly what's expected, so a silent change to that
// set gets caught here rather than discovered later via a support ticket or
// a product conversation based on stale assumptions.
//
// Gmail is deliberately excluded and stays unimplemented: Google's mandatory
// restricted-scope security review is an external process outside our
// control (see docs/operations/API_CREDENTIALS.md).
func TestCatalogHonesty_ImplementedProvidersMatchExpectedSet(t *testing.T) {
	var implemented []string
	for _, p := range allProviders() {
		m := p.Manifest()
		if m.Implemented {
			implemented = append(implemented, m.ProviderName)
		}
	}
	want := map[string]bool{
		"slack": true, "github": true, "google_drive": true,
		"notion": true, "jira": true, "confluence": true,
		"gitlab": true, "linear": true, "dropbox": true,
		"asana": true, "clickup": true, "hubspot": true, "zendesk": true,
		"microsoft_teams": true, "onedrive": true, "outlook": true,
		"sharepoint": true, "salesforce": true,
		// Connects (and validates) but ingests nothing — see
		// TestCatalogHonesty_IngestClaimsMatchSyncBehavior.
		"google_calendar": true,
	}
	if len(implemented) != len(want) {
		t.Fatalf("expected exactly %d implemented providers, got %d: %v", len(want), len(implemented), implemented)
	}
	for _, name := range implemented {
		if !want[name] {
			t.Errorf("unexpected implemented provider %q — update this test's expectations if that's intentional", name)
		}
	}
}
