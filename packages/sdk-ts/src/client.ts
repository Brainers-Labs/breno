export interface MemoryRecord {
  id: string;
  content: string;
  confidence: number;
  createdAt: string;
}

export interface ClientConfig {
  baseURL: string;
  token?: string;
}

export class MemoryService {
  constructor(private baseURL: string, private token?: string) {}

  async consolidate(): Promise<boolean> {
    const url = `${this.baseURL}/intelligence/memory/consolidate`;
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
    };
    if (this.token) {
      headers['Authorization'] = `Bearer ${this.token}`;
    }

    const resp = await fetch(url, {
      method: 'POST',
      headers,
    });

    if (!resp.ok) {
      throw new Error(`Consolidate failed with status ${resp.status}`);
    }

    const data = await resp.json() as { success: boolean };
    return data.success;
  }
}

export class Client {
  public memory: MemoryService;

  constructor(config: ClientConfig) {
    this.memory = new MemoryService(config.baseURL, config.token);
  }
}
