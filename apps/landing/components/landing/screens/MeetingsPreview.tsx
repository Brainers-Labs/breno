'use client';

import React, { useEffect, useRef, useState } from 'react';
import { Icon } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';
import './screens.css';

// Meeting Minutes, for "Operations". It mirrors the app's screen: a form that
// takes a transcript, an audio file or a live recording, a "Generate minutes"
// button, a list of recent meetings, and for the selected meeting a summary, the
// decisions made, and action items you tick off, each with an owner. Generating
// here only plays the busy state and adds one more sample meeting; nothing is
// transcribed. Fixed sample data, no API.

interface Action { id: string; text: string; owner: string; done: boolean }
interface Meeting { id: string; title: string; at: string; summary: string; decisions: string[]; actions: Action[] }

const START: Meeting[] = [
  {
    id: 'm1',
    title: 'Pricing review',
    at: 'Oct 12, 2026, 4:10 PM',
    summary:
      'The team reviewed Pro plan pricing after the finance review and agreed to move to $39 from 1 November. Annual customers stay on their current rate until they renew.',
    decisions: ['Raise the Pro plan to $39 from 1 November', 'Keep annual customers on their current rate until renewal'],
    actions: [
      { id: 'a1', text: 'Update the pricing page', owner: 'dana', done: false },
      { id: 'a2', text: 'Email affected monthly customers', owner: 'maria', done: false },
      { id: 'a3', text: 'Confirm the invoice template with Finance', owner: 'leo', done: true },
    ],
  },
  {
    id: 'm2',
    title: 'Release planning',
    at: 'Oct 9, 2026, 10:00 AM',
    summary: 'The team agreed the October release scope and who owns the queue migration.',
    decisions: ['Ship the queue migration in the October release'],
    actions: [
      { id: 'b1', text: 'Write the rollback plan', owner: 'leo', done: false },
      { id: 'b2', text: 'Brief support on the change', owner: 'dana', done: false },
    ],
  },
];

const GENERATED: Meeting = {
  id: 'm3',
  title: 'Customer escalation review',
  at: 'Just now',
  summary: 'The team went through two open escalations and agreed owners and dates for both.',
  decisions: ['Assign one owner per escalation until it is closed'],
  actions: [
    { id: 'c1', text: 'Reply to the Meridian escalation', owner: 'maria', done: false },
    { id: 'c2', text: 'Share the fix timeline with the customer', owner: 'dana', done: false },
  ],
};

const MODES = [
  { key: 'transcript', label: 'Transcript', icon: 'file-text' },
  { key: 'audio', label: 'Audio', icon: 'mic' },
  { key: 'record', label: 'Record', icon: 'radio' },
] as const;

const HINT: Record<(typeof MODES)[number]['key'], string> = {
  transcript: 'Paste the meeting transcript here…',
  audio: 'Choose an audio file to transcribe',
  record: 'Record the meeting in your browser',
};

export function MeetingsPreview() {
  const mode = usePreviewMode();
  const [meetings, setMeetings] = useState<Meeting[]>(START);
  const [selectedId, setSelectedId] = useState('m1');
  const [input, setInput] = useState<(typeof MODES)[number]['key']>('transcript');
  const [busy, setBusy] = useState(false);
  const timer = useRef<number | null>(null);
  useEffect(() => () => { if (timer.current) window.clearTimeout(timer.current); }, []);

  const selected = meetings.find((m) => m.id === selectedId) ?? meetings[0];

  const generate = () => {
    if (busy) return;
    setBusy(true);
    timer.current = window.setTimeout(() => {
      setMeetings((ms) => (ms.some((m) => m.id === GENERATED.id) ? ms : [GENERATED, ...ms]));
      setSelectedId(GENERATED.id);
      setBusy(false);
    }, 1200);
  };

  const toggle = (a: Action) =>
    setMeetings((ms) => ms.map((m) => (m.id === selected.id ? { ...m, actions: m.actions.map((x) => (x.id === a.id ? { ...x, done: !x.done } : x)) } : m)));

  return (
    <div className="mp xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="clipboard-list" size={13} /> <b>Meeting Minutes</b>
          </span>
          <span className="xs-sample">Sample data</span>
        </header>

        <div className="xs-meet">
          <div className="xs-meet__new">
            <div className="xs-seg3" role="tablist">
              {MODES.map((m) => (
                <button key={m.key} type="button" role="tab" aria-selected={input === m.key} className={input === m.key ? 'is-on' : ''} onClick={() => setInput(m.key)}>
                  <Icon name={m.icon} size={12} /> {m.label}
                </button>
              ))}
            </div>
            <div className="xs-field-box">Meeting title (optional)</div>
            <div className="xs-field-box xs-field-box--area">{HINT[input]}</div>
            <button type="button" className="xs-btn xs-btn--solid xs-btn--wide" onClick={generate} disabled={busy}>
              <Icon name={busy ? 'refresh-cw' : 'clipboard-list'} size={13} className={busy ? 'xs-spin' : undefined} />
              {busy ? 'Generating minutes…' : 'Generate minutes'}
            </button>

            <p className="xs-meet__label">Recent meetings</p>
            <ul className="xs-meet__list">
              {meetings.map((m) => (
                <li key={m.id}>
                  <button type="button" className={`xs-meet__item${m.id === selected.id ? ' is-on' : ''}`} onClick={() => setSelectedId(m.id)}>
                    <b>{m.title}</b>
                    <small>{m.at}</small>
                  </button>
                </li>
              ))}
            </ul>
          </div>

          <div className="xs-meet__minutes">
            <h4>{selected.title}</h4>
            <p className="xs-muted-line">{selected.at}</p>

            <p className="xs-label">Summary</p>
            <p className="xs-body">{selected.summary}</p>

            <p className="xs-label"><Icon name="gavel" size={12} /> Decisions</p>
            <ul className="xs-bullets">
              {selected.decisions.map((d) => (
                <li key={d}>{d}</li>
              ))}
            </ul>

            <p className="xs-label"><Icon name="list-checks" size={12} /> Action items</p>
            <ul className="xs-checks">
              {selected.actions.map((a) => (
                <li key={a.id}>
                  <button type="button" onClick={() => toggle(a)} aria-pressed={a.done}>
                    <Icon name={a.done ? 'circle-check' : 'circle'} size={15} />
                    <span className={a.done ? 'is-done' : ''}>
                      {a.text} <em>@{a.owner}</em>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </div>
    </div>
  );
}
