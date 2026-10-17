import Link from "next/link";
import type { ReactNode } from "react";

import "./doc.css";
import ScrollTables from "./scroll-tables";

/**
 * The shell every long-form page uses — `/privacy`, `/terms`, `/cookies`,
 * `/about`, `/pricing`, `/contact`, `/changelog`.
 *
 * It exists so those pages share one measure, one heading rhythm and one
 * contents list, and so the decision about *where* the list sits was made once.
 * It is also, deliberately, self-contained: `.container`, `.label` and `.prose`
 * in the migrated stylesheet are all qualified with `data-astro-cid-*`, so none
 * of them matches an element in a file this project wrote. The `.doc__*` family
 * in `breno.css` is the unscoped equivalent, and this component is its only
 * consumer.
 *
 * The contents list is built from `sections`, which each page supplies as
 * `{ id, title }` pairs matching the `id`s on its own headings. That pairing is
 * by hand and can therefore drift — an entry whose `id` does not exist on the
 * page is a link to nowhere, and `DocPage` cannot detect that on its own. The
 * rule is therefore: the `sections` array and the headings are written together,
 * from the same list, and anything added to one is added to the other in the
 * same edit.
 */
export type DocSection = { id: string; title: string };

export default function DocPage({
  label,
  title,
  lede,
  updated,
  reviewed,
  sections,
  wide,
  children,
}: {
  /** The eyebrow above the title. Sentence case, never an acronym. */
  label: string;
  /**
   * One line, or two (an array of two lines). Never more: every page title is
   * at most two lines at every width, set at one size and weight, so a long title
   * is written as two short lines (about 22 characters each, the most a phone
   * holds at that size) rather than shrunk or swapped for a shorter phone title.
   */
  title: string | [string, string];
  /** One paragraph under the title. Optional — a changelog does not need one. */
  lede?: string;
  /** Human-readable, e.g. "10 October 2026". Rendered, never inferred. */
  updated?: string;
  /**
   * Set on documents that make a compliance claim, where the date the reader
   * can see is the date they are entitled to rely on. Rendered as a line of its
   * own under the body rather than folded in with `updated`, because for a
   * policy "when did this change" and "when was this last checked against the
   * law" are different questions with different answers.
   */
  reviewed?: string;
  /** Three or more entries justify a list; fewer do not. */
  sections?: DocSection[];
  /**
   * Widens the column for a page whose body is cards or a wide table. "full"
   * lets it run the whole width of the page, for a page made of rows of cards.
   */
  wide?: boolean | "full";
  children: ReactNode;
}) {
  const showToc = sections !== undefined && sections.length >= 3;

  return (
    <article className="doc">
      <div className="doc__wrap">
        <div className="doc__hero" data-theme="dark">
          <header className="doc__head">
            <p className="doc__label">{label}</p>
            <h1 className="doc__title" aria-label={Array.isArray(title) ? title.join(" ") : title}>
              {(Array.isArray(title) ? title : [title]).map((line) => (
                <span className="doc__title-line" key={line} aria-hidden="true">{line}</span>
              ))}
            </h1>
            {lede ? <p className="doc__lede">{lede}</p> : null}
            {updated ? <p className="doc__meta">Last updated {updated}</p> : null}
          </header>
        </div>

        {/* The two-column track list belongs to the page only when a contents
            list is there to sit in the first column. Without this modifier a
            page that passes no `sections` still gets the 14rem track, and its
            whole body is laid out in it — a 224px column of prose. That is a
            layout bug that reads as a content problem, so it is fixed
            structurally rather than by remembering to pass `sections`. */}
        <div className={showToc ? "doc__inner" : "doc__inner doc__inner--solo"}>
          {showToc ? (
            <nav className="doc__toc" aria-label="On this page">
              <p className="doc__toc-title">On this page</p>
              <ol>
                {sections.map((s) => (
                  <li key={s.id}>
                    <a href={`#${s.id}`}>{s.title}</a>
                  </li>
                ))}
              </ol>
            </nav>
          ) : null}
          <div
            className={
              wide === "full"
                ? "doc__body doc__body--wide doc__body--full"
                : wide
                  ? "doc__body doc__body--wide"
                  : "doc__body"
            }
          >
            <ScrollTables />
            {children}
            {reviewed ? <p className="doc__reviewed">{reviewed}</p> : null}
          </div>
        </div>

        <p className="doc__back">
          <Link href="/">Back to the home page</Link>
        </p>
      </div>
    </article>
  );
}
