# Breno — Capture & Augmented Browsing Extension

Chrome MV3 extension for **Breno Personal & Enterprise Capture**:
1. **1-Click Web Capture**: Capture the current webpage, article, YouTube video, or podcast directly into your Breno library with custom summary depth (*Concise*, *Detailed*, or *Full-Notes*) and tags.
2. **Snippet & Quote Capture**: Highlight text on any page and save it directly as a quoted Markdown snippet in your personal memory.
3. **Right-Click Context Menus**:
   - Right-click anywhere &rarr; **"Capture Page to Breno"**
   - Highlight text, right-click &rarr; **"Save Selection to Breno Note"**
   - Right-click any hyperlink &rarr; **"Capture Link to Breno"**
4. **Augmented Browsing**: Passively checks if the page you are viewing relates to documents already saved in your Breno library, displaying a non-intrusive floating link banner.

## Local Install (Unpacked, for Testing)

1. Open Chrome and navigate to `chrome://extensions`.
2. Turn on **Developer mode** (top-right toggle).
3. Click **Load unpacked** and select the `/Users/im_adam/Desktop/breno-core/apps/extension` directory.
4. Click the Breno extension puzzle icon:
   - Go to **Settings**.
   - Enter your Breno URL (e.g. `http://localhost:3002` or production URL).
   - Enter an MCP access token from **Settings &rarr; API & MCP** in your Breno web dashboard (`sirmx_mcp_...`).
   - Click **Save & Connect**.
5. Switch to the **Capture** tab on any webpage and click **Capture Page**, or right-click any page/selection to capture immediately.

## Auth & Security

Uses the long-lived `sirmx_mcp_*` token model. Requests hit `POST /api/v1/browsing/capture` authenticated via `RequireExtensionToken`. Pages, links and snippets are sent as JSON; **Save screenshot** sends the visible tab as a multipart PNG to the same endpoint, which saves it into the token's workspace and reads its text with the server's vision provider (the server answers 503 when none is configured). Captures are not gated by the `augmented_browsing` flag; that flag only controls the passive related-items banner (`/browsing/match`). No web session cookies or account passwords are stored in the extension.

