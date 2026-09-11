export interface MemoryRecord {
  id: string;
  content: string;
  confidence: number;
  createdAt: string;
}

export type SDKErrorCode = 'FORBIDDEN' | 'WORKSPACE_BOUNDARY' | 'SENSITIVITY_DENIED' | 'NOT_FOUND' | 'INVALID_REQUEST';

export class SDKError extends Error {
  constructor(public code: SDKErrorCode, public status: number, message: string) {
    super(message);
    this.name = 'SDKError';
  }
}

function mapStatusToCode(status: number, body: string): SDKErrorCode {
  if (status === 403) {
    if (body.includes('sensitivity') || body.includes('SENSITIVITY')) return 'SENSITIVITY_DENIED';
    if (body.includes('workspace') || body.includes('WORKSPACE') || body.includes('boundary')) return 'WORKSPACE_BOUNDARY';
    return 'FORBIDDEN';
  }
  if (status === 404) return 'NOT_FOUND';
  return 'INVALID_REQUEST';
}

export interface ClientConfig {
  baseURL: string;
  token?: string;
  workspaceId?: string;
}

function effectiveWorkspace(explicit: string | undefined, clientWorkspace: string | undefined): string | undefined {
  if (explicit) return explicit;
  if (clientWorkspace) return clientWorkspace;
  console.warn('[Breno SDK] workspaceId missing; falling back to server active workspace. Use WithWorkspace(workspaceId) or pass workspaceId param');
  return undefined;
}

export class MemoryService {
  private workspaceId?: string;
  constructor(private baseURL: string, private token?: string, workspaceId?: string) {
    this.workspaceId = workspaceId;
  }

  setWorkspace(workspaceId: string) { this.workspaceId = workspaceId; }

  private headers(workspaceId?: string): Record<string, string> {
    const h: Record<string, string> = { 'Content-Type': 'application/json' };
    if (this.token) h['Authorization'] = `Bearer ${this.token}`;
    const wid = effectiveWorkspace(workspaceId, this.workspaceId);
    if (wid) h['X-Workspace-ID'] = wid;
    return h;
  }

  private async mapError(resp: Response): Promise<never> {
    const body = await resp.text();
    const code = mapStatusToCode(resp.status, body);
    throw new SDKError(code, resp.status, body || `request failed with status ${resp.status}`);
  }

  async consolidate(workspaceId?: string): Promise<boolean> {
    const url = `${this.baseURL}/intelligence/memory/consolidate`;
    const resp = await fetch(url, { method: 'POST', headers: this.headers(workspaceId) });
    if (!resp.ok) await this.mapError(resp);
    const data = await resp.json() as { success: boolean };
    return data.success;
  }

  async recall(workspaceId: string, query: string, layer = 'long_term'): Promise<MemoryRecord[]> {
    const url = `${this.baseURL}/intelligence/memory/recall`;
    const resp = await fetch(url, {
      method: 'POST',
      headers: this.headers(workspaceId),
      body: JSON.stringify({ layer, query, workspace_id: effectiveWorkspace(workspaceId, this.workspaceId) }),
    });
    if (!resp.ok) await this.mapError(resp);
    return await resp.json() as MemoryRecord[];
  }
}

export class Client {
  public memory: MemoryService;
  private workspaceId?: string;

  constructor(config: ClientConfig) {
    this.workspaceId = config.workspaceId;
    this.memory = new MemoryService(config.baseURL, config.token, config.workspaceId);
  }

  withWorkspace(workspaceId: string): Client {
    this.workspaceId = workspaceId;
    this.memory.setWorkspace(workspaceId);
    return this;
  }

  getWorkspaceId(): string | undefined { return this.workspaceId; }
}
