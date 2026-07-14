# Clients & Platforms — Web, Desktop, Mobile, and the Integration Map (V3/V4)

**Principle:** one brain, many windows. Every client is a thin, fast surface
over the same API + SDK; no client owns state the platform doesn't. We
already ship the foundations that make this cheap: a TypeScript SDK
(`packages/sdk-ts`, H4.2), a stable OpenAPI contract with a drift gate
(H4.1), SSE streaming answers (R3), and an MCP server (H4.5).

## Web (exists — remains the flagship)

Next.js app: full admin, governance, graph, review queues. V0 adds social
login; V5 adds the public landing. **Google Workspace is web-first** (§below)
because Workspace auth and pickers are browser-native.

## Desktop — Mac, Windows, Linux (V3)

- **Stack: Tauri 2** (Rust shell + our existing web frontend). Chosen over
  Electron: ~10MB installers, native menus/tray, auto-update, and the
  system-level access we actually need without shipping a browser.
- **Desktop-only powers:** global hotkey capture ("send this to the brain"),
  tray quick-ask, offline read cache (answers + briefs; writes queue),
  watched folders, and **local Microsoft Office file awareness** (§below).
- Distribution: signed DMG (Apple Developer cert — same $99 program as
  Sign-in-with-Apple, one decision), MSIX/exe + Windows code-signing cert,
  AppImage/deb for Linux.

## Mobile — iOS & Android (V3)

- **Stack: React Native (Expo)** — reuses the TS SDK and team skills; native
  share-sheet is the killer integration.
- **Capture-first, not admin:** share-to-brain from any app, voice capture
  (memo → transcript → knowledge, with review), ask with citations, decision
  queue + approval notifications (approve a workflow from your pocket —
  the G5 suspension finally meets its best UI), personal memory review.
- Push: FCM (Android) + APNs (iOS). Store review timelines are external
  risk — TestFlight/internal track betas gate GV3, store listing gates GV5.

## The integration map (V4)

Assignment follows where the user already is, per the founder's direction:

| Surface | Integration | How |
|---|---|---|
| **Web** | **Google Workspace** | Extend the live Drive connector org-wide (shared drives), add Docs/Sheets export-aware parsing, Calendar (meetings → MEETING entities), Gmail **deferred** (restricted-scope review; per-user consent model needed) |
| **Desktop** | **Microsoft Office / M365** | Two lanes: (a) local lane — watched folders parse .docx/.xlsx/.pptx we already extract (H0 extractors), zero admin setup, works offline; (b) cloud lane — one Entra app unlocks SharePoint/Teams/OneDrive/Outlook via Graph (API_CREDENTIALS.md) |
| **Any** | **Social/brand knowledge** | LinkedIn company page + YouTube transcripts first (marketing/brand memory); X/Twitter only on customer demand (API economics); Instagram/TikTok out of scope until a buyer asks |
| **Agents** | **MCP both directions** | Ours: Brainers as an MCP tool inside Claude/other agents (ships today). Theirs: coworkers consuming external MCP tools under governance — V4 stretch |

**Connector honesty rule carries over:** a surface appears connectable only
when its client is real and live-proven (the #55–#59 lesson).

## What each platform must NOT do

No client-side knowledge stores that bypass spaces/labels; no offline cache
of content the user couldn't read online (cache respects the predicate); no
platform-exclusive features that fork the trust model. If a capability can't
enforce ADR-010 + labels, it doesn't ship on that platform.

## Order of battle

1. Desktop first (V3a): highest leverage for the org buyer, no store
   gatekeepers, reuses the web bundle nearly whole.
2. Mobile second (V3b): capture + approvals only in v1; parity is a
   non-goal.
3. Workspace/M365 depth (V4) after clients exist to display them.
