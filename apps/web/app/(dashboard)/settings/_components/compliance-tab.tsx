'use client';

import React, { useEffect, useState } from 'react';
import { Download, FileText, Trash2 } from 'lucide-react';
import { Button, Field, Notice, SectionCard, Select, api, inputClass } from '@/components/page/primitives';

interface Member {
  id: string;
  email: string;
  name?: string;
}

type Msg = { kind: 'error' | 'success'; text: string } | null;
const errText = (e: unknown, f: string) => (e instanceof Error ? e.message : f);

export function downloadJSON(data: unknown, filename: string) {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

const today = () => new Date().toISOString().slice(0, 10);

export function ComplianceTab() {
  const [members, setMembers] = useState<Member[]>([]);
  const [exportId, setExportId] = useState('');
  const [eraseId, setEraseId] = useState('');
  const [eraseConfirm, setEraseConfirm] = useState('');
  const [days, setDays] = useState('90');
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg>(null);

  useEffect(() => {
    api<Member[]>('/api/users')
      .then((d) => setMembers(Array.isArray(d) ? d : []))
      .catch(() => setMembers([]));
  }, []);

  const options = [{ value: '', label: 'Choose a member…' }, ...members.map((m) => ({ value: m.id, label: m.name ? `${m.name} (${m.email})` : m.email }))];
  const eraseTarget = members.find((m) => m.id === eraseId);

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    setMsg(null);
    try {
      await fn();
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Request failed.') });
    } finally {
      setBusy(null);
    }
  };

  const exportUser = () =>
    run('export', async () => {
      const data = await api<unknown>(`/api/compliance/export/${exportId}`);
      const who = members.find((m) => m.id === exportId)?.email || exportId;
      downloadJSON(data, `breno-dsr-export-${who}-${today()}.json`);
      setMsg({ kind: 'success', text: `Exported data for ${who}.` });
    });

  const eraseUser = () =>
    run('erase', async () => {
      await api(`/api/compliance/erase/${eraseId}`, { method: 'DELETE' });
      setMsg({ kind: 'success', text: `Erased ${eraseTarget?.email || eraseId}.` });
      setMembers((prev) => prev.filter((m) => m.id !== eraseId));
      setEraseId('');
      setEraseConfirm('');
    });

  const exportAudit = () =>
    run('audit', async () => {
      const data = await api<{ count: number }>(`/api/compliance/audit-export?days=${days}`);
      downloadJSON(data, `breno-audit-${days}d-${today()}.json`);
      setMsg({ kind: 'success', text: `Exported ${data.count} audit events.` });
    });

  return (
    <div className="space-y-4">
      <p className="text-[13px] text-secondary">
        Answer data-subject requests (GDPR Articles 15 and 17) and export the audit trail. Every request is recorded in the audit log.
      </p>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

      <SectionCard icon={<Download size={15} />} title="Data export" description="Download everything Breno holds about one member (right of access).">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <Field label="Member" className="flex-1">
            <Select ariaLabel="Member to export" value={exportId} onChange={setExportId} options={options} />
          </Field>
          <Button icon={<Download size={13} />} loading={busy === 'export'} disabled={!exportId} onClick={exportUser}>
            Export
          </Button>
        </div>
      </SectionCard>

      <SectionCard
        icon={<Trash2 size={15} />}
        title="Right to erasure"
        description="Permanently erase a member's personal data. Anonymized audit records are kept. This cannot be undone."
      >
        <div className="space-y-3">
          <Field label="Member">
            <Select ariaLabel="Member to erase" value={eraseId} onChange={(v) => { setEraseId(v); setEraseConfirm(''); }} options={options} />
          </Field>
          {eraseTarget && (
            <Field label={<>Type <span className="font-semibold">{eraseTarget.email}</span> to confirm</>} htmlFor="erase-confirm">
              <input id="erase-confirm" className={inputClass} value={eraseConfirm} onChange={(e) => setEraseConfirm(e.target.value)} autoComplete="off" />
            </Field>
          )}
          <Button
            variant="danger"
            icon={<Trash2 size={13} />}
            loading={busy === 'erase'}
            disabled={!eraseTarget || eraseConfirm.trim() !== eraseTarget.email}
            onClick={eraseUser}
          >
            Erase member data
          </Button>
        </div>
      </SectionCard>

      <SectionCard icon={<FileText size={15} />} title="Audit trail export" description="Download the workspace's audit events as JSON.">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <Field label="Time window" className="flex-1">
            <Select
              ariaLabel="Time window"
              value={days}
              onChange={setDays}
              options={[
                { value: '30', label: 'Last 30 days' },
                { value: '90', label: 'Last 90 days' },
                { value: '365', label: 'Last year' },
                { value: '3650', label: 'All time' },
              ]}
            />
          </Field>
          <Button variant="secondary" icon={<Download size={13} />} loading={busy === 'audit'} onClick={exportAudit}>
            Export audit trail
          </Button>
        </div>
      </SectionCard>
    </div>
  );
}
