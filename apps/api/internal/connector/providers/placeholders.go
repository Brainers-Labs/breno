package providers

import (
	"context"
	"fmt"

	"company-brain/api/internal/connector/domain"
)

// placeholderProvider is a ready-to-extend stub for future enterprise connectors.
// It satisfies the ConnectorProvider interface and can be swapped with a real implementation
// without any changes to the registry or framework.
type placeholderProvider struct {
	baseProvider
	providerName string
	displayName  string
	description  string
}

func newPlaceholder(name, display, desc string) *placeholderProvider {
	return &placeholderProvider{providerName: name, displayName: display, description: desc}
}

func (p *placeholderProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:  p.providerName,
		DisplayName:   p.displayName,
		Version:       "0.1.0",
		SchemaVersion: "1",
		Author:        "Company Brain",
		Description:   p.description + " (coming soon)",
		Capabilities:  p.Capabilities(),
	}
}

func (p *placeholderProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{SupportsPolling: true}
}

func (p *placeholderProvider) Initialize(ctx context.Context, cfg *domain.ConnectorConfiguration) error {
	return nil
}

// Authenticate/Validate/SyncDocuments return NotImplementedError rather than
// nil/fake success — matching the pattern every other stub provider in this
// package uses (notion.go, jira.go, gitlab_linear.go, storage_email.go,
// confluence_teams.go). validateCredential's Manifest().Implemented check
// already gates these from ever reaching Connected, but that's one guard;
// a stub whose own methods claim success is a silent landmine for any
// future code path that calls a provider directly without checking
// Implemented first (catalog-honesty rule).
func (p *placeholderProvider) Authenticate(ctx context.Context, cred *domain.ConnectorCredential) error {
	return NotImplementedError(p.providerName)
}

func (p *placeholderProvider) Validate(ctx context.Context) error {
	return NotImplementedError(p.providerName)
}

func (p *placeholderProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	return nil, NotImplementedError(p.providerName)
}

// Future connector placeholders — register with the registry on startup.
func NewSalesforceProvider() domain.ConnectorProvider {
	return newPlaceholder("salesforce", "Salesforce", "Sync Salesforce accounts, opportunities, and cases.")
}

func NewHubSpotProvider() domain.ConnectorProvider {
	return newPlaceholder("hubspot", "HubSpot", "Sync HubSpot contacts, deals, and support tickets.")
}

func NewZendeskProvider() domain.ConnectorProvider {
	return newPlaceholder("zendesk", "Zendesk", "Sync Zendesk support tickets and knowledge base articles.")
}

func NewSharePointProvider() domain.ConnectorProvider {
	return newPlaceholder("sharepoint", "SharePoint", "Sync SharePoint document libraries and lists.")
}

func NewAsanaProvider() domain.ConnectorProvider {
	return newPlaceholder("asana", "Asana", "Sync Asana tasks, projects, and portfolios.")
}

func NewClickUpProvider() domain.ConnectorProvider {
	return newPlaceholder("clickup", "ClickUp", "Sync ClickUp tasks, docs, and sprints.")
}

// NotImplementedError is returned by stub providers on any attempt to
// authenticate, validate, or sync: a stub must never look connectable
// (catalog-honesty rule — a connected stub would silently ingest nothing
// and report healthy).
func NotImplementedError(name string) error {
	return fmt.Errorf("the %s connector is not yet implemented — coming soon", name)
}
