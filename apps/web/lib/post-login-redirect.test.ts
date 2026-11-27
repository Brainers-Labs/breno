import { describe, expect, it } from 'vitest';

import { safeRedirectPath } from './post-login-redirect';

describe('safeRedirectPath', () => {
  it('accepts same-origin relative paths', () => {
    expect(safeRedirectPath('/documents')).toBe('/documents');
    expect(safeRedirectPath('/documents?q=one#top')).toBe('/documents?q=one#top');
  });

  it('rejects absolute and protocol-relative URLs', () => {
    expect(safeRedirectPath('https://evil.example')).toBeNull();
    expect(safeRedirectPath('//evil.example')).toBeNull();
    expect(safeRedirectPath('/\\evil.example')).toBeNull();
  });

  it('rejects empty values', () => {
    expect(safeRedirectPath('')).toBeNull();
    expect(safeRedirectPath(null)).toBeNull();
    expect(safeRedirectPath(undefined)).toBeNull();
  });
});
