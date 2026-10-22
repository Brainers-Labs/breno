// Sends files to the API. Small uploads go through this app's own server; the
// host that serves it rejects a request body over ~4.5 MB, so anything bigger
// goes from the browser straight to the API with a short-lived, upload-only
// token (see /api/documents/upload/token).

type UploadPath = 'upload' | 'upload/bulk';

export interface UploadResult {
  ok: boolean;
  status: number;
  // The parsed JSON body, or {} when the server answered with something else.
  body: any;
  // A message fit to show the person when !ok.
  error?: string;
}

// Below this the request fits through the app server comfortably.
const VIA_SERVER_LIMIT = 4 * 1024 * 1024;

export function apiOrigin(): string {
  const raw = (process.env.NEXT_PUBLIC_API_URL || '').trim().replace(/\/+$/, '').replace(/\/api\/v1$/, '');
  return raw || (typeof window !== 'undefined' ? window.location.origin : '');
}

// A per-minute rate limit (429 with no plan message) is worth waiting out: adding
// many items in a row hits it, and the server says how long to wait. A plan
// limit is not, so it is returned at once.
async function fetchPatiently(input: string, init: RequestInit, tries = 4): Promise<Response> {
  for (let attempt = 1; ; attempt++) {
    const res = await fetch(input, init);
    if (res.status !== 429 || attempt >= tries) return res;
    const body = await res.clone().json().catch(() => ({}));
    if (body?.error?.code === 'PLAN_LIMIT') return res;
    const waitS = Math.min(Math.max(Number(res.headers.get('Retry-After')) || 5, 1), 20);
    await new Promise(r => setTimeout(r, waitS * 1000));
  }
}

async function readBody(res: Response): Promise<any> {
  try {
    return await res.json();
  } catch {
    return {};
  }
}

// What a failed response means in words. A non-JSON body (a gateway page) is
// never shown raw.
function failure(status: number, body: any): string {
  if (status === 429) return 'You are adding items faster than Breno accepts them (about 100 a minute). Wait a minute and try again.';
  const m = body?.error?.message || body?.message;
  if (m) return m;
  if (status === 413) return 'That file is too large to upload.';
  if (status === 401) return 'Your session expired. Sign in again.';
  if (status === 504 || status === 502) return 'The upload took too long to process. Try a smaller file.';
  return 'Upload failed.';
}

export async function uploadForm(path: UploadPath, form: FormData): Promise<UploadResult> {
  let bytes = 0;
  form.forEach(v => {
    if (v instanceof Blob) bytes += v.size;
  });

  const viaServer = async (): Promise<UploadResult> => {
    const res = await fetchPatiently(`/api/documents/${path}`, { method: 'POST', body: form });
    const body = await readBody(res);
    return { ok: res.ok && body.success !== false, status: res.status, body, error: res.ok ? undefined : failure(res.status, body) };
  };

  if (bytes <= VIA_SERVER_LIMIT) return viaServer();

  let token = '';
  try {
    const t = await fetch('/api/documents/upload/token', { method: 'POST' });
    const tb = await readBody(t);
    token = tb?.data?.token || '';
    if (!t.ok || !token) {
      return { ok: false, status: t.status, body: tb, error: failure(t.status, tb) };
    }
  } catch {
    return { ok: false, status: 0, body: {}, error: 'Connection error. Try again.' };
  }

  try {
    const res = await fetchPatiently(`${apiOrigin()}/api/v1/documents/${path}`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${token}` },
      body: form,
    });
    const body = await readBody(res);
    return { ok: res.ok && body.success !== false, status: res.status, body, error: res.ok ? undefined : failure(res.status, body) };
  } catch {
    return { ok: false, status: 0, body: {}, error: 'Connection error. Try again.' };
  }
}
