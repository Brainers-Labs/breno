'use client';

import React, { useState } from 'react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Mail, Share2, AlertCircle, CheckCircle2, ArrowLeft } from 'lucide-react';
import Link from 'next/link';

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState('');
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email) return;

    setLoading(true);
    setError('');
    setSuccess('');

    try {
      const response = await fetch('/api/auth/forgot-password', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email }),
      });
      const data = await response.json();

      if (response.ok && data.success) {
        setSuccess('If an account exists with that email, you will receive password reset instructions.');
      } else {
        setSuccess('If an account exists with that email, you will receive password reset instructions.');
      }
    } catch {
      setError('A network error occurred.');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="space-y-6 select-none font-sans">
      <div className="flex flex-col items-center justify-center text-center">
        <div className="h-12 w-12 rounded-sm bg-action-primary flex items-center justify-center text-action-primary-text mb-3 shadow-md">
          <Share2 size={24} />
        </div>
        <h2 className="text-lg font-bold tracking-tight text-primary leading-tight">Reset Password</h2>
        <p className="text-xs text-secondary mt-1">
          Enter your email to receive reset instructions
        </p>
      </div>

      {error && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
          <AlertCircle size={14} />
          <span>{error}</span>
        </div>
      )}

      {success && (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary">
          <CheckCircle2 size={14} />
          <span>{success}</span>
        </div>
      )}

      <form className="space-y-4" onSubmit={handleSubmit}>
        <Input
          type="email"
          label="Corporate Email Address"
          placeholder="admin@company-brain.dev"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          icon={<Mail size={16} />}
          required
        />

        <Button
          variant="primary"
          type="submit"
          disabled={loading}
          className="w-full justify-center bg-action-primary hover:bg-action-primary-hover text-action-primary-text font-bold"
        >
          {loading ? 'Sending...' : 'Send Reset Instructions'}
        </Button>
      </form>

      <div className="flex justify-center">
        <Link href="/login" className="flex items-center gap-1.5 text-xs text-action-primary hover:text-action-primary-hover font-semibold">
          <ArrowLeft size={14} />
          Back to Sign In
        </Link>
      </div>
    </div>
  );
}
