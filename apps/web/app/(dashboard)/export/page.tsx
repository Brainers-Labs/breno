'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  AlertTriangle,
  Check,
  Clock,
  Download,
  FileArchive,
  FileJson,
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
import { Button, IconBubble, Notice, PageContainer, PageHeader, Pill, SectionCard, api } from '@/components/page/primitives';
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

function ExportPageInner() {
  const { user } = useAuth();
  const admin = isWorkspaceAdmin(user);
  const [busy, setBusy] = useState<Busy>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [results, setResults] = useState<{ title: string; rows: ResultRow[] } | null>(null);
  const [jobs, setJobs] = useState<ExportJob[]>([]);
  const [jobsLoaded, setJobsLoaded] = useState(false);
  const bundleRef = useRef<HTMLInputElement>(null);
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

  useEffect(() => {
    loadJobs()
      .catch(() => {
        // A failed poll keeps the last known list; starting an export still
        // surfaces its own error.
      })
      .finally(() => setJobsLoaded(true));
  }, [loadJobs]);

  // Poll only while something is actually running.
  const active = jobs.some((j) => j.status === 'queued' || j.status === 'running');
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => {
      loadJobs().catch(() => {});
    }, 4000);
    return () => clearInterval(t);
  }, [active, loadJobs]);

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

  const importBundle = (file: File) =>
    run('bundle', async () => {
      let bundle: unknown;
      try {
        bundle = JSON.parse(await file.text());
      } catch {
        throw new Error('That file isn’t a Breno bundle (.json).');
      }
      try {
        const d = await api<{ results: { title: string; ok: boolean; error?: string }[] }>('/api/knowledge/import', {
          method: 'POST',
          body: JSON.stringify(bundle),
        });
        const rows = (d.results ?? []).map((r) => ({ name: r.title, ok: r.ok, detail: r.error }));
        setResults({ title: `Imported from ${file.name}`, rows });
        setMsg({ kind: 'success', text: `Imported ${rows.filter((r) => r.ok).length} of ${rows.length} documents. Breno is reading them now.` });
      } finally {
        if (bundleRef.current) bundleRef.current.value = '';
      }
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

        <SectionCard icon={<Upload size={15} />} title="Bring knowledge in" description="Imported documents are read and connected to the rest of your knowledge.">
          <input ref={bundleRef} type="file" accept="application/json,.json" className="hidden" onChange={(e) => e.target.files?.[0] && importBundle(e.target.files[0])} />
          <input ref={mdRef} type="file" accept=".md,.markdown,.txt,.zip" multiple className="hidden" onChange={(e) => e.target.files?.length && importMarkdown(e.target.files)} />
          <div className="divide-y divide-hairline">
            <Row
              icon={<FolderInput size={15} />}
              title="Markdown or Obsidian vault"
              description="Pick .md, .markdown or .txt files, or a .zip of your vault. Folders are flattened."
              action={<Button variant="secondary" icon={<Upload size={13} />} loading={busy === 'markdown'} disabled={!!busy} onClick={() => mdRef.current?.click()}>Choose files</Button>}
            />
            <Row
              icon={<FileJson size={15} />}
              title="Breno bundle"
              description="A .json bundle exported from Breno, from this or another workspace."
              action={<Button variant="secondary" icon={<Upload size={13} />} loading={busy === 'bundle'} disabled={!!busy} onClick={() => bundleRef.current?.click()}>Choose bundle</Button>}
            />
          </div>
        </SectionCard>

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
