'use client';

import React, { useEffect, useState } from 'react';
import { Icon, type IconName } from './icons';
import { DailyBars, GrowthChart, OriginBars, ReadableRing } from './charts';
import {
  ADDED_THIS_WEEK, ASK_EXAMPLES, ATTENTION, CHATS, DAILY, FAILED, LAST_EXPORT, ORIGINS, PROCESSING, READABLE,
  RECENT, SOURCES, TOTAL_ITEMS,
} from './data';
import './dashboard-preview.css';

// A faithful, self-contained copy of the app's Home screen for the landing
// page: the same shell (sidebar, header), the same cards and charts, drawn from
// fixed demo data so it needs no API. The charts, sidebar and header respond
// to hover; selecting a sidebar item moves the highlight but does not change
// the screen. It starts light (the landing is light-only today), has its own
// light/dark switch in the sidebar, and follows <html data-theme> if the
// landing ever sets one.

const NAV: { label: string; icon: IconName; badge?: boolean }[] = [
  { label: 'Home', icon: 'house' },
  { label: 'Knowledge', icon: 'library' },
  { label: 'Sources', icon: 'hash' },
  { label: 'Memory', icon: 'brain' },
  { label: 'Connect AI', icon: 'cable', badge: true },
  { label: 'Export', icon: 'package-open' },
  { label: 'More', icon: 'grip' },
];

const fmt = (n: number) => n.toLocaleString('en-US');

export function DashboardPreview() {
  const [mode, setMode] = useState<'light' | 'dark'>('light');
  const [active, setActive] = useState('Home');
  const [chatsOpen, setChatsOpen] = useState(true);
  const [drawer, setDrawer] = useState(false);

  // Follow the page's theme when it declares one.
  useEffect(() => {
    const root = document.documentElement;
    const sync = () => {
      const t = root.getAttribute('data-theme');
      if (t === 'dark' || t === 'light') setMode(t);
    };
    sync();
    const mo = new MutationObserver(sync);
    mo.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  }, []);

  // Close the mobile drawer with Escape.
  useEffect(() => {
    if (!drawer) return;
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setDrawer(false);
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [drawer]);

  const pick = (label: string) => {
    setActive(label);
    setDrawer(false);
  };

  return (
    <div className="container mockup-wrap reveal d3">
      <div className="dp-window" data-mode={mode}>
        <div className="dp-titlebar">
          <div className="dp-dots" aria-hidden="true">
            <i /><i /><i />
          </div>
          <div className="dp-url">
            <Icon name="search" size={11} strokeWidth={2} />
            app.breno.ng/home
          </div>
          <span className="dp-live" aria-hidden="true">Interactive preview</span>
        </div>

        <div className="dp dp-app">
          {drawer && <div className="dp-scrim" onClick={() => setDrawer(false)} aria-hidden="true" />}

          {/* ---------------------------------------------------------- sidebar */}
          <aside className={`dp-side${drawer ? ' is-open' : ''}`} aria-label="Main navigation">
            <div className="dp-panel dp-panel--top">
              <div className="dp-side-head">
                <div className="dp-logo">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src="/brand/web-logo-icon.png" alt="" width={30} height={30} draggable={false} />
                  <span>Breno</span>
                </div>
                <div className="dp-ws">
                  <button type="button" className="dp-ws-btn" aria-label="Switch workspace">
                    <span className="dp-ws-avatar">M</span>
                    <span className="dp-ws-text">
                      <b>Meridian Studio</b>
                      <small>ada@meridian.studio</small>
                    </span>
                    <Icon name="chevrons-up-down" size={14} />
                  </button>
                  <button type="button" className="dp-icon-btn dp-hide-sm" aria-label="Collapse sidebar">
                    <Icon name="panel-left" size={16} />
                  </button>
                </div>
              </div>

              <div className="dp-side-scroll">
                <button
                  type="button"
                  className="dp-chats-toggle"
                  aria-expanded={chatsOpen}
                  onClick={() => setChatsOpen((v) => !v)}
                >
                  Chats
                  <Icon name="chevron-down" size={14} className={chatsOpen ? '' : 'is-collapsed'} />
                </button>
                <button type="button" className="dp-newchat" onClick={() => pick('New Chat')} data-active={active === 'New Chat'}>
                  <Icon name="pencil-line" size={16} />
                  <span>New Chat</span>
                  <kbd>⌘⇧O</kbd>
                </button>
                {chatsOpen && (
                  <div className="dp-chats">
                    {CHATS.map((c) => (
                      <button key={c} type="button" className="dp-chat" onClick={() => pick(c)} data-active={active === c}>
                        {c}
                      </button>
                    ))}
                  </div>
                )}

                <nav className="dp-nav" aria-label="Sections">
                  {NAV.map((item) => (
                    <button
                      key={item.label}
                      type="button"
                      className="dp-nav-item"
                      data-active={active === item.label}
                      aria-current={active === item.label ? 'page' : undefined}
                      onClick={() => pick(item.label)}
                    >
                      <Icon name={item.icon} size={16} />
                      <span>{item.label}</span>
                      {item.badge && active !== item.label && <em className="dp-new">New</em>}
                    </button>
                  ))}
                </nav>
              </div>

              <div className="dp-side-foot">
                <div className="dp-credits">
                  <div>
                    <span>Credits</span>
                    <button type="button"><Icon name="zap" size={11} /> Choose plan</button>
                  </div>
                  <p><strong>12,500</strong><small>≈ $125.00</small></p>
                </div>
                <div className="dp-foot-row">
                  <span>Signed in</span>
                  <button type="button" className="dp-icon-btn dp-icon-btn--round" aria-label="Notifications">
                    <Icon name="bell" size={15} />
                  </button>
                  <button
                    type="button"
                    className="dp-icon-btn dp-icon-btn--round"
                    aria-label={mode === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                    onClick={() => setMode(mode === 'dark' ? 'light' : 'dark')}
                  >
                    <Icon name={mode === 'dark' ? 'sun' : 'moon'} size={15} />
                  </button>
                  <span className="dp-avatar" aria-hidden="true">A</span>
                </div>
              </div>
            </div>
          </aside>

          {/* ------------------------------------------------------------- main */}
          <div className="dp-mainwrap">
            <div className="dp-topbar">
              <button type="button" className="dp-icon-btn" aria-label="Open navigation" onClick={() => setDrawer(true)}>
                <Icon name="menu" size={18} />
              </button>
              <span>Home</span>
            </div>

            <main className="dp-main">
              <div className="dp-grid-bg" aria-hidden="true" />
              <div className="dp-page">
                <header className="dp-header">
                  <h3>Home</h3>
                </header>

                <AskBar />

                <div className="dp-stats">
                  <Stat label="Items kept" value={fmt(TOTAL_ITEMS)} note={`${fmt(ADDED_THIS_WEEK)} added this week · ${PROCESSING} processing`} />
                  <Stat label="Sources" value={String(SOURCES.total)} note={`Last synced ${SOURCES.lastSynced}`} />
                  <Stat label="Last export" value={LAST_EXPORT.when} note={`${fmt(LAST_EXPORT.items)} items`} />
                </div>

                <div className="dp-charts">
                  <Card title="Knowledge over time" className="dp-span2"><GrowthChart data={DAILY} /></Card>
                  <Card title="Read successfully">
                    <ReadableRing readable={READABLE} total={TOTAL_ITEMS} processing={PROCESSING} failed={FAILED} />
                  </Card>
                  <Card title="Added per day" className="dp-span2"><DailyBars data={DAILY} /></Card>
                  <Card title="Where it comes from"><OriginBars data={ORIGINS} /></Card>
                </div>

                <section className="dp-card dp-attn">
                  <div className="dp-card-head">
                    <h4><Icon name="triangle-alert" size={15} /> Needs attention</h4>
                  </div>
                  <ul className="dp-rows">
                    {ATTENTION.map((a) => (
                      <li key={a.name}>
                        <button type="button" className="dp-row">
                          <span className="dp-row-main"><b>{a.name}</b><small>{a.reason}</small></span>
                          <span className="dp-row-action">{a.action}</span>
                        </button>
                      </li>
                    ))}
                  </ul>
                </section>

                <section className="dp-card">
                  <div className="dp-card-head">
                    <h4>Recently added</h4>
                    <a className="dp-link" role="presentation">View all</a>
                  </div>
                  <ul className="dp-rows">
                    {RECENT.map((r) => (
                      <li key={r.title}>
                        <button type="button" className="dp-row">
                          <span className="dp-row-main"><b>{r.title}</b><small>{r.origin} · {r.when}</small></span>
                          <Icon name="chevron-right" size={15} className="dp-chev" />
                        </button>
                      </li>
                    ))}
                  </ul>
                </section>

                <div className="dp-export">
                  <button type="button" className="dp-btn dp-btn--secondary">
                    <Icon name="download" size={14} /> Export everything
                  </button>
                </div>
              </div>
            </main>
          </div>
        </div>
      </div>
    </div>
  );
}

function Card({ title, className = '', children }: { title: string; className?: string; children: React.ReactNode }) {
  return (
    <section className={`dp-card ${className}`}>
      <div className="dp-card-head"><h4>{title}</h4></div>
      <div className="dp-card-body">{children}</div>
    </section>
  );
}

function Stat({ label, value, note }: { label: string; value: string; note: string }) {
  return (
    <button type="button" className="dp-card dp-stat">
      <span className="dp-stat-label">{label}</span>
      <span className="dp-stat-value">{value}</span>
      <span className="dp-stat-note">{note}</span>
    </button>
  );
}

// The header's ask bar: it cycles through example questions as a typewriter.
function AskBar() {
  const [text, setText] = useState('');
  const [reduced, setReduced] = useState(false);

  useEffect(() => {
    setReduced(window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }, []);

  useEffect(() => {
    if (reduced) {
      setText(ASK_EXAMPLES[0]);
      return;
    }
    let q = 0;
    let i = 0;
    let dir = 1;
    let timer: ReturnType<typeof setTimeout>;
    const tick = () => {
      const full = ASK_EXAMPLES[q];
      i += dir;
      setText(full.slice(0, i));
      if (dir === 1 && i >= full.length) {
        dir = -1;
        timer = setTimeout(tick, 1700);
        return;
      }
      if (dir === -1 && i <= 0) {
        dir = 1;
        q = (q + 1) % ASK_EXAMPLES.length;
        timer = setTimeout(tick, 380);
        return;
      }
      timer = setTimeout(tick, dir === 1 ? 42 : 20);
    };
    timer = setTimeout(tick, 600);
    return () => clearTimeout(timer);
  }, [reduced]);

  return (
    <div className="dp-ask" role="search" aria-label="Ask your knowledge">
      <span className={`dp-ask-text${text ? '' : ' is-empty'}`}>
        {text || 'Ask your knowledge'}
        <i className="dp-caret" aria-hidden="true" />
      </span>
      <button type="button" className="dp-send" aria-label="Ask" tabIndex={-1}>
        <Icon name="arrow-up" size={16} strokeWidth={2} />
      </button>
    </div>
  );
}
