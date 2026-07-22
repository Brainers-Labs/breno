'use client';

import React, { useEffect, useRef, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { FileText, Mic, Loader2, CheckCircle2, Circle, AlertCircle, ClipboardList, Gavel, ListChecks, Square, Radio, Video } from 'lucide-react';

interface ActionItem {
  id: string;
  text: string;
  owner?: string;
  status: string;
}
interface Meeting {
  id: string;
  title: string;
  summary: string;
  decisions: string[];
  action_items?: ActionItem[];
  open_items?: number;
  transcript?: string;
  created_at: string;
}

export default function MeetingsPage() {
  const [meetings, setMeetings] = useState<Meeting[]>([]);
  const [selected, setSelected] = useState<Meeting | null>(null);
  const [mode, setMode] = useState<'transcript' | 'audio' | 'record'>('transcript');
  const [title, setTitle] = useState('');
  const [transcript, setTranscript] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  // Zoom Cloud Recording sync is a single-tenant, founder-configured
  // integration (one ZOOM_MEETING_ORG_ID for the whole deployment) — not a
  // per-user "connect your account" flow, so this is a status readout, not
  // a settings toggle.
  const [zoomStatus, setZoomStatus] = useState<{ configured: boolean; linked_to_this_org: boolean } | null>(null);
  useEffect(() => {
    fetch('/api/meetings/zoom-status')
      .then((r) => r.json())
      .then((d) => d.data && setZoomStatus(d.data))
      .catch(() => {});
  }, []);

  // Record mode — captures the room's mic directly, so a physical meeting
  // needs no separate recorder app before it can become minutes.
  const [recording, setRecording] = useState(false);
  const [recordedBlob, setRecordedBlob] = useState<Blob | null>(null);
  const [recordSeconds, setRecordSeconds] = useState(0);
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const chunksRef = useRef<BlobPart[]>([]);
  const streamRef = useRef<MediaStream | null>(null);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current) clearInterval(timerRef.current);
      streamRef.current?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  const startRecording = async () => {
    setErr('');
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      streamRef.current = stream;
      const mimeType = MediaRecorder.isTypeSupported('audio/webm') ? 'audio/webm' : '';
      const recorder = mimeType ? new MediaRecorder(stream, { mimeType }) : new MediaRecorder(stream);
      chunksRef.current = [];
      recorder.ondataavailable = (e) => {
        if (e.data.size > 0) chunksRef.current.push(e.data);
      };
      recorder.onstop = () => {
        setRecordedBlob(new Blob(chunksRef.current, { type: recorder.mimeType || 'audio/webm' }));
        streamRef.current?.getTracks().forEach((t) => t.stop());
        streamRef.current = null;
      };
      mediaRecorderRef.current = recorder;
      setRecordedBlob(null);
      setRecordSeconds(0);
      recorder.start();
      setRecording(true);
      timerRef.current = setInterval(() => setRecordSeconds((s) => s + 1), 1000);
    } catch {
      setErr('Microphone access was denied or is unavailable.');
    }
  };

  const stopRecording = () => {
    mediaRecorderRef.current?.stop();
    setRecording(false);
    if (timerRef.current) {
      clearInterval(timerRef.current);
      timerRef.current = null;
    }
  };

  const formatSeconds = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

  const loadList = () =>
    fetch('/api/meetings')
      .then((r) => r.json())
      .then((d) => d.data?.meetings && setMeetings(d.data.meetings))
      .catch(() => {});
  useEffect(() => {
    loadList();
  }, []);

  const openMeeting = async (id: string) => {
    const res = await fetch(`/api/meetings/${id}`);
    const d = await res.json();
    if (d.data) setSelected(d.data);
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr('');
    if (mode === 'transcript' && !transcript.trim()) {
      setErr('Paste a transcript first.');
      return;
    }
    if (mode === 'audio' && !file) {
      setErr('Choose an audio file.');
      return;
    }
    if (mode === 'record' && !recordedBlob) {
      setErr('Record something first.');
      return;
    }
    setBusy(true);
    try {
      let res: Response;
      if (mode === 'audio' && file) {
        const form = new FormData();
        form.append('file', file);
        form.append('title', title);
        res = await fetch('/api/meetings', { method: 'POST', body: form });
      } else if (mode === 'record' && recordedBlob) {
        const form = new FormData();
        form.append('file', recordedBlob, 'recording.webm');
        form.append('title', title);
        res = await fetch('/api/meetings', { method: 'POST', body: form });
      } else {
        res = await fetch('/api/meetings', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ title, transcript }),
        });
      }
      const d = await res.json();
      if (res.ok && d.data) {
        setSelected(d.data);
        setTitle('');
        setTranscript('');
        setFile(null);
        setRecordedBlob(null);
        setRecordSeconds(0);
        loadList();
      } else {
        setErr(d.error?.message || 'Could not create the meeting.');
      }
    } catch {
      setErr('Network error.');
    } finally {
      setBusy(false);
    }
  };

  const toggleItem = async (item: ActionItem) => {
    if (!selected) return;
    const next = item.status === 'done' ? 'open' : 'done';
    await fetch(`/api/meetings/${selected.id}/action-items/${item.id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status: next }),
    });
    setSelected({
      ...selected,
      action_items: selected.action_items?.map((a) => (a.id === item.id ? { ...a, status: next } : a)),
    });
    loadList();
  };

  const card = 'p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl';
  const input =
    'w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition';

  return (
    <DashboardLayout title="Meeting Minutes">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-slate-300">
        <div>
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight flex items-center gap-2">
            <ClipboardList size={22} /> Meeting Minutes
          </h2>
          <p className="text-sm text-slate-500 max-w-2xl mt-1">
            Turn a transcript or a recording into a summary, the decisions made, and action items with owners.
          </p>
          {zoomStatus?.linked_to_this_org && (
            <div className="mt-3 inline-flex items-center gap-2 px-3 py-1.5 rounded-lg border border-emerald-500/30 bg-emerald-500/5 text-xs font-semibold text-emerald-600 dark:text-emerald-400">
              <Video size={13} /> Zoom Cloud Recordings sync automatically for this workspace
            </div>
          )}
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-5 gap-8">
          {/* Create + list */}
          <div className="lg:col-span-2 space-y-6">
            <div className={`${card} space-y-4`}>
              <div className="grid grid-cols-3 gap-2 p-1 bg-slate-100 dark:bg-slate-950 rounded-xl">
                <button
                  type="button"
                  onClick={() => setMode('transcript')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'transcript' ? 'bg-white dark:bg-slate-800 text-indigo-500 shadow' : 'text-slate-500'}`}
                >
                  <FileText size={13} /> Transcript
                </button>
                <button
                  type="button"
                  onClick={() => setMode('audio')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'audio' ? 'bg-white dark:bg-slate-800 text-indigo-500 shadow' : 'text-slate-500'}`}
                >
                  <Mic size={13} /> Audio
                </button>
                <button
                  type="button"
                  onClick={() => setMode('record')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'record' ? 'bg-white dark:bg-slate-800 text-indigo-500 shadow' : 'text-slate-500'}`}
                >
                  <Radio size={13} /> Record
                </button>
              </div>

              {err && (
                <div className="p-2.5 rounded-lg border border-rose-500/30 bg-rose-500/10 text-xs text-rose-500 flex items-center gap-2">
                  <AlertCircle size={13} /> <span>{err}</span>
                </div>
              )}

              <form onSubmit={create} className="space-y-3">
                <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Meeting title (optional)" className={input} />
                {mode === 'transcript' ? (
                  <textarea
                    value={transcript}
                    onChange={(e) => setTranscript(e.target.value)}
                    placeholder="Paste the meeting transcript here…"
                    rows={8}
                    className={`${input} resize-y font-mono leading-relaxed`}
                  />
                ) : mode === 'audio' ? (
                  <div>
                    <input
                      type="file"
                      accept="audio/*"
                      onChange={(e) => setFile(e.target.files?.[0] || null)}
                      className="text-xs text-slate-500"
                    />
                    <p className="text-[10px] text-slate-400 mt-1">Audio is transcribed, then summarized. Requires transcription to be configured.</p>
                  </div>
                ) : (
                  <div className="flex flex-col items-center gap-3 py-4">
                    {recording ? (
                      <button
                        type="button"
                        onClick={stopRecording}
                        className="flex items-center gap-2 px-5 py-3 rounded-full bg-rose-500 text-white font-bold text-sm animate-pulse"
                      >
                        <Square size={14} /> Stop &middot; {formatSeconds(recordSeconds)}
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={startRecording}
                        className="flex items-center gap-2 px-5 py-3 rounded-full border-2 border-indigo-500 text-indigo-500 font-bold text-sm hover:bg-indigo-500/10 transition"
                      >
                        <Mic size={14} /> {recordedBlob ? 'Record again' : 'Start recording'}
                      </button>
                    )}
                    {recordedBlob && !recording && (
                      <audio controls src={URL.createObjectURL(recordedBlob)} className="w-full h-9" />
                    )}
                    <p className="text-[10px] text-slate-400 text-center">
                      Records straight from this device&rsquo;s microphone — for a physical, in-room meeting. Requires transcription to be configured.
                    </p>
                  </div>
                )}
                <button
                  type="submit"
                  disabled={busy || recording}
                  className="w-full py-2.5 bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-900 font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
                >
                  {busy ? <Loader2 size={14} className="animate-spin" /> : <ClipboardList size={14} />}
                  {busy ? 'Generating minutes…' : 'Generate minutes'}
                </button>
              </form>
            </div>

            <div className={`${card} space-y-2`}>
              <div className="text-sm font-bold text-slate-800 dark:text-slate-200">Recent meetings</div>
              {meetings.length === 0 ? (
                <p className="text-xs text-slate-400">No meetings yet.</p>
              ) : (
                meetings.map((m) => (
                  <button
                    key={m.id}
                    onClick={() => openMeeting(m.id)}
                    className={`w-full text-left p-3 rounded-xl border transition ${selected?.id === m.id ? 'border-indigo-500/40 bg-indigo-500/5' : 'border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/40'}`}
                  >
                    <div className="font-bold text-xs text-slate-700 dark:text-slate-200 truncate">{m.title}</div>
                    <div className="text-[10px] text-slate-400 mt-0.5">
                      {new Date(m.created_at).toLocaleDateString()}
                      {typeof m.open_items === 'number' && m.open_items > 0 && ` · ${m.open_items} open`}
                    </div>
                  </button>
                ))
              )}
            </div>
          </div>

          {/* Detail */}
          <div className="lg:col-span-3">
            {!selected ? (
              <div className={`${card} text-center text-sm text-slate-400 py-16`}>
                Select or create a meeting to see its minutes.
              </div>
            ) : (
              <div className={`${card} space-y-6`}>
                <div>
                  <h3 className="text-lg font-bold text-slate-800 dark:text-slate-200">{selected.title}</h3>
                  <p className="text-[11px] text-slate-400">{new Date(selected.created_at).toLocaleString()}</p>
                </div>

                {selected.summary && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-slate-400 mb-1">Summary</div>
                    <p className="text-sm leading-relaxed">{selected.summary}</p>
                  </div>
                )}

                {selected.decisions?.length > 0 && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-slate-400 mb-2 flex items-center gap-1.5">
                      <Gavel size={12} /> Decisions
                    </div>
                    <ul className="space-y-1.5">
                      {selected.decisions.map((d, i) => (
                        <li key={i} className="text-sm flex gap-2">
                          <span className="text-indigo-400">•</span>
                          <span>{d}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {selected.action_items && selected.action_items.length > 0 && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-slate-400 mb-2 flex items-center gap-1.5">
                      <ListChecks size={12} /> Action items
                    </div>
                    <div className="space-y-1.5">
                      {selected.action_items.map((a) => (
                        <button
                          key={a.id}
                          onClick={() => toggleItem(a)}
                          className="w-full flex items-start gap-2 text-left p-2 rounded-lg hover:bg-slate-50 dark:hover:bg-slate-800/40 transition"
                        >
                          {a.status === 'done' ? (
                            <CheckCircle2 size={15} className="text-emerald-500 flex-shrink-0 mt-0.5" />
                          ) : (
                            <Circle size={15} className="text-slate-300 dark:text-slate-600 flex-shrink-0 mt-0.5" />
                          )}
                          <span className={`text-sm ${a.status === 'done' ? 'line-through text-slate-400' : ''}`}>
                            {a.text}
                            {a.owner && <span className="text-[11px] text-indigo-400 font-semibold ml-1.5">@{a.owner}</span>}
                          </span>
                        </button>
                      ))}
                    </div>
                  </div>
                )}

                {selected.transcript && (
                  <details className="text-xs">
                    <summary className="cursor-pointer text-slate-400 font-semibold">Transcript</summary>
                    <pre className="mt-2 whitespace-pre-wrap font-mono text-[11px] text-slate-500 leading-relaxed max-h-72 overflow-y-auto">{selected.transcript}</pre>
                  </details>
                )}
              </div>
            )}
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}
