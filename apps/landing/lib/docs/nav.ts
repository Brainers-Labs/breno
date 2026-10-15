/**
 * The documentation's table of contents: sections, and the pages in each in
 * reading order. A page's title and description come from the front matter of
 * its file (content/docs/<section>/<page>.md); this file only decides what exists
 * and in what order, so a page that is not listed here is not part of the docs
 * and a listed page without a file fails the build (lib/docs/content.ts).
 *
 * The shape follows the Diátaxis split that good product documentation settles
 * on, so a reader always knows what kind of page they are on:
 *   get-started  learn it by doing
 *   guides       how to get a particular thing done
 *   concepts     why it works the way it does
 *   api          the interfaces, exactly
 *   reference    facts to look up
 *   admin        running a workspace, and running Breno
 *   security     how data is protected, and your rights over it
 *   help         when something is wrong
 */
export type DocsSection = {
  id: string;
  title: string;
  blurb: string;
  pages: string[];
};

export const NAV: DocsSection[] = [
  {
    id: "get-started",
    title: "Get started",
    blurb: "What Breno is, and your first ten minutes in it.",
    pages: ["introduction", "quickstart", "core-concepts", "glossary"],
  },
  {
    id: "guides",
    title: "Guides",
    blurb: "Step by step: how to get a particular thing done.",
    pages: [
      "capture-knowledge",
      "connect-sources",
      "ask-and-citations",
      "organize-knowledge",
      "notes-and-versions",
      "memory-and-decisions",
      "meeting-minutes",
      "use-your-own-ai-model",
      "export-your-knowledge",
      "import-knowledge",
      "delete-your-data",
    ],
  },
  {
    id: "connect-ai",
    title: "Connect AI tools",
    blurb: "Use what Breno keeps from Claude, ChatGPT, Cursor and your own tools.",
    pages: ["overview", "tokens", "mcp-server", "connect-a-client", "cli"],
  },
  {
    id: "concepts",
    title: "Concepts",
    blurb: "How it works, and why it works that way.",
    pages: [
      "how-answers-are-built",
      "how-access-works",
      "provenance-and-sync",
      "versions-and-trash",
      "memory-graph-and-time-travel",
      "data-flow",
      "known-limits",
    ],
  },
  {
    id: "api",
    title: "API reference",
    blurb: "The REST API: tokens, scopes, operations, errors.",
    pages: [
      "overview",
      "authentication",
      "documents",
      "search-and-ask",
      "export",
      "write",
      "errors",
      "rate-limits",
      "sdks",
    ],
  },
  {
    id: "reference",
    title: "Reference",
    blurb: "Facts to look up: formats, limits, roles, settings.",
    pages: ["export-format", "supported-files-and-limits", "sources", "roles-and-permissions", "settings", "navigation"],
  },
  {
    id: "admin",
    title: "Administration",
    blurb: "Running a workspace, and running Breno yourself.",
    pages: ["team-and-roles", "spaces-and-sensitivity", "audit-log", "billing-and-coins", "workspace-security", "running-breno-yourself", "backups-and-restore"],
  },
  {
    id: "security",
    title: "Security and privacy",
    blurb: "How data is protected, and your rights over it.",
    pages: ["security-overview", "privacy-and-your-data", "data-subject-requests", "report-a-vulnerability", "compliance"],
  },
  {
    id: "help",
    title: "Help",
    blurb: "When something is not working.",
    pages: ["troubleshooting", "faq", "contact"],
  },
];

export const slugOf = (section: string, page: string) => `${section}/${page}`;
