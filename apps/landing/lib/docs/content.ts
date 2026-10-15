import "server-only";

import fs from "node:fs";
import path from "node:path";

import { renderMarkdown, slugify } from "./markdown";
import { NAV, slugOf, type DocsSection } from "./nav";

/**
 * Loads the documentation from content/docs/<section>/<page>.md.
 *
 * Every page listed in lib/docs/nav.ts must have a file with a title and a
 * description in its front matter; a missing one throws, so the build fails
 * rather than shipping a link to nothing. Reading happens at build time (the
 * routes are statically generated), so no file system is touched per request.
 */
const DIR = path.join(process.cwd(), "content", "docs");

export type DocMeta = { slug: string; section: string; sectionTitle: string; title: string; description: string };
export type Doc = DocMeta & { body: string };

function parse(file: string, slug: string): { meta: Record<string, string>; body: string } {
  const raw = fs.readFileSync(file, "utf8").replace(/\r\n/g, "\n");
  const m = /^---\n([\s\S]*?)\n---\n?/.exec(raw);
  if (!m) throw new Error(`docs: ${slug} has no front matter`);
  const meta: Record<string, string> = {};
  for (const line of m[1].split("\n")) {
    const kv = /^([a-z]+):\s*(.*)$/.exec(line);
    if (kv) meta[kv[1]] = kv[2].replace(/^["']|["']$/g, "");
  }
  if (!meta.title || !meta.description) throw new Error(`docs: ${slug} needs a title and a description`);
  return { meta, body: raw.slice(m[0].length) };
}

let cache: Doc[] | null = null;

export function allDocs(): Doc[] {
  if (cache) return cache;
  const docs: Doc[] = [];
  for (const section of NAV) {
    for (const page of section.pages) {
      const slug = slugOf(section.id, page);
      const file = path.join(DIR, section.id, `${page}.md`);
      if (!fs.existsSync(file)) throw new Error(`docs: ${slug} is in the navigation but ${file} does not exist`);
      const { meta, body } = parse(file, slug);
      docs.push({ slug, section: section.id, sectionTitle: section.title, title: meta.title, description: meta.description, body });
    }
  }
  cache = docs;
  return docs;
}

export const getDoc = (slug: string) => allDocs().find((d) => d.slug === slug);

export function sectionsWithPages(): (DocsSection & { items: DocMeta[] })[] {
  const docs = allDocs();
  return NAV.map((s) => ({ ...s, items: docs.filter((d) => d.section === s.id) }));
}

/** The page before and after this one in reading order, across sections. */
export function neighbours(slug: string): { prev?: DocMeta; next?: DocMeta } {
  const docs = allDocs();
  const i = docs.findIndex((d) => d.slug === slug);
  return { prev: i > 0 ? docs[i - 1] : undefined, next: i >= 0 && i < docs.length - 1 ? docs[i + 1] : undefined };
}

/** Plain text of a page, for search: headings and prose, without Markdown syntax. */
export function plainText(body: string): string {
  return body
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/^>\s?\[!\w+\]\s*/gm, "")
    .replace(/[*_>|]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

export type SearchEntry = {
  slug: string;
  title: string;
  section: string;
  description: string;
  headings: { id: string; text: string }[];
  text: string;
};

export function searchIndex(): SearchEntry[] {
  return allDocs().map((d) => ({
    slug: d.slug,
    title: d.title,
    section: d.sectionTitle,
    description: d.description,
    headings: renderMarkdown(d.body).headings.map((h) => ({ id: h.id, text: h.text })),
    text: plainText(d.body).slice(0, 6000),
  }));
}

export { slugify };
