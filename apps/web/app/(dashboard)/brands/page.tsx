'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Box, Globe, Loader2, Pencil, Plus, Star, Trash2, Wand2 } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Field, HelpButton, Modal, Notice, PageContainer, PageHeader, Pill, SkeletonRows, inputClass,
} from '@/components/page/primitives';
import { HowItWorksModal, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { cn } from '@/lib/utils';

interface Brand {
  id: string;
  name: string;
  website_url: string;
  logo_url: string;
  colors: string[];
  fonts: string[];
  tagline: string;
  business: string;
  audience: string;
  voice: string;
  offerings: string;
  pricing: string;
  dos: string[];
  donts: string[];
  source: 'manual' | 'extracted';
  is_default: boolean;
  can_change: boolean;
}

type Draft = Omit<Brand, 'id' | 'source' | 'is_default' | 'can_change'>;

const blank: Draft = {
  name: '', website_url: '', logo_url: '', colors: [], fonts: [], tagline: '', business: '', audience: '', voice: '',
  offerings: '', pricing: '', dos: [], donts: [],
};

const STEPS = [
  {
    title: 'Start from your website',
    body: 'Paste your web address and we read the site for you: the logo, the colours, the fonts and what you actually do. You get a filled-in brand profile in a minute or two instead of a blank form.',
    art: (
      <MockWindow label="yourbrand.com" className="w-[320px]">
        <div className="flex items-center gap-2"><span className="h-6 w-6 rounded-[6px] bg-action-primary" /><MockLine w="w-24" strong /></div>
        <div className="mt-3 flex gap-1.5">{['bg-action-primary', 'bg-intelligence-accent', 'bg-brand-lavender', 'bg-primary'].map((c) => <span key={c} className={cn('h-5 w-5 rounded-full', c)} />)}</div>
        <div className="mt-3 space-y-1.5"><MockLine /><MockLine w="w-3/4" /></div>
      </MockWindow>
    ),
  },
  {
    title: 'Check it and make it yours',
    body: 'Everything extracted is editable: tighten the voice, add what to always and never say, and fix anything the site didn’t say clearly. Pricing is only filled in when your site states it.',
    art: (
      <MockWindow label="Brand profile" className="w-[320px]">
        <p className="text-[10px] font-semibold text-secondary">Voice and tone</p>
        <div className="mt-1 rounded-[6px] border border-hairline p-2 text-[10px] text-primary">Warm, direct, no jargon.</div>
        <div className="mt-2 flex gap-1"><MockPill>Always: plain words</MockPill><MockPill>Never: hype</MockPill></div>
      </MockWindow>
    ),
  },
  {
    title: 'Every agent stays on brand',
    body: 'Your default profile is handed to every agent run as context, so posts, proposals and pages match your visuals and voice — and agents speak accurately about what you sell.',
    art: (
      <MockWindow label="Agent draft" className="w-[320px]">
        <div className="space-y-1.5"><MockLine strong w="w-2/3" /><MockLine /><MockLine w="w-4/5" /></div>
        <div className="mt-2.5"><MockPill dark>On brand ✓</MockPill></div>
      </MockWindow>
    ),
  },
  {
    title: 'Several brands, one default',
    body: 'Agencies and multi-brand teams can keep a profile per brand. Owners and admins choose which one agents use by default.',
    art: (
      <div className="w-[320px] space-y-2">
        {['Main brand · default', 'Sub-brand', 'Client brand'].map((t) => <MockWindow key={t} label={t} className="w-full"><MockLine w="w-1/2" /></MockWindow>)}
      </div>
    ),
  },
];

function ListInput({ label, value, onChange, placeholder }: { label: string; value: string[]; onChange: (v: string[]) => void; placeholder: string }) {
  return (
    <Field label={label} hint="One per line.">
      <textarea value={value.join('\n')} onChange={(e) => onChange(e.target.value.split('\n'))} rows={3} placeholder={placeholder} className={cn(inputClass, 'resize-y')} />
    </Field>
  );
}

export default function BrandsPage() {
  const how = useHowItWorks('brands');
  const [brands, setBrands] = useState<Brand[] | null>(null);
  const [url, setUrl] = useState('');
  const [extracting, setExtracting] = useState(false);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState<{ id?: string; draft: Draft } | null>(null);
  const [saving, setSaving] = useState(false);

  const load = useCallback(() => {
    fetch('/api/brands').then((r) => r.json()).then((d) => setBrands(d.data ?? [])).catch(() => setBrands([]));
  }, []);
  useEffect(load, [load]);

  const extract = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!url.trim()) return;
    setExtracting(true);
    setError('');
    const res = await fetch('/api/brands/extract', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ url }) });
    const d = await res.json().catch(() => ({}));
    setExtracting(false);
    if (!res.ok) return setError(d.error?.message || 'Couldn’t read that website');
    setUrl('');
    window.dispatchEvent(new Event('breno:wallet-changed'));
    load();
    setEditing({ id: d.data.id, draft: d.data });
  };

  const save = async () => {
    if (!editing) return;
    setSaving(true);
    setError('');
    const clean = { ...editing.draft, dos: editing.draft.dos.filter(Boolean), donts: editing.draft.donts.filter(Boolean), colors: editing.draft.colors.filter(Boolean), fonts: editing.draft.fonts.filter(Boolean) };
    const res = await fetch(editing.id ? `/api/brands/${editing.id}` : '/api/brands', {
      method: editing.id ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(clean),
    });
    const d = await res.json().catch(() => ({}));
    setSaving(false);
    if (!res.ok) return setError(d.error?.message || 'Couldn’t save');
    setEditing(null);
    load();
  };

  const act = async (path: string, method: 'POST' | 'DELETE') => {
    const res = await fetch(`/api/brands/${path}`, { method });
    const d = await res.json().catch(() => ({}));
    if (!res.ok) setError(d.error?.message || 'That didn’t work');
    load();
  };

  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setEditing((e) => (e ? { ...e, draft: { ...e.draft, [k]: v } } : e));

  const extractCard = (
    <Card className="mx-auto max-w-[580px] px-6 py-8 text-center">
      <span className="mx-auto flex h-10 w-10 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary"><Box size={17} /></span>
      <p className="mt-4 text-lg font-semibold text-primary">{brands?.length ? 'Add another brand profile' : 'Create your first brand profile'}</p>
      <p className="mx-auto mt-1.5 max-w-[440px] text-[13px] leading-relaxed text-secondary">
        Paste a website. We pull your logo, colors, fonts, business, and pricing so your agent stays on brand and speaks accurately about what you do.
      </p>
      <form onSubmit={extract} className="mx-auto mt-5 flex max-w-[460px] gap-2">
        <input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="yourcompany.com" aria-label="Website" className={cn(inputClass, 'h-10 flex-1 rounded-full px-4')} />
        <Button type="submit" loading={extracting} icon={<Wand2 size={14} />} className="h-10">Extract</Button>
      </form>
      {extracting && <p className="mt-3 flex items-center justify-center gap-2 text-xs text-secondary"><Loader2 size={12} className="animate-spin" /> Reading the site and its stylesheets…</p>}
      <button type="button" onClick={() => setEditing({ draft: { ...blank } })} className="mt-4 text-[13px] font-semibold text-primary hover:underline">
        or set it up manually
      </button>
    </Card>
  );

  return (
    <DashboardLayout title="Brands" bare>
      <PageContainer width="form">
        <PageHeader title="Brand profiles" description="What your agent needs to stay on brand: visuals, voice, and what you sell." actions={<HelpButton onClick={how.show} />} />
        {error && <Notice kind="error" className="mb-4">{error}</Notice>}
        {brands === null ? (
          <SkeletonRows rows={2} />
        ) : brands.length === 0 ? (
          <>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/illustrations/brands-hero.svg" alt="" aria-hidden className="mx-auto mb-8 h-auto w-full max-w-[560px]" />
            {extractCard}
          </>
        ) : (
          <div className="space-y-4">
            {brands.map((b) => (
              <Card key={b.id} className="p-5">
                <div className="flex flex-wrap items-start gap-4">
                  {b.logo_url ? (
                    // eslint-disable-next-line @next/next/no-img-element
                    <img src={b.logo_url} alt="" className="h-12 w-12 rounded-[12px] border border-hairline object-contain" />
                  ) : (
                    <span className="flex h-12 w-12 items-center justify-center rounded-[12px] border border-hairline bg-surface-subtle text-lg font-semibold">{b.name[0]}</span>
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="text-base font-semibold text-primary">{b.name}</p>
                      {b.is_default && <Pill><Star size={10} /> Default for agents</Pill>}
                      <Pill>{b.source === 'extracted' ? 'From website' : 'Set up manually'}</Pill>
                    </div>
                    {b.website_url && <a href={b.website_url} target="_blank" rel="noreferrer" className="mt-0.5 inline-flex items-center gap-1 text-xs text-secondary hover:underline"><Globe size={11} /> {b.website_url}</a>}
                    {b.tagline && <p className="mt-2 text-sm text-primary">{b.tagline}</p>}
                  </div>
                  {b.can_change && (
                    <div className="flex gap-1.5">
                      {!b.is_default && <Button size="sm" variant="secondary" onClick={() => act(`${b.id}/default`, 'POST')}>Make default</Button>}
                      <Button size="sm" variant="secondary" icon={<Pencil size={12} />} onClick={() => setEditing({ id: b.id, draft: b })}>Edit</Button>
                      <Button size="sm" variant="ghost" aria-label="Delete" icon={<Trash2 size={13} />} onClick={() => act(b.id, 'DELETE')} />
                    </div>
                  )}
                </div>
                <div className="mt-4 grid grid-cols-1 gap-4 text-xs sm:grid-cols-2">
                  {b.colors.length > 0 && (
                    <div>
                      <p className="font-semibold text-secondary">Colors</p>
                      <div className="mt-1.5 flex flex-wrap gap-1.5">
                        {b.colors.map((c) => (
                          <span key={c} className="flex items-center gap-1.5 rounded-full border border-hairline px-2 py-0.5 font-mono text-[11px] text-primary">
                            {/* Brand swatches show the customer's own colors. */}
                            <span className="h-3 w-3 rounded-full border border-hairline" style={{ backgroundColor: c }} />{c}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}
                  {b.fonts.length > 0 && <div><p className="font-semibold text-secondary">Fonts</p><p className="mt-1.5 text-primary">{b.fonts.join(', ')}</p></div>}
                  {b.business && <div><p className="font-semibold text-secondary">Business</p><p className="mt-1 text-primary">{b.business}</p></div>}
                  {b.voice && <div><p className="font-semibold text-secondary">Voice</p><p className="mt-1 text-primary">{b.voice}</p></div>}
                  {b.offerings && <div><p className="font-semibold text-secondary">What you sell</p><p className="mt-1 whitespace-pre-line text-primary">{b.offerings}</p></div>}
                  {b.pricing && <div><p className="font-semibold text-secondary">Pricing</p><p className="mt-1 whitespace-pre-line text-primary">{b.pricing}</p></div>}
                </div>
              </Card>
            ))}
            <div className="pt-4">{extractCard}</div>
          </div>
        )}
      </PageContainer>

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.id ? 'Edit brand profile' : 'Set up a brand profile'}
        description="Agents read this before they write or design anything for you."
        width="max-w-[680px]"
        footer={<><Button variant="ghost" onClick={() => setEditing(null)}>Cancel</Button><Button onClick={save} loading={saving} icon={<Plus size={14} />}>Save profile</Button></>}
      >
        {editing && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label="Brand name"><input value={editing.draft.name} onChange={(e) => set('name', e.target.value)} className={inputClass} /></Field>
            <Field label="Website"><input value={editing.draft.website_url} onChange={(e) => set('website_url', e.target.value)} className={inputClass} /></Field>
            <Field label="Logo URL" className="sm:col-span-2"><input value={editing.draft.logo_url} onChange={(e) => set('logo_url', e.target.value)} placeholder="https://…" className={inputClass} /></Field>
            <Field label="Colors" hint="Hex codes, comma-separated."><input value={editing.draft.colors.join(', ')} onChange={(e) => set('colors', e.target.value.split(',').map((s) => s.trim()))} placeholder="#1A1A1A, #FF6600" className={inputClass} /></Field>
            <Field label="Fonts" hint="Comma-separated."><input value={editing.draft.fonts.join(', ')} onChange={(e) => set('fonts', e.target.value.split(',').map((s) => s.trim()))} className={inputClass} /></Field>
            <Field label="Tagline" className="sm:col-span-2"><input value={editing.draft.tagline} onChange={(e) => set('tagline', e.target.value)} className={inputClass} /></Field>
            <Field label="What the business does" className="sm:col-span-2"><textarea value={editing.draft.business} onChange={(e) => set('business', e.target.value)} rows={3} className={inputClass} /></Field>
            <Field label="Audience"><textarea value={editing.draft.audience} onChange={(e) => set('audience', e.target.value)} rows={3} className={inputClass} /></Field>
            <Field label="Voice and tone"><textarea value={editing.draft.voice} onChange={(e) => set('voice', e.target.value)} rows={3} className={inputClass} /></Field>
            <Field label="Products and services"><textarea value={editing.draft.offerings} onChange={(e) => set('offerings', e.target.value)} rows={3} className={inputClass} /></Field>
            <Field label="Pricing"><textarea value={editing.draft.pricing} onChange={(e) => set('pricing', e.target.value)} rows={3} className={inputClass} /></Field>
            <ListInput label="Always" value={editing.draft.dos} onChange={(v) => set('dos', v)} placeholder="Use plain words" />
            <ListInput label="Never" value={editing.draft.donts} onChange={(v) => set('donts', v)} placeholder="Promise delivery dates" />
          </div>
        )}
      </Modal>
      <HowItWorksModal open={how.open} onClose={how.close} title="How brand profiles work" subtitle="What your agents need to stay on brand." steps={STEPS} />
    </DashboardLayout>
  );
}
