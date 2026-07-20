// Shared by the Cards grid and the card detail Notebook tab: an AI summary is
// stored as a title line, a blank line, then the body — these turn that one
// string back into a headline and a bullet list.

export function splitBrief(summary?: string): { headline: string; body: string } {
  if (!summary) return { headline: '', body: '' };
  const [first, ...rest] = summary.trim().split('\n');
  return { headline: first.trim(), body: rest.join('\n').trim() };
}

export function bodyLines(body: string): string[] {
  return body
    .split('\n')
    .map(l => l.replace(/^[-*]\s*/, '').replace(/^#+\s*/, '').trim())
    .filter(Boolean);
}

export function sourceLabel(url?: string): string {
  if (!url) return '';
  try {
    return new URL(url).hostname.replace(/^www\./, '').toUpperCase();
  } catch {
    return '';
  }
}
