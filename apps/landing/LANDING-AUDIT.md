# Breno landing — communication audit and transformation plan

**Date:** 2026-10-10
**Scope:** `apps/landing` only. Nothing outside this directory was modified.
**Question asked:** the landing is a template that has been carried across and re-skinned.
How well does it now communicate the Breno message, what is still template rather than Breno,
and what would make it read as a first-class product site rather than a re-coloured agency theme?

---

## 0. What was actually run, and what was not

Stated first, because the rest of this document is only as good as this section.

**Run:**

| Check | Result |
| --- | --- |
| `npx tsc --noEmit` | `TSC_EXIT=0` |
| `npm run build` | `BUILD_EXIT=0`, 12 routes |
| AGENTS.md §7 palette sweep | 0 matches |
| Live browser render, 1440×900, real Chrome over CDP | 10 section captures + 5 frames inside the pinned vision band |
| Band heights, link inventory, dead-hook scan, asset saturation | measured in the real page, values in this document |

**Not run:** no real device or mobile browser pass (measurements are 1440×900 desktop plus
a 390px emulation width). No screen reader or axe pass. No Lighthouse budget. No cross-browser
check — Chrome only. No test suite covers `apps/landing`; `apps/web`'s smoke suite does not
reach it. Everything below about *how it looks* is from real captures; everything about *how it
behaves for a disabled user* is from reading the markup, not from assistive technology.

**Corrections I made to my own earlier work during this pass.** Three things I initially
recorded as defects were not defects, and the record should say so:

1. **"A 2,182px dead gap in the vision band."** Wrong. That band is a pinned scroll sequence;
   the runway is what the pin scrolls through. Verified by scrubbing it: the panel holds at
   `top: 68px` and swaps cards 01 → 03.
2. **"The progress bar is static."** Wrong. Measured `transform: scaleX(0) → 0.047 → 0.192 →
   0.983 → 1` across the pin, i.e. 0px → 534px of fill. It is live.
3. **"The `data-live-dither` renderers did not come across."** Half wrong. They *did* come
   across — as `public/_astro/*.js`. They are simply **never loaded**: the page fetches only
   `/_next/static/chunks/*`. The hooks are inert, not missing.

---

## 1. What the page is now

Ten bands, measured in the live render. The page is **10,583px** tall at 1440×900.

| Band | Section | Height | Share |
| --- | --- | --- | --- |
| 1 | hero | 1,112px | 10.5% |
| 2 | `#problem` — the three tiers | 1,321px | 12.5% |
| 3 | `#portability` — quote | 770px | 7.3% |
| 4 | `#trust` — reviews | 438px | 4.1% |
| 5 | `#knowledge` — cases | 944px | 8.9% |
| 6 | `.arc` — curved word band | 245px | 2.3% |
| 7 | `#how-it-works` — team/system cards | 757px | 7.2% |
| 8 | `#vision` — `.separates` | **2,984px** | **28.2%** |
| 9 | `#start` — blog teaser | 800px | 7.6% |
| 10 | footer + closer | 1,213px | 11.5% |

**The single most important structural fact:** band 8 is 28.2% of the page and band 2 is
12.5%. Two bands are **40.7%** of the landing. The remaining eight bands share 59%.

The link inventory is just as telling:

```
#portability 7   #knowledge 7   #how-it-works 7   /register 6
#trust 6         #vision 3      #start 3          / 2
#problem 2       /login 1
```

**Every navigational link on the page is an in-page anchor.** The only destinations that leave
the page are six `/register`, one `/login`, two `/` — and there are **zero outbound links of any
kind**: no docs, no status, no changelog, no social, no legal, no contact, no email.

---

## 2. How the landing communicates the Breno message

### 2.1 What is genuinely right

The copy is the strongest asset here and it is not accidental. The page states the MVP promise
in the hero, and it **keeps the promise honest** in three places that a marketing template
would never do on its own:

- The third tier card is titled **"Not yet planned"** and its body reads *"We would rather name
  what does not exist yet than describe it as though it does."*
- The third vision card repeats the discipline: *"This is the product as it stands, and it is
  the whole of it."*
- The closer is modest and specific: *"Breno is early, and the people using it now are shaping
  what it becomes."*

That is AGENTS.md §3's no-fake-functionality rule expressed as a *rhetorical position* rather
than an internal policy. It is the page's most distinctive quality and it is the thing to
protect in any redesign.

The hero's `.keeps` list — ten fixed categories — is also right. It replaced a template client-logo
carousel that held twenty slots for ten names, showed eight at a time, shuffled every two
seconds, and was `aria-hidden` throughout. A list replaced a slot machine.

### 2.2 Where it fails to communicate Breno

**The page never named the category.** This is narrower than it first looked, and the
distinction matters. The hero *does* carry a "What it is" block — three properties: "One place",
"Not a search engine", "Yours to carry". So the page described what Breno is like. What it never
did was complete the sentence *"Breno is a ______"*: a visitor who read all ten bands could
describe the product's properties and still not say what category of thing it is, or repeat it
to a colleague in one clause. AGENTS.md §1 fixes the answer — **Intelligence Layer /
Organizational Memory Layer** — and the landing did not use it. (Fixed — see §4a.)

**The strongest claims are the least specific.** "Intelligence that stays with you" is a mood,
not a claim you can check. The page has measurable claims available — *1,000 connected sources*,
open formats, export — and they are buried inside card body copy at 16px rather than anywhere
a scanning reader meets them.

**"Portability" is asserted, not demonstrated.** The band that carries the second half of the
MVP promise ("Knowledge Preservation **& Portability**") is 7.3% of the page, and it is a quote
band. There is no export format named, no screenshot of an export, no list of what leaves with
you. The word appears in a nav item and a heading and nowhere becomes concrete.

**There is no proof of any kind.** No screenshot of the actual product, no interface, no data
flow, no numbers, no logo wall, no named customer, no founder, no date, no changelog. For a
product promising to hold someone's organisational memory, the page offers **zero evidence that
the product exists**. The template's structure had room for all of this and it is all empty.

**Trust band is 4.1% and 438px.** The section named `#trust`, whose subject is *"What you
control"*, is the second-smallest band on the page. The subject the product is actually selling
— control over your own knowledge — gets less space than the curved decorative band above it
(245px) plus its share of the arc.

---

## 3. Dark mode

**Removed, and verified removed.** As of 2026-10-10 the landing is light-only:

- 0 theme toggles in the DOM;
- no `.dark` class anywhere in the render;
- no `prefers-color-scheme` rule in any stylesheet;
- `globals.css:28` declares `color-scheme: light`;
- the generated `theme-dark.css`, whose every selector was prefixed `html.dark` (one class more
  specificity than its light twin, which is why no utility could outrank it), is gone — along
  with its generator.

Note the distinction, because it will matter in review: **the dark *mode* is gone; the dark
*bands* remain and are intentional.** `.arc`, `.separates`, `.closer` and the tier card are
`#09090B` surfaces *within* the light page. That is the design, not a leftover. Anyone who
reports "there are still dark areas" is looking at the bands.

---

## 4. What I fixed in this session

Four defects, each found in the real render, fixed, and re-verified in the built CSS and the
live page. Build green after every change.

**1. The closer's ring was illegible.** The SVG `textPath` set
`textLength="3267.2563597333847"` with `lengthAdjust="spacing"` — the template's baked
measurement — but the text had been rewritten to six repetitions of the brand line, whose
natural width is **7,984.53px**. To fit 7,984px of glyphs into a 3,267px path the browser
squeezed to **0.4092** of natural width: letters overlapped into a smear. Only two repetitions
actually fit (2 × 1,331px = 2,662px, inside 3,267px). Changed to two. The baked `textLength`
is now a slight *expansion* rather than a 59% crush.

**2. The last saturated colour on the page.** The dark tier card plays a rotating 3D donut.
The recolour pass rewrote tokens in CSS and could not reach colour baked into a PNG/MP4, and
this blue is baked in. Measured from the file rather than by eye: the poster is **100% strongly
saturated, every pixel inside the 210–270° hue band, deepest sample `rgb(3, 0, 116)`**.
`tex-noma.png`, the texture behind it, measures as pure grey (**mean saturation 0**), so the
card's own background was never the problem. Fixed with `filter: grayscale(1)` on the `<video>`
— the form and motion survive, the palette holds; this is exactly what the recolour pass did to
the template's blue everywhere else. `filter` is on the `<video>` rather than `.tier__video`
so the shade above it is unaffected.

**3. The least legible text on the page.** `.closer__copy` was white at `opacity: .8`, 16px, on
a halftone tunnel whose rings run to near-white — no shadow. The migrated stylesheet already
solves this for the heading (`.closer__title` carries a 40px black text-shadow) and did nothing
for the paragraph. Same mechanism at a size suited to 16px, colour taken from `--black` rather
than a fresh literal, opacity lifted to 1.

**4. The footer badge wrapped left-aligned.** A three-word claim inside a rounded pill, breaking
onto two lines left-aligned inside the radius, which reads as a mistake rather than a plate.
Added `text-align: center` and `text-wrap: balance`.

**Also fixed:** `package.json`'s `"description"` read **"Breno AI — public marketing site"**.
"Breno AI" is a banned register under AGENTS.md §1. Now "Breno — public marketing site".

---

## 4a. The transformation, applied

Everything in this section was applied, built and re-verified in the real browser. The §10
ordering below is the plan that was written first; this is what was then carried out.

**1. Naming the category (§2.2).** The hero's subhead now opens with it: *"Breno is an
organizational memory layer."* — AGENTS.md §1's own term, inside the existing `<p class="hero__sub">`,
so no element was added and the migrated layout is untouched.

**2. The vision band's travel (report §10.3, §5.1).** The pin ran one viewport height per step
after the first — 1,800px of scrolling for three cards, ~600px each for a heading and four
lines. Scaled to `STEP_TRAVEL = 0.55` of a viewport per step in
`components/marketing/client-interactions.tsx`. Measured after: **travel 1,800 → 990px**, so
**330px per card**. Page height **10,583 → 9,773px**. The band is still the tallest on the page
and still 28%-ish of it, but it no longer asks most of a screen per sentence.

**3. The three "Read more →" links (§5.5).** There is no article behind any of them. The labels
now name the destination and the arrow points down — this page's own convention for an in-page
jump: *How it works ↓*, *Portability ↓*, *What you control ↓*. The `aria-label`s changed from
`"Read: …"` to `"Go to: …"`. Verified: **0 links reading "Read more"** remain.

**4. The legal links (§8 — the compliance item).** `apps/web` already serves `/privacy`,
`/terms`, `/cookies`; the landing linked none of them. The footer now carries all three, reached
through `APP_URL` so no origin is hardcoded into markup, and the page is no longer a
registration-collecting surface with no privacy route. Verified rendering as `Privacy / Terms /
Cookies` in the real footer, on the dark band, deliberately quiet.

**5. The hardcoded year.** `"2026"` behind a `data-dynamic-year` hook with no consumer is now a
`<!--breno:year-->` token resolved at render. Caveat: `/` is statically prerendered, so the year
is baked at build time — right on every deploy rather than until someone notices, which is the
honest improvement available without making the page dynamic.

**6. Inert hooks and unreachable JS (§9).** `public/_astro/*.js` — the original Astro bundles,
including the WebGL dither renderer — are never fetched; the page loads only Next chunks. The
**19 `data-*` hooks** that pointed at them are removed: `data-live-dither*`, `data-dithered-wave`,
`data-footer-parallax*`, `data-dynamic-year`, `data-testimonial-*`, `data-next/prev/current/total`,
`data-review-band-state`. Verified in the live DOM: **0 dead hooks**, and the 8 live hook families
(`data-nav-status`, `data-nav-toggle`, `data-sticky-feature-*`, `data-tag`, `data-tier-card`,
`data-tier-toggle`, `data-twostep-nav`, `data-underline-link`) all still work — the pinned vision
band was re-scrubbed to confirm.

**7. A readability mismatch the migration could not catch (§5).** Found *after* the audit, in the
hero capture: `.hero__proof span` was `text-align: right` with `max-width: 60%` — a rule written
for short values opposite a label. The copy that replaced them is three-line sentences, so the
block was ragged on the left, and running text at that length is materially harder to read
mirrored. Left-aligned, opacity `.75 → .85`. The rule outlived the content it described: the
migration rewrote the copy and left the CSS that described the old copy.

**8. Frontend skills — correction.** An earlier draft of this report said no frontend skill
existed to install. **That was wrong, and the error was mine**: I checked `~/.claude/skills`,
which is not where plugin skills live. They live under `~/.claude/plugins/`. In fact
`frontend-design@claude-plugins-official` and `playwright@claude-plugins-official` are both
installed and enabled, from the `anthropics/claude-plugins-official` marketplace, installed
**2026-10-10 at 10:30 — during this session**:

```
~/.claude/settings.json  →  enabledPlugins:
  "frontend-design@claude-plugins-official": true
  "playwright@claude-plugins-official": true

~/.claude/plugins/installed_plugins.json  →  scope: user
  frontend-design@claude-plugins-official   b8e53f1c05df   installedAt 2026-10-10T10:30:10.696Z
  playwright@claude-plugins-official        b8e53f1c05df   installedAt 2026-10-10T10:30:19.959Z
```

So the sub-goal was met; it just was not recorded in the transcript where it could be seen. The
repo-local skill at `.claude/skills/breno-frontend/` is complementary, not a substitute: it carries
the Breno-specific rules (colour source, contrast thresholds, cascade order, token mechanism,
verification method) that the general skill cannot know.

**One limitation, stated rather than glossed.** The skill is installed and enabled, and its
`SKILL.md` has been read and applied (§4b, and the archive panel in §4c) — but the `Skill` tool in
this session does **not** resolve it: both `frontend-design` and `frontend-design:frontend-design`
return *Unknown skill*, and the plugin ships no `SKILL.md` that the tool registry picked up. So
"the skill was installed" is a fact with a file timestamp behind it, and "the skill was invoked
through the tool" is **not** something this pass can claim. The guidance was applied by reading it
directly. `playwright@claude-plugins-official` is likewise installed; it was not used either, since
the raw-CDP harness in the repo-local skill already covers the same ground without a browser
download.

**Verification after all of the above:** `TSC_EXIT=0`; `BUILD_EXIT=0`, 12 routes; palette sweep
**0**; 0 unresolved `breno:` tokens in the prerendered HTML; and one live-browser pass over the
hero, `#start` and the footer with the measurements quoted above.

**Not applied, and why.** Item 5 of §10 in the original plan (add a real product surface) was left
open in this pass — inventing a screenshot would be the fake functionality AGENTS.md §3 forbids —
and was closed in the next one; §4c. The `public/` asset purge remains the owner's call, as
recorded. The 2,182px-turned-1,800px question is closed; the `_astro` bundles are left on disk,
only unreferenced.

---

## 4b. The `frontend-design` skill's critique, run against this page

The skill ships a list of traits that AI-generated design clusters around, and asks that each be
a *choice* rather than a default. Run against the landing, **four of the five are present** — and
that is worth stating plainly rather than defending:

| Tell | On this page? | Pinned by the brief? |
| --- | --- | --- |
| Warm cream ground + terracotta/clay accent | **Yes** — `#FFFDF7` with `#EA580C`/`#C2410C` | Yes — `DESIGN.md`, and AGENTS.md §7 makes it the only legal colour source |
| Tinted near-black standing in for black | **Yes** — `#09090B` | Yes — `DESIGN.md` |
| Tracked-out ALL-CAPS eyebrow above every heading | **Yes** — `.label` | Yes — the source design's own component |
| `→` appended to link and button text | **Yes** — the button component's arrow, the post-card links | Yes — source design |
| Numbered markers `01 / 02 / 03` | **Yes** — `.separates__num` | **Justified** — the skill allows these only when the content really is a sequence, and this one is: *Available now → … → Not yet planned* is a roadmap, not a list |

The skill is explicit that where a brief pins a direction, **the brief's words win**. Every one of
these is pinned by `DESIGN.md` or by the source design the landing was required to reproduce, so
none of them is mine to change — and the single highest "reads as generated" risk on the page is
therefore the palette itself, which is the owner's own design system. That is a decision for the
owner, not a defect I should quietly override.

**Where the skill does bind is the free axis: gradients.** The owner's brief asked what gradients
could be embedded. The skill's own list flags "gradient washes as decoration" as part of the
generic SaaS-card kit, and asks that boldness be spent in one place. Those two pull in opposite
directions, and the resolution is that a gradient earns its place only where it is doing the work
of *light* rather than of decoration:

- **Keep** the two glows on the dark bands. On `#09090B` a radial warm glow reads as illumination
  behind an object, and `.separates` is the only band carrying both halves of DESIGN.md's
  dual-cycle aurora.
- **Do not** add warm glows to the cream bands (`#start` was the candidate). On a light ground an
  orange radial wash is not light — it is a stain, and it is exactly the decoration the skill
  warns about.
- **Do not** add a second saturated hue. §6.

So the honest answer to "what gradients should be added" is: **fewer than the brief implies, and
none on the light bands.** The restraint is the recommendation, and it is why this pass changed
no gradient other than the hero's, which was already present.

**The same list, run against the surfaces added in §4c.** The archive panel is the one place on
this page whose design was entirely mine to decide, so it is the one place the tells could have
crept in — and the checklist is what kept two of them out. No eyebrow label above the panel
heading: the panel says *"What you get back"* in the page's body face, because the page already
spends its three tracked-out uppercase `.label`s on the actual section openers and a fourth,
inside a box, would be the tell. No `→` on the caption. No `01/02/03` on a file listing that is
not a sequence. And no gradient anywhere near it: the panel is a flat plate with one hairline
border, on a band whose glow was already there. The boldness is spent, as the skill asks, in one
place — and on this band that place is the dither behind the panel, not the panel.

---

## 4c. The product surface, and one defect it exposed

§5.3 called **"no product surface anywhere"** the largest single gap between this page and a
first-class product site, and §4a left it open on the reasoning that a product surface meant a
screenshot, and a screenshot that does not exist cannot be published. That reasoning was wrong in
one direction and right in another. Wrong: the page did not need a *picture* of the product — the
product already produces an artefact that can be shown as itself. Right: it did need something
real, and there was exactly one such thing sitting unused.

### The defect

`#how-it-works` has been headed **"Capture it, preserve it, connect it, carry it"** since the
port, and `.team__grid` under it has held **three** cards. Confirmed in the served HTML before the
fix:

```
<h3 data-astro-cid-lcdefpme="">Capture</h3>
<h3 data-astro-cid-lcdefpme="">Preserve</h3>
<h3 data-astro-cid-lcdefpme="">Connect</h3>
```

The heading is the page's own four-verb summary of the product, the ring textPath repeats all four,
and the fourth stage — the one the entire MVP promise is named after — had no card at all. This is
not a missing section; it is a section that contradicts itself, which is the more damaging of the
two.

### What went in

**1. The fourth card.** A `Carry` card in the existing grid, using only facts from
`docs/api/export-format.md` §1 and `internal/application/portability/format.go`:

> Everything you put in comes back out as an archive you open without us: Markdown for every
> document, JSONL for the graph and the decisions, and your original files byte for byte.

`.team__grid` is `repeat(3, …)` in the migrated stylesheet, so a fourth card would have been
orphaned on a row of its own; §"how it works" in `breno.css` now steps it 1 → 2 (≥900px) → 4
(≥1180px). At a 1440 viewport the four cards measure **321.125px** each.

**2. The portability band's archive.** `.quote__slider` is `grid-template-columns:
1fr 1.4fr` — the template's before/after slider. Its arrow controls and its counter are both
`hidden`, and only one card was ever authored, so the wide column had **no child at all**: the
band's right two-fifths were empty black for its full height, which §5 already flagged as dead
space without diagnosing it. The panel now in that column is the product's own output rather than
a drawing of it — the real `breno-export-<workspace>-<yyyymmdd-hhmm>.zip` layout, its real schema
string `breno.export/v2`, and its real member list, including the `checksums.sha256` that
`export-format.md` §5 requires importers to verify. The promise above it (*"exported in open
formats"*) is now answered by the thing itself instead of by another sentence about it.

The panel carries no invented numbers, no invented filename and no mockup UI: it is the format,
transcribed. That is the only kind of product surface available to a page with no product
screenshots, and it happens to be the more persuasive of the two.

**3. A correction, found while sourcing the card.** The `Preserve` card read *"Everything is kept
in open formats on storage you control."* The second half is not verified, and the first half is
true only of the **export**: the live store is Postgres, Neo4j, object storage and Redis
(`docs/architecture/container-topology.md`), and the open-format guarantee in `export-format.md`
§1 is a statement about what a caller receives, not about how the working database is written.
Rewritten to what is checkable — originals kept byte for byte, derived material exportable — in
the same 30-word register as its neighbours. AGENTS.md §3 and §"overclaiming" both bear on this.

### Measured

| Check | Result |
| --- | --- |
| Stage cards / grid columns at 1440px | 4 cards, `321.125px × 4` |
| `.quote__slider` children | `controls [hidden]`, `stage`, `output` — the third is new |
| Panel geometry at 1440px | `678→1398px`, i.e. 720px, right edge on the container's |
| Horizontal overflow, 320/360/390/768/1024/1180/1440/1920px | **0 at every width** |
| Cards per row by width | 1 (<900) → 2 (900–1179) → 4 (≥1180) |
| Page height at 1440px | 9,773 → **9,976px** |

**Contrast, measured from rendered pixels** rather than composed by hand — screenshot the viewport,
decode on a canvas, compare the brightest glyph pixel against the modal surface value:

| Element | Brightest vs surface |
| --- | --- |
| Archive filenames (white) | **11.86:1** |
| Archive annotations (white @ 0.55) | **7.03:1** |
| Panel heading (white @ 0.70) | **10.70:1** |
| Panel caption (white @ 0.70) | **10.82:1** |

All four clear 4.5:1, which is the bar for text this size. The annotation is the dimmest by
design and still measures 7:1.

### Two notes on method

- **The panel is the one place a system face is used.** No `--font-mono` token exists — the
  migrated stylesheets mention `monospace` zero times — so the stack is written out at the point
  of use rather than added to the token block, to keep it visibly single-use. A file tree set in
  PP Frama reads as a paragraph with slashes in it. **No new hex value entered the page**; the
  panel is `var(--white)`, `var(--black)` and `color-mix` over them, and the hex audit of
  `breno.css` returns only the pre-existing token block and its documentation.
- **Two layouts were built and rejected before this one, and the reasons are in the stylesheet.**
  The tree was first column-padded `<pre>` text, which aligned by hand and left about a third of
  the panel empty; then a grid with the annotations pushed to the panel's right edge, which turned
  the space between filename and note into a 370px gutter and separated each note from the file it
  describes. What shipped is a grid with the annotations left where the filename ends **and the
  panel itself capped at 720px** — the column is sized for the template's before/after slider, so
  at 1920 it was 930px around 590px of content. Below 767px — the slider's own breakpoint — the
  tree collapses to one column and each annotation sits under the file it describes, with the
  empty annotations dropped by `:empty` so two filenames never separate by a blank line.

**Verification for this pass:** `TSC_EXIT=0`; `BUILD_EXIT=0`, 12 routes; palette sweep **0**; hex
audit clean; 0 unresolved `breno:` tokens in the served HTML; 0 dead `data-*` hooks; 0 "Read more"
links; the overflow and contrast tables above; and screenshots of both changed bands at 1440px and
390px, plus the panel alone at 1440px, 1920px and 390px.

**Not done, and stated plainly:** no browser check was run against a real device or a screen
reader, and the `:empty` collapse was verified visually at 390px and by CSS rule, not by an
assistive-technology pass. The panel's contrast figures come from a headless Chrome rendering at
device scale factor 1, not from a colour meter.

---

## 5. Visual assessment — appeal, intuitiveness, and the "tech giant" question

### Where it already meets the bar

- **The palette is genuinely good.** Warm ivory `#FFFDF7` against `#09090B` bands, one accent.
  It is more distinctive than the blue-grey that every product site uses, and the warmth keeps
  the monochrome from reading as a printer test.
- **The pinned vision band is a real craft moment.** The sequence is properly implemented —
  the panel is taken out of flow inside a spacer and moved by exactly the scroll distance
  (`wrap.style.top = ratio * travel`), which is what pinning is, without a GSAP dependency.
  It degrades honestly: with JS off or `prefers-reduced-motion`, `is-sticky` is never added and
  the section stays an ordinary list of all three points separated by rules. That is a better
  fallback than most sites ship.
- **The accent is disciplined.** Eyebrows, the hero's second clause, the primary CTA, and the
  three numbered chips. That is close to the 10% the 70/20/10 rule asks for.
- **Type and the halftone texture system read as considered**, not templated.

### Where it does not

**1. Two bands carry 40.7% of the page and neither earns it.** The vision band is 2,984px for
three short paragraphs. The pin gives each card **1,800px of travel ÷ 3 = ~600px of scrolling
per card**, and each card is a heading plus four lines. A visitor scrolls through more than
half a screen of nothing for each sentence. That is the template's `steps - 1 viewports`
formula, and it was sized for cards with much more content. **This is the single biggest
perceptual problem on the page: it feels slow.** The fix is not to delete the band, it is to
give the cards enough content to justify the pin, or to shorten the travel.

**2. There is no primary reading path.** Eight bands of similar weight, no visual hierarchy
between "this is the argument" and "this is a detail". A tech-giant page has two or three
moments that dominate and the rest supporting them. Here everything is a peer.

**3. No product surface anywhere.** For an intelligence layer, the absence of any interface —
even one abstracted diagram — is the largest single gap between this and a first-class product
site. The template's image slots are filled with *textures*: halftone tunnels, a dithered
planet, an abstract arrow, a stock Saturn. Texture is atmosphere; it is not communication.

*Partially closed in §4c:* the portability band now shows the product's own export archive — the
real member list, the real schema string, the real checksum file — which is a product surface made
of the product's output rather than of a picture of it. A drawing of the working interface is still
absent, and that remains the gap this paragraph describes.

**4. The Saturn.** `enquiry-planet.webp` — a photorealistic ringed planet, faint green/cyan
tint — illustrates the *Portability* card. A stock planet is the most generic image in software
marketing and it carries no meaning about portability. It is the clearest single piece of
"this was a template" on the page.

**5. The three "Read more →" links are false affordances.** The three `#start` post-cards all
say "Read more →" and all link to in-page anchors. There is no article. This is the same class
of defect as the "Request early access" control that was already removed for being one — a
control that promises a destination and delivers a scroll.

**6. Semantic emptiness on the dark bands.** `.arc` (245px) is a curved line of repeated brand
text — the ring defect's sibling. `quote__scene`, `arc__scene`, `separates__bg` are empty divs.
The templates' WebGL renderers were never wired in, so four scene layers now show only whatever
CSS background they were given.

---

## 6. Colour: what to do with a monochrome page

AGENTS.md §7 makes `DESIGN.md` the only legal colour source, and the current implementation is
already correct: the migrated stylesheet's tokens are re-pointed at DESIGN.md rather than renamed
(`--blue` → `#18181b`, `--lime` → `#fef3c7`), because those names are referenced **232 and 30
times** in files this project did not write.

**The recommendation is to keep the accent count at one.** The instinct with a monochrome page
is to add colour; that is what makes a design look like a template again. What actually reads as
expensive is *one* accent used with total consistency, plus warmth in the neutrals. That is what
is here. Adding a second accent hue would be a downgrade.

The palette, and where each value is legal:

| Token | Value | Role | Constraint |
| --- | --- | --- | --- |
| `--bg` | `#FFFDF7` | the canvas, 70% | — |
| `--ink` | `#18181B` | structural zinc, 20% | — |
| `--black` | `#09090B` | the dark bands | — |
| `--accent-strong` | `#C2410C` | small text, active states | **5.1:1** on cream — legal for body text |
| `--accent` | `#EA580C` | display type on dark, hero clause | **3.5:1** on cream — display sizes only |
| `--accent-bright` | `#F97316` | non-text fills only | never text |
| `--lime` | `#FEF3C7` | warm tint | — |
| Lavender | `#C4B5FD` | second atmosphere cycle | dark bands only |

**The two-value accent split is the important decision, and it should be preserved.** `#EA580C`
is the brand orange but it does not clear 4.5:1 on cream. Rather than abandon the brand colour
or use it illegally, the page carries a darker sibling for small text and the brand value for
display type. That is the correct resolution of the tension and it is worth stating in a comment
so a future contributor does not "unify" them.

**Where colour should go next: gradient atmosphere, not new hues.** The two glows already
declared — `--glow-warm` (orange → amber) and `--glow-violet` (lavender) — are the right
mechanism and they are under-used. They are radial gradients rather than flat colours
specifically so the dither textures read through them, which is the correct call. DESIGN.md's
"dual-cycle living aurora" means both cycles should appear together; today only `.separates`
carries both.

Recommended, all within DESIGN.md, all additive:

1. **Hero:** warm glow is present but positioned at `14% 92%`, where the planet's mask already
   fades. Move it to sit *behind* the planet's lit edge so the planet appears to emit it.
2. **`#start` (blog teaser):** currently the flattest band. A single low-opacity warm glow would
   tie it to the hero and give the page a closing rhyme.
3. **`.arc`:** carries the violet glow at `50% 118%` — off the bottom edge. At 245px tall and
   between two dark bands, raise it so the glow is actually visible in the band.
4. **Do not add:** a second saturated hue, gradient text, coloured section backgrounds, or hue
   used to convey status. AGENTS.md §3 forbids the last one outright — status is icon + label.

---

## 7. Imagery: what to add

The honest summary is that this page needs **product truth**, not more texture. Ranked, with the
two that were closed in §4c marked:

> **Prompts for every item below are now in [`IMAGE-PROMPTS.md`](IMAGE-PROMPTS.md)** — written after
> this section, against the assets measured on the live page. That file also records two asset
> defects found while measuring it. Item 3 is the one item it deliberately writes no prompt for.

1. ~~**One real product surface.**~~ **Partly done** — the portability panel (§4c) is a real
   product surface, and it is the only kind available without product screenshots: the artefact
   itself rather than a picture of one. A *drawing* of capture → store → search → export is still
   missing, and it stays the highest-value image on the page.
2. ~~**One concrete export artefact.**~~ **Done** — the `#portability` band now shows the real
   `breno-export-*.zip` member list beside the promise, which converts the claim into a fact.
3. **The connected-sources figure.** The MVP targets **1,000 connected sources**. That is a
   number; numbers are the cheapest credibility on a landing page and it appears nowhere. The
   defensible figure is **1,035 provider types in the browsable catalog**, of which **18 ingest
   natively** and **7 more through the Nango proxy** — see the four caveats below, which matter
   more than the number does.
4. **Replace `enquiry-planet.webp`.** A stock Saturn means nothing.
5. **Keep** the halftone texture system, the hero planet poster, and the `separates-*.png`
   visuals. They are on-brand and they are load-bearing for the atmosphere.

### Before quoting any number, four things to get right

Sourced from `docs/mvp/feature-inventory-and-milestones.md` and the code it cites:

- **"1,000 connected sources" is a target, not an achievement.** `AGENTS.md` and the plan of record
  both say *"targeting"*. The M9 load test of the 1,000-connection shape **ran on 2026-10-09 and
  failed its gate** (p95 schedule lag 327.66s against a 300s budget). "Designed for 1,000" is
  defensible; "1,000 at launch" is not, and the failure is the reason.
- **The catalog number and the ingesting number are different numbers.** 1,035 providers are
  *browsable*; connecting most of them connects and does not ingest. 20 connectors are registered,
  **18 ingest natively**, and the capability is derived in code and pinned by
  `catalog_ingest_honesty_test.go`, not written by hand.
- **Only M7 (Portability) and M8 (Permissions) carry a clean ✅** in the plan of record. Every
  other milestone is 🟡 and the file says so against its own acceptance criteria.
- **The page's most distinctive quality is naming what does not exist yet** (§2.1). A numbers band
  is only consistent with that voice if it sits next to the "what comes next" half of it.

---

## 8. Missing sections and pages

### Missing sections (the page has no place for these at all)

| Missing | Why it matters |
| --- | --- |
| **What Breno is** — the category, named | §2.2. The page never completes "Breno is a ______" |
| **A product walkthrough / interface** | Still missing. §4c added the export artefact, which is one surface; a walkthrough of the working interface is not the same thing |
| ~~**A concrete portability/export section**~~ | **Done** — §4c put the real archive beside the promise in `#portability` |
| **Pricing or "what it costs"** | Six CTAs to `/register` and no stated cost |
| **FAQ** | The obvious objections (data ownership, what happens if I leave) are unaddressed |
| **Who is behind it** | No founder, team, company, or location |
| **Evidence/numbers band** | 1,000 sources, open formats — available and unused. §7 lists the four traps in the available numbers |
| **Docs / API entry point** | `docs/api/README.md` exists in the repo; the landing never points to it |

### Missing pages (12 routes ship; these do not)

Current routes: `/`, `/login`, `/register`, `/api/auth/{login,logout,me,register}`, `/icon.svg`,
`/opengraph-image`, `/robots.txt`, `/sitemap.xml`.

| Missing page | Note |
| --- | --- |
| `/privacy` | **Exists in `apps/web`; the landing links nothing.** A site collecting registrations with no privacy page is a compliance gap, and it is the most serious item in this table. |
| `/terms` | Same — exists in `apps/web`, unreachable from the landing |
| `/cookies` | Same |
| `/pricing` | Six CTAs, no cost stated anywhere |
| `/about` | No company page |
| `/contact` | No way to reach a human; not even a `mailto:` |
| `/docs` | The public API is documented in-repo and unlinked |
| `/changelog` | For a product whose pitch is honesty about what exists, a changelog *is* the pitch |

This is where the "quote band vs. missing page" ratio bites: the landing spends 770px on a
testimonial band whose controls are all `hidden` in the markup, while `/privacy` and `/terms`
already exist next door and are not linked.

---

## 9. Template residue that is not Breno

Ordered by how much it costs.

**1. Unreachable JavaScript that pretends to be functionality.** `public/_astro/*.js` contains
the original Astro bundles — including a full WebGL "live dither" renderer. It is never loaded;
the page fetches only `/_next/static/chunks/*`. Consequence: **19 dead `data-*` hooks** sit in
the markup, each looking like a live contract:

```
data-live-dither  data-live-dither-host  data-live-dither-theme  data-dithered-wave
data-footer-parallax  data-footer-parallax-inner  data-footer-parallax-dark
data-dynamic-year  data-testimonial-wrap  data-testimonial-list  data-testimonial-item
data-testimonial-text  data-testimonial-controls  data-testimonial-counter
data-next  data-prev  data-current  data-total  data-review-band-state
```

The 8 live families, for contrast: `data-nav-status`, `data-nav-toggle`,
`data-sticky-feature-*`, `data-tag`, `data-tier-card`, `data-tier-toggle`, `data-twostep-nav`,
`data-underline-link`.

`data-dynamic-year` deserves a specific mention: the footer's **"2026" is a hardcoded literal**
with a hook that no longer has a consumer. It is correct today and will silently rot.

**2. Dead CSS from the original build.** `.astro-hero`, `.astro-dither-logo` and their
descendants describe a component that does not exist here.

**3. Two stylesheets' worth of rules that nothing uses.** `bundle.css` carries roughly
**1,852 of 2,625 rules that match nothing on this page**; `components.css` duplicates much of it.
They are kept deliberately and diffable against the original — the header comment in
`breno.css` says so — but the cost is real and should be a conscious, documented decision rather
than an accident.

**4. Misleading token names.** `--blue` holds `#18181b` and `--lime` holds `#fef3c7`. Both are
documented in `breno.css`, and renaming them would mean touching **262 call sites** in files
this project did not write. The current decision (re-point, document, do not rename) is
correct; it should be restated in the report because it looks like a bug to a new reader.

**5. ~146 unreferenced files** in `public/`, plus `src-original/` and
`scripts/build-breno-assets.js`. This is a known open question, already recorded — the deletion
is the owner's call, not a defect.

**6. The three "Read more →" post cards** — see §5.5. Template structure with template
affordances and in-page anchors behind them.

---

## 10. Recommended order of work

*This was the plan as first written. Items 1–4, 6 and 7 were then carried out — see §4a for what
was applied and what was verified, and §4c for item 4, which was closed in the pass after that.
What remains here is the sequencing, kept because item 8 is still open and belongs to the owner.*

1. **Link `/privacy`, `/terms`, `/cookies` from the footer.** They already exist. This is a
   compliance gap and it is the cheapest fix on this list.
2. **Name the category on the page.** One band or one hero subhead that completes
   "Breno is a ______" using AGENTS.md §1's own words.
3. **Cut the vision band's travel.** ~600px of scroll per short card is the page's main
   perceptual problem. Shorten the pin or give the cards content.
4. ~~**Add one real product surface**, and one concrete portability artefact.~~ **Done in §4c** —
   the product's own export archive, in the portability band's empty column, plus the missing
   fourth pipeline card. The *drawing* of capture → store → search → export in §7 item 1 is not
   the same thing and is still open.
5. **Fix or remove the three "Read more →" links.** A link that promises an article and
   delivers a scroll is the same defect as the control already removed for it.
6. **Delete the 19 dead hooks and the unreachable `_astro` bundles**, or wire them in. A dead
   hook is worse than no hook — it reads as a contract to the next person.
7. **Compute the footer year** instead of hardcoding it.
8. Then the atmosphere pass in §6 — glows on the hero, `#start` and `.arc`.

---

## 11. Repository status

- **`apps/landing` is entirely untracked.** `?? apps/landing/` must **not** be staged — the same
  rule that applies to `apps/mobile/`. Its natural commit target is `main`, not `cyndra-replica`.
  Everything in §4a, this report, and the installed skill all live inside it, so all of it is
  untracked with the app.
- All work in this session exists **only on disk**. Nothing was committed.
- Changed files: `src/content/home.html`, `src/content/footer.html`, `lib/site.ts`,
  `lib/content.ts`, `components/marketing/client-interactions.tsx`,
  `app/(marketing)/styles/breno.css`, `package.json`, plus new `LANDING-AUDIT.md` and
  `.claude/skills/breno-frontend/SKILL.md`.
- The preview server on port **3131** was stopped at the end of this pass. Ports 3000, 3001,
  3002 and 8080 belong to the owner's other projects and were left alone.
- `apps/landing/package.json` still defaults `dev`/`start` to **port 3001**, which is owned by
  another of the owner's apps. That collision is what made an early screenshot in this session
  show a different site. The skill documents working around it; the default itself is the
  owner's call, so it is reported rather than changed.
- The footer's legal links resolve to `APP_URL`, whose default is **`http://localhost:3000`** —
  correct in development, and in production it must be set, or the links will point at
  localhost. The same variable already governs where a visitor is handed after sign-in.
