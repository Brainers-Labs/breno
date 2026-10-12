import { statSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { inlineBrand } from "./brand";
import { inlineSite } from "./site";

/**
 * The marketing pages are the original site's markup, carried across element
 * for element and rewritten by `scripts/build-breno-content.js`. Keeping it as
 * HTML rather than a wall of JSX is what makes the layout provably identical
 * to the source: nothing was retyped, so nothing can drift.
 *
 * Since that migration the files have been edited by hand, so re-running the
 * build script would revert this work. It is kept for provenance, not for
 * use.
 *
 * `inlineBrand` swaps the brand tokens the markup carries for the one lockup
 * defined in `lib/brand.ts` — see that file for why an `<img>` could not do
 * the job. `inlineSite` then resolves the site-level tokens (the current year,
 * and the origin the legal pages are served from), which live in `lib/site.ts`
 * because that module already owns both facts.
 *
 * Read from disk on the server. The read is guarded by the file's modification
 * time rather than cached outright — a plain cache would keep serving the old
 * page after the build script rewrote the file, which is precisely what happens
 * during development and precisely when the change needs to be visible.
 */
type ContentName = "home" | "nav" | "footer";

const cache = new Map<string, { modified: number; html: string }>();

export function readContent(name: ContentName): string {
  const file = join(process.cwd(), "src", "content", `${name}.html`);
  const modified = statSync(file).mtimeMs;

  const cached = cache.get(name);
  if (cached && cached.modified === modified) return cached.html;

  const html = inlineSite(inlineBrand(readFileSync(file, "utf8")));
  cache.set(name, { modified, html });
  return html;
}
