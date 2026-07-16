# Enhancing Personal Experience Plan — the sirmX Personal Edition

**Status:** Ratified direction 2026-07-15. Personal and Organization are two
**editions of one substrate** (an individual is an org-of-one — same schema,
RLS, pipeline; feature flags gate the surfaces). Registration asks one
question: *for myself* or *for my team*. Personal ships **Free + Pro**;
Organization ships **Basic + Pro** (no free tier). Standing rulings:
free-plan usage caps are mandatory economics; **cloned voices** and
**augmented browsing** are deferred to Pro/post-launch (consent and privacy
work first). House rule unchanged: live proof per phase gate.

This plan covers only what is **missing** for the personal edition — the
inventory showed ~half the Recall 2.0 reference set already exists in the
core (entities > tags, cited chat, graph + time travel, LLM registry, API +
MCP, uploads, metering). We build the gap, not the overlap.

**Positioning line (keep in every design review):** the personal edition is
"your second brain **with receipts**" — citations, provenance, and time are
the wedge; parity features are table stakes, not the product.

---

## PE0 — Editions & plans (fuses with T0 identity)

- Registration flow gains the personal/organization fork (personal auto-
  creates the org-of-one silently; user never sees "organization").
- `account_type` (personal|organization) + `plan` (free|pro|basic) on the
  org; feature-flag service (H5.3) gains plan-aware gates.
- Free-plan caps enforced via existing usage metering (H5.4): saves/month,
  media-transcription-minutes/month, chats/day (numbers are pricing work —
  placeholders 100 / 120 min / 50 until the founder prices).
- Personal navigation shell: hide governance/spaces/admin surfaces for
  personal accounts; "Cards" becomes the home.
**Gate GPE0:** a stranger registers as personal on Free, hits a cap, sees an
honest limit message with an upgrade path; an org registrant never sees the
personal shell (and vice versa).

## PE1 — Capture everything (ingestion gap)

1. **Universal URL saver** — one endpoint `POST /capture {url}`:
   - **Articles/news:** readability extraction (strip boilerplate) → pipeline.
   - **Wikipedia:** API-based clean fetch.
   - **YouTube:** official transcript/captions retrieval; fall back to audio
     transcription when captions are off (counts toward media minutes).
   - **Podcasts (Apple/Spotify links):** resolve to the RSS/audio source →
     Whisper-class transcription (metered); Spotify exposes no transcript
     API — we say so in the UI rather than pretend.
   - Every capture stores source URL as provenance; summaries cite it.
2. **Summarization with depth selector** — concise|detailed|full-notes as a
   pre-processing choice; map-reduce chunking already proven on the pipeline
   (4-hour transcripts are a chunking parameter, not a feature).
3. **Bulk import** — browser-bookmarks HTML upload + folder-of-files upload;
   batch queued through the same capture endpoint with a progress surface.
4. (Uploads for pdf/txt/md already exist — docx too, a bonus over the list.)
**Gate GPE1:** one YouTube video, one podcast episode, one news article, one
Wikipedia page, and a 200-bookmark file all captured; each yields a summary
whose citations resolve; the media minutes meter visibly advances.

## PE2 — Cards & notebook (the personal UX gap; biggest frontend build)

1. **Card model:** every captured item is a card (summary + user notes +
   tags + source). Cards grid/list toggle, multi-axis sort (updated, created,
   connection-count, A–Z), read-time estimate, global search hotkey (⌘/).
2. **Notebook editor:** adopt **TipTap** (battle-tested, MIT) — slash
   commands, markdown, tables, checklists, code blocks. We do not hand-roll
   an editor.
3. **Reader view:** time-coded transcript pane synced side-by-side with the
   summary; clicking a timestamp cites back to the exact segment (our
   provenance story, applied to media).
**Gate GPE2:** capture → edit notes with slash commands → reopen next day —
content intact; a timestamp click in reader view highlights the transcript
segment that a summary sentence cites.

## PE3 — Personal chat (the interaction gap)

1. **Single-card chat:** Ask Brain scoped to one document (retrieval
   filtered by doc id — small seam change).
2. **`@` referencing:** inline card injection into any chat (typeahead over
   card titles; injects that card's chunks into the context budget).
3. **Tri-route chat:** *My brain* (default, cited) / *Web* (new: live web
   search via a search API — provider decision below) / *Both* (merged
   context, sources labelled BRAIN vs WEB — provenance discipline extends to
   the internet, we never mix them silently).
4. **Model selector** — surfaces the #74 registry per chat, plus
   "auto" (complexity-routed) later.
- Decision needed (CTO default): web search provider = Brave Search API
  (cheap, clean licensing); founder can overrule.
**Gate GPE3:** the same question asked in all three routes returns visibly
different, correctly-labelled sourcing; an `@`-referenced card changes an
answer and appears in its citations.

## PE4 — Capture at the edges (extension + WhatsApp + social)

1. **Browser extension (MV3, Chrome first):** one click = save page (readable
   extract), with tag + depth picker; auth via the existing session. Firefox
   after gate.
2. **WhatsApp capture bot:** WhatsApp Business Cloud API number — users
   forward links, text, voice notes (transcribed, metered) to their brain.
   Honest constraint stated in-product: personal WhatsApp has no read API;
   forwarding-to-bot is the mechanism. **Founder dependency:** Meta business
   app + verification.
3. **Social capture pattern:** mobile share-sheet (rides the V3 mobile app)
   + the WhatsApp bot cover "save from anywhere"; no feed scraping, ever.
**Gate GPE4:** save an article from the extension and a voice note from
WhatsApp; both are answerable (with citations) within two minutes.

## PE5 — Retention & delight (the learning gap)

1. **Spaced repetition:** review queue with SM-2-class scheduling over cards
   the user marks *learn*; daily review surface.
2. **Quizzes:** generated from selected cards; shareable read-only quiz links.
3. **TTS:** summaries read aloud (standard voices; provider behind a flag —
   cloned voices stay deferred pending consent design).
4. **Auto-translation:** summary in the user's preferred language at
   generation time (LLM translation; original always kept).
5. **Markdown ZIP export:** full-fidelity portability (cards → clean .md +
   assets manifest) — freedom as a feature; builds on DSR export.
**Gate GPE5:** a card learned via two review cycles resurfaces on schedule;
a shared quiz is playable logged-out; an exported ZIP re-imports losslessly.

---

## Deferred (explicitly, with reasons)

| Feature | Why deferred | Unlock condition |
|---|---|---|
| Custom cloned voices | consent/deepfake risk + per-char cost | recorded-consent flow designed; Pro pricing set |
| Augmented browsing | reads all browsing; privacy policy + local-first design needed | extension phase 2 + published data policy |
| Auto model smart-switch | needs routing telemetry | after GPE3 usage data |

## Dependencies on the founder

Meta/WhatsApp business verification · web-search API key (Brave default) ·
TTS provider key · Free-tier cap numbers and Pro pricing · (unchanged from
T0: Google/GitHub OAuth + Resend).

## Sequencing vs the sirmX V1 plan

PE0 fuses with T0 (one registration build). PE1–PE3 then lead, because
capture+chat is the personal product's heartbeat; T-workstreams that share
the substrate (T1 token metering, T3 playbooks, T5 continuity/threads)
continue in parallel and benefit both editions. PE4's mobile leg lands with
V3 clients. The brand transition (B1–B5) applies to the personal shell as it
ships — new surfaces are born monochrome.
