import React from "react";

import { CodeBlock } from "@/components/developers/CodeBlock";

/**
 * A small Markdown renderer for the documentation, producing React elements.
 *
 * It exists because the docs are written as plain `.md` files (readable in the
 * repository, copyable as Markdown from the page, and indexed for search), and
 * the site carries no MDX or Markdown dependency. It covers what the docs use
 * and nothing else:
 *
 *   blocks   # to ####, paragraphs, - / * and 1. lists (one nested level),
 *            tables, > quotes, > [!NOTE|TIP|WARNING|IMPORTANT] callouts,
 *            fenced code (```lang title="…"), --- rules, and a ```cards fence
 *            that renders a grid of links from "- [Title](/docs/x): text" lines.
 *   inline   `code`, **bold**, *italic*, [text](href).
 *
 * Everything reaches the page as React text, never as raw HTML, so content
 * cannot inject markup. Links to the same site are plain anchors; external
 * links open in a new tab with rel="noreferrer".
 */

export type Heading = { id: string; text: string; level: 2 | 3 };

export const slugify = (s: string) =>
  s
    .toLowerCase()
    .replace(/`/g, "")
    .replace(/[^a-z0-9\s-]/g, "")
    .trim()
    .replace(/\s+/g, "-")
    .replace(/-+/g, "-");

const CALLOUTS: Record<string, string> = { NOTE: "Note", TIP: "Tip", WARNING: "Warning", IMPORTANT: "Important" };

// ----------------------------------------------------------------- inline
function inline(text: string, keyBase: string): React.ReactNode[] {
  const out: React.ReactNode[] = [];
  const re = /(`[^`]+`)|(\*\*[^*]+\*\*)|(\*[^*\s][^*]*\*)|(\[[^\]]+\]\([^)\s]+\))/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let i = 0;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    const key = `${keyBase}-${i++}`;
    if (m[1]) out.push(<code key={key}>{tok.slice(1, -1)}</code>);
    else if (m[2]) out.push(<strong key={key}>{inline(tok.slice(2, -2), key)}</strong>);
    else if (m[3]) out.push(<em key={key}>{inline(tok.slice(1, -1), key)}</em>);
    else {
      const [, label, href] = /^\[([^\]]+)\]\(([^)\s]+)\)$/.exec(tok)!;
      const external = /^https?:\/\//.test(href);
      out.push(
        <a key={key} href={href} {...(external ? { target: "_blank", rel: "noreferrer" } : {})}>
          {inline(label, key)}
        </a>,
      );
    }
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

// ----------------------------------------------------------------- blocks
type ListItem = { text: string; children?: { ordered: boolean; items: ListItem[] } };

function renderList(ordered: boolean, items: ListItem[], key: string): React.ReactNode {
  const Tag = ordered ? "ol" : "ul";
  return (
    <Tag key={key}>
      {items.map((it, i) => (
        <li key={`${key}-${i}`}>
          {inline(it.text, `${key}-${i}`)}
          {it.children ? renderList(it.children.ordered, it.children.items, `${key}-${i}-c`) : null}
        </li>
      ))}
    </Tag>
  );
}

const isFence = (l: string) => /^```/.test(l.trim());
const isTableSep = (l: string) => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(l);
const cells = (l: string) => l.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((c) => c.trim());

export function renderMarkdown(src: string): { nodes: React.ReactNode[]; headings: Heading[] } {
  const lines = src.replace(/\r\n/g, "\n").split("\n");
  const nodes: React.ReactNode[] = [];
  const headings: Heading[] = [];
  const used = new Map<string, number>();
  let n = 0;
  let i = 0;

  const uniqueId = (text: string) => {
    const base = slugify(text) || "section";
    const c = used.get(base) ?? 0;
    used.set(base, c + 1);
    return c === 0 ? base : `${base}-${c}`;
  };

  while (i < lines.length) {
    const line = lines[i];
    const key = `b${n++}`;

    if (line.trim() === "") { i++; continue; }

    // fenced code
    if (isFence(line)) {
      const info = line.trim().slice(3).trim();
      const lang = info.split(/\s+/)[0] || "";
      const title = /title="([^"]*)"/.exec(info)?.[1];
      const body: string[] = [];
      i++;
      while (i < lines.length && !isFence(lines[i])) body.push(lines[i++]);
      i++; // closing fence
      if (lang === "cards") {
        const cards = body
          .map((l) => /^\s*[-*]\s+\[([^\]]+)\]\(([^)\s]+)\)\s*(?:[:—–-]\s*(.*))?$/.exec(l))
          .filter((m): m is RegExpExecArray => !!m);
        nodes.push(
          <div className="dx-cards" key={key}>
            {cards.map((m, j) => (
              <a className="dx-card" href={m[2]} key={`${key}-${j}`}>
                <b>{m[1]}</b>
                {m[3] ? <span>{m[3]}</span> : null}
              </a>
            ))}
          </div>,
        );
      } else {
        nodes.push(<CodeBlock key={key} code={body.join("\n")} lang={lang || "text"} label={title ?? (lang || "text")} />);
      }
      continue;
    }

    // headings
    const h = /^(#{1,4})\s+(.*?)\s*#*\s*$/.exec(line);
    if (h) {
      const level = h[1].length;
      const text = h[2];
      const id = uniqueId(text);
      if (level === 2 || level === 3) headings.push({ id, text: text.replace(/`/g, ""), level: level as 2 | 3 });
      const Tag = (`h${level}`) as "h1" | "h2" | "h3" | "h4";
      nodes.push(
        <Tag id={id} key={key}>
          {inline(text, key)}
          {level >= 2 ? <a className="dx-anchor" href={`#${id}`} aria-label={`Link to ${text.replace(/`/g, "")}`}>#</a> : null}
        </Tag>,
      );
      i++;
      continue;
    }

    // rule
    if (/^\s*([-*_])\1{2,}\s*$/.test(line)) { nodes.push(<hr key={key} />); i++; continue; }

    // table
    if (line.includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1])) {
      const head = cells(line);
      const rows: string[][] = [];
      i += 2;
      while (i < lines.length && lines[i].trim() !== "" && lines[i].includes("|")) rows.push(cells(lines[i++]));
      nodes.push(
        <div className="dx-table" key={key}>
          <table>
            <thead><tr>{head.map((c, j) => <th key={j}>{inline(c, `${key}h${j}`)}</th>)}</tr></thead>
            <tbody>
              {rows.map((r, ri) => (
                <tr key={ri}>{head.map((_, j) => <td key={j}>{inline(r[j] ?? "", `${key}r${ri}c${j}`)}</td>)}</tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      continue;
    }

    // blockquote / callout
    if (/^\s*>/.test(line)) {
      const body: string[] = [];
      while (i < lines.length && /^\s*>/.test(lines[i])) body.push(lines[i++].replace(/^\s*>\s?/, ""));
      const tag = /^\[!(NOTE|TIP|WARNING|IMPORTANT)\]\s*(.*)$/.exec(body[0] ?? "");
      if (tag) {
        const kind = tag[1];
        const rest = [tag[2], ...body.slice(1)].filter((l, idx) => idx > 0 || l !== "");
        const inner = renderMarkdown(rest.join("\n"));
        nodes.push(
          <aside className={`dx-callout dx-callout--${kind.toLowerCase()}`} key={key} role="note">
            <b className="dx-callout__label">{CALLOUTS[kind]}</b>
            <div>{inner.nodes}</div>
          </aside>,
        );
      } else {
        const inner = renderMarkdown(body.join("\n"));
        nodes.push(<blockquote key={key}>{inner.nodes}</blockquote>);
      }
      continue;
    }

    // lists (one nested level)
    const li = /^(\s*)([-*]|\d+\.)\s+(.*)$/.exec(line);
    if (li) {
      const ordered = /\d/.test(li[2]);
      const baseIndent = li[1].length;
      const items: ListItem[] = [];
      while (i < lines.length) {
        const m = /^(\s*)([-*]|\d+\.)\s+(.*)$/.exec(lines[i]);
        if (!m) {
          // a continuation line of the previous item (indented text)
          if (lines[i].trim() !== "" && /^\s{2,}\S/.test(lines[i]) && items.length) {
            items[items.length - 1].text += " " + lines[i].trim();
            i++;
            continue;
          }
          break;
        }
        const indent = m[1].length;
        if (indent <= baseIndent) {
          if (/\d/.test(m[2]) !== ordered) break;
          items.push({ text: m[3] });
        } else if (items.length) {
          const parent = items[items.length - 1];
          const childOrdered = /\d/.test(m[2]);
          parent.children = parent.children ?? { ordered: childOrdered, items: [] };
          parent.children.items.push({ text: m[3] });
        }
        i++;
      }
      nodes.push(renderList(ordered, items, key));
      continue;
    }

    // paragraph
    const para: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !isFence(lines[i]) &&
      !/^(#{1,4})\s/.test(lines[i]) &&
      !/^\s*>/.test(lines[i]) &&
      !/^(\s*)([-*]|\d+\.)\s+/.test(lines[i]) &&
      !(lines[i].includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1]))
    ) para.push(lines[i++].trim());
    nodes.push(<p key={key}>{inline(para.join(" "), key)}</p>);
  }
  return { nodes, headings };
}
