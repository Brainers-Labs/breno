// The model formats emphasis as **bold**. The answer view renders plain text, so the asterisks used to
// show literally ("**MSKU 4471882-0**"). This splits text into plain and bold runs; nothing else is
// interpreted, and an unmatched ** (an answer cut short) is left as written.
export type InlinePart = { text: string; bold: boolean };

// Headings, list markers and rules arrive as markdown too. Headings become bold lines, list markers a
// bullet, and a rule line disappears; nothing else is interpreted.
export function tidyLines(text: string): string {
  return text
    .replace(/^[ \t]*(?:\*{3,}|-{3,})[ \t]*\r?\n?/gm, '')
    .replace(/^#{1,4}[ \t]+(.+?)[ \t]*$/gm, '**$1**')
    .replace(/^([ \t]*)[*-][ \t]+/gm, '$1• ');
}

export function splitBold(raw: string): InlinePart[] {
  const text = tidyLines(raw);
  const parts: InlinePart[] = [];
  const re = /\*\*([^*\n]+?)\*\*/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    if (m.index > last) parts.push({ text: text.slice(last, m.index), bold: false });
    parts.push({ text: m[1], bold: true });
    last = re.lastIndex;
  }
  if (last < text.length) parts.push({ text: text.slice(last), bold: false });
  return parts;
}
