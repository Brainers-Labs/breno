'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  ClipboardCheck,
  Copy,
  Download,
  HelpCircle,
  KeyRound,
  Loader2,
  Mail,
  MessageCircle,
  Moon,
  Plug,
  Save,
  ShieldCheck,
  Sliders,
  Sparkles,
  Sun,
  User,
  Volume2,
  X,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { useTheme } from '@/components/providers/theme-provider';
import { INTRO_SEEN_KEY } from '@/components/pwa/intro-gate';

type Pane = 'account' | 'appearance' | 'preferences' | 'tts' | 'quiz' | 'model' | 'api' | 'whatsapp' | 'privacy';

const NAV: { id: Pane; label: string; icon: typeof User }[] = [
  { id: 'account', label: 'Account', icon: User },
  { id: 'appearance', label: 'Appearance', icon: Sun },
  { id: 'preferences', label: 'Preferences', icon: Sliders },
  { id: 'tts', label: 'Text to Speech', icon: Volume2 },
  { id: 'quiz', label: 'Quiz', icon: ClipboardCheck },
  { id: 'model', label: 'Model', icon: Sparkles },
  { id: 'api', label: 'API & MCP', icon: Plug },
  { id: 'whatsapp', label: 'WhatsApp', icon: MessageCircle },
  { id: 'privacy', label: 'Data & Privacy', icon: ShieldCheck },
];

const DEPTH_KEY = 'breno-default-depth';
const TTS_VOICE_KEY = 'breno-tts-voice';
const TTS_RATE_KEY = 'breno-tts-rate';

function AccountPane() {
  const { user, updateUser } = useAuth();
  const [name, setName] = useState(user?.name || '');
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [introReset, setIntroReset] = useState(false);

  const replayIntro = () => {
    localStorage.removeItem(INTRO_SEEN_KEY);
    setIntroReset(true);
    setTimeout(() => setIntroReset(false), 2500);
  };

  const save = async () => {
    setSaving(true);
    setSaved(false);
    try {
      const res = await fetch('/api/profile', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name }),
      });
      const data = await res.json();
      if (data.success) {
        updateUser({ name: data.data?.name ?? name });
        setSaved(true);
        setTimeout(() => setSaved(false), 2000);
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-5">
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Full name</label>
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="mt-1.5 w-full px-3 py-2 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 focus:border-ink-500"
        />
      </div>
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Email</label>
        <div className="mt-1.5 flex items-center gap-2 px-3 py-2 rounded-lg border border-ink-075 dark:border-ink-700 text-sm text-ink-500">
          <Mail size={14} /> {user?.email}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">Email can&rsquo;t be changed here.</p>
      </div>
      <div className="flex items-center justify-between pt-2 border-t border-ink-075 dark:border-ink-700">
        <span className="text-xs text-ink-500">Role: <span className="font-semibold text-ink-700 dark:text-ink-150">{user?.role || 'Member'}</span></span>
        <button
          onClick={save}
          disabled={saving}
          className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold disabled:opacity-40 transition"
        >
          {saving ? <Loader2 size={13} className="animate-spin" /> : saved ? <Save size={13} /> : <Save size={13} />}
          {saved ? 'Saved' : 'Save'}
        </button>
      </div>
      <div className="flex items-center gap-2">
        <button
          onClick={replayIntro}
          className="text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 underline underline-offset-2 transition"
        >
          Replay welcome intro
        </button>
        {introReset && <span className="text-[11px] text-ink-500">You&rsquo;ll see it next time you sign in.</span>}
      </div>
    </div>
  );
}

function AppearancePane() {
  const { theme, setTheme } = useTheme();
  return (
    <div className="space-y-3">
      <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Theme</label>
      <div className="flex gap-2">
        {(['light', 'dark'] as const).map((t) => (
          <button
            key={t}
            onClick={() => setTheme(t)}
            className={`flex-1 flex items-center justify-center gap-2 px-4 py-3 rounded-lg border text-sm font-semibold transition ${
              theme === t ? 'border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'border-ink-150 dark:border-ink-700 text-ink-500 hover:border-ink-500'
            }`}
          >
            {t === 'light' ? <Sun size={15} /> : <Moon size={15} />}
            {t === 'light' ? 'Light' : 'Dark'}
          </button>
        ))}
      </div>
    </div>
  );
}

const AUTONOMY_LEVEL_KEY = 'breno-autonomy-max-level';

function PreferencesPane() {
  const [depth, setDepth] = useState('detailed');
  const [maxAutonomy, setMaxAutonomy] = useState(3);

  useEffect(() => {
    setDepth(localStorage.getItem(DEPTH_KEY) || 'detailed');
    const storedLvl = localStorage.getItem(AUTONOMY_LEVEL_KEY);
    if (storedLvl !== null) setMaxAutonomy(parseInt(storedLvl, 10));
  }, []);

  const update = (v: string) => { setDepth(v); localStorage.setItem(DEPTH_KEY, v); };
  const updateAutonomy = (lvl: number) => {
    setMaxAutonomy(lvl);
    localStorage.setItem(AUTONOMY_LEVEL_KEY, lvl.toString());
    window.dispatchEvent(new CustomEvent('autonomy-level-changed', { detail: lvl }));
  };

  return (
    <div className="space-y-5">
      <div className="space-y-3">
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Default summary depth</label>
        <p className="text-xs text-ink-500 -mt-1.5">Used when you add new content, until you change it for that item.</p>
        <div className="flex flex-col gap-2">
          {[
            { value: 'concise', label: 'Concise summary' },
            { value: 'detailed', label: 'Detailed summary' },
            { value: 'full-notes', label: 'Open reader' },
          ].map(opt => (
            <button
              key={opt.value}
              onClick={() => update(opt.value)}
              className={`flex items-center justify-between px-3.5 py-2.5 rounded-lg border text-sm transition ${
                depth === opt.value ? 'border-ink-1000 dark:border-paper-0 text-ink-1000 dark:text-paper-0 font-semibold' : 'border-ink-150 dark:border-ink-700 text-ink-500 hover:border-ink-500'
              }`}
            >
              {opt.label}
              {depth === opt.value && <span className="h-2 w-2 rounded-full bg-ink-1000 dark:bg-paper-0" />}
            </button>
          ))}
        </div>
      </div>

      <div className="pt-4 border-t border-ink-075 dark:border-ink-700 space-y-3">
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">
          Autonomy Ladder Ceiling (Levels 0–3)
        </label>
        <p className="text-xs text-ink-500 -mt-1.5">
          Sets maximum autonomy ceiling for actions. Level 4–5 are pre-MVP blocked.
        </p>
        <div className="grid grid-cols-1 gap-2">
          {[
            { level: 0, label: "Level 0: Observe Only", desc: "Passive indexing only. No suggestions or automated drafts." },
            { level: 1, label: "Level 1: Suggest", desc: "Proactive recommendations sent into your notification inbox." },
            { level: 2, label: "Level 2: Prepare Drafts", desc: "AI synthesizes email, calendar, and task drafts awaiting your review." },
            { level: 3, label: "Level 3: Controlled Execution", desc: "Full action execution enabled strictly under human confirmation." },
          ].map(opt => (
            <button
              key={opt.level}
              type="button"
              onClick={() => updateAutonomy(opt.level)}
              className={`flex flex-col text-left px-3.5 py-2 rounded-lg border text-sm transition ${
                maxAutonomy === opt.level
                  ? 'border-brand-emerald bg-brand-soft-mint/20 dark:bg-brand-forest text-ink-900 dark:text-paper-0 font-semibold'
                  : 'border-ink-150 dark:border-ink-700 text-ink-500 hover:border-ink-400'
              }`}
            >
              <div className="flex items-center justify-between w-full">
                <span className="font-semibold text-xs text-ink-900 dark:text-paper-100">{opt.label}</span>
                {maxAutonomy === opt.level && <span className="h-2 w-2 rounded-full bg-brand-emerald" />}
              </div>
              <span className="text-[11px] text-ink-500 font-normal mt-0.5">{opt.desc}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

function TTSPane() {
  const [voices, setVoices] = useState<SpeechSynthesisVoice[]>([]);
  const [voiceURI, setVoiceURI] = useState('');
  const [rate, setRate] = useState(1);

  useEffect(() => {
    setVoiceURI(localStorage.getItem(TTS_VOICE_KEY) || '');
    setRate(Number(localStorage.getItem(TTS_RATE_KEY)) || 1);
    if (typeof window === 'undefined' || !window.speechSynthesis) return;
    const load = () => setVoices(window.speechSynthesis.getVoices());
    load();
    window.speechSynthesis.onvoiceschanged = load;
  }, []);

  const updateVoice = (v: string) => { setVoiceURI(v); localStorage.setItem(TTS_VOICE_KEY, v); };
  const updateRate = (r: number) => { setRate(r); localStorage.setItem(TTS_RATE_KEY, String(r)); };

  return (
    <div className="space-y-5">
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Voice</label>
        {voices.length === 0 ? (
          <p className="mt-1.5 text-xs text-ink-500">No voices available in this browser.</p>
        ) : (
          <select
            value={voiceURI}
            onChange={(e) => updateVoice(e.target.value)}
            className="mt-1.5 w-full px-3 py-2 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0"
          >
            <option value="">System default</option>
            {voices.map(v => (
              <option key={v.voiceURI} value={v.voiceURI}>{v.name} ({v.lang})</option>
            ))}
          </select>
        )}
      </div>
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Speed — {rate.toFixed(1)}x</label>
        <input
          type="range" min={0.5} max={1.5} step={0.1} value={rate}
          onChange={(e) => updateRate(Number(e.target.value))}
          className="mt-1.5 w-full accent-ink-1000 dark:accent-paper-0"
        />
      </div>
      <p className="text-[11px] text-ink-500 pt-2 border-t border-ink-075 dark:border-ink-700">Used by the Listen button on a card's Notebook tab.</p>
    </div>
  );
}

function QuizPane() {
  return (
    <div className="rounded-lg border border-ink-075 dark:border-ink-700 p-4 space-y-2">
      <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Set a reminder</p>
      <p className="text-xs text-ink-500">
        On the <Link href="/agents" className="font-semibold underline underline-offset-2">Agents page</Link>, give
        NotificationAgent a goal like &ldquo;remind me to review my due cards tomorrow at 6pm&rdquo; and it&rsquo;ll ping the
        bell icon when it&rsquo;s time. Automatic streak and challenge-completion notifications are still planned for a
        future release — for now, questions you mark &ldquo;Schedule for review&rdquo; are flagged Due on the quiz table.
      </p>
    </div>
  );
}

interface ProviderRow {
  provider_name: string;
  model_name: string;
  enabled: boolean;
  is_default: boolean;
  api_key_set: boolean;
}

// Known provider catalog for the picker (PE audit item 8: "Model selection").
// Only qwen has a platform-wide key already configured; every other option
// needs your own API key stored here (encrypted) before picking it actually
// changes anything a chat uses — the resolver falls back to the platform
// default whenever a provider has no stored key. Claude/Anthropic is
// deliberately not offered here: it only participates today as the
// platform-wide fallback (env-configured, real Anthropic wire format via a
// dedicated client) — this per-org picker always builds a generic OpenAI-
// compatible client, which is the right shape for qwen/glm/openai/gemini but
// would silently misconfigure Anthropic's genuinely different API shape.
const MODEL_CATALOG: { name: string; label: string; defaultModel: string; endpoint: string; needsKey: boolean }[] = [
  { name: 'qwen', label: 'Qwen (platform default)', defaultModel: 'qwen-plus', endpoint: '', needsKey: false },
  { name: 'glm', label: 'GLM (Zhipu)', defaultModel: 'glm-4-flash', endpoint: 'https://open.bigmodel.cn/api/paas/v4', needsKey: true },
  { name: 'openai', label: 'ChatGPT (OpenAI)', defaultModel: 'gpt-4o', endpoint: 'https://api.openai.com/v1', needsKey: true },
  { name: 'gemini', label: 'Gemini (Google)', defaultModel: 'gemini-2.5-flash', endpoint: 'https://generativelanguage.googleapis.com/v1beta/openai', needsKey: true },
];

function ModelPane() {
  const [rows, setRows] = useState<Record<string, ProviderRow>>({});
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState<string | null>(null);
  const [keyInput, setKeyInput] = useState('');
  const [modelInput, setModelInput] = useState('');
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');

  const load = () => {
    fetch('/api/providers')
      .then(r => r.json())
      .then(d => {
        const byName: Record<string, ProviderRow> = {};
        for (const p of (Array.isArray(d.data) ? d.data : [])) byName[p.provider_name] = p;
        setRows(byName);
      })
      .catch(() => setRows({}))
      .finally(() => setLoading(false));
  };
  useEffect(load, []);

  const activate = async (name: string, defaultModel: string, endpoint: string, apiKey?: string, model?: string) => {
    setSaving(true);
    setErr('');
    try {
      const res = await fetch('/api/providers', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          provider_name: name,
          model_name: model || rows[name]?.model_name || defaultModel,
          endpoint,
          enabled: true,
          is_default: true,
          ...(apiKey ? { api_key: apiKey } : {}),
        }),
      });
      if (!res.ok) {
        const d = await res.json().catch(() => null);
        setErr(d?.error?.message || 'Could not save that model.');
        return;
      }
      setEditing(null);
      setKeyInput('');
      setModelInput('');
      load();
    } finally {
      setSaving(false);
    }
  };

  if (loading) {
    return (
      <div className="py-10 flex justify-center text-ink-500">
        <Loader2 size={20} className="animate-spin" />
      </div>
    );
  }

  const currentDefault = Object.values(rows).find(r => r.is_default)?.provider_name || 'qwen';

  return (
    <div className="space-y-3">
      <p className="text-sm text-ink-700 dark:text-ink-150">
        Pick which model Breno uses to chat and generate. Qwen and GLM work out of the box; Claude, ChatGPT and
        Gemini need your own API key.
      </p>
      {err && <p className="text-xs text-error">{err}</p>}
      <div className="space-y-2">
        {MODEL_CATALOG.map(({ name, label, defaultModel, endpoint, needsKey }) => {
          const row = rows[name];
          const isActive = currentDefault === name;
          const isEditing = editing === name;
          const usable = !needsKey || row?.api_key_set;
          return (
            <div key={name} className="rounded-lg border border-ink-075 dark:border-ink-700 p-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 min-w-0">
                  <span className="text-sm font-semibold text-ink-1000 dark:text-paper-0 truncate">{label}</span>
                  {isActive && (
                    <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-brand-emerald/10 text-brand-emerald dark:text-brand-mint text-[10px] font-bold uppercase tracking-wide">
                      <Check size={10} /> Active
                    </span>
                  )}
                  {needsKey && (
                    <span className="text-[10px] text-ink-500">{row?.api_key_set ? 'key saved' : 'needs your key'}</span>
                  )}
                </div>
                {!isActive && (
                  <button
                    onClick={() => (needsKey && !row?.api_key_set ? setEditing(name) : activate(name, defaultModel, endpoint))}
                    disabled={saving}
                    className="shrink-0 px-2.5 py-1 rounded-lg border border-ink-150 dark:border-ink-700 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 disabled:opacity-50 transition"
                  >
                    Use this
                  </button>
                )}
                {isActive && needsKey && (
                  <button
                    onClick={() => setEditing(name)}
                    className="shrink-0 text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
                  >
                    Update key
                  </button>
                )}
              </div>
              {isEditing && (
                <div className="mt-2.5 space-y-2">
                  <div className="flex items-center gap-1.5">
                    <KeyRound size={12} className="text-ink-500 shrink-0" />
                    <input
                      type="password"
                      value={keyInput}
                      onChange={e => setKeyInput(e.target.value)}
                      placeholder={`Your ${label.split(' (')[0]} API key`}
                      className="flex-1 px-2.5 py-1.5 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-xs outline-none text-ink-1000 dark:text-paper-0"
                    />
                  </div>
                  <input
                    value={modelInput}
                    onChange={e => setModelInput(e.target.value)}
                    placeholder={`Model (default: ${defaultModel})`}
                    className="w-full px-2.5 py-1.5 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-xs outline-none text-ink-1000 dark:text-paper-0"
                  />
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => activate(name, defaultModel, endpoint, keyInput.trim() || undefined, modelInput.trim() || undefined)}
                      disabled={saving || (!row?.api_key_set && !keyInput.trim())}
                      className="px-3 py-1.5 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold disabled:opacity-40 transition"
                    >
                      {saving ? <Loader2 size={12} className="animate-spin" /> : 'Save & use'}
                    </button>
                    <button
                      onClick={() => { setEditing(null); setKeyInput(''); setModelInput(''); }}
                      className="text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
                    >
                      Cancel
                    </button>
                  </div>
                </div>
              )}
              {!usable && !isEditing && (
                <p className="mt-1 text-[11px] text-ink-500">Add your API key to use this model.</p>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function APIPane() {
  return (
    <div className="space-y-3">
      <p className="text-sm text-ink-700 dark:text-ink-150">Connect an external AI client (Claude, an IDE, any MCP client) to your knowledge over MCP.</p>
      <Link
        href="/ai-access"
        className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold hover:opacity-90 transition"
      >
        <Plug size={13} /> Open API & MCP settings
      </Link>
    </div>
  );
}

// WhatsAppPane — request a short code, then text it to the platform's
// WhatsApp number to prove ownership of that phone number before anything
// sent to it (links, notes, voice notes) is captured into this account.
function WhatsAppPane() {
  const [phone, setPhone] = useState('');
  const [status, setStatus] = useState<{ phone_number: string; verified: boolean; display_number: string } | null>(null);
  const [code, setCode] = useState<{ code: string; expires_at: string; display_number: string } | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    fetch('/api/whatsapp/link')
      .then((r) => r.json())
      .then((d) => d.data && setStatus(d.data))
      .catch(() => {});
  }, []);

  const requestCode = async () => {
    setError('');
    if (!phone.trim()) {
      setError('Enter the phone number you want to link.');
      return;
    }
    setLoading(true);
    try {
      const res = await fetch('/api/whatsapp/link', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ phone_number: phone.trim() }),
      });
      const data = await res.json();
      if (!data.success) throw new Error(data.error?.message || 'Could not request a code');
      setCode(data.data);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not request a code.');
    } finally {
      setLoading(false);
    }
  };

  const copyCode = () => {
    if (!code) return;
    navigator.clipboard.writeText(code.code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div className="space-y-5">
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Link your WhatsApp</label>
        <p className="mt-1 text-xs text-ink-500">
          Text a link, voice note, or thought to your linked number and it&rsquo;s saved straight to your library.
        </p>
      </div>

      {status?.verified ? (
        <div className="flex items-center gap-2 p-3 rounded-lg border border-success/30 bg-success/5 text-sm text-ink-700 dark:text-ink-150">
          <CheckCircle2 size={15} className="text-success shrink-0" />
          <span>Linked to <span className="font-semibold">{status.phone_number}</span></span>
        </div>
      ) : (
        <>
          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Your phone number</label>
            <input
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="+1 555 123 4567"
              className="mt-1.5 w-full px-3 py-2 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 focus:border-ink-500"
            />
          </div>
          <button
            onClick={requestCode}
            disabled={loading}
            className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold disabled:opacity-40 transition"
          >
            {loading ? <Loader2 size={13} className="animate-spin" /> : <MessageCircle size={13} />}
            {loading ? 'Requesting…' : 'Get a code'}
          </button>

          {code && (
            <div className="p-3.5 rounded-lg border border-ink-150 dark:border-ink-700 space-y-2">
              <p className="text-xs text-ink-500">
                Text this code to {code.display_number || "the platform's WhatsApp number"} from {phone.trim() || 'your phone'}:
              </p>
              <div className="flex items-center gap-2">
                <span className="text-lg font-bold tracking-widest text-ink-1000 dark:text-paper-0">{code.code}</span>
                <button onClick={copyCode} className="p-1.5 rounded-md hover:bg-ink-075 dark:hover:bg-ink-700 transition text-ink-500">
                  {copied ? <CheckCircle2 size={14} className="text-success" /> : <Copy size={14} />}
                </button>
              </div>
              <p className="text-[11px] text-ink-500">Expires {new Date(code.expires_at).toLocaleTimeString()}.</p>
            </div>
          )}
        </>
      )}

      {error && <p className="text-xs text-error">{error}</p>}
    </div>
  );
}

function PrivacyPane() {
  const { user, logout } = useAuth();
  const [exporting, setExporting] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [confirmText, setConfirmText] = useState('');
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState('');

  const downloadData = async () => {
    if (!user?.id) return;
    setExporting(true);
    setError('');
    try {
      const res = await fetch(`/api/compliance/export/${user.id}`);
      const data = await res.json();
      if (!data.success) throw new Error(data.error?.message || 'Export failed');
      const blob = new Blob([JSON.stringify(data.data, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `breno-my-data-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      setError('Could not export your data. Try again in a moment.');
    } finally {
      setExporting(false);
    }
  };

  const deleteAccount = async () => {
    if (!user?.id) return;
    setDeleting(true);
    setError('');
    try {
      const res = await fetch(`/api/compliance/erase/${user.id}`, { method: 'DELETE' });
      const data = await res.json();
      if (!data.success) throw new Error(data.error?.message || 'Deletion failed');
      logout();
    } catch {
      setError('Could not delete your account. Try again in a moment.');
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <label className="text-[10px] font-bold uppercase tracking-wider text-ink-500">Download my data</label>
        <p className="mt-1 text-xs text-ink-500">
          A copy of everything tied to your account — profile, sessions, login history, and notifications — as a JSON file.
        </p>
        <button
          onClick={downloadData}
          disabled={exporting}
          className="mt-2.5 flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-ink-150 dark:border-ink-700 text-xs font-bold text-ink-700 dark:text-ink-150 hover:border-ink-500 disabled:opacity-40 transition"
        >
          {exporting ? <Loader2 size={13} className="animate-spin" /> : <Download size={13} />}
          {exporting ? 'Preparing…' : 'Download my data'}
        </button>
      </div>

      <div className="pt-4 border-t border-ink-075 dark:border-ink-700">
        <label className="text-[10px] font-bold uppercase tracking-wider text-error">Delete my account</label>
        <p className="mt-1 text-xs text-ink-500">
          Permanently erases your profile and sessions. This can&rsquo;t be undone.
        </p>

        {!confirmOpen ? (
          <button
            onClick={() => setConfirmOpen(true)}
            className="mt-2.5 flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-error text-xs font-bold text-error hover:bg-error/10 transition"
          >
            <AlertTriangle size={13} /> Delete my account
          </button>
        ) : (
          <div className="mt-2.5 rounded-lg border border-error/40 bg-error/5 p-3.5 space-y-2.5">
            <p className="text-xs text-ink-700 dark:text-ink-150">
              Type <span className="font-bold">DELETE</span> to confirm. This is permanent.
            </p>
            <input
              value={confirmText}
              onChange={(e) => setConfirmText(e.target.value)}
              placeholder="DELETE"
              className="w-full px-3 py-2 rounded-lg border border-ink-150 dark:border-ink-700 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 focus:border-error"
            />
            <div className="flex items-center gap-2">
              <button
                onClick={deleteAccount}
                disabled={confirmText !== 'DELETE' || deleting}
                className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-error text-white text-xs font-bold disabled:opacity-40 transition"
              >
                {deleting ? <Loader2 size={13} className="animate-spin" /> : <AlertTriangle size={13} />}
                {deleting ? 'Deleting…' : 'Permanently delete'}
              </button>
              <button
                onClick={() => { setConfirmOpen(false); setConfirmText(''); }}
                className="px-3.5 py-1.5 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
              >
                Cancel
              </button>
            </div>
          </div>
        )}
      </div>

      {error && <p className="text-xs text-error">{error}</p>}
    </div>
  );
}

export function SettingsModal() {
  const [open, setOpen] = useState(false);
  const [pane, setPane] = useState<Pane>('account');
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onOpen = () => setOpen(true);
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    window.addEventListener('open-settings', onOpen);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('open-settings', onOpen);
      window.removeEventListener('keydown', onKey);
    };
  }, []);

  const content = useMemo(() => {
    switch (pane) {
      case 'account': return <AccountPane />;
      case 'appearance': return <AppearancePane />;
      case 'preferences': return <PreferencesPane />;
      case 'tts': return <TTSPane />;
      case 'quiz': return <QuizPane />;
      case 'model': return <ModelPane />;
      case 'api': return <APIPane />;
      case 'whatsapp': return <WhatsAppPane />;
      case 'privacy': return <PrivacyPane />;
    }
  }, [pane]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-modal bg-ink-1000/40 backdrop-blur-sm flex items-center justify-center px-4" onClick={() => setOpen(false)}>
      <div
        ref={panelRef}
        className="w-full max-w-2xl h-[520px] bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-2xl shadow-2xl overflow-hidden flex"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="w-48 shrink-0 border-r border-ink-075 dark:border-ink-700 flex flex-col justify-between py-4">
          <nav className="flex flex-col gap-0.5 px-2">
            {NAV.map(({ id, label, icon: Icon }) => (
              <button
                key={id}
                onClick={() => setPane(id)}
                className={`flex items-center gap-2.5 px-3 py-2 rounded-lg text-xs font-semibold text-left transition ${
                  pane === id ? 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'
                }`}
              >
                <Icon size={14} /> {label}
              </button>
            ))}
          </nav>
          <a
            href="mailto:support@breno.io"
            className="mx-2 flex items-center gap-2 px-3 py-2 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
          >
            <HelpCircle size={14} /> Help & Feedback
          </a>
        </div>

        <div className="flex-1 flex flex-col min-w-0">
          <div className="flex items-center justify-between px-6 py-4 border-b border-ink-075 dark:border-ink-700">
            <h2 className="text-base font-bold text-ink-1000 dark:text-paper-0">{NAV.find(n => n.id === pane)?.label}</h2>
            <button onClick={() => setOpen(false)} aria-label="Close" className="h-8 w-8 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition">
              <X size={16} />
            </button>
          </div>
          <div className="flex-1 overflow-y-auto p-6">{content}</div>
        </div>
      </div>
    </div>
  );
}
export default SettingsModal;
