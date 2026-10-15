import type { Metadata } from "next";

import { CardFx } from "@/components/landing/CardFx";
import DocPage from "@/components/marketing/doc-page";
import { PRODUCTS } from "@/components/products/data";
import "@/components/marketing/about.css";
import "@/components/products/products.css";

export const metadata: Metadata = {
  title: "Products",
  description:
    "What Breno does: Ask, Knowledge, Memory, Sources, Connect AI, and Export and import. One memory for what an organization keeps, with the source attached.",
};

/** `/products`: the six products, each linking to its own page. */
export default function ProductsPage() {
  return (
    <DocPage
      label="Products"
      title={["One memory,", "six ways in."]}
      lede="Capture it, keep it, connect it, ask it, use it from your AI tools, and take it with you. Each is a real part of the product."
      wide="full"
    >
      <div className="ab">
        <CardFx />
        <div className="ab-grid ab-grid--3" style={{ marginTop: 0 }}>
          {PRODUCTS.map((p, i) => (
            <a className="ab-card pp-link" data-theme={i % 3 === 2 ? "light" : "dark"} href={`/products/${p.slug}`} key={p.slug}>
              <span className="ab-num">0{i + 1}</span>
              <h3>{p.name}</h3>
              <p>{p.blurb}</p>
              <span className="pp-more">Learn more</span>
            </a>
          ))}
        </div>
      </div>
    </DocPage>
  );
}
