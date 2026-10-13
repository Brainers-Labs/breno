// Demo data for the landing preview of the Home screen. Invented, fixed and
// internally consistent in the same ways the real screen's numbers are: the
// 30-day running total ends at the headline total, the origins add up to it,
// and the "added this week" figure is the sum of the last seven days.

export interface DayPoint {
  date: Date;
  added: number;
  total: number;
}

export const TOTAL_ITEMS = 1248;
export const PROCESSING = 6;
export const FAILED = 14;
export const READABLE = TOTAL_ITEMS - PROCESSING - FAILED;

const ADDED = [
  12, 9, 0, 0, 18, 22, 15, 11, 14, 0, 2, 19, 24, 17, 13, 16, 1, 0, 21, 26, 19, 14, 18, 3, 0, 22, 28, 20, 16, 23,
];

const ANCHOR = Date.UTC(2026, 9, 13); // the last day shown

export const DAILY: DayPoint[] = (() => {
  const sum = ADDED.reduce((n, v) => n + v, 0);
  let running = TOTAL_ITEMS - sum;
  return ADDED.map((added, i) => {
    running += added;
    return { date: new Date(ANCHOR - (ADDED.length - 1 - i) * 86400000), added, total: running };
  });
})();

export const ADDED_THIS_WEEK = DAILY.slice(-7).reduce((n, d) => n + d.added, 0);

export const ORIGINS = [
  { label: 'Slack', count: 412 },
  { label: 'Google Drive', count: 318 },
  { label: 'Notion', count: 227 },
  { label: 'Uploads', count: 164 },
  { label: 'Meetings', count: 79 },
  { label: 'Other', count: 48 },
];

export const SOURCES = { total: 12, lastSynced: '8m ago' };
export const LAST_EXPORT = { when: '3d ago', items: 1202 };

export const ATTENTION = [
  { name: 'Notion', reason: 'Sign-in expired. Reconnect it.', action: 'Fix' },
  { name: `${FAILED} items failed processing`, reason: 'Still in your library.', action: 'Review' },
];

export const RECENT = [
  { title: 'Q3 pricing decision, notes and thread', origin: 'Slack', when: '12m ago' },
  { title: 'Customer onboarding playbook v4', origin: 'Google Drive', when: '1h ago' },
  { title: 'Renewal risks: enterprise accounts', origin: 'Notion', when: '3h ago' },
  { title: 'Product council recording, 9 Oct', origin: 'Meetings', when: 'Yesterday' },
  { title: 'Security questionnaire answers', origin: 'Uploads', when: 'Yesterday' },
];

export const CHATS = ['Pricing decision history', 'Who owns onboarding?', 'Renewal risks this quarter'];

export const ASK_EXAMPLES = [
  'What did we decide about pricing?',
  'Summarise what I saved this week',
  'Who owns the onboarding process?',
];
