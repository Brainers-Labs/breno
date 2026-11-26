import { afterEach, describe, expect, it, vi } from 'vitest';
import { cn, timeAgo } from './utils';

describe('cn', () => {
  it('merges conditional classes', () => {
    expect(cn('px-2', false && 'hidden', 'py-1')).toBe('px-2 py-1');
  });

  it('deduplicates conflicting Tailwind utilities', () => {
    expect(cn('px-2', 'px-4')).toBe('px-4');
  });
});

describe('timeAgo', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('returns just now for recent timestamps', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-01-01T00:00:00Z'));
    expect(timeAgo('2026-01-01T00:00:00Z')).toBe('just now');
  });

  it('returns minutes and hours', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-01-01T02:00:00Z'));
    expect(timeAgo('2026-01-01T01:55:00Z')).toBe('5m ago');
    expect(timeAgo('2026-01-01T00:00:00Z')).toBe('2h ago');
  });

  it('returns empty for an invalid timestamp', () => {
    expect(timeAgo('not-a-date')).toBe('');
  });
});
