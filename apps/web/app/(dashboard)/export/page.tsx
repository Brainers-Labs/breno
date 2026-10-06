'use client';

import React, { useRef, useState } from 'react';
import { Check, Download, FileArchive, FileJson, FolderInput, Upload, UserRound } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, IconBubble, Notice, PageContainer, PageHeader, Pill, SectionCard, api } from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';

type Busy = 'zip' | 'json' | 'bundle' | 'markdown' | 'mine' | null;
type Msg = { kind: 'error' | 'success'; text: string } | null;

interface ResultRow {
  name: string;
  ok: boolean;
  detail?: string;
}

const today = () => new Date().toISOString().slice(0, 10);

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

function ExportPageInner() {
  const { user } = useAuth();
  const admin = isWorkspaceAdmin(user);
  const [busy, setBusy] = useState<Busy>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [results, setResults] = useState<{ title: string; rows: ResultRow[] } | null>(null);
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

  const downloadMine = () =>
    run('mine', async () => {
      if (!user?.id) throw new Error('Sign in again to download your data.');
      const data = await api<unknown>(`/api/compliance/export/${user.id}`);
      saveBlob(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }), `breno-my-data-${today()}.json`);
      setMsg({ kind: 'success', text: 'Your personal data was downloaded.' });
    });

  return (
    <PageContainer width="narrow">
      <PageHeader title="Export" description="Take your knowledge anywhere. Download everything, or bring knowledge in from other tools." />

      <div className="space-y-4">
        {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

        <SectionCard icon={<Download size={15} />} title="Download everything" description="Your knowledge is yours. Export it whenever you like, in open formats.">
          <div className="divide-y divide-hairline">
            <Row
              icon={<FileArchive size={15} />}
              title="Markdown archive (.zip)"
              description="One Markdown file per document with YAML frontmatter and citations. Opens in Obsidian, Logseq or any editor."
              action={<Button icon={<Download size={13} />} loading={busy === 'zip'} disabled={!!busy} onClick={exportZip}>Download .zip</Button>}
            />
            <Row
              icon={<FileJson size={15} />}
              title="Breno bundle (.json)"
              description="A complete, portable bundle you can import into any Breno workspace."
              action={<Button variant="secondary" icon={<Download size={13} />} loading={busy === 'json'} disabled={!!busy} onClick={exportJson}>Download .json</Button>}
            />
          </div>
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

        {admin && (
          <SectionCard
            icon={<UserRound size={15} />}
            title="Download my data"
            description="Your account profile, sign-in history, sessions and notifications as JSON. Your knowledge itself is in the exports above."
            actions={<Pill>Admins</Pill>}
          >
            <Button variant="secondary" icon={<Download size={13} />} loading={busy === 'mine'} disabled={!!busy} onClick={downloadMine}>
              Download my data
            </Button>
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
