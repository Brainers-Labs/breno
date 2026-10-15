'use client';

import React, { useEffect, useState } from 'react';

import { TOPICS, TOPIC_HINTS, type Topic } from '@/lib/contact-topics';
import { CONTACT_EMAIL } from '@/lib/site';

type Status =
  | { kind: 'idle' }
  | { kind: 'sending' }
  | { kind: 'sent'; ref: string }
  | { kind: 'error'; reason: 'not_configured' | 'send_failed' | 'rate_limited' | 'network' };

const REASONS: Record<'not_configured' | 'send_failed' | 'rate_limited' | 'network', string> = {
  not_configured: 'We cannot take messages through this page at the moment.',
  send_failed: 'The message did not go through.',
  rate_limited: 'That is a lot of messages in a short time. Try again in a few minutes.',
  network: 'We could not reach the server. Check your connection.',
};

/**
 * The contact form. It posts to /api/contact, which sends the message to a real
 * inbox or refuses; this component reports exactly which. A message is never
 * shown as sent unless the endpoint said so. When the endpoint cannot send (no
 * mail provider is configured, the provider refused, no network) the person is
 * not left with a dead end: their text is kept in the form and a "write to us"
 * link opens their own mail app with it already filled in.
 */
export const ContactForm: React.FC = () => {
  const [topic, setTopic] = useState<Topic>('sales');
  const [status, setStatus] = useState<Status>({ kind: 'idle' });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [values, setValues] = useState({ name: '', email: '', org: '', message: '' });

  // a link can open the form on a topic: /contact?topic=sales
  useEffect(() => {
    const t = new URLSearchParams(window.location.search).get('topic');
    if (t && t in TOPICS) setTopic(t as Topic);
  }, []);

  const set = (k: keyof typeof values) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
    setValues((v) => ({ ...v, [k]: e.target.value }));
    if (errors[k]) setErrors((x) => ({ ...x, [k]: '' }));
  };

  const mailto = () => {
    const subject = `[Breno] ${TOPICS[topic]}`;
    const body = `${values.message}\n\n${values.name}${values.org ? `, ${values.org}` : ''}${values.email ? `\n${values.email}` : ''}`;
    return `mailto:${CONTACT_EMAIL}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
  };

  const onSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (status.kind === 'sending') return;
    const website = (new FormData(e.currentTarget).get('website') as string) || '';
    setStatus({ kind: 'sending' });
    setErrors({});
    try {
      const res = await fetch('/api/contact', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...values, topic, website, page: window.location.href }),
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok && data.ok) {
        setStatus({ kind: 'sent', ref: typeof data.ref === 'string' ? data.ref : '' });
        return;
      }
      if (res.status === 400 && data.fields) {
        setErrors(data.fields);
        setStatus({ kind: 'idle' });
        return;
      }
      const reason = (['not_configured', 'rate_limited', 'send_failed'] as const).find((r) => r === data.error) ?? 'send_failed';
      setStatus({ kind: 'error', reason });
    } catch {
      setStatus({ kind: 'error', reason: 'network' });
    }
  };

  if (status.kind === 'sent') {
    return (
      <div className="ct-sent" role="status">
        <span className="ct-sent__tick" aria-hidden="true">
          <svg viewBox="0 0 16 16" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><path d="m3.5 8.5 3 3 6-7" /></svg>
        </span>
        <h3>Message sent</h3>
        <p>A person reads it and replies to <b>{values.email}</b>.</p>
        {status.ref ? <p className="ct-ref">Your reference is <b>{status.ref}</b>. Quote it if you write again.</p> : null}
        <button type="button" className="ct-link" onClick={() => { setValues({ name: '', email: '', org: '', message: '' }); setStatus({ kind: 'idle' }); }}>
          Send another
        </button>
      </div>
    );
  }

  const sending = status.kind === 'sending';
  return (
    <form className="ct-form" onSubmit={onSubmit} noValidate>
      <div className="ct-row">
        <label className="ct-field">
          <span>Name</span>
          <input name="name" autoComplete="name" value={values.name} onChange={set('name')} aria-invalid={!!errors.name} required maxLength={120} />
          {errors.name ? <small role="alert">{errors.name}</small> : null}
        </label>
        <label className="ct-field">
          <span>Email</span>
          <input name="email" type="email" autoComplete="email" inputMode="email" value={values.email} onChange={set('email')} aria-invalid={!!errors.email} required maxLength={254} />
          {errors.email ? <small role="alert">{errors.email}</small> : null}
        </label>
      </div>

      <div className="ct-row">
        <label className="ct-field">
          <span>Organization <i>optional</i></span>
          <input name="org" autoComplete="organization" value={values.org} onChange={set('org')} maxLength={160} />
        </label>
        <label className="ct-field">
          <span>This is about</span>
          <select name="topic" value={topic} onChange={(e) => setTopic(e.target.value as Topic)}>
            {(Object.keys(TOPICS) as Topic[]).map((t) => (
              <option key={t} value={t}>{TOPICS[t]}</option>
            ))}
          </select>
        </label>
      </div>

      <label className="ct-field">
        <span>Message</span>
        <textarea name="message" rows={6} value={values.message} onChange={set('message')} aria-invalid={!!errors.message} required minLength={10} maxLength={5000} />
        <small className="ct-hint">{TOPIC_HINTS[topic]}</small>
        {errors.message ? <small role="alert">{errors.message}</small> : null}
      </label>

      {/* honeypot: hidden from people and from assistive tech, tempting to a bot */}
      <div className="ct-trap" aria-hidden="true">
        <label>Website<input name="website" tabIndex={-1} autoComplete="off" /></label>
      </div>

      <div className="ct-actions">
        <button type="submit" className="ct-submit" disabled={sending}>
          {sending ? 'Sending…' : 'Send message'}
          <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
        </button>
        <span className="ct-or">or <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a></span>
      </div>

      {status.kind === 'error' ? (
        <p className="ct-error" role="alert">
          {REASONS[status.reason]} Your message is still here. <a href={mailto()}>Open it in your mail app</a> addressed to {CONTACT_EMAIL}.
        </p>
      ) : null}
      <p className="ct-fine">We use what you send only to reply to you. See the <a href="/privacy">privacy notice</a>.</p>
    </form>
  );
};
