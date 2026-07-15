'use client'

import { useState, useEffect, useCallback } from 'react'
import { DashboardLayout } from '@/components/layout/dashboard-layout'

// ─── Types ────────────────────────────────────────────────────────────────────

interface ConnectorCapabilities {
  supports_oauth: boolean
  supports_polling: boolean
  supports_webhook: boolean
  supports_realtime: boolean
  supports_incremental: boolean
  supports_attachments: boolean
}

interface ConnectorManifest {
  provider_name: string
  display_name: string
  version: string
  description: string
  logo_url: string
  capabilities: ConnectorCapabilities
  implemented?: boolean
}

interface Connector {
  id: string
  name: string
  provider_name: string
  state: string
  sync_policy: string
  enabled: boolean
  created_at: string
  updated_at: string
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

const STATE_COLORS: Record<string, string> = {
  Healthy:      'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/30',
  Connected:    'bg-blue-500/15 text-blue-600 dark:text-blue-400 border-blue-500/30',
  Syncing:      'bg-amber-500/15 text-amber-600 dark:text-amber-400 border-amber-500/30',
  Disconnected: 'bg-slate-200 dark:bg-slate-500/20 text-slate-500 dark:text-slate-400 border-slate-300 dark:border-slate-500/30',
  Error:        'bg-red-500/15 text-red-600 dark:text-red-400 border-red-500/30',
  RateLimited:  'bg-orange-500/15 text-orange-600 dark:text-orange-400 border-orange-500/30',
  Expired:      'bg-red-500/15 text-red-600 dark:text-red-400 border-red-500/30',
  Disabled:     'bg-slate-200 dark:bg-slate-700/40 text-slate-500 border-slate-300 dark:border-slate-700/30',
  Connecting:   'bg-blue-500/15 text-blue-600 dark:text-blue-300 border-blue-500/30',
}

const STATE_DOTS: Record<string, string> = {
  Healthy:   'bg-emerald-400',
  Syncing:   'bg-amber-400 animate-pulse',
  Error:     'bg-red-400',
  Connected: 'bg-blue-400',
  default:   'bg-slate-500',
}

function StateBadge({ state }: { state: string }) {
  const cls = STATE_COLORS[state] || 'bg-slate-200 dark:bg-slate-500/20 text-slate-500 dark:text-slate-400 border-slate-300 dark:border-slate-500/30'
  const dot = STATE_DOTS[state] || STATE_DOTS.default
  return (
    <span className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border text-xs font-medium ${cls}`}>
      <span className={`w-1.5 h-1.5 rounded-full ${dot}`} />
      {state}
    </span>
  )
}

function ProviderIcon({ logoUrl, name }: { logoUrl: string; name: string }) {
  return (
    <div className="w-10 h-10 rounded-xl bg-slate-100 dark:bg-white/5 border border-slate-200 dark:border-white/10 flex items-center justify-center overflow-hidden">
      {logoUrl ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={logoUrl} alt={name} className="w-6 h-6 object-contain" onError={(e) => {
          (e.currentTarget as HTMLImageElement).style.display = 'none'
        }} />
      ) : (
        <span className="text-lg">🔌</span>
      )}
    </div>
  )
}

// ─── Connector Card ───────────────────────────────────────────────────────────

function ConnectorCard({
  connector,
  manifest,
  onSync,
  onDisconnect,
  onDelete,
  isLoading,
}: {
  connector: Connector
  manifest?: ConnectorManifest
  onSync: (id: string) => void
  onDisconnect: (id: string) => void
  onDelete: (id: string) => void
  isLoading: boolean
}) {
  return (
    <div className="connector-card group relative rounded-2xl border border-slate-200 dark:border-white/10 bg-white/90 dark:bg-white/[0.03] hover:border-slate-300 dark:hover:border-white/20 backdrop-blur-md transition-all duration-300 overflow-hidden">
      {/* Shimmer gradient on hover */}
      <div className="absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity duration-500 pointer-events-none"
        style={{ background: 'radial-gradient(circle at 50% 0%, rgba(139,92,246,0.08) 0%, transparent 60%)' }} />

      <div className="p-5">
        {/* Header */}
        <div className="flex items-start justify-between mb-4">
          <div className="flex items-center gap-3">
            <ProviderIcon logoUrl={manifest?.logo_url || ''} name={connector.provider_name} />
            <div>
              <p className="font-semibold text-slate-800 dark:text-white text-sm">{connector.name}</p>
              <p className="text-xs text-slate-500 dark:text-slate-400 capitalize">{connector.provider_name.replace(/_/g, ' ')}</p>
            </div>
          </div>
          <StateBadge state={connector.state} />
        </div>

        {/* Info grid */}
        <div className="grid grid-cols-2 gap-2 mb-4">
          <InfoPill label="Sync Policy" value={connector.sync_policy.replace(/([A-Z])/g, ' $1').trim()} />
          <InfoPill label="Version" value={manifest?.version || '—'} />
        </div>

        {/* Capabilities */}
        {manifest && (
          <div className="flex flex-wrap gap-1.5 mb-4">
            {manifest.capabilities.supports_webhook && (
              <CapBadge label="Webhook" color="violet" />
            )}
            {manifest.capabilities.supports_incremental && (
              <CapBadge label="Incremental" color="blue" />
            )}
            {manifest.capabilities.supports_attachments && (
              <CapBadge label="Attachments" color="emerald" />
            )}
            {manifest.capabilities.supports_realtime && (
              <CapBadge label="Realtime" color="amber" />
            )}
          </div>
        )}

        {/* Actions */}
        <div className="flex items-center gap-2 pt-3 border-t border-slate-200 dark:border-white/5">
          <button
            id={`sync-btn-${connector.id}`}
            onClick={() => onSync(connector.id)}
            disabled={isLoading || connector.state === 'Syncing' || !connector.enabled}
            className="flex-1 px-3 py-1.5 rounded-lg text-xs font-medium bg-violet-600/15 hover:bg-violet-600/30 text-violet-600 dark:text-violet-300 border border-violet-500/30 transition-all disabled:opacity-40 disabled:cursor-not-allowed"
          >
            {connector.state === 'Syncing' ? '⟳ Syncing...' : '▶ Sync Now'}
          </button>
          <button
            id={`disconnect-btn-${connector.id}`}
            onClick={() => onDisconnect(connector.id)}
            className="px-3 py-1.5 rounded-lg text-xs font-medium bg-orange-500/10 hover:bg-orange-500/20 text-orange-600 dark:text-orange-400 border border-orange-500/20 transition-all"
          >
            Disconnect
          </button>
          <button
            id={`delete-btn-${connector.id}`}
            onClick={() => onDelete(connector.id)}
            className="px-3 py-1.5 rounded-lg text-xs font-medium bg-red-500/10 hover:bg-red-500/20 text-red-600 dark:text-red-400 border border-red-500/20 transition-all"
          >
            ✕
          </button>
        </div>
      </div>
    </div>
  )
}

function InfoPill({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-slate-100 dark:bg-white/[0.04] rounded-lg px-3 py-1.5">
      <p className="text-[10px] text-slate-500 mb-0.5">{label}</p>
      <p className="text-xs text-slate-700 dark:text-slate-300 font-medium truncate">{value}</p>
    </div>
  )
}

function CapBadge({ label, color }: { label: string; color: string }) {
  const colors: Record<string, string> = {
    violet:  'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/20',
    blue:    'bg-blue-500/10 text-blue-600 dark:text-blue-400 border-blue-500/20',
    emerald: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20',
    amber:   'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/20',
  }
  return (
    <span className={`text-[10px] px-2 py-0.5 rounded-full border font-medium ${colors[color] || colors.blue}`}>
      {label}
    </span>
  )
}

// ─── Catalog Modal ────────────────────────────────────────────────────────────

function CatalogModal({
  manifests,
  onClose,
  onAdd,
}: {
  manifests: ConnectorManifest[]
  onClose: () => void
  onAdd: (providerName: string, displayName: string) => void
}) {
  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" onClick={onClose}>
      <div
        className="w-full max-w-3xl max-h-[80vh] overflow-y-auto bg-white dark:bg-slate-900 border border-slate-200 dark:border-white/10 rounded-2xl shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="sticky top-0 bg-white dark:bg-slate-900 border-b border-slate-200 dark:border-white/10 p-6 flex items-center justify-between">
          <div>
            <h2 className="text-xl font-bold text-slate-800 dark:text-white">Connector Catalog</h2>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-0.5">{manifests.length} integrations available</p>
          </div>
          <button onClick={onClose} className="text-slate-500 dark:text-slate-400 hover:text-slate-800 dark:hover:text-white transition-colors">✕</button>
        </div>
        <div className="p-6 grid grid-cols-1 sm:grid-cols-2 gap-3">
          {manifests.map((m) => (
            <div key={m.provider_name}
              className={`flex items-center gap-4 p-4 rounded-xl border border-slate-200 dark:border-white/10 bg-white dark:bg-white/[0.03] transition-all group ${m.implemented ? 'hover:bg-slate-50 dark:hover:bg-white/[0.07] hover:border-violet-500/30 cursor-pointer' : 'opacity-60 cursor-not-allowed'}`}
              onClick={() => m.implemented && onAdd(m.provider_name, m.display_name)}
            >
              <ProviderIcon logoUrl={m.logo_url} name={m.display_name} />
              <div className="flex-1 min-w-0">
                <p className="font-semibold text-sm text-slate-800 dark:text-white">{m.display_name}</p>
                <p className="text-xs text-slate-500 dark:text-slate-400 truncate mt-0.5">{m.description}</p>
                <p className="text-[10px] text-slate-500 dark:text-slate-400 mt-1">v{m.version}</p>
              </div>
              {m.implemented ? (
                <span className="text-violet-500 dark:text-violet-400 opacity-0 group-hover:opacity-100 transition-opacity text-sm">+ Add</span>
              ) : (
                <span className="shrink-0 text-[10px] uppercase tracking-wide font-semibold text-slate-400 dark:text-slate-500 border border-slate-300 dark:border-slate-600 rounded-full px-2 py-0.5">Coming soon</span>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

// ─── Add Connector Modal ──────────────────────────────────────────────────────

function AddConnectorModal({
  displayName,
  onClose,
  onConfirm,
}: {
  displayName: string
  onClose: () => void
  onConfirm: (name: string, policy: string) => void
}) {
  const [name, setName] = useState(`My ${displayName}`)
  const [policy, setPolicy] = useState('EveryHour')

  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" onClick={onClose}>
      <div
        className="w-full max-w-md bg-white dark:bg-slate-900 border border-slate-200 dark:border-white/10 rounded-2xl shadow-2xl p-6"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 className="text-lg font-bold text-slate-800 dark:text-white mb-1">Connect {displayName}</h3>
        <p className="text-sm text-slate-500 dark:text-slate-400 mb-5">Configure your new connector</p>

        <div className="space-y-4">
          <div>
            <label className="block text-xs text-slate-500 dark:text-slate-400 mb-1.5 font-medium">Connector Name</label>
            <input
              id="connector-name-input"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-sm text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-slate-500 focus:outline-none focus:border-violet-500/50 focus:ring-1 focus:ring-violet-500/20 transition-all"
            />
          </div>
          <div>
            <label className="block text-xs text-slate-500 dark:text-slate-400 mb-1.5 font-medium">Sync Policy</label>
            <select
              id="connector-policy-select"
              value={policy}
              onChange={(e) => setPolicy(e.target.value)}
              className="w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-sm text-slate-800 dark:text-white focus:outline-none focus:border-violet-500/50 transition-all"
            >
              <option value="Realtime">Realtime</option>
              <option value="EveryMinute">Every Minute</option>
              <option value="EveryHour">Every Hour</option>
              <option value="EveryDay">Every Day</option>
              <option value="ManualOnly">Manual Only</option>
              <option value="WebhookOnly">Webhook Only</option>
              <option value="Disabled">Disabled</option>
            </select>
          </div>
        </div>

        <div className="flex gap-3 mt-6">
          <button onClick={onClose}
            className="flex-1 px-4 py-2.5 rounded-xl border border-slate-200 dark:border-white/10 text-slate-500 dark:text-slate-400 hover:text-slate-800 dark:hover:text-white text-sm transition-all">
            Cancel
          </button>
          <button
            id="confirm-add-connector-btn"
            onClick={() => onConfirm(name, policy)}
            className="flex-1 px-4 py-2.5 rounded-xl bg-violet-600 hover:bg-violet-500 text-white text-sm font-medium transition-all">
            Add Connector
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── Stats Bar ────────────────────────────────────────────────────────────────

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <div className="flex-1 bg-white/90 dark:bg-white/[0.03] border border-slate-200 dark:border-white/10 rounded-xl px-4 py-3 backdrop-blur-md">
      <p className={`text-2xl font-bold ${color}`}>{value}</p>
      <p className="text-xs text-slate-500 mt-0.5">{label}</p>
    </div>
  )
}

// ─── Main Page ────────────────────────────────────────────────────────────────

export default function ConnectorsPage() {
  const [connectors, setConnectors] = useState<Connector[]>([])
  const [manifests, setManifests] = useState<ConnectorManifest[]>([])
  const [loading, setLoading] = useState(true)
  const [syncingId, setSyncingId] = useState<string | null>(null)
  const [showCatalog, setShowCatalog] = useState(false)
  const [addTarget, setAddTarget] = useState<{ providerName: string; displayName: string } | null>(null)
  const [toast, setToast] = useState<{ message: string; type: 'success' | 'error' } | null>(null)

  const showToast = (message: string, type: 'success' | 'error' = 'success') => {
    setToast({ message, type })
    setTimeout(() => setToast(null), 3500)
  }

  const fetchConnectors = useCallback(async () => {
    try {
      const res = await fetch('/api/connectors')
      const data = await res.json()
      setConnectors(data.data || [])
    } catch {
      showToast('Failed to load connectors', 'error')
    } finally {
      setLoading(false)
    }
  }, [])

  const fetchCatalog = useCallback(async () => {
    try {
      const res = await fetch('/api/connectors/catalog')
      const data = await res.json()
      setManifests(data.data || [])
    } catch {
      /* silent */
    }
  }, [])

  useEffect(() => {
    fetchConnectors()
    fetchCatalog()
  }, [fetchConnectors, fetchCatalog])

  const handleSync = async (id: string) => {
    setSyncingId(id)
    try {
      const res = await fetch(`/api/connectors/${id}/sync`, { method: 'POST' })
      const data = await res.json()
      if (data.success) {
        showToast('Sync job queued successfully')
        setConnectors(prev => prev.map(c => c.id === id ? { ...c, state: 'Syncing' } : c))
        // Sync runs async; failures used to land only in server logs.
        // Re-check shortly and say so out loud if it went to Error.
        setTimeout(async () => {
          try {
            const chk = await fetch('/api/connectors')
            const fresh = await chk.json()
            if (fresh.success) {
              setConnectors(fresh.data)
              const c = (fresh.data as Connector[]).find(x => x.id === id)
              if (c?.state === 'Error') showToast(`${c.name}: sync failed — open its logs for the reason`, 'error')
              else if (c?.state === 'Healthy') showToast(`${c.name}: sync completed`)
            }
          } catch { /* next manual refresh will show it */ }
        }, 6000)
      } else {
        showToast(data.error || 'Failed to trigger sync', 'error')
      }
    } catch {
      showToast('Failed to trigger sync', 'error')
    } finally {
      setSyncingId(null)
    }
  }

  const handleDisconnect = async (id: string) => {
    try {
      await fetch(`/api/connectors/${id}/disconnect`, { method: 'POST' })
      setConnectors(prev => prev.map(c => c.id === id ? { ...c, state: 'Disconnected' } : c))
      showToast('Connector disconnected')
    } catch {
      showToast('Failed to disconnect', 'error')
    }
  }

  const handleDelete = async (id: string) => {
    if (!confirm('Delete this connector? This cannot be undone.')) return
    try {
      await fetch(`/api/connectors/${id}`, { method: 'DELETE' })
      setConnectors(prev => prev.filter(c => c.id !== id))
      showToast('Connector deleted')
    } catch {
      showToast('Failed to delete connector', 'error')
    }
  }

  const handleAddConnector = async (name: string, policy: string) => {
    if (!addTarget) return
    try {
      const res = await fetch('/api/connectors', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name,
          provider_name: addTarget.providerName,
          sync_policy: policy,
        }),
      })
      const data = await res.json()
      if (data.success) {
        setConnectors(prev => [data.data, ...prev])
        showToast(`${name} connector added`)
      } else {
        showToast(data.error || 'Failed to add connector', 'error')
      }
    } catch {
      showToast('Failed to add connector', 'error')
    } finally {
      setAddTarget(null)
      setShowCatalog(false)
    }
  }

  const manifestMap = Object.fromEntries(manifests.map(m => [m.provider_name, m]))

  const stats = {
    total: connectors.length,
    healthy: connectors.filter(c => c.state === 'Healthy' || c.state === 'Connected').length,
    syncing: connectors.filter(c => c.state === 'Syncing').length,
    errors: connectors.filter(c => c.state === 'Error' || c.state === 'Expired' || c.state === 'RateLimited').length,
  }

  return (
    <DashboardLayout title="Connectors">
      <div className="max-w-7xl mx-auto">
        {/* Header */}
        <div className="flex items-start justify-between mb-8">
          <div>
            <h1 className="text-3xl font-bold text-slate-800 dark:text-white tracking-tight">
              Connector<span className="text-violet-500 dark:text-violet-400">s</span>
            </h1>
            <p className="text-slate-500 dark:text-slate-400 mt-1">
              Manage enterprise integrations — {manifests.length} providers registered
            </p>
          </div>
          <button
            id="add-connector-btn"
            onClick={() => setShowCatalog(true)}
            className="flex items-center gap-2 px-5 py-2.5 bg-violet-600 hover:bg-violet-500 text-white rounded-xl font-medium text-sm transition-all shadow-lg shadow-violet-500/20 hover:shadow-violet-500/30"
          >
            <span className="text-lg leading-none">+</span>
            Add Connector
          </button>
        </div>

        {/* Stats */}
        <div className="flex gap-3 mb-8">
          <StatCard label="Total" value={stats.total} color="text-slate-800 dark:text-white" />
          <StatCard label="Healthy" value={stats.healthy} color="text-emerald-500 dark:text-emerald-400" />
          <StatCard label="Syncing" value={stats.syncing} color="text-amber-500 dark:text-amber-400" />
          <StatCard label="Issues" value={stats.errors} color="text-red-500 dark:text-red-400" />
        </div>

        {/* Grid */}
        {loading ? (
          <div className="flex items-center justify-center py-32">
            <div className="flex flex-col items-center gap-4">
              <div className="w-10 h-10 rounded-full border-2 border-violet-500 border-t-transparent animate-spin" />
              <p className="text-slate-500 dark:text-slate-400 text-sm">Loading connectors...</p>
            </div>
          </div>
        ) : connectors.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-32 text-center">
            <div className="w-20 h-20 rounded-2xl bg-violet-500/10 border border-violet-500/20 flex items-center justify-center text-4xl mb-5">
              🔌
            </div>
            <h3 className="text-xl font-semibold text-slate-800 dark:text-white mb-2">No Connectors Yet</h3>
            <p className="text-slate-500 dark:text-slate-400 text-sm max-w-sm mb-6">
              Connect your enterprise tools to start building a living knowledge base.
            </p>
            <button
              onClick={() => setShowCatalog(true)}
              className="px-6 py-2.5 bg-violet-600 hover:bg-violet-500 text-white rounded-xl font-medium text-sm transition-all"
            >
              Browse Catalog
            </button>
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
            {connectors.map((c) => (
              <ConnectorCard
                key={c.id}
                connector={c}
                manifest={manifestMap[c.provider_name]}
                onSync={handleSync}
                onDisconnect={handleDisconnect}
                onDelete={handleDelete}
                isLoading={syncingId === c.id}
              />
            ))}
          </div>
        )}
      </div>

      {/* Modals */}
      {showCatalog && (
        <CatalogModal
          manifests={manifests}
          onClose={() => setShowCatalog(false)}
          onAdd={(providerName, displayName) => {
            setShowCatalog(false)
            setAddTarget({ providerName, displayName })
          }}
        />
      )}
      {addTarget && (
        <AddConnectorModal
          displayName={addTarget.displayName}
          onClose={() => setAddTarget(null)}
          onConfirm={handleAddConnector}
        />
      )}

      {/* Toast */}
      {toast && (
        <div className={`fixed bottom-6 right-6 z-50 flex items-center gap-3 px-5 py-3.5 rounded-xl border shadow-2xl transition-all duration-300 ${
          toast.type === 'success'
            ? 'bg-emerald-50 dark:bg-emerald-900/90 border-emerald-500/30 text-emerald-700 dark:text-emerald-300'
            : 'bg-red-50 dark:bg-red-900/90 border-red-500/30 text-red-700 dark:text-red-300'
        }`}>
          <span>{toast.type === 'success' ? '✓' : '⚠'}</span>
          <span className="text-sm font-medium">{toast.message}</span>
        </div>
      )}

      <style jsx>{`
        .connector-card {
          transform: translateY(0);
          transition: transform 0.2s ease, box-shadow 0.2s ease;
        }
        .connector-card:hover {
          transform: translateY(-2px);
          box-shadow: 0 20px 40px rgba(0, 0, 0, 0.15);
        }
      `}</style>
    </DashboardLayout>
  )
}
