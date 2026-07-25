'use client';

import React, { useEffect, useState, useCallback } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import Link from 'next/link';
import {
  Building2, ShieldCheck, Sparkles, Bell, Users, DatabaseZap, AlertTriangle,
  CheckCircle2, XCircle, ExternalLink,
} from 'lucide-react';

// ─── Types ────────────────────────────────────────────────────────────────────
type Tab = 'organization' | 'security' | 'ai' | 'notifications' | 'members' | 'data' | 'danger';

interface Profile {
  display_name?: string; legal_name?: string; industry?: string; company_size?: string;
  website?: string; support_email?: string; phone?: string; address?: string; city?: string;
  country?: string; timezone?: string; locale?: string; date_format?: string; tax_id?: string;
}
interface Security {
  session_timeout?: number; mfa_required?: boolean; password_min_length?: number;
  allowed_domains?: string; rate_limit_rpm?: number; audit_retention_days?: number; ip_allowlist?: string;
}
interface Notifications {
  email_enabled?: boolean; digest_frequency?: string; alert_email?: string; slack_webhook?: string;
}
interface AIConfig {
  provider?: string; api_base?: string; model?: string; embedding_model?: string;
  top_k?: number; min_confidence?: number; api_key_set?: boolean;
}

// ─── Primitives ───────────────────────────────────────────────────────────────
function Field({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-[11px] font-bold uppercase tracking-wider text-slate-500 dark:text-av-faint">{label}</span>
      {children}
      {hint && <span className="text-[11px] text-slate-400 dark:text-av-faint">{hint}</span>}
    </label>
  );
}

const inputCls = 'w-full bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] focus:border-indigo-500 dark:focus:border-electric/50 text-slate-800 dark:text-white px-3 py-2 rounded-xl text-sm outline-none transition';

function Text({ value, onChange, placeholder, type = 'text' }: { value: string; onChange: (v: string) => void; placeholder?: string; type?: string }) {
  return <input type={type} value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} className={inputCls} />;
}
function Select({ value, onChange, options }: { value: string; onChange: (v: string) => void; options: [string, string][] }) {
  return (
    <select value={value} onChange={(e) => onChange(e.target.value)} className={inputCls}>
      {options.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
    </select>
  );
}
function Toggle({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button type="button" onClick={() => onChange(!checked)} className="flex items-center gap-3 group">
      <span className={`relative w-10 h-6 rounded-full transition-colors ${checked ? 'bg-indigo-600 dark:bg-electric' : 'bg-slate-300 dark:bg-white/10'}`}>
        <span className={`absolute top-0.5 left-0.5 w-5 h-5 rounded-full bg-white transition-transform ${checked ? 'translate-x-4' : ''}`} />
      </span>
      <span className="text-sm text-slate-700 dark:text-av-mist">{label}</span>
    </button>
  );
}

const TABS: { id: Tab; label: string; icon: React.ReactNode }[] = [
  { id: 'organization', label: 'Organization', icon: <Building2 size={16} /> },
  { id: 'security', label: 'Security', icon: <ShieldCheck size={16} /> },
  { id: 'ai', label: 'AI & Knowledge', icon: <Sparkles size={16} /> },
  { id: 'notifications', label: 'Notifications', icon: <Bell size={16} /> },
  { id: 'members', label: 'Members & Access', icon: <Users size={16} /> },
  { id: 'data', label: 'Data & Compliance', icon: <DatabaseZap size={16} /> },
  { id: 'danger', label: 'Danger Zone', icon: <AlertTriangle size={16} /> },
];

const TIMEZONES = ['UTC', 'America/New_York', 'America/Chicago', 'America/Los_Angeles', 'Europe/London', 'Europe/Berlin', 'Asia/Dubai', 'Asia/Kolkata', 'Asia/Singapore', 'Australia/Sydney'];
const INDUSTRIES = ['Technology', 'Financial Services', 'Healthcare', 'Manufacturing', 'Retail', 'Education', 'Government', 'Media', 'Energy', 'Other'];
const SIZES = ['1-10', '11-50', '51-200', '201-500', '501-1000', '1001-5000', '5000+'];

export default function AdminSettingsPage() {
  const [tab, setTab] = useState<Tab>('organization');
  const [profile, setProfile] = useState<Profile>({});
  const [security, setSecurity] = useState<Security>({});
  const [notifications, setNotifications] = useState<Notifications>({});
  const [ai, setAI] = useState<AIConfig>({});
  const [aiKey, setAIKey] = useState('');
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);
  const [saving, setSaving] = useState<string | null>(null);
  const [testing, setTesting] = useState(false);

  const notify = (ok: boolean, text: string) => { setToast({ ok, text }); setTimeout(() => setToast(null), 3500); };

  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/settings');
      const data = await res.json();
      const s = data.data || {};
      setProfile(s.profile || {});
      setSecurity(s.security || { session_timeout: 60, rate_limit_rpm: 100, password_min_length: 8, audit_retention_days: 90 });
      setNotifications(s.notifications || { digest_frequency: 'weekly' });
    } catch { /* ignore */ }
    try {
      const res = await fetch('/api/settings/ai');
      const data = await res.json();
      setAI(data.data || {});
    } catch { /* ignore */ }
  }, []);

  useEffect(() => { load(); }, [load]);

  const saveSection = async (section: string, payload: Profile | Security | Notifications) => {
    setSaving(section);
    try {
      const res = await fetch('/api/settings', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ [section]: payload }),
      });
      const data = await res.json();
      if (res.ok && (data.success ?? data.data?.success)) notify(true, 'Saved successfully');
      else notify(false, data.error?.message || 'Save failed');
    } catch { notify(false, 'Network error'); }
    finally { setSaving(null); }
  };

  const saveAI = async () => {
    setSaving('ai');
    try {
      const res = await fetch('/api/settings/ai', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...ai, api_key: aiKey }),
      });
      const data = await res.json();
      if (res.ok && (data.success ?? data.data?.success)) {
        notify(true, 'AI configuration saved and applied');
        setAI(prev => ({ ...prev, api_key_set: prev.api_key_set || aiKey.length > 0 }));
        setAIKey('');
      } else notify(false, data.error?.message || 'Save failed');
    } catch { notify(false, 'Network error'); }
    finally { setSaving(null); }
  };

  const testAI = async () => {
    setTesting(true);
    try {
      const res = await fetch('/api/settings/ai/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ api_key: aiKey, api_base: ai.api_base || '' }),
      });
      const data = await res.json();
      const r = data.data || data;
      notify(!!r.ok, r.ok ? 'Connection successful' : (r.message || 'Connection failed'));
    } catch { notify(false, 'Network error'); }
    finally { setTesting(false); }
  };

  return (
    <DashboardLayout title="Settings">
      <div className="max-w-5xl mx-auto">
        <div className="mb-6">
          <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Organization Settings</h2>
          <p className="text-sm text-slate-500 dark:text-av-faint mt-1">Configure your organization profile, security, AI, and data controls.</p>
        </div>

        <div className="flex flex-col lg:flex-row gap-6">
          {/* Tab rail */}
          <nav className="lg:w-56 flex-shrink-0 flex lg:flex-col gap-1 overflow-x-auto pb-2 lg:pb-0">
            {TABS.map(t => (
              <button key={t.id} onClick={() => setTab(t.id)}
                className={`flex items-center gap-2.5 px-3 py-2 rounded-xl text-sm font-medium whitespace-nowrap transition-colors ${
                  tab === t.id
                    ? 'bg-indigo-500/10 dark:bg-electric/15 text-indigo-600 dark:text-white'
                    : `text-slate-600 dark:text-av-faint hover:bg-slate-100 dark:hover:bg-white/[0.05] ${t.id === 'danger' ? 'hover:text-red-600 dark:hover:text-red-400' : ''}`
                }`}>
                {t.icon}{t.label}
              </button>
            ))}
          </nav>

          {/* Panel */}
          <div className="flex-1 min-w-0">
            {tab === 'organization' && (
              <Card className="space-y-5">
                <SectionHead icon={<Building2 size={18} className="text-indigo-500 dark:text-electric" />} title="Organization Profile" sub="Basic details about your company." />
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Display Name"><Text value={profile.display_name || ''} onChange={v => setProfile({ ...profile, display_name: v })} placeholder="Acme Inc." /></Field>
                  <Field label="Legal Name"><Text value={profile.legal_name || ''} onChange={v => setProfile({ ...profile, legal_name: v })} placeholder="Acme Corporation Ltd." /></Field>
                  <Field label="Industry"><Select value={profile.industry || ''} onChange={v => setProfile({ ...profile, industry: v })} options={[['', 'Select…'], ...INDUSTRIES.map(i => [i, i] as [string, string])]} /></Field>
                  <Field label="Company Size"><Select value={profile.company_size || ''} onChange={v => setProfile({ ...profile, company_size: v })} options={[['', 'Select…'], ...SIZES.map(s => [s, `${s} employees`] as [string, string])]} /></Field>
                  <Field label="Website"><Text value={profile.website || ''} onChange={v => setProfile({ ...profile, website: v })} placeholder="https://acme.com" /></Field>
                  <Field label="Support Email"><Text type="email" value={profile.support_email || ''} onChange={v => setProfile({ ...profile, support_email: v })} placeholder="support@acme.com" /></Field>
                  <Field label="Phone"><Text value={profile.phone || ''} onChange={v => setProfile({ ...profile, phone: v })} placeholder="+1 555 000 0000" /></Field>
                  <Field label="Tax / VAT ID"><Text value={profile.tax_id || ''} onChange={v => setProfile({ ...profile, tax_id: v })} placeholder="US-123456789" /></Field>
                  <Field label="Address"><Text value={profile.address || ''} onChange={v => setProfile({ ...profile, address: v })} placeholder="123 Market St" /></Field>
                  <Field label="City"><Text value={profile.city || ''} onChange={v => setProfile({ ...profile, city: v })} placeholder="San Francisco" /></Field>
                  <Field label="Country"><Text value={profile.country || ''} onChange={v => setProfile({ ...profile, country: v })} placeholder="United States" /></Field>
                  <Field label="Timezone"><Select value={profile.timezone || 'UTC'} onChange={v => setProfile({ ...profile, timezone: v })} options={TIMEZONES.map(t => [t, t] as [string, string])} /></Field>
                  <Field label="Locale"><Select value={profile.locale || 'en-US'} onChange={v => setProfile({ ...profile, locale: v })} options={[['en-US', 'English (US)'], ['en-GB', 'English (UK)'], ['fr-FR', 'French'], ['de-DE', 'German'], ['es-ES', 'Spanish'], ['ar-AE', 'Arabic']]} /></Field>
                  <Field label="Date Format"><Select value={profile.date_format || 'MM/DD/YYYY'} onChange={v => setProfile({ ...profile, date_format: v })} options={[['MM/DD/YYYY', 'MM/DD/YYYY'], ['DD/MM/YYYY', 'DD/MM/YYYY'], ['YYYY-MM-DD', 'YYYY-MM-DD']]} /></Field>
                </div>
                <SaveBar saving={saving === 'profile'} onSave={() => saveSection('profile', profile)} />
              </Card>
            )}

            {tab === 'security' && (
              <Card className="space-y-5">
                <SectionHead icon={<ShieldCheck size={18} className="text-indigo-500 dark:text-electric" />} title="Security & Access" sub="Session, authentication, and rate-limit policy." />
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Session Timeout (minutes)"><Text type="number" value={String(security.session_timeout ?? 60)} onChange={v => setSecurity({ ...security, session_timeout: parseInt(v) || 0 })} /></Field>
                  <Field label="Min Password Length"><Text type="number" value={String(security.password_min_length ?? 8)} onChange={v => setSecurity({ ...security, password_min_length: parseInt(v) || 0 })} /></Field>
                  <Field label="API Rate Limit (req/min)"><Text type="number" value={String(security.rate_limit_rpm ?? 100)} onChange={v => setSecurity({ ...security, rate_limit_rpm: parseInt(v) || 0 })} /></Field>
                  <Field label="Audit Log Retention (days)"><Text type="number" value={String(security.audit_retention_days ?? 90)} onChange={v => setSecurity({ ...security, audit_retention_days: parseInt(v) || 0 })} /></Field>
                  <Field label="Allowed Email Domains" hint="Comma-separated; used for member auto-join."><Text value={security.allowed_domains || ''} onChange={v => setSecurity({ ...security, allowed_domains: v })} placeholder="acme.com, partner.org" /></Field>
                  <Field label="IP Allowlist" hint="Comma-separated CIDRs; blank = allow all."><Text value={security.ip_allowlist || ''} onChange={v => setSecurity({ ...security, ip_allowlist: v })} placeholder="10.0.0.0/8, 203.0.113.4" /></Field>
                </div>
                <div className="pt-1"><Toggle checked={!!security.mfa_required} onChange={v => setSecurity({ ...security, mfa_required: v })} label="Require multi-factor authentication for all members" /></div>
                <SaveBar saving={saving === 'security'} onSave={() => saveSection('security', security)} />
              </Card>
            )}

            {tab === 'ai' && (
              <Card className="space-y-5">
                <SectionHead icon={<Sparkles size={18} className="text-indigo-500 dark:text-electric" />} title="AI & Knowledge Base" sub="Provider credentials and retrieval tuning. Powers the assistant, ingestion, and graph extraction." />
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Provider"><Select value={ai.provider || 'qwen'} onChange={v => setAI({ ...ai, provider: v })} options={[['qwen', 'Qwen (DashScope)'], ['glm', 'GLM (Zhipu)'], ['openai', 'ChatGPT (OpenAI)'], ['gemini', 'Gemini (Google, OpenAI-compatible endpoint)'], ['openai-compatible', 'OpenAI-compatible (custom)']]} /></Field>
                  <Field label="Generation Model"><Text value={ai.model || ''} onChange={v => setAI({ ...ai, model: v })} placeholder="qwen-plus" /></Field>
                  <Field label="API Base URL"><Text value={ai.api_base || ''} onChange={v => setAI({ ...ai, api_base: v })} placeholder="https://dashscope-intl.aliyuncs.com/compatible-mode/v1" /></Field>
                  <Field label="Embedding Model"><Text value={ai.embedding_model || ''} onChange={v => setAI({ ...ai, embedding_model: v })} placeholder="text-embedding-v3" /></Field>
                  <Field label="Retrieval Top-K"><Text type="number" value={String(ai.top_k ?? 8)} onChange={v => setAI({ ...ai, top_k: parseInt(v) || 0 })} /></Field>
                  <Field label="Min Confidence (0–1)"><Text type="number" value={String(ai.min_confidence ?? 0.3)} onChange={v => setAI({ ...ai, min_confidence: parseFloat(v) || 0 })} /></Field>
                  <Field label="API Key" hint={ai.api_key_set ? 'A key is saved. Enter a new one to replace it.' : 'Required for the assistant, ingestion, and graph extraction.'}>
                    <Text type="password" value={aiKey} onChange={setAIKey} placeholder={ai.api_key_set ? '•••••••••• (saved)' : 'sk-…'} />
                  </Field>
                </div>
                <div className="flex flex-wrap items-center gap-3 pt-3 border-t border-slate-100 dark:border-white/[0.08]">
                  <Button variant="primary" loading={saving === 'ai'} onClick={saveAI}>Save &amp; Apply</Button>
                  <Button variant="outline" loading={testing} onClick={testAI}>Test Connection</Button>
                  <span className="text-xs text-slate-400 dark:text-av-faint">Saving applies the key immediately — no restart.</span>
                </div>
              </Card>
            )}

            {tab === 'notifications' && (
              <Card className="space-y-5">
                <SectionHead icon={<Bell size={18} className="text-indigo-500 dark:text-electric" />} title="Notifications" sub="How and where your organization receives alerts." />
                <Toggle checked={!!notifications.email_enabled} onChange={v => setNotifications({ ...notifications, email_enabled: v })} label="Enable email notifications" />
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Digest Frequency"><Select value={notifications.digest_frequency || 'weekly'} onChange={v => setNotifications({ ...notifications, digest_frequency: v })} options={[['off', 'Off'], ['daily', 'Daily'], ['weekly', 'Weekly'], ['monthly', 'Monthly']]} /></Field>
                  <Field label="Alert Email"><Text type="email" value={notifications.alert_email || ''} onChange={v => setNotifications({ ...notifications, alert_email: v })} placeholder="alerts@acme.com" /></Field>
                  <Field label="Slack Webhook URL"><Text value={notifications.slack_webhook || ''} onChange={v => setNotifications({ ...notifications, slack_webhook: v })} placeholder="https://hooks.slack.com/services/…" /></Field>
                </div>
                <SaveBar saving={saving === 'notifications'} onSave={() => saveSection('notifications', notifications)} />
              </Card>
            )}

            {tab === 'members' && (
              <Card className="space-y-4">
                <SectionHead icon={<Users size={18} className="text-indigo-500 dark:text-electric" />} title="Members & Access" sub="Manage who can access your organization and how they authenticate." />
                <LinkRow href="/admin/users" title="Users & Roles" desc="Invite members, assign roles, deactivate accounts." />
                <LinkRow href="/admin/usage" title="Usage & Seats" desc="Review per-member and org-wide usage." />
                <div className="rounded-xl border border-slate-200 dark:border-white/[0.08] p-4 text-sm text-slate-600 dark:text-av-faint">
                  <p className="font-semibold text-slate-700 dark:text-av-mist mb-1">Single Sign-On (SSO) &amp; SCIM</p>
                  <p>OIDC sign-in and SCIM provisioning are supported. Configure your issuer and client via the <code className="text-indigo-500 dark:text-electric">OIDC_ISSUER</code> / <code className="text-indigo-500 dark:text-electric">OIDC_CLIENT_ID</code> environment settings.</p>
                </div>
              </Card>
            )}

            {tab === 'data' && (
              <Card className="space-y-4">
                <SectionHead icon={<DatabaseZap size={18} className="text-indigo-500 dark:text-electric" />} title="Data & Compliance" sub="GDPR data-subject requests, audit export, and retention." />
                <LinkRow href="/admin/audit" title="Audit Log" desc="View and export the full audit trail." />
                <LinkRow href="/admin/compliance" title="Data Subject Rights (DSR)" desc="Request user data export or erasure per GDPR." />
              </Card>
            )}

            {tab === 'danger' && (
              <Card className="space-y-4 border-red-500/30">
                <SectionHead icon={<AlertTriangle size={18} className="text-red-500 dark:text-red-400" />} title="Danger Zone" sub="Irreversible and destructive actions." />
                <div className="flex items-center justify-between rounded-xl border border-red-500/30 bg-red-500/[0.04] p-4">
                  <div><p className="text-sm font-semibold text-slate-800 dark:text-white">Delete Organization</p><p className="text-xs text-slate-500 dark:text-av-faint">Permanently removes all data. This cannot be undone.</p></div>
                  <button disabled className="px-4 py-2 rounded-xl text-sm font-medium bg-red-600/50 text-white cursor-not-allowed" title="Contact support to delete your organization">Delete</button>
                </div>
              </Card>
            )}
          </div>
        </div>
      </div>

      {toast && (
        <div className={`fixed bottom-6 right-6 z-50 flex items-center gap-2 px-5 py-3.5 rounded-xl border shadow-2xl text-sm font-medium ${
          toast.ok ? 'bg-emerald-50 dark:bg-av-surface-2 dark:backdrop-blur-xl border-emerald-500/30 dark:border-av-emerald/30 text-emerald-700 dark:text-av-emerald'
                   : 'bg-red-50 dark:bg-av-surface-2 dark:backdrop-blur-xl border-red-500/30 dark:border-red-500/30 text-red-700 dark:text-red-400'}`}>
          {toast.ok ? <CheckCircle2 size={16} /> : <XCircle size={16} />}{toast.text}
        </div>
      )}
    </DashboardLayout>
  );
}

function SectionHead({ icon, title, sub }: { icon: React.ReactNode; title: string; sub: string }) {
  return (
    <div className="flex items-start gap-3 pb-1">
      <div className="mt-0.5">{icon}</div>
      <div>
        <h3 className="font-display text-base font-bold text-slate-800 dark:text-white">{title}</h3>
        <p className="text-xs text-slate-500 dark:text-av-faint mt-0.5">{sub}</p>
      </div>
    </div>
  );
}
function SaveBar({ saving, onSave }: { saving: boolean; onSave: () => void }) {
  return (
    <div className="flex justify-end pt-3 border-t border-slate-100 dark:border-white/[0.08]">
      <Button variant="primary" loading={saving} onClick={onSave}>Save Changes</Button>
    </div>
  );
}
function LinkRow({ href, title, desc }: { href: string; title: string; desc: string }) {
  return (
    <Link href={href} className="flex items-center justify-between rounded-xl border border-slate-200 dark:border-white/[0.08] p-4 hover:border-indigo-500/40 dark:hover:border-electric/40 hover:bg-slate-50 dark:hover:bg-white/[0.04] transition-colors">
      <div><p className="text-sm font-semibold text-slate-800 dark:text-white">{title}</p><p className="text-xs text-slate-500 dark:text-av-faint">{desc}</p></div>
      <ExternalLink size={16} className="text-slate-400 dark:text-av-faint" />
    </Link>
  );
}
