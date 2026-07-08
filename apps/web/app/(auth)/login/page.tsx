'use client';

import React, { useEffect, useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Building2, KeyRound, Mail, Share2, AlertCircle } from 'lucide-react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/auth-context';

interface SSOConfig {
  enabled: boolean;
  client_id?: string;
  authorization_endpoint?: string;
}

export default function LoginPage() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [sso, setSso] = useState<SSOConfig | null>(null);
  const router = useRouter();
  const searchParams = useSearchParams();
  const { login } = useAuth();

  // The SSO button appears only when the backend has an IdP configured.
  useEffect(() => {
    fetch('/api/auth/oidc/config')
      .then(r => r.json())
      .then(d => setSso(d.data ?? null))
      .catch(() => setSso(null));
  }, []);

  const startSSO = () => {
    if (!sso?.enabled || !sso.authorization_endpoint || !sso.client_id) return;
    // Implicit id_token flow: state guards the round trip; the backend
    // verifies the token's signature/issuer/audience/expiry on exchange.
    const state = crypto.randomUUID();
    const nonce = crypto.randomUUID();
    sessionStorage.setItem('oidc_state', state);
    sessionStorage.setItem('oidc_nonce', nonce);
    const params = new URLSearchParams({
      response_type: 'id_token',
      response_mode: 'fragment',
      client_id: sso.client_id,
      redirect_uri: `${window.location.origin}/oidc/callback`,
      scope: 'openid email profile',
      state,
      nonce,
    });
    window.location.href = `${sso.authorization_endpoint}?${params.toString()}`;
  };

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !password) return;

    setLoading(true);
    setError('');

    const result = await login(email, password);

    if (result.success) {
      const redirect = searchParams.get('redirect') || '/dashboard';
      router.push(redirect);
    } else {
      setError(result.error || 'Authentication failed. Please verify credentials.');
    }

    setLoading(false);
  };

  return (
    <div className="space-y-6 select-none font-sans">
      <div className="flex flex-col items-center justify-center text-center">
        <div className="h-12 w-12 rounded-sm bg-indigo-600 flex items-center justify-center text-white mb-3 shadow-md">
          <Share2 size={24} />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-slate-200 leading-tight">Company Brain</h2>
        <p className="text-xs text-slate-500 mt-1">
          AI-native Organizational Intelligence Portal
        </p>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-rose-500/30 bg-rose-500/10 text-xs text-rose-400">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      <form className="space-y-4" onSubmit={handleLogin}>
        <Input
          type="email"
          label="Corporate Email Address"
          placeholder="admin@company-brain.dev"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          icon={<Mail size={16} />}
          required
        />
        <Input
          type="password"
          label="Access Key Passcode"
          placeholder="••••••••••••"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          icon={<KeyRound size={16} />}
          required
        />
        
        <div className="flex justify-end">
          <Link href="/forgot-password" className="text-xs text-indigo-400 hover:text-indigo-300 font-semibold">
            Forgot Password?
          </Link>
        </div>

        <Button
          variant="primary"
          type="submit"
          disabled={loading}
          className="w-full justify-center bg-indigo-600 hover:bg-indigo-500 text-white font-bold"
        >
          {loading ? 'Authenticating...' : 'Sign In'}
        </Button>
      </form>

      {sso?.enabled && (
        <>
          <div className="flex items-center gap-3">
            <div className="flex-1 h-px bg-slate-800" />
            <span className="text-[10px] uppercase font-bold tracking-wider text-slate-600">or</span>
            <div className="flex-1 h-px bg-slate-800" />
          </div>
          <Button
            type="button"
            onClick={startSSO}
            className="w-full justify-center gap-2 border border-slate-700 text-slate-300 hover:bg-slate-800/60 font-bold"
          >
            <Building2 size={16} />
            Sign in with SSO
          </Button>
        </>
      )}

      <p className="text-xs text-center text-slate-500">
        Don't have an account?{' '}
        <Link href="/register" className="text-indigo-400 hover:text-indigo-300 font-semibold">
          Create one
        </Link>
      </p>
    </div>
  );
}
