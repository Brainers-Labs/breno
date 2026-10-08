/**
 * Builds the dark theme from the recoloured light stylesheet.
 *
 * The recolour pass collapsed every colour in the original design to a grey of
 * the same lightness. That is what makes this possible: with no hue left,
 * inverting lightness is a faithful dark mode rather than a filter. A grey that
 * sat behind black text becomes a grey that sits behind white text, and the
 * contrast relationship between the two is preserved exactly.
 *
 * So this does two things to every rule:
 *   1. prefix the selector with `html.dark`, so the theme is a genuine scope
 *   2. rewrite each grey literal and each palette variable to its dark value
 *
 * Layout, spacing and typography are untouched — only the values that decide
 * how light or dark something is.
 *
 * Run with: node scripts/build-dark-theme.js
 */
const fs = require("fs");
const path = require("path");

const DIR = path.join(__dirname, "..", "app", "(marketing)", "styles");
const FILES = ["bundle.css", "components.css"];

/**
 * The six palette variables, re-pointed for the dark theme. These are the
 * design's semantic roles, so they are set deliberately rather than inverted
 * mechanically: the accent stays the highest-contrast ink available, and the
 * page canvas becomes the darkest surface rather than the lightest.
 */
const PALETTE = {
  "--black": "#ffffff",
  "--white": "#000000",
  "--ink": "#f2f2f2",
  "--bg": "#0a0a0a",
  "--blue": "#f2f2f2", // accent: was near-black on light, is near-white on dark
  "--lime": "#2e2e2e", // highlight: was a light neutral, is a dark one
};

function hexToRgb(hex) {
  let h = hex.slice(1);
  if (h.length === 3 || h.length === 4) h = h.split("").map((c) => c + c).join("");
  return {
    r: parseInt(h.slice(0, 2), 16),
    g: parseInt(h.slice(2, 4), 16),
    b: parseInt(h.slice(4, 6), 16),
    a: h.length === 8 ? h.slice(6, 8) : "",
  };
}

/**
 * Inverts a grey's lightness. `#111` (0.07) becomes `#eee` (0.93) so the ink
 * that sat on paper now sits on ink. Alpha is carried through untouched, which
 * matters for the design's translucent overlays: `#00000040` becomes
 * `#ffffff40`, a scrim of the same weight in the opposite direction.
 */
function invert(hex) {
  const { r, g, b, a } = hexToRgb(hex);
  const to = (v) => (255 - v).toString(16).padStart(2, "0");
  return "#" + to(r) + to(g) + to(b) + a;
}

/** Selectors that address the document root cannot be scoped by a prefix. */
const ROOT_SELECTORS = /^(html|body|:root|html\.dark)\b/;

/**
 * Prefixes a selector list with `html.dark`, leaving anything that already
 * addresses the root alone — `html` and `body` are already global, and
 * `html.dark html` would not match anything.
 */
function scopeSelector(selector) {
  return selector
    .split(",")
    .map((s) => {
      const sel = s.trim();
      if (!sel || sel.startsWith("from") || sel.startsWith("to") || /^\d+%$/.test(sel)) return sel;
      if (ROOT_SELECTORS.test(sel)) return sel;
      // Keep specificity honest: the light rules are scoped by data attributes
      // too, so the dark scope needs to outrank them, not tie with them.
      return `html.dark ${sel}`;
    })
    .join(",");
}

const SENTINEL = "\u0001";

/** Rewrites every grey and palette variable in a declaration block. */
function transformDecls(decls) {
  let out = decls;

  // The six palette declarations are set deliberately, so they are held aside
  // as sentinels first. Otherwise the blanket inversion below would catch the
  // values just written and turn the dark palette back into the light one.
  const saved = [];
  for (const [name, value] of Object.entries(PALETTE)) {
    out = out.replace(new RegExp(`(${name}\\s*:\\s*)#[0-9a-fA-F]{3,8}`, "g"), (_m, prefix) => {
      saved.push(value);
      return `${prefix}${SENTINEL}${saved.length - 1}${SENTINEL}`;
    });
  }

  out = out.replace(/#[0-9a-fA-F]{3,8}\b/g, (match) => invert(match.toLowerCase()));

  out = out.replace(new RegExp(`${SENTINEL}(\\d+)${SENTINEL}`, "g"), (_m, i) => saved[Number(i)]);
  return out;
}

/**
 * Walks the stylesheet, scoping selectors and rewriting values. At-rules that
 * carry selectors (@media, @supports) are entered; @font-face and @keyframes
 * are passed through, since neither is theme-dependent and keyframes must not
 * have their selectors prefixed.
 */
function transform(css) {
  let out = "";
  let i = 0;

  while (i < css.length) {
    const open = css.indexOf("{", i);
    if (open === -1) {
      out += css.slice(i);
      break;
    }
    // Comments sit between rules, so they land at the front of the next rule's
    // prelude. They are held back so the selector can be read cleanly, then
    // re-emitted ahead of it.
    const raw = css.slice(i, open);
    const split = raw.match(/^((?:\s*\/\*[\s\S]*?\*\/\s*)*)([\s\S]*)$/);
    const comments = split[1];
    const prelude = split[2];

    // Find the matching close brace for this block.
    let depth = 1;
    let j = open + 1;
    while (j < css.length && depth > 0) {
      const ch = css[j];
      if (ch === "{") depth++;
      else if (ch === "}") depth--;
      j++;
    }
    const body = css.slice(open + 1, j - 1);

    const trimmed = prelude.trim();
    let emitted;

    if (/^@(media|supports|layer|container)\b/.test(trimmed)) {
      emitted = prelude + "{" + transform(body) + "}";
    } else if (trimmed.startsWith("@")) {
      // @font-face and @keyframes are not theme-dependent, and a keyframe's
      // `from`/`to` must never be prefixed with a scope.
      emitted = prelude + "{" + body + "}";
    } else if (trimmed === ":root") {
      // The light palette stays where it is; the dark one is layered on.
      emitted = `html.dark{${transformDecls(body)}}`;
    } else {
      emitted = scopeSelector(prelude) + "{" + transformDecls(body) + "}";
    }
    out += comments + emitted;
    i = j;
  }
  return out;
}

const HEADER = `/* GENERATED by scripts/build-dark-theme.js — do not edit by hand.
   Dark theme for the migrated stylesheet, produced by scoping the recoloured
   light rules to html.dark and inverting lightness. See the script for why. */
`;

let total = 0;
const parts = [];
for (const file of FILES) {
  const css = fs.readFileSync(path.join(DIR, file), "utf8");
  const dark = transform(css);
  parts.push(`/* --- ${file} --- */\n${dark}`);
  total += dark.length;
  console.log(`${file}: ${css.length} -> ${dark.length} chars`);
}

fs.writeFileSync(path.join(DIR, "theme-dark.css"), HEADER + parts.join("\n\n"));
console.log(`theme-dark.css written (${total} chars)`);
