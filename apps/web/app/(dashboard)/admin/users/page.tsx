'use client';

import React, { useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { UserPlus, Shield, Power, Trash2, Mail, CheckCircle2, UserCheck } from 'lucide-react';

interface User {
  id: string;
  email: string;
  name: string;
  role: string;
  status: string;
  login_count: number;
}

export default function AdminUsersPage() {
  const [users, setUsers] = useState<User[]>([]);
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [role, setRole] = useState('Standard User');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState('');

  useEffect(() => {
    fetchUsers();
  }, []);

  const fetchUsers = () => {
    fetch('/api/users')
      .then(res => res.json())
      .then(data => {
        if (data.success && Array.isArray(data.data)) setUsers(data.data);
        else if (Array.isArray(data)) setUsers(data);
      })
      .catch(() => {});
  };

  const handleInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!email || !name) return;

    setLoading(true);
    setMessage('');
    try {
      const response = await fetch('/api/users', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, name, role }),
      });
      const data = await response.json();
      if (data.success || response.ok) {
        setMessage('User invited successfully!');
        setEmail('');
        setName('');
        fetchUsers();
      }
    } catch {
      setMessage('Failed to invite user.');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id: string) => {
    try {
      const response = await fetch(`/api/users/${id}`, { method: 'DELETE' });
      const data = await response.json();
      if (data.success || response.ok) fetchUsers();
    } catch {}
  };

  return (
    <DashboardLayout title="User Management">
      <div className="space-y-8 max-w-6xl mx-auto select-none font-sans text-slate-700 dark:text-slate-300">
        
        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Organization Users</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Invite corporate members, manage role properties, and view session status attributes.
          </p>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          
          {/* Invite user form panel */}
          <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md self-start">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
              <UserPlus size={16} className="text-indigo-400" />
              Invite New User
            </h3>

            {message && (
              <div className="p-3 bg-indigo-500/10 border border-indigo-500/30 rounded-lg text-xs text-indigo-400 flex items-center gap-2">
                <CheckCircle2 size={14} />
                <span>{message}</span>
              </div>
            )}

            <form onSubmit={handleInvite} className="space-y-4">
              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Full Name</label>
                <input
                  type="text"
                  value={name}
                  onChange={e => setName(e.target.value)}
                  placeholder="Jane Doe"
                  className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  required
                />
              </div>

              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Email Address</label>
                <input
                  type="email"
                  value={email}
                  onChange={e => setEmail(e.target.value)}
                  placeholder="jane.doe@company.com"
                  className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  required
                />
              </div>

              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">System Role</label>
                <select
                  value={role}
                  onChange={e => setRole(e.target.value)}
                  className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-500 dark:text-slate-400 px-3 py-2 rounded-xl text-xs outline-none transition"
                >
                  <option value="Super Admin">Super Admin</option>
                  <option value="Organization Owner">Organization Owner</option>
                  <option value="Standard User">Standard User</option>
                  <option value="Read-Only Viewer">Read-Only Viewer</option>
                </select>
              </div>

              <button
                type="submit"
                disabled={loading}
                className="w-full py-2.5 bg-indigo-600 hover:bg-indigo-500 text-white font-bold text-xs uppercase tracking-wider rounded-xl transition shadow-lg"
              >
                {loading ? 'Sending invite...' : 'Invite User'}
              </button>
            </form>
          </div>

          {/* Members list sheet */}
          <div className="lg:col-span-2 p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
              <UserCheck size={16} className="text-indigo-400" />
              Active Organization Members
            </h3>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase font-bold tracking-wider text-slate-500">
                    <th className="pb-3">Name / Email</th>
                    <th className="pb-3">Role</th>
                    <th className="pb-3 text-center">Logins</th>
                    <th className="pb-3 text-center">Status</th>
                    <th className="pb-3 text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map(u => (
                    <tr key={u.id} className="border-b border-slate-200 dark:border-slate-900 hover:bg-slate-100 dark:hover:bg-slate-950/20 transition">
                      <td className="py-3.5 pr-4">
                        <div className="font-bold text-slate-800 dark:text-slate-200">{u.name}</div>
                        <div className="text-[10px] text-slate-500 flex items-center gap-1 mt-0.5">
                          <Mail size={10} />
                          {u.email}
                        </div>
                      </td>
                      <td className="py-3.5">
                        <span className="flex items-center gap-1.5 text-[10px] uppercase tracking-wide font-mono text-indigo-400 font-semibold bg-indigo-500/5 border border-indigo-500/10 px-2 py-0.5 rounded">
                          <Shield size={10} />
                          {u.role}
                        </span>
                      </td>
                      <td className="py-3.5 text-center font-mono text-slate-500 dark:text-slate-400">{u.login_count}</td>
                      <td className="py-3.5 text-center">
                        <span className="text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 text-emerald-400">
                          {u.status}
                        </span>
                      </td>
                      <td className="py-3.5 text-right space-x-1.5">
                        <button 
                          onClick={() => handleDelete(u.id)}
                          className="p-1.5 rounded-lg border border-slate-200 dark:border-slate-800 hover:border-rose-500/40 hover:bg-rose-500/5 text-slate-500 hover:text-rose-400 transition"
                        >
                          <Trash2 size={12} />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

        </div>

      </div>
    </DashboardLayout>
  );
}
