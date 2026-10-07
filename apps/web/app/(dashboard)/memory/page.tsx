'use client';

import Link from 'next/link';
import dynamic from 'next/dynamic';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import {
  AlertTriangle, BookOpen, BookOpenCheck, Calendar, Check, CheckCircle2, Clock, FileText, GitMerge, History,
  Layers, Lock, Plus, RefreshCw, Scale, Search, Share2, ShieldCheck, Sparkles, Target, TrendingDown, Undo2, User,
  Users, Video, X, type LucideIcon,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Chip, EmptyCard, Field, HelpButton, IconBubble, LinkButton, Modal, Notice, PageContainer, PageHeader,
  Pill, PillTabs, SectionCard, Select, SkeletonRows, Toggle, UnderlineTabs, inputClass,
} from '@/components/page/primitives';
import { HowItWorksModal, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { GraphProvider, useGraph } from '@/contexts/graph-context';
import DetailsPanel from '@/components/graph/details-panel';
import StatsPanel from '@/components/graph/stats-panel';
import { TimeTravelBar } from '@/components/graph/time-travel-bar';
import { QuizRunner } from '@/components/cards/quiz-runner';
import { cn } from '@/lib/utils';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';

const GraphCanvas = dynamic(() => import('@/components/graph/graph-canvas'), {
  ssr: false,
  loading: () => <div className="h-[520px] animate-pulse bg-surface-subtle" aria-label="Loading the knowledge map" />,
});

/* ------------------------------------------------------------------- types */

type Tab = 'memory' | 'timeline' | 'decisions' | 'graph' | 'review';
const TAB_VALUES: Tab[] = ['memory', 'timeline', 'decisions', 'graph', 'review'];

interface Provenance {
  document_id?: string;
  conversation_id?: string;
  connector_id?: string;
  evidence_refs?: string[];
}

interface MemoryRecord {
  id: string;
  layer: string;
  key: string;
  value: unknown;
  status: string;
  confidence: number;
  usage_count: number;
  category?: string;
  scope?: string;
  source?: string;
  verification?: string;
  provenance?: Provenance;
  valid_from?: string;
  valid_until?: string | null;
  superseded_by?: string | null;
  created_at?: string;
  updated_at?: string;
}

interface TaxonomyCategory {
  category: string;
  title: string;
  description: string;
  count: number;
  recent: MemoryRecord[];
}

interface Taxonomy {
  total: number;
  categories: TaxonomyCategory[];
}

interface MemoryMetrics {
  total_records: number;
  active_records: number;
  avg_confidence: number;
  avg_decay: number;
}

interface LearningPattern {
  id: string;
  pattern_name: string;
  description: string;
  pattern_type: string;
}

interface Decision {
  id: string;
  decision_name: string;
  description?: string;
  rationale?: string;
  alternatives?: { name: string; description?: string }[];
  rejected_alternatives?: { name: string; description?: string }[];
  tradeoffs?: string;
  expected_outcome?: string;
  actual_outcome?: string;
  evidence_refs?: string[];
  decided_at?: string;
  created_at: string;
  status?: string;
  superseded_by?: string | null;
  source_type?: string;
  source_id?: string;
}

interface TimelineEntry {
  id: string;
  type: string;
  description: string;
  entity_id?: string;
  entity_type?: string;
  created_at: string;
}

/* ----------------------------------------------------------------- helpers */

// Commitments and "what Breno is supposed to do" (reminders, scheduled
// actions) are future automation capabilities, hidden in the MVP.
const HIDDEN_CATEGORIES = new Set(['what_i_promised', 'what_breno_is_supposed_to_do']);

const CATEGORY_META: Record<string, { title: string; desc: string; icon: LucideIcon }> = {
  who_i_am: { title: 'Who I am', desc: 'Preferences, habits, relationships, profile', icon: User },
  what_im_doing: { title: 'What I’m doing', desc: 'Projects, active work, goals', icon: Target },
  what_happened: { title: 'What happened', desc: 'Meetings, decisions, conversations, events', icon: Calendar },
  what_i_know: { title: 'What I know', desc: 'Documents, research, links, notes', icon: BookOpen },
  what_breno_learned: { title: 'What Breno learned', desc: 'Patterns Breno noticed across your knowledge', icon: Sparkles },
};

const LAYERS = [
  { value: 'long_term', label: 'Long-term' },
  { value: 'organizational', label: 'Organizational' },
  { value: 'working', label: 'Working' },
];

const fmtDate = (s?: string | null) =>
  s ? new Date(s).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' }) : '';

function valueText(v: unknown): string {
  if (v == null) return '';
  if (typeof v === 'string') return v;
  if (typeof v === 'object') {
    const o = v as Record<string, unknown>;
    for (const k of ['text', 'summary', 'title', 'content', 'description']) {
      if (typeof o[k] === 'string' && o[k]) return o[k] as string;
    }
  }
  return JSON.stringify(v);
}

const isUUID = (s: string) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(s);

/** Maps an evidence reference ("meeting:<id>", "document:<id>", a bare id) to a link. */
function evidenceLink(ref: string): { href: string; label: string; icon: LucideIcon } | null {
  const [kind, id] = ref.includes(':') ? [ref.slice(0, ref.indexOf(':')), ref.slice(ref.indexOf(':') + 1)] : ['document', ref];
  if (kind === 'meeting') return { href: '/meetings', label: 'Meeting', icon: Video };
  if ((kind === 'document' || kind === 'doc') && isUUID(id)) return { href: `/knowledge/${id}`, label: 'Source document', icon: FileText };
  return null;
}

function SourceLink({ m }: { m: MemoryRecord }) {
  const docId = m.provenance?.document_id;
  if (docId) {
    return (
      <Link href={`/knowledge/${docId}`} className="inline-flex items-center gap-1 font-semibold text-primary hover:underline">
        <FileText size={11} /> Source document
      </Link>
    );
  }
  const src = m.source || (typeof m.value === 'object' && m.value ? (m.value as Record<string, unknown>).source : undefined);
  const label = src === 'web_manual' ? 'Added by hand' : typeof src === 'string' && src ? src.replace(/_/g, ' ') : null;
  return label ? <span className="inline-flex items-center gap-1"><BookOpen size={11} /> {label}</span> : null;
}

/* ------------------------------------------------------------- onboarding */

const STEPS = [
  {
    title: 'Memory is built from what you capture',
    body: 'Documents, links, notes and meetings you add to Knowledge are read for the people, projects and decisions in them. What Breno understands lands here — you can also tell it something directly.',
    art: (
      <div className="flex items-center gap-3">
        <MockWindow label="Knowledge" className="w-[170px]"><div className="space-y-1.5"><MockLine /><MockLine w="w-2/3" /><MockLine w="w-1/2" /></div></MockWindow>
        <MockWindow label="Memory" className="w-[190px]"><div className="flex flex-wrap gap-1"><MockPill>3 people</MockPill><MockPill>2 decisions</MockPill><MockPill>1 project</MockPill></div></MockWindow>
      </div>
    ),
  },
  {
    title: 'It keeps history instead of overwriting',
    body: 'When something changes, the old version isn’t thrown away. Each fact keeps when it became true and when it stopped, so you can see how things changed over time.',
    art: (
      <MockWindow label="Pricing owner" className="w-[320px]">
        <div className="space-y-2 text-[11px]">
          <p className="text-secondary line-through">Jan – Mar · Amina</p>
          <p className="font-semibold text-primary">Since Apr · Tunde <MockPill>Current</MockPill></p>
        </div>
      </MockWindow>
    ),
  },
  {
    title: 'Every memory links back to its source',
    body: 'Each memory and decision points to the document or meeting it came from, so anyone can check where it was learned.',
    art: <MockWindow label="Decision · Move billing to Paystack" className="w-[320px]"><MockLine strong /><div className="mt-2 flex gap-1"><MockPill>Meeting · 12 Mar</MockPill><MockPill>Pricing.pdf</MockPill></div></MockWindow>,
  },
  {
    title: 'You control who sees it',
    body: 'What you ask Breno to remember is private to you unless you share it with your workspace. Shared knowledge follows the spaces and sensitivity labels you set.',
    art: <MockWindow label="Remember" className="w-[300px]"><MockLine /><div className="mt-2 flex gap-1"><MockPill dark>Only you</MockPill><MockPill>Share with workspace</MockPill></div></MockWindow>,
  },
];

/* --------------------------------------------------------------- the page */

function MemoryInner() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const raw = params?.get('tab') as Tab | null;
  const tab: Tab = raw && TAB_VALUES.includes(raw) ? raw : 'memory';
  const how = useHowItWorks('memory');
  const [rememberOpen, setRememberOpen] = useState(false);

  const setTab = (t: Tab) => {
    const sp = new URLSearchParams(params?.toString() ?? '');
    if (t === 'memory') sp.delete('tab');
    else sp.set('tab', t);
    const qs = sp.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname || '/memory', { scroll: false });
  };

  return (
    <PageContainer width="wide">
      <PageHeader
        title="Memory"
        description="What Breno understands from your knowledge — people, decisions, and how things changed over time."
        actions={
          <>
            {tab === 'memory' && <Button icon={<Plus size={15} />} onClick={() => setRememberOpen(true)}>Remember</Button>}
            <HelpButton onClick={how.show} />
          </>
        }
      />
      <UnderlineTabs
        className="mb-6"
        value={tab}
        onChange={setTab}
        items={[
          { value: 'memory', label: 'Memory' },
          { value: 'timeline', label: 'Timeline' },
          { value: 'decisions', label: 'Decisions' },
          { value: 'graph', label: 'Graph' },
          { value: 'review', label: 'Review' },
        ]}
      />

      {tab === 'memory' && <MemoryTab rememberOpen={rememberOpen} setRememberOpen={setRememberOpen} />}
      {tab === 'timeline' && <TimelineTab />}
      {tab === 'decisions' && <DecisionsTab />}
      {tab === 'graph' && <GraphTab />}
      {tab === 'review' && <ReviewTab />}

      <HowItWorksModal open={how.open} onClose={how.close} title="How memory works" subtitle="What Breno understands, and where it learned it." steps={STEPS} />
    </PageContainer>
  );
}

export default function MemoryPage() {
  return (
    <DashboardLayout title="Memory" bare>
      <Suspense fallback={<PageContainer><SkeletonRows rows={4} /></PageContainer>}>
        <MemoryInner />
      </Suspense>
    </DashboardLayout>
  );
}

/* ------------------------------------------------------------- Memory tab */

function MemoryTab({ rememberOpen, setRememberOpen }: { rememberOpen: boolean; setRememberOpen: (v: boolean) => void }) {
  const [scope, setScope] = useState<'mine' | 'workspace'>('mine');
  const [taxonomy, setTaxonomy] = useState<Taxonomy | null>(null);
  const [category, setCategory] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [layer, setLayer] = useState('long_term');
  const [results, setResults] = useState<MemoryRecord[] | null>(null);
  const [recalling, setRecalling] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);
  const [metrics, setMetrics] = useState<MemoryMetrics | null>(null);
  const [patterns, setPatterns] = useState<LearningPattern[]>([]);
  const [consolidating, setConsolidating] = useState(false);
  const [history, setHistory] = useState<MemoryRecord | null>(null);

  const loadTaxonomy = useCallback(() => {
    fetch('/api/memory/taxonomy')
      .then((r) => r.json())
      .then((d) => {
        const t = d?.data ?? d;
        setTaxonomy(Array.isArray(t?.categories) ? t : { total: 0, categories: [] });
      })
      .catch(() => setTaxonomy({ total: 0, categories: [] }));
  }, []);

  const loadWorkspace = useCallback(() => {
    fetch('/api/memory/metrics').then((r) => r.json()).then((d) => setMetrics(d.data ?? null)).catch(() => {});
    fetch('/api/memory/patterns').then((r) => r.json()).then((d) => setPatterns(Array.isArray(d.data) ? d.data : [])).catch(() => {});
  }, []);

  useEffect(() => {
    loadTaxonomy();
    loadWorkspace();
  }, [loadTaxonomy, loadWorkspace]);

  const recall = (cat: string | null = category) => {
    setRecalling(true);
    setMsg(null);
    const body: Record<string, unknown> = { layer: scope === 'mine' ? 'long_term' : layer, query: query.trim() };
    if (scope === 'mine' && cat) body.category = cat;
    fetch('/api/memory/recall', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) return setMsg({ kind: 'error', text: d.error?.message || 'Recall failed.' });
        const list: MemoryRecord[] = Array.isArray(d.data) ? d.data : Array.isArray(d) ? d : [];
        setResults(list.filter((m) => !m.category || !HIDDEN_CATEGORIES.has(m.category)));
      })
      .catch(() => setMsg({ kind: 'error', text: 'Couldn’t reach memory. Try again in a moment.' }))
      .finally(() => setRecalling(false));
  };

  const consolidate = () => {
    setConsolidating(true);
    setMsg(null);
    fetch('/api/memory/consolidate', { method: 'POST' })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) return setMsg({ kind: 'error', text: d.error?.message || 'Consolidation failed.' });
        setMsg({ kind: 'success', text: 'Workspace memory consolidated.' });
        loadWorkspace();
      })
      .catch(() => setMsg({ kind: 'error', text: 'Consolidation failed.' }))
      .finally(() => setConsolidating(false));
  };

  const categories = (taxonomy?.categories ?? []).filter((c) => !HIDDEN_CATEGORIES.has(c.category));
  const visibleTotal = categories.reduce((n, c) => n + c.count, 0);
  const recent = useMemo(
    () =>
      categories
        .flatMap((c) => c.recent.map((m) => ({ ...m, category: m.category || c.category })))
        .sort((a, b) => new Date(b.updated_at || b.created_at || 0).getTime() - new Date(a.updated_at || a.created_at || 0).getTime())
        .slice(0, 10),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [taxonomy],
  );

  const switchScope = (s: 'mine' | 'workspace') => {
    setScope(s);
    setResults(null);
    setCategory(null);
  };

  const searchBar = (
    <div className="mb-4 flex flex-wrap items-center gap-2">
      {scope === 'workspace' && <Select className="w-40" ariaLabel="Memory layer" value={layer} onChange={setLayer} options={LAYERS} />}
      <div className="relative min-w-[220px] flex-1">
        <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && recall()}
          placeholder={
            scope === 'workspace'
              ? 'What does this workspace remember?'
              : category
                ? `Search within ${CATEGORY_META[category]?.title ?? category}`
                : 'Search what Breno remembers'
          }
          aria-label="Search memory"
          className={cn(inputClass, 'h-9 rounded-full pl-8')}
        />
      </div>
      <Button size="md" variant="secondary" icon={<Search size={13} />} loading={recalling} onClick={() => recall()}
        disabled={scope === 'workspace' && !query.trim()}>
        Recall
      </Button>
    </div>
  );

  const resultList = results !== null && (
    <div className="mb-6">
      <div className="mb-2 flex items-center justify-between">
        <h2 className="text-sm font-semibold text-primary">{results.length} {results.length === 1 ? 'memory' : 'memories'} found</h2>
        <button type="button" onClick={() => setResults(null)} className="text-xs font-semibold text-secondary hover:text-primary">Clear</button>
      </div>
      {results.length === 0 ? (
        <Card className="px-4 py-10 text-center text-sm text-secondary">Nothing matched. Try different words{category ? ' or clear the category' : ''}.</Card>
      ) : (
        <Card className="divide-y divide-hairline">
          {results.map((m) => <RecordRow key={m.id} m={m} showLayer={scope === 'workspace'} onHistory={() => setHistory(m)} />)}
        </Card>
      )}
    </div>
  );

  return (
    <>
      <div className="mb-5 flex flex-wrap items-center gap-2">
        <Chip active={scope === 'mine'} onClick={() => switchScope('mine')}><User size={12} /> My memory</Chip>
        <Chip active={scope === 'workspace'} onClick={() => switchScope('workspace')}><Layers size={12} /> Workspace memory</Chip>
        {scope === 'workspace' && (
          <Button size="sm" variant="secondary" className="ml-auto" icon={<RefreshCw size={12} />} loading={consolidating} onClick={consolidate}>
            Consolidate
          </Button>
        )}
      </div>
      {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

      {scope === 'mine' && (
        taxonomy === null ? <SkeletonRows rows={3} /> : visibleTotal === 0 ? (
          <EmptyCard
            icon={<BookOpen size={17} />}
            title="Nothing remembered yet"
            description="Add documents, links or notes to Knowledge and Breno builds memory from them — or tell it something directly."
            actions={<><Button icon={<Plus size={14} />} onClick={() => setRememberOpen(true)}>Remember something</Button><LinkButton variant="secondary" href="/knowledge">Add to knowledge</LinkButton></>}
          />
        ) : (
          <>
            <div className="mb-6 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {categories.map((c) => {
                const meta = CATEGORY_META[c.category] ?? { title: c.title, desc: c.description, icon: BookOpen };
                const I = meta.icon;
                const active = category === c.category;
                return (
                  <button
                    key={c.category}
                    type="button"
                    aria-pressed={active}
                    onClick={() => {
                      const next = active ? null : c.category;
                      setCategory(next);
                      if (next) recall(next);
                      else setResults(null);
                    }}
                    className={cn(
                      'flex items-start gap-3 rounded-[14px] border bg-surface p-4 text-left transition hover:bg-surface-subtle',
                      active ? 'border-primary' : 'border-hairline',
                    )}
                  >
                    <IconBubble><I size={15} /></IconBubble>
                    <span className="min-w-0 flex-1">
                      <span className="flex items-center justify-between gap-2">
                        <span className="truncate text-sm font-semibold text-primary">{meta.title}</span>
                        <span className="text-xs text-secondary">{c.count}</span>
                      </span>
                      <span className="mt-0.5 block text-xs leading-relaxed text-secondary">{meta.desc}</span>
                    </span>
                  </button>
                );
              })}
            </div>
            {searchBar}
            {resultList}
            {results === null && (
              <>
                <h2 className="mb-2 text-sm font-semibold text-primary">Recently remembered</h2>
                {recent.length === 0 ? (
                  <Card className="px-4 py-10 text-center text-sm text-secondary">Nothing remembered recently.</Card>
                ) : (
                  <Card className="divide-y divide-hairline">
                    {recent.map((m) => <RecordRow key={m.id} m={m} onHistory={() => setHistory(m)} />)}
                  </Card>
                )}
              </>
            )}
          </>
        )
      )}

      {scope === 'workspace' && (
        <>
          <div className="mb-6 grid grid-cols-2 gap-3 md:grid-cols-4">
            {[
              { label: 'Total records', value: metrics ? metrics.total_records.toLocaleString() : '—' },
              { label: 'Active records', value: metrics ? metrics.active_records.toLocaleString() : '—' },
              { label: 'Average confidence', value: metrics ? `${Math.round(metrics.avg_confidence * 100)}%` : '—' },
              { label: 'Average decay', value: metrics ? metrics.avg_decay.toFixed(2) : '—' },
            ].map((t) => (
              <Card key={t.label} className="p-4">
                <p className="text-xs text-secondary">{t.label}</p>
                <p className="mt-1 text-2xl font-semibold text-primary">{t.value}</p>
              </Card>
            ))}
          </div>
          {searchBar}
          {resultList}
          <SectionCard title="Patterns Breno noticed" icon={<Sparkles size={14} className="text-intelligence-accent" />}
            description="Recurring themes found while consolidating workspace memory." bodyClassName="p-0">
            {patterns.length === 0 ? (
              <p className="px-5 py-8 text-center text-sm text-secondary">No patterns found yet.</p>
            ) : (
              <div className="divide-y divide-hairline">
                {patterns.map((p) => (
                  <div key={p.id} className="px-5 py-3">
                    <div className="flex items-center justify-between gap-3">
                      <span className="text-sm font-medium text-primary">{p.pattern_name}</span>
                      <Pill>{p.pattern_type.replace(/_/g, ' ')}</Pill>
                    </div>
                    {p.description && <p className="mt-1 text-xs text-secondary">{p.description}</p>}
                  </div>
                ))}
              </div>
            )}
          </SectionCard>
        </>
      )}

      <RememberModal open={rememberOpen} onClose={() => setRememberOpen(false)} onSaved={(text) => { setMsg({ kind: 'success', text }); loadTaxonomy(); }} />
      <VersionsModal record={history} onClose={() => setHistory(null)} />
    </>
  );
}

function RecordRow({ m, showLayer, onHistory }: { m: MemoryRecord; showLayer?: boolean; onHistory: () => void }) {
  const ended = !!m.valid_until || !!m.superseded_by;
  return (
    <div className="flex items-start gap-3 px-4 py-3">
      <div className="min-w-0 flex-1">
        <p className={cn('text-sm leading-relaxed text-primary', ended && 'text-secondary')}>{valueText(m.value) || m.key}</p>
        <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-secondary">
          {m.category && <Pill>{CATEGORY_META[m.category]?.title ?? m.category.replace(/_/g, ' ')}</Pill>}
          {showLayer && <Pill>{LAYERS.find((l) => l.value === m.layer)?.label ?? m.layer}</Pill>}
          {m.scope === 'private' && <span className="inline-flex items-center gap-1"><Lock size={11} /> Only you</span>}
          {m.scope === 'workspace' && <span className="inline-flex items-center gap-1"><Users size={11} /> Workspace</span>}
          {m.verification === 'verified' && <span className="inline-flex items-center gap-1"><ShieldCheck size={11} /> Verified</span>}
          {m.verification === 'disputed' && <span className="inline-flex items-center gap-1"><AlertTriangle size={11} /> Disputed</span>}
          {ended && <span className="inline-flex items-center gap-1"><Clock size={11} /> No longer current{m.valid_until ? ` since ${fmtDate(m.valid_until)}` : ''}</span>}
          <SourceLink m={m} />
          {typeof m.confidence === 'number' && <span>{Math.round(m.confidence * 100)}% confidence</span>}
          {(m.updated_at || m.created_at) && <span>{fmtDate(m.updated_at || m.created_at)}</span>}
        </div>
      </div>
      <Button size="sm" variant="ghost" icon={<History size={12} />} onClick={onHistory}>History</Button>
    </div>
  );
}

function VersionsModal({ record, onClose }: { record: MemoryRecord | null; onClose: () => void }) {
  const [versions, setVersions] = useState<MemoryRecord[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!record) return;
    setVersions(null);
    setError(null);
    fetch(`/api/memory/versions?key=${encodeURIComponent(record.key)}&layer=${encodeURIComponent(record.layer || 'long_term')}`)
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) throw new Error(d.error?.message || 'Couldn’t load history.');
        setVersions(Array.isArray(d.data) ? d.data : []);
      })
      .catch((e: Error) => setError(e.message));
  }, [record]);

  return (
    <Modal open={!!record} onClose={onClose} title="How this changed" icon={<History size={14} />}
      description="Every version Breno kept, oldest first. Nothing is overwritten.">
      {error ? <Notice kind="error">{error}</Notice> : versions === null ? <SkeletonRows rows={2} /> : versions.length === 0 ? (
        <p className="py-6 text-center text-sm text-secondary">No earlier versions — this is the only one.</p>
      ) : (
        <ol className="space-y-4 border-l border-hairline pl-4">
          {versions.map((v) => {
            const current = !v.valid_until && !v.superseded_by;
            return (
              <li key={v.id} className="relative">
                <span className={cn('absolute -left-[21px] top-1 h-2.5 w-2.5 rounded-full border border-hairline-strong', current ? 'bg-primary' : 'bg-surface')} />
                <div className="flex flex-wrap items-center gap-2 text-[11px] text-secondary">
                  <span>{fmtDate(v.valid_from || v.created_at)} – {v.valid_until ? fmtDate(v.valid_until) : 'now'}</span>
                  {current ? <Pill><CheckCircle2 size={10} /> Current</Pill> : <Pill><History size={10} /> Earlier version</Pill>}
                </div>
                <p className={cn('mt-1 text-sm', current ? 'text-primary' : 'text-secondary')}>{valueText(v.value)}</p>
                <div className="mt-1 text-[11px] text-secondary"><SourceLink m={v} /></div>
              </li>
            );
          })}
        </ol>
      )}
    </Modal>
  );
}

function RememberModal({ open, onClose, onSaved }: { open: boolean; onClose: () => void; onSaved: (msg: string) => void }) {
  const [text, setText] = useState('');
  const [category, setCategory] = useState('what_i_know');
  // What you ask Breno to remember is private unless you share it.
  const [share, setShare] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = () => {
    if (!text.trim()) return;
    setSaving(true);
    setError(null);
    fetch('/api/memory/remember', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        layer: 'long_term',
        key: `note:${Date.now()}`,
        value: { text: text.trim(), source: 'web_manual' },
        category,
        scope: share ? 'workspace' : 'private',
      }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) return setError(d.error?.message || 'Couldn’t save that.');
        setText('');
        onSaved(share ? 'Remembered and shared with your workspace.' : 'Remembered — only you can see it.');
        onClose();
      })
      .catch(() => setError('Network error while saving.'))
      .finally(() => setSaving(false));
  };

  return (
    <Modal open={open} onClose={onClose} title="Remember something" description="Tell Breno something worth keeping."
      footer={<><Button variant="ghost" onClick={onClose}>Cancel</Button><Button onClick={save} loading={saving} disabled={!text.trim()}>Remember</Button></>}>
      <div className="space-y-4">
        {error && <Notice kind="error">{error}</Notice>}
        <Field label="What should Breno remember?">
          <textarea rows={4} value={text} onChange={(e) => setText(e.target.value)} autoFocus className={inputClass}
            placeholder="e.g. I prefer updates on Slack rather than email." />
        </Field>
        <Field label="Category">
          <Select ariaLabel="Category" value={category} onChange={setCategory}
            options={Object.entries(CATEGORY_META).map(([k, v]) => ({ value: k, label: v.title }))} />
        </Field>
        <div className="flex items-center justify-between gap-3">
          <div>
            <p className="text-[13px] font-semibold text-primary">Share with your workspace</p>
            <p className="text-xs text-secondary">{share ? 'Everyone in this workspace can see it.' : 'Only you can see it.'}</p>
          </div>
          <Toggle checked={share} onChange={setShare} label="Share with your workspace" />
        </div>
      </div>
    </Modal>
  );
}

/* ----------------------------------------------------------- Timeline tab */

function TimelineTab() {
  const [entries, setEntries] = useState<TimelineEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/graph/timeline?limit=100')
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) throw new Error(d.error?.message || 'Timeline isn’t available right now.');
        setEntries(Array.isArray(d.data) ? d.data : []);
      })
      .catch((e: Error) => { setError(e.message); setEntries([]); })
      .finally(() => setLoading(false));
  }, []);
  useEffect(load, [load]);

  const groups = useMemo(() => {
    const out: { day: string; items: TimelineEntry[] }[] = [];
    for (const e of entries ?? []) {
      const day = new Date(e.created_at).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
      const g = out[out.length - 1];
      if (g && g.day === day) g.items.push(e);
      else out.push({ day, items: [e] });
    }
    return out;
  }, [entries]);

  if (entries === null) return <SkeletonRows rows={3} />;
  return (
    <>
      <div className="mb-4 flex items-center justify-between gap-3">
        <p className="text-sm text-secondary">Everything that entered your knowledge, newest first.</p>
        <Button size="sm" variant="secondary" icon={<RefreshCw size={12} />} loading={loading} onClick={load}>Refresh</Button>
      </div>
      {error && <Notice kind="error" className="mb-4">{error}</Notice>}
      {entries.length === 0 ? (
        <EmptyCard icon={<Clock size={17} />} title="Your timeline is empty"
          description="As you add documents, links and notes, they appear here in the order Breno learned them."
          actions={<LinkButton href="/knowledge" icon={<Plus size={14} />}>Add to knowledge</LinkButton>} />
      ) : (
        <div className="space-y-6">
          {groups.map((g) => (
            <section key={g.day}>
              <h2 className="mb-2 text-xs font-semibold text-secondary">{g.day}</h2>
              <Card className="divide-y divide-hairline">
                {g.items.map((e) => {
                  const inner = (
                    <>
                      <IconBubble className="h-8 w-8"><FileText size={14} /></IconBubble>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium text-primary">{e.description}</span>
                        {e.entity_type && <span className="block text-xs text-secondary">{e.entity_type} added</span>}
                      </span>
                      <span className="shrink-0 text-xs text-secondary">{new Date(e.created_at).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })}</span>
                    </>
                  );
                  return e.type === 'document' && e.entity_id ? (
                    <Link key={e.id} href={`/knowledge/${e.entity_id}`} className="flex items-center gap-3 px-4 py-3 hover:bg-surface-subtle">{inner}</Link>
                  ) : (
                    <div key={e.id} className="flex items-center gap-3 px-4 py-3">{inner}</div>
                  );
                })}
              </Card>
            </section>
          ))}
        </div>
      )}
    </>
  );
}

/* ---------------------------------------------------------- Decisions tab */

const DECISION_STATUS: Record<string, { label: string; icon: LucideIcon }> = {
  active: { label: 'Active', icon: CheckCircle2 },
  superseded: { label: 'Superseded', icon: History },
  reversed: { label: 'Reversed', icon: Undo2 },
};

function DecisionsTab() {
  const [decisions, setDecisions] = useState<Decision[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState<'all' | 'active' | 'superseded'>('all');
  const [q, setQ] = useState('');

  useEffect(() => {
    fetch('/api/memory/decisions')
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) throw new Error(d.error?.message || 'Couldn’t load decisions.');
        const list: Decision[] = Array.isArray(d.data) ? d.data : [];
        list.sort((a, b) => new Date(b.decided_at || b.created_at).getTime() - new Date(a.decided_at || a.created_at).getTime());
        setDecisions(list);
      })
      .catch((e: Error) => { setError(e.message); setDecisions([]); });
  }, []);

  if (decisions === null) return <SkeletonRows rows={3} />;
  const byId = new Map(decisions.map((d) => [d.id, d]));
  const term = q.trim().toLowerCase();
  const shown = decisions.filter((d) => {
    const st = d.status || 'active';
    if (filter === 'active' && st !== 'active') return false;
    if (filter === 'superseded' && st === 'active') return false;
    return !term || d.decision_name.toLowerCase().includes(term) || (d.rationale ?? '').toLowerCase().includes(term) || (d.description ?? '').toLowerCase().includes(term);
  });
  const activeCount = decisions.filter((d) => (d.status || 'active') === 'active').length;

  return (
    <>
      {error && <Notice kind="error" className="mb-4">{error}</Notice>}
      {decisions.length === 0 ? (
        <EmptyCard icon={<Scale size={17} />} title="No decisions recorded yet"
          description="Decisions made in meetings you add to Breno are kept here with when they were made, why, and where they came from."
          actions={<LinkButton href="/meetings" icon={<Video size={14} />}>Go to meetings</LinkButton>} />
      ) : (
        <>
          <div className="mb-4 flex flex-wrap items-center gap-2">
            <div className="relative w-full max-w-[300px]">
              <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
              <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search decisions" aria-label="Search decisions" className={cn(inputClass, 'h-9 rounded-full pl-8')} />
            </div>
            <Chip active={filter === 'all'} count={decisions.length} onClick={() => setFilter('all')}>All</Chip>
            <Chip active={filter === 'active'} count={activeCount} onClick={() => setFilter('active')}>Active</Chip>
            <Chip active={filter === 'superseded'} count={decisions.length - activeCount} onClick={() => setFilter('superseded')}>Replaced</Chip>
          </div>
          <div className="space-y-3">
            {shown.map((d) => {
              const st = DECISION_STATUS[d.status || 'active'] ?? { label: d.status ?? '', icon: Clock };
              const SI = st.icon;
              const replacement = d.superseded_by ? byId.get(d.superseded_by) : undefined;
              const links = (d.evidence_refs ?? []).map(evidenceLink).filter((x): x is NonNullable<typeof x> => !!x);
              const considered = [...(d.alternatives ?? []), ...(d.rejected_alternatives ?? [])].map((a) => a.name).filter(Boolean);
              return (
                <Card key={d.id} className="p-4">
                  <div className="flex items-start gap-3">
                    <IconBubble><Scale size={15} /></IconBubble>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-start justify-between gap-2">
                        <p className={cn('text-sm font-semibold', d.status && d.status !== 'active' ? 'text-secondary' : 'text-primary')}>{d.decision_name}</p>
                        <Pill><SI size={10} /> {st.label}</Pill>
                      </div>
                      {d.description && <p className="mt-1 text-[13px] text-secondary">{d.description}</p>}
                      {d.rationale && <p className="mt-2 text-[13px] text-primary"><span className="font-semibold">Why: </span>{d.rationale}</p>}
                      {considered.length > 0 && <p className="mt-1 text-xs text-secondary">Also considered: {considered.join(', ')}</p>}
                      {d.actual_outcome && <p className="mt-1 text-xs text-secondary">Outcome: {d.actual_outcome}</p>}
                      <div className="mt-2.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-secondary">
                        <span className="inline-flex items-center gap-1"><Calendar size={11} /> Decided {fmtDate(d.decided_at || d.created_at)}</span>
                        {links.length > 0 ? links.map((l, i) => {
                          const LI = l.icon;
                          return <Link key={i} href={l.href} className="inline-flex items-center gap-1 font-semibold text-primary hover:underline"><LI size={11} /> {l.label}</Link>;
                        }) : d.source_type === 'meeting' ? (
                          <Link href="/meetings" className="inline-flex items-center gap-1 font-semibold text-primary hover:underline"><Video size={11} /> Meeting</Link>
                        ) : (
                          <span className="inline-flex items-center gap-1"><User size={11} /> Recorded by hand</span>
                        )}
                        {replacement && <span className="inline-flex items-center gap-1"><History size={11} /> Replaced by “{replacement.decision_name}”</span>}
                      </div>
                    </div>
                  </div>
                </Card>
              );
            })}
            {shown.length === 0 && <Card className="px-4 py-10 text-center text-sm text-secondary">Nothing matches.</Card>}
          </div>
        </>
      )}
    </>
  );
}

/* -------------------------------------------------------------- Graph tab */

// The full ADR-009 ontology (closed set + CUSTOM).
const ENTITY_TYPES = [
  'PERSON', 'ORGANIZATION', 'PROJECT', 'DEPARTMENT', 'TEAM', 'POLICY',
  'PRODUCT', 'TECHNOLOGY', 'LOCATION', 'DOCUMENT', 'MEETING', 'EVENT',
  'DATE', 'SKILL', 'CUSTOM',
];
const titleCase = (s: string) => s.charAt(0) + s.slice(1).toLowerCase();

function GraphToolbar() {
  const { searchQuery, setSearchQuery, filterType, setFilterType, minConfidence, setMinConfidence } = useGraph();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <div className="relative min-w-[220px] flex-1">
        <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
        <input value={searchQuery} onChange={(e) => setSearchQuery(e.target.value)} placeholder="Search people, projects, policies…"
          aria-label="Search the map" className={cn(inputClass, 'h-9 rounded-full pl-8')} />
      </div>
      <Select className="w-44" ariaLabel="Entity type" value={filterType} onChange={setFilterType}
        options={[{ value: '', label: 'All types' }, ...ENTITY_TYPES.map((t) => ({ value: t, label: titleCase(t) }))]} />
      <label className="flex h-9 items-center gap-2 rounded-[10px] border border-hairline bg-surface px-3 text-xs text-secondary">
        <span className="whitespace-nowrap">Confidence ≥ {Math.round(minConfidence * 100)}%</span>
        <input type="range" min="0" max="1" step="0.05" value={minConfidence} onChange={(e) => setMinConfidence(parseFloat(e.target.value))}
          className="w-24 cursor-pointer accent-action-primary" aria-label="Minimum confidence" />
      </label>
    </div>
  );
}

function GraphTab() {
  return (
    <GraphProvider>
      <div className="space-y-4">
        <p className="text-sm text-secondary">Everything your knowledge mentions, connected. Select a node to see the passages it came from.</p>
        <StatsPanel />
        <GraphToolbar />
        <TimeTravelBar />
        <Card className="overflow-hidden bg-surface-subtle">
          <GraphCanvas />
        </Card>
        <DetailsPanel />
      </div>
    </GraphProvider>
  );
}

/* ------------------------------------------------------------- Review tab */

interface RelationshipCandidate { id: string; entity_a: string; entity_b: string; cooccurrence_count: number; proposed_type: string }
interface MergeCandidate { id: string; entity_a: string; entity_b: string; entity_type: string; similarity: number; method: string }
interface DueQuestion {
  id: string; question: string; options: string[]; correct_index: number; difficulty: string;
  doc_id: string; doc_title: string; ease_factor: number;
}

// SM-2 starts every question at 2.5; a wrong answer drops it. Below this a
// document's due questions are trending toward "struggling with this".
const WEAK_EASE_THRESHOLD = 2.0;

function ReviewTab() {
  return (
    <div className="space-y-6">
      <ConnectionsReview />
      <SpacedReview />
    </div>
  );
}

/** Proposed relationships and entity merges awaiting a person's judgment. */
function ConnectionsReview() {
  const [kind, setKind] = useState<'relationships' | 'merges'>('relationships');
  const [relationships, setRelationships] = useState<RelationshipCandidate[] | null>(null);
  const [merges, setMerges] = useState<MergeCandidate[] | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [decided, setDecided] = useState({ approved: 0, rejected: 0 });
  // Approving merges and relationships changes the graph for everyone —
  // workspace owners and admins only (server: middleware.RequireManager).
  const [canDecide, setCanDecide] = useState(false);
  useEffect(() => setCanDecide(isWorkspaceAdmin(getStoredUser())), []);

  useEffect(() => {
    fetch('/api/graph/review')
      .then((r) => r.json())
      .then((d) => {
        if (!d?.success || !d.data) throw new Error(d?.error?.message ?? 'Couldn’t load the review queue.');
        setRelationships(d.data.relationships ?? []);
        setMerges(d.data.merges ?? []);
      })
      .catch((e: Error) => { setError(e.message); setRelationships([]); setMerges([]); });
  }, []);

  const decide = async (k: 'relationship' | 'merge', id: string, decision: 'approve' | 'reject') => {
    setBusy(id);
    setError(null);
    try {
      const res = await fetch('/api/graph/review', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ kind: k, id, decision }),
      });
      const d = await res.json().catch(() => ({}));
      if (!res.ok || d?.success === false) throw new Error(d?.error?.message ?? `Couldn’t ${decision}.`);
      if (k === 'relationship') setRelationships((p) => p?.filter((c) => c.id !== id) ?? p);
      else setMerges((p) => p?.filter((c) => c.id !== id) ?? p);
      setDecided((s) => ({ approved: s.approved + (decision === 'approve' ? 1 : 0), rejected: s.rejected + (decision === 'reject' ? 1 : 0) }));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(null);
    }
  };

  const decideButtons = (k: 'relationship' | 'merge', id: string) => !canDecide ? null : (
    <span className="flex shrink-0 items-center gap-1.5">
      <Button size="sm" variant="secondary" icon={<Check size={12} />} disabled={busy === id} onClick={() => decide(k, id, 'approve')}>Approve</Button>
      <Button size="sm" variant="ghost" icon={<X size={12} />} disabled={busy === id} onClick={() => decide(k, id, 'reject')}>Reject</Button>
    </span>
  );

  const list = kind === 'relationships' ? relationships : merges;
  return (
    <SectionCard
      title="Proposed connections"
      icon={<Share2 size={14} />}
      description={canDecide
        ? "Links and duplicates Breno found in your knowledge. Approving one adds it to memory with its sources; nothing changes until you decide."
        : "Links and duplicates Breno found in your knowledge. Workspace owners and admins decide which ones to keep."}
      actions={decided.approved + decided.rejected > 0 ? <span className="text-xs text-secondary">{decided.approved} approved · {decided.rejected} rejected</span> : undefined}
      bodyClassName="p-0"
    >
      <div className="px-5 pt-4">
        <PillTabs value={kind} onChange={setKind} items={[
          { value: 'relationships', label: 'Relationships', icon: <Share2 size={12} />, count: relationships?.length },
          { value: 'merges', label: 'Duplicates', icon: <GitMerge size={12} />, count: merges?.length },
        ]} />
      </div>
      {error && <Notice kind="error" className="mx-5 mt-3">{error}</Notice>}
      {list === null ? <SkeletonRows rows={2} className="p-5" /> : list.length === 0 ? (
        <p className="flex items-center justify-center gap-1.5 px-5 py-8 text-sm text-secondary"><CheckCircle2 size={14} /> All clear — nothing waiting for review.</p>
      ) : (
        <ul className="mt-2 max-h-[420px] divide-y divide-hairline overflow-y-auto">
          {kind === 'relationships'
            ? (relationships ?? []).map((c) => (
                <li key={c.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                  <span className="min-w-0 text-sm text-primary">
                    <span className="font-medium">{c.entity_a}</span>
                    <span className="mx-1.5 text-xs text-secondary">{c.proposed_type.replace(/_/g, ' ').toLowerCase()}</span>
                    <span className="font-medium">{c.entity_b}</span>
                    <span className="block text-xs text-secondary">Mentioned together in {c.cooccurrence_count} passages</span>
                  </span>
                  {decideButtons('relationship', c.id)}
                </li>
              ))
            : (merges ?? []).map((c) => (
                <li key={c.id} className="flex flex-wrap items-center justify-between gap-3 px-5 py-3">
                  <span className="min-w-0 text-sm text-primary">
                    <span className="font-medium">{c.entity_a}</span>
                    <span className="mx-1.5 text-xs text-secondary">may be the same as</span>
                    <span className="font-medium">{c.entity_b}</span>
                    <span className="block text-xs text-secondary">{titleCase(c.entity_type)} · {Math.round(c.similarity * 100)}% similar ({c.method})</span>
                  </span>
                  {decideButtons('merge', c.id)}
                </li>
              ))}
        </ul>
      )}
    </SectionCard>
  );
}

/** Spaced-repetition session over questions due from your library. */
function SpacedReview() {
  const [questions, setQuestions] = useState<DueQuestion[]>([]);
  const [state, setState] = useState<'loading' | 'empty' | 'ready' | 'running' | 'done'>('loading');

  const load = useCallback(() => {
    setState('loading');
    fetch('/api/quiz/due')
      .then((r) => r.json())
      .then((d) => {
        const qs: DueQuestion[] = d.data?.questions ?? [];
        setQuestions(qs);
        setState(qs.length > 0 ? 'ready' : 'empty');
      })
      .catch(() => setState('empty'));
  }, []);
  useEffect(load, [load]);

  const recordAnswer = (questionId: string, correct: boolean) => {
    void fetch(`/api/quiz/questions/${questionId}/review`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ correct }),
    });
  };

  // Documents in today's session, weakest (lowest average ease) first.
  const docs = questions
    .reduce<{ id: string; title: string; count: number; totalEase: number }[]>((acc, q) => {
      const ex = acc.find((d) => d.id === q.doc_id);
      if (ex) { ex.count++; ex.totalEase += q.ease_factor; } else acc.push({ id: q.doc_id, title: q.doc_title, count: 1, totalEase: q.ease_factor });
      return acc;
    }, [])
    .map((d) => ({ ...d, avgEase: d.totalEase / d.count }))
    .sort((a, b) => a.avgEase - b.avgEase);

  return (
    <SectionCard
      title="Keep it fresh"
      icon={<BookOpenCheck size={14} />}
      description="Questions from your knowledge come back right before you’d forget them. Answering pushes them further out."
      actions={state === 'ready' ? <Button size="sm" onClick={() => setState('running')}>Start review</Button> : undefined}
      bodyClassName={state === 'ready' ? 'p-0' : undefined}
    >
      {state === 'loading' && <SkeletonRows rows={1} />}
      {state === 'empty' && (
        <p className="py-4 text-center text-sm text-secondary">
          Nothing due today. Take a quiz on any item in your <Link href="/knowledge" className="font-semibold text-primary hover:underline">knowledge</Link> and its questions join the rotation.
        </p>
      )}
      {state === 'ready' && (
        <div>
          <p className="px-5 pt-3 text-xs text-secondary">
            {questions.length} question{questions.length === 1 ? '' : 's'} due from {docs.length} item{docs.length === 1 ? '' : 's'}
          </p>
          <div className="mt-2 divide-y divide-hairline">
            {docs.map((d) => (
              <Link key={d.id} href={`/knowledge/${d.id}`} className="flex items-center justify-between gap-3 px-5 py-2.5 hover:bg-surface-subtle">
                <span className="flex min-w-0 items-center gap-2">
                  <span className="truncate text-sm text-primary">{d.title}</span>
                  {d.avgEase < WEAK_EASE_THRESHOLD && <Pill><TrendingDown size={10} /> Needs practice</Pill>}
                </span>
                <span className="shrink-0 text-xs text-secondary">{d.count} due</span>
              </Link>
            ))}
          </div>
        </div>
      )}
      {state === 'running' && (
        <QuizRunner
          questions={[...questions].sort((a, b) => a.ease_factor - b.ease_factor)}
          onAnswer={recordAnswer}
          onDone={() => setState('done')}
          coach={async (questionId, chosenIndex, correct) => {
            const res = await fetch(`/api/quiz/questions/${questionId}/coach`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ chosen_index: chosenIndex, correct }),
            });
            const data = await res.json();
            return data.data?.feedback || '';
          }}
        />
      )}
      {state === 'done' && (
        <div className="flex flex-col items-center gap-2 py-4 text-center">
          <p className="inline-flex items-center gap-1.5 text-sm font-semibold text-primary"><CheckCircle2 size={14} /> Session complete</p>
          <p className="text-xs text-secondary">Every answer updated its schedule — these questions come back when it’s time.</p>
          <Button size="sm" variant="secondary" onClick={load}>Check for more</Button>
        </div>
      )}
    </SectionCard>
  );
}
