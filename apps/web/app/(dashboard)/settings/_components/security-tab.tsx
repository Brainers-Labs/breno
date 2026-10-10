'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, Laptop, RefreshCw, ShieldCheck, Timer, TriangleAlert } from 'lucide-react';
import {
  Button, Card, Field, Modal, Notice, Pill, SectionCard, Select, SkeletonRows, Toggle, api, inputClass,
} from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';

interface Settings {
  workspace_name: string;
  retention_days: number;
  legal_hold: boolean;
  require_mfa: boolean;
  deletion_scheduled_for?: string | null;
  my_mfa_enabled: boolean;
  can_manage: boolean;
  is_owner: boolean;
  role: string;
}
interface Session {
  id: string;
  browser: string;
  os: string;
  ip: string;
  country: string;
  last_activity: string;
  created_at: string;
  current: boolean;
}
interface MFAStatus {
  enabled: boolean;
  enabled_at?: string;
  recovery_codes_left: number;
  pending: boolean;
}

const RETENTION = [
  { value: '0', label: 'Keep forever' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '180', label: '180 days' },
  { value: '365', label: '1 year' },
  { value: '730', label: '2 years' },
];

type Msg = { kind: 'error' | 'success'; text: string } | null;

function ago(iso: string): string {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
}

const err = (e: unknown, fallback: string) => (e instanceof Error ? e.message : fallback);

export function SecurityTab() {
  const [settings, setSettings] = useState<Settings | null>(null);
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [mfa, setMfa] = useState<MFAStatus | null>(null);
  const [retention, setRetention] = useState('0');
  const [hold, setHold] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [confirmName, setConfirmName] = useState('');
  const [mfaOpen, setMfaOpen] = useState(false);

  const applySettings = (s: Settings) => {
    setSettings(s);
    setRetention(String(s.retention_days ?? 0));
    setHold(!!s.legal_hold);
  };

  const loadSessions = useCallback(async () => {
    try {
      setSessions(await api<Session[]>('/api/security/sessions'));
    } catch (e) {
      setSessions([]);
      setMsg({ kind: 'error', text: err(e, 'Could not load sessions.') });
    }
  }, []);

  const loadMfa = useCallback(async () => {
    try {
      setMfa(await api<MFAStatus>('/api/security/mfa'));
    } catch {
      setMfa(null);
    }
  }, []);

  useEffect(() => {
    api<Settings>('/api/security/settings')
      .then(applySettings)
      .catch((e) => setMsg({ kind: 'error', text: err(e, 'Could not load security settings.') }));
    loadSessions();
    loadMfa();
  }, [loadSessions, loadMfa]);

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    setMsg(null);
    try {
      await fn();
    } catch (e) {
      setMsg({ kind: 'error', text: err(e, 'Something went wrong.') });
    } finally {
      setBusy(null);
    }
  };

  const saveRetention = () =>
    run('retention', async () => {
      applySettings(
        await api<Settings>('/api/security/retention', {
          method: 'PUT',
          body: JSON.stringify({ retention_days: Number(retention), legal_hold: hold }),
        }),
      );
      setMsg({ kind: 'success', text: 'Retention saved.' });
    });

  const setRequireMfa = (on: boolean) =>
    run('require', async () => {
      applySettings(await api<Settings>('/api/security/mfa-requirement', { method: 'PUT', body: JSON.stringify({ require_mfa: on }) }));
      setMsg({ kind: 'success', text: on ? 'Two-factor authentication is now required for everyone.' : 'Two-factor requirement turned off.' });
    });

  const revoke = (id: string) =>
    run(`revoke-${id}`, async () => {
      await api(`/api/security/sessions/${id}/revoke`, { method: 'POST', body: '{}' });
      await loadSessions();
      setMsg({ kind: 'success', text: 'Session signed out.' });
    });

  const deleteWorkspace = () =>
    run('delete', async () => {
      applySettings(await api<Settings>('/api/security/workspace/delete', { method: 'POST', body: JSON.stringify({ confirm: confirmName }) }));
      setConfirmName('');
      setMsg({ kind: 'success', text: 'Workspace deletion scheduled.' });
    });

  const restoreWorkspace = () =>
    run('restore', async () => {
      applySettings(await api<Settings>('/api/security/workspace/restore', { method: 'POST', body: '{}' }));
      setMsg({ kind: 'success', text: 'Workspace restored.' });
    });

  if (!settings) return msg ? <Notice kind={msg.kind}>{msg.text}</Notice> : <SkeletonRows rows={3} />;

  const canRequire = settings.role === 'owner' || settings.role === 'super_admin';
  const retentionDirty = Number(retention) !== settings.retention_days || hold !== settings.legal_hold;

  return (
    <div className="space-y-4">
      <p className="text-[13px] text-secondary">Data retention, sign-in protection and the devices signed in to your account</p>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

      {settings.can_manage && (
        <SectionCard
          icon={<Timer size={15} />}
          title="Data retention"
          description="How long chats, run history and notifications are kept. Knowledge, memory and the audit trail are never deleted by retention."
        >
          <div className="space-y-5">
            <Field label="Keep chats and history for">
              <Select ariaLabel="Retention window" value={retention} onChange={setRetention} options={RETENTION} className="max-w-[240px]" />
            </Field>
            <div className="flex items-center justify-between gap-4">
              <div>
                <p className="text-[13px] font-semibold text-primary">Legal hold</p>
                <p className="text-xs text-secondary">Pause deletion until you turn this off</p>
              </div>
              <Toggle checked={hold} onChange={setHold} label="Legal hold" />
            </div>
            <Button loading={busy === 'retention'} disabled={!retentionDirty} onClick={saveRetention}>
              Save retention
            </Button>
          </div>
        </SectionCard>
      )}

      <SectionCard icon={<ShieldCheck size={15} />} title="Multi-factor authentication" bodyClassName="space-y-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <p className="text-[13px] font-semibold text-primary">
              Two-factor authentication is {settings.my_mfa_enabled ? 'on' : 'off'}
            </p>
            <p className="text-xs text-secondary">
              {settings.my_mfa_enabled
                ? `Sign-ins ask for a code from your authenticator app${mfa ? ` · ${mfa.recovery_codes_left} recovery codes left` : ''}.`
                : 'Use an authenticator app to protect your account with a one-time code at sign-in.'}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Pill>
              {settings.my_mfa_enabled ? <Check size={11} /> : <span aria-hidden>○</span>}
              {settings.my_mfa_enabled ? 'On' : 'Off'}
            </Pill>
            <Button size="sm" variant={settings.my_mfa_enabled ? 'secondary' : 'inverted'} onClick={() => setMfaOpen(true)}>
              {settings.my_mfa_enabled ? 'Turn off' : 'Set up'}
            </Button>
          </div>
        </div>
        {settings.can_manage && (
          <div className="flex items-center justify-between gap-4 border-t border-hairline pt-4">
            <div>
              <p className="text-[13px] font-semibold text-primary">Require for everyone in this workspace</p>
              <p className="text-xs text-secondary">
                {canRequire
                  ? settings.my_mfa_enabled || settings.require_mfa
                    ? 'Members without two-factor are asked to set it up before they can continue.'
                    : 'Turn on two-factor for yourself first, so you can never lock yourself out.'
                  : 'Only the owner or a super admin can change this.'}
              </p>
            </div>
            <Toggle
              checked={settings.require_mfa}
              onChange={setRequireMfa}
              label="Require two-factor authentication"
              disabled={!canRequire || busy === 'require' || (!settings.require_mfa && !settings.my_mfa_enabled)}
            />
          </div>
        )}
      </SectionCard>

      <Card>
        <div className="flex items-center justify-between gap-4 border-b border-hairline px-5 py-4">
          <div className="flex items-center gap-2 text-sm font-semibold text-primary">
            <Laptop size={15} /> Active sessions
          </div>
          <Button size="sm" variant="ghost" icon={<RefreshCw size={12} />} onClick={() => { setSessions(null); loadSessions(); }}>
            Refresh
          </Button>
        </div>
        {sessions === null ? (
          <div className="p-5"><SkeletonRows rows={1} /></div>
        ) : sessions.length === 0 ? (
          <p className="px-5 py-4 text-xs text-secondary">No other active sessions.</p>
        ) : (
          <ul className="divide-y divide-hairline">
            {sessions.map((s) => (
              <li key={s.id} className="flex items-center justify-between gap-4 px-5 py-3.5">
                <div className="min-w-0">
                  <p className="text-[13px] font-semibold text-primary">
                    {[s.browser || 'Unknown browser', s.os].filter(Boolean).join(' · ')}
                    {s.current && <Pill className="ml-2 align-middle"><Check size={11} /> This device</Pill>}
                  </p>
                  <p className="text-xs text-secondary">
                    {[s.country, s.ip].filter(Boolean).join(' · ')}
                    {(s.country || s.ip) && ' · '}active {ago(s.last_activity)}
                  </p>
                </div>
                {!s.current && (
                  <Button size="sm" variant="danger" loading={busy === `revoke-${s.id}`} onClick={() => revoke(s.id)}>
                    Revoke
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>

      {settings.is_owner && (
        <Card>
          <div className="border-b border-hairline px-5 py-4">
            <p className="flex items-center gap-1.5 text-sm font-semibold text-action-primary">
              <TriangleAlert size={14} /> Danger zone
            </p>
            {settings.deletion_scheduled_for ? (
              <p className="mt-1 text-xs leading-relaxed text-secondary">
                This workspace is scheduled to be permanently erased on{' '}
                <span className="font-semibold text-action-primary">{new Date(settings.deletion_scheduled_for).toLocaleString()}</span>.
                You can restore it until then.
              </p>
            ) : (
              <p className="mt-1 text-xs leading-relaxed text-secondary">
                Access stops now and the workspace is permanently erased after 7 days. You can restore it until then.
                Other members lose access right away.
              </p>
            )}
          </div>
          <div className="space-y-3 px-5 py-4">
            {settings.deletion_scheduled_for ? (
              <Button variant="secondary" loading={busy === 'restore'} onClick={restoreWorkspace}>
                Restore workspace
              </Button>
            ) : (
              <>
                <Field
                  htmlFor="confirm-delete"
                  label={<>Type <span className="font-semibold">{settings.workspace_name}</span> to confirm</>}
                >
                  <input
                    id="confirm-delete"
                    className={inputClass}
                    value={confirmName}
                    onChange={(e) => setConfirmName(e.target.value)}
                    placeholder={settings.workspace_name}
                    autoComplete="off"
                  />
                </Field>
                <Button
                  variant="danger"
                  size="sm"
                  loading={busy === 'delete'}
                  disabled={confirmName.trim() !== settings.workspace_name}
                  onClick={deleteWorkspace}
                >
                  Delete workspace
                </Button>
              </>
            )}
          </div>
        </Card>
      )}

      <DeleteAccountCard />

      <MFAModal
        open={mfaOpen}
        enabled={settings.my_mfa_enabled}
        onClose={() => setMfaOpen(false)}
        onChanged={async (text) => {
          setMsg({ kind: 'success', text });
          applySettings(await api<Settings>('/api/security/settings'));
          loadMfa();
        }}
      />
    </div>
  );
}

/* ------------------------------------------------------- account deletion */

interface DeletionPreview {
  email: string;
  workspaces: string[];
  private_items: number;
  mfa_required: boolean;
  blockers: string[];
}
interface Receipt {
  subject_label: string;
  deleted_at: string;
  rows_deleted: Record<string, number>;
  files_deleted: number;
  graph_nodes_deleted: number;
  leftovers: string[];
}

// The account danger zone. Unlike the workspace one above it belongs to the
// person, not the workspace — a member sees it, and what it does is theirs: the
// content they kept private goes, the work they did in a workspace stays with
// their name taken off it, and they leave every workspace they were in.
function DeleteAccountCard() {
  const { logout } = useAuth();
  const [open, setOpen] = useState(false);
  const [preview, setPreview] = useState<DeletionPreview | null>(null);
  const [confirmEmail, setConfirmEmail] = useState('');
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [receipt, setReceipt] = useState<Receipt | null>(null);

  // The preview is what makes typed confirmation meaningful: it names the
  // address to type and says up front when the deletion is blocked, rather
  // than failing after the person has committed to it.
  useEffect(() => {
    if (!open || preview) return;
    api<DeletionPreview>('/api/me/deletion')
      .then(setPreview)
      .catch((e) => setError(err(e, 'Could not check what deleting your account would do.')));
  }, [open, preview]);

  const blocked = (preview?.blockers.length ?? 0) > 0;
  const emailMatches = !!preview && confirmEmail.trim().toLowerCase() === preview.email.toLowerCase();
  const ready = emailMatches && !blocked && (!preview?.mfa_required || code.trim().length >= 6);

  const submit = async () => {
    setBusy(true);
    setError('');
    try {
      setReceipt(
        await api<Receipt>('/api/me', {
          method: 'DELETE',
          body: JSON.stringify({ confirm: confirmEmail.trim(), code: code.trim() }),
        }),
      );
    } catch (e) {
      setError(err(e, 'Could not delete your account.'));
    } finally {
      setBusy(false);
    }
  };

  if (receipt) {
    const rows = Object.values(receipt.rows_deleted || {}).reduce((a, b) => a + b, 0);
    return (
      <Card>
        <div className="border-b border-hairline px-5 py-4">
          <p className="text-sm font-semibold text-primary">Your account has been deleted</p>
        </div>
        <div className="space-y-3 px-5 py-4">
          <p className="text-[13px] leading-relaxed text-secondary">
            {rows} record{rows === 1 ? '' : 's'}, {receipt.files_deleted} file
            {receipt.files_deleted === 1 ? '' : 's'}
            {receipt.graph_nodes_deleted > 0 && <>, {receipt.graph_nodes_deleted} graph nodes</>} removed. Work you did in
            a shared workspace stays there, with your name taken off it. A receipt was emailed to you.
          </p>
          {receipt.leftovers?.length > 0 && (
            <Notice kind="error">
              Some data could not be removed automatically ({receipt.leftovers.join('; ')}). Support has the receipt.
            </Notice>
          )}
          <Button onClick={logout}>Sign out</Button>
        </div>
      </Card>
    );
  }

  return (
    <Card>
      <div className="border-b border-hairline px-5 py-4">
        <p className="flex items-center gap-1.5 text-sm font-semibold text-action-primary">
          <TriangleAlert size={14} /> Delete your account
        </p>
        <p className="mt-1 text-xs leading-relaxed text-secondary">
          Erases you and everything you kept private. Your account is gone immediately — this cannot be undone or
          scheduled.
        </p>
      </div>
      <div className="space-y-3 px-5 py-4">
        {!open ? (
          <Button variant="danger" size="sm" onClick={() => setOpen(true)}>
            Delete my account
          </Button>
        ) : (
          <>
            {error && <Notice kind="error">{error}</Notice>}
            {!preview ? (
              <SkeletonRows rows={2} />
            ) : (
              <>
                <ul className="space-y-1 text-[13px] text-secondary">
                  <li>
                    <span className="font-semibold text-primary">{preview.private_items}</span> private item
                    {preview.private_items === 1 ? '' : 's'} of yours, and your personal memory, will be erased.
                  </li>
                  <li>
                    You will leave {preview.workspaces.length || 'no'} workspace
                    {preview.workspaces.length === 1 ? '' : 's'}
                    {preview.workspaces.length > 0 && ` (${preview.workspaces.join(', ')})`}. Anything you added there
                    stays, shown as added by a former member.
                  </li>
                </ul>
                {preview.blockers.map((b) => (
                  <Notice key={b} kind="error">
                    Before you can delete your account, {b}.
                  </Notice>
                ))}
                <Field
                  htmlFor="confirm-delete-account"
                  label={<>Type <span className="font-semibold">{preview.email}</span> to confirm</>}
                >
                  <input
                    id="confirm-delete-account"
                    className={inputClass}
                    value={confirmEmail}
                    onChange={(e) => setConfirmEmail(e.target.value)}
                    placeholder={preview.email}
                    autoComplete="off"
                  />
                </Field>
                {preview.mfa_required && (
                  <Field label="Code from your authenticator app" htmlFor="delete-account-code">
                    <input
                      id="delete-account-code"
                      className={inputClass}
                      value={code}
                      onChange={(e) => setCode(e.target.value)}
                      inputMode="numeric"
                      autoComplete="one-time-code"
                      maxLength={8}
                    />
                  </Field>
                )}
                <div className="flex items-center gap-2">
                  <Button variant="danger" size="sm" loading={busy} disabled={!ready} onClick={submit}>
                    Delete my account
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
                    Cancel
                  </Button>
                </div>
              </>
            )}
          </>
        )}
      </div>
    </Card>
  );
}

/* ------------------------------------------------------------- MFA modal */

function MFAModal({
  open,
  enabled,
  onClose,
  onChanged,
}: {
  open: boolean;
  enabled: boolean;
  onClose: () => void;
  onChanged: (text: string) => void;
}) {
  const [setup, setSetup] = useState<{ secret: string; otpauth_url: string } | null>(null);
  const [code, setCode] = useState('');
  const [codes, setCodes] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!open) {
      setSetup(null);
      setCode('');
      setCodes(null);
      setError('');
    }
  }, [open]);

  const go = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError('');
    try {
      await fn();
    } catch (e) {
      setError(err(e, 'Something went wrong.'));
    } finally {
      setBusy(false);
    }
  };

  const begin = () => go(async () => setSetup(await api('/api/security/mfa/setup', { method: 'POST', body: '{}' })));
  const enable = () =>
    go(async () => {
      const r = await api<{ recovery_codes: string[] }>('/api/security/mfa/enable', { method: 'POST', body: JSON.stringify({ code: code.trim() }) });
      setCodes(r.recovery_codes || []);
      onChanged('Two-factor authentication is on.');
    });
  const disable = () =>
    go(async () => {
      await api('/api/security/mfa/disable', { method: 'POST', body: JSON.stringify({ code: code.trim() }) });
      onChanged('Two-factor authentication is off.');
      onClose();
    });

  const copy = (t: string) => {
    navigator.clipboard?.writeText(t);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  let body: React.ReactNode;
  let footer: React.ReactNode;
  if (codes) {
    body = (
      <div className="space-y-3">
        <Notice kind="success">Save these recovery codes somewhere safe. Each works once if you lose your phone. They won&apos;t be shown again.</Notice>
        <div className="grid grid-cols-2 gap-2 rounded-[10px] border border-hairline bg-surface-subtle p-3 font-mono text-[13px] text-primary">
          {codes.map((c) => <span key={c}>{c}</span>)}
        </div>
      </div>
    );
    footer = (
      <>
        <Button variant="secondary" icon={copied ? <Check size={13} /> : <Copy size={13} />} onClick={() => copy(codes.join('\n'))}>
          {copied ? 'Copied' : 'Copy codes'}
        </Button>
        <Button onClick={onClose}>Done</Button>
      </>
    );
  } else if (enabled) {
    body = (
      <Field label="Code from your authenticator app, or a recovery code" htmlFor="mfa-off">
        <input id="mfa-off" className={inputClass} value={code} onChange={(e) => setCode(e.target.value)} autoComplete="one-time-code" />
      </Field>
    );
    footer = (
      <Button variant="danger" loading={busy} disabled={!code.trim()} onClick={disable}>
        Turn off two-factor
      </Button>
    );
  } else if (!setup) {
    body = (
      <p className="text-[13px] leading-relaxed text-secondary">
        You&apos;ll add Breno to an authenticator app (1Password, Google Authenticator, Authy…) and confirm with a 6-digit code.
      </p>
    );
    footer = <Button loading={busy} onClick={begin}>Start setup</Button>;
  } else {
    body = (
      <div className="space-y-4">
        <ol className="list-decimal space-y-1.5 pl-5 text-[13px] text-primary">
          <li>
            In your authenticator app, add an account with this setup key
            {' '}(or <a href={setup.otpauth_url} className="font-semibold underline">open it in your authenticator</a> on this device):
          </li>
        </ol>
        <div className="flex items-center gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2">
          <code className="flex-1 break-all font-mono text-[13px] text-primary">{setup.secret}</code>
          <button type="button" onClick={() => copy(setup.secret)} className="text-secondary hover:text-primary" aria-label="Copy setup key">
            {copied ? <Check size={14} /> : <Copy size={14} />}
          </button>
        </div>
        <Field label="Enter the 6-digit code it shows" htmlFor="mfa-code">
          <input id="mfa-code" className={inputClass} value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" maxLength={8} />
        </Field>
      </div>
    );
    footer = <Button loading={busy} disabled={code.trim().length < 6} onClick={enable}>Turn on</Button>;
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<ShieldCheck size={15} />}
      title={enabled && !codes ? 'Turn off two-factor authentication' : 'Set up two-factor authentication'}
      footer={footer}
      width="max-w-[480px]"
    >
      <div className="space-y-3">
        {error && <Notice kind="error">{error}</Notice>}
        {body}
      </div>
    </Modal>
  );
}
