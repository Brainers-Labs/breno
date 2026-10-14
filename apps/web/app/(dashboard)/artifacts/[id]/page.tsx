'use client';

import Link from 'next/link';
import { useParams, useRouter } from 'next/navigation';
import React, { useEffect, useState } from 'react';
import { ArrowLeft, Check, Copy, Download, Globe, Lock, Trash2 } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, Card, EmptyCard, Notice, PageContainer, Pill, SkeletonRows } from '@/components/page/primitives';
import { ArtifactFrame } from '@/components/page/artifact-frame';

interface Artifact {
  id: string;
  title: string;
  kind: string;
  description: string;
  content_html: string;
  creator_name: string;
  agent_name: string;
  share_token?: string;
  shared_at?: string;
  view_count: number;
  created_at: string;
  can_change: boolean;
}

export default function ArtifactPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [a, setA] = useState<Artifact | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => {
    fetch(`/api/artifacts/${id}`)
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) throw new Error(d.error?.message || 'Not found');
        setA(d.data);
      })
      .catch((e) => setError(e.message));
  }, [id]);

  const call = async (method: 'POST' | 'DELETE', path = '/share') => {
    setBusy(true);
    setError('');
    const res = await fetch(`/api/artifacts/${id}${path}`, { method });
    const d = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok) return setError(d.error?.message || 'That didn’t work');
    return d.data;
  };

  const shareURL = a?.share_token ? `${typeof window !== 'undefined' ? window.location.origin : ''}/a/${a.share_token}` : '';

  const download = () => {
    if (!a) return;
    const blob = new Blob([a.content_html], { type: 'text/html' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `${a.title.replace(/[^\w\- ]+/g, '').trim() || 'artifact'}.html`;
    link.click();
    URL.revokeObjectURL(url);
  };

  return (
    <DashboardLayout title={a?.title || 'Artifact'} bare>
      <PageContainer width="wide">
        <Link href="/artifacts" className="mb-4 inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-primary">
          <ArrowLeft size={13} /> Artifacts
        </Link>
        {error && !a ? (
          <EmptyCard title="Artifact not available" description={error} />
        ) : !a ? (
          <SkeletonRows rows={3} />
        ) : (
          <>
            <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <h1 className="text-[22px] font-semibold tracking-tight text-primary">{a.title}</h1>
                <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-secondary">
                  <Pill>{a.share_token ? <><Globe size={10} /> Shared</> : <><Lock size={10} /> Private</>}</Pill>
                  <Pill>{a.kind}</Pill>
                  <span>By {a.agent_name ? `${a.agent_name} (agent)` : a.creator_name || 'your workspace'} · {new Date(a.created_at).toLocaleString()}</span>
                  {a.share_token && <span>· {a.view_count} view{a.view_count === 1 ? '' : 's'}</span>}
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button variant="secondary" icon={<Download size={14} />} onClick={download}>Download</Button>
                {a.can_change && (a.share_token ? (
                  <Button variant="secondary" loading={busy} onClick={async () => { const d = await call('DELETE'); if (d) setA(d); }}>Stop sharing</Button>
                ) : (
                  <Button loading={busy} icon={<Globe size={14} />} onClick={async () => { const d = await call('POST'); if (d) setA(d); }}>Share</Button>
                ))}
                {a.can_change && (
                  <Button variant="danger" icon={<Trash2 size={14} />} onClick={() => setConfirmDelete(true)}>Delete</Button>
                )}
              </div>
            </div>
            {a.description && <p className="mb-4 text-sm text-secondary">{a.description}</p>}
            {a.share_token && (
              <Card className="mb-4 flex flex-wrap items-center gap-3 p-3">
                <Globe size={14} className="text-secondary" />
                <code className="min-w-0 flex-1 truncate text-xs text-primary">{shareURL}</code>
                <Button size="sm" variant="secondary" icon={copied ? <Check size={13} /> : <Copy size={13} />}
                  onClick={async () => { await navigator.clipboard.writeText(shareURL); setCopied(true); setTimeout(() => setCopied(false), 1500); }}>
                  {copied ? 'Copied' : 'Copy link'}
                </Button>
              </Card>
            )}
            {confirmDelete && (
              <Notice kind="info" className="mb-4">
                Delete “{a.title}”? Its share link stops working too.{' '}
                <button type="button" className="font-semibold underline" onClick={async () => { const d = await call('DELETE', ''); if (d) router.push('/artifacts'); }}>Delete</button>{' '}
                <button type="button" className="underline" onClick={() => setConfirmDelete(false)}>Cancel</button>
              </Notice>
            )}
            {error && <Notice kind="error" className="mb-4">{error}</Notice>}
            <ArtifactFrame html={a.content_html} title={a.title} className="h-[72vh]" />
          </>
        )}
      </PageContainer>
    </DashboardLayout>
  );
}
