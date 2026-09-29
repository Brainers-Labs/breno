'use client'

import { useState, useEffect, useCallback, useRef } from 'react'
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

// ─── Per-provider connect forms ──────────────────────────────────────────────
//
// The backend has no generic "credential schema" endpoint — this mirrors
// exactly what each provider's Authenticate/Initialize actually reads
// (apps/api/internal/connector/providers/*.go), since that's the ground
// truth for what a real connection needs.

interface FieldSpec {
  key: string
  label: string
  type?: 'text' | 'password'
  placeholder?: string
  help?: string
}

interface ProviderConnectSpec {
  kind: 'oauth' | 'token' | 'service_account'
  // token/service_account: fields that build the credential payload
  credentialFields?: FieldSpec[]
  // fields required before the connector can ever sync (blocks creation for
  // token-kind providers; for oauth-kind, collected in a follow-up step
  // since the OAuth redirect has no form of its own)
  configFields?: FieldSpec[]
  optionalConfigFields?: FieldSpec[]
}

const PROVIDER_CONNECT: Record<string, ProviderConnectSpec> = {
  github: { kind: 'oauth', configFields: [{ key: 'repository', label: 'Repository', placeholder: 'my-org/my-repo' }] },
  slack: { kind: 'oauth' },
  microsoft_teams: {
    kind: 'oauth',
    configFields: [
      { key: 'team_id', label: 'Team ID' },
      { key: 'channel_id', label: 'Channel ID' },
    ],
  },
  onedrive: { kind: 'oauth' },
  outlook: { kind: 'oauth' },
  sharepoint: {
    kind: 'oauth',
    configFields: [{ key: 'site_id', label: 'Site ID', placeholder: 'contoso.sharepoint.com,guid,guid' }],
  },
  salesforce: { kind: 'oauth' },

  google_drive: {
    kind: 'service_account',
    credentialFields: [{ key: '__raw_json__', label: 'Service Account JSON Key', type: 'password', help: 'Paste the full contents of the JSON key file downloaded from Google Cloud Console.' }],
    optionalConfigFields: [{ key: 'folder_id', label: 'Folder ID (optional, defaults to entire shared drive)' }],
  },
  notion: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Internal Integration Token', type: 'password', help: 'Notion → Settings → Connections → Develop or manage integrations.' }],
  },
  jira: {
    kind: 'token',
    credentialFields: [
      { key: 'email', label: 'Account Email' },
      { key: 'token', label: 'API Token', type: 'password', help: 'id.atlassian.com → Security → API tokens.' },
    ],
    configFields: [{ key: 'base_url', label: 'Site URL', placeholder: 'https://your-domain.atlassian.net' }],
  },
  confluence: {
    kind: 'token',
    credentialFields: [
      { key: 'email', label: 'Account Email' },
      { key: 'token', label: 'API Token', type: 'password', help: 'Same Atlassian API token as Jira.' },
    ],
    configFields: [{ key: 'base_url', label: 'Site URL', placeholder: 'https://your-domain.atlassian.net' }],
  },
  gitlab: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Personal Access Token', type: 'password' }],
    configFields: [{ key: 'project', label: 'Project', placeholder: 'namespace/project' }],
    optionalConfigFields: [{ key: 'base_url', label: 'Self-managed GitLab URL (optional)', placeholder: 'https://gitlab.example.com' }],
  },
  linear: {
    kind: 'token',
    credentialFields: [{ key: 'api_key', label: 'API Key', type: 'password', help: 'Linear → Settings → API → Personal API keys.' }],
  },
  asana: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Personal Access Token', type: 'password' }],
    configFields: [{ key: 'project_gid', label: 'Project GID' }],
  },
  clickup: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'API Token', type: 'password' }],
    configFields: [{ key: 'list_id', label: 'List ID' }],
  },
  hubspot: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Private App Access Token', type: 'password' }],
  },
  zendesk: {
    kind: 'token',
    credentialFields: [
      { key: 'email', label: 'Account Email' },
      { key: 'token', label: 'API Token', type: 'password' },
    ],
    configFields: [{ key: 'subdomain', label: 'Subdomain', placeholder: 'acme (for acme.zendesk.com)' }],
  },
  dropbox: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Access Token', type: 'password', help: 'Generate one for your app in the Dropbox App Console.' }],
    optionalConfigFields: [{ key: 'folder_path', label: 'Folder path (optional, defaults to entire account)', placeholder: '/Team Docs' }],
  },
}

function connectSpecFor(providerName: string): ProviderConnectSpec {
  return PROVIDER_CONNECT[providerName] || { kind: 'token', credentialFields: [{ key: 'token', label: 'Access Token', type: 'password' }] }
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// Connector runtime states don't map cleanly onto the 4-level severity scale
// (components/ui/severity.ts) — nine distinct states vs. four — so this stays
// its own local map, just re-themed onto the same av-* token set for
// consistency rather than forced into an ill-fitting severity bucket.
const STATE_COLORS: Record<string, string> = {
  Healthy:      'bg-emerald-500/15 text-emerald-600 dark:bg-av-emerald/15 dark:text-av-emerald border-emerald-500/30 dark:border-transparent',
  Connected:    'bg-brand-soft-mint/30 text-brand-emerald dark:bg-brand-emerald/20 dark:text-brand-mint border-brand-emerald/30 dark:border-transparent',
  Syncing:      'bg-amber-500/15 text-amber-600 dark:bg-av-amber/15 dark:text-av-amber border-amber-500/30 dark:border-transparent',
  Disconnected: 'bg-slate-200 dark:bg-white/[0.08] text-slate-500 dark:text-av-faint border-slate-300 dark:border-transparent',
  Error:        'bg-red-500/15 text-red-600 dark:bg-red-500/15 dark:text-red-400 border-red-500/30 dark:border-transparent',
  RateLimited:  'bg-orange-500/15 text-orange-600 dark:bg-av-amber/15 dark:text-av-amber border-orange-500/30 dark:border-transparent',
  Expired:      'bg-red-500/15 text-red-600 dark:bg-red-500/15 dark:text-red-400 border-red-500/30 dark:border-transparent',
  Disabled:     'bg-slate-200 dark:bg-white/[0.06] text-slate-500 dark:text-av-faint border-slate-300 dark:border-transparent',
  Connecting:   'bg-brand-soft-mint/30 text-brand-emerald dark:bg-brand-emerald/20 dark:text-brand-mint border-brand-emerald/30 dark:border-transparent',
}

const STATE_DOTS: Record<string, string> = {
  Healthy:   'bg-emerald-400 dark:bg-av-emerald',
  Syncing:   'bg-amber-400 dark:bg-av-amber animate-pulse',
  Error:     'bg-red-400 dark:bg-red-400',
  Connected: 'bg-blue-400 dark:bg-av-cyan',
  default:   'bg-slate-500 dark:bg-av-faint',
}

function StateBadge({ state }: { state: string }) {
  const cls = STATE_COLORS[state] || 'bg-slate-200 dark:bg-white/[0.08] text-slate-500 dark:text-av-faint border-slate-300 dark:border-transparent'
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
  onReconnect,
  isLoading,
}: {
  connector: Connector
  manifest?: ConnectorManifest
  onSync: (id: string) => void
  onDisconnect: (id: string) => void
  onDelete: (id: string) => void
  onReconnect: (connector: Connector) => void
  isLoading: boolean
}) {
  const needsReconnect = ['Disconnected', 'Error', 'Expired'].includes(connector.state)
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
              <p className="text-xs text-slate-500 dark:text-av-faint capitalize">{connector.provider_name.replace(/_/g, ' ')}</p>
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
              <CapBadge label="Webhook" color="emerald" />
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
          {needsReconnect ? (
            <button
              id={`reconnect-btn-${connector.id}`}
              onClick={() => onReconnect(connector)}
              className="flex-1 px-3 py-1.5 rounded-lg text-xs font-medium bg-brand-emerald/15 hover:bg-brand-emerald/30 text-brand-emerald dark:text-brand-mint border border-brand-emerald/30 transition-all"
            >
              ⚡ Reconnect
            </button>
          ) : (
            <button
              id={`sync-btn-${connector.id}`}
              onClick={() => onSync(connector.id)}
              disabled={isLoading || connector.state === 'Syncing' || !connector.enabled}
              className="flex-1 px-3 py-1.5 rounded-lg text-xs font-medium bg-brand-emerald/15 hover:bg-brand-emerald/30 text-brand-emerald dark:text-brand-mint border border-brand-emerald/30 transition-all disabled:opacity-40 disabled:cursor-not-allowed"
            >
              {connector.state === 'Syncing' ? '⟳ Syncing...' : '▶ Sync Now'}
            </button>
          )}
          <button
            id={`disconnect-btn-${connector.id}`}
            onClick={() => onDisconnect(connector.id)}
            className="px-3 py-1.5 rounded-lg text-xs font-medium bg-orange-500/10 hover:bg-orange-500/20 text-orange-600 dark:text-av-amber border border-orange-500/20 transition-all"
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
      <p className="text-[11px] text-slate-500 mb-0.5">{label}</p>
      <p className="text-xs text-slate-700 dark:text-av-mist font-medium truncate">{value}</p>
    </div>
  )
}

function CapBadge({ label, color }: { label: string; color: string }) {
  const colors: Record<string, string> = {
    violet:  'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint border-brand-emerald/20',
    blue:    'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint border-brand-emerald/20',
    emerald: 'bg-emerald-500/10 text-emerald-600 dark:text-av-emerald border-emerald-500/20',
    amber:   'bg-amber-500/10 text-amber-600 dark:text-av-amber border-amber-500/20',
  }
  return (
    <span className={`text-[11px] px-2 py-0.5 rounded-full border font-medium ${colors[color] || colors.blue}`}>
      {label}
    </span>
  )
}

// ─── Catalog Modal ────────────────────────────────────────────────────────────

function CatalogModal({
  manifests,
  onClose,
  onAdd,
  onConnectOAuth,
}: {
  manifests: ConnectorManifest[]
  onClose: () => void
  onAdd: (providerName: string, displayName: string) => void
  onConnectOAuth: (providerName: string) => void
}) {
  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" onClick={onClose}>
      <div
        className="w-full max-w-3xl max-h-[80vh] overflow-y-auto bg-white dark:bg-av-surface border border-slate-200 dark:border-white/10 rounded-2xl shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="sticky top-0 bg-white dark:bg-av-surface border-b border-slate-200 dark:border-white/10 p-6 flex items-center justify-between">
          <div>
            <h2 className="text-xl font-bold text-slate-800 dark:text-white">Connector Catalog</h2>
            <p className="text-sm text-slate-500 dark:text-av-faint mt-0.5">{manifests.length} integrations available</p>
          </div>
          <button onClick={onClose} className="text-slate-500 dark:text-av-faint hover:text-slate-800 dark:hover:text-white transition-colors">✕</button>
        </div>
        <div className="p-6 grid grid-cols-1 sm:grid-cols-2 gap-3">
          {manifests.map((m) => {
            const spec = connectSpecFor(m.provider_name)
            return (
              <div key={m.provider_name}
                className={`flex items-center gap-4 p-4 rounded-xl border border-slate-200 dark:border-white/10 bg-white dark:bg-white/[0.03] transition-all group ${m.implemented ? 'hover:bg-slate-50 dark:hover:bg-white/[0.07] hover:border-brand-emerald/30 cursor-pointer' : 'opacity-60 cursor-not-allowed'}`}
                onClick={() => {
                  if (!m.implemented) return
                  if (spec.kind === 'oauth') onConnectOAuth(m.provider_name)
                  else onAdd(m.provider_name, m.display_name)
                }}
              >
                <ProviderIcon logoUrl={m.logo_url} name={m.display_name} />
                <div className="flex-1 min-w-0">
                  <p className="font-semibold text-sm text-slate-800 dark:text-white">{m.display_name}</p>
                  <p className="text-xs text-slate-500 dark:text-av-faint truncate mt-0.5">{m.description}</p>
                  <p className="text-[11px] text-slate-500 dark:text-av-faint mt-1">v{m.version}</p>
                </div>
                {m.implemented ? (
                  <span className="shrink-0 text-brand-emerald dark:text-brand-mint opacity-0 group-hover:opacity-100 transition-opacity text-sm">
                    {spec.kind === 'oauth' ? 'Connect →' : '+ Add'}
                  </span>
                ) : (
                  <span className="shrink-0 text-[11px] uppercase tracking-wide font-semibold text-slate-400 dark:text-av-faint border border-slate-300 dark:border-white/[0.1] rounded-full px-2 py-0.5">Coming soon</span>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}

// ─── Add Connector Modal (token / service-account providers) ────────────────

function AddConnectorModal({
  providerName,
  displayName,
  onClose,
  onConfirm,
  submitting,
  errorMessage,
}: {
  providerName: string
  displayName: string
  onClose: () => void
  onConfirm: (fields: { name: string; policy: string; credential: Record<string, string>; config: Record<string, string> }) => void
  submitting: boolean
  errorMessage: string | null
}) {
  const spec = connectSpecFor(providerName)
  const [name, setName] = useState(`My ${displayName}`)
  const [policy, setPolicy] = useState('EveryHour')
  const [credential, setCredential] = useState<Record<string, string>>({})
  const [config, setConfig] = useState<Record<string, string>>({})

  const allRequiredFilled =
    (spec.credentialFields || []).every((f) => (credential[f.key] || '').trim() !== '') &&
    (spec.configFields || []).every((f) => (config[f.key] || '').trim() !== '')

  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4" onClick={onClose}>
      <div
        className="w-full max-w-md max-h-[85vh] overflow-y-auto bg-white dark:bg-av-surface border border-slate-200 dark:border-white/10 rounded-2xl shadow-2xl p-6"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 className="text-lg font-bold text-slate-800 dark:text-white mb-1">Connect {displayName}</h3>
        <p className="text-sm text-slate-500 dark:text-av-faint mb-5">
          {spec.kind === 'service_account' ? 'Paste your service account credentials' : 'Enter your credentials to connect'}
        </p>

        <div className="space-y-4">
          <div>
            <label className="block text-xs text-slate-500 dark:text-av-faint mb-1.5 font-medium">Connector Name</label>
            <input
              id="connector-name-input"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-sm text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-av-faint focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
            />
          </div>

          {(spec.credentialFields || []).map((f) => (
            <FormField
              key={f.key}
              field={f}
              value={credential[f.key] || ''}
              onChange={(v) => setCredential((prev) => ({ ...prev, [f.key]: v }))}
            />
          ))}

          {(spec.configFields || []).map((f) => (
            <FormField
              key={f.key}
              field={f}
              value={config[f.key] || ''}
              onChange={(v) => setConfig((prev) => ({ ...prev, [f.key]: v }))}
            />
          ))}
          {(spec.optionalConfigFields || []).map((f) => (
            <FormField
              key={f.key}
              field={f}
              value={config[f.key] || ''}
              onChange={(v) => setConfig((prev) => ({ ...prev, [f.key]: v }))}
            />
          ))}

          <div>
            <label className="block text-xs text-slate-500 dark:text-av-faint mb-1.5 font-medium">Sync Policy</label>
            <select
              id="connector-policy-select"
              value={policy}
              onChange={(e) => setPolicy(e.target.value)}
              className="w-full bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-sm text-slate-800 dark:text-white focus:outline-none focus:border-brand-emerald transition-all"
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

        {errorMessage && (
          <p className="mt-4 text-xs text-red-600 dark:text-red-400 bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
            {errorMessage}
          </p>
        )}

        <div className="flex gap-3 mt-6">
          <button onClick={onClose}
            className="flex-1 px-4 py-2.5 rounded-xl border border-slate-200 dark:border-white/10 text-slate-500 dark:text-av-faint hover:text-slate-800 dark:hover:text-white text-sm transition-all">
            Cancel
          </button>
          <button
            id="confirm-add-connector-btn"
            disabled={!name.trim() || !allRequiredFilled || submitting}
            onClick={() => onConfirm({ name, policy, credential, config })}
            className="flex-1 px-4 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 disabled:cursor-not-allowed text-white text-sm font-medium transition-all">
            {submitting ? 'Connecting…' : 'Connect'}
          </button>
        </div>
      </div>
    </div>
  )
}

function FormField({ field, value, onChange }: { field: FieldSpec; value: string; onChange: (v: string) => void }) {
  if (field.key === '__raw_json__') {
    return (
      <div>
        <label className="block text-xs text-slate-500 dark:text-av-faint mb-1.5 font-medium">{field.label}</label>
        <textarea
          rows={6}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={'{\n  "type": "service_account",\n  "client_email": "...",\n  "private_key": "..."\n}'}
          className="w-full bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-xs font-mono text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-av-faint focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
        />
        {field.help && <p className="text-[11px] text-slate-500 dark:text-av-faint mt-1">{field.help}</p>}
      </div>
    )
  }
  return (
    <div>
      <label className="block text-xs text-slate-500 dark:text-av-faint mb-1.5 font-medium">{field.label}</label>
      <input
        type={field.type || 'text'}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={field.placeholder}
        className="w-full bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/10 rounded-xl px-4 py-2.5 text-sm text-slate-800 dark:text-white placeholder:text-slate-400 dark:placeholder:text-av-faint focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
      />
      {field.help && <p className="text-[11px] text-slate-500 dark:text-av-faint mt-1">{field.help}</p>}
    </div>
  )
}

// ─── Finish Setup Modal (post-OAuth required config) ─────────────────────────

function FinishSetupModal({
  connector,
  fields,
  onClose,
  onConfirm,
  submitting,
  errorMessage,
}: {
  connector: Connector
  fields: FieldSpec[]
  onClose: () => void
  onConfirm: (config: Record<string, string>) => void
  submitting: boolean
  errorMessage: string | null
}) {
  const [config, setConfig] = useState<Record<string, string>>({})
  const allFilled = fields.every((f) => (config[f.key] || '').trim() !== '')

  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm z-50 flex items-center justify-center p-4">
      <div className="w-full max-w-md bg-white dark:bg-av-surface border border-slate-200 dark:border-white/10 rounded-2xl shadow-2xl p-6">
        <h3 className="text-lg font-bold text-slate-800 dark:text-white mb-1">Finish setting up {connector.name}</h3>
        <p className="text-sm text-slate-500 dark:text-av-faint mb-5">
          Connected — one more thing before it can sync.
        </p>
        <div className="space-y-4">
          {fields.map((f) => (
            <FormField key={f.key} field={f} value={config[f.key] || ''} onChange={(v) => setConfig((prev) => ({ ...prev, [f.key]: v }))} />
          ))}
        </div>
        {errorMessage && (
          <p className="mt-4 text-xs text-red-600 dark:text-red-400 bg-red-500/10 border border-red-500/20 rounded-lg px-3 py-2">
            {errorMessage}
          </p>
        )}
        <div className="flex gap-3 mt-6">
          <button onClick={onClose}
            className="flex-1 px-4 py-2.5 rounded-xl border border-slate-200 dark:border-white/10 text-slate-500 dark:text-av-faint hover:text-slate-800 dark:hover:text-white text-sm transition-all">
            Later
          </button>
          <button
            disabled={!allFilled || submitting}
            onClick={() => onConfirm(config)}
            className="flex-1 px-4 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 disabled:cursor-not-allowed text-white text-sm font-medium transition-all">
            {submitting ? 'Saving…' : 'Save'}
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
  const [reconnectTarget, setReconnectTarget] = useState<Connector | null>(null)
  const [finishSetup, setFinishSetup] = useState<{ connector: Connector; fields: FieldSpec[] } | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [toast, setToast] = useState<{ message: string; type: 'success' | 'error' } | null>(null)
  const oauthParamsHandled = useRef(false)

  const showToast = (message: string, type: 'success' | 'error' = 'success') => {
    setToast({ message, type })
    setTimeout(() => setToast(null), 3500)
  }

  const fetchConnectors = useCallback(async (): Promise<Connector[]> => {
    try {
      const res = await fetch('/api/connectors')
      const data = await res.json()
      const list: Connector[] = data.data || []
      setConnectors(list)
      return list
    } catch {
      showToast('Failed to load connectors', 'error')
      return []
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

  // Handle the redirect back from a completed (or failed) OAuth flow —
  // Callback on the Go API lands the browser here with ?oauth_success=<provider>
  // or ?oauth_error=<reason>.
  useEffect(() => {
    if (oauthParamsHandled.current) return
    const params = new URLSearchParams(window.location.search)
    const success = params.get('oauth_success')
    const error = params.get('oauth_error')
    if (!success && !error) return
    oauthParamsHandled.current = true

    if (error) {
      showToast(`Connection failed: ${error.replace(/\+/g, ' ')}`, 'error')
    } else if (success) {
      const spec = connectSpecFor(success)
      showToast(`${success.replace(/_/g, ' ')} connected`)
      if (spec.configFields && spec.configFields.length > 0) {
        fetchConnectors().then((list) => {
          const justConnected = list
            .filter((c) => c.provider_name === success)
            .sort((a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime())[0]
          if (justConnected) setFinishSetup({ connector: justConnected, fields: spec.configFields! })
        })
      }
    }
    window.history.replaceState({}, '', window.location.pathname)
  }, [fetchConnectors])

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

  const handleConnectOAuth = (providerName: string) => {
    setShowCatalog(false)
    // A real page navigation, not fetch — this ends on the provider's own
    // consent screen and comes back via a server-side redirect.
    window.location.assign(`/api/connectors/oauth/${providerName}/authorize`)
  }

  const handleReconnect = (connector: Connector) => {
    const spec = connectSpecFor(connector.provider_name)
    if (spec.kind === 'oauth') {
      handleConnectOAuth(connector.provider_name)
    } else {
      setReconnectTarget(connector)
    }
  }

  // Only ever called for token/service_account providers — OAuth ones go
  // straight through handleConnectOAuth and never reach a credential form.
  // Returns the credential as a plain object; each call site below
  // serializes it differently because the two backend endpoints disagree
  // on the wire shape: CreateConnector's embedded `credential.payload` is
  // Go's json.RawMessage (wants a nested JSON *object*), while the
  // standalone POST /credentials endpoint's `payload` is a plain Go string
  // field (wants the JSON-encoded *string* of that same object).
  const buildCredentialPayload = (providerName: string, credential: Record<string, string>): { authType: string; credentialObject: Record<string, unknown> } | { error: string } => {
    const spec = connectSpecFor(providerName)
    if (spec.kind === 'service_account') {
      try {
        return { authType: 'service_account', credentialObject: JSON.parse(credential.__raw_json__ || '{}') }
      } catch {
        return { error: 'That does not look like valid JSON — paste the full contents of the key file.' }
      }
    }
    const authType = providerName === 'linear' ? 'api_key' : 'pat'
    return { authType, credentialObject: credential }
  }

  const handleAddConnector = async (fields: { name: string; policy: string; credential: Record<string, string>; config: Record<string, string> }) => {
    if (!addTarget) return
    const built = buildCredentialPayload(addTarget.providerName, fields.credential)
    if ('error' in built) {
      setFormError(built.error)
      return
    }
    setSubmitting(true)
    setFormError(null)
    try {
      const res = await fetch('/api/connectors', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: fields.name,
          provider_name: addTarget.providerName,
          sync_policy: fields.policy,
          config: Object.keys(fields.config).length > 0 ? fields.config : undefined,
          credential: { auth_type: built.authType, payload: built.credentialObject },
        }),
      })
      const data = await res.json()
      if (data.success) {
        setConnectors(prev => [data.data, ...prev])
        showToast(`${fields.name} connected`)
        setAddTarget(null)
      } else {
        setFormError(data.error?.message || data.error || 'Failed to connect — check your credentials')
      }
    } catch {
      setFormError('Failed to connect — network error')
    } finally {
      setSubmitting(false)
    }
  }

  const handleReconnectSubmit = async (fields: { name: string; policy: string; credential: Record<string, string>; config: Record<string, string> }) => {
    if (!reconnectTarget) return
    const built = buildCredentialPayload(reconnectTarget.provider_name, fields.credential)
    if ('error' in built) {
      setFormError(built.error)
      return
    }
    setSubmitting(true)
    setFormError(null)
    try {
      if (Object.keys(fields.config).length > 0) {
        await fetch(`/api/connectors/${reconnectTarget.id}/config`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ config: fields.config }),
        })
      }
      const res = await fetch(`/api/connectors/${reconnectTarget.id}/credentials`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ auth_type: built.authType, payload: JSON.stringify(built.credentialObject) }),
      })
      const data = await res.json()
      if (data.success) {
        showToast(`${reconnectTarget.name} reconnected`)
        setReconnectTarget(null)
        fetchConnectors()
      } else {
        setFormError(data.error?.message || data.error || 'Failed to reconnect — check your credentials')
      }
    } catch {
      setFormError('Failed to reconnect — network error')
    } finally {
      setSubmitting(false)
    }
  }

  const handleFinishSetup = async (config: Record<string, string>) => {
    if (!finishSetup) return
    setSubmitting(true)
    setFormError(null)
    try {
      const res = await fetch(`/api/connectors/${finishSetup.connector.id}/config`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ config }),
      })
      const data = await res.json()
      if (data.success) {
        showToast('Setup complete')
        setFinishSetup(null)
        fetchConnectors()
      } else {
        setFormError(data.error?.message || data.error || 'Failed to save — check the values')
      }
    } catch {
      setFormError('Failed to save — network error')
    } finally {
      setSubmitting(false)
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
              Connector<span className="text-brand-emerald dark:text-brand-mint">s</span>
            </h1>
            <p className="text-slate-500 dark:text-av-faint mt-1">
              Manage enterprise integrations — {manifests.length} providers registered
            </p>
          </div>
          <button
            id="add-connector-btn"
            onClick={() => setShowCatalog(true)}
            className="flex items-center gap-2 px-5 py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl font-medium text-sm transition-all shadow-lg shadow-brand-emerald/20 hover:shadow-brand-emerald/30"
          >
            <span className="text-lg leading-none">+</span>
            Add Connector
          </button>
        </div>

        {/* Stats */}
        <div className="flex gap-3 mb-8">
          <StatCard label="Total" value={stats.total} color="text-slate-800 dark:text-white" />
          <StatCard label="Healthy" value={stats.healthy} color="text-emerald-500 dark:text-av-emerald" />
          <StatCard label="Syncing" value={stats.syncing} color="text-amber-500 dark:text-av-amber" />
          <StatCard label="Issues" value={stats.errors} color="text-red-500 dark:text-red-400" />
        </div>

        {/* Grid */}
        {loading ? (
          <div className="flex items-center justify-center py-32">
            <div className="flex flex-col items-center gap-4">
              <div className="w-10 h-10 rounded-full border-2 border-brand-emerald border-t-transparent animate-spin" />
              <p className="text-slate-500 dark:text-av-faint text-sm">Loading connectors...</p>
            </div>
          </div>
        ) : connectors.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-32 text-center">
            <div className="w-20 h-20 rounded-2xl bg-brand-soft-mint/30 border border-brand-emerald/20 flex items-center justify-center text-4xl mb-5">
              🔌
            </div>
            <h3 className="text-xl font-semibold text-slate-800 dark:text-white mb-2">No Connectors Yet</h3>
            <p className="text-slate-500 dark:text-av-faint text-sm max-w-sm mb-6">
              Connect your enterprise tools to start building a living knowledge base.
            </p>
            <button
              onClick={() => setShowCatalog(true)}
              className="px-6 py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl font-medium text-sm transition-all"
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
                onReconnect={handleReconnect}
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
            setFormError(null)
            setAddTarget({ providerName, displayName })
          }}
          onConnectOAuth={handleConnectOAuth}
        />
      )}
      {addTarget && (
        <AddConnectorModal
          providerName={addTarget.providerName}
          displayName={addTarget.displayName}
          onClose={() => setAddTarget(null)}
          onConfirm={handleAddConnector}
          submitting={submitting}
          errorMessage={formError}
        />
      )}
      {reconnectTarget && (
        <AddConnectorModal
          providerName={reconnectTarget.provider_name}
          displayName={reconnectTarget.name}
          onClose={() => setReconnectTarget(null)}
          onConfirm={handleReconnectSubmit}
          submitting={submitting}
          errorMessage={formError}
        />
      )}
      {finishSetup && (
        <FinishSetupModal
          connector={finishSetup.connector}
          fields={finishSetup.fields}
          onClose={() => setFinishSetup(null)}
          onConfirm={handleFinishSetup}
          submitting={submitting}
          errorMessage={formError}
        />
      )}

      {/* Toast */}
      {toast && (
        <div className={`fixed bottom-6 right-6 z-50 flex items-center gap-3 px-5 py-3.5 rounded-xl border shadow-2xl transition-all duration-300 ${
          toast.type === 'success'
            ? 'bg-emerald-50 dark:bg-av-emerald/15 border-emerald-500/30 text-emerald-700 dark:text-av-emerald'
            : 'bg-red-50 dark:bg-red-500/15 border-red-500/30 text-red-700 dark:text-red-400'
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
