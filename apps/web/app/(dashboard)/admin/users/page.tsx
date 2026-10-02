'use client';

import React, { useEffect, useState, useCallback } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { UserPlus, Shield, Trash2, Mail, CheckCircle2, UserCheck, Link2, Copy, Check, Clock, X } from 'lucide-react';

interface User {
  id: string;
  email: string;
  name: string;
  role: string;
  status: string;
  login_count: number;
}

interface Invitation {
  id: string;
  invite_type: 'email' | 'link';
  email?: string | null;
  role: string;
  status: 'pending' | 'requested';
  requester_email?: string | null;
  created_at: string;
}

// Roles that can be given (the workspace has exactly one owner; ownership is
// transferred, not assigned).
const ROLES = [
  { value: 'admin', label: 'Admin' },
  { value: 'member', label: 'Member' },
  { value: 'viewer', label: 'Viewer (read-only)' },
];

export default function AdminUsersPage() {
  const [users, setUsers] = useState<User[]>([]);
  const [invites, setInvites] = useState<Invitation[]>([]);
  const [mode, setMode] = useState<'email' | 'link'>('email');
  const [email, setEmail] = useState('');
  const [role, setRole] = useState('member');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [linkUrl, setLinkUrl] = useState('');
  const [copied, setCopied] = useState(false);

  const fetchUsers = useCallback(() => {
    fetch('/api/users')
      .then((res) => res.json())
      .then((data) => {
        if (data.success && Array.isArray(data.data)) setUsers(data.data);
        else if (Array.isArray(data)) setUsers(data);
      })
      .catch(() => {});
  }, []);

  const fetchInvites = useCallback(() => {
    fetch('/api/organizations/invitations')
      .then((res) => res.json())
      .then((data) => {
        if (data.data?.invitations) setInvites(data.data.invitations);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    fetchUsers();
    fetchInvites();
  }, [fetchUsers, fetchInvites]);

  const handleInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    if (mode === 'email' && !email) return;
    setLoading(true);
    setMessage('');
    setError('');
    setLinkUrl('');
    try {
      const res = await fetch('/api/organizations/invitations', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ invite_type: mode, email: mode === 'email' ? email : undefined, role }),
      });
      const data = await res.json();
      if (res.ok && data.data) {
        if (mode === 'email') {
          setMessage(`Invitation sent to ${email}.`);
          setEmail('');
        } else if (data.data.token) {
          setLinkUrl(`${window.location.origin}/invite/${data.data.token}`);
          setMessage('Shareable invite link created — anyone who opens it can request to join.');
        }
        fetchInvites();
      } else {
        setError(data.error?.message || 'Could not create the invitation.');
      }
    } catch {
      setError('Network error. Please try again.');
    } finally {
      setLoading(false);
    }
  };

  const approve = async (id: string) => {
    await fetch(`/api/organizations/invitations/${id}/approve`, { method: 'POST' });
    fetchInvites();
    fetchUsers();
  };

  const revoke = async (id: string) => {
    await fetch(`/api/organizations/invitations/${id}`, { method: 'DELETE' });
    fetchInvites();
  };

  const handleDelete = async (id: string) => {
    setError('');
    const res = await fetch(`/api/users/${id}`, { method: 'DELETE' });
    if (res.ok) {
      fetchUsers();
      return;
    }
    const data = await res.json().catch(() => null);
    setError(data?.error?.message || 'Could not remove this member.');
  };

  const handleRoleChange = async (id: string, nextRole: string) => {
    setError('');
    const res = await fetch(`/api/users/${id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ role: nextRole }),
    });
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      setError(data?.error?.message || 'Could not change this role.');
    }
    fetchUsers();
  };

  const copyLink = () => {
    navigator.clipboard?.writeText(linkUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  const inputClass =
    'w-full bg-surface border border-hairline focus:border-brand-emerald text-primary px-3 py-2 rounded-xl text-xs outline-none transition';

  return (
    <DashboardLayout title="Members">
      <div className="space-y-8 max-w-6xl mx-auto select-none font-sans text-secondary">
        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-primary tracking-tight">Members</h2>
          <p className="text-sm text-secondary max-w-xl">
            Invite people by email or a shareable link, approve join requests, and manage roles.
          </p>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          {/* Invite panel */}
          <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md self-start">
            <h3 className="font-bold text-primary text-sm flex items-center gap-2">
              <UserPlus size={16} className="text-brand-emerald dark:text-brand-mint" />
              Invite to workspace
            </h3>

            <div className="grid grid-cols-2 gap-2 p-1 bg-surface-subtle rounded-xl">
              <button
                type="button"
                onClick={() => setMode('email')}
                className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${
                  mode === 'email' ? 'bg-surface text-brand-emerald dark:text-brand-mint shadow' : 'text-secondary'
                }`}
              >
                <Mail size={13} /> Email
              </button>
              <button
                type="button"
                onClick={() => setMode('link')}
                className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${
                  mode === 'link' ? 'bg-surface text-brand-emerald dark:text-brand-mint shadow' : 'text-secondary'
                }`}
              >
                <Link2 size={13} /> Link
              </button>
            </div>

            {message && (
              <div className="p-3 bg-surface-subtle border border-hairline rounded-lg text-xs text-secondary flex items-center gap-2">
                <CheckCircle2 size={14} />
                <span>{message}</span>
              </div>
            )}
            {error && (
              <div className="p-3 bg-surface-subtle border border-hairline rounded-lg text-xs text-secondary flex items-center gap-2">
                <X size={14} />
                <span>{error}</span>
              </div>
            )}
            {linkUrl && (
              <div className="flex items-center gap-2 p-2 bg-surface-subtle border border-hairline rounded-lg">
                <span className="flex-1 truncate text-[11px] font-mono text-secondary">{linkUrl}</span>
                <button onClick={copyLink} className="p-1.5 rounded-md hover:bg-surface-elevated text-secondary">
                  {copied ? <Check size={13} className="text-secondary" /> : <Copy size={13} />}
                </button>
              </div>
            )}

            <form onSubmit={handleInvite} className="space-y-4">
              {mode === 'email' && (
                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-secondary block">Email Address</label>
                  <input
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="jane.doe@company.com"
                    className={inputClass}
                    required
                  />
                  <p className="text-[10px] text-secondary">They must sign in with this email to accept.</p>
                </div>
              )}

              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-secondary block">Role</label>
                <select value={role} onChange={(e) => setRole(e.target.value)} className={inputClass}>
                  {ROLES.map((r) => (
                    <option key={r.value} value={r.value}>
                      {r.label}
                    </option>
                  ))}
                </select>
              </div>

              <button
                type="submit"
                disabled={loading}
                className="w-full py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover text-action-primary-text font-bold text-xs uppercase tracking-wider rounded-xl transition shadow-lg disabled:opacity-50"
              >
                {loading ? 'Working…' : mode === 'email' ? 'Send Invitation' : 'Create Invite Link'}
              </button>
            </form>
          </div>

          {/* Members + pending */}
          <div className="lg:col-span-2 space-y-6">
            {/* Pending invitations & requests */}
            {invites.length > 0 && (
              <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-3 backdrop-blur-md">
                <h3 className="font-bold text-primary text-sm flex items-center gap-2">
                  <Clock size={16} className="text-secondary" />
                  Pending Invitations &amp; Requests
                </h3>
                <div className="space-y-2">
                  {invites.map((inv) => (
                    <div
                      key={inv.id}
                      className="flex items-center gap-3 p-3 border border-hairline rounded-xl text-xs"
                    >
                      <span className={`p-1.5 rounded-lg ${inv.invite_type === 'email' ? 'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint' : 'bg-surface-subtle text-secondary'}`}>
                        {inv.invite_type === 'email' ? <Mail size={13} /> : <Link2 size={13} />}
                      </span>
                      <div className="flex-1 min-w-0">
                        <div className="font-bold text-primary truncate">
                          {inv.invite_type === 'email'
                            ? inv.email
                            : inv.status === 'requested'
                            ? `${inv.requester_email} wants to join`
                            : 'Invite link (awaiting a request)'}
                        </div>
                        <div className="text-[10px] text-secondary uppercase tracking-wide">
                          {inv.role} · {inv.status}
                        </div>
                      </div>
                      {inv.invite_type === 'link' && inv.status === 'requested' && (
                        <button
                          onClick={() => approve(inv.id)}
                          className="px-2.5 py-1 rounded-lg bg-brand-soft-mint/30 border border-brand-emerald/30 text-brand-emerald dark:text-brand-mint font-bold hover:bg-brand-soft-mint/50 transition"
                        >
                          Approve
                        </button>
                      )}
                      <button
                        onClick={() => revoke(inv.id)}
                        className="p-1.5 rounded-lg border border-hairline hover:border-hairline-strong hover:text-primary text-secondary transition"
                        title="Revoke"
                      >
                        <X size={13} />
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Members list */}
            <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
              <h3 className="font-bold text-primary text-sm flex items-center gap-2">
                <UserCheck size={16} className="text-brand-emerald dark:text-brand-mint" />
                Active Organization Members
              </h3>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-hairline text-[10px] uppercase font-bold tracking-wider text-secondary">
                      <th className="pb-3">Name / Email</th>
                      <th className="pb-3">Role</th>
                      <th className="pb-3 text-center">Logins</th>
                      <th className="pb-3 text-right">Actions</th>
                    </tr>
                  </thead>
                  <tbody>
                    {users.map((u) => (
                      <tr key={u.id} className="border-b border-hairline hover:bg-surface-subtle transition">
                        <td className="py-3.5 pr-4">
                          <div className="font-bold text-primary">{u.name}</div>
                          <div className="text-[10px] text-secondary flex items-center gap-1 mt-0.5">
                            <Mail size={10} />
                            {u.email}
                          </div>
                        </td>
                        <td className="py-3.5">
                          {u.role === 'owner' ? (
                            <span className="flex items-center gap-1.5 text-[10px] uppercase tracking-wide font-mono text-brand-emerald dark:text-brand-mint font-semibold bg-brand-soft-mint/30 border border-brand-emerald/20 px-2 py-0.5 rounded w-fit">
                              <Shield size={10} />
                              Owner
                            </span>
                          ) : (
                            <select
                              aria-label={`Role for ${u.name}`}
                              value={u.role}
                              onChange={(e) => handleRoleChange(u.id, e.target.value)}
                              className="bg-transparent border border-hairline rounded-lg px-2 py-1 text-[11px] font-semibold capitalize"
                            >
                              {ROLES.map((r) => (
                                <option key={r.value} value={r.value}>
                                  {r.label}
                                </option>
                              ))}
                            </select>
                          )}
                        </td>
                        <td className="py-3.5 text-center font-mono text-secondary">{u.login_count}</td>
                        <td className="py-3.5 text-right">
                          {u.role !== 'owner' && (
                          <button
                            onClick={() => handleDelete(u.id)}
                            className="p-1.5 rounded-lg border border-hairline hover:border-hairline-strong hover:bg-surface-subtle text-secondary hover:text-primary transition"
                            title="Remove member"
                          >
                            <Trash2 size={12} />
                          </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}
