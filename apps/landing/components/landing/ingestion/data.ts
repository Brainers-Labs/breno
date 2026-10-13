// Demo data for the landing's "capture from every tool" card. Invented and
// fixed, but shaped like the real thing: a source is a connection with a sync
// status, an item carries where it came from (provider, author, last updated),
// and an answer cites items by number, each with a match score. The labels
// ("Where it came from", "Kept in sync with the original", "% match") are the
// app's own.

export type SourceId = 'slack' | 'drive' | 'notion' | 'github' | 'jira';

export interface Source {
  id: SourceId;
  name: string;
  state: 'Connected' | 'Syncing';
  note: string;
  items: number;
  logo?: string;
  letter?: string;
}

export const SOURCES: Source[] = [
  { id: 'slack', name: 'Slack', state: 'Connected', note: 'Synced 8m ago', items: 412, logo: '/assets/logos/slack.svg' },
  { id: 'drive', name: 'Google Drive', state: 'Syncing', note: 'Syncing now', items: 318, logo: '/assets/logos/googledrive.svg' },
  { id: 'notion', name: 'Notion', state: 'Connected', note: 'Synced 14m ago', items: 227, letter: 'N' },
  { id: 'github', name: 'GitHub', state: 'Connected', note: 'Synced 22m ago', items: 96, letter: 'G' },
  { id: 'jira', name: 'Jira', state: 'Connected', note: 'Synced 1h ago', items: 64, letter: 'J' },
];

export interface Item {
  id: string;
  source: SourceId;
  title: string;
  author: string;
  updated: string;
  connection: string;
  /** The answer's citation number, when the answer cites this item. */
  cite?: number;
  match?: number;
  quote?: string;
}

export const ITEMS: Item[] = [
  {
    id: 'a', source: 'slack', title: 'Pro plan pricing: decision thread', author: '@maria.k', updated: 'Oct 2, 2026',
    connection: 'Meridian Studio', cite: 1, match: 0.94,
    quote: 'We keep losing money on support for the old Pro tier. Moving it to $39.',
  },
  {
    id: 'b', source: 'drive', title: 'FY26 margin model', author: '@finance', updated: 'Sep 28, 2026',
    connection: 'Finance drive', cite: 2, match: 0.88,
    quote: 'Target gross margin 74%. Pro at $29 lands at 68%.',
  },
  {
    id: 'c', source: 'notion', title: 'Customer announcement: pricing update', author: '@dana.r', updated: 'Oct 9, 2026',
    connection: 'Company wiki', cite: 3, match: 0.81,
    quote: 'From 9 Oct, Pro is $39 a month. Existing customers keep their rate for 90 days.',
  },
  { id: 'd', source: 'github', title: 'PR #482: usage limits for Pro', author: '@leo.m', updated: 'Oct 7, 2026', connection: 'meridian/app' },
  { id: 'e', source: 'jira', title: 'SUP-1190: refund requests after the price change', author: '@support', updated: 'Oct 11, 2026', connection: 'Support board' },
];

export const PROVIDER_NAME: Record<SourceId, string> = {
  slack: 'Slack', drive: 'Google Drive', notion: 'Notion', github: 'GitHub', jira: 'Jira',
};

export const QUESTION = 'Why did we raise the price of the Pro plan?';
export const CONFIDENCE = 92;
