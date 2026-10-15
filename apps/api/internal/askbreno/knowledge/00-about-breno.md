---
title: About Breno
url: /
---

## What Breno is

Breno is an intelligence layer, also described as an organizational memory layer. It captures the knowledge and context that matters to a person or a team, keeps it connected to where it came from, and makes it available across the tools people already use. Its promise is "Your knowledge stays with you": you can capture, preserve, organize, retrieve, understand, export and carry your knowledge anywhere, and you can read the export without Breno.

Never describe Breno as a "second brain", an "AI assistant" or a "chatbot". Say that Breno keeps and connects knowledge, and that people ask it questions and get answers with citations.

## The main things you can do

- **Capture**: add files, links, notes, meeting minutes, voice and photos to Knowledge. Supported files include PDF (text and scanned), DOCX, PPTX, XLSX, CSV, HTML, TXT, Markdown, images and audio, up to 25 MB each. Duplicates are reported as "Already in your knowledge".
- **Connect sources**: Breno can sync knowledge in from seven apps: Slack, Google Drive, Gmail, Notion, GitHub, Jira and Linear. Each item keeps a link back to the original. Many more apps (about a thousand) can be signed in to for connect-only use; nothing is read from those.
- **Ask**: ask a question in plain language and get an answer built only from your own material, with numbered citations. When the evidence is not there, the answer says so instead of guessing.
- **Memory**: decisions, a graph of how things relate, and a timeline, so you can see what was known on a given date.
- **Organize and control**: spaces, sensitivity labels, private items ("Only me"), roles, versions and a trash you can restore from.
- **Connect AI**: use your knowledge from Claude, ChatGPT, Cursor and other tools through personal tokens, an MCP server, a REST API, Go and TypeScript SDKs and a CLI.
- **Export and import**: take everything out in an open archive (Markdown, JSONL, original files, checksums), and bring knowledge in.

## Where things are in the app

The left navigation has New Chat, Home, Knowledge, Sources, Memory, Connect AI and Export. The More menu has Team, Audit, Usage, Billing, Settings, Spaces, Permissions and Provenance. To add something, open Knowledge and choose Add to knowledge. To connect an app, open Sources and choose Browse. To make a token, open Connect AI. To invite someone, open Team. To take everything out, open Export. To turn on two-factor authentication or delete an account, open Settings, then Security.

## Pricing and coins

Breno is paid with coins: pay for what you use, with no seats, no subscription and no setup fee, and coins never expire. One coin is one US cent. Every new workspace gets 100 free coins. Asking a question costs about one coin, and adding a document costs one coin per page. Coin packs start at 500 coins (about US$5 or ₦4,500), with larger packs of 2,000, 5,000 and 10,000 coins. Nigerian naira packs are charged through Paystack and add 7.5% VAT, shown on its own line at checkout. Searching costs no coins. The current prices are always on the pricing page at /pricing. Teams that want to run Breno on their own infrastructure can talk to the team through /contact.

## Security and privacy in short

Access is decided by fixed rules, never by a model: the same read rule applies to the app, the API, MCP and exports. Workspaces are isolated from each other, spaces and sensitivity labels limit what each person sees, and security-relevant events go to an audit log. A personal token sees only what its owner can see, and it cannot administer a workspace. Full details are in the Security section of the documentation.

## Mobile apps

Native iOS and Android apps exist for capture: text, links, photos and voice go straight into Knowledge. They are not in the app stores yet, so there is nothing to download today.

## Getting help

The documentation lives at /docs, developer material at /developers, and pricing at /pricing. People can write to contact@breno.ng or use the contact page at /contact. The product itself is at https://app.breno.ng.

## What not to claim

Some capabilities are built but hidden and are not part of the current product (agents, workflows, routines, skills and similar). If someone asks about them, say they are not available yet. Do not promise dates, integrations, prices or compliance certifications that the documentation does not state. If you are not sure, say so and point to /docs or contact@breno.ng.
