/**
 * The Breno lockup, in one place.
 *
 * The marketing navigation and footer are the migrated site's HTML, rendered
 * through `dangerouslySetInnerHTML`, so they cannot mount a React component.
 * Before this file existed the two surfaces therefore drew the brand twice and
 * differently: the header and footer loaded `/img/breno-logo.svg` and
 * `/img/breno-logo-white.svg` — an SVG `<text>` element set in
 * `Helvetica Neue, Helvetica, Arial, sans-serif` with a colour baked in, because
 * a file loaded through `<img>` cannot reach the page's `@font-face` — while the
 * auth pages drew the real mark from two offset squares.
 *
 * So the markup carries a token instead of an asset, and `readContent` swaps it
 * for this string. One definition, four places on the page — the header, the
 * footer, the hero's badge and the closing band's plate — and the glyphs are
 * the page's own type rather than the visitor's fallback font.
 *
 * Two properties make the swap work in both places:
 *
 *   - everything is drawn in `currentColor`, so the mark is ink in the white
 *     header and white in the dark footer band without a second asset or a
 *     filter, and the `-white` variant is gone;
 *   - the lockup is sized by its own `font-size`, so a context that wants a
 *     bigger mark sets one value and the glyph and the wordmark scale together.
 *
 * The same two squares are drawn as a component in `components/brand/logo.tsx`
 * for the React surfaces. They are the same geometry; change both together.
 */

/**
 * The mark itself: two offset squares, the smaller outlined and the larger
 * filled. The class is a parameter because the mark is used twice — small
 * inside the lockup, and on its own in the closing band, where it wants to be
 * sized by the plate rather than by a wordmark's font size.
 */
function markSvg(className: string) {
  return [
    `<svg class="${className}" viewBox="0 0 24 24" width="26" height="26" fill="none" aria-hidden="true" focusable="false">`,
    '<rect x="2.4" y="2.4" width="12.2" height="12.2" rx="3.4" stroke="currentColor" stroke-width="1.7"/>',
    '<rect x="9.4" y="9.4" width="12.2" height="12.2" rx="3.4" fill="currentColor"/>',
    "</svg>",
  ].join("");
}

const MARK = markSvg("brand-lockup__mark");

/**
 * The mark and the wordmark, as one inline-flex lockup. "Breno" is capitalised:
 * the name is a proper noun, `SITE.name` says so, and the lowercase variant the
 * old SVG used was a styling decision that had already drifted between the two
 * wordmarks.
 */
export const BRAND_LOCKUP = `<span class="brand-lockup">${MARK}<span class="brand-lockup__word">Breno</span></span>`;

/** The token the content files carry. */
export const BRAND_TOKEN = "<!--breno:brand-->";

/**
 * The mark on its own, for the closing band's plate.
 *
 * That plate held `/img/mark-white.svg`, which is the *original agency's* mark
 * — a 256-unit glyph of a dozen unrelated paths, inlined in white. It was
 * `alt=""`, so nothing said so, and the page's last image was another company's
 * logo. This is the same two squares the header draws.
 */
export const BRAND_MARK = markSvg("brand-mark");

/** The token the closing band carries instead of that asset. */
export const MARK_TOKEN = "<!--breno:mark-->";

/**
 * The footer's badge, which was also an SVG-text asset
 * (`/img/badge-breno.svg`) whose only real content was its `alt` text. It is a
 * claim, so it is text — selectable, translatable and indexable.
 */
export const BRAND_BADGE = `<span class="brand-badge">Knowledge preservation &amp; portability</span>`;

export const BADGE_TOKEN = "<!--breno:badge-->";

export function inlineBrand(html: string): string {
  return html
    .split(BRAND_TOKEN)
    .join(BRAND_LOCKUP)
    .split(MARK_TOKEN)
    .join(BRAND_MARK)
    .split(BADGE_TOKEN)
    .join(BRAND_BADGE);
}
