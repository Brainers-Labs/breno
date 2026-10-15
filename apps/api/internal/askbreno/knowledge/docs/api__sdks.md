---
title: SDKs
description: The Go and TypeScript clients for the public API, with examples, and what they do and do not cover.
---

Two SDKs cover the public API. Both live in the Breno repository and are tested against the OpenAPI document's schemas.

| SDK | Location |
|---|---|
| TypeScript | `packages/sdk-ts` (`@brainers/sdk-ts`) |
| Go | `packages/sdk-go` |

> [!NOTE]
> These are in the repository. This page does not claim they are published to a package registry; check the repository for how to add them to your project.

## TypeScript

```ts title="List, ask and capture"
import { BrenoClient, RateLimitError } from '@brainers/sdk-ts';

const breno = new BrenoClient({
  baseUrl: 'https://<your-breno-host>',
  token: process.env.BRENO_TOKEN!,
});

for await (const doc of breno.iterateDocuments({ owner: 'me' })) console.log(doc.title);

const answer = await breno.ask('What is our refund policy?');
answer.evidence.forEach((c) => console.log(c.source?.url ?? c.document_id));

await breno.captureNote('Standup 8 Oct', '- shipped the REST API');
```

`RateLimitError` is thrown when a request is rate limited (`429`).

## Go

```go title="Iterate and export"
c := client.NewClient(client.Config{
	BaseURL: "https://<your-breno-host>",
	Token:   os.Getenv("BRENO_TOKEN"),
})

it := c.Documents(client.ListOptions{SourceType: "note"})
for it.Next(ctx) {
	fmt.Println(it.Document().Title)
}

bundle, err := c.Export(ctx)
```

## What they cover

The public operations (see [API overview](/docs/api/overview)): listing and reading items, search, ask, export, upload, capture and note edits, with paging helpers and typed errors.

## What they do not do

- The TypeScript SDK does not reconnect MCP sessions on its own. The [CLI bridge](/docs/connect-ai/cli) does.
- They cannot call anything a token cannot: no member management, settings or source connection.

## Without an SDK

The API is plain HTTP and JSON, so any language works. See [Authentication](/docs/api/authentication) and the examples throughout this section.
