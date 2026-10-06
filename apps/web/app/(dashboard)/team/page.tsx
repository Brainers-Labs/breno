'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Check, Copy, Crown, Link2, Mail, Shield, Trash2, UserPlus, X } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, EmptyCard, Field, IconBubble, Modal, Notice, PageContainer, PageHeader, PillTabs, SectionCard, Select,
  SkeletonRows, api, inputClass,
} from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';
import { cn } from '@/lib/utils';

interface Member {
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

interface RoleInfo {
  key: string;
  label: string;
  description: string;
}
interface MatrixRow {
  group: string;
  detail: string;
  access: Record<string, string>;
}
interface RolesResponse {
  roles: RoleInfo[];
  matrix: MatrixRow[];
  notes: string[];
  my_role: string;
}

// Capability groups the MVP doesn't surface (agents, workflows and routines are
// hidden in the product), so their rows are left out of the matrix display.
const HIDDEN_GROUPS = new Set(['agents', 'workflows', 'routines']);

// Mirrors platform.roleRank on the server; the API still enforces every change.
const RANK: Record<string, number> = { owner: 4, super_admin: 3, admin: 2, member: 1, viewer: 0 };
const ROLE_LABEL: Record<string, string> = {
  owner: 'Owner',
  super_admin: 'Super admin',
  admin: 'Admin',
  member: 'Member',
  viewer: 'Viewer',
};
const ROLE_TONE: Record<string, string> = {
  owner: 'border-hairline-strong bg-surface-subtle text-primary',
  super_admin: 'border-brand-lavender bg-brand-lavender-soft text-brand-graphite',
  admin: 'border-brand-mint bg-brand-soft-mint text-brand-graphite',
  member: 'border-hairline bg-surface text-primary',
  viewer: 'border-hairline bg-surface-subtle text-secondary',
};
const INVITABLE = ['admin', 'member', 'viewer'];

function initials(name: string, email: string) {
  const src = (name || email || '?').trim();
  const parts = src.split(/[\s@._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toUpperCase();
}

function RolePill({ role }: { role: string }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium',
        ROLE_TONE[role] ?? ROLE_TONE.member,
      )}
    >
      {role === 'owner' && <Crown size={10} aria-hidden />}
      {ROLE_LABEL[role] ?? role}
    </span>
  );
}

function AccessCell({ value }: { value: string }) {
  if (value === 'all') return <span className="font-semibold text-primary">All</span>;
  if (value === 'some') return <span className="font-semibold text-action-primary">Some</span>;
  return (
    <span className="text-muted" aria-label="No access">
      —
    </span>
  );
}

/** Roles `me` may give through a role change (server: CheckRoleChange). */
function assignableBy(me: string): string[] {
  if (me === 'owner') return ['super_admin', 'admin', 'member', 'viewer'];
  return ['admin', 'member', 'viewer'].filter((r) => RANK[r] < (RANK[me] ?? 0));
}

/** Whether `me` may change or remove `target` (server: CheckRoleChange). */
function canManage(me: string, myId: string, target: Member): boolean {
  if (target.role === 'owner' || target.id === myId) return false;
  if (me === 'owner') return true;
  if (target.role === 'super_admin') return false;
  return (RANK[target.role] ?? 0) < (RANK[me] ?? 0);
}

function TeamInner() {
  const { user } = useAuth();
  const myRole = user?.role ?? 'member';
  const myId = user?.id ?? '';

  const [members, setMembers] = useState<Member[] | null>(null);
  const [invites, setInvites] = useState<Invitation[]>([]);
  const [roles, setRoles] = useState<RolesResponse | null>(null);
  const [rolesError, setRolesError] = useState('');
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);

  const [inviteOpen, setInviteOpen] = useState(false);
  const [mode, setMode] = useState<'email' | 'link'>('email');
  const [email, setEmail] = useState('');
  const [inviteRole, setInviteRole] = useState('member');
  const [inviteBusy, setInviteBusy] = useState(false);
  const [inviteError, setInviteError] = useState('');
  const [linkUrl, setLinkUrl] = useState('');
  const [copied, setCopied] = useState(false);

  const [removing, setRemoving] = useState<Member | null>(null);
  const [transferring, setTransferring] = useState<Member | null>(null);
  const [busy, setBusy] = useState(false);

  const loadMembers = useCallback(() => {
    api<Member[]>('/api/users')
      .then((d) => setMembers(Array.isArray(d) ? d : []))
      .catch((e: Error) => {
        setMembers([]);
        setMsg({ kind: 'error', text: e.message });
      });
  }, []);
  const loadInvites = useCallback(() => {
    api<{ invitations: Invitation[] }>('/api/organizations/invitations')
      .then((d) => setInvites(d.invitations ?? []))
      .catch(() => setInvites([]));
  }, []);

  useEffect(() => {
    loadMembers();
    loadInvites();
    api<RolesResponse>('/api/team/roles')
      .then(setRoles)
      .catch((e: Error) => setRolesError(e.message));
  }, [loadMembers, loadInvites]);

  const sortedMembers = useMemo(
    () => [...(members ?? [])].sort((a, b) => (RANK[b.role] ?? 0) - (RANK[a.role] ?? 0) || a.name.localeCompare(b.name)),
    [members],
  );
  const visibleMatrix = useMemo(
    () => (roles?.matrix ?? []).filter((r) => !HIDDEN_GROUPS.has(r.group.toLowerCase())),
    [roles],
  );

  const openInvite = () => {
    setMode('email');
    setEmail('');
    setInviteRole('member');
    setInviteError('');
    setLinkUrl('');
    setInviteOpen(true);
  };

  const submitInvite = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (mode === 'email' && !email.trim()) return;
    setInviteBusy(true);
    setInviteError('');
    setLinkUrl('');
    try {
      const d = await api<{ token?: string }>('/api/organizations/invitations', {
        method: 'POST',
        body: JSON.stringify({ invite_type: mode, email: mode === 'email' ? email.trim() : undefined, role: inviteRole }),
      });
      if (mode === 'email') {
        setMsg({ kind: 'success', text: `Invitation sent to ${email.trim()}.` });
        setInviteOpen(false);
      } else if (d.token) {
        setLinkUrl(`${window.location.origin}/invite/${d.token}`);
      }
      loadInvites();
    } catch (err) {
      setInviteError((err as Error).message || 'Could not create the invitation.');
    } finally {
      setInviteBusy(false);
    }
  };

  const copyLink = () => {
    navigator.clipboard?.writeText(linkUrl);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  const approve = async (id: string) => {
    setMsg(null);
    try {
      await api(`/api/organizations/invitations/${id}/approve`, { method: 'POST' });
      setMsg({ kind: 'success', text: 'Join request approved.' });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    }
    loadInvites();
    loadMembers();
  };

  const revoke = async (id: string) => {
    setMsg(null);
    try {
      await api(`/api/organizations/invitations/${id}`, { method: 'DELETE' });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    }
    loadInvites();
  };

  const changeRole = async (m: Member, role: string) => {
    if (role === m.role) return;
    setMsg(null);
    try {
      await api(`/api/users/${m.id}`, { method: 'PATCH', body: JSON.stringify({ role }) });
      setMsg({ kind: 'success', text: `${m.name || m.email} is now ${ROLE_LABEL[role] ?? role}.` });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message || 'Could not change this role.' });
    }
    loadMembers();
  };

  const confirmRemove = async () => {
    if (!removing) return;
    setBusy(true);
    setMsg(null);
    try {
      await api(`/api/users/${removing.id}`, { method: 'DELETE' });
      setMsg({ kind: 'success', text: `${removing.name || removing.email} was removed from the workspace.` });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message || 'Could not remove this member.' });
    }
    setBusy(false);
    setRemoving(null);
    loadMembers();
  };

  const confirmTransfer = async () => {
    if (!transferring) return;
    setBusy(true);
    setMsg(null);
    try {
      await api(`/api/users/${transferring.id}/transfer-ownership`, { method: 'POST' });
      setMsg({
        kind: 'success',
        text: `${transferring.name || transferring.email} now owns this workspace. Sign in again to refresh your own role.`,
      });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message || 'Could not transfer ownership.' });
    }
    setBusy(false);
    setTransferring(null);
    loadMembers();
  };

  const roleOptions = assignableBy(myRole);

  return (
    <PageContainer width="narrow">
      <PageHeader
        title="Team"
        description="Invite people to this workspace, set their roles, and see what each role can do."
        actions={
          <Button icon={<UserPlus size={14} />} onClick={openInvite}>
            Invite
          </Button>
        }
      />

      {msg && (
        <Notice kind={msg.kind} className="mb-4">
          {msg.text}
        </Notice>
      )}

      <div className="space-y-5">
        {invites.length > 0 && (
          <SectionCard
            title="Pending invitations"
            description="Email invitations waiting to be accepted, and link requests waiting for approval."
            bodyClassName="p-0"
          >
            <ul className="divide-y divide-hairline">
              {invites.map((inv) => (
                <li key={inv.id} className="flex items-center gap-3 px-5 py-3">
                  <IconBubble>{inv.invite_type === 'email' ? <Mail size={14} /> : <Link2 size={14} />}</IconBubble>
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold text-primary">
                      {inv.invite_type === 'email'
                        ? inv.email
                        : inv.status === 'requested'
                          ? `${inv.requester_email} wants to join`
                          : 'Invite link, waiting for a request'}
                    </p>
                    <p className="text-xs text-secondary">
                      {ROLE_LABEL[inv.role] ?? inv.role} · {inv.status === 'requested' ? 'Requested' : 'Pending'} · sent{' '}
                      {new Date(inv.created_at).toLocaleDateString()}
                    </p>
                  </div>
                  {inv.invite_type === 'link' && inv.status === 'requested' && (
                    <Button size="sm" icon={<Check size={12} />} onClick={() => approve(inv.id)}>
                      Approve
                    </Button>
                  )}
                  <Button size="sm" variant="ghost" icon={<X size={12} />} onClick={() => revoke(inv.id)} aria-label="Revoke invitation">
                    Revoke
                  </Button>
                </li>
              ))}
            </ul>
          </SectionCard>
        )}

        <SectionCard
          title="Members"
          actions={members ? <span className="text-xs text-secondary">{members.length} {members.length === 1 ? 'person' : 'people'}</span> : undefined}
          bodyClassName="p-0"
        >
          {members === null ? (
            <SkeletonRows rows={2} className="p-5" />
          ) : sortedMembers.length === 0 ? (
            <p className="px-5 py-6 text-sm text-secondary">No members to show.</p>
          ) : (
            <ul className="divide-y divide-hairline">
              {sortedMembers.map((m) => {
                const manageable = canManage(myRole, myId, m);
                const canTransfer = myRole === 'owner' && m.role !== 'owner' && m.id !== myId;
                return (
                  <li key={m.id} className="flex flex-wrap items-center gap-3 px-5 py-3">
                    <span
                      aria-hidden
                      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-xs font-semibold text-secondary"
                    >
                      {initials(m.name, m.email)}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-semibold text-primary">
                        {m.name || m.email}
                        {m.id === myId && <span className="ml-1.5 text-xs font-normal text-secondary">(you)</span>}
                      </p>
                      <p className="truncate text-xs text-secondary">{m.email}</p>
                    </div>
                    {manageable && roleOptions.length > 0 ? (
                      <Select
                        className="w-36"
                        ariaLabel={`Role for ${m.name || m.email}`}
                        value={m.role}
                        onChange={(v) => changeRole(m, v)}
                        options={(roleOptions.includes(m.role) ? roleOptions : [m.role, ...roleOptions]).map((r) => ({
                          value: r,
                          label: ROLE_LABEL[r] ?? r,
                        }))}
                      />
                    ) : (
                      <RolePill role={m.role} />
                    )}
                    <div className="flex w-[84px] items-center justify-end gap-1">
                      {canTransfer && (
                        <button
                          type="button"
                          onClick={() => setTransferring(m)}
                          title="Make owner"
                          aria-label={`Make ${m.name || m.email} the owner`}
                          className="flex h-8 w-8 items-center justify-center rounded-full text-secondary transition hover:bg-surface-subtle hover:text-primary"
                        >
                          <Crown size={14} />
                        </button>
                      )}
                      {manageable && (
                        <button
                          type="button"
                          onClick={() => setRemoving(m)}
                          title="Remove from workspace"
                          aria-label={`Remove ${m.name || m.email}`}
                          className="flex h-8 w-8 items-center justify-center rounded-full text-secondary transition hover:bg-surface-subtle hover:text-primary"
                        >
                          <Trash2 size={14} />
                        </button>
                      )}
                      {!canTransfer && !manageable && <span className="text-secondary">—</span>}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </SectionCard>

        <SectionCard title="What each role can do" bodyClassName="p-0">
          {rolesError ? (
            <div className="px-5 py-4">
              <Notice kind="error">{rolesError}</Notice>
            </div>
          ) : !roles ? (
            <SkeletonRows rows={2} className="p-5" />
          ) : (
            <>
              <ul className="space-y-2.5 border-b border-hairline px-5 py-4">
                {roles.roles.map((r) => (
                  <li key={r.key} className="flex flex-wrap items-center gap-2.5 text-[13px] text-secondary">
                    <RolePill role={r.key} />
                    <span>{r.description}</span>
                  </li>
                ))}
              </ul>
              <div className="overflow-x-auto px-5 py-3">
                <table className="w-full min-w-[560px] text-left text-[13px]">
                  <thead>
                    <tr className="border-b border-hairline text-xs text-secondary">
                      <th className="py-2 pr-3 font-medium">Group</th>
                      {roles.roles.map((r) => (
                        <th key={r.key} className="px-2 py-2 text-center font-medium">
                          {r.label}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {visibleMatrix.map((row) => (
                      <tr key={row.group} className="border-b border-hairline last:border-0">
                        <th scope="row" className="py-2.5 pr-3 font-semibold text-primary" title={row.detail}>
                          {row.group}
                          <span className="block text-[11px] font-normal text-secondary">{row.detail}</span>
                        </th>
                        {roles.roles.map((r) => (
                          <td key={r.key} className="px-2 py-2.5 text-center">
                            <AccessCell value={row.access[r.key] ?? 'none'} />
                          </td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
                {roles.notes.length > 0 && (
                  <ul className="mt-3 space-y-1 text-xs text-secondary">
                    {roles.notes.map((n) => (
                      <li key={n}>· {n}</li>
                    ))}
                  </ul>
                )}
              </div>
            </>
          )}
        </SectionCard>
      </div>

      <Modal
        open={inviteOpen}
        onClose={() => setInviteOpen(false)}
        title="Invite to workspace"
        description="Send an email invitation, or create a link people can use to request to join."
        icon={<UserPlus size={15} />}
        footer={
          <>
            <Button variant="secondary" onClick={() => setInviteOpen(false)}>
              {linkUrl ? 'Done' : 'Cancel'}
            </Button>
            {!linkUrl && (
              <Button loading={inviteBusy} onClick={() => submitInvite()} disabled={mode === 'email' && !email.trim()}>
                {mode === 'email' ? 'Send invitation' : 'Create invite link'}
              </Button>
            )}
          </>
        }
      >
        <form onSubmit={submitInvite} className="space-y-4">
          <PillTabs
            framed
            className="w-fit"
            value={mode}
            onChange={(v) => {
              setMode(v);
              setLinkUrl('');
              setInviteError('');
            }}
            items={[
              { value: 'email', label: 'Email', icon: <Mail size={13} /> },
              { value: 'link', label: 'Link', icon: <Link2 size={13} /> },
            ]}
          />
          {inviteError && <Notice kind="error">{inviteError}</Notice>}
          {mode === 'email' && (
            <Field label="Email address" htmlFor="invite-email" hint="They must sign in with this email to accept.">
              <input
                id="invite-email"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="jane.doe@company.com"
                className={inputClass}
                autoFocus
              />
            </Field>
          )}
          <Field label="Role" hint="Super admins are appointed by the owner from an existing member.">
            <Select
              ariaLabel="Role"
              value={inviteRole}
              onChange={setInviteRole}
              options={INVITABLE.map((r) => ({ value: r, label: r === 'viewer' ? 'Viewer (read-only)' : ROLE_LABEL[r] }))}
            />
          </Field>
          {linkUrl && (
            <div className="space-y-1.5">
              <Notice kind="success">Invite link created. Anyone who opens it can request to join.</Notice>
              <div className="flex items-center gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2">
                <span className="min-w-0 flex-1 truncate font-mono text-xs text-secondary">{linkUrl}</span>
                <Button size="sm" variant="secondary" icon={copied ? <Check size={12} /> : <Copy size={12} />} onClick={copyLink}>
                  {copied ? 'Copied' : 'Copy'}
                </Button>
              </div>
            </div>
          )}
          <button type="submit" hidden />
        </form>
      </Modal>

      <Modal
        open={!!removing}
        onClose={() => setRemoving(null)}
        title="Remove member?"
        icon={<Trash2 size={15} />}
        footer={
          <>
            <Button variant="secondary" onClick={() => setRemoving(null)}>
              Cancel
            </Button>
            <Button variant="danger" loading={busy} onClick={confirmRemove}>
              Remove
            </Button>
          </>
        }
      >
        <p className="text-sm text-secondary">
          {removing?.name || removing?.email} will lose access to this workspace. Their contributions to the workspace
          knowledge stay.
        </p>
      </Modal>

      <Modal
        open={!!transferring}
        onClose={() => setTransferring(null)}
        title="Transfer ownership?"
        icon={<Crown size={15} />}
        footer={
          <>
            <Button variant="secondary" onClick={() => setTransferring(null)}>
              Cancel
            </Button>
            <Button loading={busy} onClick={confirmTransfer}>
              Transfer ownership
            </Button>
          </>
        }
      >
        <p className="text-sm text-secondary">
          {transferring?.name || transferring?.email} becomes the owner, with control of billing and plans. There is one
          owner per workspace, so you become an admin.
        </p>
      </Modal>
    </PageContainer>
  );
}

export default function TeamPage() {
  const { user, loading } = useAuth();
  return (
    <DashboardLayout title="Team" bare>
      {loading ? (
        <PageContainer width="narrow">
          <SkeletonRows rows={3} />
        </PageContainer>
      ) : !isWorkspaceAdmin(user) ? (
        <PageContainer width="narrow">
          <EmptyCard
            icon={<Shield size={17} />}
            title="Only owners and admins manage the team"
            description="Ask the workspace owner if you need someone invited or a role changed."
          />
        </PageContainer>
      ) : (
        <TeamInner />
      )}
    </DashboardLayout>
  );
}
