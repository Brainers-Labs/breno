import { env } from "../env";

export interface APIResponse<T = any> {
  success: boolean;
  data?: T;
  error?: {
    code: string;
    message: string;
    details?: any;
  };
  meta?: any;
}

const BASE_URL = env.API_URL;
const HACKATHON_TOKEN = env.HACKATHON_TOKEN;

async function request<T = any>(
  path: string,
  options: RequestInit = {}
): Promise<APIResponse<T>> {
  const url = `${BASE_URL}${path}`;
  const headers = new Headers(options.headers);
  
  if (!headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  
  // Inject required hackathon verification token header
  headers.set("X-Hackathon-Token", HACKATHON_TOKEN);

  try {
    const response = await fetch(url, {
      ...options,
      headers,
    });

    const payload = await response.json().catch(() => ({}));
    
    if (!response.ok) {
      return {
        success: false,
        error: payload.error || {
          code: "HTTP_ERROR",
          message: `Network response failed with status ${response.status}`,
        },
      };
    }

    return {
      success: true,
      data: payload.data,
      meta: payload.meta,
    } as APIResponse<T>;

  } catch (err: any) {
    console.error(`[API Client Error] Failed requesting path ${path}:`, err);
    return {
      success: false,
      error: {
        code: "NETWORK_FAILURE",
        message: err.message || "Failed to connect to API gateway server",
      },
    };
  }
}

export const apiClient = {
  get: <T = any>(path: string, options?: RequestInit) =>
    request<T>(path, { ...options, method: "GET" }),
    
  post: <T = any>(path: string, body?: any, options?: RequestInit) =>
    request<T>(path, {
      ...options,
      method: "POST",
      body: body ? JSON.stringify(body) : undefined,
    }),
    
  put: <T = any>(path: string, body?: any, options?: RequestInit) =>
    request<T>(path, {
      ...options,
      method: "PUT",
      body: body ? JSON.stringify(body) : undefined,
    }),
    
  delete: <T = any>(path: string, options?: RequestInit) =>
    request<T>(path, { ...options, method: "DELETE" }),
};
