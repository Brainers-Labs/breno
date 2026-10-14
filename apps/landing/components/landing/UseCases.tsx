'use client';

import React, { useEffect, useState } from 'react';
import { Icon, type IconName } from './dashboard/icons';
import { AskPreview } from './screens/AskPreview';
import { MeetingsPreview } from './screens/MeetingsPreview';
import { DecisionsPreview } from './screens/DecisionsPreview';
import './functions/functions.css';

/**
 * "Capabilities": how teams use the product, by function.
 *
 * This section used to draw five invented workflows (nodes tagged INPUT / LLM /
 * ACTION with token counts, timings and model names) for incident postmortems,
 * due-diligence matrices and SOC 2 evidence packages. None of that exists:
 * workflows and agents are hidden surfaces, and the postmortem, diligence and
 * compliance-mapping features were never built. It now shows three things the
 * product does today, each as a copy of its own screen:
 *
 *   Engineering -> Ask (cited answers over Slack, GitHub, Linear, Jira, ...)
 *   Operations  -> Meeting Minutes (summary, decisions, action items)
 *   Leadership  -> Memory -> Decisions, and the graph's time travel
 *
 * Compliance is deliberately not a tab: the Security section already shows its
 * real evidence (the append-only audit log, the read rule, export checksums).
 */

type Key = 'engineering' | 'operations' | 'leadership';

const TABS: {
  key: Key;
  icon: IconName;
  title: string;
  sub: string;
  heading: string;
  text: string;
  points: string[];
  screen: React.ReactNode;
}[] = [
  {
    key: 'engineering',
    icon: 'message-square',
    title: 'Engineering',
    sub: 'Find why it was built that way',
    heading: 'Ask, and see where the answer came from',
    text:
      'Breno answers from what your team already wrote down in Slack, GitHub, Linear, Jira, Notion and Drive. Every claim carries a numbered citation you can open, with the quoted passage, where it came from and how well it matched.',
    points: [
      'Numbered citations that show the exact passage',
      'A confidence figure and a “Why this answer?” explanation',
      'It says so when your knowledge does not contain the answer',
    ],
    screen: <AskPreview />,
  },
  {
    key: 'operations',
    icon: 'clipboard-list',
    title: 'Operations',
    sub: 'Turn meetings into follow-through',
    heading: 'From a recording to a checklist',
    text:
      'Paste a transcript, upload audio or record in the browser. Breno writes the summary, lists the decisions that were made, and turns the action items into a checklist with owners.',
    points: [
      'Transcript, audio or a live recording',
      'Decisions are kept, and searchable in Memory',
      'Action items you tick off as they get done',
    ],
    screen: <MeetingsPreview />,
  },
  {
    key: 'leadership',
    icon: 'scale',
    title: 'Leadership',
    sub: 'See what was decided, and when',
    heading: 'Decisions that keep their reasoning',
    text:
      'Each decision keeps why it was made, what else was considered, when it was decided and what replaced it. Slide the knowledge graph back in time to see how much Breno knew on an earlier day.',
    points: [
      'Active, superseded and reversed decisions',
      'Why, alternatives and outcome kept with each one',
      'Time travel: the graph as it was, over the last 14 days',
    ],
    screen: <DecisionsPreview />,
  },
];

export const UseCases: React.FC = () => {
  const [active, setActive] = useState<Key>('engineering');

  // /?uc=operations opens that tab (the old keys fall back to the first).
  useEffect(() => {
    const initial = new URLSearchParams(window.location.search).get('uc');
    if (initial && TABS.some((t) => t.key === initial)) setActive(initial as Key);
  }, []);

  // A card in the Solutions section can open a tab: it fires this event, then the anchor scrolls here.
  useEffect(() => {
    const onPick = (e: Event) => {
      const key = (e as CustomEvent<string>).detail;
      if (TABS.some((t) => t.key === key)) setActive(key as Key);
    };
    window.addEventListener('breno:usecase', onPick);
    return () => window.removeEventListener('breno:usecase', onPick);
  }, []);

  const tab = TABS.find((t) => t.key === active) ?? TABS[0];

  return (
    <section className="section section-alt" id="usecases">
      <div className="container">
        <p className="eyebrow reveal">CAPABILITIES</p>
        <h2 className="h2 reveal">One memory, used across your whole team</h2>
        <p className="section-sub reveal">
          Three ways teams use Breno every day, shown with the product&apos;s own screens.
        </p>

        <div className="fn reveal">
          <div className="fn-tabs" role="tablist" aria-label="Functions">
            {TABS.map((t) => (
              <button
                key={t.key}
                type="button"
                role="tab"
                id={`fn-tab-${t.key}`}
                aria-selected={active === t.key}
                aria-controls="fn-panel"
                className={`fn-tab${active === t.key ? ' is-on' : ''}`}
                onClick={() => setActive(t.key)}
              >
                <span className="fn-tab__icon"><Icon name={t.icon} size={16} /></span>
                <span className="fn-tab__text">
                  <b>{t.title}</b>
                  <small>{t.sub}</small>
                </span>
              </button>
            ))}
          </div>

          <div className="fn-stage" id="fn-panel" role="tabpanel" aria-labelledby={`fn-tab-${tab.key}`} key={tab.key}>
            <div className="fn-copy">
              <h3>{tab.heading}</h3>
              <p>{tab.text}</p>
              <ul>
                {tab.points.map((p) => (
                  <li key={p}>
                    <Icon name="check" size={15} /> {p}
                  </li>
                ))}
              </ul>
              <p className="fn-note">Every screen here is a copy of the product, drawn with sample data.</p>
            </div>
            <div className="fn-screen">{tab.screen}</div>
          </div>
        </div>
      </div>
    </section>
  );
};
