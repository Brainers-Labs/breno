'use client';

import Link from 'next/link';
import React, { useEffect, useRef, useState } from 'react';
import { CircleStop, CloudUpload, Loader2, Mic, Video } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, Card, Field, Notice, PageContainer, PageHeader, inputClass } from '@/components/page/primitives';
import { cn } from '@/lib/utils';

const MAX_MS = 30 * 60 * 1000;
const MAX_BYTES = 200 * 1024 * 1024;

interface Session {
  id: string;
  skill_id?: string;
  status: 'processing' | 'drafted' | 'failed';
  stage?: string;
  error?: string;
}

function fmt(ms: number) {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export default function TeachPage() {
  const [name, setName] = useState('');
  const [notes, setNotes] = useState('');
  const [recording, setRecording] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [file, setFile] = useState<File | null>(null);
  const [session, setSession] = useState<Session | null>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState('');
  const recorder = useRef<MediaRecorder | null>(null);
  const streams = useRef<MediaStream[]>([]);
  const chunks = useRef<Blob[]>([]);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);
  const picker = useRef<HTMLInputElement>(null);

  useEffect(() => () => stopTracks(), []);

  // Poll the drafting session.
  useEffect(() => {
    if (!session || session.status !== 'processing') return;
    const h = setTimeout(async () => {
      const d = await fetch(`/api/skills/teach/${session.id}`).then((r) => r.json()).catch(() => null);
      if (d?.data) setSession(d.data);
    }, 2500);
    return () => clearTimeout(h);
  }, [session]);

  const stopTracks = () => {
    streams.current.forEach((s) => s.getTracks().forEach((t) => t.stop()));
    streams.current = [];
    if (timer.current) clearInterval(timer.current);
  };

  const start = async () => {
    setError('');
    try {
      const screen = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
      streams.current.push(screen);
      let mic: MediaStream | null = null;
      try {
        mic = await navigator.mediaDevices.getUserMedia({ audio: true });
        streams.current.push(mic);
      } catch {
        /* narration is optional */
      }
      // Mix the tab's sound and the microphone into one track.
      const ctx = new AudioContext();
      const dest = ctx.createMediaStreamDestination();
      [screen, mic].forEach((s) => s && s.getAudioTracks().length && ctx.createMediaStreamSource(s).connect(dest));
      const tracks = [...screen.getVideoTracks(), ...dest.stream.getAudioTracks()];
      const mixed = new MediaStream(tracks);
      const mime = ['video/webm;codecs=vp9,opus', 'video/webm;codecs=vp8,opus', 'video/webm'].find((m) => MediaRecorder.isTypeSupported(m)) || '';
      const rec = new MediaRecorder(mixed, mime ? { mimeType: mime } : undefined);
      chunks.current = [];
      rec.ondataavailable = (e) => e.data.size && chunks.current.push(e.data);
      rec.onstop = () => {
        stopTracks();
        ctx.close();
        const blob = new Blob(chunks.current, { type: 'video/webm' });
        setFile(new File([blob], `teach-${Date.now()}.webm`, { type: 'video/webm' }));
        setRecording(false);
      };
      screen.getVideoTracks()[0].addEventListener('ended', () => rec.state !== 'inactive' && rec.stop());
      rec.start(1000);
      recorder.current = rec;
      setRecording(true);
      const began = Date.now();
      setElapsed(0);
      timer.current = setInterval(() => {
        const ms = Date.now() - began;
        setElapsed(ms);
        if (ms >= MAX_MS && rec.state !== 'inactive') rec.stop();
      }, 500);
    } catch (e) {
      stopTracks();
      setError((e as Error).name === 'NotAllowedError' ? 'Screen sharing was cancelled.' : 'This browser can’t record the screen. Upload a recording instead.');
    }
  };

  const submit = async () => {
    if (!file) return;
    if (file.size > MAX_BYTES) return setError('That recording is larger than 200 MB.');
    setUploading(true);
    setError('');
    const form = new FormData();
    form.append('name', name.trim() || 'Taught workflow');
    form.append('notes', notes);
    form.append('file', file);
    const res = await fetch('/api/skills/teach', { method: 'POST', body: form });
    const d = await res.json().catch(() => ({}));
    setUploading(false);
    if (!res.ok) return setError(d.error?.message || 'Couldn’t upload the recording');
    setSession(d.data);
    setFile(null);
  };

  return (
    <DashboardLayout title="Teach Breno" bare>
      <PageContainer width="default">
        <PageHeader
          title="Teach Breno"
          description="Show Breno a workflow once: record your screen and narrate as you go. Breno watches the recording, writes a reusable skill, and hands you the draft. Nothing is saved until you approve it."
        />
        {error && <Notice kind="error" className="mb-4">{error}</Notice>}

        {session ? (
          <Card className="p-6">
            {session.status === 'processing' ? (
              <p className="flex items-center gap-2 text-sm text-primary"><Loader2 size={15} className="animate-spin" /> Breno is watching and drafting{session.stage ? ` — ${session.stage}` : '…'}</p>
            ) : session.status === 'drafted' ? (
              <div>
                <p className="text-sm font-semibold text-primary">✓ Your draft skill is ready</p>
                <p className="mt-1 text-[13px] text-secondary">Edit anything that looks off, approve it, then pick which agents get it.</p>
                <div className="mt-4 flex gap-2">
                  {session.skill_id && <Link href={`/skills/${session.skill_id}`} className="inline-flex h-9 items-center rounded-full bg-action-primary px-4 text-[13px] font-semibold text-action-primary-text hover:bg-action-primary-hover">Review the draft</Link>}
                  <Button variant="secondary" onClick={() => setSession(null)}>Teach another</Button>
                </div>
              </div>
            ) : (
              <div>
                <p className="text-sm font-semibold text-primary">! Drafting failed</p>
                <p className="mt-1 text-[13px] text-secondary">{session.error || 'Something went wrong.'}</p>
                <Button variant="secondary" className="mt-3" onClick={() => setSession(null)}>Try again</Button>
              </div>
            )}
          </Card>
        ) : (
          <>
            <Field label="What are you teaching?" className="mb-5">
              <input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} placeholder="e.g. Refund a customer in Stripe" className={cn(inputClass, 'max-w-[480px]')} />
            </Field>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Card className="flex flex-col p-6">
                <span className="flex h-10 w-10 items-center justify-center rounded-[10px] border border-hairline bg-surface-subtle"><Video size={17} /></span>
                <p className="mt-4 text-base font-semibold text-primary">Record your screen</p>
                <p className="mt-1.5 text-[13px] leading-relaxed text-secondary">Pick a tab, window, or your whole screen, and talk through your steps. Your narration teaches Breno the <em>why</em> behind each click.</p>
                <div className="mt-auto pt-5">
                  {recording ? (
                    <Button className="w-full" variant="inverted" icon={<CircleStop size={15} />} onClick={() => recorder.current?.stop()}>Stop recording · {fmt(elapsed)}</Button>
                  ) : (
                    <Button className="w-full" icon={<Video size={15} />} onClick={start}>Start recording</Button>
                  )}
                  <p className="mt-2 flex items-center gap-1 text-xs text-secondary"><Mic size={11} /> Mic on for narration · up to 30 minutes</p>
                </div>
              </Card>
              <Card className="flex flex-col p-6">
                <span className="flex h-10 w-10 items-center justify-center rounded-[10px] border border-hairline bg-surface-subtle"><CloudUpload size={17} /></span>
                <p className="mt-4 text-base font-semibold text-primary">Upload a recording</p>
                <p className="mt-1.5 text-[13px] leading-relaxed text-secondary">Already have one? Loom exports, QuickTime captures, and screen clips all work.</p>
                <div
                  className="mt-auto pt-5"
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={(e) => { e.preventDefault(); const f = e.dataTransfer.files[0]; if (f) setFile(f); }}
                >
                  <input ref={picker} type="file" hidden accept="video/mp4,video/quicktime,video/webm,audio/*" onChange={(e) => e.target.files?.[0] && setFile(e.target.files[0])} />
                  <Button className="w-full" variant="secondary" icon={<CloudUpload size={15} />} onClick={() => picker.current?.click()}>Browse files</Button>
                  <p className="mt-2 text-xs text-secondary">or drag &amp; drop · MP4, MOV or WebM · up to 200 MB</p>
                </div>
              </Card>
            </div>

            {file && (
              <Card className="mt-4 space-y-3 p-5">
                <p className="text-sm font-semibold text-primary">Ready: {file.name} <span className="font-normal text-secondary">({(file.size / 1024 / 1024).toFixed(1)} MB)</span></p>
                <Field label="Anything to add? (optional)" hint="Rules, exceptions, or what to do differently next time.">
                  <textarea value={notes} onChange={(e) => setNotes(e.target.value)} rows={3} maxLength={4000} className={inputClass} />
                </Field>
                <div className="flex justify-end gap-2">
                  <Button variant="ghost" onClick={() => setFile(null)}>Discard</Button>
                  <Button loading={uploading} onClick={submit}>Send to Breno</Button>
                </div>
              </Card>
            )}

            <div className="mt-6 grid grid-cols-1 gap-3 md:grid-cols-3">
              {[
                ['Record or upload', 'Do the task once, the way you always do it. Talk through your decisions.'],
                ['Breno watches & drafts', 'It turns what you showed into a step-by-step skill your agents can follow.'],
                ['Review and approve', 'Edit anything that looks off, save it, then pick which agents get it.'],
              ].map(([t, d], i) => (
                <div key={t} className="flex gap-3">
                  <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-hairline text-[11px] font-semibold text-primary">{i + 1}</span>
                  <div><p className="text-sm font-semibold text-primary">{t}</p><p className="mt-0.5 text-[13px] text-secondary">{d}</p></div>
                </div>
              ))}
            </div>
            <p className="mt-6 text-xs text-secondary">Your recording is read once to write the skill, then deleted. Only the skill is kept.</p>
          </>
        )}
      </PageContainer>
    </DashboardLayout>
  );
}
