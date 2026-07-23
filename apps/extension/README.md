# Arvix — Augmented Browsing extension

Chrome MV3 extension for "Augmented Browsing" (PE audit items 5–6): while you
browse, it checks whether the current page relates to anything already in
your Arvix library and shows a small dismissible banner linking to it.

## Status: built, gated off by default

This ships the real implementation, not a stub — but the backend
(`POST /api/v1/browsing/match`, `apps/api/internal/interfaces/http/browsing_handler.go`)
is gated behind the `augmented_browsing` feature flag, which defaults **off**
for every organization until a privacy policy is published. Until that flag
is explicitly enabled for an org, every request 403s and the extension does
nothing beyond that — this is a deliberate, tracked go/no-go, not an
oversight.

## Privacy

No page content is ever persisted server-side. The visible-text excerpt
`content.js` reads is sent once, embedded in-request by the backend, and
discarded — only match results (a document id, title, and score) return.
The extension never reads pages on the Arvix app's own origin (it compares
`window.location.origin` against your configured Arvix URL and skips
matching there).

## Local install (unpacked, for testing)

1. `chrome://extensions` → enable Developer Mode → **Load unpacked** → select
   this `apps/extension/` directory.
2. Click the extension icon → paste your Arvix deployment URL and an access
   token from **Settings → API & MCP** (`/ai-access` in the app) → Save.
3. Browse normally. If your organization has `augmented_browsing` enabled,
   a banner appears bottom-right on pages that match something in your
   library.

## Auth

Uses the same long-lived `sirmx_mcp_*` token model as connecting an external
MCP client (Claude Desktop, an IDE) — not your Arvix password. The backend
route sits outside the normal session-JWT middleware, verified the same way
`/api/v1/mcp/external` already is (`RequireExtensionToken`,
`NewMCPBrowsingVerifier` in `browsing_handler.go`), reusing the existing,
already-tested token verification rather than a second implementation.

## Not done in this pass

- No packaging/publishing to the Chrome Web Store — this is a local-install
  build for now.
- No icons declared (Chrome shows its default icon) — cosmetic, add when the
  feature actually ships to real users.
- Firefox/other browsers: not built, same as the roadmap's original
  Chrome-first scoping for the extension.
