# Five-Minute Demo

A local, end-to-end demo that does not require a model key for the core path.

## 1. Start

```bash
pnpm install --frozen-lockfile
make up
cp .env.example .env
pnpm dev:api
pnpm dev:web
```

Open `http://localhost:3000` and sign in with the seeded dev account
(`admin@company-brain.dev` / `password123`).

## 2. Knowledge path

1. Upload a PDF or Markdown file under **Knowledge**.
2. Wait for processing; open the item and show the extracted text and source.
3. Search for a phrase from the document; show the cited result.
4. Export the workspace; show that the archive contains the document.

## 3. Memory path

1. Open **Memory**; show the remembered facts and decisions.
2. Capture a note, then show it in Knowledge and search.
3. Show the graph view for an entity if the Neo4j container is healthy.

## 4. Governance path

1. Open **Inbox**.
2. Show a pending approval (create one with `capture_note` over MCP if the
   inbox is empty).
3. Approve it; show the audit entry and the resulting knowledge item.
4. Reject another; show that nothing was written.

## 5. Employee path (needs a model key)

1. Start OpenCode with `BRENO_MCP_TOKEN` and the Gemini key.
2. Set `OPENCODE_URL` and restart the API.
3. `POST /api/v1/harness/sessions` with a small coding task.
4. Show the session, the event trace, the `request_approval` pause, the Inbox
   decision and the PR that is opened — never merged.

## What to say

- This is a Company OS: the knowledge layer is the substrate, not the product.
- Every read is governed by one rule; every write is checked twice.
- Employees are versioned definitions with a tool/risk ceiling.
- Critical steps stop for a human; the coding employee can only open a PR.
- The model is replaceable; the company model, memory, policy and audit are
  Breno's.
