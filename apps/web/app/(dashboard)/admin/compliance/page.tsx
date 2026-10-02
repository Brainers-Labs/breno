'use client';

import { useState, useCallback, useEffect } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { DatabaseZap, Download, Trash2, ShieldCheck, FileText, Loader2, Search, AlertTriangle, CheckCircle2, XCircle } from 'lucide-react';

interface DSRState {
  type: 'export' | 'erasure';
  targetUserId: string;
  status: 'idle' | 'loading' | 'success' | 'error';
  message: string;
  data?: any;
}

export default function AdminCompliancePage() {
  const [exportState, setExportState] = useState<DSRState>({ type: 'export', targetUserId: '', status: 'idle', message: '' });
  const [erasureState, setErasureState] = useState<DSRState>({ type: 'erasure', targetUserId: '', status: 'idle', message: '' });
  const [searchId, setSearchId] = useState('');
  const [exportHistory, setExportHistory] = useState<{ date: string; user_id: string }[]>([]);

  const handleExport = useCallback(async () => {
    if (!exportState.targetUserId) return;
    setExportState(s => ({ ...s, status: 'loading', message: '' }));
    try {
      const res = await fetch(`/api/compliance/export/${exportState.targetUserId}`);
      const data = await res.json();
      if (res.ok) {
        setExportState(s => ({ ...s, status: 'success', message: 'Data export completed successfully.', data }));
        setExportHistory(h => [...h, { date: new Date().toISOString(), user_id: exportState.targetUserId }]);
      } else {
        setExportState(s => ({ ...s, status: 'error', message: data.error?.message || 'Export request failed.' }));
      }
    } catch {
      setExportState(s => ({ ...s, status: 'error', message: 'Network error — could not reach the compliance service.' }));
    }
  }, [exportState.targetUserId]);

  const handleErasure = useCallback(async () => {
    if (!erasureState.targetUserId) return;
    if (!window.confirm(`Are you sure you want to erase all data for user ${erasureState.targetUserId}? This action cannot be undone.`)) return;
    setErasureState(s => ({ ...s, status: 'loading', message: '' }));
    try {
      const res = await fetch(`/api/compliance/erase/${erasureState.targetUserId}`, { method: 'DELETE' });
      const data = await res.json();
      if (res.ok) {
        setErasureState(s => ({ ...s, status: 'success', message: `User ${erasureState.targetUserId} has been erased.` }));
      } else {
        setErasureState(s => ({ ...s, status: 'error', message: data.error?.message || 'Erasure request failed.' }));
      }
    } catch {
      setErasureState(s => ({ ...s, status: 'error', message: 'Network error — could not reach the compliance service.' }));
    }
  }, [erasureState.targetUserId]);

  return (
    <DashboardLayout title="Compliance">
      <div className="max-w-6xl mx-auto space-y-6 text-secondary">

        {/* Header */}
        <div className="flex flex-col gap-2">
          <h1 className="font-display text-2xl font-bold text-primary tracking-tight">Data Subject Rights (DSR)</h1>
          <p className="text-sm text-secondary max-w-2xl">
            Manage GDPR / privacy data-subject requests. Export user data or erase user records.
            All DSR operations are immutably logged to the audit trail.
          </p>
        </div>

        {/* Info Banner */}
        <div className="p-4 rounded-xl border border-hairline bg-surface-subtle flex items-start gap-3 text-sm">
          <ShieldCheck size={18} className="text-secondary mt-0.5 shrink-0" />
          <div>
            <p className="font-semibold text-primary">Compliance requirements</p>
            <p className="text-secondary mt-0.5">
              Under GDPR Article 15 (Right of Access) and Article 17 (Right to Erasure / "Right to be forgotten"),
              organizations must be able to export and delete user data upon request.
            </p>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
          {/* ─── Data Export Panel ─── */}
          <Card className="p-6 space-y-4">
            <div className="flex items-center gap-3">
              <div className="p-2 rounded-lg bg-surface-subtle">
                <Download size={18} className="text-secondary" />
              </div>
              <div>
                <h3 className="font-display font-bold text-primary">Data Export</h3>
                <p className="text-xs text-secondary">Export all data belonging to a user (GDPR Article 15).</p>
              </div>
            </div>

            <div className="flex gap-2">
              <input
                type="text"
                value={exportState.targetUserId}
                onChange={e => setExportState(s => ({ ...s, targetUserId: e.target.value, status: 'idle', message: '' }))}
                placeholder="Enter user UUID..."
                className="flex-1 px-3 py-2 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none focus:ring-2 focus:ring-action-primary/50"
              />
              <Button
                variant="primary"
                size="sm"
                onClick={handleExport}
                disabled={!exportState.targetUserId || exportState.status === 'loading'}
              >
                {exportState.status === 'loading' ? <Loader2 size={14} className="animate-spin" /> : <Download size={14} />}
                {exportState.status === 'loading' ? 'Exporting...' : 'Export'}
              </Button>
            </div>

            {exportState.status === 'success' && exportState.data && (
              <div className="p-3 rounded-lg bg-surface-subtle border border-hairline text-xs space-y-2">
                <p className="text-secondary font-semibold flex items-center gap-1.5">
                  <CheckCircle2 size={14} /> Export successful
                </p>
                <pre className="text-secondary font-mono text-[11px] max-h-48 overflow-y-auto bg-surface/50 dark:bg-black/30 p-2 rounded">
                  {JSON.stringify(exportState.data, null, 2)}
                </pre>
              </div>
            )}

            {exportState.status === 'error' && (
              <div className="p-3 rounded-lg bg-surface-subtle border border-hairline text-xs text-secondary flex items-start gap-1.5">
                <XCircle size={14} className="mt-0.5 shrink-0" />
                <span>{exportState.message}</span>
              </div>
            )}

            {/* Recent exports */}
            {exportHistory.length > 0 && (
              <div className="pt-2 border-t border-hairline">
                <p className="text-[11px] font-semibold text-secondary mb-2">Recent Exports</p>
                <div className="space-y-1">
                  {exportHistory.map((h, i) => (
                    <div key={i} className="flex items-center gap-2 text-[11px] text-secondary">
                      <FileText size={12} className="text-action-primary" />
                      <span className="font-mono text-[11px]">{h.user_id.slice(0, 12)}...</span>
                      <span className="ml-auto">{new Date(h.date).toLocaleString()}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </Card>

          {/* ─── Data Erasure Panel ─── */}
          <Card className="p-6 space-y-4 border-hairline">
            <div className="flex items-center gap-3">
              <div className="p-2 rounded-lg bg-surface-subtle">
                <Trash2 size={18} className="text-secondary" />
              </div>
              <div>
                <h3 className="font-display font-bold text-primary">Right to Erasure</h3>
                <p className="text-xs text-secondary">Permanently erase user data (GDPR Article 17). Irreversible.</p>
              </div>
            </div>

            <div className="flex gap-2">
              <input
                type="text"
                value={erasureState.targetUserId}
                onChange={e => setErasureState(s => ({ ...s, targetUserId: e.target.value, status: 'idle', message: '' }))}
                placeholder="Enter user UUID..."
                className="flex-1 px-3 py-2 rounded-lg border border-hairline bg-surface text-xs text-secondary placeholder:text-secondary focus:outline-none focus:ring-2 focus:ring-hairline-strong"
              />
              <Button
                variant="outline"
                size="sm"
                onClick={handleErasure}
                disabled={!erasureState.targetUserId || erasureState.status === 'loading'}
                className="border-hairline text-secondary hover:bg-surface-subtle"
              >
                {erasureState.status === 'loading' ? <Loader2 size={14} className="animate-spin" /> : <Trash2 size={14} />}
                {erasureState.status === 'loading' ? 'Erasing...' : 'Erase'}
              </Button>
            </div>

            <div className="p-3 rounded-lg bg-surface-subtle border border-hairline flex items-start gap-2 text-xs">
              <AlertTriangle size={14} className="text-secondary mt-0.5 shrink-0" />
              <div className="text-secondary">
                <p className="font-semibold">Irreversible action</p>
                <p className="mt-0.5">This permanently deletes all user data and associated records (except anonymized forensic audit logs).</p>
              </div>
            </div>

            {erasureState.status === 'success' && (
              <div className="p-3 rounded-lg bg-surface-subtle border border-hairline text-xs text-secondary flex items-start gap-1.5">
                <CheckCircle2 size={14} className="mt-0.5 shrink-0" />
                <span>{erasureState.message}</span>
              </div>
            )}

            {erasureState.status === 'error' && (
              <div className="p-3 rounded-lg bg-surface-subtle border border-hairline text-xs text-secondary flex items-start gap-1.5">
                <XCircle size={14} className="mt-0.5 shrink-0" />
                <span>{erasureState.message}</span>
              </div>
            )}
          </Card>
        </div>

        {/* Compliance Reference */}
        <Card className="p-6 space-y-3">
          <h3 className="font-display font-bold text-primary text-sm">DSR Reference</h3>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4 text-xs">
            <div className="space-y-1.5">
              <p className="font-semibold text-primary">GDPR Article 15 — Data Access</p>
              <p className="text-secondary">Users can request a copy of all personal data held by the organization. The export includes account details, documents, interactions, and knowledge graph entities.</p>
            </div>
            <div className="space-y-1.5">
              <p className="font-semibold text-primary">GDPR Article 17 — Right to Erasure</p>
              <p className="text-secondary">Users can request deletion of their personal data. Anonymized audit logs are retained for compliance purposes. Associated content ownership must be resolved before erasure.</p>
            </div>
            <div className="space-y-1.5">
              <p className="font-semibold text-primary">Audit Trail</p>
              <p className="text-secondary">All DSR operations (export and erasure) are recorded in the immutable audit log with actor, target, and timestamp.</p>
            </div>
            <div className="space-y-1.5">
              <p className="font-semibold text-primary">Data Retention</p>
              <p className="text-secondary">Configure your audit retention policy in the Security settings. The default is 365 days. DSR erasures are permanent and immediate.</p>
            </div>
          </div>
        </Card>
      </div>
    </DashboardLayout>
  );
}
