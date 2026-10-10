import { BrenoError, errorFor } from './errors';
import type {
  Answer,
  AskRequest,
  AskStreamEvent,
  CaptureRequest,
  CaptureResult,
  Connection,
  Connector,
  ContentUpdate,
  ContentUpdateResult,
  Document,
  DocumentCard,
  DocumentContent,
  DocumentText,
  ExportBundle,
  ListDocumentsParams,
  Page,
  PageMeta,
  SearchFilters,
  SearchResult,
  Sources,
  UploadOptions,
  UploadResult,
} from './types';

export interface ClientOptions {
  /** API origin ("https://breno.example.com") or API root ("…/api/v1"). */
  baseUrl: string;
  /** Personal access token (sirmx_mcp_…) from Settings → Connect AI. */
  token: string;
  /** fetch implementation (default: globalThis.fetch, Node 18+). */
  fetch?: typeof fetch;
  userAgent?: string;
}

type Query = Record<string, string | number | string[] | undefined>;

// filtersQuery renders a filter set the way the streaming endpoint reads it:
// repeat the parameter for a set. Only sets and dates travel in the query
// string — the POST bodies carry the same filters as JSON.
function filtersQuery(f?: SearchFilters): Query {
  if (!f) return {};
  return {
    space_id: f.space_ids,
    source_provider: f.source_providers,
    source_type: f.source_types,
    mime_type: f.mime_types,
    tag: f.tags,
    owner_id: f.owner_ids,
    visibility: f.visibility,
    date_from: f.date_from,
    date_to: f.date_to,
  };
}

/**
 * Client for Breno's public REST API.
 *
 * ```ts
 * const breno = new BrenoClient({ baseUrl: 'https://breno.example.com', token: process.env.BRENO_TOKEN! });
 * for await (const doc of breno.iterateDocuments({ source_type: 'note' })) console.log(doc.title);
 * ```
 */
export class BrenoClient {
  readonly baseUrl: string;
  private readonly token: string;
  private readonly fetchImpl: typeof fetch;
  private readonly userAgent: string;

  constructor(opts: ClientOptions) {
    if (!opts?.baseUrl) throw new Error('baseUrl is required');
    if (!opts.token) throw new Error('token is required');
    let base = opts.baseUrl.replace(/\/+$/, '');
    if (!base.endsWith('/api/v1')) base += '/api/v1';
    this.baseUrl = base;
    this.token = opts.token;
    const f = opts.fetch ?? globalThis.fetch;
    if (!f) throw new Error('no fetch implementation available; pass options.fetch');
    this.fetchImpl = f.bind(globalThis);
    this.userAgent = opts.userAgent ?? 'breno-sdk-ts/2';
  }

  private url(path: string, query?: Query): string {
    const u = new URL(this.baseUrl + path);
    for (const [k, v] of Object.entries(query ?? {})) {
      if (v === undefined || v === '') continue;
      // A set-valued filter is repeated, not joined: ?tag=a&tag=b is what the
      // streaming endpoint reads, and a joined value would be one tag.
      if (Array.isArray(v)) {
        for (const item of v) if (item !== '') u.searchParams.append(k, item);
        continue;
      }
      u.searchParams.set(k, String(v));
    }
    return u.toString();
  }

  private async send(method: string, path: string, init: { query?: Query; json?: unknown; body?: BodyInit; accept?: string } = {}): Promise<Response> {
    const headers: Record<string, string> = { Authorization: `Bearer ${this.token}` };
    // Browsers refuse to set User-Agent; send it from server runtimes only.
    if (typeof (globalThis as { window?: unknown }).window === 'undefined') headers['User-Agent'] = this.userAgent;
    if (init.accept) headers.Accept = init.accept;
    let body = init.body;
    if (init.json !== undefined) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(init.json);
    }
    const res = await this.fetchImpl(this.url(path, init.query), { method, headers, body });
    if (!res.ok) throw await toError(res);
    return res;
  }

  private async call<T>(method: string, path: string, init: { query?: Query; json?: unknown; body?: BodyInit } = {}): Promise<{ data: T; meta?: PageMeta }> {
    const res = await this.send(method, path, init);
    const env = (await res.json()) as { data: T; meta?: PageMeta };
    return env;
  }

  // ── read ──────────────────────────────────────────────────────────────

  /** List documents the token's owner may read (scope read). */
  async listDocuments(params: ListDocumentsParams = {}): Promise<Page<Document>> {
    const { data, meta } = await this.call<Document[]>('GET', '/documents', { query: listQuery(params) });
    return { items: data ?? [], meta: meta ?? emptyMeta(params) };
  }

  /** List documents as cards with summaries (scope read). */
  async listDocumentCards(params: ListDocumentsParams = {}): Promise<Page<DocumentCard>> {
    const { data, meta } = await this.call<DocumentCard[]>('GET', '/documents/cards', { query: listQuery(params) });
    return { items: data ?? [], meta: meta ?? emptyMeta(params) };
  }

  /** Every document matching params, fetching pages as needed. */
  async *iterateDocuments(params: ListDocumentsParams = {}): AsyncGenerator<Document> {
    let p = { ...params };
    for (;;) {
      const page = await this.listDocuments(p);
      yield* page.items;
      if (!page.meta.has_more) return;
      p = { ...p, offset: page.meta.offset + page.meta.limit };
    }
  }

  /** One document (scope read). Unreadable items are NotFoundError. */
  async getDocument(id: string): Promise<Document> {
    return (await this.call<Document>('GET', `/documents/${encodeURIComponent(id)}`)).data;
  }

  /** Any document's full extracted text (scope read). */
  async getText(id: string): Promise<DocumentText> {
    return (await this.call<DocumentText>('GET', `/documents/${encodeURIComponent(id)}/text`)).data;
  }

  /** A note's saved content (scope read; notes only). */
  async getContent(id: string): Promise<DocumentContent> {
    return (await this.call<DocumentContent>('GET', `/documents/${encodeURIComponent(id)}/content`)).data;
  }

  /** Retrieve matching passages without generating an answer (scope read). */
  async search(query: string, opts: { mode?: string; filters?: SearchFilters } = {}): Promise<SearchResult[]> {
    return (await this.call<SearchResult[]>('POST', '/search/query', { json: { query, ...opts } })).data ?? [];
  }

  /** Connected sources with their state (scope read). */
  async listSources(): Promise<Sources> {
    const [native, hub] = await Promise.all([
      this.call<Connector[]>('GET', '/connectors'),
      this.call<{ connections: Connection[] }>('GET', '/integrations/connections'),
    ]);
    return { connectors: native.data ?? [], connections: hub.data?.connections ?? [] };
  }

  // ── ask ───────────────────────────────────────────────────────────────

  /** A grounded answer with citations (scope ask). */
  async ask(request: AskRequest | string): Promise<Answer> {
    const body = typeof request === 'string' ? { question: request } : request;
    return (await this.call<Answer>('POST', '/search/ask', { json: body })).data;
  }

  /**
   * Stream an answer (scope ask; the workspace must have streaming answers
   * enabled). Yields chunk events, then one done event with the final Answer.
   */
  async *askStream(request: AskRequest | string): AsyncGenerator<AskStreamEvent> {
    const r = typeof request === 'string' ? { question: request } : request;
    const res = await this.send('GET', '/search/ask/stream', {
      accept: 'text/event-stream',
      query: {
        question: r.question,
        mode: r.mode,
        sources: r.sources,
        document_id: r.document_id,
        conversation_id: r.conversation_id,
        ...filtersQuery(r.filters),
      },
    });
    if (!res.body) throw new BrenoError(res.status, 'STREAM_ERROR', 'response has no body');
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (value) buf += decoder.decode(value, { stream: true });
        let idx: number;
        while ((idx = buf.indexOf('\n\n')) >= 0) {
          const raw = buf.slice(0, idx);
          buf = buf.slice(idx + 2);
          const ev = parseEvent(raw);
          if (!ev) continue;
          if (ev.event === 'chunk') yield { type: 'chunk', text: (JSON.parse(ev.data) as { text: string }).text };
          else if (ev.event === 'done') {
            yield { type: 'done', answer: JSON.parse(ev.data) as Answer };
            return;
          } else if (ev.event === 'error') {
            const msg = (JSON.parse(ev.data) as { message?: string }).message ?? 'stream error';
            throw new BrenoError(res.status, 'STREAM_ERROR', msg);
          }
        }
        if (done) break;
      }
    } finally {
      reader.releaseLock();
    }
    throw new BrenoError(res.status, 'STREAM_ERROR', 'stream ended before the answer was complete');
  }

  // ── export ────────────────────────────────────────────────────────────

  /** A portable JSON bundle of everything readable, or just docIds (scope export). */
  async export(docIds: string[] = []): Promise<ExportBundle> {
    return (await this.call<ExportBundle>('POST', '/knowledge/export', { json: { doc_ids: docIds } })).data;
  }

  /** A ZIP of Markdown files (scope export). */
  async exportZip(docIds: string[] = []): Promise<Uint8Array> {
    const res = await this.send('POST', '/knowledge/export/zip', { json: { doc_ids: docIds } });
    return new Uint8Array(await res.arrayBuffer());
  }

  // ── write ─────────────────────────────────────────────────────────────

  /** Upload a file for ingestion (scope write). */
  async uploadFile(file: Blob | Uint8Array | ArrayBuffer, filename: string, opts: UploadOptions = {}): Promise<UploadResult> {
    const blob = file instanceof Blob ? file : new Blob([file as BlobPart], opts.contentType ? { type: opts.contentType } : {});
    const form = new FormData();
    form.append('file', blob, filename);
    if (opts.visibility) form.append('visibility', opts.visibility);
    if (opts.source_type) form.append('source_type', opts.source_type);
    return (await this.call<UploadResult>('POST', '/documents/upload', { body: form })).data;
  }

  /** Queue a link for capture (scope write). */
  async captureUrl(request: CaptureRequest | string): Promise<CaptureResult> {
    const body = typeof request === 'string' ? { url: request } : request;
    return (await this.call<CaptureResult>('POST', '/documents/capture', { json: body })).data;
  }

  /** Save a Markdown note (scope write). */
  async captureNote(title: string, markdown: string, opts: { visibility?: UploadOptions['visibility'] } = {}): Promise<UploadResult> {
    let name = title.trim() || 'Note';
    if (!name.toLowerCase().endsWith('.md')) name += '.md';
    return this.uploadFile(new TextEncoder().encode(markdown), name, { ...opts, source_type: 'note', contentType: 'text/markdown' });
  }

  /** Replace a note's content (scope write; only notes the token's owner created). */
  async updateNote(id: string, update: ContentUpdate): Promise<ContentUpdateResult> {
    return (await this.call<ContentUpdateResult>('PATCH', `/documents/${encodeURIComponent(id)}/content`, { json: update })).data;
  }
}

function listQuery(p: ListDocumentsParams): Query {
  const since = p.updated_since instanceof Date ? p.updated_since.toISOString() : p.updated_since;
  return {
    limit: p.limit,
    offset: p.offset,
    source_type: p.source_type,
    status: p.status,
    space_id: p.space_id,
    tag: p.tag,
    owner: p.owner,
    q: p.q,
    updated_since: since,
  };
}

function emptyMeta(p: ListDocumentsParams): PageMeta {
  return { limit: p.limit ?? 50, offset: p.offset ?? 0, count: 0, has_more: false };
}

function parseEvent(raw: string): { event: string; data: string } | null {
  let event = '';
  const data: string[] = [];
  for (const line of raw.split('\n')) {
    if (line.startsWith('event:')) event = line.slice(6).trim();
    else if (line.startsWith('data:')) data.push(line.slice(5).trim());
  }
  return event ? { event, data: data.join('\n') } : null;
}

async function toError(res: Response): Promise<BrenoError> {
  const text = await res.text().catch(() => '');
  let code = res.statusText || String(res.status);
  let message = text;
  let details: unknown;
  try {
    const env = JSON.parse(text) as { error?: { code?: string; message?: string; details?: unknown } };
    if (env.error?.code) {
      code = env.error.code;
      message = env.error.message ?? '';
      details = env.error.details;
    }
  } catch {
    /* not JSON */
  }
  const ra = res.headers.get('Retry-After');
  const retryAfter = ra && /^\d+$/.test(ra) ? Number(ra) : undefined;
  return errorFor(res.status, code, message, details, retryAfter);
}
