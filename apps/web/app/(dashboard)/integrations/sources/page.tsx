'use client'

import { useState, useEffect, useCallback, useRef } from 'react'
import { DashboardLayout } from '@/components/layout/dashboard-layout'
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth'
import { ActivityDrawer, ActivityJob, ActivitySource, IngestsBadge, SyncStatus, ago } from '@/components/integrations/sync-activity'
import { ingestKindsText } from '@/components/integrations/catalog'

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
  // What connecting it does (derived on the server from the provider's sync).
  connects?: boolean
  ingests?: boolean
  ingest_kinds?: string[]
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
  // GitHub and Slack sign in through Nango on the Integrations page; here they take a token.
  github: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Personal Access Token', type: 'password', help: 'GitHub → Settings → Developer settings → Personal access tokens.' }],
    configFields: [{ key: 'repository', label: 'Repository', placeholder: 'my-org/my-repo' }],
  },
  slack: {
    kind: 'token',
    credentialFields: [{ key: 'token', label: 'Bot Token', type: 'password', help: 'Your Slack app → OAuth & Permissions → Bot User OAuth Token (xoxb-…).' }],
  },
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

// Status is conveyed by icon + label (SyncStatus), never by color alone.
function StateBadge({ state }: { state: string }) {
  return (
    <span className="inline-flex items-center rounded-full border border-hairline bg-surface-subtle px-2.5 py-1">
      <SyncStatus state={state} />
    </span>
  )
}

// The latest sync run of a native connector, for its card.
function useLastJob(id: string, state: string) {
  const [job, setJob] = useState<(ActivityJob & { error_message?: string }) | null | undefined>(undefined)
  useEffect(() => {
    let live = true
    fetch(`/api/connectors/${id}/jobs`)
      .then((r) => r.json())
      .then((d) => live && setJob((d.data ?? [])[0] ?? null))
      .catch(() => live && setJob(null))
    return () => { live = false }
  }, [id, state])
  return job
}

function ProviderIcon({ logoUrl, name }: { logoUrl: string; name: string }) {
  return (
    <div className="w-10 h-10 rounded-xl bg-surface-subtle border border-hairline flex items-center justify-center overflow-hidden">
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
  onActivity,
  isLoading,
  canManage,
}: {
  connector: Connector
  manifest?: ConnectorManifest
  onSync: (id: string) => void
  onDisconnect: (id: string) => void
  onDelete: (id: string) => void
  onReconnect: (connector: Connector) => void
  onActivity: (connector: Connector) => void
  isLoading: boolean
  canManage: boolean
}) {
  const needsReconnect = ['Disconnected', 'Error', 'Expired'].includes(connector.state)
  const last = useLastJob(connector.id, connector.state)
  return (
    <div className="connector-card group relative rounded-2xl border border-hairline bg-surface hover:border-hairline-strong backdrop-blur-md transition-all duration-300 overflow-hidden">
      {/* Shimmer gradient on hover */}
      <div className="absolute inset-0 opacity-0 group-hover:opacity-100 transition-opacity duration-500 pointer-events-none"
        style={{ background: 'radial-gradient(circle at 50% 0%, rgba(196,181,253,0.08) 0%, transparent 60%)' }} />

      <div className="p-5">
        {/* Header */}
        <div className="flex items-start justify-between mb-4">
          <div className="flex items-center gap-3">
            <ProviderIcon logoUrl={manifest?.logo_url || ''} name={connector.provider_name} />
            <div>
              <p className="font-semibold text-primary text-sm">{connector.name}</p>
              <p className="text-xs text-secondary capitalize">{connector.provider_name.replace(/_/g, ' ')}</p>
            </div>
          </div>
          <StateBadge state={connector.state} />
        </div>

        {/* Info grid */}
        <div className="grid grid-cols-2 gap-2 mb-4">
          <InfoPill label="Sync Policy" value={connector.sync_policy.replace(/([A-Z])/g, ' $1').trim()} />
          <InfoPill label="Version" value={manifest?.version || '—'} />
        </div>

        {/* Last sync: when, how much, and why it failed */}
        <div className="mb-4 space-y-1 rounded-lg bg-surface-subtle px-3 py-2 text-[11px] text-secondary">
          {last === undefined ? (
            <p>Loading sync status…</p>
          ) : last === null ? (
            <p>Not synced yet</p>
          ) : (
            <>
              <p className="flex flex-wrap items-center gap-1.5">
                <span>Last sync</span>
                <SyncStatus state={last.state} failed={last.items_failed} />
                <span>{ago(last.finished_at || last.started_at || last.created_at)} · {last.items_processed} item{last.items_processed === 1 ? '' : 's'} synced{last.items_failed > 0 ? ` · ${last.items_failed} failed` : ''}</span>
              </p>
              {last.error_message && <p className="text-primary">Reason: {last.error_message}</p>}
            </>
          )}
          {manifest && (manifest.ingests
            ? <p>Brings in its {ingestKindsText(manifest.ingest_kinds)}.</p>
            : <p>Connects, but doesn’t bring knowledge into Breno yet.</p>)}
          <button type="button" onClick={() => onActivity(connector)} className="font-semibold text-primary hover:underline">View activity ›</button>
        </div>

        {/* Capabilities */}
        {manifest && (
          <div className="flex flex-wrap gap-1.5 mb-4">
            {manifest.ingests && <IngestsBadge />}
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

        {/* Actions — sources are managed by workspace owners and admins */}
        {!canManage ? (
          <p className="pt-3 border-t border-hairline text-xs text-secondary">
            Only workspace owners and admins can sync or change sources.
          </p>
        ) : (
        <div className="flex items-center gap-2 pt-3 border-t border-hairline">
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
            className="px-3 py-1.5 rounded-lg text-xs font-medium bg-surface-subtle hover:bg-surface-elevated text-secondary border border-hairline transition-all"
          >
            Disconnect
          </button>
          <button
            id={`delete-btn-${connector.id}`}
            onClick={() => onDelete(connector.id)}
            className="px-3 py-1.5 rounded-lg text-xs font-medium bg-surface-subtle hover:bg-surface-elevated text-secondary border border-hairline transition-all"
          >
            ✕
          </button>
        </div>
        )}
      </div>
    </div>
  )
}

function InfoPill({ label, value }: { label: string; value: string }) {
  return (
    <div className="bg-surface-subtle rounded-lg px-3 py-1.5">
      <p className="text-[11px] text-secondary mb-0.5">{label}</p>
      <p className="text-xs text-secondary font-medium truncate">{value}</p>
    </div>
  )
}

function CapBadge({ label, color }: { label: string; color: string }) {
  const colors: Record<string, string> = {
    violet:  'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint border-brand-emerald/20',
    blue:    'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint border-brand-emerald/20',
    emerald: 'bg-brand-soft-mint/30 text-brand-emerald dark:text-brand-mint border-brand-emerald/20',
    amber:   'bg-intelligence-soft text-intelligence-accent border-hairline',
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
        className="w-full max-w-3xl max-h-[80vh] overflow-y-auto bg-surface border border-hairline rounded-2xl shadow-elevated"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="sticky top-0 bg-surface border-b border-hairline p-6 flex items-center justify-between">
          <div>
            <h2 className="text-xl font-bold text-primary">Connector Catalog</h2>
            <p className="text-sm text-secondary mt-0.5">{manifests.length} integrations available</p>
          </div>
          <button onClick={onClose} className="text-secondary hover:text-primary transition-colors">✕</button>
        </div>
        <div className="p-6 grid grid-cols-1 sm:grid-cols-2 gap-3">
          {manifests.map((m) => {
            const spec = connectSpecFor(m.provider_name)
            return (
              <div key={m.provider_name}
                className={`flex items-center gap-4 p-4 rounded-xl border border-hairline bg-surface transition-all group ${m.implemented ? 'hover:bg-surface-subtle hover:border-brand-emerald/30 cursor-pointer' : 'opacity-60 cursor-not-allowed'}`}
                onClick={() => {
                  if (!m.implemented) return
                  if (spec.kind === 'oauth') onConnectOAuth(m.provider_name)
                  else onAdd(m.provider_name, m.display_name)
                }}
              >
                <ProviderIcon logoUrl={m.logo_url} name={m.display_name} />
                <div className="flex-1 min-w-0">
                  <p className="font-semibold text-sm text-primary">{m.display_name}</p>
                  <p className="text-xs text-secondary truncate mt-0.5">{m.description}</p>
                  <p className="text-[11px] text-secondary mt-1 flex flex-wrap items-center gap-1.5">
                    v{m.version}
                    {m.implemented && (m.ingests ? <IngestsBadge /> : <span>Connects, but doesn’t bring knowledge into Breno yet</span>)}
                  </p>
                </div>
                {m.implemented ? (
                  <span className="shrink-0 text-brand-emerald dark:text-brand-mint opacity-0 group-hover:opacity-100 transition-opacity text-sm">
                    {spec.kind === 'oauth' ? 'Connect →' : '+ Add'}
                  </span>
                ) : (
                  <span className="shrink-0 text-[11px] uppercase tracking-wide font-semibold text-secondary border border-hairline rounded-full px-2 py-0.5">Coming soon</span>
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
        className="w-full max-w-md max-h-[85vh] overflow-y-auto bg-surface border border-hairline rounded-2xl shadow-elevated p-6"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 className="text-lg font-bold text-primary mb-1">Connect {displayName}</h3>
        <p className="text-sm text-secondary mb-5">
          {spec.kind === 'service_account' ? 'Paste your service account credentials' : 'Enter your credentials to connect'}
        </p>

        <div className="space-y-4">
          <div>
            <label className="block text-xs text-secondary mb-1.5 font-medium">Connector Name</label>
            <input
              id="connector-name-input"
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full bg-surface border border-input rounded-xl px-4 py-2.5 text-sm text-primary placeholder:text-secondary focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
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
            <label className="block text-xs text-secondary mb-1.5 font-medium">Sync Policy</label>
            <select
              id="connector-policy-select"
              value={policy}
              onChange={(e) => setPolicy(e.target.value)}
              className="w-full bg-surface border border-input rounded-xl px-4 py-2.5 text-sm text-primary focus:outline-none focus:border-brand-emerald transition-all"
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
          <p className="mt-4 text-xs text-secondary bg-surface-subtle border border-hairline rounded-lg px-3 py-2">
            ⚠ {errorMessage}
          </p>
        )}

        <div className="flex gap-3 mt-6">
          <button onClick={onClose}
            className="flex-1 px-4 py-2.5 rounded-xl border border-hairline text-secondary hover:text-primary text-sm transition-all">
            Cancel
          </button>
          <button
            id="confirm-add-connector-btn"
            disabled={!name.trim() || !allRequiredFilled || submitting}
            onClick={() => onConfirm({ name, policy, credential, config })}
            className="flex-1 px-4 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 disabled:cursor-not-allowed text-action-primary-text text-sm font-medium transition-all">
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
        <label className="block text-xs text-secondary mb-1.5 font-medium">{field.label}</label>
        <textarea
          rows={6}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={'{\n  "type": "service_account",\n  "client_email": "...",\n  "private_key": "..."\n}'}
          className="w-full bg-surface border border-input rounded-xl px-4 py-2.5 text-xs font-mono text-primary placeholder:text-secondary focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
        />
        {field.help && <p className="text-[11px] text-secondary mt-1">{field.help}</p>}
      </div>
    )
  }
  return (
    <div>
      <label className="block text-xs text-secondary mb-1.5 font-medium">{field.label}</label>
      <input
        type={field.type || 'text'}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={field.placeholder}
        className="w-full bg-surface border border-input rounded-xl px-4 py-2.5 text-sm text-primary placeholder:text-secondary focus:outline-none focus:border-brand-emerald focus:ring-1 focus:ring-brand-emerald/20 transition-all"
      />
      {field.help && <p className="text-[11px] text-secondary mt-1">{field.help}</p>}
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
      <div className="w-full max-w-md bg-surface border border-hairline rounded-2xl shadow-elevated p-6">
        <h3 className="text-lg font-bold text-primary mb-1">Finish setting up {connector.name}</h3>
        <p className="text-sm text-secondary mb-5">
          Connected — one more thing before it can sync.
        </p>
        <div className="space-y-4">
          {fields.map((f) => (
            <FormField key={f.key} field={f} value={config[f.key] || ''} onChange={(v) => setConfig((prev) => ({ ...prev, [f.key]: v }))} />
          ))}
        </div>
        {errorMessage && (
          <p className="mt-4 text-xs text-secondary bg-surface-subtle border border-hairline rounded-lg px-3 py-2">
            ⚠ {errorMessage}
          </p>
        )}
        <div className="flex gap-3 mt-6">
          <button onClick={onClose}
            className="flex-1 px-4 py-2.5 rounded-xl border border-hairline text-secondary hover:text-primary text-sm transition-all">
            Later
          </button>
          <button
            disabled={!allFilled || submitting}
            onClick={() => onConfirm(config)}
            className="flex-1 px-4 py-2.5 rounded-xl bg-brand-emerald hover:bg-brand-emerald-hover disabled:opacity-40 disabled:cursor-not-allowed text-action-primary-text text-sm font-medium transition-all">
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
    <div className="flex-1 bg-surface border border-hairline rounded-xl px-4 py-3 backdrop-blur-md">
      <p className={`text-2xl font-bold ${color}`}>{value}</p>
      <p className="text-xs text-secondary mt-0.5">{label}</p>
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
  const [activity, setActivity] = useState<ActivitySource | null>(null)
  const closeActivity = useCallback(() => setActivity(null), [])
  const [finishSetup, setFinishSetup] = useState<{ connector: Connector; fields: FieldSpec[] } | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [toast, setToast] = useState<{ message: string; type: 'success' | 'error' } | null>(null)
  const oauthParamsHandled = useRef(false)
  // Creating, syncing and removing sources is manager-only on the server
  // (middleware.RequireManager); members and viewers see status only.
  const [canManage, setCanManage] = useState(false)
  useEffect(() => setCanManage(isWorkspaceAdmin(getStoredUser())), [])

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

  const handleConnectOAuth = (providerName: string, connectorId?: string) => {
    setShowCatalog(false)
    // A real page navigation, not fetch — this ends on the provider's own
    // consent screen and comes back via a server-side redirect. A reconnect
    // names the connection id so the callback rebinds that exact row rather
    // than guessing between connections that share a provider (two Google
    // Drives, the four Microsoft connectors).
    const query = connectorId ? `?connector_id=${encodeURIComponent(connectorId)}` : ''
    window.location.assign(`/api/connectors/oauth/${providerName}/authorize${query}`)
  }

  const handleReconnect = (connector: Connector) => {
    const spec = connectSpecFor(connector.provider_name)
    if (spec.kind === 'oauth') {
      handleConnectOAuth(connector.provider_name, connector.id)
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
            <h1 className="text-3xl font-bold text-primary tracking-tight">
              Connector<span className="text-brand-emerald dark:text-brand-mint">s</span>
            </h1>
            <p className="text-secondary mt-1">
              Manage enterprise integrations — {manifests.length} providers registered
            </p>
          </div>
          {canManage ? (
          <button
            id="add-connector-btn"
            onClick={() => setShowCatalog(true)}
            className="flex items-center gap-2 px-5 py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover text-action-primary-text rounded-xl font-medium text-sm transition-all shadow-lg shadow-brand-emerald/20 hover:shadow-brand-emerald/30"
          >
            <span className="text-lg leading-none">+</span>
            Add Connector
          </button>
          ) : (
            <p className="text-xs text-secondary max-w-xs text-right">Ask a workspace owner or admin to add sources.</p>
          )}
        </div>

        {/* Stats */}
        <div className="flex gap-3 mb-8">
          <StatCard label="Total" value={stats.total} color="text-primary" />
          <StatCard label="Healthy" value={stats.healthy} color="text-primary" />
          <StatCard label="Syncing" value={stats.syncing} color="text-primary" />
          <StatCard label="Issues" value={stats.errors} color="text-primary" />
        </div>

        {/* Grid */}
        {loading ? (
          <div className="flex items-center justify-center py-32">
            <div className="flex flex-col items-center gap-4">
              <div className="w-10 h-10 rounded-full border-2 border-brand-emerald border-t-transparent animate-spin" />
              <p className="text-secondary text-sm">Loading connectors...</p>
            </div>
          </div>
        ) : connectors.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-32 text-center">
            <div className="w-20 h-20 rounded-2xl bg-brand-soft-mint/30 border border-brand-emerald/20 flex items-center justify-center text-4xl mb-5">
              🔌
            </div>
            <h3 className="text-xl font-semibold text-primary mb-2">No Connectors Yet</h3>
            <p className="text-secondary text-sm max-w-sm mb-6">
              Connect your enterprise tools to start building a living knowledge base.
            </p>
            {canManage && <button
              onClick={() => setShowCatalog(true)}
              className="px-6 py-2.5 bg-brand-emerald hover:bg-brand-emerald-hover text-action-primary-text rounded-xl font-medium text-sm transition-all"
            >
              Browse Catalog
            </button>}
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
                onActivity={(c) => setActivity({ kind: 'native', id: c.id, name: c.name })}
                isLoading={syncingId === c.id}
                canManage={canManage}
              />
            ))}
          </div>
        )}
      </div>

      {/* Modals */}
      <ActivityDrawer source={activity} onClose={closeActivity} />
      {showCatalog && canManage && (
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
        <div className={`fixed bottom-6 right-6 z-50 flex items-center gap-3 px-5 py-3.5 rounded-xl border shadow-elevated transition-all duration-300 ${
          toast.type === 'success'
            ? 'bg-surface-elevated border-hairline text-primary'
            : 'bg-surface-elevated border-hairline text-primary'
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
