import { describe, expect, it } from 'vitest';

import { bodyLines, sourceLabel, splitBrief } from './card-brief';

describe('splitBrief', () => {
  it('splits a headline from the body', () => {
    expect(splitBrief('Headline\n\n- one\n- two')).toEqual({
      headline: 'Headline',
      body: '- one\n- two',
    });
  });

  it('handles empty and missing summaries', () => {
    expect(splitBrief(undefined)).toEqual({ headline: '', body: '' });
    expect(splitBrief('   ')).toEqual({ headline: '', body: '' });
  });
});

describe('bodyLines', () => {
  it('strips list markers and headings, dropping blanks', () => {
    expect(bodyLines('- one\n## two\n\n* three')).toEqual(['one', 'two', 'three']);
  });
});

describe('sourceLabel', () => {
  it('uses the bare uppercase hostname', () => {
    expect(sourceLabel('https://www.example.com/path')).toBe('EXAMPLE.COM');
    expect(sourceLabel('https://docs.example.com')).toBe('DOCS.EXAMPLE.COM');
  });

  it('returns empty for missing or invalid URLs', () => {
    expect(sourceLabel()).toBe('');
    expect(sourceLabel('not a url')).toBe('');
  });
});
