import { describe, expect, it } from 'vitest';

import { toCsv } from './csv';

describe('toCsv', () => {
  it('joins headers and rows with CRLF', () => {
    expect(toCsv(['a', 'b'], [[1, 2]])).toBe('a,b\r\n1,2');
  });

  it('quotes cells containing commas, quotes or newlines', () => {
    expect(toCsv(['a', 'b'], [['x,y', 'say "hi"']])).toBe('a,b\r\n"x,y","say ""hi"""');
    expect(toCsv(['a'], [['line\nbreak']])).toBe('a\r\n"line\nbreak"');
  });

  it('leaves plain cells unquoted', () => {
    expect(toCsv(['a'], [['plain'], [42]])).toBe('a\r\nplain\r\n42');
  });
});
