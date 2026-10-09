'use client';

// One page for every knowledge item: what it says (reader / note editor),
// where it came from, who owns it and who can find it, and its history.

import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { useParams, useRouter } from 'next/navigation';
import Link from 'next/link';
import dynamic from 'next/dynamic';
import {
  AlertCircle, Check, ChevronRight, CircleDashed, Eye, FolderPlus, History, Link2, Loader2, Lock, Pencil,
  RotateCcw, Share2, Trash2, X,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, EmptyCard, Field, Modal, Notice, PageContainer, Pill, SectionCard, SkeletonRows, UnderlineTabs,
  inputClass,
} from '@/components/page/primitives';
import { CardNotebook } from '@/components/cards/card-notebook';
import { CardChat } from '@/components/cards/card-chat';
import { CardConnections } from '@/components/cards/card-connections';
import { CardQuiz } from '@/components/cards/card-quiz';
import {
  OwnerRef, ProcessingFields, SOURCE_TYPES, VISIBILITY_HELP, Visibility, VisibilityChoice, displayTitle, formatBytes,
  phaseOf, sourceTypeOf,
} from '@/components/knowledge/item-meta';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { sourceLabel } from '@/lib/card-brief';
import { cn } from '@/lib/utils';
import { providerLabel, sourceDate, type SourceRef } from '@/lib/source-provenance';

const CardGraph = dynamic(() => import('@/components/cards/card-graph'), {
  ssr: false,
  loading: () => (
    <div className="flex h-[420px] items-center justify-center rounded-[14px] border border-hairline text-secondary">
      <Loader2 size={22} className="animate-spin" />
    </div>
  ),
});

interface Item extends ProcessingFields {
  id: string;
  title: string;
  created_at: string;
  updated_at: string;
  tags: string[] | null;
  source_url?: string;
  thumbnail_url?: string;
  content_editable?: boolean;
  can_edit?: boolean;
  can_delete?: boolean;
  is_owner?: boolean;
  owner: OwnerRef | null;
  visibility?: Visibility;
  sensitivity?: string;
  source_type?: string;
  original_filename?: string;
  mime_type?: string;
  size_bytes?: number;
  space_id?: string;
  source?: SourceRef;
}

interface Version {
  version: number;
  text: string;
  edited_by?: OwnerRef | null;
  created_at: string;
}

interface Space {
  id: string;
  name: string;
  my_role?: string;
}

interface Entity {
  id: string;
  entity_type: string;
  name: string;
  source_text?: string;
}

type Tab = 'content' | 'ask' | 'quiz' | 'connections' | 'graph' | 'versions';

const SENSITIVITIES: { value: string; label: string; help: string }[] = [
  { value: 'public', label: 'Public', help: 'Fine to share outside the workspace.' },
  { value: 'internal', label: 'Internal', help: 'Anyone in the workspace who can see it.' },
  { value: 'confidential', label: 'Confidential', help: 'Only people an admin has cleared for Confidential.' },
  { value: 'restricted', label: 'Restricted', help: 'Only people an admin has cleared for Restricted.' },
];

const fmtDate = (s?: string) =>
  s ? new Date(s).toLocaleString(undefined, { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' }) : '';

async function readEnvelope(res: Response) {
  const body = await res.json().catch(() => ({}));
  if (!res.ok || body?.success === false) throw new Error(body?.error?.message || `Request failed (${res.status})`);
  return body?.data;
}

const NOT_EDITOR = "Only this item's owner, its space's owners and contributors, or workspace admins can change it.";
const NOT_OWNER = "Only the item's owner can make it private or share it with the workspace again.";

export default function KnowledgeItemPage() {
  const params = useParams();
  const router = useRouter();
  const docId = params.id as string;

  const [doc, setDoc] = useState<Item | null>(null);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [tab, setTab] = useState<Tab>('content');
  const [msg, setMsg] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);
  const [admin, setAdmin] = useState(false);
  const [meId, setMeId] = useState('');

  const load = useCallback(() => {
    fetch(`/api/documents/${docId}`)
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false || !d.data) { setState('error'); return; }
        setDoc(d.data);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, [docId]);

  useEffect(() => { load(); }, [load]);
  useEffect(() => {
    const u = getStoredUser();
    setAdmin(isWorkspaceAdmin(u));
    setMeId(u?.id ?? '');
  }, []);

  // Title/status fill in once ingestion finishes; poll until it does.
  useEffect(() => {
    if (!doc || phaseOf(doc) !== 'reading') return;
    const h = setInterval(load, 3000);
    return () => clearInterval(h);
  }, [doc, load]);

  /* ----------------------------------------------------------- title */
  const [editingTitle, setEditingTitle] = useState(false);
  const [titleDraft, setTitleDraft] = useState('');
  const [savingTitle, setSavingTitle] = useState(false);

  const patch = async (body: Record<string, string>) => {
    const res = await fetch(`/api/documents/${docId}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await readEnvelope(res);
    setDoc(data);
    return data as Item;
  };

  const saveTitle = async () => {
    const t = titleDraft.trim();
    if (!t || !doc || t === doc.title) { setEditingTitle(false); return; }
    setSavingTitle(true);
    try {
      await patch({ title: t });
      setEditingTitle(false);
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingTitle(false);
    }
  };

  /* ------------------------------------------------------- share/copy */
  const [copied, setCopied] = useState(false);
  const copyLink = () => {
    navigator.clipboard.writeText(window.location.href).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  };
  const [sharing, setSharing] = useState(false);
  const shareItem = async () => {
    setSharing(true);
    try {
      const data = await readEnvelope(await fetch(`/api/documents/${docId}/share`, { method: 'POST' }));
      if (!data?.url) throw new Error('Could not create a share link.');
      await navigator.clipboard.writeText(data.url);
      setMsg({ kind: 'success', text: 'Public link copied. Anyone with it can read this item without signing in.' });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSharing(false);
    }
  };

  /* ------------------------------------------------------------ retry */
  const [retrying, setRetrying] = useState(false);
  const retry = async () => {
    setRetrying(true);
    try {
      await readEnvelope(await fetch(`/api/processing/run/${docId}`, { method: 'POST' }));
      setMsg({ kind: 'success', text: 'Breno is reading this item again.' });
      load();
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setRetrying(false);
    }
  };

  /* ------------------------------------------------------------ trash */
  const [confirmTrash, setConfirmTrash] = useState(false);
  const [trashing, setTrashing] = useState(false);
  const moveToTrash = async () => {
    setTrashing(true);
    try {
      await readEnvelope(await fetch(`/api/documents/${docId}`, { method: 'DELETE' }));
      window.dispatchEvent(new Event('cards-changed'));
      router.push('/knowledge?view=trash');
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
      setConfirmTrash(false);
    } finally {
      setTrashing(false);
    }
  };

  /* --------------------------------------------------------- versions */
  const [versions, setVersions] = useState<Version[] | null>(null);
  const [viewVersion, setViewVersion] = useState<Version | null>(null);
  const [restoringVersion, setRestoringVersion] = useState<number | null>(null);
  const [editorKey, setEditorKey] = useState(0);
  const loadVersions = useCallback(() => {
    fetch(`/api/documents/${docId}/versions`)
      .then((r) => r.json())
      .then((d) => setVersions(Array.isArray(d.data) ? d.data : []))
      .catch(() => setVersions([]));
  }, [docId]);
  const isNote = !!doc?.content_editable;
  useEffect(() => { if (isNote) loadVersions(); }, [isNote, loadVersions]);

  const restoreVersion = async (v: Version) => {
    setRestoringVersion(v.version);
    try {
      const data = await readEnvelope(await fetch(`/api/documents/${docId}/versions/${v.version}/restore`, { method: 'POST' }));
      setViewVersion(null);
      setEditorKey((k) => k + 1);
      loadVersions();
      load();
      setMsg({
        kind: 'success',
        text: `Restored version ${v.version}.${data?.previous_version ? ` The text it replaced is kept as version ${data.previous_version}.` : ''}`,
      });
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setRestoringVersion(null);
    }
  };

  if (state === 'loading') {
    return (
      <DashboardLayout title="Knowledge" bare>
        <PageContainer width="wide"><SkeletonRows rows={3} /></PageContainer>
      </DashboardLayout>
    );
  }

  if (state === 'error' || !doc) {
    return (
      <DashboardLayout title="Knowledge" bare>
        <PageContainer width="wide">
          <EmptyCard
            icon={<AlertCircle size={18} />}
            title="Item not found"
            description="It may have been moved to the trash, made private by its owner, or you may not have access to it."
            actions={<Link href="/knowledge" className="inline-flex h-9 items-center rounded-full bg-action-primary px-4 text-[13px] font-semibold text-action-primary-text hover:bg-action-primary-hover">Back to Knowledge</Link>}
          />
        </PageContainer>
      </DashboardLayout>
    );
  }

  const canEdit = doc.can_edit !== false;
  const canDelete = doc.can_delete === true;
  const canChangeAccess = !!doc.is_owner || admin;
  const phase = phaseOf(doc);
  const st = sourceTypeOf(doc);
  const SourceIcon = SOURCE_TYPES[st].icon;
  const title = displayTitle(doc.title);
  const fileBits = [doc.original_filename, doc.mime_type, formatBytes(doc.size_bytes)].filter(Boolean);

  const tabs: { value: Tab; label: string }[] = [
    { value: 'content', label: 'Content' },
    { value: 'ask', label: 'Ask' },
    { value: 'quiz', label: 'Quiz' },
    { value: 'connections', label: 'Connections' },
    { value: 'graph', label: 'Graph' },
    ...(isNote ? [{ value: 'versions' as Tab, label: `Versions${versions?.length ? ` · ${versions.length}` : ''}` }] : []),
  ];

  return (
    <DashboardLayout title="Knowledge" bare>
      <PageContainer width="wide">
        {/* Breadcrumb + actions */}
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
          <nav className="flex min-w-0 items-center gap-1.5 text-xs text-secondary">
            <Link href="/knowledge" className="font-semibold hover:text-primary">Knowledge</Link>
            <ChevronRight size={12} />
            <span className="max-w-[40ch] truncate" title={title}>{title}</span>
          </nav>
          <div className="flex flex-wrap items-center gap-2">
            {canEdit && (
              <Button variant="secondary" size="sm" icon={<Share2 size={13} />} loading={sharing} onClick={shareItem} title="Create a public link: no sign-in needed to read it">
                Share
              </Button>
            )}
            <Button variant="secondary" size="sm" icon={copied ? <Check size={13} /> : <Link2 size={13} />} onClick={copyLink}>
              {copied ? 'Copied' : 'Copy link'}
            </Button>
            <Button
              variant="danger"
              size="sm"
              icon={<Trash2 size={13} />}
              disabled={!canDelete}
              title={canDelete ? undefined : NOT_EDITOR}
              onClick={() => setConfirmTrash(true)}
            >
              Move to trash
            </Button>
          </div>
        </div>

        {/* Header */}
        <div className="mb-6 flex items-start gap-4">
          {doc.thumbnail_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={doc.thumbnail_url}
              alt=""
              className="h-16 w-24 shrink-0 rounded-[10px] bg-surface-subtle object-cover"
              onError={(e) => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
            />
          ) : (
            <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[12px] bg-surface-subtle text-primary"><SourceIcon size={18} /></span>
          )}
          <div className="min-w-0 flex-1">
            {editingTitle ? (
              <form className="flex items-center gap-2" onSubmit={(e) => { e.preventDefault(); saveTitle(); }}>
                <input
                  value={titleDraft}
                  onChange={(e) => setTitleDraft(e.target.value)}
                  onKeyDown={(e) => { if (e.key === 'Escape') setEditingTitle(false); }}
                  maxLength={500}
                  autoFocus
                  aria-label="Title"
                  className={cn(inputClass, 'text-lg font-semibold')}
                />
                <Button type="submit" size="sm" loading={savingTitle} disabled={!titleDraft.trim()}>Save</Button>
                <Button variant="ghost" size="sm" onClick={() => setEditingTitle(false)}>Cancel</Button>
              </form>
            ) : (
              <div className="group flex items-start gap-2">
                <h1 className="text-[26px] font-semibold leading-tight tracking-tight text-primary">{title}</h1>
                {canEdit && (
                  <button
                    type="button"
                    onClick={() => { setTitleDraft(title); setEditingTitle(true); }}
                    aria-label="Rename"
                    title="Rename"
                    className="mt-1.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary"
                  >
                    <Pencil size={14} />
                  </button>
                )}
              </div>
            )}
            <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-secondary">
              <span className="inline-flex items-center gap-1.5 font-medium text-primary"><SourceIcon size={12} aria-hidden /> {SOURCE_TYPES[st].label}</span>
              {fileBits.length > 0 && <span className="truncate">{fileBits.join(' · ')}</span>}
              <span>{doc.owner ? `Added by ${doc.owner.name}${doc.is_owner ? ' (you)' : ''}` : 'Added by a former member'}</span>
              <span>Added {fmtDate(doc.created_at)}</span>
              {doc.updated_at && doc.updated_at !== doc.created_at && <span>Updated {fmtDate(doc.updated_at)}</span>}
              {doc.visibility === 'private' && <Pill><Lock size={10} aria-hidden /> Only me</Pill>}
              {!canEdit && <span title={NOT_EDITOR}><Pill><Eye size={10} aria-hidden /> View only</Pill></span>}
            </div>
          </div>
        </div>

        {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

        {phase !== 'ready' && (
          <Card className="mb-5 flex flex-wrap items-center gap-3 px-4 py-3">
            {phase === 'reading' && <Loader2 size={15} className="animate-spin text-primary" aria-hidden />}
            {phase === 'failed' && <AlertCircle size={15} className="text-primary" aria-hidden />}
            {phase === 'not-enriched' && <CircleDashed size={15} className="text-primary" aria-hidden />}
            <div className="min-w-0 flex-1">
              <p className="text-sm font-semibold text-primary">
                {phase === 'reading' ? (doc.retry_at ? 'Retrying' : 'Reading') : phase === 'failed' ? 'Failed' : 'Searchable, not enriched'}
              </p>
              <p className="text-xs text-secondary">
                {phase === 'reading'
                  ? doc.retry_at
                    ? `Breno hit a problem (${doc.last_error || 'temporary error'}) and will try again ${fmtDate(doc.retry_at)}${doc.attempts && doc.max_attempts ? ` (attempt ${doc.attempts} of ${doc.max_attempts})` : ''}.`
                    : 'Breno is reading this item. This page updates on its own.'
                  : phase === 'failed'
                    ? doc.failure_reason || 'Breno couldn’t read this item.'
                    : `You can find and ask about it, but people, topics and a summary weren’t fully extracted. ${doc.enrichment_warning}`}
              </p>
            </div>
            {phase !== 'reading' && (
              <Button
                variant="secondary"
                size="sm"
                icon={<RotateCcw size={12} />}
                loading={retrying}
                disabled={!canEdit}
                title={canEdit ? undefined : NOT_EDITOR}
                onClick={retry}
              >
                Retry
              </Button>
            )}
          </Card>
        )}

        <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_300px]">
          <div className="min-w-0">
            <UnderlineTabs items={tabs} value={tab} onChange={setTab} className="mb-5" />
            {tab === 'content' && (
              <CardNotebook key={editorKey} docId={docId} contentEditable={isNote && canEdit} onSaved={loadVersions} />
            )}
            {tab === 'ask' && <CardChat docId={docId} />}
            {tab === 'quiz' && <CardQuiz docId={docId} />}
            {tab === 'connections' && <CardConnections docId={docId} canEdit={canEdit} />}
            {tab === 'graph' && <CardGraph docId={docId} docTitle={title} />}
            {tab === 'versions' && (
              <VersionsList
                versions={versions}
                canRestore={canEdit}
                restoring={restoringVersion}
                onView={setViewVersion}
                onRestore={restoreVersion}
              />
            )}
          </div>

          <aside className="space-y-4">
            <AccessPanel
              doc={doc}
              canEdit={canEdit}
              canChangeAccess={canChangeAccess}
              admin={admin}
              meId={meId}
              patch={patch}
              onMoved={load}
              onError={(text) => setMsg({ kind: 'error', text })}
            />
            <OrganizePanel doc={doc} canEdit={canEdit} setDoc={setDoc} />
            <ProvenancePanel doc={doc} />
          </aside>
        </div>
      </PageContainer>

      <Modal
        open={confirmTrash}
        onClose={() => setConfirmTrash(false)}
        title="Move to trash?"
        icon={<Trash2 size={15} />}
        footer={<>
          <Button variant="ghost" onClick={() => setConfirmTrash(false)}>Cancel</Button>
          <Button onClick={moveToTrash} loading={trashing}>Move to trash</Button>
        </>}
      >
        <p className="text-sm leading-relaxed text-primary">“{title}” leaves your knowledge right away: nobody can find it or get answers from it.</p>
        <p className="mt-2 text-sm leading-relaxed text-secondary">You can restore it from Knowledge → Trash for 30 days. After that it’s deleted permanently, including its file and everything Breno learned from it.</p>
      </Modal>

      <Modal
        open={!!viewVersion}
        onClose={() => setViewVersion(null)}
        title={viewVersion ? `Version ${viewVersion.version}` : ''}
        description={viewVersion ? `${viewVersion.edited_by?.name ? `Saved by ${viewVersion.edited_by.name} · ` : ''}${fmtDate(viewVersion.created_at)}` : ''}
        width="max-w-[720px]"
        footer={viewVersion && <>
          <Button variant="ghost" onClick={() => setViewVersion(null)}>Close</Button>
          <Button
            icon={<RotateCcw size={13} />}
            loading={restoringVersion === viewVersion.version}
            disabled={!canEdit}
            title={canEdit ? undefined : NOT_EDITOR}
            onClick={() => restoreVersion(viewVersion)}
          >
            Restore this version
          </Button>
        </>}
      >
        <pre className="whitespace-pre-wrap break-words font-sans text-sm leading-relaxed text-primary">{viewVersion?.text || 'This version was empty.'}</pre>
      </Modal>
    </DashboardLayout>
  );
}

/* ------------------------------------------------------------ versions */

function VersionsList({
  versions, canRestore, restoring, onView, onRestore,
}: {
  versions: Version[] | null;
  canRestore: boolean;
  restoring: number | null;
  onView: (v: Version) => void;
  onRestore: (v: Version) => void;
}) {
  if (versions === null) return <SkeletonRows rows={2} />;
  if (versions.length === 0) {
    return (
      <EmptyCard
        icon={<History size={18} />}
        title="No earlier versions yet"
        description="Each time the note’s text changes, the text it had before is kept here, with who changed it and when."
      />
    );
  }
  return (
    <Card className="divide-y divide-hairline">
      {versions.map((v) => (
        <div key={v.version} className="flex items-center gap-3 px-4 py-3">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-[11px] font-semibold text-primary">v{v.version}</span>
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm text-primary">{v.text.trim().split('\n')[0] || 'Empty'}</span>
            <span className="block text-xs text-secondary">
              {v.edited_by?.name ? `${v.edited_by.name} · ` : ''}{fmtDate(v.created_at)}
            </span>
          </span>
          <Button variant="ghost" size="sm" icon={<Eye size={12} />} onClick={() => onView(v)}>View</Button>
          <Button
            variant="secondary"
            size="sm"
            icon={<RotateCcw size={12} />}
            loading={restoring === v.version}
            disabled={!canRestore}
            title={canRestore ? 'Make this the current text (the current text is kept as a version)' : NOT_EDITOR}
            onClick={() => onRestore(v)}
          >
            Restore
          </Button>
        </div>
      ))}
    </Card>
  );
}

/* -------------------------------------------------------------- access */

const selectClass =
  'h-9 w-full appearance-none rounded-[10px] border border-hairline bg-surface px-3 text-[13px] text-primary outline-none transition focus:border-hairline-strong disabled:cursor-not-allowed disabled:opacity-60';

function AccessPanel({
  doc, canEdit, canChangeAccess, admin, meId, patch, onMoved, onError,
}: {
  doc: Item;
  canEdit: boolean;
  canChangeAccess: boolean;
  admin: boolean;
  meId: string;
  patch: (b: Record<string, string>) => Promise<Item>;
  onMoved: () => void;
  onError: (t: string) => void;
}) {
  const [busy, setBusy] = useState<'' | 'visibility' | 'sensitivity' | 'space'>('');
  const [spaces, setSpaces] = useState<Space[] | null>(null);
  const [cleared, setCleared] = useState<Set<string>>(new Set());

  useEffect(() => {
    fetch('/api/spaces')
      .then((r) => r.json())
      .then((d) => setSpaces(Array.isArray(d.data) ? d.data : []))
      .catch(() => setSpaces([]));
  }, []);

  // The labels this user may set — the server's own clearance (user and role
  // grants), so the options match what a save will accept.
  useEffect(() => {
    if (!canChangeAccess) return;
    fetch('/api/documents/clearance')
      .then((r) => r.json())
      .then((d) => setCleared(new Set<string>(Array.isArray(d?.data?.sensitivities) ? d.data.sensitivities : [])))
      .catch(() => setCleared(new Set()));
  }, [canChangeAccess]);

  const sens = doc.sensitivity || 'internal';
  const sensOptions = SENSITIVITIES.filter(
    (s) => s.value === 'public' || s.value === 'internal' || s.value === sens || cleared.has(s.value),
  );
  const visibility: Visibility = doc.visibility === 'private' ? 'private' : 'workspace';

  const setVisibility = async (v: Visibility) => {
    if (v === visibility) return;
    setBusy('visibility');
    try { await patch({ visibility: v }); } catch (e) { onError((e as Error).message); } finally { setBusy(''); }
  };
  const setSensitivity = async (v: string) => {
    setBusy('sensitivity');
    try { await patch({ sensitivity: v }); } catch (e) { onError((e as Error).message); } finally { setBusy(''); }
  };
  const setSpace = async (spaceId: string) => {
    setBusy('space');
    try {
      await readEnvelope(await fetch(`/api/documents/${doc.id}/space`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ space_id: spaceId }),
      }));
      onMoved();
    } catch (e) {
      onError((e as Error).message);
    } finally {
      setBusy('');
    }
  };

  const placeable = (spaces ?? []).filter((s) => admin || s.my_role === 'owner' || s.my_role === 'contributor');
  const current = (spaces ?? []).find((s) => s.id === doc.space_id);
  const spaceOptions = [
    { value: '', label: 'Not in a space' },
    ...placeable.map((s) => ({ value: s.id, label: s.name })),
    ...(doc.space_id && !placeable.some((s) => s.id === doc.space_id) ? [{ value: doc.space_id, label: current?.name ?? 'Current space' }] : []),
  ];

  return (
    <SectionCard title="Access" description="Who can find this item and get answers from it." bodyClassName="space-y-5">
      <Field label="Visibility">
        {doc.is_owner ? (
          <div className={cn(busy === 'visibility' && 'pointer-events-none opacity-60')}>
            <VisibilityChoice
              value={visibility}
              onChange={setVisibility}
              disabledPrivate={!doc.owner}
              disabledReason="This item has no owner, so it can’t be made private."
            />
          </div>
        ) : (
          <div className="space-y-1">
            <p className="inline-flex items-center gap-1.5 text-[13px] font-medium text-primary">
              {visibility === 'private' ? <><Lock size={12} aria-hidden /> Only me</> : 'Workspace'}
            </p>
            <p className="text-xs leading-relaxed text-secondary">{VISIBILITY_HELP[visibility]}</p>
            <p className="text-xs text-secondary">{NOT_OWNER}</p>
          </div>
        )}
      </Field>

      <Field
        label="Sensitivity"
        hint={
          <>
            {SENSITIVITIES.find((s) => s.value === sens)?.help}
            {canChangeAccess && ' You can only pick labels you’re cleared to read.'}
            {!canChangeAccess && ' Only the item’s owner or a workspace owner or admin can change it.'}
          </>
        }
      >
        <select
          aria-label="Sensitivity"
          value={sens}
          disabled={!canChangeAccess || busy === 'sensitivity'}
          onChange={(e) => setSensitivity(e.target.value)}
          className={selectClass}
        >
          {sensOptions.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select>
      </Field>

      <Field
        label="Space"
        hint={
          !canEdit
            ? NOT_EDITOR
            : doc.space_id
              ? 'Only members of this space can find it.'
              : 'Not in a space: anyone in the workspace who can see it. Pick a space you own or contribute to.'
        }
      >
        <select
          aria-label="Space"
          value={doc.space_id ?? ''}
          disabled={!canEdit || spaces === null || busy === 'space'}
          onChange={(e) => setSpace(e.target.value)}
          className={selectClass}
        >
          {spaceOptions.map((o) => <option key={o.value || 'none'} value={o.value}>{o.label}</option>)}
        </select>
      </Field>
    </SectionCard>
  );
}

/* ------------------------------------------------------------ organize */

function OrganizePanel({ doc, canEdit, setDoc }: { doc: Item; canEdit: boolean; setDoc: (d: Item) => void }) {
  const tags = doc.tags ?? [];
  const [tagInput, setTagInput] = useState('');
  const [collections, setCollections] = useState<{ id: string; name: string; has: boolean }[] | null>(null);
  const [togglingCollection, setTogglingCollection] = useState('');

  const saveTags = (next: string[]) => {
    setDoc({ ...doc, tags: next });
    fetch(`/api/documents/${doc.id}/tags`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tags: next }),
    });
  };
  const addTag = () => {
    const v = tagInput.trim();
    setTagInput('');
    if (v && !tags.includes(v)) saveTags([...tags, v]);
  };

  // Collections are personal folders; membership comes from each one's ids.
  const loadCollections = useCallback(async () => {
    try {
      const list = await fetch('/api/collections').then((r) => r.json());
      const cols: { id: string; name: string }[] = Array.isArray(list.data) ? list.data : [];
      const withMembership = await Promise.all(cols.map(async (c) => {
        const d = await fetch(`/api/collections/${c.id}/documents`).then((r) => r.json()).catch(() => ({}));
        const ids: string[] = Array.isArray(d.data) ? d.data : [];
        return { id: c.id, name: c.name, has: ids.includes(doc.id) };
      }));
      setCollections(withMembership);
    } catch {
      setCollections([]);
    }
  }, [doc.id]);
  useEffect(() => { loadCollections(); }, [loadCollections]);

  const toggleCollection = async (c: { id: string; has: boolean }) => {
    setTogglingCollection(c.id);
    if (c.has) {
      await fetch(`/api/collections/${c.id}/documents/${doc.id}`, { method: 'DELETE' });
    } else {
      await fetch(`/api/collections/${c.id}/documents`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ doc_id: doc.id }),
      });
    }
    await loadCollections();
    setTogglingCollection('');
  };

  return (
    <SectionCard title="Organize" bodyClassName="space-y-5">
      <Field label="Tags" hint={canEdit ? undefined : NOT_EDITOR}>
        <div className="flex flex-wrap items-center gap-1.5">
          {tags.map((t) => (
            <Pill key={t}>
              {t}
              {canEdit && (
                <button type="button" onClick={() => saveTags(tags.filter((x) => x !== t))} aria-label={`Remove tag ${t}`} className="text-secondary hover:text-primary">
                  <X size={10} />
                </button>
              )}
            </Pill>
          ))}
          {tags.length === 0 && !canEdit && <span className="text-xs text-secondary">No tags</span>}
          {canEdit && (
            <form onSubmit={(e) => { e.preventDefault(); addTag(); }}>
              <input
                value={tagInput}
                onChange={(e) => setTagInput(e.target.value)}
                placeholder="+ Add tag"
                aria-label="Add tag"
                className="w-24 border-b border-transparent bg-transparent text-xs text-primary outline-none placeholder:text-secondary focus:border-hairline-strong"
              />
            </form>
          )}
        </div>
      </Field>
      <Field label="Collections" hint="Your own folders. Only you see them.">
        {collections === null ? (
          <Loader2 size={14} className="animate-spin text-secondary" />
        ) : collections.length === 0 ? (
          <p className="text-xs text-secondary">You have no collections yet.</p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {collections.map((c) => (
              <button
                key={c.id}
                type="button"
                aria-pressed={c.has}
                disabled={togglingCollection === c.id}
                onClick={() => toggleCollection(c)}
                className={cn(
                  'inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition disabled:opacity-50',
                  c.has ? 'bg-primary text-canvas' : 'bg-surface-subtle text-primary hover:bg-hairline',
                )}
              >
                {c.has ? <Check size={11} aria-hidden /> : <FolderPlus size={11} aria-hidden />} {c.name}
              </button>
            ))}
          </div>
        )}
      </Field>
    </SectionCard>
  );
}

/* ---------------------------------------------------------- provenance */

function ProvenancePanel({ doc }: { doc: Item }) {
  const [entities, setEntities] = useState<Entity[] | null>(null);
  const ready = phaseOf(doc) !== 'reading';
  useEffect(() => {
    if (!ready) return;
    fetch(`/api/documents/${doc.id}/analysis`)
      .then((r) => r.json())
      .then((d) => setEntities(Array.isArray(d.data?.entities) ? d.data.entities : []))
      .catch(() => setEntities([]));
  }, [doc.id, ready]);

  const st = sourceTypeOf(doc);
  const site = sourceLabel(doc.source_url);
  return (
    <SectionCard title="Where it came from" bodyClassName="space-y-3">
      <dl className="space-y-2 text-xs">
        <Row k="Source">{SOURCE_TYPES[st].label}</Row>
        {doc.source && (
          <>
            <Row k="From">
              {providerLabel(doc.source.provider)}
              {doc.source.connection_name ? <span className="text-secondary"> · {doc.source.connection_name}</span> : null}
            </Row>
            {doc.source.url && (
              <Row k="Original">
                <a href={doc.source.url} target="_blank" rel="noopener noreferrer" className="break-all font-medium text-primary underline underline-offset-2">
                  Open in {providerLabel(doc.source.provider)}
                </a>
              </Row>
            )}
            {doc.source.author && <Row k="Author">{doc.source.author}</Row>}
            {sourceDate(doc.source.updated_at) && <Row k="Last updated">{sourceDate(doc.source.updated_at)}</Row>}
            <Row k="Sync">{doc.source.syncing ? 'Kept in sync with the original' : 'No longer syncing — kept as your knowledge'}</Row>
          </>
        )}
        {doc.source_url && !doc.source?.url && (
          <Row k="Link">
            <a href={doc.source_url} target="_blank" rel="noopener noreferrer" className="break-all font-medium text-primary underline underline-offset-2">{site || doc.source_url}</a>
          </Row>
        )}
        {doc.original_filename && <Row k="Original file">{doc.original_filename}</Row>}
        {doc.mime_type && <Row k="Format">{doc.mime_type}</Row>}
        {doc.size_bytes !== undefined && doc.size_bytes !== null && <Row k="Size">{formatBytes(doc.size_bytes)}</Row>}
        <Row k="Added by">{doc.owner ? doc.owner.name : 'Former member'}</Row>
        <Row k="Added">{fmtDate(doc.created_at)}</Row>
      </dl>
      {entities && entities.length > 0 && (
        <div className="border-t border-hairline pt-3">
          <p className="mb-2 text-xs font-semibold text-primary">What Breno found in it</p>
          <ul className="space-y-2">
            {entities.slice(0, 6).map((e) => (
              <li key={e.id} className="text-xs">
                <span className="font-medium text-primary">{e.name}</span>{' '}
                <span className="text-secondary">· {e.entity_type.toLowerCase()}</span>
                {e.source_text && <p className="mt-0.5 line-clamp-2 text-secondary">“{e.source_text}”</p>}
              </li>
            ))}
          </ul>
          {entities.length > 6 && <p className="mt-2 text-xs text-secondary">and {entities.length - 6} more. See Connections.</p>}
        </div>
      )}
    </SectionCard>
  );
}

function Row({ k, children }: { k: string; children: ReactNode }) {
  return (
    <div className="flex gap-3">
      <dt className="w-24 shrink-0 text-secondary">{k}</dt>
      <dd className="min-w-0 flex-1 break-words text-primary">{children}</dd>
    </div>
  );
}
