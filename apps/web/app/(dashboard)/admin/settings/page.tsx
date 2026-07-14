'use client';

import React, { useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Save, Settings, ShieldAlert, Cpu } from 'lucide-react';

export default function AdminSettingsPage() {
  const [sessionTimeout, setSessionTimeout] = useState('60');
  const [rateLimit, setRateLimit] = useState('100');
  const [allowedDomains, setAllowedDomains] = useState('company.com');
  const [message, setMessage] = useState('');

  useEffect(() => {
    fetch('/api/settings')
      .then(res => res.json())
      .then(data => {
        if (data && typeof data === 'object') {
          if (data.session_timeout) setSessionTimeout(data.session_timeout.toString());
          if (data.rate_limit_rpm) setRateLimit(data.rate_limit_rpm.toString());
          if (data.allowed_domains) setAllowedDomains(data.allowed_domains.toString());
        }
      })
      .catch(() => {});
  }, []);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setMessage('');
    try {
      const response = await fetch('/api/settings', {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          session_timeout: parseInt(sessionTimeout) || 60,
          rate_limit_rpm: parseInt(rateLimit) || 100,
          allowed_domains: allowedDomains,
        }),
      });
      if (response.ok) {
        setMessage('Settings saved successfully!');
      }
    } catch {
      setMessage('Failed to save settings.');
    }
  };

  return (
    <DashboardLayout title="Platform Security Configuration">
      <div className="space-y-8 max-w-4xl mx-auto select-none font-sans text-slate-700 dark:text-slate-300">
        
        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">System Controls & Parameters</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Configure default session properties, HSTS limits, and allowed scopes. Overrides inherit across organization levels.
          </p>
        </div>

        <form onSubmit={handleSave} className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-6 backdrop-blur-md">
          
          <div className="flex justify-between items-center border-b border-slate-200 dark:border-slate-800 pb-3">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
              <Settings size={16} className="text-indigo-400" />
              Inherited Settings Panel
            </h3>
            {message && <span className="text-xs text-indigo-400 font-semibold">{message}</span>}
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
            
            <div className="space-y-1.5">
              <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block flex items-center gap-1">
                <ShieldAlert size={12} className="text-indigo-400" />
                Session Expiration (Minutes)
              </label>
              <input
                type="number"
                value={sessionTimeout}
                onChange={e => setSessionTimeout(e.target.value)}
                className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2.5 rounded-xl text-xs outline-none transition"
              />
            </div>

            <div className="space-y-1.5">
              <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block flex items-center gap-1">
                <Cpu size={12} className="text-indigo-400" />
                Rate Limit per Org (Requests/Min)
              </label>
              <input
                type="number"
                value={rateLimit}
                onChange={e => setRateLimit(e.target.value)}
                className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2.5 rounded-xl text-xs outline-none transition"
              />
            </div>

            <div className="space-y-1.5 md:col-span-2">
              <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Allowed Email Domains</label>
              <input
                type="text"
                value={allowedDomains}
                onChange={e => setAllowedDomains(e.target.value)}
                placeholder="company.com, partner.org"
                className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2.5 rounded-xl text-xs outline-none transition"
              />
              <span className="text-[10px] text-slate-500">Comma-separated email suffixes permitted to join.</span>
            </div>

          </div>

          <div className="flex justify-end pt-3 border-t border-slate-200 dark:border-slate-800">
            <button
              type="submit"
              className="flex items-center gap-2 px-5 py-2.5 bg-indigo-600 hover:bg-indigo-500 text-white font-bold text-xs uppercase tracking-wider rounded-xl transition shadow-lg"
            >
              <Save size={14} />
              Save Configuration
            </button>
          </div>

        </form>

      </div>
    </DashboardLayout>
  );
}
