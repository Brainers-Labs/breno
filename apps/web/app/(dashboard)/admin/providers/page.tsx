'use client';

import React, { useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Cpu, Save, Settings, ToggleLeft, ToggleRight } from 'lucide-react';

interface Provider {
  id: string;
  provider_name: string;
  endpoint: string;
  model_name: string;
  embedding_model_name: string;
  temperature: number;
  max_tokens: number;
  enabled: boolean;
  priority: number;
}

export default function AdminProvidersPage() {
  const [providers, setProviders] = useState<Provider[]>([]);
  const [selectedProvider, setSelectedProvider] = useState<Provider | null>(null);
  const [message, setMessage] = useState('');

  useEffect(() => {
    fetchProviders();
  }, []);

  const fetchProviders = () => {
    fetch('/api/providers')
      .then(res => res.json())
      .then(data => {
        if (Array.isArray(data)) {
          setProviders(data);
          if (data.length > 0) setSelectedProvider(data[0]);
        }
      })
      .catch(() => {});
  };

  const handleSave = async () => {
    if (!selectedProvider) return;
    setMessage('');
    try {
      const response = await fetch('/api/providers', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(selectedProvider),
      });
      if (response.ok) {
        setMessage('Provider settings updated successfully!');
        fetchProviders();
      }
    } catch {
      setMessage('Failed to update provider settings.');
    }
  };

  return (
    <DashboardLayout title="AI Providers Config">
      <div className="space-y-8 max-w-6xl mx-auto select-none font-sans text-slate-700 dark:text-slate-300">
        
        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">AI Provider Subsystem</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Configure default and fallback model engines, set temperatures, and prioritize routing rules.
          </p>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          
          <div className="p-5 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-xs uppercase tracking-wider flex items-center gap-1.5 border-b border-slate-200 dark:border-slate-800 pb-2">
              <Cpu size={12} className="text-indigo-400" />
              Active Provider Engines
            </h3>

            <div className="space-y-2">
              {providers.length === 0 && (
                <div className="text-xs text-slate-500">No active custom provider overrides. Using system default (Qwen).</div>
              )}
              {providers.map(p => (
                <button
                  key={p.id}
                  onClick={() => setSelectedProvider(p)}
                  className={`w-full flex items-center justify-between p-3 rounded-xl border transition ${selectedProvider?.id === p.id ? 'border-indigo-500/60 bg-indigo-500/5 text-indigo-300' : 'border-slate-200 dark:border-slate-800 hover:border-slate-400 dark:hover:border-slate-700 bg-slate-50 dark:bg-slate-950/20 text-slate-500 dark:text-slate-400'}`}
                >
                  <span className="font-semibold text-xs">{p.provider_name}</span>
                  <span className={`text-[9px] font-bold px-2 py-0.5 rounded ${p.enabled ? 'bg-emerald-500/10 text-emerald-400' : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-400'}`}>
                    {p.enabled ? 'ACTIVE' : 'INACTIVE'}
                  </span>
                </button>
              ))}
            </div>
          </div>

          {selectedProvider && (
            <div className="lg:col-span-2 p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-5 backdrop-blur-md">
              <div className="flex justify-between items-center border-b border-slate-200 dark:border-slate-800 pb-3">
                <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
                  <Settings size={16} className="text-indigo-400" />
                  Configure: {selectedProvider.provider_name}
                </h3>
                {message && <span className="text-xs text-indigo-400 font-semibold">{message}</span>}
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Gateway Endpoint</label>
                  <input
                    type="text"
                    value={selectedProvider.endpoint}
                    onChange={e => setSelectedProvider({ ...selectedProvider, endpoint: e.target.value })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Active Model Title</label>
                  <input
                    type="text"
                    value={selectedProvider.model_name}
                    onChange={e => setSelectedProvider({ ...selectedProvider, model_name: e.target.value })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Embedding Model Title</label>
                  <input
                    type="text"
                    value={selectedProvider.embedding_model_name}
                    onChange={e => setSelectedProvider({ ...selectedProvider, embedding_model_name: e.target.value })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Temperature</label>
                  <input
                    type="number"
                    step="0.1"
                    min="0"
                    max="1"
                    value={selectedProvider.temperature}
                    onChange={e => setSelectedProvider({ ...selectedProvider, temperature: parseFloat(e.target.value) })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Max Token Output Limit</label>
                  <input
                    type="number"
                    value={selectedProvider.max_tokens}
                    onChange={e => setSelectedProvider({ ...selectedProvider, max_tokens: parseInt(e.target.value) })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="space-y-1.5">
                  <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Routing Priority Level</label>
                  <input
                    type="number"
                    value={selectedProvider.priority}
                    onChange={e => setSelectedProvider({ ...selectedProvider, priority: parseInt(e.target.value) })}
                    className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition"
                  />
                </div>

                <div className="flex items-center gap-3 md:col-span-2 pt-2 border-t border-slate-200 dark:border-slate-800">
                  <button
                    onClick={() => setSelectedProvider({ ...selectedProvider, enabled: !selectedProvider.enabled })}
                    className="text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200 flex items-center gap-1.5 text-xs font-semibold"
                  >
                    {selectedProvider.enabled ? <ToggleRight className="text-indigo-500" size={24} /> : <ToggleLeft className="text-slate-600 dark:text-slate-400" size={24} />}
                    {selectedProvider.enabled ? 'Provider Enabled' : 'Provider Disabled'}
                  </button>
                </div>
              </div>

              <div className="flex justify-end pt-2">
                <button
                  onClick={handleSave}
                  className="flex items-center gap-2 px-4 py-2 bg-indigo-600 hover:bg-indigo-500 text-white font-bold text-xs uppercase tracking-wider rounded-xl transition shadow-lg"
                >
                  <Save size={14} />
                  Save Changes
                </button>
              </div>
            </div>
          )}

        </div>

      </div>
    </DashboardLayout>
  );
}
