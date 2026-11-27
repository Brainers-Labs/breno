import { describe, expect, it } from 'vitest';

import { isPersonalEmail } from './email-validator';

describe('isPersonalEmail', () => {
  it('flags consumer and disposable domains', () => {
    expect(isPersonalEmail('ada@gmail.com')).toBe(true);
    expect(isPersonalEmail('ada@outlook.com')).toBe(true);
    expect(isPersonalEmail('ada@mailinator.com')).toBe(true);
  });

  it('is case- and whitespace-insensitive', () => {
    expect(isPersonalEmail('  ADA@GMAIL.COM  ')).toBe(true);
  });

  it('allows company domains', () => {
    expect(isPersonalEmail('ada@acme.co')).toBe(false);
    expect(isPersonalEmail('ada@breno.dev')).toBe(false);
  });

  it('rejects malformed addresses', () => {
    expect(isPersonalEmail('ada')).toBe(false);
    expect(isPersonalEmail('ada@')).toBe(false);
    expect(isPersonalEmail('a@b@c')).toBe(false);
    expect(isPersonalEmail('')).toBe(false);
  });
});
