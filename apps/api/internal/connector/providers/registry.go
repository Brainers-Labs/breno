package providers

import "company-brain/api/internal/connector/domain"

// All is every native provider Breno ships, in catalog order. bootstrap
// registers exactly these, and the catalog-honesty tests walk exactly these,
// so a provider can't be registered without its claims being checked.
func All() []func() domain.ConnectorProvider {
	return []func() domain.ConnectorProvider{
		func() domain.ConnectorProvider { return NewSlackProvider() },
		func() domain.ConnectorProvider { return NewNotionProvider() },
		func() domain.ConnectorProvider { return NewGitHubProvider() },
		func() domain.ConnectorProvider { return NewGoogleDriveProvider() },
		func() domain.ConnectorProvider { return NewGoogleCalendarProvider() },
		func() domain.ConnectorProvider { return NewJiraProvider() },
		func() domain.ConnectorProvider { return NewConfluenceProvider() },
		func() domain.ConnectorProvider { return NewTeamsProvider() },
		func() domain.ConnectorProvider { return NewOneDriveProvider() },
		func() domain.ConnectorProvider { return NewDropboxProvider() },
		func() domain.ConnectorProvider { return NewGitLabProvider() },
		func() domain.ConnectorProvider { return NewLinearProvider() },
		func() domain.ConnectorProvider { return NewGmailProvider() },
		func() domain.ConnectorProvider { return NewOutlookProvider() },
		func() domain.ConnectorProvider { return NewSalesforceProvider() },
		func() domain.ConnectorProvider { return NewHubSpotProvider() },
		func() domain.ConnectorProvider { return NewZendeskProvider() },
		func() domain.ConnectorProvider { return NewSharePointProvider() },
		func() domain.ConnectorProvider { return NewAsanaProvider() },
		func() domain.ConnectorProvider { return NewClickUpProvider() },
	}
}

// New returns a fresh instance of the named native provider, or nil.
func New(providerName string) domain.ConnectorProvider {
	for _, f := range All() {
		if p := f(); p.Manifest().ProviderName == providerName {
			return p
		}
	}
	return nil
}
