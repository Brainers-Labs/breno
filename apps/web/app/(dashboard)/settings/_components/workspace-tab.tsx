'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Button, Card, Field, Notice, Select, SkeletonRows, api, inputClass } from '@/components/page/primitives';

// Organization profile kept in organization_settings.profile. Saving it with a
// display_name also renames the workspace (organizations.name) server-side.
interface Profile {
  display_name?: string;
  legal_name?: string;
  industry?: string;
  company_size?: string;
  website?: string;
  support_email?: string;
  phone?: string;
  address?: string;
  city?: string;
  country?: string;
  tax_id?: string;
}

const INDUSTRIES = ['Technology', 'Financial Services', 'Healthcare', 'Manufacturing', 'Retail', 'Education', 'Government', 'Media', 'Energy', 'Other'];
const SIZES = ['1-10', '11-50', '51-200', '201-500', '501-1000', '1001-5000', '5000+'];

type Msg = { kind: 'error' | 'success'; text: string } | null;

export function WorkspaceTab({ canEdit }: { canEdit: boolean }) {
  const [profile, setProfile] = useState<Profile | null>(null);
  const [name, setName] = useState('');
  const [savedName, setSavedName] = useState('');
  const [saving, setSaving] = useState<'name' | 'profile' | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [zoom, setZoom] = useState<{ account_id: string; configured: boolean } | null>(null);
  const [zoomInput, setZoomInput] = useState('');
  const [zoomSaving, setZoomSaving] = useState(false);

  const load = useCallback(async () => {
    // Everyone can read the workspace name from /security/settings; the full
    // profile needs settings:read, which only admins hold.
    try {
      const s = await api<{ workspace_name: string }>('/api/security/settings');
      setName(s.workspace_name || '');
      setSavedName(s.workspace_name || '');
    } catch {
      /* shown below as empty */
    }
    if (!canEdit) {
      setProfile({});
      return;
    }
    try {
      const z = await api<{ account_id: string; configured: boolean }>('/api/settings/zoom');
      setZoom(z);
      setZoomInput(z.account_id || '');
    } catch {
      setZoom(null);
    }
    try {
      const s = await api<{ profile?: Profile }>('/api/settings');
      setProfile(s.profile || {});
    } catch (e) {
      setProfile({});
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Could not load workspace settings.' });
    }
  }, [canEdit]);

  useEffect(() => {
    load();
  }, [load]);

  const save = async (which: 'name' | 'profile') => {
    if (!profile) return;
    // Always send the current workspace name as display_name: the server
    // falls back to legal_name for the workspace name when it is empty.
    const next: Profile = { ...profile, display_name: which === 'name' ? name.trim() : savedName };
    if (which === 'name' && !name.trim()) {
      setMsg({ kind: 'error', text: 'Give the workspace a name.' });
      return;
    }
    setSaving(which);
    setMsg(null);
    try {
      await api('/api/settings', { method: 'PATCH', body: JSON.stringify({ profile: next }) });
      setProfile(next);
      if (which === 'name') setSavedName(name.trim());
      setMsg({ kind: 'success', text: which === 'name' ? 'Workspace name saved.' : 'Organization details saved.' });
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Save failed.' });
    } finally {
      setSaving(null);
    }
  };

  const saveZoom = async () => {
    setZoomSaving(true);
    setMsg(null);
    try {
      const z = await api<{ account_id: string; configured: boolean }>('/api/settings/zoom', {
        method: 'PUT',
        body: JSON.stringify({ account_id: zoomInput.trim() }),
      });
      setZoom(z);
      setZoomInput(z.account_id || '');
      setMsg({ kind: 'success', text: z.account_id ? 'Zoom account linked.' : 'Zoom account unlinked.' });
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Could not save the Zoom account.' });
    } finally {
      setZoomSaving(false);
    }
  };

  if (!profile) return <SkeletonRows rows={2} />;

  const set = (k: keyof Profile) => (v: string) => setProfile({ ...profile, [k]: v });
  const text = (k: keyof Profile, placeholder: string, type = 'text') => (
    <input
      type={type}
      className={inputClass}
      value={profile[k] || ''}
      onChange={(e) => set(k)(e.target.value)}
      placeholder={placeholder}
      disabled={!canEdit}
    />
  );

  return (
    <div className="space-y-4">
      <p className="text-[13px] text-secondary">Configure your workspace&apos;s identity and details</p>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

      <Card className="p-5">
        <p className="text-sm font-semibold text-primary">Identity</p>
        <p className="mt-0.5 text-xs text-secondary">How your workspace appears in Breno and in shared links.</p>
        <Field label="Workspace name" htmlFor="ws-name" className="mt-6">
          <input
            id="ws-name"
            className={inputClass}
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={!canEdit}
            maxLength={120}
          />
        </Field>
        <div className="mt-4 flex items-center justify-end gap-3">
          {!canEdit && <span className="text-xs text-secondary">Only owners and admins can rename the workspace.</span>}
          {canEdit && (
            <Button loading={saving === 'name'} disabled={name.trim() === savedName} onClick={() => save('name')}>
              Save changes
            </Button>
          )}
        </div>
      </Card>

      {canEdit && (
        <Card className="p-5">
          <p className="text-sm font-semibold text-primary">Organization details</p>
          <p className="mt-0.5 text-xs text-secondary">Kept with your workspace for your team&apos;s reference.</p>
          <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
            <Field label="Legal name">{text('legal_name', 'Acme Corporation Ltd.')}</Field>
            <Field label="Website">{text('website', 'https://acme.com')}</Field>
            <Field label="Industry">
              <Select
                ariaLabel="Industry"
                value={profile.industry || ''}
                onChange={set('industry')}
                options={[{ value: '', label: 'Select…' }, ...INDUSTRIES.map((i) => ({ value: i, label: i }))]}
              />
            </Field>
            <Field label="Company size">
              <Select
                ariaLabel="Company size"
                value={profile.company_size || ''}
                onChange={set('company_size')}
                options={[{ value: '', label: 'Select…' }, ...SIZES.map((s) => ({ value: s, label: `${s} people` }))]}
              />
            </Field>
            <Field label="Support email">{text('support_email', 'support@acme.com', 'email')}</Field>
            <Field label="Phone">{text('phone', '+1 555 000 0000')}</Field>
            <Field label="Address">{text('address', '123 Market St')}</Field>
            <Field label="City">{text('city', 'San Francisco')}</Field>
            <Field label="Country">{text('country', 'United States')}</Field>
            <Field label="Tax / VAT ID">{text('tax_id', 'US-123456789')}</Field>
          </div>
          <div className="mt-5 flex justify-end">
            <Button loading={saving === 'profile'} disabled={!savedName} onClick={() => save('profile')}>
              Save details
            </Button>
          </div>
        </Card>
      )}

      {canEdit && zoom && (
        <Card className="p-5">
          <p className="text-sm font-semibold text-primary">Zoom recordings</p>
          <p className="mt-0.5 text-xs text-secondary">
            Cloud recordings from this Zoom account become meeting minutes in this workspace. Recordings from accounts no
            workspace has linked are ignored. Find the ID in Zoom under Admin → Account Profile.
          </p>
          {!zoom.configured && (
            <p className="mt-2 text-xs text-secondary">Zoom isn’t set up on this deployment yet, so nothing will sync until it is.</p>
          )}
          <Field label="Zoom account ID" htmlFor="ws-zoom" className="mt-5">
            <input
              id="ws-zoom"
              className={inputClass}
              value={zoomInput}
              onChange={(e) => setZoomInput(e.target.value)}
              placeholder="e.g. AbC1dEf2GhI3jKl4MnO5pQ"
              maxLength={128}
              autoComplete="off"
            />
          </Field>
          <div className="mt-4 flex justify-end">
            <Button loading={zoomSaving} disabled={zoomInput.trim() === (zoom.account_id || '')} onClick={saveZoom}>
              {zoomInput.trim() || !zoom.account_id ? 'Save Zoom account' : 'Unlink Zoom account'}
            </Button>
          </div>
        </Card>
      )}
    </div>
  );
}
