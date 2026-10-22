// Extracts the exact SVG path data for the icons the demo needs, from the
// lucide-react copy installed inside apps/web (the same set the product UI
// renders). Output: breno_demo/icons.json, consumed by breno_demo/icons.py.
// Run: node scripts/extract-icons.mjs

import { readdirSync, writeFileSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
import path from "node:path";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ICONS_DIR = path.resolve(HERE, "../../../apps/web/node_modules/lucide-react/dist/esm/icons");
const OUT = path.resolve(HERE, "../breno_demo/icons.json");

const WANT = [
  // sidebar / shell
  "house", "library", "hash", "brain", "cable", "package-open", "grip",
  "chevron-down", "chevron-up", "chevron-right", "chevron-left", "chevrons-up-down",
  "panel-left", "bell", "moon", "sun", "zap", "menu", "x",
  // home cards / charts
  "arrow-up", "arrow-right", "external-link", "search", "clock", "cloud", "server",
  // capture
  "cloud-upload", "link-2", "type", "mic", "camera", "video", "file-text", "sticky-note",
  "plus", "download", "upload", "rotate-ccw", "triangle-alert", "circle-alert",
  "loader-circle", "circle-check", "calendar", "clipboard-list",
  // memory / graph
  "user", "user-round", "users", "lock", "share-2", "git-merge", "sparkles", "target",
  "layers", "book-open", "book-open-check", "scale", "history", "trending-down",
  "refresh-cw", "undo-2", "info",
  // export / portability
  "file-json", "file-archive", "folder-input", "trash-2", "check", "circle-x",
  // connect ai / sources
  "key-round", "copy", "unplug", "shield-check", "shield-alert", "eye", "gavel",
  "list-checks", "circle", "radio", "message-square", "link", "globe", "thumbs-up",
  "thumbs-down", "coins", "settings", "log-out", "ellipsis", "pencil-line", "infinity",
];

const ALIAS = { history: "rotate-ccw-clock", "file-json": "file-braces", "trash-2": "trash" };

const slugNames = new Set(readdirSync(ICONS_DIR).filter((f) => f.endsWith(".mjs")).map((f) => f.replace(/\.mjs$/, "")));

const out = {};
const missing = [];
for (const name of WANT) {
  const file = ALIAS[name] ?? name;
  if (!slugNames.has(file)) {
    missing.push(name);
    continue;
  }
  const mod = await import(pathToFileURL(path.join(ICONS_DIR, `${file}.mjs`)));
  const data = mod.__iconData;
  if (!data || !Array.isArray(data.node)) {
    missing.push(`${name} (no node data)`);
    continue;
  }
  out[name] = data.node.map(([tag, attrs]) => {
    const clean = { ...attrs };
    delete clean.key;
    return [tag, clean];
  });
}

writeFileSync(OUT, JSON.stringify(out, null, 0));
console.log(`icons.json written: ${Object.keys(out).length} icons`);
if (missing.length) console.log("MISSING:", missing.join(", "));
