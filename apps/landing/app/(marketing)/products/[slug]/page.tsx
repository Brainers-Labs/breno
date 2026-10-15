import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { bySlug, PRODUCTS } from "@/components/products/data";
import { ProductPage } from "@/components/products/ProductPage";

/** One page per product, from one record each (components/products/data.tsx). */
export function generateStaticParams() {
  return PRODUCTS.map((p) => ({ slug: p.slug }));
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const { slug } = await params;
  const product = bySlug(slug);
  return product ? { title: product.name, description: product.description } : {};
}

export default async function Page({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const product = bySlug(slug);
  if (!product) notFound();
  return <ProductPage product={product} />;
}
