import type { MetadataRoute } from "next";

import { allDocs } from "@/lib/docs/content";
import { SITE_URL } from "@/lib/site";

/**
 * Every route this site serves, in the order a visitor would meet them: the
 * home page first, then the pages the header and footer link to.
 *
 * The home page is one document with in-page anchors, so its sections are not
 * separate entries — `/#problem` and `/#trust` resolve to the same URL and
 * listing them would be asking a crawler to index the same page six times.
 *
 * `lastModified` is the build date rather than a per-page date. That is honest
 * for the two pages whose content genuinely changes with the build (the year in
 * the footer, and the changelog, which is edited when work lands), and merely
 * approximate for the legal notices, which carry their own stated revision date
 * in the page itself.
 */
export default function sitemap(): MetadataRoute.Sitemap {
  const lastModified = new Date();

  const routes: { path: string; priority: number; changeFrequency: "weekly" | "monthly" | "yearly" }[] = [
    { path: "/", priority: 1, changeFrequency: "weekly" },
    { path: "/pricing", priority: 0.8, changeFrequency: "monthly" },
    { path: "/products", priority: 0.8, changeFrequency: "monthly" },
    { path: "/solutions", priority: 0.8, changeFrequency: "monthly" },
    { path: "/developers", priority: 0.7, changeFrequency: "monthly" },
    { path: "/docs", priority: 0.8, changeFrequency: "weekly" },
    { path: "/about", priority: 0.7, changeFrequency: "monthly" },
    { path: "/changelog", priority: 0.7, changeFrequency: "weekly" },
    { path: "/contact", priority: 0.6, changeFrequency: "yearly" },
    { path: "/privacy", priority: 0.5, changeFrequency: "yearly" },
    { path: "/terms", priority: 0.5, changeFrequency: "yearly" },
    { path: "/cookies", priority: 0.5, changeFrequency: "yearly" },
  ];

  const docs = allDocs().map((d) => ({ path: `/docs/${d.slug}`, priority: 0.6, changeFrequency: "monthly" as const }));

  return [...routes, ...docs].map((route) => ({
    url: `${SITE_URL}${route.path}`,
    lastModified,
    changeFrequency: route.changeFrequency,
    priority: route.priority,
  }));
}
