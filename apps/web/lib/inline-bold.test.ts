import { describe, expect, it } from 'vitest';

import { splitBold, tidyLines } from './inline-bold';

describe('splitBold', () => {
  it('splits plain and bold runs', () => {
    expect(splitBold('before **bold** after')).toEqual([
      { text: 'before ', bold: false },
      { text: 'bold', bold: true },
      { text: ' after', bold: false },
    ]);
  });

  it('leaves unmatched markers as written', () => {
    expect(splitBold('cut **short')).toEqual([{ text: 'cut **short', bold: false }]);
  });

  it('does not interpret single asterisks', () => {
    expect(splitBold('a *b* c')).toEqual([{ text: 'a *b* c', bold: false }]);
  });

  it('turns headings into bold lines', () => {
    expect(tidyLines('# Heading')).toBe('**Heading**');
    expect(splitBold('## Heading')).toEqual([{ text: 'Heading', bold: true }]);
  });

  it('drops rules and converts list markers', () => {
    expect(tidyLines('---\n- item')).not.toContain('---');
    expect(tidyLines('- item')).toContain('item');
  });
});
