// Shared helpers for the live end-to-end suite (workstream 10D).
//
// Everything here talks to the REAL Go API from docker-compose.e2e.yml over
// HTTP with a real Bearer token, against a real Postgres and a real MinIO.
// There is no mock, no fixture and no route interception anywhere under
// apps/web/e2e-live — a helper that cannot reach the live stack must fail the
// test, not fake a pass.
//
// The API answers with the {success, data, meta} envelope; `ok()` unwraps it
// and fails the test with the server's own error when the call did not
// succeed, so a broken step is reported with the reason the API gave.

import { expect, type APIRequestContext, type APIResponse } from '@playwright/test';

/** API root the live stack answers on (docker-compose.e2e.yml → host port 8090). */
export const API_URL = (process.env.E2E_API_URL || 'http://localhost:8090/api/v1').replace(/\/+$/, '');
export const API_ORIGIN = new URL(API_URL).origin;
/** The MCP Streamable HTTP endpoint at the API root — the resource OAuth advertises. */
export const MCP_URL = `${API_ORIGIN}/mcp`;
/** The Next.js app the live specs drive in a real browser. */
export const WEB_URL = process.env.E2E_WEB_URL || `http://localhost:${process.env.E2E_WEB_PORT || '3200'}`;

/** True when the runner was told a real model credential is present. */
export const REQUIRE_MODEL = process.env.E2E_REQUIRE_MODEL === '1';

/**
 * Whether any AI provider credential is visible to this process. The API reads
 * the same names (docker-compose.e2e.yml passes them through from the host), so
 * this is the runner's honest signal for "an answer can be generated" — it is
 * not a guess about the deployment.
 */
export function hasModelCredential(): boolean {
  return Boolean(
    process.env.QWEN_API_KEY ||
      process.env.GEMINI_API_KEY ||
      process.env.GLM_API_KEY ||
      process.env.OPENAI_API_KEY ||
      process.env.ANTHROPIC_API_KEY,
  );
}

/** The {success,data,meta} envelope every JSON API response uses. */
interface Envelope<T> {
  success: boolean;
  data?: T;
  meta?: unknown;
  error?: { code?: string; message?: string; details?: unknown };
}

export function bearer(token: string): Record<string, string> {
  return { Authorization: `Bearer ${token}` };
}

/** Parse the envelope, failing loudly (with the body) when it is not JSON. */
async function envelope<T>(res: APIResponse, what: string): Promise<Envelope<T>> {
  const text = await res.text();
  try {
    return JSON.parse(text) as Envelope<T>;
  } catch {
    throw new Error(`${what}: expected a JSON envelope, got HTTP ${res.status()} — ${text.slice(0, 400)}`);
  }
}

/** Fail the test (quoting the server's own error) unless the call succeeded. */
export async function ok<T>(res: APIResponse, what: string): Promise<T> {
  const body = await envelope<T>(res, what);
  expect(res.ok(), `${what} → HTTP ${res.status()} ${JSON.stringify(body.error ?? body)}`).toBe(true);
  expect(body.success, `${what} → success:false ${JSON.stringify(body.error ?? body)}`).toBe(true);
  return body.data as T;
}

/** A no-envelope read of one field on a response that is not the API envelope. */
export async function expectStatus(res: APIResponse, status: number | number[], what: string): Promise<void> {
  const want = Array.isArray(status) ? status : [status];
  expect(want, `${what} → HTTP ${res.status()} (expected ${want.join('/')})`).toContain(res.status());
}

// --- Accounts ---------------------------------------------------------------

export interface Session {
  accessToken: string;
  refreshToken: string;
  userId: string;
  orgId: string;
  email: string;
  password: string;
  name: string;
  workspaceName: string;
}

interface RegisterResult {
  access_token: string;
  refresh_token: string;
  user_id: string;
  org_id: string;
  role: string;
  plan: string;
}

/** A collision-free address; the suite runs against a fresh database anyway. */
export function uniqueEmail(prefix: string): string {
  const stamp = Date.now().toString(36);
  const rand = Math.random().toString(36).slice(2, 8);
  return `${prefix}-${stamp}-${rand}@e2e.breno.test`;
}

export async function register(
  api: APIRequestContext,
  email: string,
  password: string,
  name: string,
  workspaceName: string,
): Promise<Session> {
  const res = await api.post(`${API_URL}/auth/register`, {
    data: { email, name, password, workspace_name: workspaceName },
  });
  const data = await ok<RegisterResult>(res, 'register');
  expect(data.access_token, 'register → access_token').toBeTruthy();
  return {
    accessToken: data.access_token,
    refreshToken: data.refresh_token,
    userId: data.user_id,
    orgId: data.org_id,
    email,
    password,
    name,
    workspaceName,
  };
}

/**
 * Sign in with real credentials and take the session the API issues.
 *
 * The browser flow uses this after a real form sign-up: the register response
 * itself can be lost to the full-page navigation the app performs the instant
 * it is logged in (Chromium drops the body of a response whose page is
 * navigating away), so the suite proves the UI sign-up through the browser and
 * then takes a session the same way any other client would — by logging in.
 */
export async function login(
  api: APIRequestContext,
  email: string,
  password: string,
  name = '',
): Promise<Session> {
  const res = await api.post(`${API_URL}/auth/login`, { data: { email, password } });
  const data = await ok<RegisterResult>(res, 'login');
  expect(data.access_token, 'login → access_token').toBeTruthy();
  return {
    accessToken: data.access_token,
    refreshToken: data.refresh_token,
    userId: data.user_id,
    orgId: data.org_id,
    email,
    password,
    name,
    workspaceName: '',
  };
}

// --- Ingestion --------------------------------------------------------------

export interface UploadResult {
  id: string;
  status: string;
  job_id?: string;
  duplicate?: boolean;
}

export async function uploadTextDocument(
  api: APIRequestContext,
  token: string,
  filename: string,
  content: string,
): Promise<UploadResult> {
  const res = await api.post(`${API_URL}/documents/upload`, {
    headers: bearer(token),
    multipart: {
      file: { name: filename, mimeType: 'text/markdown', buffer: Buffer.from(content, 'utf8') },
    },
  });
  const data = await ok<UploadResult>(res, 'upload document');
  expect(data.id, 'upload → document id').toBeTruthy();
  return data;
}

export interface DocumentStatus {
  document_id: string;
  status: string;
  enrichment_warning?: string;
  failure_reason?: string;
  last_error?: string;
}

/**
 * Poll GET /documents/{id}/status until the item is `completed` (searchable).
 * `failed` throws with the pipeline's own reason. Without an AI key the item
 * still reaches `completed` — enrichment is skipped with a warning, it never
 * fails the job — which is exactly the state the rest of the flow needs.
 */
export async function waitForIngestion(
  api: APIRequestContext,
  token: string,
  documentId: string,
  timeoutMs = 180_000,
): Promise<DocumentStatus> {
  const deadline = Date.now() + timeoutMs;
  let last: DocumentStatus | undefined;
  while (Date.now() < deadline) {
    const res = await api.get(`${API_URL}/documents/${documentId}/status`, { headers: bearer(token) });
    last = await ok<DocumentStatus>(res, 'document status');
    if (last.status === 'completed') return last;
    if (last.status === 'failed') {
      throw new Error(
        `ingestion failed for ${documentId}: ${last.failure_reason || last.last_error || 'no reason given'}`,
      );
    }
    await new Promise((r) => setTimeout(r, 1500));
  }
  throw new Error(`ingestion did not finish within ${timeoutMs}ms (last status: ${last?.status ?? 'unknown'})`);
}

// --- Retrieval and answers --------------------------------------------------

export interface Candidate {
  chunk_id: string;
  document_id: string;
  title: string;
  url: string;
  text: string;
}

export interface AskResult {
  answer: string;
  confidence: number;
  evidence: Candidate[];
  history_id: string;
  insufficient_evidence?: boolean;
  model_version?: string;
}

/** POST /search/ask — a cited answer. Needs a configured model to generate. */
export async function ask(
  api: APIRequestContext,
  token: string,
  question: string,
  documentId?: string,
): Promise<AskResult> {
  const res = await api.post(`${API_URL}/search/ask`, {
    headers: bearer(token),
    data: { question, sources: 'knowledge', ...(documentId ? { document_id: documentId } : {}) },
  });
  return ok<AskResult>(res, 'ask');
}

/** POST /search/query — pure retrieval over the knowledge the caller may read. */
export async function query(api: APIRequestContext, token: string, q: string): Promise<Candidate[]> {
  const res = await api.post(`${API_URL}/search/query`, { headers: bearer(token), data: { query: q } });
  return ok<Candidate[]>(res, 'query');
}

// --- Export -----------------------------------------------------------------

export interface ExportJob {
  id: string;
  scope: string;
  status: string;
  item_count: number;
  bytes: number;
  sha256?: string;
  error?: string;
}

export async function createExport(
  api: APIRequestContext,
  token: string,
  scope: 'personal' | 'workspace',
): Promise<ExportJob> {
  const res = await api.post(`${API_URL}/knowledge/exports`, { headers: bearer(token), data: { scope } });
  const job = await ok<ExportJob>(res, 'create export');
  expect(job.id, 'create export → job id').toBeTruthy();
  return job;
}

export async function waitForExport(
  api: APIRequestContext,
  token: string,
  exportId: string,
  timeoutMs = 180_000,
): Promise<ExportJob> {
  const deadline = Date.now() + timeoutMs;
  let last: ExportJob | undefined;
  while (Date.now() < deadline) {
    const res = await api.get(`${API_URL}/knowledge/exports/${exportId}`, { headers: bearer(token) });
    last = await ok<ExportJob>(res, 'export status');
    if (last.status === 'completed') return last;
    if (last.status === 'failed') throw new Error(`export ${exportId} failed: ${last.error || 'no reason given'}`);
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`export did not finish within ${timeoutMs}ms (last status: ${last?.status ?? 'unknown'})`);
}

export interface DownloadedExport {
  bytes: Buffer;
  contentType: string;
  disposition: string;
  sha256: string;
}

export async function downloadExport(
  api: APIRequestContext,
  token: string,
  exportId: string,
): Promise<DownloadedExport> {
  const res = await api.get(`${API_URL}/knowledge/exports/${exportId}/download`, { headers: bearer(token) });
  expect(res.ok(), `download export → HTTP ${res.status()}`).toBe(true);
  const headers = res.headers();
  return {
    bytes: await res.body(),
    contentType: headers['content-type'] || '',
    disposition: headers['content-disposition'] || '',
    sha256: headers['x-export-sha256'] || '',
  };
}

// --- MCP tokens -------------------------------------------------------------

export interface MCPToken {
  id: string;
  name: string;
  scopes: string[];
  /** The raw token — returned exactly once, by this call. */
  token: string;
}

export async function createMCPToken(
  api: APIRequestContext,
  token: string,
  name: string,
  scopes: string[],
): Promise<MCPToken> {
  const res = await api.post(`${API_URL}/mcp/tokens`, {
    headers: bearer(token),
    data: { name, scopes, ttl_days: 0 },
  });
  const tok = await ok<MCPToken>(res, 'create MCP token');
  expect(tok.token, 'create MCP token → raw token').toBeTruthy();
  return tok;
}

// --- Membership and account deletion ---------------------------------------

interface UserDTO {
  id: string;
  email: string;
  role: string;
}

export async function inviteUser(
  api: APIRequestContext,
  token: string,
  email: string,
  name: string,
  role: 'admin' | 'member' | 'viewer',
): Promise<UserDTO> {
  const res = await api.post(`${API_URL}/users`, { headers: bearer(token), data: { email, name, role } });
  const user = await ok<UserDTO>(res, 'invite user');
  expect(user.id, 'invite user → id').toBeTruthy();
  return user;
}

export async function transferOwnership(
  api: APIRequestContext,
  token: string,
  newOwnerId: string,
): Promise<void> {
  const res = await api.post(`${API_URL}/users/${newOwnerId}/transfer-ownership`, { headers: bearer(token) });
  await ok(res, 'transfer ownership');
}

export async function deleteAccount(api: APIRequestContext, token: string, email: string): Promise<void> {
  const res = await api.delete(`${API_URL}/me`, { headers: bearer(token), data: { confirm: email } });
  await ok(res, 'delete account');
}

/** True when the credentials still authenticate — the deletion must make this false. */
export async function loginStillWorks(
  api: APIRequestContext,
  email: string,
  password: string,
): Promise<{ works: boolean; status: number; code?: string }> {
  const res = await api.post(`${API_URL}/auth/login`, { data: { email, password } });
  const body = await envelope<unknown>(res, 'login').catch(() => ({ success: false } as Envelope<unknown>));
  return { works: res.ok(), status: res.status(), code: body.error?.code };
}

/** PUT /me — used to prove a session is live before/after a step. */
export async function whoAmI(api: APIRequestContext, token: string): Promise<{ id: string; email: string }> {
  const res = await api.get(`${API_URL}/me`, { headers: bearer(token) });
  return ok<{ id: string; email: string }>(res, 'get me');
}
