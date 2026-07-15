# sirmX Brand & Color Transition — Ink & Paper

**Founder decisions (2026-07-15):** product name **sirmX** (exactly so:
lowercase s, capital X — never Sirmx, SirmX, SIRMX, even at sentence
start); UI uses **black, white, and their shades only**. Executive design
decisions below were delegated ("just decide the best") and are final for
V1 unless the founder overrules.

## The concept: Ink & Paper

Monochrome is not an absence of design — it is a constraint that makes
typography, spacing, and hierarchy do all the work. The brand metaphor is
print: **ink on paper** (light mode) and **paper on ink** (dark mode). It
reads as confident, editorial, and severe — the right register for a
product whose whole personality is "receipts, not vibes." A meaningless
mark (sirmX) + a stark system is the Xerox path: distinctiveness through
discipline.

## 1. The palette (final)

One ramp. No hue anywhere — no "almost black" blues, no warm grays. Pure
neutral, mapped to semantic tokens (never use raw values in components):

| Token | Hex | Light mode role | Dark mode role |
|---|---|---|---|
| `ink-1000` | `#000000` | primary text, wordmark | page background |
| `ink-900` | `#111111` | headings | raised surface |
| `ink-700` | `#3D3D3D` | body text | borders-strong |
| `ink-500` | `#6F6F6F` | secondary text | secondary text |
| `ink-300` | `#B5B5B5` | disabled, hints | disabled, hints |
| `ink-150` | `#DEDEDE` | borders | body text |
| `ink-075` | `#EFEFEF` | raised surface | headings |
| `paper-0` | `#FFFFFF` | page background | primary text |

Dark mode is a true inversion of roles, not a different palette — one ramp,
two directions. Implementation: Tailwind theme maps `ink.*`/`paper` tokens;
components use semantic classes; the existing `dark:` dual-class discipline
stays.

## 2. Status without color (the system)

Today green/amber/red carry meaning. Monochrome forbids that, so status is
carried by **shape + fill + weight + label** — always all four, never shape
alone (accessibility: this system is color-blind-proof by construction and
must stay screen-reader-labelled):

| State | Mark | Treatment |
|---|---|---|
| Healthy / succeeded | ● filled dot | solid `ink-1000`, regular text + label |
| Pending / needs decision | ◐ half-filled dot | dashed 1.5px ring, medium text + count |
| Running / syncing | ◌ pulsing outline dot | animated stroke, label |
| Failed / conflict | ✕ in **inverted chip** | `ink-1000` bg, `paper-0` glyph, bold label |
| Suspended / approval | ⏸ outline chip | 2px border, bold label |

**Destructive actions** get no red: they get the *inverted treatment* —
solid black button, white text, an explicit verb ("Delete organization"),
and typed-confirmation friction. Inversion is the loudest thing on a
monochrome page; reserve it exclusively for danger and for the single
primary CTA per screen (which is how the eye finds both).

## 3. Typography (carries the brand)

- **Display / headings:** a high-contrast serif — *Fraunces* (variable,
  open license). This is the "editorial" voice on landing and screen titles.
- **Body / UI:** *Inter* (already in the stack) — neutral, dense-data-safe.
- **Mono (evidence, ids, code):** *JetBrains Mono*. Citations and chunk ids
  are part of our identity — give them typographic dignity.
- The wordmark is set, not drawn: `sirmX` in Fraunces SemiBold, tight
  tracking, no logo glyph in V1. Favicon: white **X** on black square.

## 4. Data visualization in monochrome

- Ramps (confidence, density): grayscale steps from the ink ramp, max 5
  bins, always value-labelled.
- Multi-series: differentiate by **line weight + dash pattern + terminal
  markers**, never by gray-vs-gray alone; direct-label series ends (no
  hue-keyed legends).
- The Knowledge Map: nodes by **size + fill** (canonical = filled, alias =
  outline), edges by weight/dash (confirmed vs proposed); selection =
  inversion halo. Entity-type differentiation moves from color chips to
  small glyph badges + labels.

## 5. Transition plan (parallel track; each phase is one PR with screenshots)

| Phase | Scope | Proof |
|---|---|---|
| B1 | Tokens: Tailwind theme + CSS vars; map old indigo/emerald/amber/rose usages to semantic tokens (mechanical sweep, screens still work) | build green; visual diff acceptable |
| B2 | Status semiotics: shared `<StatusMark>` component; replace all colored dots/badges/chips (dashboard, queues, connectors, workflows, trust) | before/after screenshots of every queue state |
| B3 | Screen sweep: remaining hue removals (buttons, links, focus rings, graph canvas palette), both themes | full click-through, dark + light |
| B4 | Identity: wordmark, favicon, login/register pages say **sirmX**, retire "Company Brain" strings app-wide | grep gate: zero "Company Brain" in apps/web |
| B5 | Docs & externals: README badges, OpenAPI title, release notes template; LANDING_PAGE_BRIEF.md §palette rewritten to this document | docs-lint |

Casing law enforced by lint: the strings `Sirmx`, `SirmX`, `SIRMX` are
banned in code and copy; only `sirmX` passes.

## 6. Naming legalities (carry-over obligations)

Informal screen (2026-07-15): no live software company trades as "sirmX";
nearest neighbors are Srimax (Indian outsourcing firm — phonetic adjacency
noted, visually/legally distinct) and a dormant GitHub handle `sirmx`
(taken — our org handle needs a variant, e.g. `sirmx-ai`, decide at B4).
Before public launch: formal WIPO/USPTO Class 9/42 search, Nigerian
registry search via accredited agent, secure sirmx.ai/.com + socials
quietly first. The name appears in-product from B4 but in no *public*
material until clearance returns.
