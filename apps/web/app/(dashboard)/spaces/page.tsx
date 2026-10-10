'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { useAuth } from '@/contexts/auth-context';
import { isReadOnly, isWorkspaceAdmin } from '@/lib/auth';
import { AlertCircle, FolderKanban, Globe, Lock, Plus, Trash2, UserPlus, Users } from 'lucide-react';

interface Space {
  id: string;
  slug: string;
  name: string;
  description: string;
  visibility: 'open' | 'restricted';
  member_count: number;
  doc_count: number;
  my_role?: string;
}

interface SpaceMember {
  user_id: string;
  email: string;
  role: string;
  created_at: string;
}

const ROLES = ['viewer', 'contributor', 'owner'] as const;

// Knowledge spaces (ADR-010): department/project partitions inside a
// workspace, each with its own membership and visibility — narrower than
// "everyone in the workspace," broader than a private document share.
export default function SpacesPage() {
  const { loading: authLoading, user } = useAuth();
  // Server rules: viewers can't create spaces; membership is managed by the
  // space's owners or workspace owners/admins.
  const readOnly = isReadOnly(user);
  const canManageSpace = (sp: Space) => !readOnly && (sp.my_role === 'owner' || isWorkspaceAdmin(user));

  const [spaces, setSpaces] = useState<Space[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [slug, setSlug] = useState('');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [visibility, setVisibility] = useState<'open' | 'restricted'>('restricted');
  const [creating, setCreating] = useState(false);

  const [expanded, setExpanded] = useState<string | null>(null);
  const [members, setMembers] = useState<Record<string, SpaceMember[]>>({});
  const [membersLoading, setMembersLoading] = useState(false);
  const [addUserId, setAddUserId] = useState('');
  const [addRole, setAddRole] = useState<typeof ROLES[number]>('viewer');
  const [memberBusy, setMemberBusy] = useState<string | null>(null);

  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/spaces')
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load spaces.');
          return;
        }
        setSpaces(Array.isArray(d.data?.spaces) ? d.data.spaces : []);
      })
      .catch(() => setError('Failed to reach the spaces service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { load(); }, [load]);

  const createSpace = () => {
    if (!slug.trim() || !name.trim()) return;
    setCreating(true);
    fetch('/api/spaces', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ slug: slug.trim(), name: name.trim(), description, visibility }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Could not create the space.');
          return;
        }
        setSlug(''); setName(''); setDescription(''); setVisibility('restricted');
        load();
      })
      .catch(() => setError('Failed to create the space.'))
      .finally(() => setCreating(false));
  };

  const loadMembers = (spaceId: string) => {
    setMembersLoading(true);
    fetch(`/api/spaces/${spaceId}/members`)
      .then((r) => r.json())
      .then((d) => setMembers((m) => ({ ...m, [spaceId]: Array.isArray(d.data?.members) ? d.data.members : [] })))
      .catch(() => {})
      .finally(() => setMembersLoading(false));
  };

  const toggleExpand = (spaceId: string) => {
    if (expanded === spaceId) {
      setExpanded(null);
      return;
    }
    setExpanded(spaceId);
    if (!members[spaceId]) loadMembers(spaceId);
  };

  const addMember = (spaceId: string) => {
    if (!addUserId.trim()) return;
    setMemberBusy('add');
    fetch(`/api/spaces/${spaceId}/members`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ user_id: addUserId.trim(), role: addRole }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Could not add that member.');
          return;
        }
        setAddUserId('');
        loadMembers(spaceId);
        load();
      })
      .catch(() => setError('Failed to add the member.'))
      .finally(() => setMemberBusy(null));
  };

  const removeMember = (spaceId: string, userId: string) => {
    setMemberBusy(userId);
    fetch(`/api/spaces/${spaceId}/members/${userId}`, { method: 'DELETE' })
      .then(() => { loadMembers(spaceId); load(); })
      .catch(() => setError('Failed to remove the member.'))
      .finally(() => setMemberBusy(null));
  };

  if (authLoading) {
    return (
      <DashboardLayout title="Spaces">
        <div className="h-40" />
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout title="Spaces">
      <div className="space-y-8 max-w-4xl mx-auto font-sans text-secondary">
        <div className="flex flex-col gap-2">
          <h2 className="font-display text-2xl font-bold text-primary tracking-tight">Knowledge spaces</h2>
          <p className="text-sm text-secondary max-w-xl">
            Department or project partitions inside this workspace — each with its own members, narrower than everyone here and broader than a private share.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary flex items-center gap-2"><AlertCircle size={15} className="shrink-0" /> {error}</div>
        )}

        {!readOnly && <Card className="p-6 space-y-4">
          <h3 className="font-display font-bold text-primary text-sm flex items-center gap-2">
            <Plus size={16} className="text-action-primary" /> New space
          </h3>
          <div className="grid md:grid-cols-4 gap-3">
            <input
              value={slug}
              onChange={(e) => setSlug(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, '-'))}
              placeholder="slug (e.g. product-team)"
              className="px-3 py-2.5 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none"
            />
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Name"
              className="px-3 py-2.5 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none"
            />
            <input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Description (optional)"
              className="px-3 py-2.5 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none"
            />
            <select
              value={visibility}
              onChange={(e) => setVisibility(e.target.value as 'open' | 'restricted')}
              className="px-3 py-2.5 rounded-lg border border-hairline bg-surface text-xs text-secondary focus:outline-none"
            >
              <option value="restricted">Restricted (members only)</option>
              <option value="open">Open (anyone in the workspace)</option>
            </select>
          </div>
          <button
            onClick={createSpace}
            disabled={!slug.trim() || !name.trim() || creating}
            className="px-4 py-2.5 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text transition"
          >
            Create space
          </button>
        </Card>}

        {loading && <div className="h-24 rounded-xl bg-surface-subtle animate-pulse" />}
        {!loading && spaces.length === 0 && (
          <div className="py-12 text-center text-sm text-secondary">
            <FolderKanban size={32} className="mx-auto mb-3 text-secondary" />
            No spaces yet — everything lives in the workspace commons until you create one.
          </div>
        )}
        {!loading && spaces.map((sp) => (
          <Card key={sp.id} className="p-0 overflow-hidden">
            <button onClick={() => toggleExpand(sp.id)} className="w-full text-left p-5 flex items-center gap-3 hover:bg-surface-subtle transition-colors">
              {sp.visibility === 'open' ? <Globe size={16} className="text-action-primary shrink-0" /> : <Lock size={16} className="text-secondary shrink-0" />}
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-primary text-sm">{sp.name}</span>
                  <span className="text-[10px] font-mono text-secondary">/{sp.slug}</span>
                  {sp.my_role && (
                    <span className="text-[9px] font-bold uppercase tracking-wider px-1.5 py-0.5 rounded bg-surface-subtle text-secondary">{sp.my_role}</span>
                  )}
                </div>
                {sp.description && <p className="text-xs text-secondary mt-0.5 truncate">{sp.description}</p>}
              </div>
              <div className="text-right shrink-0 text-xs text-secondary">
                <div className="flex items-center gap-1"><Users size={11} /> {sp.member_count}</div>
                <div>{sp.doc_count} docs</div>
              </div>
            </button>

            {expanded === sp.id && (
              <div className="border-t border-hairline p-5 space-y-4">
                {membersLoading && !members[sp.id] ? (
                  <div className="h-12 rounded-lg bg-surface-subtle animate-pulse" />
                ) : (
                  <>
                    <ul className="divide-y divide-hairline">
                      {(members[sp.id] || []).map((m) => (
                        <li key={m.user_id} className="flex items-center gap-3 py-2 text-xs">
                          <span className="text-secondary">{m.email}</span>
                          <span className="ml-auto text-[9px] font-bold uppercase tracking-wider px-1.5 py-0.5 rounded bg-surface-subtle text-secondary">{m.role}</span>
                          {canManageSpace(sp) && <button
                            onClick={() => removeMember(sp.id, m.user_id)}
                            disabled={memberBusy === m.user_id}
                            className="text-secondary hover:text-primary disabled:opacity-40 transition"
                            aria-label={`Remove ${m.email}`}
                          >
                            <Trash2 size={13} />
                          </button>}
                        </li>
                      ))}
                      {(members[sp.id] || []).length === 0 && (
                        <li className="py-2 text-xs text-secondary">No members listed yet.</li>
                      )}
                    </ul>
                    {!canManageSpace(sp) ? (
                      <p className="text-[11px] text-secondary">Only this space&apos;s owners and workspace admins can change its members.</p>
                    ) : (<>
                    <div className="flex items-center gap-2">
                      <UserPlus size={14} className="text-secondary shrink-0" />
                      <input
                        value={addUserId}
                        onChange={(e) => setAddUserId(e.target.value)}
                        placeholder="User ID"
                        className="flex-1 px-3 py-2 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none"
                      />
                      <select
                        value={addRole}
                        onChange={(e) => setAddRole(e.target.value as typeof ROLES[number])}
                        className="px-3 py-2 rounded-lg border border-hairline bg-surface text-xs text-secondary focus:outline-none"
                      >
                        {ROLES.map((r) => <option key={r} value={r}>{r}</option>)}
                      </select>
                      <button
                        onClick={() => addMember(sp.id)}
                        disabled={!addUserId.trim() || memberBusy === 'add'}
                        className="px-3 py-2 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text transition shrink-0"
                      >
                        Add
                      </button>
                    </div>
                    <p className="text-[11px] text-secondary/70">
                      Find a member&apos;s user ID on the <a href="/admin/users" className="underline">Members</a> page for now — a picker here is a follow-up.
                    </p>
                    </>)}
                  </>
                )}
              </div>
            )}
          </Card>
        ))}
      </div>
    </DashboardLayout>
  );
}
