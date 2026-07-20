'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import {
  ClipboardCheck,
  HelpCircle,
  Loader2,
  Mail,
  Moon,
  Plug,
  Save,
  Sliders,
  Sun,
  User,
  Volume2,
  X,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { useTheme } from '@/components/providers/theme-provider';

type Pane = 'account' | 'appearance' | 'preferences' | 'tts' | 'quiz' | 'api';

const NAV: { id: Pane; label: string; icon: typeof User }[] = [
  { id: 'account', label: 'Account', icon: User },
  { id: 'appearance', label: 'Appearance', icon: Sun },
  { id: 'preferences', label: 'Preferences', icon: Sliders },
  { id: 'tts', label: 'Text to Speech', icon: Volume2 },
  { id: 'quiz', label: 'Quiz', icon: ClipboardCheck },
  { id: 'api', label: 'API & MCP', icon: Plug },
];

const DEPTH_KEY = 'arvix-default-depth';
const TTS_VOICE_KEY = 'arvix-tts-voice';
const TTS_RATE_KEY = 'arvix-tts-rate';

function AccountPane() {
  const { user, updateUser } = useAuth();
  const [name, setName] = useState(user?.name || '');
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);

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

function PreferencesPane() {
  const [depth, setDepth] = useState('detailed');
  useEffect(() => { setDepth(localStorage.getItem(DEPTH_KEY) || 'detailed'); }, []);
  const update = (v: string) => { setDepth(v); localStorage.setItem(DEPTH_KEY, v); };

  return (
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
    <div className="rounded-lg border border-ink-075 dark:border-ink-700 p-4">
      <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Reminders aren&rsquo;t available yet</p>
      <p className="mt-1 text-xs text-ink-500">Streak and challenge-completion notifications are planned for a future release. For now, questions you mark &ldquo;Schedule for review&rdquo; are flagged Due on the quiz table.</p>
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
      case 'api': return <APIPane />;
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
            href="mailto:support@arvix.io"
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
