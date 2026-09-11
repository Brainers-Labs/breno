import * as SecureStore from 'expo-secure-store';
import { Platform } from 'react-native';

const API_ORIGIN = process.env.EXPO_PUBLIC_API_URL || 'http://localhost:8080';

function apiUrl(path: string) {
  return `${API_ORIGIN.replace(/\/+$/, '')}/api/v1${path}`;
}

async function getTokens() {
  const token = await SecureStore.getItemAsync('access_token');
  const workspaceId = await SecureStore.getItemAsync('workspace_id');
  return { token, workspaceId };
}

export async function apiFetch(path: string, init: RequestInit = {}) {
  const { token, workspaceId } = await getTokens();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(init.headers as Record<string, string>),
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...(workspaceId ? { 'X-Workspace-ID': workspaceId } : {}),
  };
  const res = await fetch(apiUrl(path), { ...init, headers });
  if (res.status === 401 && Platform.OS !== 'web') {
    // try refresh once
    const refresh = await SecureStore.getItemAsync('refresh_token');
    if (refresh) {
      const r = await fetch(apiUrl('/auth/refresh'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refresh }),
      });
      if (r.ok) {
        const data = await r.json();
        await SecureStore.setItemAsync('access_token', data.data.access_token);
        if (data.data.refresh_token) await SecureStore.setItemAsync('refresh_token', data.data.refresh_token);
        return apiFetch(path, init);
      }
    }
  }
  return res;
}

export async function login(email: string, password: string) {
  const res = await fetch(apiUrl('/auth/login'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error?.message || 'Login failed');
  await SecureStore.setItemAsync('access_token', data.data.access_token);
  await SecureStore.setItemAsync('refresh_token', data.data.refresh_token);
  await SecureStore.setItemAsync('workspace_id', data.data.organization_id || '');
  return data.data;
}

export async function listWorkspaces() {
  const res = await apiFetch('/workspaces/');
  return res.json();
}

export async function switchWorkspace(workspaceId: string) {
  const res = await apiFetch('/auth/switch-org', {
    method: 'POST',
    body: JSON.stringify({ org_id: workspaceId }),
  });
  const data = await res.json();
  if (res.ok) {
    await SecureStore.setItemAsync('access_token', data.data.access_token);
    await SecureStore.setItemAsync('refresh_token', data.data.refresh_token);
    await SecureStore.setItemAsync('workspace_id', workspaceId);
  }
  return data;
}

export async function dueCommitments(horizon = '24h') {
  const res = await apiFetch(`/commitments/due?horizon=${horizon}`);
  return res.json();
}
