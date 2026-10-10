'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import React, { useEffect, useState } from 'react';
import {
  CalendarDays,
  ChevronRight,
  ClipboardList,
  Headphones,
  Info,
  Megaphone,
  Moon,
  Search,
  Sun,
  TrendingUp,
} from 'lucide-react';
import { useTheme } from '@/components/providers/theme-provider';
import { inputClass } from '@/components/page/primitives';
import { DEFAULT_TOOLS, PRESETS } from '@/lib/agents';
import { cn } from '@/lib/utils';

const TEMPLATES = [
  {
    key: 'support', title: 'Customer support', blurb: 'Answers questions and flags tricky ones', icon: Headphones, avatar: '🎧',
    name: 'Support', instructions:
      'Answer customer questions using our help articles and policies in the knowledge base. Be friendly and brief, and link the article you used. If the answer isn’t documented, or the customer asks for a refund, credit or exception, don’t guess — hand it to a person with a short summary of the case.',
  },
  {
    key: 'inbox', title: 'Inbox and calendar', blurb: 'Drafts replies and books meetings', icon: CalendarDays, avatar: '📬',
    name: 'Inbox', instructions:
      'Each morning go through my unread email. Tell me what needs a reply, summarize the rest in a few bullets, and draft replies in my tone. Suggest meeting times from my calendar when someone asks to meet. Never send or accept anything without asking me first.',
  },
  {
    key: 'sales', title: 'Sales follow-up', blurb: 'Qualifies leads and nudges quiet deals', icon: TrendingUp, avatar: '📈',
    name: 'Sales', instructions:
      'Qualify new leads against our ideal customer profile and say why. Every week, find deals with no contact in 10 days and draft a useful follow-up for each — an answer to an open question or a concrete next step, never “just checking in”. Ask me before sending anything.',
  },
  {
    key: 'research', title: 'Research and briefs', blurb: 'Turns topics into short summaries', icon: Search, avatar: '🔎',
    name: 'Research', instructions:
      'Research the topic I give you using our knowledge base first, then credible public sources. Answer first in three bullets, then the evidence with sources and dates. Separate facts from your interpretation and say what you couldn’t find. Publish longer briefs as a report.',
  },
  {
    key: 'social', title: 'Social posts', blurb: 'Drafts posts in your brand voice', icon: Megaphone, avatar: '✍️',
    name: 'Social', instructions:
      'Draft social posts in our brand voice from recent launches, wins and articles. Write a version per channel (LinkedIn, X), keep them short, and add a clear call to action. Never name a customer or publish anything without my approval.',
  },
  {
    key: 'ops', title: 'Operations and tasks', blurb: 'Tracks tasks and sums up progress', icon: ClipboardList, avatar: '🗂️',
    name: 'Operations', instructions:
      'Keep track of what the team committed to and when. Every Friday write a status update: done, in progress, blocked and next week, with links. Flag commitments that are overdue or at risk, and suggest who should pick them up.',
  },
];

const AVATARS = ['🤖', '🦊', '🐼', '🦉', '🐙', '🎧', '📬', '📈', '🔎', '✍️', '🗂️', '⚡️'];

export default function NewAgentPage() {
  const router = useRouter();
  const { theme, toggleTheme } = useTheme();
  const [template, setTemplate] = useState<string | null>(null);
  const [instructions, setInstructions] = useState('');
  const [name, setName] = useState('');
  const [avatar, setAvatar] = useState('🤖');
  const [preset, setPreset] = useState('supervised');
  const [visibility, setVisibility] = useState<'private' | 'workspace'>('private');
  const [balance, setBalance] = useState<number | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    document.title = 'New agent · Breno';
    fetch('/api/billing/wallet')
      .then((r) => r.json())
      .then((d) => setBalance(typeof d?.data?.balance === 'number' ? d.data.balance : 0))
      .catch(() => setBalance(0));
  }, []);

  const pick = (key: string) => {
    const t = TEMPLATES.find((x) => x.key === key)!;
    setTemplate(key);
    setInstructions(t.instructions);
    if (!name) setName(t.name);
    setAvatar(t.avatar);
  };

  const displayName = name.trim() || 'Assistant';
  const canRun = (balance ?? 0) >= 2;
  const presetInfo = PRESETS.find((p) => p.key === preset)!;

  const create = async () => {
    setSaving(true);
    setError('');
    try {
      const res = await fetch('/api/agents/definitions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: displayName,
          description: instructions.trim().split(/(?<=[.!?])\s/)[0]?.slice(0, 280) || '',
          runtime: 'Custom',
          instructions: instructions.trim() || 'Work as a general assistant for this workspace. Ask before taking any action.',
          preset,
          tool_grants: preset === 'observe' ? [] : DEFAULT_TOOLS,
          approver_roles: ['owner', 'admin'],
          approval_ttl_minutes: 1440,
          avatar,
          visibility,
        }),
      });
      const data = await res.json();
      if (!res.ok || data.success === false) throw new Error(data.error?.message || 'Could not create the agent');
      router.push(`/agents/${data.data.id}?created=1`);
    } catch (e) {
      setError((e as Error).message);
      setSaving(false);
    }
  };

  return (
    <div className="flex min-h-[100dvh] flex-col bg-canvas text-primary">
      <header className="sticky top-0 z-header flex h-14 items-center gap-3 border-b border-hairline bg-surface px-5">
        <Link href="/agents" className="flex items-center gap-2 text-[15px] font-semibold">
          <span className="flex h-7 w-7 items-center justify-center rounded-[8px] bg-primary text-sm font-bold text-canvas">B</span>
          Breno
        </Link>
        <nav aria-label="Breadcrumb" className="ml-3 flex items-center gap-1.5 text-[13px]">
          <Link href="/agents" className="text-secondary hover:text-primary">Agents</Link>
          <span className="text-secondary">/</span>
          <span className="font-semibold">New</span>
        </nav>
        <div className="ml-auto flex items-center gap-1">
          <Link href="/agents" className="rounded-full px-3 py-1.5 text-[13px] font-medium hover:bg-surface-subtle">Cancel</Link>
          <button type="button" onClick={toggleTheme} aria-label="Toggle theme" className="flex h-8 w-8 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle">
            {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
          </button>
        </div>
      </header>

      <main className="mx-auto w-full max-w-[1020px] flex-1 px-5 pb-32 pt-8">
        <h1 className="text-[26px] font-semibold tracking-tight">Create an agent</h1>
        <p className="mt-1.5 text-sm text-secondary">Describe the job in your own words. Connect apps and add skills after it’s created.</p>

        <div className="mt-7 grid grid-cols-1 gap-5 lg:grid-cols-[1fr_330px]">
          <div className="space-y-5">
            <section className="rounded-[14px] border border-hairline bg-surface p-5">
              <h2 className="text-[15px] font-semibold">What should it do?</h2>
              <p className="mt-0.5 text-xs text-secondary">Pick an example or write your own.</p>
              <div className="mt-4 grid grid-cols-2 gap-2.5 md:grid-cols-3">
                {TEMPLATES.map((t) => {
                  const Icon = t.icon;
                  return (
                    <button
                      key={t.key}
                      type="button"
                      onClick={() => pick(t.key)}
                      aria-pressed={template === t.key}
                      className={cn(
                        'rounded-[12px] border p-3 text-left transition',
                        template === t.key ? 'border-action-primary bg-brand-soft-mint/40' : 'border-hairline bg-surface-subtle hover:border-hairline-strong',
                      )}
                    >
                      <span className="flex items-start gap-2 text-[13px] font-semibold"><Icon size={15} className="mt-0.5 shrink-0" />{t.title}</span>
                      <span className="mt-1 block text-xs leading-snug text-secondary">{t.blurb}</span>
                    </button>
                  );
                })}
              </div>

              <div className="mt-4 rounded-[12px] border border-hairline bg-surface-subtle p-3.5">
                <p className="flex items-center gap-2 text-[13px] font-semibold"><Info size={14} /> What makes good instructions?</p>
                <p className="mt-1 text-xs text-secondary">Write the way you would brief a new teammate. Plain sentences work best across three parts:</p>
                <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-3">
                  {[
                    ['1. Main job', 'What tasks it handles (e.g. answer emails, qualify leads).'],
                    ['2. Tone of voice', 'How it communicates (e.g. friendly, short, polite).'],
                    ['3. Handoff rules', 'When to check with you (e.g. refunds, urgent issues).'],
                  ].map(([t, d]) => (
                    <div key={t} className="rounded-[10px] border border-hairline bg-surface p-2.5">
                      <p className="text-xs font-semibold">{t}</p>
                      <p className="mt-0.5 text-[11px] leading-snug text-secondary">{d}</p>
                    </div>
                  ))}
                </div>
              </div>

              <label htmlFor="instructions" className="mt-5 block text-[13px] font-semibold">Instructions</label>
              <textarea
                id="instructions"
                value={instructions}
                onChange={(e) => setInstructions(e.target.value)}
                rows={7}
                maxLength={8000}
                placeholder="For example: Answer customer emails, draft replies for anything that needs a decision, and flag urgent issues to me."
                className={cn(inputClass, 'mt-1.5 resize-y')}
              />
              <p className="mt-1.5 text-xs text-secondary">You can change this any time.</p>
            </section>

            <section className="rounded-[14px] border border-hairline bg-surface p-5">
              <h2 className="text-[15px] font-semibold">Name and avatar</h2>
              <div className="mt-4 flex items-start gap-4">
                <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-[14px] border border-hairline bg-surface-subtle text-2xl">{avatar}</span>
                <div className="min-w-0 flex-1">
                  <label htmlFor="agent-name" className="text-[13px] font-semibold">Name</label>
                  <input id="agent-name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="e.g. Maya" className={cn(inputClass, 'mt-1.5')} />
                  <p className="mt-1.5 text-xs text-secondary">Leave it blank to call it Assistant.</p>
                  <div className="mt-3 flex flex-wrap gap-1.5" role="radiogroup" aria-label="Avatar">
                    {AVATARS.map((a) => (
                      <button key={a} type="button" role="radio" aria-checked={avatar === a} onClick={() => setAvatar(a)}
                        className={cn('flex h-8 w-8 items-center justify-center rounded-[8px] border text-base', avatar === a ? 'border-action-primary bg-surface-subtle' : 'border-hairline hover:bg-surface-subtle')}>
                        {a}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </section>

            <section className="rounded-[14px] border border-hairline bg-surface p-5">
              <h2 className="text-[15px] font-semibold">Approval and access</h2>
              <div className="mt-3 space-y-2" role="radiogroup" aria-label="Approval">
                {PRESETS.map((p) => (
                  <label key={p.key} className={cn('flex cursor-pointer items-start gap-3 rounded-[12px] border p-3', preset === p.key ? 'border-action-primary' : 'border-hairline')}>
                    <input type="radio" name="preset" checked={preset === p.key} onChange={() => setPreset(p.key)} className="mt-1 accent-[var(--action-primary)]" />
                    <span>
                      <span className="block text-[13px] font-semibold">{p.label}</span>
                      <span className="block text-xs text-secondary">{p.detail}</span>
                    </span>
                  </label>
                ))}
              </div>
              <div className="mt-4 flex flex-wrap items-center gap-2 text-[13px]">
                <span className="font-semibold">Who can see it</span>
                {(['private', 'workspace'] as const).map((v) => (
                  <button key={v} type="button" onClick={() => setVisibility(v)} aria-pressed={visibility === v}
                    className={cn('h-8 rounded-full px-3.5 text-xs font-medium', visibility === v ? 'bg-primary text-canvas' : 'bg-surface-subtle hover:bg-hairline')}>
                    {v === 'private' ? 'Just me' : 'Everyone in the workspace'}
                  </button>
                ))}
              </div>
            </section>
          </div>

          <aside className="lg:sticky lg:top-20 lg:self-start">
            <div className="rounded-[14px] border border-hairline bg-surface p-5">
              <div className="flex flex-col items-center border-b border-hairline pb-4 text-center">
                <span className="flex h-14 w-14 items-center justify-center rounded-[14px] border border-hairline bg-surface-subtle text-2xl">{avatar}</span>
                <p className="mt-2.5 text-base font-semibold">{displayName}</p>
                <p className="mt-0.5 text-xs font-semibold text-action-primary">{canRun ? 'Ready to run' : balance === null ? '' : 'Needs credits'}</p>
              </div>
              <div className="mt-4 rounded-[10px] bg-surface-subtle p-3">
                <p className="text-xs font-semibold text-secondary">Instructions</p>
                <p className="mt-1 line-clamp-4 text-[13px] text-primary">{instructions.trim() || 'None yet. It works as a general assistant until you add some.'}</p>
              </div>
              <dl className="mt-4 space-y-2.5 text-xs">
                <div className="flex justify-between gap-3"><dt className="text-secondary">Approval</dt><dd className="font-semibold">{presetInfo.label}</dd></div>
                <div className="flex justify-between gap-3"><dt className="text-secondary">Who can see it</dt><dd className="font-semibold">{visibility === 'private' ? 'Just me' : 'Everyone'}</dd></div>
                <div className="flex justify-between gap-3"><dt className="text-secondary">Where to chat</dt><dd className="font-semibold">Web chat</dd></div>
              </dl>
              <div className="mt-5 border-t border-hairline pt-4">
                <p className="text-[13px] font-semibold">After you create it</p>
                <ol className="mt-3 space-y-3 text-xs">
                  {[
                    ['Chat with it here.', 'Try it in web chat as soon as it’s ready.'],
                    ['Connect apps and channels.', 'Link the tools it needs under Integrations, and reach it where your team works.'],
                    ['Stay in control.', 'It checks with you before it sends, deletes, pays for, or shares anything.'],
                  ].map(([t, d], i) => (
                    <li key={t} className="flex gap-2.5">
                      <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-hairline text-[10px] font-semibold">{i + 1}</span>
                      <span><span className="block font-semibold text-primary">{t}</span><span className="text-secondary">{d}</span></span>
                    </li>
                  ))}
                </ol>
              </div>
            </div>
          </aside>
        </div>
      </main>

      <div className="fixed inset-x-0 bottom-0 z-header border-t border-hairline bg-surface">
        <div className="mx-auto flex max-w-[1020px] items-center justify-between gap-4 px-5 py-3">
          <p className="text-sm text-secondary">
            {error ? <span className="text-primary"><span className="font-semibold">Error: </span>{error}</span> : canRun ? 'Your agent runs on workspace credits, or your own AI accounts.' : 'Your agent runs on credits — add some to start chatting with it.'}
          </p>
          {canRun || balance === null ? (
            <button type="button" onClick={create} disabled={saving || balance === null}
              className="inline-flex h-10 items-center gap-1 rounded-full bg-action-primary px-5 text-sm font-semibold text-action-primary-text hover:bg-action-primary-hover disabled:opacity-50">
              {saving ? 'Creating…' : 'Create agent'} <ChevronRight size={15} />
            </button>
          ) : (
            <Link href="/billing" className="inline-flex h-10 items-center gap-1 rounded-full bg-action-primary px-5 text-sm font-semibold text-action-primary-text hover:bg-action-primary-hover">
              Add credits to continue <ChevronRight size={15} />
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}
