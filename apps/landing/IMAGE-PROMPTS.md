# Image prompts

**There were none. This file is the first one.**

Asked where the image-generation prompts were, the honest answer was: nowhere. A case-insensitive
search for `prompt|midjourney|dall|imagegen|image-gen|stable diffusion` across every `.md`, `.ts`,
`.tsx`, `.css` and `.html` in `apps/landing` — excluding `node_modules` and `.next` — returns **zero
matches**. `LANDING-AUDIT.md` §7 says *what* imagery to add and writes a prompt for none of it.

So this file is written from scratch, against the assets that are actually on the page today
(measured, not remembered), so that a generated image lands in an existing slot rather than beside
it.

---

## 1. The rule these prompts obey

Three constraints shaped every prompt below, and none of them is optional in this repository.

**The asset is monochrome. The colour is added in CSS.** Every visual on the page today is
greyscale; the only colour is `--glow-warm` and `--glow-violet` layered over it by `breno.css`
(lines 415–454). Keeping it that way means the 70/20/10 distribution in `AGENTS.md` §7 stays under
the stylesheet's control, and `DESIGN.md` stays the only source of colour. **A prompt below never
asks for a hue.** If you want the ember, you get it by layering, not by generating.

**No invented product surface, and no invented numbers.** `AGENTS.md` §3: *"No fake functionality…
No simulated data, no stubbed services presented as real."* A generated screenshot of a Breno
interface that does not exist is the clearest possible violation, and so is a generated chart with
plausible-looking figures. §4 is the list of things that are therefore off the table.

**The page already has an illustration language, and it is not "abstract tech".** This is the part
a prompt cannot infer, and the reason generic results look wrong here. The language that is already
shipped is: *ordered-dither halftone at a visible dot pitch, long-exposure orbital light trails,
concentric and spiral geometry, deep ink grounds, no horizon and no object*. A prompt written
without that spine produces stock, and stock is the one thing that would make this page look
cheaper than it does now.

### The one objection already on file, and how this file answers it

`app/opengraph-image.tsx` carries this comment, written before any of this:

> *"Deliberately type-only and monochrome: the brand has no illustration language, and a generic AI
> graphic here would misrepresent the product more than a plain card does."*

That is a real position and it is not wrong — about **generic**. It reads as an argument against a
stock AI hero, not against the halftone system the site actually ships. The distinction is the
whole of §2: what follows is constrained to extend the existing language, not to introduce one. If
the owner reads the comment as a standing ban on illustration anywhere, then §§4.1–4.7 are void and
only the OG card (§4.8) is in question. **Flagged rather than assumed.**

---

## 2. The style spine

Append this verbatim to every prompt in §4 except §4.1. It is the whole reason a set of separately
generated images will look like one set.

> Pure monochrome greyscale, no colour whatsoever. Ink-black ground (#09090b) falling to deep zinc
> (#18181b), never pure white — the brightest value is a soft bone-grey around #e8e6e1. The image is
> built from an **ordered halftone dither**, a visible Bayer-style dot or line screen at roughly
> 1–2 px pitch at final size, the way a risograph or a 1990s laser print resolves a photograph — the
> screen is legible as a screen, and it is the texture, not noise on top of a texture. Long-exposure
> photography of light in motion: concentric rings, spiral arms, moiré where two line screens cross,
> an orbital smear that implies rotation but never resolves into an identifiable object. Soft-edged
> and atmospheric, high contrast in the midtones, no hard outlines, no sharp focal subject, no
> horizon line, no recognisable place or thing. Edge-to-edge, no border, no frame, no vignette that
> reads as a frame, no text, no logo, no watermark, no signature.

---

## 3. What is on the page now, measured

Every slot below was measured in Chrome at 1440 px on 2026-10-10, not read off the stylesheet. The
`Rendered` column is what the visitor actually sees; `Natural` is what the file is. Where they
disagree, the CSS is cropping, and the prompt has to be composed for the *rendered* box.

| Slot | Asset | Natural | Rendered | Ratio to compose for |
| --- | --- | --- | --- | --- |
| Hero planet | `/img/home-planet-poster.webp` | 1376×768 | 1423×788 | 1.79 landscape |
| Hero motion | `/video/donut.mp4` + `.webm`, poster `/video/donut-poster.jpg` | 1152×720 | 436×748 | 16:10 source, `object-fit: cover` into a tall box |
| Hero texture | `/img/tex-hero.png` | 1264×848 | 666×346 | 1.49 natural, cropped to 1.93 |
| `#knowledge` card 2 | `/img/schedule-nebula.webp` | 1200×896 | 666×346 | 1.34 natural, cropped to 1.93 |
| `#portability` ground | `/img/tex-closer.png` | 1376×768 | 1440×929 | 1.79, `cover`, glow layered on top |
| `#start` card 1 | `/img/tex-closer.png` | 1376×768 | 436×240 | 1.79 |
| `#start` card 2 | `/img/enquiry-planet.webp` | 1376×768 | 436×240 | 1.79 |
| `#start` card 3 | `/img/tex-noma.png` | 896×1200 | 436×240 | **0.75 portrait, cropped hard to landscape** |
| `#vision` visual 1–3 | `/img/separates-{speed,direct,systems}.png` | 1024², 1024², 1200² | 638×725 | 1:1 natural, cropped to 0.88 |

Two things in that table are worth a second look before anything is generated, and both are
recorded in §6.

---

## 4. The prompts

Ordered by value, following `LANDING-AUDIT.md` §7.

### 4.1 A drawing of what the product does — capture → store → search → export

**This is the highest-value missing image on the page** (§7 item 1, still open). It is also the one
where generating an image is the second-best answer.

Read this first: **the right medium for this is hand-authored SVG in the page, not a raster.** It is
crisper at every density, it inherits `currentColor` so it is correct on the cream bands and the dark
ones without two assets, it is screen-reader-labelled, and — the decisive reason — **it cannot
invent a UI.** A generated diagram of a product that does not look like this will be read as a
screenshot of Breno, and there is no Breno screen that looks like that. A drawn diagram is read as a
diagram, which is what it is.

If a generated version is still wanted, for a poster or a social card, this prompt keeps it
diagrammatic rather than photographic:

> A technical diagram on a cream paper ground (#fffdf7), drawn in ink (#18181b) with one single
> stroke weight throughout, like a printed instruction sheet or a Swiss information graphic. Four
> stations in a horizontal row, left to right: a loose scatter of small filled dots of many sizes
> entering from the left edge; the dots converging and settling into a dense even grid — a ruled
> field, orderly, all the same size; three of the grid cells highlighted by a fine circle drawn
> around them, with thin leader lines running out to small blank ruled label plates; and finally the
> whole grid passing through a vertical dashed threshold on the right and emerging as a neat stack of
> sheets. Connections are single hairline rules with small open arrowheads, never filled. No icons,
> no pictograms, no glyphs, no readable text of any kind — the label plates are left empty. Even
> spacing, generous margins, no drop shadows, no gradients, no colour, no 3D, no perspective. Flat,
> precise, quiet.

**Size:** 2400×1350 (16:9). **Negative:** glossy, 3D render, isometric, bevel, drop shadow,
infographic, colourful, icon set, laptop, browser window, dashboard, chart, any text or letters,
watermark.
**Lands in:** a new band between `#how-it-works` and `#vision` — the page still has no walkthrough
(§8).

---

### 4.2 The hero planet

`/img/home-planet-poster.webp` is the largest single visual on the page: 1423×788 of the hero,
masked to fade toward the lower left so the warm glow can sit where the planet is not. The current
file has a defect (§6a) and this is the prompt for its replacement.

> [style spine] A vast ringed body seen from close and slightly above, filling the frame, cropped by
> the top-right corner so its centre sits outside the composition. The body itself is matte and
> almost unlit — a dark sphere read only as a soft-edged absence against a faintly lighter field,
> its curvature legible from a single crescent of rim light along the upper-left limb. The rings are
> the subject: hundreds of fine concentric bands crossing the frame on a shallow diagonal, each band
> separated by dither rather than by line, the rings dense enough to moiré where they overlap the
> body. The lower-left third of the frame falls away to near-total black so type can sit over it.
> Still, silent, no motion blur on the body, everything soft.

**Size:** 2752×1536 (2× of 1376×768, ratio 1.79). **Negative:** Saturn, Jupiter, identifiable planet,
NASA photograph, stars, rockets, astronauts, sci-fi concept art, HDR, lens flare, glow that reads
blue, any colour, sharp ring edges.
**Lands in:** `.hero__planet` — replace the file, keep the name, no CSS change.

---

### 4.3 The `#start` card that is currently stock

`/img/enquiry-planet.webp` is a stock Saturn and §7 item 4 says plainly: *"A stock Saturn means
nothing."* It renders at only 436×240, so it needs character, not resolution.

> [style spine] A single dense knot of light trails, curled on itself like a fingerprint or a
> long-exposure photograph of a spinning point source. The trails spiral inward and crowd together
> at the centre until the middle is almost solid white-grey and the outer passes are thin enough to
> disappear into the ground. The whole form is off-centre, sitting high and right, with the lower
> left of the frame empty. Legible dither screen throughout, strongest where the trails cross.

**Size:** 2752×1536 (2× of 1376×768). **Negative:** planet, ring, sphere, galaxy, nebula, stars,
space, universe, cosmos, any colour, symmetry.
**Lands in:** `.post-card__img` slot 2 in `#start` — replace the file.

---

### 4.4 The texture family

Three textures carry the atmosphere, and they are load-bearing (§7 item 5 says keep them). These
prompts are for refreshing them or adding a fourth in the same family, not for replacing the system.

**`tex-hero`** — on the live home page this appears in exactly one place: the `#knowledge` card 1
`<img>`, rendered 666×346, cropped from a 1.49 file. (The stylesheet also carries it as a decorative
`background` on `.case-card__img` and on `.hero__tex`, but neither ever shows — the `<img>` covers
the first and no element on this page carries the second. Compose for the card.)
> [style spine] A turbulent field of light sweeping from the lower left to the upper right, like a
> long exposure of a city seen from a moving train and then reduced to a halftone. Density varies
> across the frame — heavy and near-solid in one corner, thinning to bare ground in the opposite —
> and the direction of the smear is unmistakable even though nothing in it is identifiable.

**`tex-closer`** — the `#portability` ground, 1440×929, and the `#start` card 1:
> [style spine] A slow, wide vortex seen from directly above, its arms too broad to read as a whole
> — only three or four bands crossing the frame, each one thick, each one dithered at the edges and
> solid at the centre. Deliberately unresolved: it should look like a fragment of something much
> larger, cropped arbitrarily, not like a complete spiral.

**`tex-noma`** — a portrait file (896×1200) that renders into a landscape box (436×240), so its
middle band is the only part a visitor ever sees:
> [style spine] A vertical curtain of parallel dither bands, hanging and slightly wavy, like a scan
> or a spectrogram rather than a photograph. **The composition must survive a hard landscape crop
> through its vertical centre** — that horizontal strip, about 40% of the height, is the whole image
> any visitor sees. Put the interest there and let the top and bottom be quiet.

**Size:** `tex-hero` 2528×1696; `tex-closer` 2752×1536; `tex-noma` 1792×2400 (2× each).
**Negative (all three):** colour, rainbow, oil slick, marble, smoke stock, clouds, water, landscape,
horizon, mountains, recognisable object, sharp focus point, HDR.

---

### 4.5 The three `#vision` visuals

`separates-{speed,direct,systems}.png`. Each is a 1024² (or 1200²) square rendered into a 638×725
box, and each ships with a `-src.jpg` beside it whose name suggests the pre-dither source — nothing
references those three, see §6a. These correspond to the three claims in the band, so the set has to
read as a set while differing.

> **`separates-speed`** — [style spine] Motion without an object: dozens of long horizontal streaks,
> each one starting solid at the left edge and dissolving into dither before it reaches the right,
> so the frame reads as something that has already gone past.
>
> **`separates-direct`** — [style spine] A single hairline rule crossing the whole frame corner to
> corner, perfectly straight and clean, with everything either side of it reduced to a coarse
> dither. The rule is the only unresoluted edge in the image and it is the subject.
>
> **`separates-systems`** — [style spine] A dense rectilinear mesh, rows and columns of fine dithered
> line all the same weight, with one small region near the centre resolving to a tighter, finer
> screen than the rest. Nothing is highlighted; the difference is only in the screen ruling, and it
> is the point of the image.

**Size:** 2048×2048 each. **Negative:** colour, icon, pictogram, arrow, gear, circuit board, network
diagram, nodes and edges, brain, neural, handshake, any literal depiction of speed or systems.

---

### 4.6 `schedule-nebula`

The `#knowledge` card 2. 1200×896, rendered at 1.93 — the widest crop on the page.

> [style spine] A soft monochrome nebula: a diffuse cloud of dithered light with no edge, densest in
> a broad band across the middle third and gone entirely by the top and bottom. Deliberately flat —
> atmospheric depth without any suggestion of a subject inside it.

**Size:** 2400×1792. **Negative:** galaxy, stars, planets, space photography, colour, purple, blue,
Hubble, telescope image.

---

### 4.7 The hero motion loop

`/video/donut.mp4` (1152×720, 815 KB, 16:10) with `donut.webm` and `donut-poster.jpg`. It renders at
436×748 with `object-fit: cover` — a tall, narrow window through a wide frame, so **the middle
vertical band is the only part that ever shows**, and the poster frame must be composed for it.

A still is the safe deliverable; a model producing a loop is a different toolchain. If a loop is
regenerated:

> [style spine] A single ring of dithered light rotating very slowly about its own centre, seen
> straight on. The rotation is continuous and seamless and the loop must close invisibly. Nothing
> else in frame is in motion. **Composed so a narrow vertical band through the centre of the frame
> holds the whole of the ring** — the left and right thirds will be cropped away.

**Size:** 1920×1200 (or 1152×720 to match), 8–12 s, H.264 + VP9, poster frame exported to JPEG at
1152×720. **Negative:** camera movement, zoom, pulsing, morphing, text, logo, colour, particles
flying outward, anything recognisable.

---

### 4.8 The Open Graph card — optional, and a decision rather than a prompt

`app/opengraph-image.tsx` generates a 1200×630 type-only PNG at build time and works. Nothing is
broken. This is here because it is the one place the site is seen **without** its stylesheet, and
because its comment (§1) is the standing objection to everything above.

If the owner wants it to carry imagery, the honest sequencing is: update that comment first, since
it would otherwise be asserting something no longer true, then generate a background.

> [style spine] A very quiet ground for type: the dither field almost entirely absent from the left
> two-thirds of the frame, present and slightly denser in the right third only, with the whole image
> held under 20% contrast so white text sits over it unambiguously. It must be usable as a
> background, which means it must not be interesting.

**Size:** 1200×630 exactly. **Negative:** high contrast, busy, centred subject, anything that would
compete with a 72 px headline.

---

## 5. What must never be generated

Not a style note. These are the `AGENTS.md` §3 line.

- **A Breno interface.** No dashboard, no sidebar, no search bar, no document list, no chat window,
  no graph view. There is no Breno screen that looks like whatever the model returns, and a
  plausible fake is exactly what §3 forbids.
- **Numbers.** No "1,035", no "83.3%", no "86 ms", no chart, no graph, no axis, no percentage. Every
  figure on this page is a number a reader might check, and §7 specifies four caveats that must sit
  beside any of them. A generated chart has no caveats.
- **Logos of other products**, apart from the real marks already in `/img/sources` and
  `/img/partners` — those are third-party brand assets under the documented exception in
  `AGENTS.md` §3, and inventing one is not the same thing.
- **People.** No faces, no portraits, no hands, no "team at work". The `authors/` directory holds
  exactly one real photograph, and it belongs to a real person.
- **The hidden surfaces.** Agents, routines, workflows, approvals, skills, artifacts, brands — §2 of
  `AGENTS.md` says built, tested and hidden. An image implying any of them is a leak.

---

## 6. Two things found while measuring

Recorded because both are checkable, and neither was known when §7 was written.

**a. Two "webp" files are JPEGs, and they are the same file twice.**

```
img/home-planet-poster.webp   magic bytes: ff d8 ff e0  (JPEG/JFIF, 300 dpi)   713,099 B
img/home-planet.webp          magic bytes: ff d8 ff e0  (identical, byte for byte)  713,099 B
```

Both parse as 1376×768 JPEG. `home-planet-poster.webp` is the one the hero loads; `home-planet.webp`
is referenced by **nothing that renders** — its only remaining mention in the repository is a
`data-live-dither="/img/home-planet.webp"` attribute in `src-original/page-content.html`, the
retained original source, and that hook has no consumer left in the app. So the hero's largest
visual is 713 KB of JPEG being served under a MIME type that says WebP — and it is duplicated
byte for byte. Encoding it as a real WebP, or as a `next/image` optimised asset, is a straight win
of roughly 500 KB on the first paint, and deleting the unreferenced duplicate is free. **This is a
defect, not a design question, and it is independent of anything in §4.**

The same sweep turns up three more orphans: `separates-{direct,speed,systems}-src.jpg`, 249 KB
between them, referenced by nothing in `src/content/` or `app/`. Their names suggest the pre-dither
source artwork, so they may be worth keeping deliberately — but nothing loads them.

**b. `tex-noma.png` is a portrait file in a landscape box.** 896×1200 rendered into 436×240 — a
`cover` crop that discards about 60% of the file's height. Either the file should be recomposed for
the box (§4.4) or the box should be allowed to be taller. Right now roughly two thirds of a 526 KB
asset is downloaded and never displayed.

---

## 7. Dropping a result in

1. Export at the size named in the prompt, PNG for flat diagrams and WEBP (real WEBP, not a JPEG with
   the extension) for photographic texture.
2. Keep the existing filename where the slot already has one — nothing in the CSS needs to change.
3. New slots only: add the reference to `breno.css` with the same `[data-astro-cid-lcdefpme]`
   qualifier the neighbouring rules carry, for the specificity reason set out at the top of that
   file.
4. `apps/landing` is statically prerendered — `/` is `○ Static`, so **the content is baked at build
   time and a running dev server will not pick up an asset swap without a rebuild.** Verified the
   hard way once already.
5. Nothing generated goes into `public/img/` named after something it is not. See §6a.

---

## 8. What I did not do

- **I generated nothing.** These are prompts; no image model was run, and no file in `public/` was
  added, replaced or renamed.
- **I did not act on §6a or §6b.** Both are defects, both are one-line fixes, and both are outside
  what was asked.
- **I did not resolve the OG comment.** §4.8 puts the decision in front of the owner rather than
  quietly overwriting a documented design position.
- **The numbers band (§7 item 3) gets no prompt on purpose.** It is blocked on the four caveats in
  §7, not on artwork — a generated image cannot solve it and would make it worse.
