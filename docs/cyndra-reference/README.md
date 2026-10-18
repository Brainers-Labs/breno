# Cyndra UI reference — replica spec for Breno

> **The `frames/` folder was removed on 2026-10-18** (101 JPGs, 7 MB, unreferenced by any code). They stay in git history: `git log --diff-filter=D --name-only -- docs/cyndra-reference/frames` finds the removing commit, and `git checkout <that commit>^ -- docs/cyndra-reference/frames` brings them back. The tables below still name frames for reference.


Source: product owner's screen recording of app.cyndra.ai, 2026-09-30 (7m56s, 1438×844, no narration).
`frames/` holds 101 scene-change frames named `t<seconds>s_<n>.jpg`. Open the frame itself
whenever you build a screen — this document is the map, the frames are the truth.

## Product owner's mandate (verbatim intent)

- The Breno web app UI must look like Cyndra "200%": same structure, layout, visuals, pages,
  sections, flows. No deviations from Cyndra's structure will be accepted.
- **Exception: colors.** Use Breno's own palette (DESIGN.md + `apps/web/tailwind.config.ts`), never
  Cyndra's monochrome. Mapping rules below.
- Features Cyndra has that Breno lacks must be **built for real** (backend + BFF + UI), not mocked.
- Features Breno has that Cyndra doesn't show must be **placed into the Cyndra structure** (see
  "Where Breno-only features go").

## Color mapping (Cyndra → Breno tokens)

Cyndra is black/white/gray. Translate by role, using only tokens in `tailwind.config.ts`:

| Cyndra | Breno |
|---|---|
| Page background (white/very light gray) | `bg-canvas` |
| Cards, panels, modals (white, 1px light border, ~12px radius) | `bg-surface border border-hairline` |
| Recessed fills, skeletons, chip background | `bg-surface-subtle` |
| Primary black pill button ("New agent", "Create routine", "Next") | `bg-action-primary text-action-primary-text hover:bg-action-primary-hover` |
| Active sidebar item (black pill, white text) | `bg-action-primary text-action-primary-text` |
| Selected tab / filter chip (black pill) | `bg-primary text-canvas` (inverted pill) |
| Body text / headings | `text-primary` |
| Secondary text, descriptions | `text-secondary` |
| "New" badge | `bg-brand-soft-mint text-primary` |
| Credits number accent (orange in Cyndra) | `text-action-primary` |
| Integrations hero banner (blue gradient behind logos) | `bg-gradient-aurora-amber` / `bg-gradient-aurora-purple` blend on `bg-surface-subtle` |
| 3D grayscale illustrations (stat cards, empty states, onboarding) | Breno-palette illustrations (SVG/PNG in `apps/web/public/illustrations/`), same placement and size |

Dark mode exists in Cyndra (moon toggle, sidebar footer; see `t461s_0098`/`t465s_0099`). Breno tokens
already flip with `.dark`.

## Global shell (every app screen)

Reference: `t025s_0005.jpg` (full res), any frame after `t017s`.

- **Left sidebar, fixed, ~230px**, white surface, right hairline border.
  - Header: square logo mark + workspace name ("Cyndra") + user name below (truncated), chevron
    (workspace switcher), collapse-sidebar icon at far right.
  - "Chats" section label with collapse chevron; under it **New Chat** (pencil icon, shortcut hint `⌘⇧O`)
    then the chat history list.
  - Nav items (icon + label, ~30px rows, rounded pill when active):
    **Agents, Integrations, Routines, Workflows, Skills, Teach Cyndra [New], Knowledge, Artifacts [New],
    Brands, More**.
  - Footer: **Credits card** (label "Credits", big number `0` in accent, "≈ $0.00", "⚡ Choose plan" link,
    decorative coin illustration), then a row: "Signed in" · bell icon · moon (theme) icon · avatar.
- **Main area**: centered content column (~680–720px wide at this viewport), generous top padding.
  - Page header: H1 (~24px semibold) + one-line description in secondary text; right side: optional
    toggle group / secondary button + primary pill button + small "?" help icon that reopens the
    page's onboarding modal.
- **Onboarding modal per page** ("How X works"): opens on first visit; large illustration area on top,
  title + 2–3 line body, dot pager bottom-left, Back / Next (last step: "Got it" / "Go"), close ✕.
  Present on Routines, Workflows, Knowledge, Artifacts, Brands (and likely others).
- **Empty states**: centered inside a large hairline-bordered card: small circular icon, bold title,
  one-line description, primary pill button (and sometimes secondary text buttons).

## Screen index

| Frames | Screen | URL |
|---|---|---|
| t000 | Marketing landing (hero "Put AI agents to work across your enterprise", logo strip) | cyndra.ai |
| t007 | Sign-in (split screen: form left, headline right) | app.cyndra.ai/sign-in |
| t017–t054 | **Agents** list (empty) | /dashboard |
| t038–t046 | **Create an agent** | /dashboard/agents/new |
| t062–t092 | **Integrations** – Browse (banner + Popular + full catalog scroll) | /dashboard/integrations |
| t094 | Integrations – Installed (empty) | |
| t098, t130 | Integrations – MCPs | |
| t106–t122 | Integrations – Business brain tab + "Connect a business brain" modal | |
| t139 | Integrations – category filter (Development) | |
| t147 | Integrations – search, no results ("Clear search") | |
| t156–t188 | **Routines** (onboarding modal, List/Calendar/History, Create routine modal) | /dashboard/scheduled-tasks |
| t196–t220 | **Workflows** (onboarding modal, Workflows/Approvals tabs, Pending/History) | /dashboard/workflows |
| t226–t268 | **Skill library** (toolkits, categories, skill cards, New skill form, Upload folder) | /dashboard/skills |
| t271–t284 | **Teach Cyndra** (record screen with tab picker, or upload) | /dashboard/teach |
| t289–t323 | **Knowledge** (onboarding, empty, Add to knowledge: Upload files / Add link / Add text) | /dashboard/knowledge |
| t324–t359 | **Artifacts** (onboarding, empty with ideas) | /dashboard/artifacts |
| t364–t380 | **Brands** – Brand profiles (onboarding, illustration, extract from URL) | /dashboard/brands |
| t388–t396 | More → **Team** (members, role descriptions, permission matrix) | /dashboard/team |
| t404 | More → **Audit** | /dashboard/audit |
| t412–t420 | More → **Analytics** | /dashboard/analytics |
| t428 | More → **Billing** | /dashboard/billing |
| t436–t475 | More → **Settings** (Workspace, Security, Notifications, Your AI accounts, White label; dark mode) | /dashboard/settings?tab= |

## Per-screen spec

### Agents (`t025s_0005`)
- Header: "Agents" / "0 agents available to you"; button "+ New agent".
- Three stat cards in a row: **Total agents** (0, "Available to you"), **Running** (0, "Live right now"),
  **Messages** (0, "All time"); each with a large illustration bleeding off the right side.
- Below: big empty-state card "No agents yet / Deploy your first AI employee in under a minute. Name it,
  tell it what you need, and start chatting." + "+ Create your first agent".

### Create an agent (`t038s_0008`, `t046s_0009`)
- Top bar replaces page header: breadcrumb "Agents / New", right "Cancel" + refresh icon.
- Title "Create an agent" / "Describe the job in your own words. Connect apps and add skills after it's created."
- Left column card "What should it do? — Pick an example or write your own." 3×2 template tiles:
  Customer support, Inbox and calendar, Sales follow-up, Research and briefs, Social posts,
  Operations and tasks (icon + title + one-line description).
- "What makes good instructions?" box: three numbered tips (Main job / Tone of voice / Handoff rules).
- Instructions textarea below.
- Right column: **live preview card** — avatar, name "Assistant", status line ("Needs a plan"),
  Instructions summary, Approval ("Always asks first"), Who can see it ("Just me"), Where to chat ("Web chat").
- "After you create it" numbered list: Chat with it here / Connect apps and channels (Slack, WhatsApp,
  Telegram, Discord, Microsoft Teams, LINE, Google Chat) / Stay in control (approval before send/delete/pay).
- Sticky bottom bar: left text, right primary "Choose a plan to continue →" (Breno: "Create agent" when
  the wallet allows; coin-gated otherwise).

### Integrations (`t085s_0039`, `t094s_0042`, `t098s_0043`, `t106s_0044`, `t122s_0046`, `t147s_0050`)
- Header "Integrations" / "Connect apps your agents can read from or act in."; right: search
  "Search 1008 integrations…".
- Tabs (pill group): **Browse · Installed · MCPs · Business brain**.
- Browse: category chips All, CRM, Communication, Development, Email, Finance, Marketing, Productivity,
  Analytics + overflow dropdown + "All status" dropdown. Hero banner: 2 rows of app logo tiles on a
  gradient. "Popular" section then the full catalog: 2-column list rows (logo, name, one-line
  description, category caption, chevron on hover).
- Installed empty: icon + "No connected apps yet / Nothing is connected to this workspace. Open Browse,
  pick an app, and connect the account your agents should use." + "Browse integrations".
- MCPs: "Your MCPs — Connect a tool from its secure website, then choose which agents can use it." +
  "+ Connect an MCP"; empty "No MCPs yet…"; footer card "Don't see your tool here? We can connect to any
  tool that exists." + "Request integration ›".
- Business brain: explainer + "Connect business brain" button; modal fields Connection name, API base URL
  (OpenAI-compatible), Model ID, API key; Cancel / "Save and test".
- Search no-results: "No integrations found / Nothing matches "x". Try a shorter word…" + "Clear search".

### Routines (`t156s_0052`, `t164s_0053`, `t172s_0054`, `t180s_0055`)
- Onboarding "How routines work" (3 steps; last: "It runs without you").
- Header "Routines" / "Scheduled jobs and reminders"; right: segmented **List · Calendar · History**,
  "+ Create routine", "?".
- List: search + Status dropdown, "All routines 0" counter; empty card; footnote "Results appear here
  after a routine runs."
- History: "History 0", empty "No history yet".
- Create routine modal: Routine title (counter 0/120) with **Prompt ideas** chips (Daily — Morning standup
  & priorities, Weekly — Weekly metrics & progress digest, Inbox — Daily inbox & alert triage, Uptime —
  Service uptime & health check); "What should the agent do?" textarea ("Use @ for apps, / for skills");
  When: Daily at 10:00 + Recurring toggle, "Next run: Tomorrow 10:00 (tz)"; Agent picker; Cancel / Create.

### Workflows (`t196s_0057`, `t212s_0059`, `t220s_0060`)
- Onboarding "How workflows work" (Describe it in plain words → plan diagram; You stay in control).
- Header "Workflows" / "Create repeatable work, run it when you need it, and keep the result in one place."
  + "+ New workflow".
- Tabs **Workflows · Approvals**; "All agents" filter.
- Approvals → sub-tabs Pending / History; "Waiting for your decision" explainer; empty "No approvals waiting".

### Skill library (`t226s_0061`–`t268s_0068`)
- Header "Skill library" / "Browse skills available in your library, then enable the right ones for each
  agent."; right: "Knowledge base" (book icon) + "+ New skill".
- Search; tabs **All skills (82) · Custom skills (0)**; count at right; category chips with counts.
- Toolkit cards (large image, title, description, "27 skills included", "Install").
- Grouped sections (heading per category) of skill cards: icon, title, description, category caption,
  "Enable for agent".
- New skill page: Upload folder / Cancel / Create skill; "Recommended: let your agent build this skill for
  you" banner; Name, Description, Category; **SKILL.md** editor with Markdown/Preview toggle;
  side cards "New to skills?" and "How agents use this".

### Teach (`t271s_0069`–`t284s_0072`)
- "Teach Cyndra — Show Cyndra a workflow once: record your screen and narrate as you go."
- Two big options: **Record your screen** (Start recording → browser tab/window/screen picker with tab
  audio) and **Upload a recording**; then a 3-step strip: Record / Cyndra watches & drafts / Review and approve.

### Knowledge (`t289s_0073`, `t305s_0075`)
- Onboarding "How the knowledge base works".
- Header "Knowledge" / "Upload your company documents so your agents can answer from them." +
  "+ Add to knowledge ▾".
- Empty card: "Nothing here yet" + **Upload files · Add link · Add text**, "You can also drag and drop files
  anywhere on this page."

### Artifacts (`t324s_0079`, `t359s_0084`)
- Onboarding "How artifacts work — Pages, reports, and charts your agents make" (Your AI employee makes a page…).
- Header "Artifacts" / "Web pages, reports, and dashboards your agents publish. They are private to your
  workspace until you share them."
- Empty: illustration, "No published artifacts yet", "Open your agents" + "How artifacts work";
  "Ideas your agent can build & publish": Live KPI Dashboard, Project Report, Comparison Table (copy prompt).

### Brands (`t364s_0085`–`t380s_0087`)
- Onboarding "How brand profiles work — Start from your website".
- Header "Brand profiles" / "What your agent needs to stay on brand: visuals, voice, and what you sell."
- Hero illustration; card "Create your first brand profile — Paste a website. We pull your logo, colors,
  fonts, business, and pricing…" URL input + "Extract"; "or set it up manually".

### More menu
Team, Audit, Analytics, Billing, Settings (each its own page under /dashboard/*).

- **Team** (`t396s_0089`): Members list (avatar, name, email, role pill); "What each role can do" —
  Owner, Super admin, Admin, Member, Viewer with one-line descriptions; permission matrix table (rows:
  Agents, Connected apps, Workflows, Team, Billing, Routines; cols: roles; cells All / Some / —).
- **Audit** (`t404s_0090`): "Append-only protection" badge, hero "Know what changed, and why." with
  Viewing / Latest event / Access / Page; stat cards Events shown, Warnings, Critical, Actors;
  "Find an event": time window 7/30/90 days/All time, search, activity, actors, severity; Activity history.
- **Analytics** (`t420s_0092`): usage chart, "Team usage — Credits per member in this range",
  "Details — Calls and spend breakdown": By agent / By category.
- **Billing** (`t428s_0093`): Auto top-up toggle, Recent transactions, Invoices, Bulk download invoices
  (From/To dates, Fetch invoices).
- **Settings** (`t436s_0094`–`t475s_0101`): tabs Workspace (Identity, Workspace name), Security (data
  retention + legal hold, Multi-factor authentication, Active sessions with Revoke, Danger zone delete
  workspace with typed confirmation), Notifications, **Your AI accounts** (use credits vs your own
  Claude/ChatGPT/API keys, ordered fallback, "Connect Claude" card), **White label** (apply for access,
  4 benefit bullets, "Apply for white label access" + "Book a setup call").

## Feature comparison

### Cyndra has, Breno lacks (build these for real)
1. **Artifacts** — agent-published pages/reports/dashboards, private until shared, share link.
2. **Brand profiles** — extract logo/colors/fonts/voice/products from a URL; manual setup; agents use it.
3. **Business brain** — external OpenAI-compatible endpoint registered as a private expert agents consult.
4. **Integrations catalog** (~1000 apps, categories, status filter, Installed tab). Breno has Nango +
   governed MCP; it lacks the browsable catalog. Source the catalog from Nango's provider list.
5. **Skill library / toolkits** — installable toolkit bundles, categories, "Enable for agent", SKILL.md
   authoring, Upload folder. Breno has versioned skills + approval; add library + SKILL.md format on top.
6. **Per-page onboarding modals** ("How X works").
7. **Agent creation flow** with templates, live preview, channel list.
8. **Routines Calendar + History views**, prompt ideas, `@app` / `/skill` mentions.
9. **Team permission matrix** + Super admin role (Breno backlog: custom roles).
10. **Security settings**: retention/legal hold, MFA enforcement, active sessions + revoke, delete workspace
    (Breno backlog: 2FA enforcement, sessions UI).
11. **Your AI accounts** — bring-your-own Claude/ChatGPT/API keys with ordered fallback before credits.
12. **Billing**: auto top-up, invoices, bulk invoice download.
13. **White label** application flow.
14. **Sidebar credits widget**, chat history in sidebar, theme toggle in sidebar footer.

### Breno has, Cyndra doesn't show (keep — Breno's edge)
Temporal memory (supersede, decision lineage), commitments, people/decisions/projects model, knowledge
graph, provenance/citations/trust & conflicts, sensitivity labels & governance policies, knowledge spaces,
captures (voice/photo), meetings, timeline, review queue, governed MCP gateway with per-tool review,
policy-based approvals with risk registry, AI access (Breno as an MCP server for Claude/Cursor), API keys,
events/triggers, plugins, compliance, native iOS/Android apps, coin wallet with Nigeria rail.

## Where Breno-only features go (inside the Cyndra structure)

Sidebar keeps Cyndra's exact order; Breno adds **one** item, **Memory**, between Knowledge and Artifacts,
styled identically (it is Breno's core product and has no Cyndra equivalent).

| Breno feature | Placement |
|---|---|
| Ask/search with citations, assistant | **New Chat** + Chats list (answers render citations/trust inline) |
| Library, documents, captures, meetings | **Knowledge** (Add to knowledge ▾ gains Record voice / Photo / Meeting; list shows all sources) |
| Memory, timeline, commitments, decisions, graph, review queue | **Memory** (tabs: Memory · Timeline · Commitments · Graph · Review) |
| Approvals inbox | **Workflows → Approvals** (exactly where Cyndra puts it) |
| Governed agents, agent versions | **Agents** |
| Nango integrations, connectors/sync sources, governed MCP | **Integrations** (Browse/Installed/MCPs/Business brain) |
| Skills versions & approval, Teach Breno | **Skills**, **Teach Breno** |
| Spaces, Governance (policies, sensitivity labels), Trust | **More** → Spaces, Governance, Trust |
| Members/roles | More → **Team** |
| Audit, Usage | More → **Audit**, **Analytics** |
| Wallet/coins | More → **Billing** + sidebar Credits card |
| AI providers | Settings → **Your AI accounts** |
| AI access (MCP server), API keys, events, plugins, compliance | Settings → new tabs after White label: **Developers** (API keys, AI access, events, plugins), **Compliance** |
| Notifications | Sidebar footer bell |
| Profile | Avatar menu |

## Non-negotiables carried from the repo
- Never call Breno a "second brain" or "AI assistant/chatbot" (AGENTS.md). Cyndra's "AI employee" copy is
  fine for agents; Breno is the "Intelligence Layer".
- Replace "Cyndra" with "Breno" in all copy.
- No fake functionality: every button must work end to end or not exist.
- Don't edit `apps/mobile` (superseded Expo WIP). Don't read `.env` / `keys.md`.
