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
* **10% Accent:** the action colour (ink: black in light mode, near-white in dark) for primary actions and active navigation, plus the single violet accent (`--accent`) for links, focus and emphasis.

### Raw Hex Tokens
* `brand-deep`: `#09090B` (Obsidian, deepest backgrounds; the dark-mode canvas itself is `#0F0F12`)
* `brand-forest`: `#18181B` (Deep Zinc; structural cards, pills, high-contrast anchors)
* `brand-emerald`: alias of `ink` (theme-aware: `#09090B` light, `#FAFAFA` dark; replaces Sunset Flame; prefer `ink`)
* `brand-emerald-hover`: alias of `ink-hover`
* `brand-mint`: alias of `ink-soft` (secondary ink: `#52525B` light, `#A1A1AA` dark; replaces the amber indicator)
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

### One source of truth

Colour tokens live in **`packages/design-tokens/tokens.css`**. Edit that file, then run
`node scripts/sync-tokens.mjs`, which copies it to `apps/web/app/tokens.css` and
`apps/landing/app/tokens.css`. `node scripts/sync-tokens.mjs --check` fails if a copy has drifted.
Both apps `@import` / import their copy first, so the product and the marketing site share one
palette. Do not edit the copies, and do not define colour variables anywhere else.

`node scripts/check-colors.mjs` is a ratchet on hard-coded hex: it fails if any file gains a hex
literal beyond `scripts/color-baseline.json`. The baseline records the literals that predate the
rule; lower it with `--update` when you remove some.

### The one accent

Deep violet. Light `#6D28D9` (6.8:1 on the canvas), dark `#A78BFA` (7.0:1). It is for links,
focus rings, selection, form focus and emphasis, and it is the only hue allowed on text or
controls. It replaces the retired orange and the landing's former blue.

The warm/violet **aurora** (`--aurora-warm`, `--aurora-violet`, `--border-aurora`,
`--gradient-headline`) is atmosphere: glows, panel edges, gradient borders. Never use it behind
small text. The headline gradient (`#C2410C` → `#983472` → `#6D28D9`) is the one place the
aurora is a text fill, and every stop clears 4.5:1; it is limited to a single line of a headline.

Three **ribbon colours** (`--ribbon-warm` `#EA580C`, `--ribbon-pink` `#E4468F`, `--ribbon-violet` `#8B5CF6`) and the
gradients built from them (`--gradient-bar`, `--gradient-bar-v`, `--gradient-ribbon`, `--gradient-tile-a|b|c`)
are decorative graphics only: the rule that opens a section, the scrollbar thumb, the hero ribbon, the generated art
tiles. They are never a text fill and never sit behind text, so they carry no contrast ratio; they are the same
in light and dark.

The moving silk on `/solutions` and `/pricing` (canvas, read from the tokens) also uses the footer water's softer hues:
`--ribbon-amber`, `--ribbon-sun`, `--ribbon-peach`, `--ribbon-rose`, `--ribbon-lilac`, `--ribbon-lavender` and
`--ribbon-sky`. They are only ever drawn translucent and blended, so no two edges contrast.

### Semantic colours (an exception to "never by hue")

`--success`, `--warning`, `--danger` with `-soft` and `-border` tints. They **reinforce** an
icon + label, they never replace it (see §4). Every text/tint pair is at least 6:1.

### Measured contrast (WCAG 2.1)

| Pair | Ratio | Needs |
|---|---|---|
| primary text on canvas | 19.0 | 4.5 |
| secondary text on canvas | 7.4 | 4.5 |
| muted text on canvas | 4.6 | 4.5 |
| faint text on canvas | 4.7 | 4.5 |
| accent on canvas (light / dark) | 6.8 / 7.0 | 4.5 |
| white on accent button / ink on dark-accent | 7.1 / 7.3 | 4.5 |
| success / warning / danger text on its tint | 6.8 / 6.8 / 6.1 | 4.5 |
| input border on canvas (light / dark) | 3.2 / 4.5 | 3 |
| chart gradient stops (light) | 5.2 / 6.8 / 7.1 | 3 |
| categorical series 1-8 on white | 5.0 - 7.6 | 3 |

Card and divider hairlines (`--border-default`, about 1.3:1) are decorative and exempt;
anything that identifies an input or control uses `--border-input` (3:1 or better).

### Variables

See `packages/design-tokens/tokens.css`; the names are stable: `--bg-canvas`, `--bg-surface`,
`--bg-surface-subtle`, `--bg-surface-elevated`, `--border-default`, `--border-hover`,
`--border-input`, `--text-primary|secondary|muted|faint|inverted`, `--action-primary[-hover|-text]`,
`--accent[-hover|-soft]`, `--success|warning|danger[-soft|-border]`, `--aurora-warm|violet`,
`--border-aurora`, `--chart-1..3`, `--cat-1..8`, `--gradient-*`.

Tailwind names (apps/web `tailwind.config.ts`): `canvas`, `surface`, `hairline`, `input` (border),
`primary`, `secondary`, `muted`, `faint`, `ink`, `ink-hover`, `ink-soft`, `accent`, `accent-hover`,
`accent-soft`, `success|warning|danger` (+ `-soft`, `-border`). The ink, accent and semantic
colours are channel-based so opacity modifiers work (`bg-ink/10`, `ring-accent/30`). The legacy
`brand-emerald`, `brand-emerald-hover` and `brand-mint` are kept as aliases of `ink`, `ink-hover`
and `ink-soft` (their names no longer describe their colour; prefer the new names).

Surfaces: `.shell-panel` (rounded 20px, 1.5px outline) with `--aurora-top` / `--aurora-bottom`
glows for the sidebar; `.app-backdrop` plus `.app-grid` for the canvas; `.pill-aurora` for badges;
`.auth-*` for the sign-in and sign-up pages.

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

### Status by icon + label, never by hue alone

State is conveyed by **an icon and a label together**, not by colour alone. This is a deliberate
owner decision: a status must stay legible to someone who cannot distinguish the hues, in both
light and dark mode, and in print.

A coloured dot with no icon and no text is not a status indicator.

**Amendment, 2026-10-13:** the restrained semantic tints in §2 may *accompany* the icon and label
(for example a chip or the status icon coloured success, warning or danger) because a wall of
identical black chips is slow to scan. The tint is reinforcement only: remove it and every status
must still read correctly. Never use a semantic colour without its icon and label, and never
introduce a hue outside the tokens.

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
