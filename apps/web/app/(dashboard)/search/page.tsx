'use client';

import React, { Suspense, useEffect, useState, useCallback } from 'react';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Search, Sparkles, MessageSquare, History, ThumbsUp, ThumbsDown,
  Layers, Clock, FileText, Share2, Gauge, AlertCircle, CheckCircle2
} from 'lucide-react';
import { useAsk } from '@/hooks/use-ask';
import { CitedAnswer } from '@/components/ui/cited-answer';
import { MemoryContext } from '@/components/ui/memory-context';
import type { MemoryContext as MemoryContextData } from '@/hooks/use-ask';

interface Candidate {
  chunk_id: string;
  document_id: string;
  text: string;
  method: string;
  semantic_score: number;
  keyword_score: number;
  graph_score: number;
  freshness_score: number;
  confidence_score: number;
  final_score: number;
}

interface AnswerData {
  answer: string;
  confidence: number;
  search_mode: string;
  prompt_version: string;
  model_version: string;
  retrieval_version: string;
  processing_time_ms: number;
  evidence: Candidate[];
  history_id: string;
  suggestions: string[];
  context?: MemoryContextData;
}

interface HistoryEntry {
  id: string;
  question: string;
  answer: string;
  confidence: number;
  created_at: string;
}

const SEARCH_MODES = [
  { value: 'HYBRID', label: 'Hybrid search' },
  { value: 'AUTO', label: 'Auto routing' },
  { value: 'EVIDENCE_ONLY', label: 'Evidence stubs' },
  { value: 'DOCUMENT_SEARCH', label: 'Documents only' },
  { value: 'ENTITY_SEARCH', label: 'Entities' },
  { value: 'RELATIONSHIP_SEARCH', label: 'Relationships' }
];

// useSearchParams() requires a Suspense boundary during static prerender —
// this used to be silently satisfied by the app's root loading.tsx (now
// removed since it was causing a full-screen splash on every navigation).
export default function SearchPage() {
  return (
    <Suspense fallback={null}>
      <SearchPageInner />
    </Suspense>
  );
}

function SearchPageInner() {
  const [mode, setMode] = useState<'ask' | 'query'>('ask');
  const [searchMode, setSearchMode] = useState('HYBRID');
  const searchParams = useSearchParams();
  const [query, setQuery] = useState(searchParams.get('q') || '');
  const [queryLoading, setQueryLoading] = useState(false);
  const { askStream, asking } = useAsk<AnswerData>();
  const loading = queryLoading || asking;
  const [answer, setAnswer] = useState<AnswerData | null>(null);
  const [streamingText, setStreamingText] = useState('');
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [showHistory, setShowHistory] = useState(false);
  const [feedbackGiven, setFeedbackGiven] = useState<string | null>(null);
  const [suggestions, setSuggestions] = useState<string[]>([
    "What is our data retention policy?",
    "Who owns platform infrastructure?",
    "List active projects in Engineering."
  ]);

  // Load history logs on mount
  useEffect(() => {
    fetchHistory();
  }, []);

  const fetchHistory = () => {
    fetch('/api/search/history?limit=10')
      .then(res => res.json())
      .then(json => {
        if (json.success) setHistory(json.data || []);
      })
      .catch(() => {});
  };

  const handleSearch = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!query.trim()) return;

    setAnswer(null);
    setCandidates([]);
    setFeedbackGiven(null);

    if (mode === 'ask') {
      // Streamed when the org's streaming_answers flag is on; otherwise the
      // hook falls back to the blocking POST transparently.
      setStreamingText('');
      const result = await askStream(query, searchMode, undefined, t => setStreamingText(prev => prev + t));
      if (result) {
        setAnswer(result);
        setSuggestions(result.suggestions || []);
        fetchHistory();
      }
      setStreamingText('');
      return;
    }

    setQueryLoading(true);
    fetch('/api/search/query', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: query, mode: searchMode }),
    })
      .then(res => res.json())
      .then(json => {
        if (json.success) {
          setCandidates(json.data || []);
        }
        setQueryLoading(false);
      })
      .catch(() => setQueryLoading(false));
  };

  const handleFeedback = (rating: 'thumb_up' | 'thumb_down') => {
    if (!answer) return;
    fetch('/api/search/feedback', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ history_id: answer.history_id, rating }),
    })
      .then(res => res.json())
      .then(json => {
        if (json.success) setFeedbackGiven(rating);
      })
      .catch(() => {});
  };

  const handleSuggestionClick = (question: string) => {
    setQuery(question);
    // Submit using a small timeout so the query updates
    setTimeout(() => {
      const form = document.getElementById('search-form') as HTMLFormElement;
      if (form) form.requestSubmit();
    }, 50);
  };

  return (
    <DashboardLayout title="Enterprise Search">
      <div className="space-y-8 max-w-6xl mx-auto select-none">
        
        {/* Header section */}
        <div className="flex justify-between items-center">
          <div className="flex flex-col gap-2">
            <h2 className="text-2xl font-bold text-primary font-sans tracking-tight">Enterprise Retrieval Engine</h2>
            <p className="text-sm text-secondary max-w-xl">
              Submit natural language questions. Get answers grounded entirely in verified organizational evidence.
            </p>
          </div>
          
          <button 
            onClick={() => setShowHistory(!showHistory)}
            className="flex items-center gap-2 px-3 py-1.5 rounded-lg border border-hairline hover:border-hairline-strong bg-surface text-secondary hover:text-primary text-xs font-semibold uppercase tracking-wider transition"
          >
            <History size={14} />
            {showHistory ? 'Close History' : 'History'}
          </button>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-4 gap-6">
          
          {/* Main search card column */}
          <div className={`space-y-6 ${showHistory ? 'lg:col-span-3' : 'lg:col-span-4'} transition-all duration-300`}>
            
            {/* Search Input bar */}
            <form id="search-form" onSubmit={handleSearch} className="p-4 bg-surface border border-hairline rounded-2xl backdrop-blur-md space-y-4 shadow-xl">
              
              {/* Ask/Query Toggles */}
              <div className="flex items-center justify-between border-b border-hairline pb-3">
                <div className="flex bg-surface p-0.5 rounded-lg border border-hairline">
                  <button
                    type="button"
                    onClick={() => setMode('ask')}
                    className={`flex items-center gap-1.5 px-3 py-1 rounded-md text-xs font-semibold uppercase tracking-wider transition ${mode === 'ask' ? 'bg-action-primary text-action-primary-text shadow' : 'text-secondary hover:text-primary'}`}
                  >
                    <Sparkles size={12} />
                    Ask AI
                  </button>
                  <button
                    type="button"
                    onClick={() => setMode('query')}
                    className={`flex items-center gap-1.5 px-3 py-1 rounded-md text-xs font-semibold uppercase tracking-wider transition ${mode === 'query' ? 'bg-action-primary text-action-primary-text shadow' : 'text-secondary hover:text-primary'}`}
                  >
                    <Search size={12} />
                    Query Candidates
                  </button>
                </div>

                {/* Explicit search modes */}
                <div className="flex items-center gap-2">
                  <span className="text-[10px] uppercase font-bold tracking-wider text-secondary">Mode:</span>
                  <select
                    value={searchMode}
                    onChange={e => setSearchMode(e.target.value)}
                    className="bg-surface border border-hairline focus:border-action-primary text-secondary text-xs px-2.5 py-1.5 rounded-md outline-none transition"
                  >
                    {SEARCH_MODES.map(sm => (
                      <option key={sm.value} value={sm.value}>{sm.label}</option>
                    ))}
                  </select>
                </div>
              </div>

              {/* Text Input Row */}
              <div className="flex gap-3">
                <div className="flex-1 relative">
                  <input
                    type="text"
                    value={query}
                    onChange={e => setQuery(e.target.value)}
                    placeholder={mode === 'ask' ? "Ask a question about policies, roles, systems..." : "Enter keyword or term query to scan candidates..."}
                    className="w-full bg-surface border border-hairline focus:border-action-primary text-primary pl-4 pr-4 py-3 rounded-xl text-sm outline-none transition placeholder-secondary"
                  />
                </div>
                <button
                  type="submit"
                  disabled={loading}
                  className="px-6 py-3 rounded-xl bg-action-primary hover:bg-action-primary-hover disabled:opacity-50 text-action-primary-text font-bold text-sm tracking-wide shadow-lg transition"
                >
                  {loading ? 'Retrieving...' : 'Search'}
                </button>
              </div>
            </form>

            {/* Live generation view: tokens as they stream, before the
                trust-gated final answer (with evidence + confidence) lands */}
            {mode === 'ask' && !answer && streamingText && (
              <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-3 backdrop-blur-sm">
                <h3 className="font-bold text-primary text-md flex items-center gap-2">
                  <MessageSquare size={16} className="text-action-primary" />
                  Generating…
                  <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border border-hairline bg-intelligence-soft text-intelligence-accent">
                    grounding audit pending
                  </span>
                </h3>
                <p className="text-sm text-secondary leading-relaxed whitespace-pre-wrap">
                  {streamingText}
                  <span className="inline-block w-2 h-4 bg-intelligence-accent animate-pulse align-text-bottom ml-0.5" />
                </p>
              </div>
            )}

            {/* AI Answer & Evidence View */}
            {mode === 'ask' && answer && (
              <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
                
                {/* Answer box (left/middle span) */}
                <div className="md:col-span-2 space-y-6">
                  <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-sm">
                    <div className="flex justify-between items-start border-b border-hairline pb-3">
                      <h3 className="font-bold text-primary text-md flex items-center gap-2">
                        <MessageSquare size={16} className="text-action-primary" />
                        Grounded AI Response
                      </h3>
                      <div className="flex items-center gap-1">
                        <span className="text-[10px] text-secondary font-medium font-mono uppercase bg-surface-subtle px-2 py-1 rounded">
                          Prompt: {answer.prompt_version}
                        </span>
                        <span className="text-[10px] text-secondary font-medium font-mono uppercase bg-surface-subtle px-2 py-1 rounded">
                          Retrieval: {answer.retrieval_version}
                        </span>
                      </div>
                    </div>

                    <div className="text-sm text-secondary leading-relaxed font-sans whitespace-pre-wrap">
                      <CitedAnswer content={answer.answer} evidence={answer.evidence} />
                      <MemoryContext context={answer.context} />
                    </div>

                    {/* Feedback row */}
                    <div className="flex justify-between items-center border-t border-hairline pt-4 text-xs">
                      <span className="text-secondary">Latency: <span className="text-secondary font-semibold">{answer.processing_time_ms}ms</span></span>
                      
                      <div className="flex items-center gap-2">
                        <span className="text-secondary">Helpful?</span>
                        <button 
                          onClick={() => handleFeedback('thumb_up')}
                          className={`p-1.5 rounded-lg border transition ${feedbackGiven === 'thumb_up' ? 'border-action-primary bg-action-primary/10 text-action-primary' : 'border-hairline hover:border-hairline-strong text-secondary hover:text-primary'}`}
                        >
                          <ThumbsUp size={14} />
                        </button>
                        <button 
                          onClick={() => handleFeedback('thumb_down')}
                          className={`p-1.5 rounded-lg border transition ${feedbackGiven === 'thumb_down' ? 'border-action-primary bg-action-primary/10 text-action-primary' : 'border-hairline hover:border-hairline-strong text-secondary hover:text-primary'}`}
                        >
                          <ThumbsDown size={14} />
                        </button>
                      </div>
                    </div>
                  </div>

                  {/* Suggestions list */}
                  <div className="p-4 bg-surface-subtle border border-hairline rounded-xl space-y-3">
                    <h4 className="text-xs uppercase font-bold tracking-wider text-secondary flex items-center gap-1.5">
                      <Sparkles size={12} />
                      Follow-up Inquiries
                    </h4>
                    <div className="flex flex-col gap-2">
                      {suggestions.map((s, idx) => (
                        <button
                          key={idx}
                          onClick={() => handleSuggestionClick(s)}
                          className="w-full text-left px-3.5 py-2.5 rounded-lg bg-surface hover:bg-action-primary/10 border border-hairline hover:border-action-primary/40 text-xs text-secondary hover:text-action-primary font-semibold transition"
                        >
                          {s}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>

                {/* Verification panels (right sidebar span) */}
                <div className="space-y-6">
                  
                  {/* Overall Confidence Gauge */}
                  <div className="p-5 bg-surface border border-hairline rounded-2xl text-center space-y-3 backdrop-blur-sm">
                    <Gauge size={24} className="text-action-primary mx-auto" />
                    <span className="text-xs uppercase font-bold tracking-wider text-secondary block">Overall RAG Confidence</span>
                    <div className="text-4xl font-extrabold text-primary mt-1">
                      {Math.round(answer.confidence * 100)}%
                    </div>
                    <div className="text-[10px] text-secondary">
                      Evaluated from {answer.evidence.length} retrieved evidence slots
                    </div>
                    <a
                      href={`/trust?explain=${answer.history_id}`}
                      className="inline-block text-[11px] font-semibold text-action-primary hover:text-action-primary underline underline-offset-2 transition"
                    >
                      Why this confidence? View explanation →
                    </a>
                  </div>

                  {/* Citations evidence timeline list */}
                  <div className="p-5 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-sm">
                    <h3 className="font-bold text-primary text-xs uppercase tracking-wider flex items-center gap-1.5">
                      <FileText size={12} className="text-action-primary" />
                      Supporting Citations
                    </h3>

                    <div className="space-y-3 max-h-72 overflow-y-auto pr-1">
                      {answer.evidence.map(ev => (
                        <div key={ev.chunk_id} className="p-3 bg-surface-subtle border border-hairline rounded-xl space-y-1.5">
                          <div className="flex justify-between items-center text-[10px]">
                            <span className="text-secondary font-mono">Chunk: {ev.chunk_id.slice(0, 8)}…</span>
                            <span className="text-primary font-semibold">{(ev.final_score * 100).toFixed(0)}%</span>
                          </div>
                          <p className="text-[11px] text-secondary italic line-clamp-2">
                            "{ev.text}"
                          </p>
                        </div>
                      ))}
                    </div>
                  </div>

                </div>
              </div>
            )}

            {/* Query Candidates visual spreadsheet layout (explainable scores list) */}
            {mode === 'query' && candidates.length > 0 && (
              <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-sm shadow-xl">
                <h3 className="font-bold text-primary text-sm flex items-center gap-2">
                  <Layers size={16} className="text-action-primary" />
                  Candidate Spreadsheet Retrieval (Top {candidates.length})
                </h3>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs text-secondary">
                    <thead>
                      <tr className="border-b border-hairline text-[10px] uppercase font-bold tracking-wider text-secondary">
                        <th className="pb-3">Candidate Source Text</th>
                        <th className="pb-3 text-center">Semantic</th>
                        <th className="pb-3 text-center">Keyword</th>
                        <th className="pb-3 text-center">Graph</th>
                        <th className="pb-3 text-center">Freshness</th>
                        <th className="pb-3 text-center">Confidence</th>
                        <th className="pb-3 text-right">Final Score</th>
                      </tr>
                    </thead>
                    <tbody>
                      {candidates.map((c, idx) => (
                        <tr key={idx} className="border-b border-hairline hover:bg-surface-subtle transition-colors">
                          <td className="py-3.5 pr-4 max-w-sm line-clamp-2">{c.text}</td>
                          <td className="py-3.5 text-center font-mono">{(c.semantic_score * 100).toFixed(0)}%</td>
                          <td className="py-3.5 text-center font-mono">{(c.keyword_score * 100).toFixed(0)}%</td>
                          <td className="py-3.5 text-center font-mono">{(c.graph_score * 100).toFixed(0)}%</td>
                          <td className="py-3.5 text-center font-mono">{(c.freshness_score * 100).toFixed(0)}%</td>
                          <td className="py-3.5 text-center font-mono">{(c.confidence_score * 100).toFixed(0)}%</td>
                          <td className="py-3.5 text-right font-mono font-bold text-action-primary">{(c.final_score * 100).toFixed(0)}%</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            {/* Empty state panel */}
            {!loading && !answer && candidates.length === 0 && (
              <div className="p-16 border border-hairline border-dashed rounded-2xl text-center space-y-3">
                <AlertCircle size={32} className="text-secondary mx-auto" />
                <h4 className="text-secondary font-bold text-sm">Retrieve Grounded Context</h4>
                <p className="text-xs text-secondary max-w-md mx-auto">
                  Type a prompt above, toggle modes, and query the backend to analyze RAG pipeline coordinates.
                </p>
              </div>
            )}

          </div>

          {/* Search history sidebar (collapsible right panel) */}
          {showHistory && (
            <div className="lg:col-span-1 p-4 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-sm self-start h-[500px] overflow-y-auto custom-scrollbar">
              <h3 className="font-bold text-primary text-xs uppercase tracking-wider flex items-center gap-1.5 border-b border-hairline pb-2">
                <Clock size={12} className="text-action-primary" />
                RAG Logs
              </h3>

              <div className="space-y-3">
                {history.length === 0 && (
                  <p className="text-[10px] text-secondary">No logs matching active session.</p>
                )}
                {history.map(entry => (
                  <button
                    key={entry.id}
                    onClick={() => handleSuggestionClick(entry.question)}
                    className="w-full text-left p-3 bg-surface-subtle border border-hairline hover:border-action-primary/40 rounded-xl space-y-1.5 transition"
                  >
                    <p className="text-[11px] text-secondary font-semibold line-clamp-1">{entry.question}</p>
                    <div className="flex justify-between items-center text-[9px] text-secondary">
                      <span>{new Date(entry.created_at).toLocaleTimeString([], {hour: '2-digit', minute:'2-digit'})}</span>
                      <span className="text-action-primary">{(entry.confidence*100).toFixed(0)}% Match</span>
                    </div>
                  </button>
                ))}
              </div>
            </div>
          )}

        </div>

      </div>
    </DashboardLayout>
  );
}
