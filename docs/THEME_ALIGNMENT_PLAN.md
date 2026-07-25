# Theme Alignment Plan — Personal ↔ Enterprise

## Goal

Today the two account editions have inconsistent, unfinished theming:

- **Personal** (`account_type: "personal"` — Library, Meetings, Review, AI Assistant, etc.) has a technically-working dark mode, but it uses a flat monochrome "ink/paper" palette, not the vibrant violet/indigo/sky "Living Graph" identity the Enterprise dashboard already has in dark mode. It also has **no one-click theme toggle** — dark mode is only reachable via Settings → Appearance, buried three clicks deep, which is almost certainly why it reads as "personal only has light mode."
- **Enterprise** (org dashboard, `/admin/*`, `/trust`, etc.) has a real Living Graph dark mode (shipped this session), but its **light mode** is generic Tailwind slate/white with no considered identity — no relation to Personal's already-designed "ink/paper + soft gradient" light aesthetic.

**Target end state:**
1. Personal dark mode uses the exact same Living Graph tokens as Enterprise dark mode (`av-*` palette), including the same gradient/glow treatment where applicable.
2. Personal gets a one-click Sun/Moon theme toggle in its header (`personal-topbar.tsx`), matching Enterprise's `header.tsx`.
3. Enterprise light mode is retired in favor of Personal's ink/paper palette, with the shared `.app-backdrop` soft violet/blue gradient made *visible* — card surfaces become subtly translucent instead of opaque white, so the gradient actually shows through (per explicit direction: "soft light gradients").

**Sequencing:** Phase 1 (Personal dark mode) ships first as its own unit; Phase 2 (Enterprise light mode) follows as a second, independent pass. Do not interleave — each phase should compile, typecheck, and be visually verified on its own before starting the next.

---

## Mechanism (already exists, don't change)

- Tailwind `darkMode: ["class"]` (`tailwind.config.ts`).
- `components/providers/theme-provider.tsx`: reads/writes `localStorage["cb-theme"]`, toggles a `dark`/`light` class on `<html>`. `useTheme()` exposes `{ theme, toggleTheme }`.
- Enterprise's existing toggle (reference implementation): `components/layout/header.tsx` — inline `<button onClick={toggleTheme}>` with `Sun`/`Moon` icons from `lucide-react`.

---

## Phase 1 — Personal Dark Mode → Living Graph

### 1.1 Token mapping (ink/paper dark → av-* dark)

Replace every personal-side `dark:` token below with its Living Graph equivalent. This is a **1:1 mechanical swap** in most cases:

| Old (ink/paper dark) | New (`av-*` Living Graph) | Use |
|---|---|---|
| `dark:bg-ink-900` (#111111) | `dark:bg-av-surface` (#11131A) | Card/panel backgrounds |
| `dark:bg-ink-1000` (#000000) | `dark:bg-av-canvas` (#0A0A0F) | Page canvas background |
| `dark:bg-paper-0` on dark surfaces (inverted usage) | `dark:bg-av-surface-2` (#1B1E29) | Elevated/nested surfaces |
| `dark:border-ink-700` / `dark:border-ink-500` | `dark:border-white/[0.08]` (matches `av-line` #22252F usage elsewhere) | Card/divider borders |
| `dark:text-paper-0` (#FFFFFF) | `dark:text-white` | Primary text |
| `dark:text-ink-300` / `dark:text-ink-500` | `dark:text-av-mist` (#A6ADBB) | Secondary text |
| `dark:text-ink-700` | `dark:text-av-faint` (#6B7180) | Tertiary/muted text |
| Any flat dark accent (buttons, active nav state, links) | Use `electric-gradient` (`linear-gradient(135deg, #8A5CF6, #6366F1 50%, #3D9BFF)`) or solid `dark:text-electric` / `dark:bg-electric/15` for chips | Brand accent moments — **use sparingly**, per the "Rare Gradient Rule" already established for Enterprise (one hero gradient moment per view, not on every element) |
| Any hardcoded `dark:bg-slate-900`, `dark:border-neutral-800` (Meetings/Capture use plain Tailwind grays, not even the ink ramp) | Same av-* mapping as above | Bring these fully into the ink/paper system first if not already, then apply this table |

Reference the existing DESIGN.md (`apps/web/DESIGN.md`) for the full token rationale and the "Glass-First Rule" (hybrid glass + soft shadow elevation) — apply the same elevation treatment (`dark:backdrop-blur-xl`, `dark:shadow-[0_1px_2px_rgba(0,0,0,0.24),0_1px_3px_rgba(0,0,0,0.32)]`) to personal cards that Enterprise's `components/ui/card.tsx` already uses, rather than reinventing a shadow scale.

**Do not touch light-mode classes in this phase** — Personal's light mode (`bg-paper-0`, `border-ink-150`, `text-ink-1000`/`text-ink-500`) is the reference for Phase 2 and stays as-is.

### 1.2 Files to retheme (dark: variants only)

In descending order of user-visible impact:

1. `apps/web/components/layout/personal-topbar.tsx` (19 dark: instances) — also gets the toggle, see §1.3
2. `apps/web/components/layout/personal-rail.tsx` (14 instances) — nav rail, mirror `sidebar.tsx`'s active-state treatment (left accent bar in `av-electric`, `bg-electric/15` active pill)
3. `apps/web/app/(dashboard)/library/page.tsx` (31 instances)
4. `apps/web/app/(dashboard)/library/[id]/page.tsx` (25 instances)
5. `apps/web/components/layout/settings-modal.tsx` (43 instances — largest file, includes the Appearance pane itself)
6. `apps/web/components/cards/add-content-modal.tsx` (21 instances)
7. `apps/web/app/(dashboard)/meetings/page.tsx` (16 instances — currently plain slate/neutral, needs full conversion, not just remapping)
8. `apps/web/app/(dashboard)/review/page.tsx` (12 instances)
9. `apps/web/app/library/shared/[token]/page.tsx` (7 instances)
10. `apps/web/components/library/collections-bar.tsx` (4 instances)
11. `apps/web/components/pwa/splash-screen.tsx` (0 instances today — add dark: support matching `av-canvas`)

Also check `apps/web/app/(dashboard)/capture/page.tsx` if it's still reachable (per `dashboard-layout.tsx`'s own comment, personal accounts use `AddContentModal` instead of a full Capture page — confirm current routing before spending time here; skip if genuinely unreachable for personal accounts).

### 1.3 Add the header toggle to `personal-topbar.tsx`

Port the toggle verbatim from `components/layout/header.tsx` (lines ~61-68 as of this writing):

```tsx
<button
  onClick={toggleTheme}
  aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
  className="h-9 w-9 flex items-center justify-center rounded-full bg-slate-100 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-mist hover:bg-slate-200 dark:hover:bg-white/[0.08] transition-colors duration-150 cursor-pointer"
>
  {theme === "dark" ? <Sun size={15} /> : <Moon size={15} />}
</button>
```

Needs `useTheme` from `@/components/providers/theme-provider` and `Sun`/`Moon` from `lucide-react` imported into `personal-topbar.tsx`. Place it in the same relative position Enterprise uses (next to notifications/before the user menu). Leave the existing Appearance pane in `settings-modal.tsx` in place — having it in both places is fine and expected (Settings should still show the current theme as a setting, it just won't be the *only* way to change it anymore).

---

## Phase 2 — Enterprise Light Mode → Ink/Paper + Visible Gradient

### 2.1 Token mapping (org light → ink/paper light)

| Old (generic Tailwind / semantic tokens) | New (ink/paper) | Use |
|---|---|---|
| `bg-surface` (#FFFFFF, opaque) | `bg-paper-0/80` or `bg-paper-0/70` (translucent — see §2.2) | Card/panel backgrounds |
| `background` (#F8FAFC) | Remove — let `.app-backdrop` (already applied to `<main>` in `dashboard-layout.tsx`) show through instead of a flat override | Page background |
| `border-slate-200`, `border-slate-200/70`, `neutral-border` (#E2E8F0) | `border-ink-150` (#DEDEDE) | Card/divider borders |
| `text-slate-900`, `neutral.DEFAULT` (#0F172A) | `text-ink-1000` (#000000) or `text-ink-900` (#111111) | Primary text |
| `text-slate-500`, `neutral.light` (#64748B) | `text-ink-500` (#6F6F6F) | Secondary text |
| `text-slate-400` | `text-ink-300` (#B5B5B5) | Tertiary/placeholder text |
| `primary` (#2563EB blue), `accent` (#7C3AED purple) as flat brand color | `electric-gradient` sparingly (same "Rare Gradient Rule" as dark mode) for hero CTAs; otherwise `text-electric`/`bg-electric/10` for everyday chips — **do not invent a new light-mode brand color**, reuse the same `av-grad-*`/`electric`/`violet` hues at light-appropriate opacity | Primary buttons, active nav state, links |
| `success`/`warning`/`error`/`info` semantic colors | Keep as-is — these are status colors, not identity colors, and already have reasonable light-mode values. Only adjust if they clash with the new ink-based neutrals. | Badges, alerts |
| Hardcoded light-only utilities: `text-heading`, `text-subheading`, `text-body`, `text-caption`, `card-elevated`, `glass-panel` (`app/globals.css`, currently zero `dark:` support) | Rewrite using ink/paper tokens; add `dark:` companions using the Phase 1 av-* mapping so these utilities work in both modes going forward | Used today in `app/(dashboard)/timeline/page.tsx`, `app/(dashboard)/profile/page.tsx` |

### 2.2 Making the gradient visible (per direction: lighten card backgrounds)

`.app-backdrop` (`app/globals.css:71-76`) already renders the correct light-mode gradient:
```css
.app-backdrop {
  background-color: #F8FAFC;
  background-image:
    radial-gradient(60rem 60rem at 110% -10%, rgba(124, 58, 237, 0.06), transparent 55%),
    radial-gradient(50rem 50rem at -10% 0%, rgba(37, 99, 235, 0.06), transparent 50%);
}
```
It's already applied to `<main>` in `dashboard-layout.tsx` for both shells. The reason it doesn't read as a visible identity today is that `components/ui/card.tsx` and page-level panels sit on top of it fully opaque (`bg-surface` = solid `#FFFFFF`).

Change: `components/ui/card.tsx`'s light-mode `Card` background from `bg-surface` (opaque) to `bg-paper-0/75` (or similar — tune in browser; 70-85% is the likely sweet spot) **plus** `backdrop-blur-md`, so the gradient behind it shows through softly, the same "Glass-First" logic dark mode already uses via `dark:bg-av-surface/90 dark:backdrop-blur-xl`. Consider also strengthening `.app-backdrop`'s light-mode gradient opacity slightly (e.g. 0.06 → 0.09-0.10) once cards are translucent, since a faint gradient behind a now-see-through card may read as too subtle — verify visually, don't guess a number blind.

Sidebar and header should very likely stay closer to opaque (a translucent nav chrome over scrolling content gets messy fast) — translucency is primarily a **card/panel** treatment, not a chrome treatment. Confirm this reads well before extending it further.

### 2.3 Files to retheme (light-mode classes)

Every file already touched in this session's dark-mode rebrand needs its **light-mode** classes revisited using the table above — the dark-mode work already established the file list, this phase is the mirror image of it:

- `components/ui/card.tsx`, `components/ui/badge.tsx`, `components/dashboard/kpi-tile.tsx`, `components/ui/progress-bar.tsx`, `components/ui/severity.ts`
- `components/layout/header.tsx`, `components/layout/sidebar.tsx`, `components/layout/notification-bell.tsx`, `components/layout/org-switcher.tsx`, `components/layout/footer.tsx`
- `components/dashboard/activity-feed.tsx`, `decision-queue.tsx`, `graph-health-panel.tsx`, `analytics-row.tsx`, `ask-brain-panel.tsx`, `dashboard-header.tsx`
- Every page under `app/(dashboard)/admin/*` (audit, usage, settings, api-keys, compliance, plugins, connectors, users, providers, events), plus `app/(dashboard)/governance/page.tsx` and `app/(dashboard)/trust/page.tsx`
- `app/(dashboard)/timeline/page.tsx`, `app/(dashboard)/profile/page.tsx` (currently use the zero-dark: hardcoded utilities called out in §2.1)

---

## Verification (both phases)

- `npx tsc --noEmit` clean after each phase.
- Visual check in **both** light and dark mode for every touched surface (a regression in the untouched mode is the most likely mistake — e.g. Phase 1 accidentally changing a light: class while doing a find-replace on dark: classes).
- Confirm no raw hex/slate/ink values leak into the *other* phase's target system — Phase 1 must not touch Personal light mode; Phase 2 must not touch Enterprise dark mode (already correct from this session's earlier rebrand).
- Spot-check that the "Rare Gradient Rule" holds — grep the diff for `electric-gradient` usage and confirm it's not applied to more than one element per view.
- Confirm the personal header toggle actually flips `<html>` class and persists via `localStorage["cb-theme"]` on reload.

## Out of scope for this plan

- Any change to Personal's *light* mode values (already the Phase 2 source-of-truth, don't touch).
- Any change to Enterprise's *dark* mode values (already correct from this session's rebrand).
- Introducing new brand colors — every mapping above reuses tokens that already exist in `tailwind.config.ts`.
