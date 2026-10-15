import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { CopyPage, Toc } from "@/components/docs/DocsChrome";
import { allDocs, getDoc, neighbours } from "@/lib/docs/content";
import { renderMarkdown } from "@/lib/docs/markdown";

export const dynamicParams = false;

export function generateStaticParams() {
  return allDocs().map((d) => ({ slug: d.slug.split("/") }));
}

type Props = { params: Promise<{ slug: string[] }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  const doc = getDoc(slug.join("/"));
  if (!doc) return {};
  return { title: doc.title, description: doc.description, alternates: { canonical: `/docs/${doc.slug}` } };
}

/** One documentation page, from content/docs/<section>/<page>.md. */
export default async function DocPage({ params }: Props) {
  const { slug } = await params;
  const doc = getDoc(slug.join("/"));
  if (!doc) notFound();
  const { nodes, headings } = renderMarkdown(doc.body);
  const { prev, next } = neighbours(doc.slug);

  return (
    <div className="dx-article">
      <article className="dx-doc">
        <nav className="dx-crumbs" aria-label="Breadcrumb">
          <a href="/docs">Docs</a>
          <span aria-hidden="true">/</span>
          <span>{doc.sectionTitle}</span>
        </nav>
        <header>
          <h1>{doc.title}</h1>
          <p className="dx-doc__desc">{doc.description}</p>
          <div className="dx-doc__tools">
            <CopyPage markdown={doc.body} title={doc.title} />
            <a className="dx-pill" href={`/contact?topic=other`}>Report a problem with this page</a>
          </div>
        </header>
        <div className="dx-prose">{nodes}</div>
        <nav className="dx-pager" aria-label="Previous and next">
          {prev ? (
            <a href={`/docs/${prev.slug}`} className="dx-pager__prev"><small>Previous</small><b>{prev.title}</b></a>
          ) : <span />}
          {next ? (
            <a href={`/docs/${next.slug}`} className="dx-pager__next"><small>Next</small><b>{next.title}</b></a>
          ) : <span />}
        </nav>
      </article>
      <aside className="dx-aside"><Toc headings={headings} /></aside>
    </div>
  );
}
