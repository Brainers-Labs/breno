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

/**
 * Coin packs, with the currency switch. Naira is the default and is paid
 * through Paystack; dollars are a card payment. Every figure is passed in from
 * the page, which takes them from the same constants the billing code charges.
 */
export const PackPicker: React.FC<Props> = ({ ngn, usd, appUrl, showUsd = false }) => {
  const [cur, setCur] = useState<'ngn' | 'usd'>('ngn');
  const packs = cur === 'ngn' || !showUsd ? ngn : usd;
  const lowest = cur === 'ngn' || !showUsd ? Math.min(...ngn.map((p) => p.amountMinor / p.coins)) : null;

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

      <ul className="pr-packs" key={showUsd ? cur : 'ngn'}>
        {packs.map((p, i) => {
          const per = p.amountMinor / p.coins;
          const best = lowest !== null && per === lowest && ngn.length > 1;
          return (
            <li className={`pr-pack${best ? ' is-best' : ''}`} key={p.id} style={{ '--i': i } as React.CSSProperties}>
              {best && <span className="pr-pack__flag">Lowest per coin</span>}
              <p className="pr-pack__coins">
                <b>{p.coins.toLocaleString('en-US')}</b> coins
              </p>
              <p className="pr-pack__price">{money(p.amountMinor, cur)}</p>
              <p className="pr-pack__per">
                {money(per, cur, cur === 'ngn' ? 2 : 3)} per coin
              </p>
              <p className="pr-pack__vat">
                {cur === 'ngn' ? `${money(p.chargedMinor, 'ngn', 2)} with 7.5% VAT` : 'No tax added'}
              </p>
              <a className="pr-btn pr-btn--ghost" href={`${appUrl}/billing`}>
                Buy {p.coins.toLocaleString('en-US')} coins
              </a>
            </li>
          );
        })}
      </ul>
      <p className="pr-note">
        {cur === 'ngn' || !showUsd
          ? 'Naira packs are priced as their own product, not converted from dollars. VAT is added as a separate line when you pay, and only on this rail.'
          : 'Dollar packs are a straight one cent per coin. Buying is open to the workspace owner.'}
      </p>
    </div>
  );
};

export default PackPicker;
