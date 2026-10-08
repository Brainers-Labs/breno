import { statSync, readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * The marketing pages are the original site's markup, carried across element
 * for element and rewritten by `scripts/build-breno-content.js`. Keeping it as
 * HTML rather than a wall of JSX is what makes the layout provably identical
 * to the source: nothing was retyped, so nothing can drift.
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

  const html = readFileSync(file, "utf8");
  cache.set(name, { modified, html });
  return html;
}
