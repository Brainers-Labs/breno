'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Bell, Check, Copy, MessageCircle, Smartphone } from 'lucide-react';
import { Button, Field, Notice, Pill, SectionCard, SkeletonRows, api, inputClass } from '@/components/page/primitives';

// Only what the backend really delivers today: the in-app inbox (bell), the
// WhatsApp link, and mobile push from the iOS/Android apps. There are no
// per-type delivery preferences on the server yet, so none are shown.

interface Inbox {
  notifications: { id: string; read_at?: string | null }[];
  unread_count: number;
}
interface WhatsAppStatus {
  phone_number: string;
  verified: boolean;
  display_number: string;
}
interface LinkCode {
  code: string;
  expires_at: string;
  display_number: string;
}

type Msg = { kind: 'error' | 'success'; text: string } | null;

export function NotificationsTab() {
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [wa, setWa] = useState<WhatsAppStatus | null>(null);
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState<LinkCode | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [copied, setCopied] = useState(false);

  const loadInbox = useCallback(() => {
    api<Inbox>('/api/notifications?limit=100')
      .then(setInbox)
      .catch(() => setInbox({ notifications: [], unread_count: 0 }));
  }, []);

  useEffect(() => {
    loadInbox();
    api<WhatsAppStatus>('/api/whatsapp/link')
      .then(setWa)
      .catch(() => setWa({ phone_number: '', verified: false, display_number: '' }));
  }, [loadInbox]);

  const markAll = async () => {
    setBusy('read');
    setMsg(null);
    try {
      await api('/api/notifications/read-all', { method: 'POST', body: '{}' });
      loadInbox();
      setMsg({ kind: 'success', text: 'All notifications marked as read.' });
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Could not mark notifications read.' });
    } finally {
      setBusy(null);
    }
  };

  const requestCode = async () => {
    if (!phone.trim()) {
      setMsg({ kind: 'error', text: 'Enter the phone number you want to link.' });
      return;
    }
    setBusy('wa');
    setMsg(null);
    try {
      setCode(await api<LinkCode>('/api/whatsapp/link', { method: 'POST', body: JSON.stringify({ phone_number: phone.trim() }) }));
    } catch (e) {
      setMsg({ kind: 'error', text: e instanceof Error ? e.message : 'Could not request a code.' });
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-4">
      <p className="text-[13px] text-secondary">Where Breno reaches you with reminders, approvals and updates</p>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

      <SectionCard
        icon={<Bell size={15} />}
        title="In-app inbox"
        description="Always on. Open it from the bell at the bottom of the sidebar."
        actions={
          inbox && inbox.unread_count > 0 ? (
            <Button size="sm" variant="secondary" loading={busy === 'read'} onClick={markAll}>
              Mark all read
            </Button>
          ) : undefined
        }
      >
        {inbox === null ? (
          <SkeletonRows rows={1} />
        ) : (
          <p className="text-[13px] text-primary">
            {inbox.unread_count > 0 ? `${inbox.unread_count} unread` : 'You’re all caught up.'}
            <span className="text-secondary"> · {inbox.notifications.length} recent</span>
          </p>
        )}
      </SectionCard>

      <SectionCard
        icon={<MessageCircle size={15} />}
        title="WhatsApp"
        description="Get reminders on WhatsApp, and text a link, voice note or thought to save it to your knowledge."
        actions={wa?.verified ? <Pill><Check size={11} /> Linked</Pill> : undefined}
      >
        {wa === null ? (
          <SkeletonRows rows={1} />
        ) : wa.verified ? (
          <p className="text-[13px] text-primary">
            Linked to <span className="font-semibold">{wa.phone_number}</span>
          </p>
        ) : (
          <div className="space-y-3">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
              <Field label="Your phone number" htmlFor="wa-phone" className="flex-1">
                <input id="wa-phone" className={inputClass} value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="+234 801 234 5678" />
              </Field>
              <Button loading={busy === 'wa'} onClick={requestCode}>Get a code</Button>
            </div>
            {code && (
              <div className="rounded-[10px] border border-hairline bg-surface-subtle p-3">
                <p className="text-xs text-secondary">
                  Text this code to {code.display_number || 'the Breno WhatsApp number'} from {phone.trim()}:
                </p>
                <div className="mt-1 flex items-center gap-2">
                  <span className="font-mono text-lg font-semibold tracking-widest text-primary">{code.code}</span>
                  <button
                    type="button"
                    aria-label="Copy code"
                    className="text-secondary hover:text-primary"
                    onClick={() => {
                      navigator.clipboard?.writeText(code.code);
                      setCopied(true);
                      setTimeout(() => setCopied(false), 1500);
                    }}
                  >
                    {copied ? <Check size={14} /> : <Copy size={14} />}
                  </button>
                </div>
                <p className="mt-1 text-[11px] text-secondary">Expires {new Date(code.expires_at).toLocaleTimeString()}.</p>
              </div>
            )}
          </div>
        )}
      </SectionCard>

      <SectionCard
        icon={<Smartphone size={15} />}
        title="Mobile push"
        description="Sign in to the Breno app for iOS or Android and allow notifications. Each signed-in phone receives pushes when something needs your approval."
      />
    </div>
  );
}
