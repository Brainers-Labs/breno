// The app's connector slider, as data.
//
// The app (apps/web/components/integrations/catalog.tsx, LogoBanner) takes the
// first 28 "popular" apps of its catalog, in the order the API returns them
// (alphabetical by display name), and deals them alternately into two rows. The
// catalog is Nango's provider list, embedded as a snapshot at
// apps/api/internal/integrations/catalog/nango_providers.json. This list is that
// pool, taken from the snapshot by scripts/check-connectors.mjs, which fails if
// it drifts. The logos are Nango's public template logos, saved under
// /assets/connectors/ so the page loads nothing from a third party.

export interface Connector {
  /** The catalog key (and the logo's file name). */
  key: string;
  /** The catalog's display name. */
  name: string;
}

export const POOL: Connector[] = [
  { key: 'airtable', name: 'Airtable' },
  { key: 'anthropic', name: 'Anthropic' },
  { key: 'ashby', name: 'Ashby' },
  { key: 'attio', name: 'Attio' },
  { key: 'confluence', name: 'Confluence' },
  { key: 'github-app', name: 'GitHub (App)' },
  { key: 'google-mail', name: 'Gmail' },
  { key: 'gong-oauth', name: 'Gong (Oauth)' },
  { key: 'google-calendar', name: 'Google Calendar' },
  { key: 'google-calendar-mcp', name: 'Google Calendar (MCP)' },
  { key: 'google-drive', name: 'Google Drive' },
  { key: 'hibob-service-user', name: 'Hibob Service User' },
  { key: 'hubspot', name: 'HubSpot' },
  { key: 'intercom', name: 'Intercom' },
  { key: 'jira', name: 'Jira (OAuth)' },
  { key: 'linear', name: 'Linear' },
  { key: 'linear-mcp', name: 'Linear (MCP)' },
  { key: 'microsoft-teams', name: 'Microsoft Teams' },
  { key: 'netsuite-tba', name: 'NetSuite (TBA)' },
  { key: 'notion', name: 'Notion' },
  { key: 'openai', name: 'OpenAI' },
  { key: 'outlook', name: 'Outlook' },
  { key: 'quickbooks', name: 'Quickbooks' },
  { key: 'sage-intacct-oauth', name: 'Sage Intacct (OAuth)' },
  { key: 'salesforce', name: 'Salesforce' },
  { key: 'sap-odata-oauth2-cc', name: 'SAP S/4HANA Cloud (Client Credentials)' },
  { key: 'servicenow', name: 'ServiceNow' },
  { key: 'sharepoint-online', name: 'SharePoint Online (v2)' },
];

/**
 * The apps that bring knowledge in today: the ones the API maps to a native
 * sync (apps/api/internal/integrations/sync.go, syncProviders). Every other app
 * in the catalog connects only. check-connectors.mjs verifies this list too.
 */
export const BRINGS_KNOWLEDGE_IN = ['Slack', 'Google Drive', 'Gmail', 'Notion', 'GitHub', 'Jira', 'Linear'];
