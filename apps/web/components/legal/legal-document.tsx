import React from "react";
import Link from "next/link";

// The three legal pages (privacy, terms, cookies) share one layout so they
// cannot drift apart in tone, spacing, or the date they claim.
//
// They are public routes: `middleware.ts` lists them in PUBLIC_ROUTES, because
// a policy that only signed-in users can read is not a policy — the person who
// needs it most is the one deciding whether to sign up.
//
// The wording is written against what the product actually does: the retention
// windows the code enforces, the cookies the BFF really sets, the deployment
// shapes the repository really supports. Text in [BRACKETS] is what only the
// operator can supply. docs/legal/README.md lists those, and records that this
// text has not been reviewed by a lawyer.

const DOCUMENTS = [
  { href: "/privacy", label: "Privacy" },
  { href: "/terms", label: "Terms" },
  { href: "/cookies", label: "Cookies" },
];

export function LegalDocument({
  title,
  summary,
  updated,
  children,
}: {
  title: string;
  summary: string;
  /** ISO date the text was last changed, shown to the reader as-is. */
  updated: string;
  children: React.ReactNode;
}) {
  return (
    <div className="min-h-screen bg-canvas text-primary">
      <header className="border-b border-hairline bg-surface">
        <div className="mx-auto flex max-w-3xl items-center justify-between px-6 py-4">
          <Link href="/" className="text-sm font-extrabold tracking-tight text-primary">
            Breno
          </Link>
          <nav className="flex items-center gap-4 text-[12px] font-medium text-secondary">
            {DOCUMENTS.map((doc) => (
              <Link key={doc.href} href={doc.href} className="hover:text-primary transition">
                {doc.label}
              </Link>
            ))}
          </nav>
        </div>
      </header>

      <main className="mx-auto max-w-3xl px-6 py-12">
        <h1 className="text-2xl font-extrabold tracking-tight text-primary">{title}</h1>
        <p className="mt-3 text-sm leading-relaxed text-secondary">{summary}</p>
        <p className="mt-2 text-[11.5px] text-secondary">Last updated: {updated}</p>

        <div className="mt-10 space-y-8">{children}</div>
      </main>

      <footer className="border-t border-hairline bg-surface">
        <div className="mx-auto flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 px-6 py-6 text-[11.5px] font-medium text-secondary">
          {DOCUMENTS.map((doc) => (
            <Link key={doc.href} href={doc.href} className="hover:text-primary transition">
              {doc.label}
            </Link>
          ))}
          <span className="ml-auto">Breno — your knowledge stays with you.</span>
        </div>
      </footer>
    </div>
  );
}

/** One numbered clause. Numbering is positional, so reordering renumbers. */
export function LegalSection({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3">
      <h2 className="text-base font-bold tracking-tight text-primary">{title}</h2>
      <div className="space-y-3 text-sm leading-relaxed text-secondary">{children}</div>
    </section>
  );
}

export function LegalList({ items }: { items: React.ReactNode[] }) {
  return (
    <ul className="list-disc space-y-2 pl-5">
      {items.map((item, i) => (
        <li key={i}>{item}</li>
      ))}
    </ul>
  );
}

/** A definition-style row pair, used for the cookie table. */
export function LegalTable({
  head,
  rows,
}: {
  head: string[];
  rows: React.ReactNode[][];
}) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-left text-[12px]">
        <thead>
          <tr>
            {head.map((h) => (
              <th
                key={h}
                className="border-b border-hairline pb-2 pr-4 font-semibold text-primary"
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((cell, j) => (
                <td key={j} className="border-b border-hairline py-2 pr-4 align-top">
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
