# Breno export format

This document is the contract for the archive Breno produces and accepts. It is
written before the writer that implements it, and the writer is tested against
it — if the two disagree, this document and the code are both wrong until they
agree again.

Two rules govern everything below:

1. **An export is complete or it is not an export.** Everything a caller can
   read is in the archive, in an open format, without a Breno account needed to
   read it. Markdown and JSONL, no proprietary container.
2. **The read rule applies.** The archive contains exactly what the requesting
   caller may read — no more. The rule is `internal/governance/access`
   (`DocReadPredicate` / `Checker`); it is not re-implemented for export.

## 1. Archive layout

```
breno-export-<workspace-slug>-<yyyymmdd-hhmm>.zip
├── bundle.json                      # manifest + all structured item data
├── markdown/<slug>--<id8>.md        # one file per item; front matter + body
├── files/<id>/<original_filename>   # original uploads, byte-exact
├── memory/records.jsonl             # one JSON object per line
├── decisions/decisions.jsonl
├── graph/entities.jsonl
├── graph/relationships.jsonl
├── account.json                     # only on a "download my data" export
└── checksums.sha256                 # sha256 of every file above
```

`memory/`, `decisions/` and `graph/` are always present, even when empty — an
empty JSONL file means "there were none", which is different from "this export
does not do that".

`account.json` is the one member that is *absent* when it does not apply. It
appears only on a `personal` export requested as "download my data"
(`include_account`), and holds the requester's own profile, authentication
events, sessions and notifications — the same payload an administrator DSR
export returns, from the same service. It is never present on a `workspace`
export, and never holds anyone else's data. `bundle.json` records its presence
as `account_path`; when that key is absent, no account data is in the archive.

Directories are never empty in a way that a reader must guess about: every
directory in the list above exists in every archive.

### 1.0 Member order

The layout above is logical, not positional. ZIP members are addressed by
name, so a reader must not depend on the order — but the order the writer
uses is fixed and worth stating, because it is what lets an export stream in a
single pass without ever holding the archive in memory:

1. `markdown/*` and `files/*` — the bulk content;
2. the four JSONL members;
3. `account.json`, when present;
4. `bundle.json`;
5. `checksums.sha256`.

`bundle.json` carries the sha256 of every member, so it cannot precede them;
`checksums.sha256` then covers `bundle.json` itself. This is also why
`files[]` in the manifest lists every member *except* `checksums.sha256` — a
file cannot contain its own hash.

### 1.1 File naming

`markdown/<slug>--<id8>.md`:

- `<slug>` is the item title, lower-cased, with runs of non-alphanumeric
  characters collapsed to `-`, trimmed of leading/trailing `-`, truncated to 60
  characters. A title that slugifies to nothing becomes `untitled`.
- `<id8>` is the first 8 characters of the item's UUID.

The id suffix is not decoration — it is what makes the name collision-free.
Two items may share a title; they cannot share an id. A reader can therefore
recover the item id from the filename alone.

`files/<id>/<original_filename>` keeps the id as the directory so that two
items with the same original filename cannot collide. `<original_filename>` is
the name the uploader used, sanitised (see §5).

## 2. `bundle.json`

The manifest. `schema` is the version discriminator.

```jsonc
{
  "schema": "breno.export/v2",
  "exported_at": "2026-10-09T07:49:00Z",
  "exported_by": { "id": "…", "name": "…", "email": "…" },
  "scope": "personal",              // "personal" | "workspace"
  "workspace": { "id": "…", "name": "…" },

  "items": [
    {
      "id": "…",
      "title": "…",
      "source_type": "upload",       // upload | url | connector | note | …
      "original_filename": "…",      // "" when not derived from a file
      "mime_type": "…",
      "size_bytes": 12345,
      "created_at": "…",
      "updated_at": "…",
      "created_by": { "id": "…", "name": "…" },
      "visibility": "private",       // private | shared | workspace
      "sensitivity": "internal",     // public | internal | confidential | restricted
      "space": { "id": "…", "name": "…" },
      "tags": ["…"],
      "collections": ["…"],
      "provenance": {
        "provider": "github",
        "connection_name": "…",
        "url": "…",
        "author": "…",
        "external_id": "…",
        "source_created_at": "…",
        "source_updated_at": "…"
      },
      "text_path": "markdown/…--…md",
      "file_path": "files/…/…",      // "" when there was no original file
      "sha256_text": "…",
      "sha256_file": "…",            // "" when there was no original file
      "versions": [
        { "version": 2, "created_at": "…", "edited_by": { "id": "…", "name": "…" },
          "text_path": "markdown/…--…v2.md" }
      ]
    }
  ],

  "memory_count": 0,
  "decision_count": 0,
  "entity_count": 0,
  "relationship_count": 0,

  "files": [ { "path": "…", "sha256": "…", "bytes": 1234 } ],

  // Present only when the export carries account data (see §1).
  "account_path": "account.json"
}
```

Notes that the schema alone does not carry:

- **`text_path` is the item's current full text**, and the Markdown file's body
  *is* that text. It is read from the same row the indexing pipeline reads
  (the newest evidence row / stored text), not reassembled from chunks —
  reassembly is lossy and was the defect in v1.
- **`versions`** are older texts. A version's `text_path` points at an
  additional Markdown file in the same directory, named
  `<slug>--<id8>.v<version>.md`. Version 1 is the item's first text and is
  included only when it differs from the current text.
- **`sha256_text`** is the sha256 of the bytes of the `text_path` file (the
  whole file, front matter included). **`sha256_file`** is the sha256 of the
  original upload's bytes. Both are also listed in `checksums.sha256`.
- **`files[]`** lists every file in the archive other than `checksums.sha256`
  itself, with its sha256 and size. A reader verifies the archive by checking
  `files[]` first, then `checksums.sha256` against the actual bytes.
- **Counts** describe the JSONL files. They are the count of lines, so a reader
  can check `wc -l` against the manifest without parsing.

### 2.1 `scope`

| scope | contains | who may request |
|---|---|---|
| `personal` | items **created by the caller** that the caller can still read, plus the caller's own memory records and decisions | any member |
| `workspace` | everything the caller can read, by the shared read rule | admins and owners of the workspace |

`workspace` does **not** widen what the caller may see. An admin without a
confidential grant still receives no confidential items in a workspace export;
another member's private items are never included in either scope. This is the
whole point of routing the queries through `access.DocReadPredicate` rather
than writing an export-shaped permission check.

## 3. Front matter

Every Markdown file opens with a YAML front-matter block, delimited by `---`
lines.

```yaml
---
id: 3f1c…-…                    # the item id
title: "Quarterly review"      # quoted, escaped
created: 2026-01-04T09:00:00Z
updated: 2026-03-02T17:12:00Z
tags: ["planning", "q1"]
source_type: upload
source_url: "https://…"        # "" when absent
author: "…"
visibility: shared
sensitivity: internal
space: "Engineering"
owner: "…"
---
```

Escaping rules, because front matter is the format's one footgun:

- Every scalar is emitted **double-quoted** and escaped for YAML
  (`\` → `\\`, `"` → `\"`, control characters as `\uXXXX`, newlines as `\n`).
  Quoting unconditionally avoids the class of bug where a title that happens to
  be `no`, `123` or `true` round-trips as a boolean or a number.
- Lists are emitted as flow sequences of quoted scalars, `[]` when empty.
- Missing values are emitted as `""`, never omitted. A reader may therefore
  rely on every key being present.
- Dates are RFC 3339 in UTC.

The body follows the closing `---`, separated by exactly one blank line. The
body is byte-for-byte the item's current text.

## 4. JSONL files

One JSON object per line, no trailing newline required, no wrapper array — a
reader can stream them without holding the file in memory, and `wc -l` is the
count.

- `memory/records.jsonl` — memory records the caller can see, including their
  version history. Each record: `{id, key, value, layer, scope, kind, created_at,
  updated_at, created_by{id,name}, versions[]}`. `layer` is one of `working`,
  `long_term`, `organizational`: the layers are read separately, so an import
  that did not know the layer would move every record into one of them.
- `decisions/decisions.jsonl` — `{id, title, status, decided_at, decided_by{id,name},
  rationale, document_ids[]}`.
- `graph/entities.jsonl` — `{id, canonical_name, type, aliases[], confidence,
  document_ids[]}`.
- `graph/relationships.jsonl` — `{id, from_entity_id, to_entity_id, type,
  confidence, valid_from, valid_to, document_ids[]}`.

**Only entities and edges backed by exported items appear.** This is a read-rule
consequence, not an optimisation: an entity whose only evidence is a
confidential document the caller cannot read must not leak through the graph.
`document_ids[]` on every line is how a reader (and the round-trip test)
verifies this — every id in it is present in `items[]`.

## 5. Checksums and integrity

`checksums.sha256` is in the format `sha256sum` writes:

```
<64-hex>  <relative/path>
```

Paths are relative to the archive root and use `/`. The file lists every entry
in the archive except itself, sorted by path, so two exports of the same
content produce the same checksum file.

`bundle.json` is listed too — it is a file in the archive like any other.

An importer **must** verify `checksums.sha256` before ingesting and reject the
archive with a clear error naming the first mismatched path. §5.1 is why.

### 5.1 Sanitisation

`<original_filename>` is sanitised before it is used as a path segment: path
separators, `..`, control characters, and leading dots are removed. The
sanitisation is applied **when writing the archive**, so an archive Breno
produced never contains a path that escapes its own root.

An importer must nevertheless treat every path in an untrusted archive as
hostile — an archive may have been produced by something other than Breno, or
edited after the fact. Verification of the checksum file is the check that the
bytes are the bytes; refusing to resolve a path outside the extraction root is
the check that the *names* are safe. Both are required.

## 6. Compatibility

- **v1** (`{"bundle_version": "1.0", …}`, no `schema` key) is still accepted by
  the importer. It is lossy — it has no files, tags, provenance or versions —
  and importing it produces items with what v1 carried and nothing invented for
  what it did not.
- **v2** is what the writer produces. `schema` is the discriminator; `bundle_version`
  is not written.
- A future v3 adds a key and bumps `schema`. Readers reject a `schema` they do
  not know rather than guessing at it.

## 7. What is deliberately not in an export

Named so that their absence is a decision rather than an oversight:

- **Credentials and tokens** — connections' OAuth tokens, MCP tokens, API
  tokens. An export is knowledge, not the ability to act as the exporter.
- **Other members' private data** — see §2.1.
- **Embeddings** — they are derived, they are model-specific, and they are
  re-computed on import. Exporting them would make the archive larger and no
  more portable.
- **Audit logs** — they belong to the workspace's compliance record, not to a
  user's knowledge. The admin DSR export (`/admin/compliance/users/{id}/export`)
  is the path that carries them.

Account data (§1) is the one exception, and only in the direction that cannot
leak: `account.json` holds the *requester's own* profile, sign-in events,
sessions and notifications, on a `personal` export they asked for themselves. It
is never present on a `workspace` export, and a `personal` export never contains
another person's account data.
