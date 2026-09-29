'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Brain,
  Loader2,
  RefreshCw,
  Search,
  User,
  Target,
  Calendar,
  BookOpen,
  Handshake,
  Sparkles,
  CheckSquare,
  Plus,
  Layers,
  Check,
  Tag,
  ArrowRight,
  Clock,
  FileText,
  CheckCircle2,
  ExternalLink,
  Zap,
  Camera,
} from 'lucide-react';

interface CommitmentItem {
  id: string;
  text: string;
  dueAt?: string;
  due?: string;
  context?: string;
  status: string;
  artifactID?: string;
  artifactTitle?: string;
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
  created_at?: string;
  updated_at?: string;
}

interface TaxonomyCategorySummary {
  category: string;
  title: string;
  description: string;
  count: number;
  recent: MemoryRecord[];
}

interface TaxonomySummary {
  workspace_id: string;
  total: number;
  categories: TaxonomyCategorySummary[];
}

interface LearningPattern {
  id: string;
  pattern_name: string;
  description: string;
  pattern_type: string;
  created_at: string;
}

interface MemoryMetrics {
  total_records: number;
  active_records: number;
  avg_confidence: number;
  avg_decay: number;
  by_layer: Record<string, number>;
}

const BACKEND_LAYERS = ['working', 'long_term', 'organizational'];

const CATEGORY_META: Record<string, { title: string; desc: string; icon: React.ComponentType<{ size?: number; className?: string }>; color: string }> = {
  who_i_am: {
    title: 'Who I am',
    desc: 'Preferences, habits, relationships, profile',
    icon: User,
    color: 'from-brand-forest to-brand-emerald',
  },
  what_im_doing: {
    title: "What I'm doing",
    desc: 'Projects, active tasks, sprint goals',
    icon: Target,
    color: 'from-emerald-500 to-teal-600',
  },
  what_happened: {
    title: 'What happened',
    desc: 'Meetings, decisions, conversations, events',
    icon: Calendar,
    color: 'from-amber-500 to-orange-600',
  },
  what_i_know: {
    title: 'What I know',
    desc: 'Documents, research, web clips, notes',
    icon: BookOpen,
    color: 'from-cyan-500 to-blue-600',
  },
  what_i_promised: {
    title: 'What I promised',
    desc: 'Commitments made to others, deadlines',
    icon: Handshake,
    color: 'from-rose-500 to-pink-600',
  },
  what_breno_learned: {
    title: 'What Breno learned',
    desc: 'Inferred habits, recurring routines',
    icon: Sparkles,
    color: 'from-purple-500 to-violet-600',
  },
  what_breno_is_supposed_to_do: {
    title: 'What Breno is supposed to do',
    desc: 'Reminders, scheduled actions, approvals',
    icon: CheckSquare,
    color: 'from-amber-600 to-yellow-500',
  },
};

export default function MemoryPage() {
  const [activeTab, setActiveTab] = useState<'mine' | 'workspace'>('mine');
  const [taxonomy, setTaxonomy] = useState<TaxonomySummary | null>(null);
  const [selectedCategory, setSelectedCategory] = useState<string | null>(null);
  const [taxonomyLoading, setTaxonomyLoading] = useState(true);

  // Quick remember form
  const [showAddModal, setShowAddModal] = useState(false);
  const [rememberText, setRememberText] = useState('');
  const [rememberCategory, setRememberCategory] = useState('what_i_know');
  // What you ask Breno to remember is private unless you share it.
  const [shareWithWorkspace, setShareWithWorkspace] = useState(false);
  const [savingMemory, setSavingMemory] = useState(false);
  const [saveSuccess, setSaveSuccess] = useState(false);

  // Commitment Resurfacing & Tracking (MVP Differentiator)
  const [commitments, setCommitments] = useState<CommitmentItem[]>([]);
  const [commitmentsLoading, setCommitmentsLoading] = useState(false);
  const [markingDone, setMarkingDone] = useState<string | null>(null);
  const [showCommitmentModal, setShowCommitmentModal] = useState(false);
  const [newCommitmentText, setNewCommitmentText] = useState('');
  const [newCommitmentDue, setNewCommitmentDue] = useState('');
  const [creatingCommitment, setCreatingCommitment] = useState(false);
  const [pasteStatus, setPasteStatus] = useState<string | null>(null);

  // Enterprise mode state
  const [metrics, setMetrics] = useState<MemoryMetrics | null>(null);
  const [patterns, setPatterns] = useState<LearningPattern[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [layer, setLayer] = useState('long_term');
  const [query, setQuery] = useState('');
  const [recalling, setRecalling] = useState(false);
  const [results, setResults] = useState<MemoryRecord[] | null>(null);
  const [consolidating, setConsolidating] = useState(false);
  const [consolidateNote, setConsolidateNote] = useState<string | null>(null);

  const loadTaxonomy = useCallback(() => {
    setTaxonomyLoading(true);
    fetch('/api/memory/taxonomy')
      .then((r) => r.json())
      .then((d) => {
        if (d.categories) {
          setTaxonomy(d);
        }
      })
      .catch(() => {})
      .finally(() => setTaxonomyLoading(false));
  }, []);

  const loadCommitments = useCallback(() => {
    setCommitmentsLoading(true);
    fetch('/api/commitments/due?horizon=168h')
      .then((r) => r.json())
      .then((d) => {
        const items = Array.isArray(d) ? d : Array.isArray(d.data) ? d.data : [];
        setCommitments(items);
      })
      .catch(() => {})
      .finally(() => setCommitmentsLoading(false));
  }, []);

  const markCommitmentDone = async (id: string) => {
    setMarkingDone(id);
    try {
      const res = await fetch(`/api/commitments/${id}/status`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: 'done' }),
      });
      if (res.ok) {
        setCommitments((prev) => prev.filter((c) => c.id !== id));
        loadTaxonomy();
      }
    } catch {
      /* ignore */
    } finally {
      setMarkingDone(null);
    }
  };

  const handleCreateCommitment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newCommitmentText.trim()) return;
    setCreatingCommitment(true);
    try {
      const res = await fetch('/api/commitments', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          text: newCommitmentText.trim(),
          due: newCommitmentDue ? new Date(newCommitmentDue).toISOString() : undefined,
        }),
      });
      if (res.ok) {
        setNewCommitmentText('');
        setNewCommitmentDue('');
        setShowCommitmentModal(false);
        loadCommitments();
        loadTaxonomy();
      }
    } catch {
      /* ignore */
    } finally {
      setCreatingCommitment(false);
    }
  };

  const loadEnterprise = useCallback(() => {
    fetch('/api/memory/metrics')
      .then((r) => r.json())
      .then((d) => setMetrics(d.data ?? null))
      .catch(() => {});
    fetch('/api/memory/patterns')
      .then((r) => r.json())
      .then((d) => setPatterns(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
  }, []);

  // Global clipboard screenshot paste perception hook
  useEffect(() => {
    const handlePaste = async (e: ClipboardEvent) => {
      if (!e.clipboardData) return;
      const items = e.clipboardData.items;
      for (let i = 0; i < items.length; i++) {
        if (items[i].type.startsWith('image/')) {
          const blob = items[i].getAsFile();
          if (blob) {
            const ext = items[i].type.split('/')[1] || 'png';
            const file = new File([blob], `screenshot-${Date.now()}.${ext}`, { type: items[i].type });
            const formData = new FormData();
            formData.append('file', file);
            setPasteStatus('Analyzing screenshot with Vision OCR perception...');
            try {
              const res = await fetch('/api/documents/upload', {
                method: 'POST',
                body: formData,
              });
              const data = await res.json();
              if (res.ok && data.success) {
                setPasteStatus('Screenshot analyzed & committed to memory!');
                setTimeout(() => {
                  setPasteStatus(null);
                  loadTaxonomy();
                  loadCommitments();
                }, 2000);
              } else {
                setPasteStatus('Failed to process screenshot');
                setTimeout(() => setPasteStatus(null), 3000);
              }
            } catch {
              setPasteStatus('Upload error');
              setTimeout(() => setPasteStatus(null), 3000);
            }
            break;
          }
        }
      }
    };
    window.addEventListener('paste', handlePaste);
    return () => window.removeEventListener('paste', handlePaste);
  }, [loadTaxonomy, loadCommitments]);

  useEffect(() => {
    loadTaxonomy();
    loadCommitments();
    loadEnterprise();
  }, [loadTaxonomy, loadCommitments, loadEnterprise]);

  const recall = (overrideCategory?: string) => {
    setRecalling(true);
    setResults(null);
    const cat = overrideCategory !== undefined ? overrideCategory : selectedCategory;
    const body: Record<string, unknown> = {
      layer: activeTab === 'mine' ? 'long_term' : layer,
      query: query.trim(),
    };
    if (activeTab === 'mine' && cat) {
      body.category = cat;
    }

    fetch('/api/memory/recall', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Recall failed.');
          return;
        }
        setResults(Array.isArray(d.data) ? d.data : Array.isArray(d) ? d : []);
      })
      .catch(() => setError('Failed to reach the memory engine.'))
      .finally(() => setRecalling(false));
  };

  const handleRememberSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!rememberText.trim()) return;

    setSavingMemory(true);
    setSaveSuccess(false);

    fetch('/api/memory/remember', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        layer: 'long_term',
        key: `note:${Date.now()}`,
        value: { text: rememberText.trim(), source: 'web_manual' },
        category: rememberCategory,
        scope: shareWithWorkspace ? 'workspace' : 'private',
      }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success !== false) {
          setSaveSuccess(true);
          setRememberText('');
          loadTaxonomy();
          setTimeout(() => {
            setShowAddModal(false);
            setSaveSuccess(false);
          }, 1000);
        } else {
          setError(d.error?.message || 'Failed to record memory');
        }
      })
      .catch(() => setError('Network error while saving memory'))
      .finally(() => setSavingMemory(false));
  };

  const consolidate = () => {
    setConsolidating(true);
    setConsolidateNote(null);
    fetch('/api/memory/consolidate', { method: 'POST' })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Consolidation failed.');
          return;
        }
        setConsolidateNote('Consolidation completed successfully.');
        loadEnterprise();
      })
      .catch(() => setError('Consolidation failed.'))
      .finally(() => setConsolidating(false));
  };

  return (
    <DashboardLayout title="Memory">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-slate-300 pb-16">
        {/* Top Header & Mode Toggle */}
        <div className="flex items-center justify-between gap-4 flex-wrap pb-4 border-b border-slate-200 dark:border-slate-800">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-slate-100 flex items-center gap-2.5">
              <Brain className="text-brand-emerald dark:text-brand-mint" size={26} />
              Memory Engine & Taxonomy
            </h1>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
              What Breno remembers — yours privately, and what your workspace shares.
            </p>
          </div>

          <div className="flex items-center gap-3">
            {/* Tab Switcher */}
            <div className="flex p-1 bg-slate-100 dark:bg-slate-900 rounded-xl border border-slate-200 dark:border-slate-800">
              <button
                onClick={() => {
                  setActiveTab('mine');
                  setResults(null);
                }}
                className={`px-4 py-1.5 rounded-lg text-xs font-semibold transition flex items-center gap-2 ${
                  activeTab === 'mine'
                    ? 'bg-white dark:bg-slate-800 text-brand-emerald dark:text-brand-mint shadow-sm'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                }`}
              >
                <User size={14} /> My memory
              </button>
              <button
                onClick={() => {
                  setActiveTab('workspace');
                  setResults(null);
                }}
                className={`px-4 py-1.5 rounded-lg text-xs font-semibold transition flex items-center gap-2 ${
                  activeTab === 'workspace'
                    ? 'bg-white dark:bg-slate-800 text-brand-emerald dark:text-brand-mint shadow-sm'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                }`}
              >
                <Layers size={14} /> Workspace memory
              </button>
            </div>

            {activeTab === 'mine' ? (
              <button
                onClick={() => setShowAddModal(true)}
                className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5 shadow-sm transition"
              >
                <Plus size={14} /> Remember
              </button>
            ) : (
              <button
                onClick={consolidate}
                disabled={consolidating}
                className="px-4 py-2 rounded-xl border border-indigo-500/40 text-xs font-bold text-brand-emerald dark:text-brand-mint hover:bg-indigo-500/10 disabled:opacity-40 transition flex items-center gap-2"
              >
                {consolidating ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
                Consolidate
              </button>
            )}
          </div>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-2xl text-sm text-rose-600 dark:text-rose-300">
            {error}
          </div>
        )}
        {consolidateNote && (
          <div className="p-4 border border-emerald-500/30 bg-emerald-500/10 rounded-2xl text-sm text-emerald-600 dark:text-emerald-300">
            {consolidateNote}
          </div>
        )}

        {/* ───────────────────────────────────────────────────────────────── */}
        {/* MY MEMORY (7 CATEGORIES) */}
        {/* ───────────────────────────────────────────────────────────────── */}
        {activeTab === 'mine' && (
          <div className="space-y-8">
            {/* Quick Metrics Bar */}
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              <div className="p-5 bg-gradient-to-br from-brand-emerald/10 via-brand-forest/30 to-transparent border border-brand-emerald/20 dark:border-brand-mint/20 rounded-2xl">
                <span className="text-[11px] font-bold uppercase tracking-wider text-brand-emerald dark:text-brand-mint">
                  My memories
                </span>
                <div className="text-3xl font-extrabold text-slate-900 dark:text-slate-100 mt-2">
                  {taxonomy ? taxonomy.total : 0}
                </div>
              </div>
              <div className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl">
                <span className="text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  Active Commitments
                </span>
                <div className="text-3xl font-extrabold text-slate-900 dark:text-slate-100 mt-2">
                  {taxonomy?.categories.find((c) => c.category === 'what_i_promised')?.count || 0}
                </div>
              </div>
              <div className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl">
                <span className="text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  Captured Knowledge
                </span>
                <div className="text-3xl font-extrabold text-slate-900 dark:text-slate-100 mt-2">
                  {taxonomy?.categories.find((c) => c.category === 'what_i_know')?.count || 0}
                </div>
              </div>
              <div className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl">
                <span className="text-[11px] font-bold uppercase tracking-wider text-slate-500">
                  Learned Routines
                </span>
                <div className="text-3xl font-extrabold text-slate-900 dark:text-slate-100 mt-2">
                  {taxonomy?.categories.find((c) => c.category === 'what_breno_learned')?.count || 0}
                </div>
              </div>
            </div>

            {/* Screenshot Paste Perception Floating Notification */}
            {pasteStatus && (
              <div className="p-4 bg-indigo-600/10 border border-indigo-500/30 rounded-2xl flex items-center justify-between gap-3 text-brand-emerald dark:text-indigo-300 animate-pulse">
                <div className="flex items-center gap-2.5 text-xs font-semibold">
                  <Camera className="w-4 h-4 text-brand-emerald dark:text-brand-mint animate-bounce" />
                  <span>{pasteStatus}</span>
                </div>
                <Loader2 className="w-4 h-4 animate-spin text-brand-emerald dark:text-brand-mint" />
              </div>
            )}

            {/* Active Commitments & Proactive Resurfacing (MVP High-Priority) */}
            <div className="p-6 bg-gradient-to-br from-rose-500/[0.04] via-pink-500/[0.02] to-transparent border border-rose-200/80 dark:border-rose-900/40 rounded-3xl space-y-4">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2.5">
                  <div className="w-8 h-8 rounded-xl bg-gradient-to-tr from-rose-500 to-pink-500 flex items-center justify-center text-white shadow-sm">
                    <Handshake size={16} />
                  </div>
                  <div>
                    <h3 className="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                      Commitment Memory
                      <span className="px-2 py-0.5 rounded-full text-[10px] font-bold bg-rose-500/10 text-rose-600 dark:text-rose-400 border border-rose-500/20">
                        High-Priority MVP Resurfacing
                      </span>
                    </h3>
                    <p className="text-xs text-slate-500">
                      Natural-language promises detected in chats, documents &amp; screenshots, proactively resurfaced with attached files.
                    </p>
                  </div>
                </div>
                <button
                  onClick={() => setShowCommitmentModal(true)}
                  className="px-3 py-1.5 bg-rose-600 hover:bg-rose-500 text-white rounded-xl text-xs font-semibold flex items-center gap-1.5 transition shadow-sm"
                >
                  <Plus size={13} /> Add Promise
                </button>
              </div>

              {commitmentsLoading ? (
                <div className="py-6 flex justify-center">
                  <Loader2 size={20} className="animate-spin text-rose-500" />
                </div>
              ) : commitments.length === 0 ? (
                <div className="py-5 px-4 bg-white/50 dark:bg-slate-900/40 border border-slate-200/60 dark:border-slate-800/60 rounded-2xl flex items-center justify-between text-xs text-slate-500">
                  <div className="flex items-center gap-2">
                    <CheckCircle2 size={15} className="text-emerald-500" />
                    <span>No pending commitments due within 7 days. All clear!</span>
                  </div>
                  <span className="text-[11px] text-slate-400">
                    Paste a screenshot or note with "I'll send..." to test auto-detection.
                  </span>
                </div>
              ) : (
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  {commitments.map((c) => {
                    const dueStr = c.dueAt || c.due;
                    const dueDate = dueStr ? new Date(dueStr) : null;
                    const isOverdue = dueDate ? dueDate < new Date() : false;

                    return (
                      <div
                        key={c.id}
                        className="p-4 bg-white dark:bg-slate-900/60 border border-slate-200 dark:border-slate-800 rounded-2xl flex flex-col justify-between gap-3 shadow-xs hover:border-rose-300 dark:hover:border-rose-800/60 transition"
                      >
                        <div className="space-y-1.5">
                          <div className="flex items-start justify-between gap-2">
                            <p className="text-xs font-semibold text-slate-800 dark:text-slate-200 leading-snug">
                              "{c.text}"
                            </p>
                            {dueDate && (
                              <span
                                className={`px-2 py-0.5 rounded-md text-[10px] font-bold flex items-center gap-1 shrink-0 ${
                                  isOverdue
                                    ? 'bg-red-500/10 text-red-600 border border-red-500/20'
                                    : 'bg-amber-500/10 text-amber-600 border border-amber-500/20'
                                }`}
                              >
                                <Clock size={10} />
                                {isOverdue ? 'Overdue' : 'Due ' + dueDate.toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })}
                              </span>
                            )}
                          </div>
                          {c.context && (
                            <p className="text-[11px] text-slate-400">Context: {c.context}</p>
                          )}
                        </div>

                        <div className="pt-2 border-t border-slate-100 dark:border-slate-800/60 flex items-center justify-between gap-2">
                          {c.artifactTitle || c.artifactID ? (
                            <Link
                              href={`/documents`}
                              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-indigo-50 dark:bg-indigo-950/40 text-[11px] font-semibold text-brand-emerald dark:text-brand-mint border border-indigo-200/50 dark:border-indigo-800/50 hover:bg-indigo-100 transition truncate max-w-[200px]"
                            >
                              <FileText size={12} className="shrink-0" />
                              <span className="truncate">{c.artifactTitle || 'Attached Document'}</span>
                              <ExternalLink size={10} className="shrink-0 opacity-70" />
                            </Link>
                          ) : (
                            <span className="text-[11px] text-slate-400 italic">No document attached</span>
                          )}

                          <button
                            onClick={() => markCommitmentDone(c.id)}
                            disabled={markingDone === c.id}
                            className="inline-flex items-center gap-1 px-3 py-1 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-600 dark:text-emerald-400 border border-emerald-200 dark:border-emerald-800 rounded-lg text-xs font-bold hover:bg-emerald-100 transition disabled:opacity-50"
                          >
                            {markingDone === c.id ? (
                              <Loader2 size={12} className="animate-spin" />
                            ) : (
                              <Check size={12} />
                            )}
                            Done
                          </button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>

            {/* 7 Cognitive Categories Grid */}
            <div className="space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400 flex items-center gap-2">
                  <Tag size={15} /> Personal Memory Taxonomy
                </h2>
                {selectedCategory && (
                  <button
                    onClick={() => {
                      setSelectedCategory(null);
                      setResults(null);
                    }}
                    className="text-xs text-brand-emerald dark:text-brand-mint hover:underline"
                  >
                    Clear Filter (Show All)
                  </button>
                )}
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-4">
                {taxonomy?.categories.map((cat) => {
                  const meta = CATEGORY_META[cat.category] || {
                    title: cat.title,
                    desc: cat.description,
                    icon: Brain,
                    color: 'from-slate-500 to-slate-700',
                  };
                  const Icon = meta.icon;
                  const isSelected = selectedCategory === cat.category;

                  return (
                    <div
                      key={cat.category}
                      onClick={() => {
                        const newCat = isSelected ? null : cat.category;
                        setSelectedCategory(newCat);
                        if (newCat) {
                          recall(newCat);
                        } else {
                          setResults(null);
                        }
                      }}
                      className={`cursor-pointer p-5 rounded-2xl border transition-all duration-200 relative overflow-hidden group ${
                        isSelected
                          ? 'border-brand-emerald bg-brand-soft-mint/20 dark:bg-brand-forest ring-2 ring-brand-emerald/20 shadow-md'
                          : 'border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900/40 hover:border-slate-300 dark:hover:border-slate-700 hover:shadow-sm'
                      }`}
                    >
                      <div className="flex items-start justify-between">
                        <div className={`p-2.5 rounded-xl bg-gradient-to-br ${meta.color} text-white shadow-sm`}>
                          <Icon size={18} />
                        </div>
                        <span className="px-2 py-0.5 rounded-full text-xs font-bold font-mono bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300">
                          {cat.count}
                        </span>
                      </div>

                      <div className="mt-4">
                        <h3 className="font-bold text-sm text-slate-900 dark:text-slate-100 group-hover:text-brand-emerald dark:text-brand-mint transition">
                          {meta.title}
                        </h3>
                        <p className="text-xs text-slate-500 dark:text-slate-400 mt-1 line-clamp-2">
                          {meta.desc}
                        </p>
                      </div>

                      <div className="mt-3 pt-3 border-t border-slate-100 dark:border-slate-800/80 flex items-center justify-between text-[11px] text-slate-400">
                        <span>{cat.recent.length} recent</span>
                        <span className="flex items-center gap-1 group-hover:translate-x-0.5 transition-transform text-brand-emerald dark:text-brand-mint font-medium">
                          Inspect <ArrowRight size={11} />
                        </span>
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>

            {/* Interactive Search & Recall */}
            <div className="p-6 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
              <div className="flex items-center justify-between flex-wrap gap-2">
                <h3 className="font-bold text-slate-900 dark:text-slate-100 text-sm flex items-center gap-2">
                  <Search size={16} className="text-brand-emerald dark:text-brand-mint" />
                  Recall Personal Memories
                  {selectedCategory && (
                    <span className="text-xs px-2.5 py-0.5 rounded-full bg-indigo-50 dark:bg-indigo-950/40 border border-indigo-200 dark:border-indigo-800 text-brand-emerald dark:text-brand-mint font-medium">
                      Filtering: {CATEGORY_META[selectedCategory]?.title || selectedCategory}
                    </span>
                  )}
                </h3>
              </div>

              <div className="flex items-center gap-2">
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  onKeyDown={(e) => e.key === 'Enter' && recall()}
                  placeholder={
                    selectedCategory
                      ? `Search within ${CATEGORY_META[selectedCategory]?.title || selectedCategory}…`
                      : 'Search across all personal memory categories…'
                  }
                  className="flex-1 px-4 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-800 dark:text-slate-200 placeholder:text-slate-400 focus:border-brand-emerald focus:outline-none"
                />
                <button
                  onClick={() => recall()}
                  disabled={recalling}
                  className="px-5 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 text-xs font-bold text-white transition flex items-center gap-2"
                >
                  {recalling ? <Loader2 size={13} className="animate-spin" /> : <Search size={13} />}
                  Recall
                </button>
              </div>

              {results !== null && (
                <div className="mt-4 space-y-3">
                  <div className="text-xs font-semibold text-slate-500">
                    {results.length} memories recalled:
                  </div>
                  {results.length === 0 ? (
                    <p className="text-xs text-slate-500 italic py-4 text-center">
                      No memories matched the search criteria.
                    </p>
                  ) : (
                    results.map((m) => (
                      <div
                        key={m.id}
                        className="p-4 bg-slate-50/80 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/70 rounded-xl space-y-2"
                      >
                        <div className="flex items-center justify-between gap-3 flex-wrap">
                          <div className="flex items-center gap-2">
                            <span className="text-xs font-mono font-bold text-slate-800 dark:text-slate-200">
                              {m.key}
                            </span>
                            {m.category && (
                              <span className="px-2 py-0.5 rounded-md text-[10px] font-semibold bg-indigo-100 dark:bg-indigo-950/50 border border-indigo-200 dark:border-indigo-800 text-brand-emerald dark:text-indigo-300">
                                {CATEGORY_META[m.category]?.title || m.category}
                              </span>
                            )}
                          </div>
                          <div className="flex items-center gap-3 text-[10px] font-mono text-slate-500">
                            <span>conf {(m.confidence * 100).toFixed(0)}%</span>
                            <span>used {m.usage_count}×</span>
                          </div>
                        </div>
                        <pre className="text-[12px] text-slate-700 dark:text-slate-300 whitespace-pre-wrap font-sans bg-white dark:bg-slate-900/60 p-3 rounded-lg border border-slate-200 dark:border-slate-800 max-h-36 overflow-y-auto">
                          {typeof m.value === 'string' ? m.value : JSON.stringify(m.value, null, 2)}
                        </pre>
                      </div>
                    ))
                  )}
                </div>
              )}
            </div>
          </div>
        )}

        {/* ───────────────────────────────────────────────────────────────── */}
        {/* WORKSPACE MEMORY (HEALTH & CONSOLIDATION) */}
        {/* ───────────────────────────────────────────────────────────────── */}
        {activeTab === 'workspace' && (
          <div className="space-y-8">
            {/* Health tiles */}
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              {[
                { label: 'Total records', value: metrics ? String(metrics.total_records) : '—' },
                { label: 'Active records', value: metrics ? String(metrics.active_records) : '—' },
                { label: 'Avg confidence', value: metrics ? `${(metrics.avg_confidence * 100).toFixed(0)}%` : '—' },
                { label: 'Avg decay', value: metrics ? metrics.avg_decay.toFixed(2) : '—' },
              ].map((tile) => (
                <div
                  key={tile.label}
                  className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl"
                >
                  <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">
                    {tile.label}
                  </span>
                  <div className="text-3xl font-extrabold text-slate-800 dark:text-slate-200 mt-2">
                    {tile.value}
                  </div>
                </div>
              ))}
            </div>

            {/* Recall by Layer */}
            <div className="p-6 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
              <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
                <Search size={16} className="text-brand-mint" /> Query by Engine Layer
              </h3>
              <div className="flex items-center gap-2">
                <select
                  value={layer}
                  onChange={(e) => setLayer(e.target.value)}
                  className="px-3 py-2.5 rounded-xl bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 focus:border-brand-emerald focus:outline-none"
                >
                  {BACKEND_LAYERS.map((l) => (
                    <option key={l} value={l}>
                      {l}
                    </option>
                  ))}
                </select>
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  onKeyDown={(e) => e.key === 'Enter' && recall()}
                  placeholder={`What does this workspace remember in the ${layer} layer…`}
                  className="flex-1 px-4 py-2.5 rounded-xl bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 placeholder:text-slate-400 focus:border-brand-emerald focus:outline-none"
                />
                <button
                  onClick={() => recall()}
                  disabled={!query.trim() || recalling}
                  className="px-4 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 text-xs font-bold text-white transition"
                >
                  Recall
                </button>
              </div>

              {results !== null && (
                results.length === 0 ? (
                  <p className="text-xs text-slate-600 dark:text-slate-400 py-4 text-center">
                    No memories matched in the {layer} layer.
                  </p>
                ) : (
                  <div className="space-y-2 mt-4">
                    {results.map((m) => (
                      <div
                        key={m.id}
                        className="p-3 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl space-y-1.5"
                      >
                        <div className="flex items-center justify-between gap-3">
                          <span className="text-xs font-bold text-slate-800 dark:text-slate-200 font-mono">
                            {m.key}
                          </span>
                          <div className="flex items-center gap-2 text-[10px]">
                            <span className="px-1.5 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 font-mono text-brand-mint">
                              {m.layer}
                            </span>
                            <span className="text-slate-500 font-mono">
                              conf {(m.confidence * 100).toFixed(0)}%
                            </span>
                            <span className="text-slate-600 dark:text-slate-400 font-mono">
                              used {m.usage_count}×
                            </span>
                          </div>
                        </div>
                        <pre className="text-[11px] text-slate-500 dark:text-slate-400 whitespace-pre-wrap font-mono max-h-24 overflow-y-auto">
                          {typeof m.value === 'string' ? m.value : JSON.stringify(m.value, null, 2)}
                        </pre>
                      </div>
                    ))}
                  </div>
                )
              )}
            </div>

            {/* Discovered Patterns */}
            <div className="p-6 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
              <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
                <Brain size={16} className="text-brand-mint" /> Discovered Patterns
              </h3>
              {patterns.length === 0 ? (
                <p className="py-6 text-center text-sm text-slate-600 dark:text-slate-400">
                  No behavioral patterns discovered yet.
                </p>
              ) : (
                <div className="space-y-2">
                  {patterns.map((p) => (
                    <div
                      key={p.id}
                      className="p-3 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl"
                    >
                      <div className="flex items-center justify-between gap-3">
                        <span className="text-xs font-bold text-slate-800 dark:text-slate-200">
                          {p.pattern_name}
                        </span>
                        <span className="px-1.5 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-[10px] font-mono text-amber-400">
                          {p.pattern_type}
                        </span>
                      </div>
                      <p className="text-[11px] text-slate-500 mt-1">{p.description}</p>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}

        {/* ───────────────────────────────────────────────────────────────── */}
        {/* ADD MEMORY MODAL */}
        {/* ───────────────────────────────────────────────────────────────── */}
        {showAddModal && (
          <div className="fixed inset-0 bg-black/50 backdrop-blur-sm z-50 flex items-center justify-center p-4">
            <div className="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-3xl max-w-lg w-full p-6 shadow-2xl space-y-5">
              <div className="flex items-center justify-between">
                <h3 className="text-lg font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
                  <Plus className="text-brand-emerald dark:text-brand-mint" size={20} />
                  Remember Something New
                </h3>
                <button
                  onClick={() => setShowAddModal(false)}
                  className="text-slate-400 hover:text-slate-600 text-sm font-semibold"
                >
                  ✕
                </button>
              </div>

              <form onSubmit={handleRememberSubmit} className="space-y-4">
                <div>
                  <label className="text-xs font-semibold text-slate-600 dark:text-slate-400 block mb-1.5">
                    What should Breno remember?
                  </label>
                  <textarea
                    rows={4}
                    value={rememberText}
                    onChange={(e) => setRememberText(e.target.value)}
                    placeholder="e.g. I prefer communicating via Slack over email, or I promised to deliver the slides tomorrow by noon..."
                    className="w-full px-4 py-3 rounded-2xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-800 dark:text-slate-200 focus:border-brand-emerald focus:outline-none"
                    required
                  />
                </div>

                <div>
                  <label className="text-xs font-semibold text-slate-600 dark:text-slate-400 block mb-1.5">
                    Taxonomy Category
                  </label>
                  <select
                    value={rememberCategory}
                    onChange={(e) => setRememberCategory(e.target.value)}
                    className="w-full px-3 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-800 dark:text-slate-200 focus:border-brand-emerald focus:outline-none"
                  >
                    {Object.entries(CATEGORY_META).map(([k, v]) => (
                      <option key={k} value={k}>
                        {v.title} — {v.desc}
                      </option>
                    ))}
                  </select>
                </div>

                <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-slate-400">
                  <input
                    type="checkbox"
                    checked={shareWithWorkspace}
                    onChange={(e) => setShareWithWorkspace(e.target.checked)}
                    className="rounded border-slate-300"
                  />
                  Share with everyone in this workspace
                </label>

                {saveSuccess && (
                  <div className="p-3 bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-800 rounded-xl text-xs text-emerald-600 dark:text-emerald-400 flex items-center gap-2">
                    <Check size={14} /> {shareWithWorkspace ? 'Saved and shared with your workspace.' : 'Saved — only you can see it.'}
                  </div>
                )}

                <div className="flex items-center justify-end gap-3 pt-2">
                  <button
                    type="button"
                    onClick={() => setShowAddModal(false)}
                    className="px-4 py-2 text-xs font-semibold text-slate-600 dark:text-slate-400 hover:text-slate-900"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={savingMemory || !rememberText.trim()}
                    className="px-5 py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 text-white rounded-xl text-xs font-bold transition flex items-center gap-2"
                  >
                    {savingMemory ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                    Save Memory
                  </button>
                </div>
              </form>
            </div>
          </div>
        )}

        {/* Add Commitment Modal */}
        {showCommitmentModal && (
          <div className="fixed inset-0 z-50 bg-slate-950/60 backdrop-blur-xs flex items-center justify-center p-4">
            <div className="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-3xl p-6 max-w-lg w-full shadow-2xl space-y-5">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <div className="w-8 h-8 rounded-xl bg-rose-500/10 text-rose-500 flex items-center justify-center">
                    <Handshake size={16} />
                  </div>
                  <h3 className="text-sm font-bold text-slate-900 dark:text-slate-100">
                    Add Commitment / Promise
                  </h3>
                </div>
                <button
                  onClick={() => setShowCommitmentModal(false)}
                  className="text-slate-400 hover:text-slate-600 text-xs font-bold"
                >
                  ✕
                </button>
              </div>

              <form onSubmit={handleCreateCommitment} className="space-y-4">
                <div>
                  <label className="text-xs font-semibold text-slate-600 dark:text-slate-400 block mb-1.5">
                    What did you promise to do or deliver?
                  </label>
                  <textarea
                    rows={3}
                    value={newCommitmentText}
                    onChange={(e) => setNewCommitmentText(e.target.value)}
                    placeholder="e.g. I'll send the updated budget proposal to Alex..."
                    className="w-full px-4 py-3 rounded-2xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-800 dark:text-slate-200 focus:border-rose-500 focus:outline-none"
                    required
                  />
                </div>

                <div>
                  <label className="text-xs font-semibold text-slate-600 dark:text-slate-400 block mb-1.5">
                    Due Date &amp; Time (Optional — will auto-detect from text if left empty)
                  </label>
                  <input
                    type="datetime-local"
                    value={newCommitmentDue}
                    onChange={(e) => setNewCommitmentDue(e.target.value)}
                    className="w-full px-3 py-2.5 rounded-xl bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-800 dark:text-slate-200 focus:border-rose-500 focus:outline-none"
                  />
                </div>

                <div className="flex items-center justify-end gap-3 pt-2">
                  <button
                    type="button"
                    onClick={() => setShowCommitmentModal(false)}
                    className="px-4 py-2 text-xs font-semibold text-slate-600 dark:text-slate-400 hover:text-slate-900"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={creatingCommitment || !newCommitmentText.trim()}
                    className="px-5 py-2.5 bg-rose-600 hover:bg-rose-500 disabled:opacity-40 text-white rounded-xl text-xs font-bold transition flex items-center gap-2 shadow-sm"
                  >
                    {creatingCommitment ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                    Record Commitment
                  </button>
                </div>
              </form>
            </div>
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
