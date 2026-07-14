# Landing Page Brief — "The coworker that never forgets" (V5, buildable earlier)

**Founder direction:** a landing page in the spirit of claude.ai — Claude is
the inspiration for how this product should *feel* to use.

**Legal/brand note first, because it protects us:** we take Claude's design
*virtues* — calm, warmth, clarity, restraint, confidence without hype — and
none of its *assets*. No Anthropic copy, logos, illustrations, color codes,
or layout tracing. "Exactly like" would be a trademark/trade-dress problem
and would read as derivative to the exact investors we want. "Unmistakably
influenced, obviously its own" is the bar. (Naming note: the public name is
pending clearance — the page ships under the cleared name, never "BrainOS".)

## What actually makes that design language work (steal these principles)

1. **One idea per screen.** Each scroll section makes a single claim and
   proves it. No feature-grid walls.
2. **Warm neutrals over tech-dark.** Paper/cream background, one confident
   accent (we own indigo in-app already), dark mode as an equal citizen —
   our product UI is already dual-theme.
3. **Serif display + humanist sans body.** Editorial, human, unhurried —
   the anti-"AI hype" typography.
4. **Show the product truthfully.** Real screenshots (Knowledge Map, cited
   answer, time-travel slider, review queue) — never mocked screens. We are
   the "live proof" company; the landing must be too.
5. **Motion as punctuation** — one restrained hero animation, nothing
   autoplaying below the fold.

## Page structure & copy skeleton

1. **Hero.** H1: *"Your organization already knows the answer."* Sub: *"—
   it's just scattered across ten tools and three ex-employees. [Name] is
   the coworker that never forgets: grounded answers from your company's
   own knowledge, with receipts."* CTA: **Start free** (individual, V0
   self-serve) · secondary: **Book a demo** (org).
2. **Proof strip.** A real cited answer, animating the citation → source
   chunk. Our single most differentiating 8 seconds.
3. **Three claims, three sections** (mirror the trust wedge):
   - *Evidence*: every answer cites its sources — or refuses.
   - *Learning*: correct it once; it stays corrected (the GLM→Qwen story,
     anonymized).
   - *Time*: ask what the company knew last March (time-travel demo GIF).
4. **Coworkers section** (V2 feature, marked "coming soon" until GV2 —
   honesty applies to marketing).
5. **Governance section** for the org buyer: spaces, labels, the salary
   example as a visual ("same question, two employees, two right answers"),
   SSO/on-prem badges.
6. **Security & sovereignty strip:** RLS, encryption, on-prem, "only LLM
   calls leave — or nothing does."
7. **Pricing** (V5): Free individual / Pro / Team / Enterprise.
8. **Footer:** docs, API/OpenAPI, MCP, status, compliance.

## Implementation notes

- Lives in `apps/web` as public routes (`/`, `/pricing`, `/security`) —
  same Next app, static-generated, no auth bundle leakage into the public
  chunks.
- Screenshots generated from the live demo org via a scripted capture (so
  they refresh honestly per release).
- Lighthouse ≥ 95 across the board as the merge gate; the landing *is* a
  performance claim.
- A/B nothing at launch; ship one confident page.

## Acceptance (part of GV5)

A stranger lands, understands the product in <30 seconds, starts free with
Google login, and reaches their first grounded answer without human help —
the same journey GV0 proves at the API level, proven at the marketing level.
