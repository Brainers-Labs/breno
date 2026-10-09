'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  Check,
  Clock,
  Download,
  FileArchive,
  FileJson,
  FileText,
  FolderInput,
  Globe,
  Loader2,
  RefreshCw,
  Trash2,
  Upload,
  UserRound,
  XCircle,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, IconBubble, Modal, Notice, PageContainer, PageHeader, Pill, SectionCard, Select, api } from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';

type Busy = string | null;
type Msg = { kind: 'error' | 'success'; text: string } | null;

interface ResultRow {
  name: string;
  ok: boolean;
  detail?: string;
}

type JobStatus = 'queued' | 'running' | 'completed' | 'failed' | 'expired' | 'cancelled';

interface ExportJob {
  id: string;
  scope: 'personal' | 'workspace';
  status: JobStatus;
  include_account: boolean;
  item_count: number;
  bytes: number;
  error?: string;
  created_at: string;
  expires_at?: string;
}

// Status is conveyed by icon + label, never by colour alone (DESIGN.md).
const JOB_STATUS: Record<JobStatus, { label: string; icon: React.ReactNode }> = {
  queued: { label: 'Queued', icon: <Clock size={15} /> },
  running: { label: 'Exporting', icon: <Loader2 size={15} className="animate-spin" /> },
  completed: { label: 'Ready', icon: <Check size={15} /> },
  failed: { label: 'Failed', icon: <AlertTriangle size={15} /> },
  expired: { label: 'Expired', icon: <Clock size={15} /> },
  cancelled: { label: 'Cancelled', icon: <XCircle size={15} /> },
};

const today = () => new Date().toISOString().slice(0, 10);

type ImportStatus = 'queued' | 'running' | 'completed' | 'failed' | 'cancelled';

interface ImportProgress {
  phase?: string;
  format?: string;
  items_total?: number;
}

// An ImportJob is an upload being read, and after it finishes, the report of
// what was found in it.
interface ImportJob {
  id: string;
  format: string;
  detected_format?: string;
  filename: string;
  bytes: number;
  status: ImportStatus;
  progress?: ImportProgress | null;
  item_count: number;
  created_count: number;
  updated_count: number;
  skipped_count: number;
  failed_count: number;
  warnings?: string[] | null;
  error?: string;
  created_at: string;
  finished_at?: string;
  expires_at?: string;
}

// Status is conveyed by icon + label, never by colour alone (DESIGN.md).
const IMPORT_STATUS: Record<ImportStatus, { label: string; icon: React.ReactNode }> = {
  queued: { label: 'Queued', icon: <Clock size={15} /> },
  running: { label: 'Reading', icon: <Loader2 size={15} className="animate-spin" /> },
  completed: { label: 'Imported', icon: <Check size={15} /> },
  failed: { label: 'Failed', icon: <AlertTriangle size={15} /> },
  cancelled: { label: 'Cancelled', icon: <XCircle size={15} /> },
};

// The format a person can name. "Detect automatically" is the default because a
// wrong guess is recoverable — the readers overlap, and the archive says what it
// is far more reliably than a filename does.
const IMPORT_FORMATS = [
  { value: 'auto', label: 'Detect automatically' },
  { value: 'breno', label: 'Breno archive' },
  { value: 'obsidian', label: 'Obsidian vault' },
  { value: 'notion', label: 'Notion export' },
];

const FORMAT_LABEL: Record<string, string> = Object.fromEntries(IMPORT_FORMATS.map((f) => [f.value, f.label.toLowerCase()]));

// Above this size an import is confirmed first. It is the same 25 MB the single
// upload path uses, so the number a person meets is the one they already know.
const LARGE_IMPORT_BYTES = 25 * 1024 * 1024;

// What the archive turned out to be, or — when it has not been read yet — the
// format that was asked for. An auto job before the worker reaches it has
// nothing to say about its format, and saying "detect automatically" there
// would be a claim about a result that does not exist yet.
function formatOf(job: ImportJob): string {
  const named = job.detected_format || (job.format !== 'auto' ? job.format : '');
  return named ? (FORMAT_LABEL[named] ?? named) : '';
}

function formatBytes(n: number) {
  if (!n) return '—';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${i === 0 || v >= 10 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

function formatWhen(iso?: string) {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

function filenameFrom(disposition: string | null, fallback: string) {
  const m = disposition?.match(/filename\*?=(?:UTF-8'')?"?([^";]+)"?/i);
  return m ? decodeURIComponent(m[1]) : fallback;
}

function Row({
  icon,
  title,
  description,
  action,
}: {
  icon: React.ReactNode;
  title: React.ReactNode;
  description: React.ReactNode;
  action: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center">
      <IconBubble>{icon}</IconBubble>
      <div className="min-w-0 flex-1">
        <p className="text-[13px] font-semibold text-primary">{title}</p>
        <p className="text-xs leading-relaxed text-secondary">{description}</p>
      </div>
      <div className="shrink-0">{action}</div>
    </div>
  );
}

function JobRow({
  job,
  busy,
  onDownload,
  onCancel,
}: {
  job: ExportJob;
  busy: Busy;
  onDownload: (job: ExportJob) => void;
  onCancel: (job: ExportJob) => void;
}) {
  const meta = JOB_STATUS[job.status] ?? { label: job.status, icon: <Clock size={15} /> };
  const active = job.status === 'queued' || job.status === 'running';
  const scopeLabel = job.scope === 'workspace' ? 'Whole workspace' : job.include_account ? 'My data' : 'My knowledge';
  const detail =
    job.status === 'completed'
      ? `${job.item_count} ${job.item_count === 1 ? 'item' : 'items'} · ${formatBytes(job.bytes)}${job.expires_at ? ` · expires ${formatWhen(job.expires_at)}` : ''}`
      : job.status === 'failed' && job.error
        ? job.error
        : `${scopeLabel} · started ${formatWhen(job.created_at)}`;

  return (
    <div className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center">
      <IconBubble>{meta.icon}</IconBubble>
      <div className="min-w-0 flex-1">
        <p className="text-[13px] font-semibold text-primary">
          {scopeLabel} <span className="font-normal text-secondary">· {meta.label}</span>
        </p>
        <p className="text-xs leading-relaxed text-secondary">{detail}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        {job.status === 'completed' && (
          <Button
            icon={<Download size={13} />}
            loading={busy === `download-${job.id}`}
            disabled={!!busy}
            onClick={() => onDownload(job)}
          >
            Download
          </Button>
        )}
        <Button
          variant="secondary"
          icon={active ? <XCircle size={13} /> : <Trash2 size={13} />}
          loading={busy === `cancel-${job.id}`}
          disabled={!!busy}
          onClick={() => onCancel(job)}
        >
          {active ? 'Cancel' : 'Remove'}
        </Button>
      </div>
    </div>
  );
}

function ImportRow({
  job,
  busy,
  onCancel,
}: {
  job: ImportJob;
  busy: Busy;
  onCancel: (job: ImportJob) => void;
}) {
  const meta = IMPORT_STATUS[job.status] ?? { label: job.status, icon: <Clock size={15} /> };
  const active = job.status === 'queued' || job.status === 'running';
  const warnings = job.warnings ?? [];

  // The report. Only the counts that happened are worth saying: "0 updated" is
  // noise, and an import of new notes is the common case.
  const counts = [
    job.created_count ? `${job.created_count} added` : '',
    job.updated_count ? `${job.updated_count} updated` : '',
    job.skipped_count ? `${job.skipped_count} already there` : '',
    job.failed_count ? `${job.failed_count} could not be read` : '',
  ].filter(Boolean);

  const detail =
    job.status === 'completed'
      ? counts.length
        ? counts.join(' · ')
        : 'Nothing new to add — everything in it was already here.'
      : job.status === 'failed'
        ? job.error || 'The import could not be read.'
        : job.status === 'running'
          ? job.progress?.items_total
            ? `Reading ${job.progress.items_total} ${job.progress.items_total === 1 ? 'item' : 'items'} — a large vault takes a while.`
            : 'Reading the archive…'
          : `Uploaded ${formatBytes(job.bytes)} · waiting to start`;

  return (
    <div className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-start">
      <IconBubble>{meta.icon}</IconBubble>
      <div className="min-w-0 flex-1">
        <p className="text-[13px] font-semibold text-primary">
          <span className="break-all">{job.filename}</span>{' '}
          <span className="font-normal text-secondary">· {[formatOf(job), meta.label].filter(Boolean).join(' · ')}</span>
        </p>
        <p className="text-xs leading-relaxed text-secondary">{detail}</p>
        {warnings.length > 0 && (
          <details className="mt-1.5">
            <summary className="cursor-pointer text-xs text-secondary">
              {warnings.length} {warnings.length === 1 ? 'note' : 'notes'} about this import
            </summary>
            <ul className="mt-1 max-h-[220px] space-y-1 overflow-y-auto text-xs leading-relaxed text-secondary">
              {warnings.map((w, i) => (
                <li key={i}>· {w}</li>
              ))}
            </ul>
          </details>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <Button
          variant="secondary"
          icon={active ? <XCircle size={13} /> : <Trash2 size={13} />}
          loading={busy === `import-cancel-${job.id}`}
          disabled={!!busy}
          onClick={() => onCancel(job)}
        >
          {active ? 'Cancel' : 'Remove'}
        </Button>
      </div>
    </div>
  );
}

function ExportPageInner() {
  const { user } = useAuth();
  const admin = isWorkspaceAdmin(user);
  const [busy, setBusy] = useState<Busy>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [results, setResults] = useState<{ title: string; rows: ResultRow[] } | null>(null);
  const [jobs, setJobs] = useState<ExportJob[]>([]);
  const [jobsLoaded, setJobsLoaded] = useState(false);
  const [imports, setImports] = useState<ImportJob[]>([]);
  const [importsLoaded, setImportsLoaded] = useState(false);
  const [format, setFormat] = useState('auto');
  const [pendingArchive, setPendingArchive] = useState<File | null>(null);
  const archiveRef = useRef<HTMLInputElement>(null);
  const mdRef = useRef<HTMLInputElement>(null);

  const run = async (key: Exclude<Busy, null>, fn: () => Promise<void>) => {
    setBusy(key);
    setMsg(null);
    setResults(null);
    try {
      await fn();
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Something went wrong.' });
    } finally {
      setBusy(null);
    }
  };

  // A manager asking for `?scope=workspace` also sees other members' workspace
  // exports; a member only ever sees their own.
  const loadJobs = useCallback(async () => {
    const q = admin ? '?scope=workspace' : '';
    const d = await api<{ exports: ExportJob[] }>(`/api/knowledge/exports${q}`);
    setJobs(d.exports ?? []);
  }, [admin]);

  // The same rule for imports: a manager sees the workspace's, a member their own.
  const loadImports = useCallback(async () => {
    const q = admin ? '?scope=workspace' : '';
    const d = await api<{ imports: ImportJob[] }>(`/api/knowledge/imports${q}`);
    setImports(d.imports ?? []);
  }, [admin]);

  useEffect(() => {
    loadJobs()
      .catch(() => {
        // A failed poll keeps the last known list; starting an export still
        // surfaces its own error.
      })
      .finally(() => setJobsLoaded(true));
    loadImports()
      .catch(() => {})
      .finally(() => setImportsLoaded(true));
  }, [loadJobs, loadImports]);

  // Poll while either list has work in it — one timer for both, since they are
  // read together and a second interval would only double the requests.
  const anyActive =
    jobs.some((j) => j.status === 'queued' || j.status === 'running') ||
    imports.some((j) => j.status === 'queued' || j.status === 'running');
  useEffect(() => {
    if (!anyActive) return;
    const t = setInterval(() => {
      loadJobs().catch(() => {});
      loadImports().catch(() => {});
    }, 4000);
    return () => clearInterval(t);
  }, [anyActive, loadJobs, loadImports]);

  const startExport = (key: string, scope: 'personal' | 'workspace') =>
    run(key, async () => {
      await api('/api/knowledge/exports', { method: 'POST', body: JSON.stringify({ scope }) });
      await loadJobs();
      setMsg({
        kind: 'success',
        text:
          scope === 'workspace'
            ? 'Your workspace export has started. It will appear below when it’s ready to download.'
            : 'Your export has started. It will appear below when it’s ready to download.',
      });
    });

  const downloadJob = (job: ExportJob) =>
    run(`download-${job.id}`, async () => {
      const res = await fetch(`/api/knowledge/exports/${job.id}/download`);
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        throw new Error(d?.error?.message || 'That export isn’t ready to download.');
      }
      saveBlob(await res.blob(), filenameFrom(res.headers.get('content-disposition'), `breno-export-${job.scope}-${today()}.zip`));
      setMsg({ kind: 'success', text: 'Archive downloaded.' });
    });

  const cancelJob = (job: ExportJob) =>
    run(`cancel-${job.id}`, async () => {
      await api(`/api/knowledge/exports/${job.id}`, { method: 'DELETE' });
      await loadJobs();
      setMsg({ kind: 'success', text: job.status === 'completed' ? 'The archive was removed.' : 'The export was cancelled.' });
    });

  const downloadMyData = () =>
    run('my-data', async () => {
      await api('/api/me/data-export', { method: 'POST' });
      await loadJobs();
      setMsg({ kind: 'success', text: 'Your data export has started. It includes your account and the knowledge you created.' });
    });

  const exportZip = () =>
    run('zip', async () => {
      const res = await fetch('/api/knowledge/export/zip', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        throw new Error(d?.error?.code === 'NOTHING_TO_EXPORT' ? 'There’s nothing in your knowledge to export yet.' : d?.error?.message || 'Export failed.');
      }
      saveBlob(await res.blob(), filenameFrom(res.headers.get('content-disposition'), `breno-markdown-${today()}.zip`));
      setMsg({ kind: 'success', text: 'Markdown archive downloaded.' });
    });

  const exportJson = () =>
    run('json', async () => {
      let bundle: { documents?: unknown[] };
      try {
        bundle = await api<{ documents?: unknown[] }>('/api/knowledge/export', { method: 'POST', body: '{}' });
      } catch (e) {
        const m = e instanceof Error ? e.message : '';
        throw new Error(/no documents/i.test(m) ? 'There’s nothing in your knowledge to export yet.' : m || 'Export failed.');
      }
      saveBlob(new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json' }), `breno-knowledge-${today()}.json`);
      setMsg({ kind: 'success', text: `Exported ${bundle.documents?.length ?? 0} documents as a Breno bundle.` });
    });

  const importArchive = (file: File) =>
    run('archive', async () => {
      const form = new FormData();
      form.append('file', file);
      // Format and name ride in the query string: the API reads a multipart
      // metadata part only when it arrives before the file, and the format a
      // person picked must not depend on the order their browser writes parts.
      const q = new URLSearchParams({ format, filename: file.name });
      const res = await fetch(`/api/knowledge/imports?${q}`, { method: 'POST', body: form });
      const d = await res.json().catch(() => ({}));
      if (!res.ok || d?.success === false) throw new Error(d?.error?.message || 'Import failed.');
      await loadImports();
      setMsg({ kind: 'success', text: `${file.name} is being read. What Breno finds in it will appear below.` });
    });

  // A large archive is read in full, which is both a wait and a real cost
  // (ingestion is billed per page), so it is confirmed first. The question is
  // asked in the terms that are actually known — the rate card and the file's
  // size — rather than an invented coin figure: the page count only exists once
  // the archive has been read, which is the thing being confirmed.
  const pickArchive = (file: File) => {
    // The input is cleared before the confirmation, not after: a cancelled
    // confirmation that left the file selected would make choosing the same
    // file again fire no change event.
    if (archiveRef.current) archiveRef.current.value = '';
    if (file.size > LARGE_IMPORT_BYTES) {
      setPendingArchive(file);
      return;
    }
    void importArchive(file);
  };

  const cancelImport = (job: ImportJob) =>
    run(`import-cancel-${job.id}`, async () => {
      await api(`/api/knowledge/imports/${job.id}`, { method: 'DELETE' });
      await loadImports();
      setMsg({
        kind: 'success',
        text: job.status === 'completed' ? 'The uploaded archive was removed. Nothing it added was deleted.' : 'The import was cancelled.',
      });
    });

  const importMarkdown = (files: FileList) =>
    run('markdown', async () => {
      const form = new FormData();
      Array.from(files).forEach((f) => form.append('files', f));
      try {
        const res = await fetch('/api/documents/upload/bulk', { method: 'POST', body: form });
        const d = await res.json().catch(() => ({}));
        if (!res.ok || d?.success === false) throw new Error(d?.error?.message || 'Import failed.');
        const data = d.data ?? d;
        const rows: ResultRow[] = (data.results ?? []).map((r: { filename: string; status: string; error?: string }) => ({
          name: r.filename,
          ok: r.status === 'queued',
          detail: r.error,
        }));
        setResults({ title: 'Markdown import', rows });
        setMsg({ kind: 'success', text: `Queued ${data.queued ?? 0} notes${data.rejected ? `, skipped ${data.rejected}` : ''}. Breno is reading them now.` });
      } finally {
        if (mdRef.current) mdRef.current.value = '';
      }
    });

  return (
    <PageContainer width="narrow">
      <PageHeader title="Export" description="Take your knowledge anywhere. Download everything, or bring knowledge in from other tools." />

      <div className="space-y-4">
        {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

        <SectionCard
          icon={<Download size={15} />}
          title="Export everything"
          description="A complete archive: every item as Markdown with frontmatter, original files, memory, decisions, the graph and a checksummed manifest. It is built in the background — download it when it’s ready."
        >
          <div className="divide-y divide-hairline">
            {admin && (
              <Row
                icon={<Globe size={15} />}
                title={
                  <>
                    Whole workspace <Pill>Admins</Pill>
                  </>
                }
                description="Everything you can read in this workspace, with the read rule applied — items you have no access to stay out."
                action={
                  <Button icon={<FileArchive size={13} />} loading={busy === 'everything'} disabled={!!busy} onClick={() => startExport('everything', 'workspace')}>
                    Start export
                  </Button>
                }
              />
            )}
            <Row
              icon={<UserRound size={15} />}
              title="My knowledge"
              description="The items you created, with their versions, tags and original files."
              action={
                <Button
                  variant={admin ? 'secondary' : 'primary'}
                  icon={<FileArchive size={13} />}
                  loading={busy === 'mine-export'}
                  disabled={!!busy}
                  onClick={() => startExport('mine-export', 'personal')}
                >
                  Start export
                </Button>
              }
            />
          </div>
        </SectionCard>

        {(jobsLoaded || jobs.length > 0) && (
          <SectionCard
            icon={<Clock size={15} />}
            title="Your exports"
            description="Exports are built in the background and stay downloadable for 7 days."
            actions={
              <Button variant="secondary" icon={<RefreshCw size={13} />} onClick={() => loadJobs().catch(() => {})} disabled={!!busy}>
                Refresh
              </Button>
            }
          >
            {jobs.length === 0 ? (
              <p className="text-xs text-secondary">No exports yet.</p>
            ) : (
              <div className="divide-y divide-hairline">
                {jobs.map((job) => (
                  <JobRow key={job.id} job={job} busy={busy} onDownload={downloadJob} onCancel={cancelJob} />
                ))}
              </div>
            )}
          </SectionCard>
        )}

        <SectionCard icon={<FileJson size={15} />} title="Quick downloads" description="For small exports you can have the file straight away.">
          <div className="divide-y divide-hairline">
            <Row
              icon={<FileArchive size={15} />}
              title="Markdown archive (.zip)"
              description="One Markdown file per document with YAML frontmatter. Opens in Obsidian, Logseq or any editor."
              action={<Button variant="secondary" icon={<Download size={13} />} loading={busy === 'zip'} disabled={!!busy} onClick={exportZip}>Download .zip</Button>}
            />
            <Row
              icon={<FileJson size={15} />}
              title="Breno bundle (.json)"
              description="A portable bundle you can import into any Breno workspace."
              action={<Button variant="secondary" icon={<Download size={13} />} loading={busy === 'json'} disabled={!!busy} onClick={exportJson}>Download .json</Button>}
            />
          </div>
        </SectionCard>

        <SectionCard
          icon={<UserRound size={15} />}
          title="Download my data"
          description="Your account profile, sign-in history, sessions and notifications, alongside the knowledge you created — the same archive as an export of your knowledge, with your account data added."
        >
          <Button variant="secondary" icon={<Download size={13} />} loading={busy === 'my-data'} disabled={!!busy} onClick={downloadMyData}>
            Download my data
          </Button>
        </SectionCard>

        <SectionCard
          icon={<Upload size={15} />}
          title="Bring knowledge in"
          description="Imported knowledge is read and connected to the rest of your knowledge. It is read in the background, and the report of what Breno found appears below. Ingestion is billed as any upload is — 1 coin a page, at least 1 coin an item."
        >
          <input
            ref={archiveRef}
            type="file"
            accept=".zip,.json,.md,.markdown,.txt,application/zip,application/json,text/markdown,text/plain"
            className="hidden"
            onChange={(e) => e.target.files?.[0] && pickArchive(e.target.files[0])}
          />
          <input ref={mdRef} type="file" accept=".md,.markdown,.txt,.zip" multiple className="hidden" onChange={(e) => e.target.files?.length && importMarkdown(e.target.files)} />
          <div className="divide-y divide-hairline">
            <Row
              icon={<FolderInput size={15} />}
              title="Archive or single note"
              description="A .zip exported from Breno, an Obsidian vault, a Notion export, or one Markdown note or Breno .json bundle. Titles, tags, dates, spaces and memory come across where the source has them."
              action={
                <div className="flex items-center gap-2">
                  <Select ariaLabel="Import format" value={format} onChange={setFormat} options={IMPORT_FORMATS} className="w-[168px]" />
                  <Button icon={<Upload size={13} />} loading={busy === 'archive'} disabled={!!busy} onClick={() => archiveRef.current?.click()}>
                    Choose file
                  </Button>
                </div>
              }
            />
            <Row
              icon={<FileText size={15} />}
              title="Loose notes"
              description="Pick .md, .markdown or .txt files without zipping them first. Best for a handful of notes; an archive carries more of its structure."
              action={
                <Button variant="secondary" icon={<Upload size={13} />} loading={busy === 'markdown'} disabled={!!busy} onClick={() => mdRef.current?.click()}>
                  Choose files
                </Button>
              }
            />
          </div>
        </SectionCard>

        {(importsLoaded || imports.length > 0) && (
          <SectionCard
            icon={<Clock size={15} />}
            title="Your imports"
            description="What each upload brought in. The uploaded archive is kept for 7 days and can be discarded at any time — the knowledge it added stays."
            actions={
              <Button variant="secondary" icon={<RefreshCw size={13} />} onClick={() => loadImports().catch(() => {})} disabled={!!busy}>
                Refresh
              </Button>
            }
          >
            {imports.length === 0 ? (
              <p className="text-xs text-secondary">No imports yet.</p>
            ) : (
              <div className="divide-y divide-hairline">
                {imports.map((job) => (
                  <ImportRow key={job.id} job={job} busy={busy} onCancel={cancelImport} />
                ))}
              </div>
            )}
          </SectionCard>
        )}

        {results && (
          <SectionCard title={results.title} description={`${results.rows.filter((r) => r.ok).length} of ${results.rows.length} succeeded`}>
            <ul className="max-h-[320px] space-y-1.5 overflow-y-auto">
              {results.rows.map((r, i) => (
                <li key={i} className="flex items-start gap-2 text-[13px]">
                  <span className="mt-0.5 shrink-0 text-secondary">{r.ok ? <Check size={13} /> : '!'}</span>
                  <span className="min-w-0">
                    <span className="font-medium text-primary">{r.name}</span>
                    {!r.ok && r.detail && <span className="text-secondary"> · {r.detail}</span>}
                    {!r.ok && !r.detail && <span className="text-secondary"> · not imported</span>}
                  </span>
                </li>
              ))}
            </ul>
          </SectionCard>
        )}
      </div>

      <Modal
        open={!!pendingArchive}
        onClose={() => setPendingArchive(null)}
        icon={<Upload size={15} />}
        title="Import this archive?"
        description={pendingArchive ? `${pendingArchive.name} · ${formatBytes(pendingArchive.size)}` : undefined}
        footer={
          <>
            <Button variant="secondary" onClick={() => setPendingArchive(null)}>
              Cancel
            </Button>
            <Button
              loading={busy === 'archive'}
              onClick={() => {
                const file = pendingArchive;
                setPendingArchive(null);
                if (file) void importArchive(file);
              }}
            >
              Import it
            </Button>
          </>
        }
      >
        <p className="text-[13px] leading-relaxed text-secondary">
          Every item in the archive is read, indexed and embedded, so this takes a while and is billed like any other
          upload — <span className="font-semibold text-primary">1 coin a page</span>, with a minimum of 1 coin an item. The
          report of what it brought in appears on this page when it is done.
        </p>
      </Modal>
    </PageContainer>
  );
}

export default function ExportPage() {
  return (
    <DashboardLayout title="Export" bare>
      <ExportPageInner />
    </DashboardLayout>
  );
}
