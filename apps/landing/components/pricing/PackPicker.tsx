'use client';

import { useState } from 'react';

export interface PackView {
  id: string;
  coins: number;
  /** sticker price in the currency's minor unit, before tax */
  amountMinor: number;
  /** what is actually charged (sticker + VAT for naira), minor unit */
  chargedMinor: number;
}

interface Props {
  ngn: PackView[];
  usd: PackView[];
  appUrl: string;
  /** Dollar packs are bought through Stripe; offer them only where Stripe is set up. */
  showUsd?: boolean;
}

const money = (minor: number, cur: 'ngn' | 'usd', fraction = 0) => {
  const v = minor / 100;
  const s = v.toLocaleString('en-US', { minimumFractionDigits: fraction, maximumFractionDigits: fraction });
  return cur === 'ngn' ? `₦${s}` : `US$${s}`;
};

const TIERS = [
  { coins: 500, name: 'Starter', blurb: 'Try Breno on real material and see what a coin buys.' },
  { coins: 2000, name: 'Team', blurb: 'A workspace that asks and adds every week.', featured: true },
  { coins: 5000, name: 'Scale', blurb: 'A whole team drawing on one wallet, at the lowest rate of the three.' },
] as const;

const ICONS: Record<number, React.ReactNode> = {
  500: <path d="M12 3v18M7 8h7a3 3 0 0 1 0 6H8a3 3 0 0 0 0 6h9" />,
  2000: <path d="m13 2-9 12h7l-1 8 9-12h-7l1-8Z" />,
  5000: <path d="m12 3 9 5-9 5-9-5 9-5Zm-9 9 9 5 9-5M3 16l9 5 9-5" />,
};

/**
 * The coin packs as three plans, the middle one featured: a card each for
 * the packs people buy, with what the coins stand for. A fourth, larger pack
 * exists in the billing code and is offered in a line under the cards, so the
 * public page lists everything that can be bought. Naira is the default and is
 * paid through Paystack; dollars appear only where Stripe is set up. Every
 * figure is passed in from the page, which takes them from the same constants
 * the billing code charges, and the savings are computed from them.
 */
export const PackPicker: React.FC<Props> = ({ ngn, usd, appUrl, showUsd = false }) => {
  const [cur, setCur] = useState<'ngn' | 'usd'>('ngn');
  const live: 'ngn' | 'usd' = showUsd ? cur : 'ngn';
  const packs = live === 'ngn' ? ngn : usd;
  const byCoins = (c: number) => packs.find((p) => p.coins === c);
  const base = byCoins(500);
  const baseRate = base ? base.amountMinor / base.coins : 0;
  const bigger = packs.find((p) => p.coins === 10000);
  const dp = live === 'ngn' ? 2 : 3;

  return (
    <div className="pr-picker" data-rv="up">
      {showUsd && (
        <div className="pr-seg" role="group" aria-label="Currency">
          <button type="button" aria-pressed={cur === 'ngn'} onClick={() => setCur('ngn')}>
            Naira <small>Paystack</small>
          </button>
          <button type="button" aria-pressed={cur === 'usd'} onClick={() => setCur('usd')}>
            Dollars <small>Card</small>
          </button>
        </div>
      )}

      <ul className="pr-plans" key={live}>
        {TIERS.map((t, i) => {
          const p = byCoins(t.coins);
          if (!p) return null;
          const rate = p.amountMinor / p.coins;
          const saving = baseRate && rate < baseRate ? Math.round((1 - rate / baseRate) * 100) : 0;
          const feats = [
            `${p.coins.toLocaleString('en-US')} coins`,
            saving ? `${saving}% less per coin than Starter` : 'The simplest way in',
            `Up to ${p.coins.toLocaleString('en-US')} questions or pages added`,
            t.coins === 500 ? 'Coins never expire' : 'Every member draws on one wallet',
            live === 'ngn' ? 'VAT shown as its own line' : 'No tax added',
          ];
          return (
            <li
              key={p.id}
              className={`pr-plan${'featured' in t ? ' is-featured' : ''}`}
              {...('featured' in t ? { 'data-theme': 'dark' } : {})}
              style={{ '--i': i } as React.CSSProperties}
            >
              <div className="pr-plan__top">
                <span className="pr-plan__icon" aria-hidden="true">
                  <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">{ICONS[t.coins]}</svg>
                </span>
                {'featured' in t && <span className="pr-plan__flag">Our pick</span>}
              </div>
              <span className="pr-plan__name">{t.name}</span>
              <p className="pr-plan__price">
                <b>{money(p.amountMinor, live)}</b>
                <span>for {p.coins.toLocaleString('en-US')} coins</span>
              </p>
              <p className="pr-plan__rate">
                {money(rate, live, dp)} per coin{live === 'ngn' ? ` · ${money(p.chargedMinor, 'ngn', 2)} with 7.5% VAT` : ''}
              </p>
              <p className="pr-plan__blurb">{t.blurb}</p>
              <ul className="pr-plan__list">
                {feats.map((f) => (
                  <li key={f}>
                    <svg viewBox="0 0 16 16" width="16" height="16" aria-hidden="true"><circle cx="8" cy="8" r="8" fill="currentColor" opacity="0.16" /><path d="m4.8 8.3 2.1 2.1 4.3-4.8" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" /></svg>
                    <span>{f}</span>
                  </li>
                ))}
              </ul>
              <a className="pr-plan__btn" href={`${appUrl}/billing`}>
                Buy {p.coins.toLocaleString('en-US')} coins
                <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
              </a>
            </li>
          );
        })}
      </ul>

      <p className="pr-note">
        {bigger && (
          <>
            Need more? A {bigger.coins.toLocaleString('en-US')}-coin pack is {money(bigger.amountMinor, live)} ({money(bigger.amountMinor / bigger.coins, live, dp)} per coin
            {live === 'ngn' ? `, ${money(bigger.chargedMinor, 'ngn', 2)} with VAT` : ''}) and is in the app next to these.{' '}
          </>
        )}
        {live === 'ngn'
          ? 'Naira packs are priced as their own product, not converted from dollars. VAT is added as a separate line when you pay, and only on this rail.'
          : 'Dollar packs are a straight one cent per coin. Buying is open to the workspace owner.'}
      </p>
    </div>
  );
};

export default PackPicker;
