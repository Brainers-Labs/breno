# @brainers/sdk-ts

TypeScript client for Breno's public REST API: read, search, ask, export and
add knowledge with a personal access token (Settings → Connect AI). Node 18+
or any runtime with `fetch`. See `docs/api/README.md` for scopes, rate limits
and errors.

```ts
import { BrenoClient } from '@brainers/sdk-ts';

const breno = new BrenoClient({
  baseUrl: 'https://breno.example.com', // or …/api/v1
  token: process.env.BRENO_TOKEN!,      // sirmx_mcp_…
});
```

## Read (scope `read`)

```ts
// One page, with filters
const page = await breno.listDocuments({ source_type: 'note', owner: 'me', q: 'roadmap', limit: 50 });
console.log(page.items.length, page.meta.has_more);

// Every page
for await (const doc of breno.iterateDocuments({ updated_since: new Date('2026-10-01') })) {
  console.log(doc.title, doc.source?.provider);
}

const cards = await breno.listDocumentCards({ tag: 'customers' }); // with summaries
const doc = await breno.getDocument(id);
const { text } = await breno.getText(id);          // any item's full text
const note = await breno.getContent(noteId);       // notes: plain_text + content_json

const hits = await breno.search('data retention policy'); // passages, no generation
const { connectors, connections } = await breno.listSources();
```

## Ask (scope `ask`)

```ts
const answer = await breno.ask({ question: 'What did we decide about Q3?' });
for (const c of answer.evidence) console.log(c.text, c.source?.url);

for await (const ev of breno.askStream('Summarise last week')) {
  if (ev.type === 'chunk') process.stdout.write(ev.text);
  else console.log('\n', ev.answer.evidence.length, 'citations');
}
```

## Export (scope `export`)

```ts
const bundle = await breno.export();            // everything you can read, as JSON
const zip = await breno.exportZip([id1, id2]);  // Uint8Array of a Markdown ZIP
await fs.promises.writeFile('breno-export.zip', zip);
```

## Write (scope `write`)

```ts
await breno.uploadFile(await fs.promises.readFile('report.pdf'), 'report.pdf', { visibility: 'private' });
await breno.captureUrl({ url: 'https://example.com/post', tags: ['reading'] });
const saved = await breno.captureNote('Standup 8 Oct', '- shipped the API');
await breno.updateNote(saved.id, { plain_text: '- shipped the API\n- wrote the docs' }); // your own notes only
```

## Errors

Every failure throws a `BrenoError` (`status`, `code`, `message`, `details`)
or a subclass: `AuthenticationError` (401), `PermissionError` (403, e.g.
`code === 'INSUFFICIENT_SCOPE'`), `NotFoundError` (404), `ValidationError`
(400/422), `RateLimitError` (429, `retryAfter` seconds).

```ts
try {
  await breno.export();
} catch (e) {
  if (e instanceof RateLimitError) await sleep(e.retryAfter! * 1000);
  else throw e;
}
```

## Development

`npm test` builds and runs the tests (`node --test`) against a mock HTTP
server. Model types match `docs/openapi.yaml`: `src/fields.ts` ties each
model's field list to its type at compile time, and `test/spec.test.mjs`
compares the lists with the spec.
