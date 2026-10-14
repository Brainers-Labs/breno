# Breno Design System (design.md)

## 1. System Vision & Architecture
Breno is a neutral organizational and personal intelligence layer. It preserves what matters, retains contextual continuity across tools, and serves actionable intelligence wherever work happens.

> **Terminology Rule:** Never refer to the platform as a "second brain" or an "AI assistant/chatbot." Strictly refer to Breno as an **Intelligence Layer** or **Organizational Memory Layer**.

---

## 2. Core Color System & Tokens

> **Revised 2026-10-13 (owner direction):** the product now matches the landing. Sunset Flame (`#EA580C` and its siblings) is no longer a fill, text or control colour; the accent is near-black (white in dark mode). The warm and violet hues survive **only as glow, border and highlight** (the "aurora"). The previous orange palette is retired.

### Palette Distribution Rule (70 / 20 / 10)
* **70% Neutral:** warm white canvas (`#FAFAF8`) and Surface White (`#FFFFFF`) in light mode; a soft charcoal canvas (`#0F0F12`) layered with `#17171B` / `#1E1E23` / `#26262C` in dark mode (revised 2026-10-13; pure Obsidian `#09090B` was too harsh).
* **20% Structural & Atmosphere:** ink (`#09090B`) for the primary action and structural anchors; the dual-cycle Living Aurora (warm `rgba(234, 88, 12, .22)` and violet `rgba(139, 92, 246, .26)`) for ambience, panel glow and gradient borders.
* **10% Accent:** the action colour itself, black in light mode and near-white in dark mode, used for primary conversion actions, active navigation and focus.

### Raw Hex Tokens
* `brand-deep`: `#09090B` (Obsidian, deepest backgrounds; the dark-mode canvas itself is `#0F0F12`)
* `brand-forest`: `#18181B` (Deep Zinc; structural cards, pills, high-contrast anchors)
* `brand-emerald`: `var(--brand-ink)` (theme-aware ink: `#09090B` light, `#FAFAFA` dark; replaces Sunset Flame)
* `brand-emerald-hover`: `var(--brand-ink-hover)`
* `brand-mint`: `var(--brand-ink-soft)` (secondary ink: `#52525B` light, `#A1A1AA` dark; replaces the amber indicator)
* `brand-soft-mint`: `#F4F4F1` (neutral tint; notification badges, light-mode active fills)
* `brand-lavender`: `#C4B5FD` (soft lavender; used in glow and highlight only)
* `brand-lavender-soft`: `#DDD6FE` (gentle violet highlight)
* `brand-ivory`: `#FFFDF7` (legacy warm cream; the canvas token is now `#FAFAF8`)
* `brand-white`: `#FFFFFF` (surface in light mode; typography in dark mode)
* `brand-graphite`: `#18181B` (primary typography in light mode; secondary dark surface)
* `brand-stone`: `#71717A` (muted typography, disabled states)
* `brand-mist`: `#E4E4E7` (borders, subtle dividers in light mode)

### Typography
* Body: **Inter**. Display and wordmark: **Inter Tight**, bold, tight tracking (`-0.045em` on the wordmark).
* **Scale (revised 2026-10-13, one notch lighter):** `text-xs` 11.5px, `text-sm` 13px, `text-base` 14px, `text-lg` 16px, `text-xl` 18px, `text-2xl` 21px, `text-3xl` 26px, `text-4xl` 30px. Defined in `apps/web/tailwind.config.ts`; hard-coded `text-[Npx]` sizes follow the same steps. Do not set text below 11px.
* **Weights:** `font-medium` 480, `font-semibold` 560, `font-bold` 640 (Inter is a variable font, so these render exactly). Use `font-semibold` for titles and labels and `font-bold` sparingly.

### CSS Variables
The source of truth is `apps/web/app/globals.css`. Summary:

```css
:root {                       /* Light */
  --bg-canvas: #FAFAF8;  --bg-surface: #FFFFFF;  --bg-surface-subtle: #F4F4F1;
  --border-default: rgba(9, 9, 11, .12);  --border-hover: rgba(9, 9, 11, .26);
  --text-primary: #09090B;  --text-secondary: #52525B;  --text-muted: #71717A;
  --action-primary: #09090B;  --action-primary-hover: #27272A;  --action-primary-text: #FFFFFF;
  --brand-ink: #09090B;  --brand-ink-hover: #27272A;  --brand-ink-soft: #52525B;
  --aurora-warm: rgba(234, 88, 12, .22);  --aurora-violet: rgba(139, 92, 246, .26);
  --border-aurora: linear-gradient(120deg, rgba(234,88,12,.5), rgba(245,158,11,.4) 35%, rgba(139,92,246,.55));
}

[data-theme="dark"], .dark {  /* Dark */
  --bg-canvas: #0F0F12;  --bg-surface: #17171B;  --bg-surface-subtle: #1E1E23;  --bg-surface-elevated: #26262C;
  --border-default: rgba(255, 255, 255, .14);  --border-hover: rgba(255, 255, 255, .26);
  --text-primary: #ECECEF;  --text-secondary: #A8A8B2;  --text-muted: #8E8E98;  /* #FAFAFA stays for headings and the primary button */
  --action-primary: #FAFAFA;  --action-primary-hover: #E4E4E7;  --action-primary-text: #09090B;
  --brand-ink: #FAFAFA;  --brand-ink-hover: #E4E4E7;  --brand-ink-soft: #A1A1AA;
  --aurora-warm: rgba(234, 88, 12, .24);  --aurora-violet: rgba(196, 181, 253, .18);
}
```

Surfaces: `.shell-panel` (rounded 20px, 1.5px firm outline) with `--aurora-top` / `--aurora-bottom` glows for the sidebar; `.app-backdrop` plus `.app-grid` (hairline grid fading over the top 440px) for the canvas; `.pill-aurora` for badges.

---

## 3. Motion & Atmosphere Specifications
* **Dual-Aurora Oscillation:** Two counter-phase blurred ambient radials (Amber at 8–9s ease-in-out, Lavender at 8–9s with inverse scale and opacity).
* **Marquee Carousel Edge Dissolve:** CSS horizontal mask `linear-gradient(to right, transparent, black 16%, black 84%, transparent)`.
* **Action Shadows:** Primary buttons use a neutral ink drop shadow; the warm/violet aurora is reserved for glows and gradient borders.

---

## 4. Component & Usage Rules

These rules govern *how* the palette above may be used. The colours themselves are the owner's and are not changed without asking (last changed by the owner on 2026-10-13, see §2).

### Tokens only

Use the tokens declared in `apps/web/tailwind.config.ts` — both the raw `brand-*` set and the theme-aware role tokens (`canvas`, `surface`, `hairline`, `primary`, `secondary`, `action-primary`, `intelligence-accent`, …).

- **No stock Tailwind palette classes.** `bg-slate-500`, `text-red-600`, `border-zinc-200` and their kin are forbidden.
- **No new hex values** outside this document and `globals.css`.

```bash
# must print 0
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components
```

### Status by icon + label, never by hue

State is conveyed by **an icon and a label together**, not by colour alone. This is a deliberate owner decision: a status must stay legible to someone who cannot distinguish the hues, in both light and dark mode, and in print.

A coloured dot with no icon and no text is not a status indicator.

### Documented exceptions

Two cases may use colour as a carrier of meaning:

1. **Categorical data visualisation** — `apps/web/components/charts/distribution-donut.tsx` and `apps/web/components/ui/analysis-card.tsx`, where a series must be distinguishable.
2. **Real third-party brand marks** — logos, where the colour is the mark.

Both are exceptions to the status rule, not a licence to introduce hue elsewhere.

### Layout

The application shell and page structure follow the Cyndra-replica specification:
`apps/web/components/shell/*`, `apps/web/components/page/primitives.tsx`,
`apps/web/components/page/how-it-works.tsx`. See
[`docs/cyndra-reference/README.md`](docs/cyndra-reference/README.md) for the spec and the map
of where Breno-only features belong.
