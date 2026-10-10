// A tiny real MCP client for the live suite.
//
// It speaks the MCP Streamable HTTP transport the way an external client
// (Claude, ChatGPT, Cursor) does: `initialize` opens a session and returns a
// Mcp-Session-Id, every later message carries it, `notifications/initialized`
// is a 202 with no body, `tools/list` and `tools/call` are ordinary JSON-RPC,
// and DELETE closes the session. No Origin header is sent, so the server's
// DNS-rebinding check treats it as the non-browser client it is.
//
// This is deliberately a hand-rolled client rather than the MCP SDK: the point
// of the test is that the wire contract works for any client, and a dependency
// on the SDK would hide whether the server or the SDK is doing the work.

import { expect, type APIRequestContext, type APIResponse } from '@playwright/test';

import { MCP_URL } from './api';

/** The newest protocol version the server speaks (it also negotiates older ones). */
const PROTOCOL_VERSION = '2025-06-18';

interface JsonRpcMessage {
  jsonrpc: string;
  id?: number;
  method?: string;
  params?: unknown;
  result?: any;
  error?: { code: number; message: string; data?: unknown };
}

export interface ToolCall {
  /** The raw text of the first content block the tool returned. */
  text: string;
  /** That text parsed as JSON, when the tool returned JSON (all builtin tools do). */
  json: any;
  isError: boolean;
}

export class MCPClient {
  private nextId = 1;
  private sessionId = '';

  constructor(
    private readonly api: APIRequestContext,
    private readonly token: string,
  ) {}

  private headers(): Record<string, string> {
    const h: Record<string, string> = {
      Accept: 'application/json',
      Authorization: `Bearer ${this.token}`,
    };
    if (this.sessionId) h['Mcp-Session-Id'] = this.sessionId;
    return h;
  }

  private post(message: JsonRpcMessage): Promise<APIResponse> {
    return this.api.post(MCP_URL, { headers: this.headers(), data: message });
  }

  /** initialize → session id, then notifications/initialized. */
  async initialize(): Promise<string> {
    const res = await this.post({
      jsonrpc: '2.0',
      id: this.nextId++,
      method: 'initialize',
      params: {
        protocolVersion: PROTOCOL_VERSION,
        capabilities: {},
        clientInfo: { name: 'breno-e2e-live', version: '1.0.0' },
      },
    });
    expect(res.status(), 'MCP initialize → HTTP').toBe(200);

    this.sessionId = res.headers()['mcp-session-id'] || '';
    expect(this.sessionId, 'initialize issued an Mcp-Session-Id').toBeTruthy();

    const body = (await res.json()) as JsonRpcMessage;
    expect(body.error, 'initialize did not fail').toBeUndefined();
    expect(body.result?.protocolVersion, 'server negotiated a protocol version').toBeTruthy();

    const note = await this.post({ jsonrpc: '2.0', method: 'notifications/initialized' });
    expect(note.status(), 'notifications/initialized → HTTP 202').toBe(202);
    return body.result.protocolVersion as string;
  }

  /** One JSON-RPC request on the open session; fails on a protocol-level error. */
  private async request(method: string, params: unknown): Promise<any> {
    const res = await this.post({ jsonrpc: '2.0', id: this.nextId++, method, params });
    expect(res.status(), `MCP ${method} → HTTP`).toBe(200);
    const body = (await res.json()) as JsonRpcMessage;
    expect(body.error, `MCP ${method} returned an error: ${JSON.stringify(body.error)}`).toBeUndefined();
    return body.result;
  }

  async listTools(): Promise<string[]> {
    const result = await this.request('tools/list', {});
    return ((result?.tools ?? []) as Array<{ name: string }>).map((t) => t.name);
  }

  async callTool(name: string, args: Record<string, unknown>): Promise<ToolCall> {
    const result = await this.request('tools/call', { name, arguments: args });
    const block = (result?.content ?? [])[0] as { type: string; text?: string } | undefined;
    const text = block?.text ?? '';
    let json: any;
    try {
      json = JSON.parse(text);
    } catch {
      json = undefined;
    }
    return { text, json, isError: Boolean(result?.isError) };
  }

  /** DELETE ends the session; the server answers 204. */
  async end(): Promise<void> {
    const res = await this.api.delete(MCP_URL, { headers: this.headers() });
    expect(res.status(), 'DELETE /mcp → HTTP 204').toBe(204);
  }
}
