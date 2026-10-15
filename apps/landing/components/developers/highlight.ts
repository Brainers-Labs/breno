/**
 * A small syntax highlighter for the developer pages: bash, JSON, TypeScript, Go
 * and HTTP. It only splits text into classed runs (the page renders them as
 * spans, never as raw HTML) and the colours are the `--code-*` design tokens, so
 * there is nothing to download and nothing that can inject markup.
 *
 * It is a tokenizer, not a parser: good enough to colour keywords, strings,
 * numbers, comments, flags and calls the way a reader expects, and it never
 * changes the text. Joining the runs always gives back the input.
 */
export type Lang = 'bash' | 'json' | 'ts' | 'go' | 'http' | 'text';
export type Run = { cls: '' | 'keyword' | 'string' | 'number' | 'fn' | 'prop' | 'comment' | 'punct' | 'var' | 'flag'; text: string };

const TS_KW = 'import|from|export|const|let|var|await|async|new|return|for|of|in|if|else|function|class|type|interface|try|catch|throw|true|false|null|undefined|as';
const GO_KW = 'package|import|func|return|for|range|if|else|var|const|type|struct|interface|map|chan|go|defer|true|false|nil|err';

type Rule = [Run['cls'], string];

const RULES: Record<Lang, Rule[]> = {
  bash: [
    ['comment', String.raw`#[^\n]*`],
    ['string', String.raw`"(?:\\.|[^"\\])*"|'[^']*'`],
    ['var', String.raw`\$\{[^}]*\}|\$\(|\$[A-Za-z_]\w*`],
    ['flag', String.raw`(?<=\s)--?[A-Za-z][\w-]*`],
    ['fn', String.raw`\b(?:curl|export|jq|brainers|uuidgen|npm|npx|go)\b`],
    ['number', String.raw`\b\d+\b`],
    ['punct', String.raw`[|\;=()]`],
  ],
  json: [
    ['prop', String.raw`"(?:\\.|[^"\\])*"(?=\s*:)`],
    ['string', String.raw`"(?:\\.|[^"\\])*"`],
    ['keyword', String.raw`\b(?:true|false|null)\b`],
    ['number', String.raw`-?\b\d+(?:\.\d+)?(?:[eE][+-]?\d+)?\b`],
    ['punct', String.raw`[{}\[\],:]`],
  ],
  ts: [
    ['comment', String.raw`//[^\n]*|/\*[\s\S]*?\*/`],
    ['string', String.raw`'(?:\\.|[^'\\\n])*'|"(?:\\.|[^"\\\n])*"|` + '`(?:\\\\.|[^`\\\\])*`'],
    ['keyword', String.raw`\b(?:${TS_KW})\b`],
    ['number', String.raw`\b\d+(?:\.\d+)?\b`],
    ['fn', String.raw`\b[A-Za-z_$][\w$]*(?=\()`],
    ['prop', String.raw`(?<=\.)[A-Za-z_$][\w$]*`],
    ['punct', String.raw`[{}()\[\];,.:=<>!?+*/&|-]`],
  ],
  go: [
    ['comment', String.raw`//[^\n]*|/\*[\s\S]*?\*/`],
    ['string', String.raw`"(?:\\.|[^"\\\n])*"|` + '`[^`]*`'],
    ['keyword', String.raw`\b(?:${GO_KW})\b`],
    ['number', String.raw`\b\d+(?:\.\d+)?\b`],
    ['fn', String.raw`\b[A-Za-z_]\w*(?=\()`],
    ['prop', String.raw`(?<=\.)[A-Za-z_]\w*`],
    ['punct', String.raw`[{}()\[\];,.:=<>!?+*/&|-]`],
  ],
  http: [
    ['keyword', String.raw`^(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\b|^HTTP/[\d.]+`],
    ['prop', String.raw`^[A-Za-z][\w-]*(?=:)`],
    ['string', String.raw`"(?:\\.|[^"\\])*"`],
    ['number', String.raw`\b\d+\b`],
    ['punct', String.raw`[:{}\[\],]`],
  ],
  text: [],
};

const compiled = new Map<Lang, RegExp>();
const build = (lang: Lang): RegExp => {
  let re = compiled.get(lang);
  if (!re) {
    const src = RULES[lang].map(([, p], i) => `(?<r${i}>${p})`).join('|');
    re = new RegExp(src || '(?!)', 'gm');
    compiled.set(lang, re);
  }
  return re;
};

export const normalizeLang = (lang?: string): Lang => {
  const l = (lang ?? '').toLowerCase();
  if (l === 'sh' || l === 'shell' || l === 'bash' || l === 'zsh') return 'bash';
  if (l === 'json' || l === 'jsonc') return 'json';
  if (l === 'ts' || l === 'tsx' || l === 'typescript' || l === 'js' || l === 'javascript') return 'ts';
  if (l === 'go' || l === 'golang') return 'go';
  if (l === 'http') return 'http';
  return 'text';
};

export function highlight(code: string, langIn?: string): Run[] {
  const lang = normalizeLang(langIn);
  if (lang === 'text') return [{ cls: '', text: code }];
  const re = build(lang);
  re.lastIndex = 0;
  const out: Run[] = [];
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(code))) {
    if (m[0] === '') {
      re.lastIndex++;
      continue;
    }
    if (m.index > last) out.push({ cls: '', text: code.slice(last, m.index) });
    const g = m.groups ?? {};
    const idx = RULES[lang].findIndex((_, i) => g[`r${i}`] !== undefined);
    out.push({ cls: RULES[lang][idx]?.[0] ?? '', text: m[0] });
    last = m.index + m[0].length;
  }
  if (last < code.length) out.push({ cls: '', text: code.slice(last) });
  return out;
}
