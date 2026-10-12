/**
 * Generates the Breno brand assets that replace Legency's in the migrated
 * layout: the wordmark, the hero badge, and the monochrome wordmarks for the
 * hero strip.
 *
 * They are drawn as SVG text rather than converted to outlines because these
 * files are loaded through <img>, where the page's @font-face rules do not
 * apply. A neutral grotesque is the honest fallback, and it keeps the marks
 * legible at the sizes the layout actually uses them.
 *
 * Run with: node scripts/build-breno-assets.js
 */
const fs = require("fs");
const path = require("path");

const OUT = path.join(__dirname, "..", "public", "img");
const KEEPS = path.join(OUT, "keeps");
fs.mkdirSync(KEEPS, { recursive: true });

const SANS = "Helvetica Neue, Helvetica, Arial, sans-serif";

/** The nav logo: dark, sized to the 231x57 box the original occupied. */
function logo(fill, width, height) {
  return `<svg width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" fill="none" xmlns="http://www.w3.org/2000/svg">
<text x="0" y="${Math.round(height * 0.72)}" font-family="${SANS}" font-size="${Math.round(
    height * 0.78
  )}" font-weight="500" letter-spacing="-0.03em" fill="${fill}">breno</text>
</svg>
`;
}

/** The hero/footer badge: the white pill the original badge sat in. */
function badge() {
  return `<svg width="225" height="33" viewBox="0 0 225 33" fill="none" xmlns="http://www.w3.org/2000/svg">
<rect x="0.5" y="0.5" width="224" height="32" rx="2.5" fill="white" stroke="#111111" stroke-opacity="0.18"/>
<text x="16" y="21.5" font-family="${SANS}" font-size="12" font-weight="600" letter-spacing="0.04em" fill="#111111">KNOWLEDGE PRESERVATION</text>
<text x="196" y="21.5" font-family="${SANS}" font-size="12" font-weight="500" fill="#111111" text-anchor="end">&#8594;</text>
</svg>
`;
}

/**
 * One mark for the hero strip.
 *
 * The strip gives each mark a box three times as wide as it is tall, and the
 * mark is fitted into it whole. So the frame is drawn at that same 3:1 and the
 * type is sized to fill it — anything shorter is fitted by height and anything
 * taller by width, and either way the word ends up smaller than the box it was
 * given. The size is set for the longest label so the marks read as one row of
 * marks of varying width, the way a row of logos does, rather than as a set of
 * words each stretched to the same measure.
 */
function wordmark(label) {
  const HEIGHT = 100;
  const WIDTH = 300;
  const SIZE = 54;
  return `<svg width="${WIDTH}" height="${HEIGHT}" viewBox="0 0 ${WIDTH} ${HEIGHT}" fill="none" xmlns="http://www.w3.org/2000/svg" role="img" aria-label="${label}">
<text x="${WIDTH / 2}" y="71" text-anchor="middle" font-family="${SANS}" font-size="${SIZE}" font-weight="500" letter-spacing="-0.01em" fill="#111111">${label}</text>
</svg>
`;
}

/**
 * The strip cycles through these. Every label is short enough to render at the
 * one type size above without being clipped — the box is roughly 74 by 25 CSS
 * pixels, so a longer word would come out proportionally smaller than its
 * neighbours and the row would lose its rhythm.
 */
const KEEPS_LABELS = [
  "Documents",
  "Meetings",
  "Decisions",
  "Projects",
  "People",
  "Research",
  "Notes",
  "Messages",
  "Files",
  "Context",
];

fs.writeFileSync(path.join(OUT, "breno-logo.svg"), logo("#111111", 231, 57));
fs.writeFileSync(path.join(OUT, "breno-logo-white.svg"), logo("#ffffff", 441, 115));
fs.writeFileSync(path.join(OUT, "badge-breno.svg"), badge());

let n = 3;
for (const label of KEEPS_LABELS) {
  fs.writeFileSync(path.join(KEEPS, `${label.toLowerCase()}.svg`), wordmark(label));
  n++;
}
console.log(`${n} brand assets written to public/img`);
