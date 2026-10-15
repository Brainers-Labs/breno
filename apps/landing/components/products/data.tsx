import React from "react";

import { AskPreview } from "@/components/landing/screens/AskPreview";
import { DecisionsPreview } from "@/components/landing/screens/DecisionsPreview";
import { IngestionPreview } from "@/components/landing/ingestion/IngestionPreview";
import { PortabilityPreview } from "@/components/landing/portability/PortabilityPreview";
import { VersionPreview } from "@/components/landing/versions/VersionPreview";

/**
 * The product pages' content, in one place.
 *
 * Every line is a statement the repository can be held to: the sources are
 * docs/mvp/feature-inventory-and-milestones.md, docs/api/*, the home page's own
 * sections, and the code. Where the product does not yet do something that a
 * reader might assume, the page says so in `note` rather than leaving it out.
 * The screens are the same copies of the app used on the home page, drawn with
 * sample data.
 */
export type ProductSlug = "ask" | "knowledge" | "memory" | "sources" | "connect-ai" | "export";

export interface Product {
  slug: ProductSlug;
  /** The name in menus and cards. */
  name: string;
  /** One line, for the index and the cards that link here. */
  blurb: string;
  title: [string, string];
  lede: string;
  description: string;
  cards: { title: string; text: string }[];
  screen: { title: string; text: string; node: React.ReactNode };
  steps: { title: string; text: string }[];
  note?: { title: string; text: string };
  related: ProductSlug[] | string[];
}

const TOOLS: [string, string][] = [
  ["search", "read"], ["fetch", "read"], ["list_documents", "read"], ["read_document", "read"],
  ["list_sources", "read"], ["ask_knowledge", "ask"], ["export_knowledge", "export"],
  ["capture_note", "write"], ["capture_url", "write"],
];

export const PRODUCTS: Product[] = [
  {
    slug: "ask",
    name: "Ask",
    blurb: "Answers with numbered citations, from your own material.",
    title: ["Answers that cite", "their sources."],
    lede: "Ask in plain language. Breno answers from your own material with numbered citations, and says so when the evidence is not there.",
    description: "Ask Breno a question and get an answer built from your own material, with numbered citations you can open, and a refusal rather than a guess when the evidence is not there.",
    cards: [
      { title: "Built from your material", text: "An answer is assembled from passages retrieved from your own items, and each passage carries its citation." },
      { title: "Checkable", text: "Every citation opens the item it came from, with where it came from: the app, the author, the date and a link to the original." },
      { title: "Honest when it cannot", text: "The system is built to refuse rather than guess. When the evidence is not there, the answer says so." },
    ],
    screen: { title: "See why it answered that", text: "The answer shows how confident it is and which sources it used. Open a source to read the passage it came from.", node: <AskPreview /> },
    steps: [
      { title: "Ask", text: "A question in plain language, in the app, over MCP or through the API." },
      { title: "Retrieve", text: "Breno searches your items with keyword and semantic retrieval, within what you are allowed to read." },
      { title: "Answer", text: "The answer is written from the passages found, with numbered citations." },
      { title: "Check", text: "Open any citation to read the source it points to." },
    ],
    note: { title: "Which model answers", text: "If you add your own Claude, ChatGPT or OpenAI-compatible account under Settings, Ask answers use it first. Embeddings and extraction still use the platform's own models." },
    related: ["memory", "connect-ai", "/developers/api"],
  },
  {
    slug: "knowledge",
    name: "Knowledge",
    blurb: "Items with versions, owners and where each came from.",
    title: ["One place for", "what you keep."],
    lede: "Uploads, notes, links and connected sources become items that keep where they came from, who owns them and every version.",
    description: "Breno keeps uploads, notes, links and connected sources as items with provenance, owners, sensitivity, visibility and a version history.",
    cards: [
      { title: "Every item has a source", text: "Provenance on every item: the app it came from, the author, the dates, and a link back to the original." },
      { title: "Versions you can restore", text: "Every edit to a note keeps the version before it, with who changed it and when. Restoring one keeps the text it replaces." },
      { title: "Yours to organise", text: "Rename, set sensitivity and visibility, including Only me, and group by space. Deleted items wait in trash for 30 days before they can be purged." },
    ],
    screen: { title: "Every version, kept", text: "The Versions tab lists each earlier version with who edited it and when. View one, or restore it.", node: <VersionPreview /> },
    steps: [
      { title: "Bring in", text: "Upload documents, spreadsheets, slides, web pages, audio or scanned PDFs, write a note, capture a link, or connect a source." },
      { title: "Read", text: "Breno extracts and indexes the text, and an item is searchable even when enrichment fails." },
      { title: "Keep", text: "Provenance and versions are recorded as the item arrives and as it changes." },
      { title: "Find", text: "Search, ask, or filter by source, space, type or date." },
    ],
    related: ["sources", "memory", "export"],
  },
  {
    slug: "memory",
    name: "Memory",
    blurb: "Decisions, connections and the graph as it stood on a date.",
    title: ["The decisions,", "not just documents."],
    lede: "Breno records what was decided, by whom, when and why, and proposes connections between people, projects and other entities for you to approve.",
    description: "Breno's memory keeps decisions with their reasons, proposes connections for you to approve, and lets you read the knowledge graph as it stood on a past date.",
    cards: [
      { title: "Decisions with reasons", text: "Each decision keeps who made it, when, what it rested on and what else was considered, linked to the meeting or document it came from." },
      { title: "Connections you approve", text: "Breno proposes relationships and possible duplicate entities. Nothing changes in your knowledge graph until you approve it." },
      { title: "As it stood on a date", text: "Read the graph as of a past date to see which relationships were known then." },
    ],
    screen: { title: "The record of why", text: "Decisions are listed with their status, active, superseded or replaced, so a new decision does not erase the one it replaced.", node: <DecisionsPreview /> },
    steps: [
      { title: "Capture", text: "Decisions come out of your meetings, with the summary and action items." },
      { title: "Link", text: "Each decision links to the item it came from." },
      { title: "Review", text: "Proposed connections wait for your approval." },
      { title: "Look back", text: "Move the date to see the graph as it was." },
    ],
    note: { title: "What is not there yet", text: "You cannot record a decision directly from the interface yet, and Breno does not extract them automatically from architecture decision records. Today they come from meetings." },
    related: ["ask", "knowledge"],
  },
  {
    slug: "sources",
    name: "Sources",
    blurb: "Connect the tools your knowledge lives in.",
    title: ["Capture from", "every tool."],
    lede: "Connect the tools where your knowledge lives. Breno keeps what changes and shows where every piece came from.",
    description: "Connect Slack, Google Drive, Gmail, Notion, GitHub, Jira and Linear to Breno, and keep what changes in them, with provenance, as items.",
    cards: [
      { title: "Seven bring knowledge in", text: "Slack, Google Drive, Gmail, Notion, GitHub, Jira and Linear sync their content into Breno today." },
      { title: "The rest connect, and can be requested", text: "The catalog lists 1,035 apps. The others can be connected but do not yet bring knowledge in, and you can ask for one." },
      { title: "Changes follow", text: "An edit at the source updates the same item and adds a version. A deletion at the source moves the item to trash, never straight to gone." },
    ],
    screen: { title: "Source, knowledge, answer", text: "Sources sync into Knowledge, and answers cite them. Each item shows where it came from, with a link to the original.", node: <IngestionPreview /> },
    steps: [
      { title: "Connect", text: "Pick an app and authorise it. Reconnecting reuses the same connection." },
      { title: "Sync", text: "Syncs run on a durable, fair queue with a request budget per provider." },
      { title: "Keep provenance", text: "Each item records its source, author, dates and a link to the original." },
      { title: "Reconcile", text: "Deletions at the source reach Breno only when the listing was complete." },
    ],
    note: { title: "A target, not a claim", text: "Breno is built for a thousand connected sources. The load test with a thousand failed its latency budget, so a thousand is where it is aimed, not what it has been shown to do. The About page has the numbers." },
    related: ["knowledge", "/developers/api"],
  },
  {
    slug: "connect-ai",
    name: "Connect AI",
    blurb: "Use your knowledge in your AI tools over MCP.",
    title: ["Your knowledge,", "in your AI tools."],
    lede: "Breno runs an MCP server and a REST API on the same personal tokens, so the AI tools you already use can search, read, ask and capture into what you keep.",
    description: "Use what Breno keeps from any MCP client with a personal token: nine tools, the same access rule as the app, and a REST API on the same token.",
    cards: [
      { title: "One token, two doors", text: "The same token works on the MCP endpoint and on the REST API. You choose its scopes and expiry, and you can revoke it at any time." },
      { title: "Same rules as the app", text: "A token sees only what you can see. No model decides access." },
      { title: "Narrow on purpose", text: "Anything outside the public operations refuses a token, so a leaked token cannot administer your workspace." },
    ],
    screen: {
      title: "Nine tools",
      text: "Search and fetch for plain lookups, ask for answers with citations, export, and capture notes and links.",
      node: (
        <ul className="pp-tools" aria-label="The nine MCP tools and the scope each needs">
          {TOOLS.map(([n, s]) => (<li key={n}>{n}<span>{s}</span></li>))}
        </ul>
      ),
    },
    steps: [
      { title: "Create a token", text: "Settings, then Connect AI. Name it, choose its scopes and expiry, and copy it once." },
      { title: "Add the server", text: "Give your client the server URL and the token as a bearer header." },
      { title: "Use it", text: "Search, fetch, ask, export and capture from inside the tool you already use." },
    ],
    note: { title: "What has been tested", text: "The bearer-token route is the supported one. Adding Breno to Claude.ai or ChatGPT by URL with OAuth is built and tested with scripted clients, but has not yet been exercised against the live services." },
    related: ["/developers/mcp", "/developers/api", "ask"],
  },
  {
    slug: "export",
    name: "Export and import",
    blurb: "Take everything with you, and bring knowledge in.",
    title: ["Take it with you,", "bring it in."],
    lede: "Export everything you can read as Markdown with your original files, or as a bundle another workspace can import. Obsidian, Notion and Markdown come in.",
    description: "Export your knowledge as Markdown, JSONL and original files with a checksum for every member, import it back, and delete what you want gone.",
    cards: [
      { title: "Complete or not at all", text: "Everything you can read is in the archive, in open formats, with a checksum for every file." },
      { title: "It goes both ways", text: "The same archive can be read back in, so a workspace can move between instances. The round trip is a test." },
      { title: "Self-service deletion", text: "Delete an item, or your whole account, from inside the product, with no request to make." },
    ],
    screen: { title: "Export and import, as the app shows them", text: "Export everything or just your own knowledge, take quick downloads, and bring knowledge in from a Breno archive, an Obsidian vault, a Notion export or Markdown.", node: <PortabilityPreview /> },
    steps: [
      { title: "Choose", text: "Your own knowledge, or the whole workspace if you are an owner or admin." },
      { title: "Build", text: "The export runs as a background job and stays available to download for seven days." },
      { title: "Download", text: "One ZIP: bundle.json, Markdown, your original files, memory, decisions, graph and checksums." },
      { title: "Verify", text: "Run sha256sum -c checksums.sha256 against it." },
    ],
    related: ["knowledge", "/developers/export-format"],
  },
];

export const bySlug = (slug: string) => PRODUCTS.find((p) => p.slug === slug);

/** A related entry is either another product's slug or a path on this site. */
export const RELATED_PATHS: Record<string, { name: string; blurb: string; href: string }> = {
  "/developers/api": { name: "REST API", blurb: "Personal tokens, scopes and seventeen operations.", href: "/developers/api" },
  "/developers/mcp": { name: "MCP server", blurb: "The endpoint, the nine tools and what has been tested.", href: "/developers/mcp" },
  "/developers/export-format": { name: "Export format", blurb: "The archive, documented member by member.", href: "/developers/export-format" },
};
