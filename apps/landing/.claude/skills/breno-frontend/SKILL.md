---
name: breno-frontend
description: Use when editing any Breno web surface — apps/landing or apps/web — to touch colour, CSS, marketing copy, or the migrated Astro markup. Covers the only legal colour source, the contrast thresholds, the stylesheet load order and specificity trap, the content-token mechanism, and how to verify a change actually rendered.
---

# Working on a Breno frontend surface

## Colour: one source, and a sweep

`DESIGN.md` is the **only** legal source of colour (AGENTS.md §7). No stock Tailwind palette
classes (`bg-slate-500`, `text-zinc-900`), no new hex literals. Sweep before committing:

```bash
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components   # must print 0
```

The landing's palette is re-pointed rather than renamed, in one `:root` block in
`app/(marketing)/styles/breno.css`. The migrated stylesheet's token names are **actively
misleading** and are kept deliberately: `--blue` holds `#18181b` (zinc) and `--lime` holds
`#fef3c7`. They are referenced 232 and 30 times in files this project did not write, so a rename
is a 262-site change. Re-point them; do not rename them.

### Contrast thresholds are not negotiable

| Token | Value | Legal for |
| --- | --- | --- |
| `--accent-strong` | `#C2410C` | small text — **5.1:1** on the cream canvas |
| `--accent` | `#EA580C` | display sizes only — **3.5:1** on cream |
| `--accent-bright` | `#F97316` | non-text fills only |

Two values for one brand colour because the brand orange does not clear 4.5:1 on cream. Do not
"unify" them.

**Status is conveyed by icon + label, never by hue.** Two documented exceptions: data-viz
palettes and real third-party brand marks.

## The specificity trap

The marketing layout imports, in this order: `bundle.css` → `components.css` → `breno.css`.
So a rule in `breno.css` beats an equal-specificity rule in the other two. But `bundle.css`
qualifies its selectors with `[data-astro-cid-*]` — an attribute selector, worth one class of
specificity. **An override of a migrated rule must carry the same attribute**, or it loses:

```css
/* loses to bundle.css */
.tier__video video { filter: grayscale(1); }
/* wins, at equal specificity and later in the cascade */
.tier--dark .tier__video video[data-astro-cid-lcdefpme] { filter: grayscale(1); }
```

Check the modifier spelling — `tier--dark` (BEM modifier), not `tier__dark` (element). A typo
here fails silently.

## The content-token mechanism

`src/content/{home,nav,footer}.html` are the migrated site's markup, rendered through
`dangerouslySetInnerHTML`, so they cannot mount a React component. They carry tokens instead:

| Token | Resolved by | To |
| --- | --- | --- |
| `<!--breno:brand-->` | `lib/brand.ts` `inlineBrand` | the lockup |
| `<!--breno:mark-->` | `inlineBrand` | the mark alone |
| `<!--breno:badge-->` | `inlineBrand` | the badge |
| `<!--breno:year-->` | `lib/site.ts` `inlineSite` | current year |
| `<!--breno:app-url-->` | `inlineSite` | `APP_URL` |

`readContent` runs `inlineSite(inlineBrand(...))`. Add new site-level facts to `lib/site.ts`,
not to `brand.ts`.

**These files are one long line each.** Edit them with a literal replacement that asserts its
occurrence count — a pattern matching zero times, or twice when it should match once, must abort
rather than half-apply. `scripts/build-breno-content.js` is kept for provenance and **re-running
it reverts hand edits.**

## Editing copy and layout

The landing mirrors the original Astro layout: **class names from the source are load-bearing**,
and only the palette and copy may change. Prefer changing text inside an existing element over
adding or removing elements.

Never call the product a "second brain", an "AI assistant" or a "chatbot". AGENTS.md §1's own
words are "Intelligence Layer" / "Organizational Memory Layer".

## Verify that it rendered — the build passing is not evidence

`npx tsc --noEmit` and `npm run build` prove the code compiles; they say nothing about whether a
gradient is visible or a video is grey. Drive a real browser.

- **Serve on a port the owner's other apps do not own.** `package.json` defaults to **3001**,
  which is taken — `next start -p 3001` fails to bind and an existing site answers, so a
  screenshot silently shows the wrong product. 3131 was verified free. Never kill
  3000/3001/3002/8080.
- Node 24 has a global `WebSocket`, so Chrome can be driven raw over `--remote-debugging-port`
  with no Puppeteer: `Target.createTarget` → `Target.attachToTarget {flatten:true}` (keep the
  `sessionId`) → `Emulation.setDeviceMetricsOverride` → `Page.captureScreenshot`.
- **`captureBeyondViewport: true` does not composite `<video>` or lazy images.** Scroll the
  section into view and shoot the real viewport, or you will draw a false conclusion.
- `Emulation.setEmulatedMedia` sets `prefers-reduced-motion` and `prefers-color-scheme`;
  `--autoplay-policy=no-user-gesture-required` is needed for video to play.

State what you ran and what you did not. "No browser check was run" is worth more than an
implied one.
