---
name: Arvix
description: The dark, gradient-lit "Living Graph" identity for Arvix's Intelligence Operating System
colors:
  violet-signal: "#8A5CF6"
  electric-indigo: "#6366F1"
  neon-sky: "#3D9BFF"
  void-canvas: "#0A0A0F"
  graphite-surface: "#11131A"
  graphite-surface-elevated: "#1B1E29"
  hairline: "#22252F"
  paper-white: "#FFFFFF"
  mist-text: "#A6ADBB"
  faint-text: "#6B7180"
  alert-red: "#EF4444"
  amber-signal: "#FBBF24"
  cyan-signal: "#22D3EE"
  emerald-signal: "#34D399"
typography:
  display:
    fontFamily: "Satoshi, var(--font-satoshi), ui-sans-serif, system-ui, sans-serif"
    fontWeight: 700
    letterSpacing: "-0.02em"
    lineHeight: 1.05
  body:
    fontFamily: "Inter, var(--font-inter), ui-sans-serif, system-ui, sans-serif"
    fontWeight: 400
    lineHeight: 1.6
  label:
    fontFamily: "var(--font-geist-mono), ui-monospace, monospace"
    fontSize: "11px"
    fontWeight: 700
    letterSpacing: "0.2em"
  stat:
    fontFamily: "Satoshi, var(--font-satoshi), ui-sans-serif, system-ui, sans-serif"
    fontSize: "28px"
    fontWeight: 800
    lineHeight: 1
rounded:
  sm: "12px"
  md: "16px"
  lg: "20px"
  btn: "14px"
  pill: "9999px"
spacing:
  grid1: "4px"
  grid2: "8px"
  grid3: "12px"
  grid4: "16px"
  grid6: "24px"
  grid8: "32px"
  grid12: "48px"
components:
  button-primary:
    backgroundColor: "{colors.electric-indigo}"
    textColor: "{colors.paper-white}"
    rounded: "{rounded.btn}"
    padding: "10px 20px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.mist-text}"
    rounded: "{rounded.btn}"
    padding: "10px 20px"
  card:
    backgroundColor: "{colors.graphite-surface}"
    textColor: "{colors.paper-white}"
    rounded: "{rounded.lg}"
    padding: "24px"
  badge-critical:
    backgroundColor: "{colors.alert-red}"
    textColor: "{colors.paper-white}"
    rounded: "{rounded.pill}"
  badge-high:
    backgroundColor: "{colors.amber-signal}"
    textColor: "{colors.void-canvas}"
    rounded: "{rounded.pill}"
---

# Design System: Arvix

## Overview

**Creative North Star: "The Living Graph"**

Arvix's dark identity reads as a knowledge graph seen at night: a near-black
void (`void-canvas #0A0A0F`) that everything else emerges from as soft,
directional light — violet, indigo, and sky-blue gradients standing in for
nodes and the connections between them. Nothing is flat-colored decoration;
color exists because something is active, connected, or worth attention.
Panels are glass — translucent, blurred, bordered in a barely-there hairline —
because a knowledge graph is transparent by nature, not opaque like a
traditional dashboard chrome.

This identity already governs the marketing site in full; this pass is its
extension onto the Enterprise Dashboard (`/admin/*`, `/dashboard`), which
today runs a separate, older light-leaning palette (blue/purple/amber
`primary`/`accent`/`success`/`warning`/`error`/`info`). The dashboard is
Operate mode — precise and calm, not performative — so the Living Graph shows
up here in restrained form: the gradient is rare and purposeful (primary
actions, live/active states, brand marks), not washed across every surface.

**Key Characteristics:**
- Near-black canvas, never pure light backgrounds, in this surface.
- Gradient light (violet → indigo → sky) marks what's active or primary —
  used sparingly, not as base color.
- Glass panels (blur + hairline border) as the default surface, with a
  restrained soft shadow added only where the dashboard's data density
  benefits from extra separation (see Elevation & Depth).
- Calm, low-motion interaction — glow and scale shifts are subtle, never
  bouncy or attention-grabbing for their own sake.

## Colors

The palette is restrained: one gradient family carries all "this is active /
primary" meaning, a narrow neutral ramp carries everything else, and a small
status set exists only for severity/outcome signaling.

### Primary
- **Violet Signal** (`#8A5CF6`): the gradient's starting hue. Logomark, primary
  CTAs, the leading edge of any brand gradient.
- **Electric Indigo** (`#6366F1`): the gradient's midpoint and the dashboard's
  single primary action color when a gradient would be too much (buttons,
  active nav state, focus rings).
- **Neon Sky** (`#3D9BFF`): the gradient's cool end. Reserved for the
  gradient itself and rare stand-alone accents (live/connected status dots).

### Neutral
- **Void Canvas** (`#0A0A0F`): base page background.
- **Graphite Surface** (`#11131A`): the default card/panel background.
- **Graphite Surface Elevated** (`#1B1E29`): a second, slightly lighter
  surface step for nested panels or hovered rows.
- **Hairline** (`#22252F` / `rgba(255,255,255,0.08)` as a border): the only
  border treatment — never a heavier or colored border except on hover/focus.
- **Paper White** (`#FFFFFF`): primary text on dark surfaces.
- **Mist Text** (`#A6ADBB`): secondary/body text.
- **Faint Text** (`#6B7180`): tertiary/label text, timestamps, helper copy.

### Status / Severity (new for this pass — the dashboard had no severity
convention before)
- **Alert Red** (`#EF4444`): Critical severity, failed outcomes.
- **Amber Signal** (`#FBBF24`): High severity / warning states.
- **Cyan Signal** (`#22D3EE`): Low severity / informational — cool rather
  than alarming, so "low" reads as calm, not just "less red."
- **Emerald Signal** (`#34D399`): Success / healthy / resolved states.
- Medium severity is Amber Signal rendered at reduced opacity (`amber-signal/60`)
  rather than a new hue — keeps the ramp to four real colors instead of
  inventing a fifth.

### Named Rules
**The Rare Gradient Rule.** The three-stop violet→indigo→sky gradient marks
primary action or brand presence only — never a background wash across a
whole panel. If more than one element per viewport carries the full gradient,
it has stopped meaning "primary."

**The One Ramp Rule.** All neutral surface/text needs come from the six
neutral tokens above. Don't reach for a generic Tailwind slate/gray value
when one of these already covers the case.

## Typography

**Display Font:** Satoshi (`var(--font-satoshi)`, falling back to system
sans)
**Body Font:** Inter (`var(--font-inter)`, falling back to system sans)
**Label/Mono Font:** Geist Mono (`var(--font-geist-mono)`)

**Character:** Satoshi carries confident, tight-tracked headlines; Inter
stays completely neutral for body copy so the gradient and color do the
expressive work, not the type. Geist Mono marks anything numeric-technical —
timestamps, IDs, metric labels — so data reads as data.

### Hierarchy
- **Display** (700, `clamp(1.75rem, 3vw, 2.5rem)`, tracking `-0.02em`,
  line-height 1.05): page/section titles.
- **Title** (600, `1.125rem–1.25rem`, line-height 1.3): card headers, panel
  titles.
- **Body** (400, `0.875rem–1rem`, line-height 1.6): all paragraph and table
  text.
- **Label** (700, `11px`, tracking `0.2em`, uppercase, Geist Mono): eyebrows,
  stat labels, badge text, table column headers.
- **Stat Numeral** (800, `28px`, line-height 1, tabular figures, Satoshi): the
  large value inside a Stat Tile specifically — distinct from Display because
  it sits in a small tile rather than a page header, and tabular-nums keeps a
  row of tiles from jittering as values update.

## Layout

Container rhythm matches the marketing site: `max-w-7xl` with `px-6 lg:px-10`
horizontal padding. Vertical rhythm uses the `grid*` spacing scale
(`grid2`=8px through `grid12`=48px) — panels sit `grid6`(24px) apart, internal
card padding is `grid6`, tight inline groups use `grid2`–`grid3`. Dashboard
grids are data-dense by nature (Operate mode): prefer a responsive
2–4 column stat-tile row and a 12-column panel grid over single-column
stacking once past mobile widths.

## Elevation & Depth

Hybrid, per confirmed direction: the marketing site's glass language (blur +
hairline border, no drop-shadow) stays the default resting state everywhere.
On the dashboard specifically, a soft shadow is added on top of the glass
treatment for primary content panels and on hover — the extra separation
earns its keep on data-dense admin screens where several panels sit edge to
edge, which the mostly-full-bleed marketing sections never have to solve.

### Shadow Vocabulary
- **panel-rest** (`box-shadow: 0 1px 2px rgba(0,0,0,0.24), 0 1px 3px rgba(0,0,0,0.32)`):
  default resting elevation for a dashboard card, on top of its glass fill.
- **panel-hover** (`box-shadow: 0 4px 16px rgba(0,0,0,0.35)`): panels that are
  interactive (clickable rows, hoverable cards) lift slightly on hover.
- **glow-primary** (`box-shadow: 0 0 28px rgba(99,102,241,0.3)`): reserved for
  the primary gradient button/active state — a colored glow, not a neutral
  shadow, consistent with the Rare Gradient Rule.

### Named Rules
**The Glass-First Rule.** Every panel is glass (blur+hairline border) before
it is anything else. Shadow is additive polish for this surface, never a
replacement for the glass base.

## Shapes

Cards and major panels: 20px radius (`rounded-lg` token). Nested/secondary
panels: 16px (`rounded-md`). Small elements (dropdowns, tags, inputs): 12px
(`rounded-sm`). Buttons: 14px (`rounded-btn`) — distinct from card radii so
buttons read as controls, not containers. Badges, pills, and status chips:
fully rounded (`9999px`). No sharp (0px) corners anywhere in this system.

## Components

### Buttons
- **Shape:** 14px radius (`rounded-btn`).
- **Primary:** the three-stop gradient fill (`electric-gradient`), white
  text, `glow-primary` shadow; scales up subtly on hover (`scale-[1.03]`).
- **Ghost/Secondary:** transparent fill, hairline border, mist-text color;
  border brightens and background gains a faint white wash on hover — no
  gradient, reserved for primary only (Rare Gradient Rule).

### Cards / Panels
- **Corner Style:** 20px (`rounded-lg`).
- **Background:** Graphite Surface, glass-filtered (blur, ~4% white overlay).
- **Shadow Strategy:** `panel-rest` at rest, `panel-hover` when interactive —
  see Elevation & Depth.
- **Border:** hairline only, brightens on hover/focus, never thickens.
- **Internal Padding:** `grid6` (24px).

### Badges / Status Chips
- **Style:** fully rounded, colored at ~15% background opacity with
  full-opacity text/icon in the same hue (e.g. `alert-red/15` background,
  `alert-red` text) — never a solid-fill loud chip on this surface.
- **Severity mapping:** Critical → Alert Red, High → Amber Signal, Medium →
  Amber Signal at reduced opacity, Low → Cyan Signal, Success/Resolved →
  Emerald Signal.

### Stat Tiles (signature component)
The dashboard's recurring "KPI tile" — icon chip in a tinted rounded square,
a large numeral in Display type, an optional trend badge (Emerald/Alert
colored, up/down arrow), and a Label-styled caption underneath. This is the
one place a small amount of color-chip decoration is allowed to repeat across
a full row, since the row itself is the composition (a stat strip), not
scattered accents on an otherwise plain page.

### Navigation
- **Style:** icon-led rail items; active item gets a filled Electric Indigo
  chip behind the icon, inactive items stay mist-text on transparent, hover
  gets a faint white wash — same pill-hover language as the marketing navbar.

## Do's and Don'ts

### Do:
- **Do** keep the gradient rare — primary buttons, active/brand marks, and
  the stat-tile trend accents are enough; a page with the gradient in three
  or more places has diluted it.
- **Do** use the severity color mapping consistently everywhere a
  severity/outcome appears (audit outcomes, trust alerts, connector health) —
  one mapping, not a per-page reinvention.
- **Do** pair every shadow with the glass base underneath it (Glass-First
  Rule) — a shadow on a solid opaque card is off-system here.

### Don't:
- **Don't** carry over the legacy light-mode `primary`/`accent`/`success`/
  `warning`/`error`/`info` classes into rebuilt dashboard surfaces — they
  belong to the pre-rebrand system being replaced on this surface.
- **Don't** introduce a new hue outside this palette for a one-off need
  (e.g. a random purple for a single chart) — extend an existing token's
  opacity instead.
- **Don't** use a heavy/dark drop-shadow as the only depth cue — it reads as
  the old system, not this one; glass + hairline border comes first.
