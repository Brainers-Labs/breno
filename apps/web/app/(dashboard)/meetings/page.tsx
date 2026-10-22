'use client';

import React, { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { FileText, Mic, Loader2, CheckCircle2, Circle, AlertCircle, ClipboardList, Gavel, ListChecks, Square, Radio, Video, BarChart3 } from 'lucide-react';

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
  // processing while the recording is transcribed and the minutes are built
  status?: 'processing' | 'ready' | 'failed';
  error?: string;
  held_on?: string;
}

export default function MeetingsPage() {
  const [meetings, setMeetings] = useState<Meeting[]>([]);
  const [selected, setSelected] = useState<Meeting | null>(null);
  const [mode, setMode] = useState<'transcript' | 'audio' | 'record'>('transcript');
  const [title, setTitle] = useState('');
  const [transcript, setTranscript] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [heldOn, setHeldOn] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  // Zoom Cloud Recording sync routes each recording to the workspace that
  // linked its Zoom account (Settings → Workspace → Zoom account ID); this is
  // a status readout of whether this workspace has linked one.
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

  // A new meeting is saved at once and finished in the background (a recording
  // is transcribed first). Follow it until it is ready or has failed.
  const selectedId = selected?.id;
  const selectedStatus = selected?.status;
  useEffect(() => {
    if (!selectedId || selectedStatus !== 'processing') return;
    const t = setInterval(async () => {
      try {
        const res = await fetch(`/api/meetings/${selectedId}`);
        const d = await res.json();
        if (d.data && d.data.status !== 'processing') {
          setSelected((cur) => (cur && cur.id === selectedId ? d.data : cur));
          loadList();
        }
      } catch {
        /* the next tick tries again */
      }
    }, 3000);
    return () => clearInterval(t);
  }, [selectedId, selectedStatus]);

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
        if (heldOn) form.append('held_on', heldOn);
        res = await fetch('/api/meetings', { method: 'POST', body: form });
      } else if (mode === 'record' && recordedBlob) {
        const form = new FormData();
        form.append('file', recordedBlob, 'recording.webm');
        form.append('title', title);
        if (heldOn) form.append('held_on', heldOn);
        res = await fetch('/api/meetings', { method: 'POST', body: form });
      } else {
        res = await fetch('/api/meetings', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ title, transcript, held_on: heldOn || undefined }),
        });
      }
      const d = await res.json();
      if (res.ok && d.data) {
        setSelected(d.data);
        setTitle('');
        setHeldOn('');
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

  const card = 'p-6 bg-surface border border-hairline rounded-2xl';
  const input =
    'w-full bg-surface border border-hairline focus:border-action-primary text-primary px-3 py-2 rounded-xl text-xs outline-none transition';

  return (
    <DashboardLayout title="Meeting Minutes">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-secondary">
        <div>
          <h2 className="text-2xl font-bold text-primary tracking-tight flex items-center gap-2">
            <ClipboardList size={22} /> Meeting Minutes
          </h2>
          <p className="text-sm text-secondary max-w-2xl mt-1">
            Turn a transcript or a recording into a summary, the decisions made, and action items with owners.
          </p>
          {zoomStatus?.linked_to_this_org && (
            <div className="mt-3 inline-flex items-center gap-2 px-3 py-1.5 rounded-lg border border-hairline bg-surface-subtle text-xs font-semibold text-primary">
              <Video size={13} /> Zoom Cloud Recordings sync automatically for this workspace
            </div>
          )}
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-5 gap-8">
          {/* Create + list */}
          <div className="lg:col-span-2 space-y-6">
            <div className={`${card} space-y-4`}>
              <div className="grid grid-cols-3 gap-2 p-1 bg-surface-subtle rounded-xl">
                <button
                  type="button"
                  onClick={() => setMode('transcript')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'transcript' ? 'bg-surface text-action-primary shadow' : 'text-secondary'}`}
                >
                  <FileText size={13} /> Transcript
                </button>
                <button
                  type="button"
                  onClick={() => setMode('audio')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'audio' ? 'bg-surface text-action-primary shadow' : 'text-secondary'}`}
                >
                  <Mic size={13} /> Audio
                </button>
                <button
                  type="button"
                  onClick={() => setMode('record')}
                  className={`flex items-center justify-center gap-1.5 py-1.5 rounded-lg text-xs font-bold transition ${mode === 'record' ? 'bg-surface text-action-primary shadow' : 'text-secondary'}`}
                >
                  <Radio size={13} /> Record
                </button>
              </div>

              {err && (
                <div className="p-2.5 rounded-lg border border-hairline bg-surface-subtle text-xs text-secondary flex items-center gap-2">
                  <AlertCircle size={13} /> <span>{err}</span>
                </div>
              )}

              <form onSubmit={create} className="space-y-3">
                <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Meeting title (optional)" className={input} />
                <label className="block text-[10px] font-bold uppercase tracking-wider text-secondary">
                  Day it took place (optional)
                  <input
                    type="date"
                    value={heldOn}
                    max={new Date().toISOString().slice(0, 10)}
                    onChange={(e) => setHeldOn(e.target.value)}
                    className={`${input} mt-1 normal-case tracking-normal font-normal`}
                  />
                </label>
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
                      className="text-xs text-secondary"
                    />
                    <p className="text-[10px] text-secondary mt-1">Audio is transcribed, then summarized. Requires transcription to be configured.</p>
                  </div>
                ) : (
                  <div className="flex flex-col items-center gap-3 py-4">
                    {recording ? (
                      <button
                        type="button"
                        onClick={stopRecording}
                        className="flex items-center gap-2 px-5 py-3 rounded-full bg-action-primary text-action-primary-text font-bold text-sm animate-pulse"
                      >
                        <Square size={14} /> Stop &middot; {formatSeconds(recordSeconds)}
                      </button>
                    ) : (
                      <button
                        type="button"
                        onClick={startRecording}
                        className="flex items-center gap-2 px-5 py-3 rounded-full border-2 border-action-primary text-action-primary font-bold text-sm hover:bg-action-primary/10 transition"
                      >
                        <Mic size={14} /> {recordedBlob ? 'Record again' : 'Start recording'}
                      </button>
                    )}
                    {recordedBlob && !recording && (
                      <audio controls src={URL.createObjectURL(recordedBlob)} className="w-full h-9" />
                    )}
                    <p className="text-[10px] text-secondary text-center">
                      Records straight from this device&rsquo;s microphone — for a physical, in-room meeting. Requires transcription to be configured.
                    </p>
                  </div>
                )}
                <button
                  type="submit"
                  disabled={busy || recording}
                  className="w-full py-2.5 bg-brand-forest text-inverted font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
                >
                  {busy ? <Loader2 size={14} className="animate-spin" /> : <ClipboardList size={14} />}
                  {busy ? 'Saving…' : 'Generate minutes'}
                </button>
              </form>
            </div>

            <div className={`${card} space-y-2`}>
              <div className="text-sm font-bold text-primary">Recent meetings</div>
              {meetings.length === 0 ? (
                <p className="text-xs text-secondary">No meetings yet.</p>
              ) : (
                meetings.map((m) => (
                  <button
                    key={m.id}
                    onClick={() => openMeeting(m.id)}
                    className={`w-full text-left p-3 rounded-xl border transition ${selected?.id === m.id ? 'border-action-primary/40 bg-action-primary/5' : 'border-hairline hover:bg-surface-subtle'}`}
                  >
                    <div className="font-bold text-xs text-primary truncate">{m.title}</div>
                    <div className="text-[10px] text-secondary mt-0.5">
                      {m.status === 'processing' && 'Processing · '}
                      {m.status === 'failed' && 'Failed · '}
                      {m.held_on ? new Date(`${m.held_on}T12:00:00`).toLocaleDateString() : new Date(m.created_at).toLocaleDateString()}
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
              <div className={`${card} text-center text-sm text-secondary py-16`}>
                Select or create a meeting to see its minutes.
              </div>
            ) : (
              <div className={`${card} space-y-6`}>
                <div>
                  <h3 className="text-lg font-bold text-primary">{selected.title}</h3>
                  <p className="text-[11px] text-secondary">
                    {selected.held_on ? `Held on ${new Date(`${selected.held_on}T12:00:00`).toLocaleDateString()}` : new Date(selected.created_at).toLocaleString()}
                  </p>
                  {selected.status !== 'processing' && selected.status !== 'failed' && (
                    <Link
                      href={`/meetings/${selected.id}/analysis`}
                      className="mt-3 inline-flex items-center gap-1.5 px-3 py-2 rounded-xl border border-hairline text-xs font-bold text-primary hover:bg-surface-subtle transition"
                    >
                      <BarChart3 size={13} /> Open the analysis
                    </Link>
                  )}
                </div>

                {selected.status === 'processing' && (
                  <div className="p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-primary flex items-center gap-2">
                    <Loader2 size={13} className="animate-spin" /> Transcribing and writing the minutes. This page updates when it is done.
                  </div>
                )}
                {selected.error && (
                  <div className="p-3 rounded-lg border border-hairline bg-surface-subtle text-xs text-primary flex items-center gap-2">
                    <AlertCircle size={13} /> <span>{selected.error}</span>
                  </div>
                )}

                {selected.summary && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-secondary mb-1">Summary</div>
                    <p className="text-sm leading-relaxed">{selected.summary}</p>
                  </div>
                )}

                {selected.decisions?.length > 0 && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-secondary mb-2 flex items-center gap-1.5">
                      <Gavel size={12} /> Decisions
                    </div>
                    <ul className="space-y-1.5">
                      {selected.decisions.map((d, i) => (
                        <li key={i} className="text-sm flex gap-2">
                          <span className="text-action-primary">•</span>
                          <span>{d}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {selected.action_items && selected.action_items.length > 0 && (
                  <div>
                    <div className="text-[10px] uppercase font-bold tracking-wider text-secondary mb-2 flex items-center gap-1.5">
                      <ListChecks size={12} /> Action items
                    </div>
                    <div className="space-y-1.5">
                      {selected.action_items.map((a) => (
                        <button
                          key={a.id}
                          onClick={() => toggleItem(a)}
                          className="w-full flex items-start gap-2 text-left p-2 rounded-lg hover:bg-surface-subtle transition"
                        >
                          {a.status === 'done' ? (
                            <CheckCircle2 size={15} className="text-action-primary flex-shrink-0 mt-0.5" />
                          ) : (
                            <Circle size={15} className="text-secondary flex-shrink-0 mt-0.5" />
                          )}
                          <span className={`text-sm ${a.status === 'done' ? 'line-through text-secondary' : ''}`}>
                            {a.text}
                            {a.owner && <span className="text-[11px] text-action-primary font-semibold ml-1.5">@{a.owner}</span>}
                          </span>
                        </button>
                      ))}
                    </div>
                  </div>
                )}

                {selected.transcript && (
                  <details className="text-xs">
                    <summary className="cursor-pointer text-secondary font-semibold">Transcript</summary>
                    <pre className="mt-2 whitespace-pre-wrap font-mono text-[11px] text-secondary leading-relaxed max-h-72 overflow-y-auto">{selected.transcript}</pre>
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
