'use client';

import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { ArrowLeft, Camera, ImagePlus, Link2, Loader2, Mic, RotateCcw, Square } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Field, Notice, PageContainer, PageHeader, PillTabs, inputClass,
} from '@/components/page/primitives';
import { cn } from '@/lib/utils';

type Mode = 'voice' | 'photo';
type Msg = { kind: 'success' | 'error' | 'info'; text: React.ReactNode } | null;

// Server limits: /voice/transcribe takes up to 25 MiB, /photo/describe 15 MiB.
const MAX_RECORDING_SECONDS = 20 * 60;
const MAX_PHOTO_BYTES = 15 * 1024 * 1024;
const PHOTO_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

// Containers in order of how widely the transcription providers accept them.
const RECORDING_TYPES: { mime: string; ext: string }[] = [
  { mime: 'audio/mp4', ext: 'm4a' },
  { mime: 'audio/ogg;codecs=opus', ext: 'ogg' },
  { mime: 'audio/webm;codecs=opus', ext: 'webm' },
  { mime: 'audio/webm', ext: 'webm' },
];

const fmt = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

async function readEnvelope(res: Response) {
  const body = await res.json().catch(() => ({}));
  if (!res.ok || body?.success === false) {
    throw new Error(body?.error?.message || body?.message || `Request failed (${res.status})`);
  }
  return body?.data ?? body;
}

/** Saves edited text as a Markdown note through the normal upload path. */
async function saveNote(title: string, text: string): Promise<{ id: string; duplicate: boolean }> {
  const t = title.trim() || 'Untitled note';
  // The title stays intact in the note's heading; only the file name is
  // kept to characters every file system accepts.
  const fileName = `${t.replace(/[\\/:*?"<>|\u0000-\u001f]+/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 120) || 'Note'}.md`;
  const blob = new Blob([`# ${t}\n\n${text.trim()}\n`], { type: 'text/markdown' });
  const form = new FormData();
  form.append('file', new File([blob], fileName, { type: 'text/markdown' }));
  const data = await readEnvelope(await fetch('/api/documents/upload', { method: 'POST', body: form }));
  return { id: data?.id, duplicate: Boolean(data?.duplicate) };
}

function defaultTitle(kind: 'Voice note' | 'Photo') {
  const d = new Date();
  return `${kind} ${d.toLocaleDateString()} ${d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`;
}

/* -------------------------------------------------------------- editor */

function ReviewAndSave({
  title, setTitle, text, setText, label, onDiscard, onSaved,
}: {
  title: string;
  setTitle: (v: string) => void;
  text: string;
  setText: (v: string) => void;
  label: string;
  onDiscard: () => void;
  onSaved: (id: string, duplicate: boolean) => void;
}) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      const r = await saveNote(title, text);
      onSaved(r.id, r.duplicate);
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Couldn’t save this to your knowledge');
    } finally {
      setSaving(false);
    }
  };
  return (
    <Card className="mt-4 p-5">
      <div className="space-y-4">
        <Field label="Title">
          <input value={title} onChange={(e) => setTitle(e.target.value)} className={inputClass} />
        </Field>
        <Field label={label} hint="Check and correct the text before saving — this is what Breno will remember and cite.">
          <textarea value={text} onChange={(e) => setText(e.target.value)} rows={10} className={inputClass} />
        </Field>
        {error && <Notice kind="error">{error}</Notice>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" onClick={onDiscard} disabled={saving}>Discard</Button>
          <Button onClick={save} loading={saving} disabled={!text.trim()}>Save to knowledge</Button>
        </div>
      </div>
    </Card>
  );
}

function SavedNotice({ id, duplicate, onAnother, another }: { id: string; duplicate: boolean; onAnother: () => void; another: string }) {
  return (
    <div className="mt-4 space-y-3">
      <Notice kind="success">
        {duplicate ? 'This was already in your knowledge.' : 'Saved. Breno is reading it now.'}{' '}
        {id && <Link href={`/knowledge/${id}`} className="font-semibold underline">Open item</Link>}
      </Notice>
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" icon={<RotateCcw size={14} />} onClick={onAnother}>{another}</Button>
        <Link href="/knowledge" className="inline-flex h-9 items-center rounded-full px-4 text-[13px] font-semibold text-primary hover:bg-surface-subtle">Back to Knowledge</Link>
      </div>
    </div>
  );
}

/* --------------------------------------------------------------- voice */

type VoiceState = 'idle' | 'recording' | 'transcribing' | 'review' | 'saved';

function VoiceCapture() {
  const [state, setState] = useState<VoiceState>('idle');
  const [seconds, setSeconds] = useState(0);
  const [msg, setMsg] = useState<Msg>(null);
  const [title, setTitle] = useState('');
  const [text, setText] = useState('');
  const [saved, setSaved] = useState<{ id: string; duplicate: boolean } | null>(null);
  const recorder = useRef<MediaRecorder | null>(null);
  const chunks = useRef<Blob[]>([]);
  const stream = useRef<MediaStream | null>(null);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);
  const format = useRef(RECORDING_TYPES[RECORDING_TYPES.length - 1]);

  const supported = typeof window !== 'undefined' && typeof window.MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia;

  const stopTracks = () => {
    stream.current?.getTracks().forEach((t) => t.stop());
    stream.current = null;
    if (timer.current) clearInterval(timer.current);
    timer.current = null;
  };
  useEffect(() => () => {
    if (recorder.current?.state === 'recording') recorder.current.stop();
    stopTracks();
  }, []);

  const transcribe = useCallback(async (blob: Blob) => {
    setState('transcribing');
    try {
      const form = new FormData();
      form.append('file', new File([blob], `voice-note.${format.current.ext}`, { type: format.current.mime.split(';')[0] }));
      const data = await readEnvelope(await fetch('/api/voice/transcribe', { method: 'POST', body: form }));
      const t = String(data?.text ?? '').trim();
      if (!t) {
        setMsg({ kind: 'error', text: 'No speech was recognised in that recording. Try again a little closer to the microphone.' });
        setState('idle');
        return;
      }
      setText(t);
      setTitle(defaultTitle('Voice note'));
      setState('review');
      window.dispatchEvent(new Event('breno:wallet-changed'));
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Couldn’t transcribe the recording' });
      setState('idle');
    }
  }, []);

  const start = async () => {
    setMsg(null);
    try {
      const s = await navigator.mediaDevices.getUserMedia({ audio: true });
      stream.current = s;
      format.current = RECORDING_TYPES.find((f) => MediaRecorder.isTypeSupported(f.mime)) ?? RECORDING_TYPES[RECORDING_TYPES.length - 1];
      const rec = new MediaRecorder(s, MediaRecorder.isTypeSupported(format.current.mime) ? { mimeType: format.current.mime } : undefined);
      chunks.current = [];
      rec.ondataavailable = (e) => { if (e.data.size > 0) chunks.current.push(e.data); };
      rec.onstop = () => {
        stopTracks();
        const blob = new Blob(chunks.current, { type: format.current.mime.split(';')[0] });
        if (blob.size === 0) {
          setMsg({ kind: 'error', text: 'The recording was empty.' });
          setState('idle');
          return;
        }
        void transcribe(blob);
      };
      recorder.current = rec;
      rec.start(1000);
      setSeconds(0);
      setState('recording');
      timer.current = setInterval(() => {
        setSeconds((n) => {
          if (n + 1 >= MAX_RECORDING_SECONDS && recorder.current?.state === 'recording') recorder.current.stop();
          return n + 1;
        });
      }, 1000);
    } catch {
      stopTracks();
      setMsg({ kind: 'error', text: 'Microphone access was blocked. Allow it in your browser’s site settings and try again.' });
    }
  };

  const stop = () => {
    if (recorder.current?.state === 'recording') recorder.current.stop();
  };

  const reset = () => {
    setState('idle');
    setSeconds(0);
    setText('');
    setTitle('');
    setSaved(null);
    setMsg(null);
  };

  if (!supported) {
    return <Notice kind="error">This browser can’t record audio. Try a recent version of Chrome, Edge, Firefox or Safari, or upload an audio file from the Knowledge page.</Notice>;
  }

  return (
    <>
      {state !== 'review' && state !== 'saved' && (
        <Card className="flex flex-col items-center px-6 py-10 text-center">
          <button
            type="button"
            onClick={state === 'recording' ? stop : start}
            disabled={state === 'transcribing'}
            aria-label={state === 'recording' ? 'Stop recording' : 'Start recording'}
            className={cn(
              'flex h-20 w-20 items-center justify-center rounded-full transition disabled:cursor-not-allowed disabled:opacity-50',
              state === 'recording'
                ? 'bg-primary text-canvas hover:opacity-90'
                : 'bg-action-primary text-action-primary-text shadow-action-glow hover:bg-action-primary-hover',
            )}
          >
            {state === 'recording' ? <Square size={24} fill="currentColor" /> : state === 'transcribing' ? <Loader2 size={26} className="animate-spin" /> : <Mic size={28} />}
          </button>
          <p className="mt-4 font-mono text-2xl tabular-nums text-primary" aria-live="polite">{fmt(seconds)}</p>
          <p className="mt-1.5 flex items-center gap-1.5 text-[13px] text-secondary" role="status">
            {state === 'recording' && <><span className="h-2 w-2 animate-pulse rounded-full bg-action-primary" aria-hidden /> Recording — press stop when you’re done</>}
            {state === 'transcribing' && <><Loader2 size={13} className="animate-spin" /> Transcribing…</>}
            {state === 'idle' && <>Press the microphone to start. Up to {MAX_RECORDING_SECONDS / 60} minutes.</>}
          </p>
        </Card>
      )}
      {msg && <Notice kind={msg.kind} className="mt-4">{msg.text}</Notice>}
      {state === 'review' && (
        <ReviewAndSave
          title={title} setTitle={setTitle} text={text} setText={setText} label="Transcript"
          onDiscard={reset}
          onSaved={(id, duplicate) => { setSaved({ id, duplicate }); setState('saved'); }}
        />
      )}
      {state === 'saved' && saved && <SavedNotice {...saved} onAnother={reset} another="Record another" />}
    </>
  );
}

/* --------------------------------------------------------------- photo */

type PhotoState = 'idle' | 'reading' | 'review' | 'saved';

function PhotoCapture() {
  const [state, setState] = useState<PhotoState>('idle');
  const [preview, setPreview] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [title, setTitle] = useState('');
  const [text, setText] = useState('');
  const [saved, setSaved] = useState<{ id: string; duplicate: boolean } | null>(null);
  const camera = useRef<HTMLInputElement>(null);
  const picker = useRef<HTMLInputElement>(null);

  useEffect(() => () => { if (preview) URL.revokeObjectURL(preview); }, [preview]);

  const read = async (file: File | undefined) => {
    if (!file) return;
    setMsg(null);
    if (!PHOTO_TYPES.includes(file.type)) {
      setMsg({ kind: 'error', text: 'Use a PNG, JPEG or WEBP photo. (iPhone HEIC photos: set Camera → Formats → Most Compatible, or export as JPEG.)' });
      return;
    }
    if (file.size > MAX_PHOTO_BYTES) {
      setMsg({ kind: 'error', text: `That photo is ${(file.size / 1024 / 1024).toFixed(1)} MB — the limit is 15 MB.` });
      return;
    }
    if (preview) URL.revokeObjectURL(preview);
    setPreview(URL.createObjectURL(file));
    setState('reading');
    try {
      const form = new FormData();
      form.append('file', file);
      const data = await readEnvelope(await fetch('/api/photo/describe', { method: 'POST', body: form }));
      const t = String(data?.text ?? '').trim();
      if (!t) throw new Error('No text or detail could be read from that photo.');
      setText(t);
      setTitle(defaultTitle('Photo'));
      setState('review');
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Couldn’t read the photo' });
      setState('idle');
    }
  };

  const reset = () => {
    if (preview) URL.revokeObjectURL(preview);
    setPreview(null);
    setState('idle');
    setText('');
    setTitle('');
    setSaved(null);
    setMsg(null);
  };

  return (
    <>
      <input ref={camera} type="file" accept={PHOTO_TYPES.join(',')} capture="environment" hidden onChange={(e) => { void read(e.target.files?.[0]); e.target.value = ''; }} />
      <input ref={picker} type="file" accept={PHOTO_TYPES.join(',')} hidden onChange={(e) => { void read(e.target.files?.[0]); e.target.value = ''; }} />
      {state !== 'saved' && (
        <Card className="flex flex-col items-center px-6 py-10 text-center">
          {preview ? (
            <img src={preview} alt="Selected photo" className="max-h-72 rounded-[12px] border border-hairline object-contain" />
          ) : (
            <span className="flex h-14 w-14 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary"><Camera size={22} /></span>
          )}
          {state === 'reading' ? (
            <p className="mt-4 flex items-center gap-1.5 text-[13px] text-secondary" role="status"><Loader2 size={13} className="animate-spin" /> Reading the photo…</p>
          ) : state === 'idle' ? (
            <>
              <p className="mt-4 max-w-[420px] text-[13px] leading-relaxed text-secondary">Photograph a whiteboard, a page or a label. Breno reads the text and detail so you can check it before saving. PNG, JPEG or WEBP, up to 15 MB.</p>
              <div className="mt-5 flex flex-wrap justify-center gap-2">
                <Button icon={<Camera size={14} />} onClick={() => camera.current?.click()}>Take photo</Button>
                <Button variant="secondary" icon={<ImagePlus size={14} />} onClick={() => picker.current?.click()}>Choose photo</Button>
              </div>
            </>
          ) : null}
        </Card>
      )}
      {msg && <Notice kind={msg.kind} className="mt-4">{msg.text}</Notice>}
      {state === 'review' && (
        <ReviewAndSave
          title={title} setTitle={setTitle} text={text} setText={setText} label="What Breno read"
          onDiscard={reset}
          onSaved={(id, duplicate) => { setSaved({ id, duplicate }); setState('saved'); }}
        />
      )}
      {state === 'saved' && saved && <SavedNotice {...saved} onAnother={reset} another="Add another photo" />}
    </>
  );
}

/* ---------------------------------------------------------------- page */

const COPY: Record<Mode, { title: string; description: string }> = {
  voice: { title: 'Record voice', description: 'Say it once — Breno transcribes it, you check the words, and it joins your knowledge.' },
  photo: { title: 'Add a photo', description: 'Turn a whiteboard, page or label into searchable knowledge you can check before saving.' },
};

function CaptureInner() {
  const params = useSearchParams();
  const router = useRouter();
  const raw = params.get('mode');

  // Link capture has its own page; keep old ?mode=links URLs working.
  useEffect(() => {
    if (raw === 'links' || raw === 'link') router.replace('/knowledge/capture/links');
  }, [raw, router]);

  const mode: Mode = raw === 'photo' ? 'photo' : 'voice';
  const setMode = (m: Mode) => router.replace(`/knowledge/capture?mode=${m}`);

  return (
    <PageContainer width="form">
      <Link href="/knowledge" className="mb-4 inline-flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary">
        <ArrowLeft size={13} /> Knowledge
      </Link>
      <PageHeader
        title={COPY[mode].title}
        description={COPY[mode].description}
        actions={
          <PillTabs<Mode>
            framed
            value={mode}
            onChange={setMode}
            items={[
              { value: 'voice', label: 'Voice', icon: <Mic size={13} /> },
              { value: 'photo', label: 'Photo', icon: <Camera size={13} /> },
            ]}
          />
        }
      />
      {/* Remount per mode so a half-finished recording never leaks across. */}
      {mode === 'voice' ? <VoiceCapture key="voice" /> : <PhotoCapture key="photo" />}
      <p className="mt-6 text-xs text-secondary">
        Saving a link instead? <Link href="/knowledge/capture/links" className="inline-flex items-center gap-1 font-semibold text-primary hover:underline"><Link2 size={12} /> Add links</Link>
      </p>
    </PageContainer>
  );
}

export default function KnowledgeCapturePage() {
  return (
    <DashboardLayout title="Knowledge" bare>
      <Suspense fallback={<PageContainer width="form"><Loader2 size={16} className="animate-spin text-secondary" /></PageContainer>}>
        <CaptureInner />
      </Suspense>
    </DashboardLayout>
  );
}
