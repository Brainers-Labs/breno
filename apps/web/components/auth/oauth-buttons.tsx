'use client';

import React, { useEffect, useState } from 'react';
import { rememberPostLoginRedirect } from '@/lib/post-login-redirect';

interface GoogleConfig {
  enabled: boolean;
  client_id?: string;
  authorization_endpoint?: string;
}

interface GitHubConfig {
  enabled: boolean;
  client_id?: string;
}

// Self-serve "Continue with X" — separate from the enterprise SSO button
// (login/page.tsx's own startSSO): both of these auto-create a personal
// account on a first-time identity, which enterprise SSO deliberately never
// does. Shared between login and register since both offer the same entry
// points.
export function OAuthButtons() {
  const [google, setGoogle] = useState<GoogleConfig | null>(null);
  const [github, setGithub] = useState<GitHubConfig | null>(null);

  useEffect(() => {
    fetch('/api/auth/google/config').then(r => r.json()).then(d => setGoogle(d.data ?? null)).catch(() => setGoogle(null));
    fetch('/api/auth/github/config').then(r => r.json()).then(d => setGithub(d.data ?? null)).catch(() => setGithub(null));
  }, []);

  const startGoogle = () => {
    if (!google?.enabled || !google.authorization_endpoint || !google.client_id) return;
    const state = crypto.randomUUID();
    const nonce = crypto.randomUUID();
    sessionStorage.setItem('google_state', state);
    rememberPostLoginRedirect();
    sessionStorage.setItem('google_nonce', nonce);
    const params = new URLSearchParams({
      response_type: 'id_token',
      response_mode: 'fragment',
      client_id: google.client_id,
      redirect_uri: `${window.location.origin}/google/callback`,
      scope: 'openid email profile',
      state,
      nonce,
    });
    window.location.href = `${google.authorization_endpoint}?${params.toString()}`;
  };

  const startGitHub = () => {
    if (!github?.enabled || !github.client_id) return;
    const state = crypto.randomUUID();
    sessionStorage.setItem('github_state', state);
    rememberPostLoginRedirect();
    const params = new URLSearchParams({
      client_id: github.client_id,
      redirect_uri: `${window.location.origin}/github/callback`,
      scope: 'user:email',
      state,
    });
    window.location.href = `https://github.com/login/oauth/authorize?${params.toString()}`;
  };

  if (!google?.enabled && !github?.enabled) return null;

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-3">
        <div className="flex-1 h-px bg-hairline" />
        <span className="text-[10px] uppercase font-bold tracking-wider text-secondary">or</span>
        <div className="flex-1 h-px bg-hairline" />
      </div>
      {google?.enabled && (
        <button
          type="button"
          onClick={startGoogle}
          className="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg border border-hairline text-primary text-sm font-semibold hover:bg-surface-subtle transition"
        >
          <GoogleIcon />
          Continue with Google
        </button>
      )}
      {github?.enabled && (
        <button
          type="button"
          onClick={startGitHub}
          className="w-full flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg border border-hairline text-primary text-sm font-semibold hover:bg-surface-subtle transition"
        >
          <GitHubIcon />
          Continue with GitHub
        </button>
      )}
    </div>
  );
}

function GoogleIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true">
      <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z" />
      <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" />
      <path fill="#FBBC05" d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" />
      <path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" />
    </svg>
  );
}

function GitHubIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.1.78-.25.78-.55 0-.27-.01-1.16-.02-2.1-3.2.7-3.87-1.36-3.87-1.36-.53-1.33-1.29-1.69-1.29-1.69-1.05-.72.08-.7.08-.7 1.17.08 1.78 1.2 1.78 1.2 1.03 1.77 2.71 1.26 3.37.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.25.45-2.28 1.19-3.08-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11.1 11.1 0 0 1 2.9-.39c.98 0 1.97.13 2.9.39 2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.8 1.19 1.83 1.19 3.08 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.15 0 1.55-.01 2.8-.01 3.18 0 .3.2.66.79.55A10.52 10.52 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z" />
    </svg>
  );
}
