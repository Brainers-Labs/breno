import type { Metadata } from "next";

import { CodeBlock } from "@/components/developers/CodeBlock";
import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import "@/components/developers/dev.css";

export const metadata: Metadata = {
  title: "Export format",
  description:
    "The archive Breno writes and reads: layout, file naming, the bundle.json manifest, and how to verify checksums. Markdown, JSONL and original files, with no proprietary container.",
};

const SECTIONS: DocSection[] = [
  { id: "rules", title: "Two rules" },
  { id: "layout", title: "Archive layout" },
  { id: "naming", title: "File naming" },
  { id: "bundle", title: "bundle.json" },
  { id: "verify", title: "Verifying an export" },
];

/**
 * `/developers/export-format`: the summary of docs/api/export-format.md, the
 * contract the writer is tested against. The repository file is the source; this
 * page carries the parts a reader needs to open an export without Breno, and says
 * where the rest is.
 */
export default function ExportFormatPage() {
  return (
    <DocPage
      label="Developers"
      title={["The export", "format."]}
      lede="The archive Breno produces and accepts. Markdown and JSONL, your original files byte for byte, and a checksum for every member, readable without a Breno account."
      sections={SECTIONS}
      wide
    >
      <h2 id="rules">Two rules</h2>
      <ol>
        <li>
          <strong>An export is complete or it is not an export.</strong> Everything the caller can
          read is in the archive, in an open format, with no proprietary container.
        </li>
        <li>
          <strong>The read rule applies.</strong> The archive contains exactly what the requesting
          caller may read, no more. The rule is the one retrieval uses; export does not re-implement
          it.
        </li>
      </ol>

      <h2 id="layout">Archive layout</h2>
      <CodeBlock
        lang="text"
        label="breno-export-<workspace-slug>-<yyyymmdd-hhmm>.zip"
        code={`├── bundle.json                      # manifest + all structured item data
├── markdown/<slug>--<id8>.md        # one file per item; front matter + body
├── files/<id>/<original_filename>   # original uploads, byte-exact
├── memory/records.jsonl             # one JSON object per line
├── decisions/decisions.jsonl
├── graph/entities.jsonl
├── graph/relationships.jsonl
├── account.json                     # only on a "download my data" export
└── checksums.sha256                 # sha256 of every file above`}
      />
      <p>
        <code>memory/</code>, <code>decisions/</code> and <code>graph/</code> are always present,
        even when empty: an empty JSONL file means there were none, which is different from an
        export that does not do that. <code>account.json</code> is the one member that is absent when
        it does not apply. It appears only on a personal &ldquo;download my data&rdquo; export, holds
        only the requester&rsquo;s own data, and is never present on a workspace export.
      </p>
      <p>
        ZIP members are addressed by name, so a reader must not depend on their order. The writer
        streams the bulk content first, then the four JSONL files, then <code>bundle.json</code>,
        then <code>checksums.sha256</code>, so an export is produced in one pass without holding the
        archive in memory.
      </p>

      <h2 id="naming">File naming</h2>
      <ul>
        <li>
          <code>&lt;slug&gt;</code> is the item title, lower-cased, with runs of non-alphanumeric
          characters collapsed to <code>-</code> and truncated to 60 characters (<code>untitled</code>{" "}
          if nothing is left).
        </li>
        <li>
          <code>&lt;id8&gt;</code> is the first 8 characters of the item&rsquo;s UUID. It is what
          makes the name collision-free, and a reader can recover the item id from the filename.
        </li>
        <li>
          <code>files/&lt;id&gt;/&lt;original_filename&gt;</code> keeps the id as the directory, so two
          items with the same original filename cannot collide.
        </li>
      </ul>

      <h2 id="bundle">bundle.json</h2>
      <p>
        The manifest. <code>schema</code> is the version discriminator: <code>breno.export/v2</code>.
        Each item carries its metadata, provenance and version history:
      </p>
      <CodeBlock
        lang="jsonc"
        code={`{
  "schema": "breno.export/v2",
  "exported_at": "2026-10-09T07:49:00Z",
  "scope": "personal",              // "personal" | "workspace"
  "items": [
    {
      "id": "…", "title": "…",
      "source_type": "upload",       // upload | url | connector | note | …
      "visibility": "private",       // private | shared | workspace
      "sensitivity": "internal",     // public | internal | confidential | restricted
      "tags": ["…"], "collections": ["…"],
      "provenance": { "provider": "github", "url": "…", "author": "…", "external_id": "…" },
      "text_path": "markdown/…--…md",
      "file_path": "files/…/…",      // "" when there was no original file
      "sha256_text": "…",
      "versions": [ { "version": 2, "text_path": "markdown/…--…v2.md" } ]
    }
  ],
  "files": [ { "path": "…", "sha256": "…", "bytes": 1234 } ]
}`}
      />
      <p>
        <code>text_path</code> is the item&rsquo;s current full text, and the Markdown body is that
        text. Older versions are additional Markdown files named{" "}
        <code>&lt;slug&gt;--&lt;id8&gt;.v&lt;version&gt;.md</code>. The full field list, the Markdown
        front matter and the JSONL record shapes are in <code>docs/api/export-format.md</code> in the
        repository.
      </p>

      <h2 id="verify">Verifying an export</h2>
      <p>
        <code>checksums.sha256</code> is in the format <code>sha256sum</code> writes, with paths
        relative to the archive root. It lists every entry except itself, sorted by path, so two
        exports of the same content produce the same file. <code>bundle.json</code> is listed like any
        other member.
      </p>
      <CodeBlock lang="bash" code={`unzip breno-export-*.zip -d export && cd export && sha256sum -c checksums.sha256`} />
      <p>
        An importer must verify the checksums before ingesting and reject the archive, naming the
        first mismatched path. Breno&rsquo;s import reads this archive, and also an Obsidian or plain
        Markdown vault and a Notion export, auto-detecting which it was given.
      </p>
    </DocPage>
  );
}
