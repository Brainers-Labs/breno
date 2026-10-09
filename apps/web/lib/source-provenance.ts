// Where a synced item came from (M5): the API's `source` block on documents
// and on answer citations (dto.SourceRef).
export interface SourceRef {
  provider: string;
  connection_id?: string;
  connection_name?: string;
  url?: string;
  author?: string;
  updated_at?: string;
  synced_at?: string;
  syncing: boolean;
}

const PROVIDER_LABELS: Record<string, string> = {
  google_drive: 'Google Drive',
  gmail: 'Gmail',
  slack: 'Slack',
  notion: 'Notion',
  github: 'GitHub',
  gitlab: 'GitLab',
  jira: 'Jira',
  confluence: 'Confluence',
  sharepoint: 'SharePoint',
  onedrive: 'OneDrive',
  outlook: 'Outlook',
  microsoft_teams: 'Microsoft Teams',
  dropbox: 'Dropbox',
  linear: 'Linear',
  asana: 'Asana',
  clickup: 'ClickUp',
  zendesk: 'Zendesk',
  hubspot: 'HubSpot',
  salesforce: 'Salesforce',
};

/** The providers a filter can name, in the order they are listed above. */
export const SOURCE_PROVIDER_KEYS = Object.keys(PROVIDER_LABELS);

/** A provider key as people know it ("google_drive" → "Google Drive"). */
export function providerLabel(provider: string): string {
  if (PROVIDER_LABELS[provider]) return PROVIDER_LABELS[provider];
  return provider
    .split(/[_-]/)
    .filter(Boolean)
    .map((w) => w[0].toUpperCase() + w.slice(1))
    .join(' ');
}

/** "Mar 3, 2026" for a source timestamp, '' when absent or invalid. */
export function sourceDate(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}
