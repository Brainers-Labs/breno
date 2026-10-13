'use client';

import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import {
  ArrowUp,
  FileText,
  Globe,
  Plus,
  SquarePen,
  Sparkles,
  Sun,
  Calendar as CalendarIcon,
  Clock,
  CheckCircle2,
  AlertCircle,
  RefreshCw,
  Video,
  MapPin,
  Users,
  Bell,
  Trash2,
  ExternalLink,
  ChevronRight,
  MessageSquare,
  Bookmark,
  Check,
  Zap,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { useAsk, AskAnswer, AskCitation, AskEvidence, AskFilters, MemoryContext as MemoryContextData } from '@/hooks/use-ask';
import { SourceToggle, AskSources } from '@/components/cards/source-toggle';
import { CitedAnswer } from '@/components/ui/cited-answer';
import { AskFilterBar } from '@/components/ui/ask-filter-bar';
import { MemoryContext } from '@/components/ui/memory-context';

// Types for Daily Briefing & Meetings
interface BriefingEvent {
  id: string;
  title: string;
  start_time: string;
  end_time: string;
  location?: string;
  meeting_url?: string;
  attendees?: string[];
}

interface BriefingObligation {
  id: string;
  text: string;
  due?: string;
  artifact_id?: string;
  overdue?: boolean;
}

interface DailyBriefingData {
  date: string;
  greeting: string;
  executive_summary: string;
  schedule: BriefingEvent[];
  obligations: BriefingObligation[];
  recent_decisions: string[];
  active_focus: string[];
  generated_at: string;
}

interface PreMeetingDossier {
  event_title: string;
  start_time?: string;
  attendees: string[];
  relevant_meetings: {
    id: string;
    title: string;
    summary: string;
    decisions: string[];
    created_at: string;
  }[];
  open_action_items: {
    id: string;
    text: string;
    owner?: string;
    status: string;
  }[];
  talking_points: string[];
}

interface ScheduledReminder {
  id: string;
  title: string;
  message: string;
  due_at: string;
  status: string;
  created_at?: string;
}

// Types for Ask Breno Chat
interface HistoryEntry {
  id: string;
  question: string;
  answer: string;
  insufficient_evidence?: boolean;
  // What a reopened turn's answer was grounded in (domain.DocCitation).
  citations?: AskCitation[];
}

interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  streaming?: boolean;
  evidence?: AskEvidence[];
  question?: string;
  insufficientEvidence?: boolean;
  context?: MemoryContextData;
  citations?: AskCitation[];
}

function sourceIds(evidence: AskEvidence[] | undefined): string[] {
  if (!evidence?.length) return [];
  return Array.from(new Set(evidence.map((e) => e.document_id).filter(Boolean)));
}

export default function AssistantPage() {
  return (
    <Suspense fallback={null}>
      <AssistantPageInner />
    </Suspense>
  );
}

function AssistantPageInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const urlConversationId = searchParams.get('conversation');

  // Navigation tab state: 'briefing' | 'reminders' | 'ask'
  const [activeTab, setActiveTab] = useState<'briefing' | 'reminders' | 'ask'>('briefing');

  // Daily Briefing state
  const [briefing, setBriefing] = useState<DailyBriefingData | null>(null);
  const [loadingBriefing, setLoadingBriefing] = useState(true);
  const [refreshingBriefing, setRefreshingBriefing] = useState(false);

  // Pre-meeting prep modal state
  const [prepModalOpen, setPrepModalOpen] = useState(false);
  const [prepLoading, setPrepLoading] = useState(false);
  const [prepData, setPrepData] = useState<PreMeetingDossier | null>(null);

  // Quick event creation state
  const [showEventModal, setShowEventModal] = useState(false);
  const [eventTitle, setEventTitle] = useState('');
  const [eventStartTime, setEventStartTime] = useState('');
  const [eventEndTime, setEventEndTime] = useState('');
  const [eventUrl, setEventUrl] = useState('');
  const [creatingEvent, setCreatingEvent] = useState(false);

  // Reminders state
  const [reminders, setReminders] = useState<ScheduledReminder[]>([]);
  const [loadingReminders, setLoadingReminders] = useState(false);
  const [reminderTitle, setReminderTitle] = useState('');
  const [reminderDue, setReminderDue] = useState('');
  const [reminderNote, setReminderNote] = useState('');
  const [creatingReminder, setCreatingReminder] = useState(false);

  // Chat (Ask Breno) state
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState('');
  const [sources, setSources] = useState<AskSources>('knowledge');
  const [filters, setFilters] = useState<AskFilters>({});
  const [conversationId, setConversationId] = useState(() => urlConversationId || crypto.randomUUID());
  const [loadingConversation, setLoadingConversation] = useState(!!urlConversationId);
  const { askStream, asking } = useAsk();
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // Load Daily Briefing
  const loadBriefing = useCallback(async (force = false) => {
    try {
      if (force) setRefreshingBriefing(true);
      else setLoadingBriefing(true);
      const res = await fetch(`/api/assistant/briefing/today${force ? '?force=true' : ''}`);
      const d = await res.json();
      if (d.data) {
        setBriefing(d.data);
      }
    } catch {
      /* ignore */
    } finally {
      setLoadingBriefing(false);
      setRefreshingBriefing(false);
    }
  }, []);

  // Load Pending Reminders
  const loadReminders = useCallback(async () => {
    try {
      setLoadingReminders(true);
      const res = await fetch('/api/reminders/pending');
      const d = await res.json();
      if (d.data?.reminders) {
        setReminders(d.data.reminders);
      }
    } catch {
      /* ignore */
    } finally {
      setLoadingReminders(false);
    }
  }, []);

  useEffect(() => {
    loadBriefing();
    loadReminders();
  }, [loadBriefing, loadReminders]);

  // Handle URL conversation hydration for chat tab
  useEffect(() => {
    if (!urlConversationId) return;
    setActiveTab('ask');
    setConversationId(urlConversationId);
    setLoadingConversation(true);
    fetch(`/api/search/conversations/${urlConversationId}`)
      .then((r) => r.json())
      .then((d) => {
        const entries: HistoryEntry[] = Array.isArray(d.data) ? d.data : [];
        const hydrated: ChatMessage[] = entries.flatMap((e) => [
          { id: `${e.id}-q`, role: 'user' as const, content: e.question },
          { id: `${e.id}-a`, role: 'assistant' as const, content: e.answer, question: e.question, insufficientEvidence: e.insufficient_evidence, citations: e.citations ?? [] },
        ]);
        setMessages(hydrated);
      })
      .catch(() => {})
      .finally(() => setLoadingConversation(false));
  }, [urlConversationId]);

  // Open Pre-Meeting Prep Dossier
  const openMeetingPrep = async (title: string, attendees: string[] = []) => {
    setPrepLoading(true);
    setPrepModalOpen(true);
    try {
      const res = await fetch(`/api/meetings/prep?title=${encodeURIComponent(title)}&attendees=${encodeURIComponent(attendees.join(','))}`);
      const d = await res.json();
      if (d.data) setPrepData(d.data);
    } catch {
      /* ignore */
    } finally {
      setPrepLoading(false);
    }
  };

  // Create Manual Calendar Event
  const handleCreateEvent = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!eventTitle.trim() || !eventStartTime || !eventEndTime) return;
    setCreatingEvent(true);
    try {
      const res = await fetch('/api/calendar/events', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          title: eventTitle.trim(),
          start_time: new Date(eventStartTime).toISOString(),
          end_time: new Date(eventEndTime).toISOString(),
          meeting_url: eventUrl.trim(),
          provider: 'manual',
        }),
      });
      if (res.ok) {
        setShowEventModal(false);
        setEventTitle('');
        setEventStartTime('');
        setEventEndTime('');
        setEventUrl('');
        loadBriefing(true);
      }
    } catch {
      /* ignore */
    } finally {
      setCreatingEvent(false);
    }
  };

  // Create Scheduled Reminder
  const handleCreateReminder = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!reminderTitle.trim()) return;
    setCreatingReminder(true);
    try {
      const due = reminderDue ? new Date(reminderDue).toISOString() : new Date(Date.now() + 3600000).toISOString();
      const res = await fetch('/api/reminders', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          title: reminderTitle.trim(),
          message: reminderNote.trim() || reminderTitle.trim(),
          due_at: due,
        }),
      });
      if (res.ok) {
        setReminderTitle('');
        setReminderNote('');
        setReminderDue('');
        loadReminders();
      }
    } catch {
      /* ignore */
    } finally {
      setCreatingReminder(false);
    }
  };

  // Cancel Scheduled Reminder
  const handleCancelReminder = async (id: string) => {
    setReminders((prev) => prev.filter((r) => r.id !== id));
    try {
      await fetch(`/api/reminders/${id}`, { method: 'DELETE' });
    } catch {
      loadReminders();
    }
  };

  // Send message in Ask Breno chat
  const sendChat = async (question: string) => {
    const trimmed = question.trim();
    if (!trimmed || asking) return;

    setInput('');
    const userMsgId = crypto.randomUUID();
    const assistantMsgId = crypto.randomUUID();

    setMessages((prev) => [
      ...prev,
      { id: userMsgId, role: 'user', content: trimmed },
      { id: assistantMsgId, role: 'assistant', content: '', streaming: true },
    ]);

    try {
      const final = await askStream(
        trimmed,
        sources === 'knowledge' ? 'knowledge' : undefined,
        sources,
        (text: string) => {
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantMsgId
                ? { ...msg, content: msg.content + text, streaming: true }
                : msg
            )
          );
        },
        undefined,
        conversationId,
        filters,
      );

      // Finalise message with evidence from the resolved answer
      setMessages((prev) =>
        prev.map((msg) => {
          if (msg.id !== assistantMsgId) return msg;
          const ans = final as AskAnswer | null;
          return {
            ...msg,
            content: ans?.answer ?? msg.content,
            evidence: (ans?.evidence as AskEvidence[] | undefined) ?? msg.evidence,
            streaming: false,
            insufficientEvidence: ans?.insufficient_evidence ?? msg.insufficientEvidence,
            context: ans?.context,
            question: trimmed,
          };
        })
      );
    } catch {
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantMsgId
            ? { ...msg, content: 'Sorry, I encountered an error answering that.', streaming: false }
            : msg
        )
      );
    }
  };

  const formatTime = (iso: string) => {
    try {
      return new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
    } catch {
      return iso;
    }
  };

  return (
    <DashboardLayout title="Intelligence Layer">
      <div className="max-w-6xl mx-auto space-y-6 text-primary">
        {/* Header with Navigation Pills */}
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-hairline pb-4">
          <div>
            <h1 className="text-2xl font-bold tracking-tight flex items-center gap-2.5">
              <Sparkles className="w-6 h-6 text-brand-emerald dark:text-brand-mint animate-pulse" />
              Breno Intelligence Layer
            </h1>
            <p className="text-xs text-secondary mt-1">
              Proactive synthesis of your day, context-aware reminders, and knowledge Q&A.
            </p>
          </div>

          <div className="flex items-center gap-1.5 p-1 bg-surface-subtle border border-hairline rounded-xl">
            <button
              id="tab-briefing"
              type="button"
              onClick={() => setActiveTab('briefing')}
              className={`flex items-center gap-2 px-3.5 py-1.5 rounded-lg text-xs font-semibold transition ${
                activeTab === 'briefing'
                  ? 'bg-surface text-action-primary shadow-sm'
                  : 'text-secondary hover:text-primary'
              }`}
            >
              <Sun className="w-3.5 h-3.5" />
              Daily Briefing
            </button>
            <button
              id="tab-reminders"
              type="button"
              onClick={() => setActiveTab('reminders')}
              className={`flex items-center gap-2 px-3.5 py-1.5 rounded-lg text-xs font-semibold transition ${
                activeTab === 'reminders'
                  ? 'bg-surface text-action-primary shadow-sm'
                  : 'text-secondary hover:text-primary'
              }`}
            >
              <Clock className="w-3.5 h-3.5" />
              Reminders & Obligations
              {reminders.length > 0 && (
                <span className="w-4 h-4 text-[10px] bg-action-primary text-action-primary-text rounded-full flex items-center justify-center font-bold">
                  {reminders.length}
                </span>
              )}
            </button>
            <button
              id="tab-ask"
              type="button"
              onClick={() => setActiveTab('ask')}
              className={`flex items-center gap-2 px-3.5 py-1.5 rounded-lg text-xs font-semibold transition ${
                activeTab === 'ask'
                  ? 'bg-surface text-action-primary shadow-sm'
                  : 'text-secondary hover:text-primary'
              }`}
            >
              <MessageSquare className="w-3.5 h-3.5" />
              Ask Breno
            </button>
          </div>
        </div>

        {/* TAB 1: DAILY BRIEFING */}
        {activeTab === 'briefing' && (
          <div className="space-y-6">
            {/* Morning Executive Hero Card */}
            <div className="relative overflow-hidden rounded-2xl border border-hairline bg-gradient-aurora-purple p-6 md:p-8 shadow-sm">
              <div className="flex items-start justify-between gap-4">
                <div className="space-y-2 max-w-3xl">
                  <div className="inline-flex items-center gap-2 px-2.5 py-1 rounded-full text-xs font-semibold bg-intelligence-soft text-intelligence-accent border border-hairline">
                    <Sun className="w-3.5 h-3.5 text-intelligence-accent" />
                    Today's Executive Synthesis
                  </div>
                  <h2 className="text-xl md:text-2xl font-bold tracking-tight text-primary">
                    {loadingBriefing ? 'Synthesizing your daily briefing…' : briefing?.greeting || 'Good morning. Here is your day at a glance.'}
                  </h2>
                  <p className="text-sm md:text-base text-secondary leading-relaxed">
                    {loadingBriefing
                      ? 'Analyzing schedule, pending commitments, recent meeting minutes, and active project focus…'
                      : briefing?.executive_summary || 'Your schedule and obligations are all set.'}
                  </p>
                </div>

                <button
                  id="btn-refresh-briefing"
                  type="button"
                  onClick={() => loadBriefing(true)}
                  disabled={refreshingBriefing || loadingBriefing}
                  className="flex items-center gap-1.5 text-xs font-medium text-secondary bg-surface hover:bg-surface-subtle border border-hairline px-3 py-1.5 rounded-lg shadow-sm transition"
                >
                  <RefreshCw className={`w-3.5 h-3.5 ${refreshingBriefing ? 'animate-spin text-action-primary' : ''}`} />
                  {refreshingBriefing ? 'Refreshing…' : 'Refresh'}
                </button>
              </div>

              {/* Quick Metrics Bar */}
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 mt-6 pt-6 border-t border-hairline">
                <div className="bg-surface rounded-xl p-3 border border-hairline">
                  <span className="text-[11px] font-semibold text-secondary uppercase tracking-wider">Meetings Today</span>
                  <p className="text-lg font-bold text-primary mt-0.5">{briefing?.schedule?.length || 0}</p>
                </div>
                <div className="bg-surface rounded-xl p-3 border border-hairline">
                  <span className="text-[11px] font-semibold text-secondary uppercase tracking-wider">Due Commitments</span>
                  <p className="text-lg font-bold text-primary mt-0.5">{briefing?.obligations?.length || 0}</p>
                </div>
                <div className="bg-surface rounded-xl p-3 border border-hairline">
                  <span className="text-[11px] font-semibold text-secondary uppercase tracking-wider">Recent Decisions</span>
                  <p className="text-lg font-bold text-primary mt-0.5">{briefing?.recent_decisions?.length || 0}</p>
                </div>
                <div className="bg-surface rounded-xl p-3 border border-hairline">
                  <span className="text-[11px] font-semibold text-secondary uppercase tracking-wider">Focus Goals</span>
                  <p className="text-lg font-bold text-primary mt-0.5">{briefing?.active_focus?.length || 0}</p>
                </div>
              </div>
            </div>

            {/* Split Grid: Today's Agenda + Pending Obligations */}
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
              {/* Today's Agenda (7 cols) */}
              <div className="lg:col-span-7 space-y-4">
                <div className="flex items-center justify-between">
                  <h3 className="text-base font-bold flex items-center gap-2">
                    <CalendarIcon className="w-4 h-4 text-action-primary" />
                    Today's Schedule & Agenda
                  </h3>
                  <button
                    id="btn-add-event"
                    type="button"
                    onClick={() => setShowEventModal(true)}
                    className="flex items-center gap-1 text-xs font-semibold text-action-primary hover:underline"
                  >
                    <Plus className="w-3.5 h-3.5" /> Add Event
                  </button>
                </div>

                {loadingBriefing ? (
                  <div className="p-8 text-center rounded-xl border border-hairline bg-surface text-xs text-secondary">
                    Loading schedule…
                  </div>
                ) : !briefing?.schedule || briefing.schedule.length === 0 ? (
                  <div className="p-8 text-center rounded-xl border border-dashed border-hairline bg-surface space-y-2">
                    <CalendarIcon className="w-8 h-8 text-secondary mx-auto" />
                    <p className="text-xs font-medium text-secondary">No calendar events scheduled for today.</p>
                    <button
                      type="button"
                      onClick={() => setShowEventModal(true)}
                      className="text-xs font-semibold text-action-primary"
                    >
                      Schedule a meeting or sync calendar
                    </button>
                  </div>
                ) : (
                  <div className="space-y-3">
                    {briefing.schedule.map((event) => (
                      <div
                        key={event.id}
                        className="group p-4 rounded-xl border border-hairline bg-surface hover:border-hairline-strong transition shadow-sm"
                      >
                        <div className="flex items-start justify-between gap-3">
                          <div className="space-y-1">
                            <div className="flex items-center gap-2">
                              <span className="text-xs font-bold text-action-primary bg-action-primary/10 px-2 py-0.5 rounded">
                                {formatTime(event.start_time)} – {formatTime(event.end_time)}
                              </span>
                              {event.meeting_url && (
                                <a
                                  href={event.meeting_url}
                                  target="_blank"
                                  rel="noreferrer"
                                  className="inline-flex items-center gap-1 text-[11px] text-secondary font-medium hover:underline"
                                >
                                  <Video className="w-3 h-3" /> Join Link
                                </a>
                              )}
                            </div>
                            <h4 className="font-semibold text-sm text-primary">{event.title}</h4>
                            {event.location && (
                              <p className="text-xs text-secondary flex items-center gap-1">
                                <MapPin className="w-3 h-3" /> {event.location}
                              </p>
                            )}
                            {event.attendees && event.attendees.length > 0 && (
                              <div className="flex items-center gap-1 text-xs text-secondary pt-1">
                                <Users className="w-3 h-3 text-secondary" />
                                <span className="truncate max-w-sm">{event.attendees.join(', ')}</span>
                              </div>
                            )}
                          </div>

                          <button
                            type="button"
                            onClick={() => openMeetingPrep(event.title, event.attendees)}
                            className="shrink-0 flex items-center gap-1 text-xs font-semibold text-intelligence-accent bg-intelligence-soft hover:bg-intelligence-soft/70 px-2.5 py-1.5 rounded-lg transition"
                          >
                            <Sparkles className="w-3 h-3" /> Prep Brief
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Obligations & Commitments (5 cols) */}
              <div className="lg:col-span-5 space-y-4">
                <div className="flex items-center justify-between">
                  <h3 className="text-base font-bold flex items-center gap-2">
                    <AlertCircle className="w-4 h-4 text-secondary" />
                    Pending Obligations Due
                  </h3>
                  <Link href="/memory" className="text-xs font-semibold text-action-primary hover:underline">
                    View All
                  </Link>
                </div>

                {loadingBriefing ? (
                  <div className="p-8 text-center rounded-xl border border-hairline bg-surface text-xs text-secondary">
                    Loading commitments…
                  </div>
                ) : !briefing?.obligations || briefing.obligations.length === 0 ? (
                  <div className="p-8 text-center rounded-xl border border-dashed border-hairline bg-surface space-y-2">
                    <CheckCircle2 className="w-8 h-8 text-secondary mx-auto" />
                    <p className="text-xs font-medium text-secondary">All commitments fulfilled! No pending obligations.</p>
                  </div>
                ) : (
                  <div className="space-y-3">
                    {briefing.obligations.map((item) => (
                      <div
                        key={item.id}
                        className="p-4 rounded-xl border border-hairline bg-surface space-y-2 transition"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <p className="text-xs font-medium text-primary">{item.text}</p>
                          {item.overdue ? (
                            <span className="shrink-0 text-[10px] font-bold text-secondary bg-surface-subtle px-2 py-0.5 rounded">
                              Overdue
                            </span>
                          ) : (
                            <span className="shrink-0 text-[10px] font-bold text-secondary bg-surface-subtle px-2 py-0.5 rounded">
                              Due Today
                            </span>
                          )}
                        </div>

                        {item.artifact_id && (
                          <div className="flex items-center gap-1 text-[11px] text-secondary bg-surface-subtle px-2 py-1 rounded">
                            <FileText className="w-3 h-3" />
                            <span>Matched Artifact: {item.artifact_id}</span>
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}

                {/* Key Decisions from Recent Meetings */}
                {briefing?.recent_decisions && briefing.recent_decisions.length > 0 && (
                  <div className="pt-2 space-y-2">
                    <h4 className="text-xs font-bold uppercase tracking-wider text-secondary">Recent Decisions from Minutes</h4>
                    <ul className="space-y-1.5">
                      {briefing.recent_decisions.map((dec, i) => (
                        <li key={i} className="text-xs text-secondary flex items-start gap-1.5">
                          <Check className="w-3.5 h-3.5 text-action-primary shrink-0 mt-0.5" />
                          <span>{dec}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </div>
            </div>
          </div>
        )}

        {/* TAB 2: REMINDERS & FOLLOW-UPS */}
        {activeTab === 'reminders' && (
          <div className="space-y-6">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
              {/* Creator Card (5 cols) */}
              <div className="lg:col-span-5 p-6 rounded-2xl border border-hairline bg-surface space-y-4">
                <div>
                  <h3 className="text-base font-bold flex items-center gap-2">
                    <Bell className="w-4 h-4 text-action-primary" /> Set a Scheduled Reminder
                  </h3>
                  <p className="text-xs text-secondary mt-0.5">
                    Breno will alert you proactively via notification and delivery channels when it's due.
                  </p>
                </div>

                <form onSubmit={handleCreateReminder} className="space-y-3">
                  <div>
                    <label className="text-xs font-semibold text-secondary block mb-1">
                      Reminder Title
                    </label>
                    <input
                      id="input-reminder-title"
                      type="text"
                      placeholder="e.g. Send updated pricing deck to Ahmed"
                      value={reminderTitle}
                      onChange={(e) => setReminderTitle(e.target.value)}
                      className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none focus:border-action-primary"
                      required
                    />
                  </div>

                  <div>
                    <label className="text-xs font-semibold text-secondary block mb-1">
                      Due Date & Time
                    </label>
                    <input
                      id="input-reminder-due"
                      type="datetime-local"
                      value={reminderDue}
                      onChange={(e) => setReminderDue(e.target.value)}
                      className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none focus:border-action-primary"
                    />
                  </div>

                  <div>
                    <label className="text-xs font-semibold text-secondary block mb-1">
                      Optional Context / Note
                    </label>
                    <textarea
                      id="input-reminder-note"
                      placeholder="Add details, file references, or talking points…"
                      rows={3}
                      value={reminderNote}
                      onChange={(e) => setReminderNote(e.target.value)}
                      className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none focus:border-action-primary"
                    />
                  </div>

                  <button
                    id="btn-submit-reminder"
                    type="submit"
                    disabled={creatingReminder}
                    className="w-full bg-action-primary hover:bg-action-primary-hover text-action-primary-text font-semibold text-xs py-2 rounded-xl transition flex items-center justify-center gap-1.5"
                  >
                    <Plus className="w-3.5 h-3.5" />
                    {creatingReminder ? 'Scheduling…' : 'Schedule Reminder'}
                  </button>
                </form>
              </div>

              {/* Reminders List (7 cols) */}
              <div className="lg:col-span-7 space-y-4">
                <div className="flex items-center justify-between">
                  <h3 className="text-base font-bold flex items-center gap-2">
                    <Clock className="w-4 h-4 text-action-primary" />
                    Active Pending Reminders ({reminders.length})
                  </h3>
                  <button
                    type="button"
                    onClick={loadReminders}
                    className="text-xs text-secondary hover:text-primary"
                  >
                    Refresh
                  </button>
                </div>

                {loadingReminders ? (
                  <div className="p-8 text-center rounded-xl border border-hairline bg-surface text-xs text-secondary">
                    Loading reminders…
                  </div>
                ) : reminders.length === 0 ? (
                  <div className="p-8 text-center rounded-xl border border-dashed border-hairline bg-surface space-y-2">
                    <Clock className="w-8 h-8 text-secondary mx-auto" />
                    <p className="text-xs font-medium text-secondary">No scheduled reminders pending.</p>
                  </div>
                ) : (
                  <div className="space-y-3">
                    {reminders.map((r) => (
                      <div
                        key={r.id}
                        className="p-4 rounded-xl border border-hairline bg-surface flex items-start justify-between gap-3 shadow-sm"
                      >
                        <div className="space-y-1">
                          <div className="flex items-center gap-2">
                            <span className="text-[11px] font-bold text-action-primary bg-action-primary/10 px-2 py-0.5 rounded">
                              Due {new Date(r.due_at).toLocaleString()}
                            </span>
                          </div>
                          <h4 className="font-semibold text-sm text-primary">{r.title}</h4>
                          {r.message && r.message !== r.title && (
                            <p className="text-xs text-secondary">{r.message}</p>
                          )}
                        </div>

                        <button
                          type="button"
                          onClick={() => handleCancelReminder(r.id)}
                          className="text-secondary hover:text-primary p-1.5 rounded-lg transition"
                          title="Cancel Reminder"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          </div>
        )}

        {/* TAB 3: ASK BRENO (ORIGINAL CHAT) */}
        {activeTab === 'ask' && (
          <div className="space-y-4">
            <div className="flex items-center justify-between pb-2 border-b border-hairline">
              <span className="text-xs text-secondary">Ground-truth answers with citations</span>
              <SourceToggle value={sources} onChange={setSources} />
            </div>

            <AskFilterBar value={filters} onChange={setFilters} />

            {/* Conversation Flow */}
            <div className="space-y-4 min-h-[350px]">
              {messages.length === 0 ? (
                <div className="text-center py-16 space-y-3">
                  <Sparkles className="w-10 h-10 text-action-primary mx-auto animate-pulse" />
                  <h3 className="font-bold text-lg text-primary">Ask Breno anything</h3>
                  <p className="text-xs text-secondary max-w-sm mx-auto">
                    Query across connected drives, meeting minutes, bookmarks, notes, and commitments.
                  </p>
                </div>
              ) : (
                messages.map((m) => (
                  <div
                    key={m.id}
                    className={`flex flex-col ${m.role === 'user' ? 'items-end' : 'items-start'} space-y-1`}
                  >
                    <div
                      className={`max-w-2xl px-4 py-3 rounded-2xl text-xs leading-relaxed ${
                        m.role === 'user'
                          ? 'bg-action-primary text-action-primary-text font-medium'
                          : 'bg-surface border border-hairline text-primary shadow-sm'
                      }`}
                    >
                      {m.role === 'user' ? (
                        m.content
                      ) : (
                        <>
                          <CitedAnswer content={m.content} evidence={m.evidence} />
                          {!m.streaming && <MemoryContext context={m.context} />}
                          {!m.streaming && m.citations && m.citations.length > 0 && (
                            <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[11px]">
                              {m.citations.map((c, i) => (
                                <Link
                                  key={c.document_id || i}
                                  href={c.url || `/knowledge/${encodeURIComponent(c.document_id)}`}
                                  className="font-semibold text-action-primary hover:underline"
                                >
                                  {c.title || c.document_id}
                                </Link>
                              ))}
                            </div>
                          )}
                        </>
                      )}
                    </div>
                  </div>
                ))
              )}
              <div ref={endRef} />
            </div>

            {/* Input Bar */}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                sendChat(input);
              }}
              className="relative flex items-center"
            >
              <input
                id="input-ask-query"
                ref={inputRef}
                type="text"
                placeholder="Ask about meetings, promises, research, or decisions…"
                value={input}
                onChange={(e) => setInput(e.target.value)}
                className="w-full bg-surface border border-hairline rounded-2xl px-4 py-3 text-xs outline-none focus:border-action-primary pr-12 shadow-sm"
              />
              <button
                id="btn-ask-submit"
                type="submit"
                disabled={asking || !input.trim()}
                className="absolute right-2 bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-action-primary-text p-2 rounded-xl transition"
              >
                <ArrowUp className="w-4 h-4" />
              </button>
            </form>
          </div>
        )}
      </div>

      {/* MODAL: PRE-MEETING CONTEXT DOSSIER */}
      {prepModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm">
          <div className="bg-surface border border-hairline rounded-2xl max-w-xl w-full p-6 space-y-5 shadow-2xl max-h-[85vh] overflow-y-auto">
            <div className="flex items-start justify-between gap-2 border-b border-hairline pb-3">
              <div>
                <span className="text-[10px] uppercase font-bold text-action-primary tracking-wider">
                  Pre-Meeting Dossier
                </span>
                <h3 className="text-lg font-bold text-primary mt-0.5">
                  {prepData?.event_title || 'Meeting Prep'}
                </h3>
              </div>
              <button
                type="button"
                onClick={() => setPrepModalOpen(false)}
                className="text-secondary hover:text-primary text-xs font-bold"
              >
                ✕
              </button>
            </div>

            {prepLoading ? (
              <div className="py-8 text-center text-xs text-secondary">Assembling context and past minutes…</div>
            ) : (
              <div className="space-y-4 text-xs">
                {/* Talking Points */}
                {prepData?.talking_points && prepData.talking_points.length > 0 && (
                  <div className="space-y-1.5 bg-intelligence-soft p-3 rounded-xl border border-hairline">
                    <span className="font-bold text-action-primary">Suggested Focus & Objectives:</span>
                    <ul className="list-disc list-inside space-y-1 text-primary">
                      {prepData.talking_points.map((tp, idx) => (
                        <li key={idx}>{tp}</li>
                      ))}
                    </ul>
                  </div>
                )}

                {/* Open Action Items */}
                {prepData?.open_action_items && prepData.open_action_items.length > 0 && (
                  <div className="space-y-1.5">
                    <span className="font-bold text-primary">Open Action Items to Review:</span>
                    <div className="space-y-1">
                      {prepData.open_action_items.map((ai) => (
                        <div key={ai.id} className="p-2 rounded bg-surface-subtle border text-secondary flex items-center justify-between">
                          <span>{ai.text}</span>
                          {ai.owner && <span className="text-[10px] font-bold text-action-primary bg-action-primary/10 px-1.5 py-0.5 rounded">{ai.owner}</span>}
                        </div>
                      ))}
                    </div>
                  </div>
                )}

                {/* Relevant Past Meetings */}
                {prepData?.relevant_meetings && prepData.relevant_meetings.length > 0 && (
                  <div className="space-y-2">
                    <span className="font-bold text-primary">Past Related Meetings & Decisions:</span>
                    {prepData.relevant_meetings.map((pm) => (
                      <div key={pm.id} className="p-3 rounded-xl border border-hairline space-y-1.5">
                        <div className="flex justify-between items-center">
                          <span className="font-semibold text-primary">{pm.title}</span>
                          <span className="text-[10px] text-secondary">{new Date(pm.created_at).toLocaleDateString()}</span>
                        </div>
                        {pm.summary && <p className="text-secondary text-[11px] line-clamp-2">{pm.summary}</p>}
                        {pm.decisions && pm.decisions.length > 0 && (
                          <div className="text-[11px] text-secondary">
                            <strong>Key Decision:</strong> {pm.decisions[0]}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      {/* MODAL: ADD CALENDAR EVENT */}
      {showEventModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/50 backdrop-blur-sm">
          <div className="bg-surface border border-hairline rounded-2xl max-w-md w-full p-6 space-y-4 shadow-2xl">
            <div className="flex items-center justify-between border-b pb-3">
              <h3 className="font-bold text-sm">Add Calendar Event</h3>
              <button type="button" onClick={() => setShowEventModal(false)} className="text-xs text-secondary">✕</button>
            </div>
            <form onSubmit={handleCreateEvent} className="space-y-3">
              <div>
                <label className="text-xs font-semibold block mb-1">Event Title</label>
                <input
                  type="text"
                  placeholder="e.g. Q3 Architecture Review"
                  value={eventTitle}
                  onChange={(e) => setEventTitle(e.target.value)}
                  className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none"
                  required
                />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <label className="text-xs font-semibold block mb-1">Start Time</label>
                  <input
                    type="datetime-local"
                    value={eventStartTime}
                    onChange={(e) => setEventStartTime(e.target.value)}
                    className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none"
                    required
                  />
                </div>
                <div>
                  <label className="text-xs font-semibold block mb-1">End Time</label>
                  <input
                    type="datetime-local"
                    value={eventEndTime}
                    onChange={(e) => setEventEndTime(e.target.value)}
                    className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none"
                    required
                  />
                </div>
              </div>
              <div>
                <label className="text-xs font-semibold block mb-1">Meeting URL (Optional)</label>
                <input
                  type="url"
                  placeholder="https://zoom.us/j/..."
                  value={eventUrl}
                  onChange={(e) => setEventUrl(e.target.value)}
                  className="w-full bg-surface-subtle border border-hairline rounded-xl px-3 py-2 text-xs outline-none"
                />
              </div>
              <button
                type="submit"
                disabled={creatingEvent}
                className="w-full bg-action-primary hover:bg-action-primary-hover text-action-primary-text font-semibold text-xs py-2 rounded-xl transition"
              >
                {creatingEvent ? 'Saving…' : 'Save Event'}
              </button>
            </form>
          </div>
        </div>
      )}
    </DashboardLayout>
  );
}
