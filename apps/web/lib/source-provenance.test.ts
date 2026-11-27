import { describe, expect, it } from 'vitest';

import { SOURCE_PROVIDER_KEYS, providerLabel, sourceDate } from './source-provenance';

describe('providerLabel', () => {
  it('uses the display name for known providers', () => {
    expect(providerLabel('google_drive')).toBe('Google Drive');
    expect(providerLabel('microsoft_teams')).toBe('Microsoft Teams');
    expect(providerLabel('github')).toBe('GitHub');
  });

  it('title-cases unknown provider keys', () => {
    expect(providerLabel('acme_wiki')).toBe('Acme Wiki');
    expect(providerLabel('custom-provider')).toBe('Custom Provider');
  });
});

describe('SOURCE_PROVIDER_KEYS', () => {
  it('is stable and includes the common connectors', () => {
    expect(SOURCE_PROVIDER_KEYS).toContain('google_drive');
    expect(SOURCE_PROVIDER_KEYS).toContain('slack');
    expect(new Set(SOURCE_PROVIDER_KEYS).size).toBe(SOURCE_PROVIDER_KEYS.length);
  });
});

describe('sourceDate', () => {
  it('formats a valid timestamp', () => {
    const formatted = sourceDate('2026-03-03T12:00:00Z');
    expect(formatted).not.toBe('');
    expect(formatted).toContain('2026');
  });

  it('returns empty for missing or invalid values', () => {
    expect(sourceDate()).toBe('');
    expect(sourceDate('not-a-date')).toBe('');
  });
});
