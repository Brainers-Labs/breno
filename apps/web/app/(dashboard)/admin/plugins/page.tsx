'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Puzzle, Power, PowerOff, Trash2, Upload, Loader2, Shield, Wrench, AlertTriangle
} from 'lucide-react';
import { SEVERITY_STYLES } from '@/components/ui/severity';

interface Plugin {
  Manifest: {
    Name: string;
    Version: string;
    Description: string;
    Author: string;
    Capabilities?: { Tools?: string[] };
  };
  State: 'Healthy' | 'Degraded' | 'Failed' | 'Disabled';
  Capabilities: string[];
  Permissions: string[];
}

// Reuses the shared severity convention (components/ui/severity.ts): a
// plugin's runtime state is itself a severity signal, so it gets the same
// colors as everywhere else on the dashboard rather than its own scheme.
const STATE_COLORS: Record<string, string> = {
  Healthy: `bg-green-500/15 text-green-600 ${SEVERITY_STYLES.success.chip}`,
  Degraded: `bg-amber-500/15 text-amber-600 ${SEVERITY_STYLES.high.chip}`,
  Failed: `bg-red-500/15 text-red-600 ${SEVERITY_STYLES.critical.chip}`,
  Disabled: 'bg-slate-500/15 text-slate-500 dark:bg-white/[0.06] dark:text-av-faint',
};

export default function AdminPluginsPage() {
  const [plugins, setPlugins] = useState<Plugin[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Install modal
  const [showInstall, setShowInstall] = useState(false);
  const [installPath, setInstallPath] = useState('');
  const [installing, setInstalling] = useState(false);

  const loadPlugins = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/plugins')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load plugins.');
          return;
        }
        setPlugins(d.data ?? d ?? []);
      })
      .catch(() => setError('Failed to reach the plugin service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { loadPlugins(); }, [loadPlugins]);

  const handleToggle = (name: string, currentState: string) => {
    const action = currentState === 'Disabled' ? 'enable' : 'disable';
    fetch(`/api/plugins/${name}/${action}`, { method: 'POST' })
      .then(r => r.json())
      .then(() => loadPlugins())
      .catch(() => setError(`Failed to ${action} plugin.`));
  };

  const handleUninstall = (name: string) => {
    if (!window.confirm(`Uninstall plugin "${name}"? This cannot be undone.`)) return;
    fetch(`/api/plugins/${name}/uninstall`, { method: 'POST' })
      .then(r => r.json())
      .then(() => loadPlugins())
      .catch(() => setError('Failed to uninstall plugin.'));
  };

  const handleInstall = () => {
    if (!installPath.trim()) return;
    setInstalling(true);
    fetch('/api/plugins/install', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: installPath.trim() }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to install plugin.');
          return;
        }
        setShowInstall(false);
        setInstallPath('');
        loadPlugins();
      })
      .catch(() => setError('Failed to install plugin.'))
      .finally(() => setInstalling(false));
  };

  const healthyCount = plugins.filter(p => p.State === 'Healthy').length;
  const enabledCount = plugins.filter(p => p.State !== 'Disabled').length;

  return (
    <DashboardLayout title="Plugins">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-av-mist">

        {/* Header */}
        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Plugins</h2>
            <p className="text-sm text-slate-500 dark:text-av-faint max-w-xl">
              WASM-based extensions that add tools, automations, and integrations to your organization&apos;s knowledge base.
              {!loading && <span className="ml-1 text-slate-400 dark:text-av-faint">({enabledCount} active, {healthyCount} healthy)</span>}
            </p>
          </div>
          <button
            onClick={() => setShowInstall(true)}
            className="flex items-center gap-2 px-4 py-2 rounded-xl bg-indigo-600 dark:bg-electric hover:bg-indigo-700 dark:hover:bg-electric/90 text-white text-xs font-bold transition shadow-sm dark:shadow-[0_0_16px_rgba(99,102,241,0.3)]"
          >
            <Upload size={14} /> Install Plugin
          </button>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 dark:border-red-500/30 bg-rose-500/10 dark:bg-red-500/10 rounded-xl text-sm text-rose-300 dark:text-red-400">{error}</div>
        )}

        {/* Plugin list */}
        <div className="bg-white/90 dark:bg-av-surface/90 dark:backdrop-blur-xl border border-slate-200 dark:border-white/[0.08] rounded-2xl overflow-hidden dark:shadow-[0_1px_2px_rgba(0,0,0,0.24),0_1px_3px_rgba(0,0,0,0.32)]">
          {loading && (
            <div className="flex items-center justify-center py-12 text-slate-400 dark:text-av-faint">
              <Loader2 size={20} className="animate-spin mr-2" />
              Loading plugins...
            </div>
          )}

          {!loading && plugins.length === 0 && (
            <div className="py-12 text-center text-sm text-slate-500 dark:text-av-faint">
              <Puzzle size={32} className="mx-auto mb-3 text-slate-300 dark:text-white/20" />
              <p>No plugins installed.</p>
              <p className="text-xs text-slate-400 dark:text-av-faint mt-1">Install a WASM plugin to extend your organization&apos;s capabilities.</p>
            </div>
          )}

          {!loading && plugins.length > 0 && (
            <div className="divide-y divide-slate-200 dark:divide-white/[0.06]">
              {plugins.map(p => {
                const manifest = p.Manifest;
                const state = p.State;
                const isDisabled = state === 'Disabled';
                const isFailed = state === 'Failed';
                return (
                  <div
                    key={manifest.Name}
                    className={`p-5 flex flex-col md:flex-row md:items-center gap-4 transition-colors ${
                      isDisabled ? 'opacity-60' : 'hover:bg-slate-50/50 dark:hover:bg-white/[0.03]'
                    }`}
                  >
                    {/* Icon + info */}
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-3 mb-1">
                        <div className="h-9 w-9 rounded-xl bg-indigo-50 dark:bg-electric/15 flex items-center justify-center flex-shrink-0">
                          <Puzzle size={16} className="text-indigo-500 dark:text-electric" />
                        </div>
                        <div className="min-w-0">
                          <h3 className="text-sm font-bold text-slate-800 dark:text-white truncate">
                            {manifest.Name}
                            {manifest.Version && (
                              <span className="ml-2 text-[11px] font-mono text-slate-400 dark:text-av-faint">v{manifest.Version}</span>
                            )}
                          </h3>
                          {manifest.Author && (
                            <p className="text-[11px] text-slate-400 dark:text-av-faint">by {manifest.Author}</p>
                          )}
                        </div>
                      </div>
                      {manifest.Description && (
                        <p className="text-[11px] text-slate-500 dark:text-av-mist mt-1 ml-12 line-clamp-2">
                          {manifest.Description}
                        </p>
                      )}
                      {/* Capabilities & permissions */}
                      {(p.Capabilities.length > 0 || p.Permissions.length > 0) && (
                        <div className="flex flex-wrap gap-1.5 mt-2 ml-12">
                          {p.Capabilities.map(c => (
                            <span key={c} className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-green-50 text-[11px] font-bold text-green-600 ${SEVERITY_STYLES.success.chip}`}>
                              <Wrench size={9} /> {c}
                            </span>
                          ))}
                          {p.Permissions.map(pm => (
                            <span key={pm} className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-amber-50 text-[11px] font-bold text-amber-600 ${SEVERITY_STYLES.high.chip}`}>
                              <Shield size={9} /> {pm}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>

                    {/* State badge + actions */}
                    <div className="flex items-center gap-3 flex-shrink-0">
                      <span className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-bold ${STATE_COLORS[state] || STATE_COLORS.Healthy}`}>
                        {isFailed && <AlertTriangle size={10} />}
                        {state}
                      </span>

                      <button
                        onClick={() => handleToggle(manifest.Name, state)}
                        className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-slate-300/50 dark:border-white/[0.08] text-[11px] font-bold text-slate-500 dark:text-av-faint hover:bg-slate-50 dark:hover:bg-white/[0.06] transition"
                        title={isDisabled ? 'Enable plugin' : 'Disable plugin'}
                      >
                        {isDisabled ? <Power size={11} className="text-green-500 dark:text-av-emerald" /> : <PowerOff size={11} className="text-slate-400 dark:text-av-faint" />}
                        {isDisabled ? 'Enable' : 'Disable'}
                      </button>

                      <button
                        onClick={() => handleUninstall(manifest.Name)}
                        className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-rose-300/50 dark:border-red-500/30 text-rose-500 dark:text-red-400 hover:bg-rose-50 dark:hover:bg-red-500/10 text-[11px] font-bold transition"
                        title="Uninstall plugin"
                      >
                        <Trash2 size={11} />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Install modal */}
        {showInstall && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 backdrop-blur-sm">
            <div className="w-full max-w-md bg-white dark:bg-av-surface-2 dark:backdrop-blur-xl border border-slate-200 dark:border-white/[0.08] rounded-2xl shadow-2xl dark:shadow-[0_4px_16px_rgba(0,0,0,0.35)] p-6 space-y-5">
              <div className="flex items-center justify-between">
                <h3 className="font-display text-lg font-bold text-slate-800 dark:text-white">Install Plugin</h3>
                <button onClick={() => setShowInstall(false)} className="text-slate-400 dark:text-av-faint hover:text-slate-600 dark:hover:text-white transition">
                  <span className="sr-only">Close</span>×
                </button>
              </div>

              <div className="space-y-3">
                <div>
                  <label className="text-[11px] uppercase font-bold text-slate-500 dark:text-av-faint mb-1 block">Plugin Path or URL</label>
                  <input
                    type="text"
                    value={installPath}
                    onChange={e => setInstallPath(e.target.value)}
                    placeholder="e.g. /plugins/my-plugin.wasm or https://..."
                    className="w-full px-3 py-2 rounded-xl border border-slate-300 dark:border-white/[0.08] bg-slate-50 dark:bg-av-canvas text-sm text-slate-700 dark:text-av-mist font-mono focus:outline-none focus:ring-2 focus:ring-indigo-500/30 dark:focus:ring-electric/30"
                  />
                </div>
                <p className="text-[11px] text-slate-400 dark:text-av-faint">
                  Plugins run in a WASM sandbox with resource limits. Only install trusted extensions.
                </p>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  onClick={() => setShowInstall(false)}
                  className="px-4 py-2 rounded-xl border border-slate-300 dark:border-white/[0.08] text-xs font-bold text-slate-500 dark:text-av-faint hover:bg-slate-50 dark:hover:bg-white/[0.05] transition"
                >
                  Cancel
                </button>
                <button
                  onClick={handleInstall}
                  disabled={installing || !installPath.trim()}
                  className="flex items-center gap-2 px-4 py-2 rounded-xl bg-indigo-600 dark:bg-electric hover:bg-indigo-700 dark:hover:bg-electric/90 text-white text-xs font-bold transition shadow-sm dark:shadow-[0_0_16px_rgba(99,102,241,0.3)] disabled:opacity-50"
                >
                  {installing ? <Loader2 size={13} className="animate-spin" /> : <Upload size={13} />}
                  Install
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
