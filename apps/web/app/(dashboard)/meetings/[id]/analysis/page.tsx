'use client';

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  AlertCircle,
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  CornerDownRight,
  Download,
  FileText,
  Gavel,
  HelpCircle,
  Lightbulb,
  ListChecks,
  Loader2,
  Megaphone,
  MessageCircle,
  MessageSquarePlus,
  PenLine,
  Quote,
  RefreshCw,
  Search,
  ShieldAlert,
} from 'lucide-react';

interface Citation {
  quote: string;
  line_start: number;
  line_end: number;
  minute?: number;
}
interface Finding {
  id: string;
  kind: string;
  topic: string;
  text: string;
  analysis?: string;
  speaker?: string;
  owner?: string;
  confidence: 'high' | 'medium' | 'low';
  citations: Citation[];
}
interface Analysis {
  meeting_id: string;
  meeting_title: string;
  meeting_date: string;
  status: 'running' | 'completed' | 'failed';
  error?: string;
  note?: string;
  windows_total: number;
  windows_failed: number;
  counts: Record<string, number>;
  findings: Finding[];
  lines: string[];
}

// Each kind has its own icon and label: the type is read from the words and the
// shape, never from a colour.
const KINDS: { id: string; label: string; plural: string; icon: React.ComponentType<{ size?: number; className?: string }> }[] = [
  { id: 'issue', label: 'Issue', plural: 'Issues discussed', icon: AlertTriangle },
  { id: 'decision', label: 'Decision', plural: 'Decisions', icon: Gavel },
  { id: 'commitment', label: 'Commitment', plural: 'Commitments', icon: ListChecks },
  { id: 'proposal', label: 'Proposal', plural: 'Proposals', icon: Lightbulb },
  { id: 'suggestion', label: 'Suggestion', plural: 'Suggestions', icon: MessageSquarePlus },
  { id: 'feedback', label: 'Feedback', plural: 'Feedback', icon: MessageCircle },
  { id: 'question', label: 'Question', plural: 'Questions', icon: HelpCircle },
  { id: 'answer', label: 'Answer', plural: 'Answers', icon: CornerDownRight },
  { id: 'announcement', label: 'Announcement', plural: 'Announcements', icon: Megaphone },
  { id: 'correction', label: 'Correction', plural: 'Corrections', icon: PenLine },
  { id: 'risk', label: 'Risk', plural: 'Risks', icon: ShieldAlert },
];
const KIND = Object.fromEntries(KINDS.map((k) => [k.id, k]));

const CONFIDENCE_LABEL: Record<string, string> = {
  high: 'High confidence',
  medium: 'Medium confidence',
  low: 'Low confidence',
};

function citationLabel(c: Citation, date: string) {
  const lines = c.line_end > c.line_start ? `lines ${c.line_start}–${c.line_end}` : `line ${c.line_start}`;
  const minute = typeof c.minute === 'number' ? `minute ${c.minute} · ` : '';
  return `${minute}${lines} · ${date}`;
}

export default function MeetingAnalysisPage() {
  const params = useParams<{ id: string }>();
  const id = params?.id;
  const [analysis, setAnalysis] = useState<Analysis | null>(null);
  const [state, setState] = useState<'loading' | 'none' | 'ready' | 'error'>('loading');
  const [message, setMessage] = useState('');
  const [starting, setStarting] = useState(false);
  const [kind, setKind] = useState<string>('all');
  const [confidence, setConfidence] = useState<string>('all');
  const [owner, setOwner] = useState<string>('all');
  const [query, setQuery] = useState('');
  const [highlight, setHighlight] = useState<{ from: number; to: number } | null>(null);
  const [showTranscript, setShowTranscript] = useState(false);
  const lineRefs = useRef<Record<number, HTMLDivElement | null>>({});

  const load = useCallback(async () => {
    if (!id) return;
    try {
      const res = await fetch(`/api/meetings/${id}/analysis`);
      const d = await res.json();
      if (res.ok && d.data) {
        setAnalysis(d.data);
        setState('ready');
      } else if (res.status === 404 && d.error?.code === 'NO_ANALYSIS') {
        setState('none');
      } else {
        setMessage(d.error?.message || 'Could not load the analysis.');
        setState('error');
      }
    } catch {
      setMessage('Connection error. Try again.');
      setState('error');
    }
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  // Poll while the analysis is running.
  useEffect(() => {
    if (analysis?.status !== 'running') return;
    const t = setInterval(load, 3000);
    return () => clearInterval(t);
  }, [analysis?.status, load]);

  const start = async () => {
    setStarting(true);
    setMessage('');
    try {
      const res = await fetch(`/api/meetings/${id}/analysis`, { method: 'POST' });
      const d = await res.json();
      if (res.ok && d.data) {
        setAnalysis(d.data);
        setState('ready');
      } else {
        setMessage(d.error?.message || 'Could not start the analysis.');
      }
    } catch {
      setMessage('Connection error. Try again.');
    } finally {
      setStarting(false);
    }
  };

  const owners = useMemo(
    () => Array.from(new Set((analysis?.findings || []).map((f) => f.owner).filter(Boolean) as string[])).sort(),
    [analysis]
  );

  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (analysis?.findings || []).filter((f) => {
      if (kind !== 'all' && f.kind !== kind) return false;
      if (confidence !== 'all' && f.confidence !== confidence) return false;
      if (owner === 'none' ? !!f.owner : owner !== 'all' && f.owner !== owner) return false;
      if (!q) return true;
      const hay = [f.text, f.topic, f.analysis, f.speaker, f.owner, ...f.citations.map((c) => c.quote)].join(' ').toLowerCase();
      return hay.includes(q);
    });
  }, [analysis, kind, confidence, owner, query]);

  // Findings grouped by the topic they belong to, in the order the topics arise.
  const groups = useMemo(() => {
    const order: string[] = [];
    const map: Record<string, Finding[]> = {};
    for (const f of visible) {
      const key = f.topic || 'General';
      if (!map[key]) {
        map[key] = [];
        order.push(key);
      }
      map[key].push(f);
    }
    return order.map((t) => ({ topic: t, items: map[t] }));
  }, [visible]);

  const showLines = (c: Citation) => {
    setShowTranscript(true);
    setHighlight({ from: c.line_start, to: c.line_end });
    setTimeout(() => lineRefs.current[c.line_start]?.scrollIntoView({ block: 'center', behavior: 'smooth' }), 50);
  };

  const card = 'p-5 bg-surface border border-hairline rounded-2xl';
  const input =
    'bg-surface border border-hairline focus:border-action-primary text-primary px-3 py-2 rounded-xl text-xs outline-none transition';
  const button =
    'inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-hairline text-xs font-bold text-primary hover:bg-surface-subtle transition disabled:opacity-50';

  return (
    <DashboardLayout title="Meeting analysis">
      <div className="space-y-6 max-w-6xl mx-auto font-sans text-secondary">
        <Link href="/meetings" className="inline-flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary">
          <ArrowLeft size={13} /> Meetings
        </Link>

        {state === 'loading' && (
          <div className={`${card} flex items-center gap-2 text-sm`}>
            <Loader2 size={15} className="animate-spin" /> Loading the analysis…
          </div>
        )}

        {state === 'error' && (
          <div className={`${card} flex items-center gap-2 text-sm`}>
            <AlertCircle size={15} /> {message}
          </div>
        )}

        {state === 'none' && (
          <div className={`${card} space-y-3`}>
            <div className="text-sm font-bold text-primary">This meeting has not been analysed yet</div>
            <p className="text-xs">
              The analysis lists every issue discussed with the proposals, suggestions, feedback, questions and answers around it,
              each backed by the words said in the meeting.
            </p>
            {message && (
              <p className="text-xs flex items-center gap-1.5 text-primary">
                <AlertCircle size={13} /> {message}
              </p>
            )}
            <button className={button} onClick={start} disabled={starting}>
              {starting ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />} Analyse this meeting
            </button>
          </div>
        )}

        {state === 'ready' && analysis && (
          <>
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div>
                <h2 className="text-2xl font-bold text-primary tracking-tight">{analysis.meeting_title}</h2>
                <p className="text-xs mt-1">
                  Meeting of {analysis.meeting_date}
                  {analysis.status === 'completed' && ` · ${analysis.findings.length} finding${analysis.findings.length === 1 ? '' : 's'}`}
                </p>
              </div>
              <div className="flex items-center gap-2">
                <a className={button} href={`/api/meetings/${id}/analysis/export`} aria-disabled={analysis.findings.length === 0}>
                  <Download size={13} /> Export CSV
                </a>
                <button className={button} onClick={start} disabled={starting || analysis.status === 'running'}>
                  {starting ? <Loader2 size={13} className="animate-spin" /> : <RefreshCw size={13} />} Re-run analysis
                </button>
              </div>
            </div>

            {analysis.status === 'running' && (
              <div className={`${card} flex items-center gap-2 text-sm text-primary`}>
                <Loader2 size={15} className="animate-spin" /> Reading the transcript and checking each point against what was said…
              </div>
            )}
            {analysis.status === 'failed' && (
              <div className={`${card} space-y-1`}>
                <div className="flex items-center gap-2 text-sm font-bold text-primary">
                  <AlertCircle size={15} /> The analysis did not finish
                </div>
                <p className="text-xs">{analysis.error}</p>
              </div>
            )}
            {analysis.status === 'completed' && analysis.note && (
              <div className={`${card} flex items-center gap-2 text-xs text-primary`}>
                <AlertCircle size={14} /> {analysis.note}
              </div>
            )}
            {message && (
              <div className={`${card} flex items-center gap-2 text-xs text-primary`}>
                <AlertCircle size={14} /> {message}
              </div>
            )}

            {analysis.status === 'completed' && analysis.findings.length === 0 && (
              <div className={`${card} text-sm`}>Nothing in this transcript could be backed by a quote, so no findings are shown.</div>
            )}

            {analysis.findings.length > 0 && (
              <>
                {/* Counts double as the type filter */}
                <div className="flex flex-wrap gap-2">
                  <button
                    onClick={() => setKind('all')}
                    aria-pressed={kind === 'all'}
                    className={`px-3 py-1.5 rounded-xl border text-xs font-bold transition ${kind === 'all' ? 'border-action-primary bg-surface-subtle text-primary' : 'border-hairline text-secondary hover:bg-surface-subtle'}`}
                  >
                    All · {analysis.findings.length}
                  </button>
                  {KINDS.filter((k) => analysis.counts[k.id]).map((k) => (
                    <button
                      key={k.id}
                      onClick={() => setKind(k.id)}
                      aria-pressed={kind === k.id}
                      className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl border text-xs font-bold transition ${kind === k.id ? 'border-action-primary bg-surface-subtle text-primary' : 'border-hairline text-secondary hover:bg-surface-subtle'}`}
                    >
                      <k.icon size={12} /> {k.plural} · {analysis.counts[k.id]}
                    </button>
                  ))}
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <div className="relative flex-1 min-w-[220px]">
                    <Search size={13} className="absolute left-3 top-1/2 -translate-y-1/2" />
                    <input
                      value={query}
                      onChange={(e) => setQuery(e.target.value)}
                      placeholder="Search findings and quotes"
                      aria-label="Search findings and quotes"
                      className={`${input} w-full pl-8`}
                    />
                  </div>
                  <select value={confidence} onChange={(e) => setConfidence(e.target.value)} aria-label="Confidence" className={input}>
                    <option value="all">Any confidence</option>
                    <option value="high">High confidence</option>
                    <option value="medium">Medium confidence</option>
                    <option value="low">Low confidence</option>
                  </select>
                  <select value={owner} onChange={(e) => setOwner(e.target.value)} aria-label="Owner" className={input}>
                    <option value="all">Any owner</option>
                    <option value="none">No owner stated</option>
                    {owners.map((o) => (
                      <option key={o} value={o}>
                        {o}
                      </option>
                    ))}
                  </select>
                </div>

                {groups.length === 0 && <div className={`${card} text-sm`}>No findings match these filters.</div>}

                {groups.map((g) => (
                  <section key={g.topic} className="space-y-3">
                    <h3 className="text-sm font-bold text-primary">{g.topic}</h3>
                    {g.items.map((f) => {
                      const k = KIND[f.kind] || KINDS[0];
                      return (
                        <article key={f.id} className={`${card} space-y-3`}>
                          <div className="flex flex-wrap items-center gap-2 text-[11px] font-bold">
                            <span className="inline-flex items-center gap-1.5 text-primary">
                              <k.icon size={13} /> {k.label}
                            </span>
                            <span className="inline-flex items-center gap-1 text-secondary">
                              <CheckCircle2 size={12} /> {CONFIDENCE_LABEL[f.confidence]}
                            </span>
                            {f.speaker && <span className="text-secondary">Said by {f.speaker}</span>}
                            <span className="text-secondary">{f.owner ? `Owner: ${f.owner}` : f.kind === 'commitment' ? 'Owner not stated' : ''}</span>
                          </div>
                          <p className="text-sm text-primary leading-relaxed">{f.text}</p>
                          {f.analysis && <p className="text-xs leading-relaxed">{f.analysis}</p>}
                          {f.citations.map((c, i) => (
                            <button
                              key={i}
                              onClick={() => showLines(c)}
                              className="w-full text-left p-3 rounded-xl bg-surface-subtle border border-hairline hover:border-action-primary transition"
                            >
                              <div className="flex items-center gap-1.5 text-[10px] uppercase font-bold tracking-wider text-secondary mb-1">
                                <Quote size={11} /> {citationLabel(c, analysis.meeting_date)}
                              </div>
                              <p className="text-xs italic leading-relaxed text-primary">{c.quote}</p>
                            </button>
                          ))}
                        </article>
                      );
                    })}
                  </section>
                ))}
              </>
            )}

            <section className={`${card} space-y-2`}>
              <button
                onClick={() => setShowTranscript((s) => !s)}
                className="inline-flex items-center gap-1.5 text-xs font-bold text-primary"
                aria-expanded={showTranscript}
              >
                <FileText size={13} /> {showTranscript ? 'Hide' : 'Show'} the transcript ({analysis.lines.length} lines)
              </button>
              {showTranscript && (
                <div className="max-h-96 overflow-y-auto font-mono text-[11px] leading-relaxed">
                  {analysis.lines.map((l, i) => {
                    const n = i + 1;
                    const on = highlight && n >= highlight.from && n <= highlight.to;
                    return (
                      <div
                        key={n}
                        ref={(el) => {
                          lineRefs.current[n] = el;
                        }}
                        className={`flex gap-3 px-2 py-0.5 rounded ${on ? 'bg-surface-subtle text-primary font-bold border-l-2 border-action-primary' : ''}`}
                      >
                        <span className="w-8 shrink-0 text-right text-secondary select-none">{n}</span>
                        <span className="whitespace-pre-wrap">{l}</span>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
