'use client';

import React, { useEffect, useRef, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Download, Upload, Share2, Loader2, CheckCircle2, AlertCircle, Building2 } from 'lucide-react';

interface Org {
  org_id: string;
  name: string;
  is_active: boolean;
}
interface ImportResult {
  title: string;
  ok: boolean;
  error?: string;
}

export default function KnowledgePortabilityPage() {
  const [orgs, setOrgs] = useState<Org[]>([]);
  const [target, setTarget] = useState('');
  const [busy, setBusy] = useState<'export' | 'export-zip' | 'import' | 'share' | null>(null);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');
  const [results, setResults] = useState<ImportResult[] | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    fetch('/api/organizations')
      .then((r) => r.json())
      .then((d) => {
        if (d.data?.organizations) setOrgs(d.data.organizations);
      })
      .catch(() => {});
  }, []);

  const reset = () => {
    setMsg('');
    setErr('');
    setResults(null);
  };

  const doExport = async () => {
    reset();
    setBusy('export');
    try {
      const res = await fetch('/api/knowledge/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      const data = await res.json();
      if (res.ok && data.data) {
        const blob = new Blob([JSON.stringify(data.data, null, 2)], { type: 'application/json' });
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `sirmx-knowledge-${new Date().toISOString().slice(0, 10)}.json`;
        a.click();
        URL.revokeObjectURL(url);
        setMsg(`Exported ${data.data.documents?.length ?? 0} documents.`);
      } else {
        setErr(data.error?.message || 'Nothing to export.');
      }
    } catch {
      setErr('Export failed.');
    } finally {
      setBusy(null);
    }
  };

  const doExportZip = async () => {
    reset();
    setBusy('export-zip');
    try {
      const res = await fetch('/api/knowledge/export/zip', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      });
      if (res.ok) {
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `breno-markdown-${new Date().toISOString().slice(0, 10)}.zip`;
        a.click();
        URL.revokeObjectURL(url);
        setMsg('Exported Markdown ZIP archive (Obsidian/Logseq ready).');
      } else {
        const data = await res.json().catch(() => ({}));
        setErr(data.error?.message || 'Nothing to export.');
      }
    } catch {
      setErr('Markdown ZIP export failed.');
    } finally {
      setBusy(null);
    }
  };

  const doImport = async (file: File) => {
    reset();
    setBusy('import');
    try {
      const text = await file.text();
      const bundle = JSON.parse(text);
      const res = await fetch('/api/knowledge/import', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(bundle),
      });
      const data = await res.json();
      if (res.ok && data.data?.results) {
        setResults(data.data.results);
        setMsg(`Imported ${data.data.results.filter((r: ImportResult) => r.ok).length} documents.`);
      } else {
        setErr(data.error?.message || 'Import failed — is this a valid bundle?');
      }
    } catch {
      setErr('Could not read that file as a knowledge bundle.');
    } finally {
      setBusy(null);
      if (fileRef.current) fileRef.current.value = '';
    }
  };

  const doShare = async () => {
    reset();
    if (!target) {
      setErr('Choose a destination organization.');
      return;
    }
    setBusy('share');
    try {
      // Share every document in the current org into the chosen one.
      const docsRes = await fetch('/api/documents');
      const docsData = await docsRes.json();
      const docIds: string[] = (docsData.data || []).map((d: { id: string }) => d.id).filter(Boolean);
      if (docIds.length === 0) {
        setErr('You have no documents to share.');
        setBusy(null);
        return;
      }
      const res = await fetch('/api/knowledge/share', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ doc_ids: docIds, target_org_id: target }),
      });
      const data = await res.json();
      if (res.ok && data.data?.results) {
        setResults(data.data.results);
        const name = orgs.find((o) => o.org_id === target)?.name || 'the organization';
        setMsg(`Shared ${data.data.results.filter((r: ImportResult) => r.ok).length} documents into ${name}.`);
      } else {
        setErr(data.error?.message || 'Share failed.');
      }
    } catch {
      setErr('Share failed.');
    } finally {
      setBusy(null);
    }
  };

  const others = orgs.filter((o) => !o.is_active);
  const card = 'p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4';

  return (
    <DashboardLayout title="Knowledge Portability">
      <div className="space-y-8 max-w-4xl mx-auto font-sans text-slate-700 dark:text-slate-300">
        <div>
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Knowledge Portability</h2>
          <p className="text-sm text-slate-500 max-w-xl mt-1">
            Take your knowledge with you — export a portable bundle, bring one back in, or share it into another organization you belong to.
          </p>
        </div>

        {msg && (
          <div className="p-3 rounded-lg border border-emerald-500/30 bg-emerald-500/10 text-xs text-emerald-500 flex items-center gap-2">
            <CheckCircle2 size={14} /> <span>{msg}</span>
          </div>
        )}
        {err && (
          <div className="p-3 rounded-lg border border-rose-500/30 bg-rose-500/10 text-xs text-rose-500 flex items-center gap-2">
            <AlertCircle size={14} /> <span>{err}</span>
          </div>
        )}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
          <div className={card}>
            <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
              <Download size={16} /> Export
            </div>
            <p className="text-xs text-slate-500">Download all your knowledge as a portable JSON bundle or Markdown archive.</p>
            <div className="flex flex-col gap-2 w-full">
              <button
                onClick={doExportZip}
                disabled={busy !== null}
                className="w-full py-2.5 bg-gradient-to-r from-brand-forest via-brand-emerald to-brand-mint text-white font-bold text-xs uppercase tracking-wider rounded-xl transition shadow-md shadow-brand-emerald/20 hover:opacity-95 disabled:opacity-50 flex items-center justify-center gap-2"
              >
                {busy === 'export-zip' ? <Loader2 size={14} className="animate-spin" /> : <Download size={14} />}
                Export Markdown (.zip)
              </button>
              <button
                onClick={doExport}
                disabled={busy !== null}
                className="w-full py-2.5 bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-900 font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
              >
                {busy === 'export' ? <Loader2 size={14} className="animate-spin" /> : <Download size={14} />}
                Export JSON bundle
              </button>
            </div>
          </div>


          <div className={card}>
            <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
              <Upload size={16} /> Import
            </div>
            <p className="text-xs text-slate-500">Bring a bundle into this workspace — documents are re-analyzed here.</p>
            <input
              ref={fileRef}
              type="file"
              accept="application/json,.json"
              className="hidden"
              onChange={(e) => e.target.files?.[0] && doImport(e.target.files[0])}
            />
            <button
              onClick={() => fileRef.current?.click()}
              disabled={busy !== null}
              className="w-full py-2.5 border border-slate-300 dark:border-slate-700 text-slate-700 dark:text-slate-200 font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
            >
              {busy === 'import' ? <Loader2 size={14} className="animate-spin" /> : <Upload size={14} />}
              Choose bundle…
            </button>
          </div>

          <div className={card}>
            <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
              <Share2 size={16} /> Share to org
            </div>
            <p className="text-xs text-slate-500">Copy your knowledge into another organization you belong to.</p>
            <div className="relative">
              <Building2 size={13} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-400" />
              <select
                value={target}
                onChange={(e) => setTarget(e.target.value)}
                className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 pl-8 pr-3 py-2 rounded-xl text-xs outline-none"
              >
                <option value="">Select organization…</option>
                {others.map((o) => (
                  <option key={o.org_id} value={o.org_id}>
                    {o.name}
                  </option>
                ))}
              </select>
            </div>
            <button
              onClick={doShare}
              disabled={busy !== null || others.length === 0}
              className="w-full py-2.5 bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-900 font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
            >
              {busy === 'share' ? <Loader2 size={14} className="animate-spin" /> : <Share2 size={14} />}
              Share knowledge
            </button>
            {others.length === 0 && <p className="text-[10px] text-slate-400">Join or create another organization to share into it.</p>}
          </div>
        </div>

        {results && (
          <div className={card}>
            <div className="font-bold text-slate-800 dark:text-slate-200 text-sm">Results</div>
            <div className="space-y-1.5">
              {results.map((r, i) => (
                <div key={i} className="flex items-center gap-2 text-xs">
                  {r.ok ? <CheckCircle2 size={13} className="text-emerald-500" /> : <AlertCircle size={13} className="text-rose-500" />}
                  <span className="font-semibold text-slate-700 dark:text-slate-200">{r.title}</span>
                  {!r.ok && <span className="text-slate-400">— {r.error}</span>}
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
