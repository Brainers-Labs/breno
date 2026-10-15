import React from "react";

import { CardFx } from "@/components/landing/CardFx";
import DocPage from "@/components/marketing/doc-page";
import { APP_URL } from "@/lib/site";
import { PRODUCTS, RELATED_PATHS, type Product } from "./data";
import "@/components/landing/screens/screens.css";
import "@/components/marketing/about.css";
import "./products.css";

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

const THEMES = ["dark", "dark", "light", "dark"] as const;

/**
 * One product page from one record (components/products/data.tsx): the shared
 * hero, three cards, the real screen in a wide card, how it works, an optional
 * note about what the product does not yet do, related pages, and a call to
 * action. The same template for every product, so they read as a set.
 */
export function ProductPage({ product }: { product: Product }) {
  const related = (product.related as string[]).map((r) => {
    const p = PRODUCTS.find((x) => x.slug === r);
    return p ? { name: p.name, blurb: p.blurb, href: `/products/${p.slug}` } : RELATED_PATHS[r];
  });

  return (
    <DocPage label="Products" title={product.title} lede={product.lede} wide="full">
      <div className="ab">
        <CardFx />
        <h2 id="does">What it does</h2>
        <div className="ab-grid ab-grid--3">
          {product.cards.map((c, i) => (
            <article className="ab-card" data-theme={i === 2 ? "light" : "dark"} key={c.title}>
              <span className="ab-num">0{i + 1}</span>
              <h3>{c.title}</h3>
              <p>{c.text}</p>
            </article>
          ))}
        </div>

        <section className="pp-screen" data-theme="dark" aria-label={product.screen.title}>
          <div className="pp-screen__copy">
            <span className="ab-tag">The screen</span>
            <h3>{product.screen.title}</h3>
            <p>{product.screen.text}</p>
            <p style={{ fontSize: 13, color: "var(--text-muted)" }}>A copy of the product, drawn with sample data.</p>
          </div>
          <div className="pp-screen__shot"><div className="pp-shot">{product.screen.node}</div></div>
        </section>

        <h2 id="how">How it works</h2>
        <div className="ab-grid ab-grid--4">
          {product.steps.map((s, i) => (
            <article className="ab-card" data-theme={THEMES[i % THEMES.length]} key={s.title}>
              <span className="ab-num">0{i + 1}</span>
              <h3>{s.title}</h3>
              <p>{s.text}</p>
            </article>
          ))}
        </div>

        {product.note ? (
          <div className="pp-note" role="note"><b>{product.note.title}. </b>{product.note.text}</div>
        ) : null}

        <h2 id="next">Keep reading</h2>
        <div className="ab-grid ab-grid--3">
          {related.map((r, i) => (
            <a className="ab-card pp-link" data-theme={i === related.length - 1 ? "light" : "dark"} href={r.href} key={r.href}>
              <h3>{r.name}</h3>
              <p>{r.blurb}</p>
              <span className="pp-more">Open <Arrow /></span>
            </a>
          ))}
        </div>

        <div className="pp-cta" data-theme="dark">
          <div>
            <h3>Try it with your own material</h3>
            <p>Create a workspace, put a few real documents in, and ask it something you already know the answer to.</p>
          </div>
          <div className="pp-cta__actions">
            <a className="pp-btn" href={`${APP_URL}/register`}>Create your account <Arrow /></a>
            <a className="pp-link-out" href="/contact">Contact us</a>
          </div>
        </div>
      </div>
    </DocPage>
  );
}
