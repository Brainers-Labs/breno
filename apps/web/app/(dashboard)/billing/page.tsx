'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Coins, Loader2, Plus, Minus, ShoppingCart } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { KpiTile } from '@/components/dashboard/kpi-tile';
import { Card } from '@/components/ui/card';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';

interface LedgerEntry {
  id: string;
  kind: 'purchase' | 'grant' | 'usage' | 'refund' | 'reversal';
  amount: number;
  reason: string;
  provider?: string;
  currency?: string;
  created_at: string;
}

interface Pack {
  id: string;
  coins: number;
  currency: string;
  amount_minor: number;
}

const KIND_LABEL: Record<LedgerEntry['kind'], string> = {
  purchase: 'Purchase',
  grant: 'Grant',
  usage: 'Usage',
  refund: 'Refund',
  reversal: 'Reversal',
};

function formatMoney(amountMinor: number, currency: string): string {
  const major = amountMinor / 100;
  return currency === 'ngn'
    ? `₦${major.toLocaleString()}`
    : `$${major.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

// The coin wallet page (ADR-014): balance, buy more, and where every coin
// went — purchases, starter/support grants, usage and refunds. Buying is
// gated to owners/admins (the same rule the backend enforces on
// POST /billing/checkout); everyone else sees the same wallet, read-only.
export default function BillingPage() {
  const { user, loading: authLoading } = useAuth();
  const canBuy = isWorkspaceAdmin(user);

  const [balance, setBalance] = useState<number | null>(null);
  const [ledger, setLedger] = useState<LedgerEntry[]>([]);
  const [packs, setPacks] = useState<Pack[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [checkoutBusy, setCheckoutBusy] = useState<string | null>(null);
  const [checkoutError, setCheckoutError] = useState<string | null>(null);

  const loadWallet = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/billing/wallet')
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load the wallet.');
          return;
        }
        setBalance(d.data?.balance ?? 0);
        setLedger(Array.isArray(d.data?.ledger) ? d.data.ledger : []);
      })
      .catch(() => setError('Failed to reach the billing service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { loadWallet(); }, [loadWallet]);

  // Back from Paystack: the callback URL carries ?reference=. Ask the API to
  // confirm it with Paystack (it never trusts the browser) and credit the
  // wallet if the webhook has not already; both paths credit a payment once.
  useEffect(() => {
    const q = new URLSearchParams(window.location.search);
    const reference = q.get('reference') || q.get('trxref');
    if (q.get('checkout') !== 'paystack' || !reference) return;
    fetch(`/api/billing/paystack/verify?reference=${encodeURIComponent(reference)}`)
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false) {
          setCheckoutError(d.error?.message || 'Could not confirm the payment.');
        } else if (d.data?.credited) {
          loadWallet();
        } else {
          setCheckoutError('The payment has not completed, so no coins were added.');
        }
      })
      .catch(() => setCheckoutError('Could not confirm the payment.'))
      .finally(() => window.history.replaceState(null, '', '/billing'));
  }, [loadWallet]);

  useEffect(() => {
    if (!canBuy) return;
    fetch('/api/billing/packs')
      .then((r) => r.json())
      .then((d) => setPacks(Array.isArray(d.data) ? d.data : []))
      .catch(() => setPacks([]));
  }, [canBuy]);

  const buy = (packId: string) => {
    setCheckoutBusy(packId);
    setCheckoutError(null);
    fetch('/api/billing/checkout', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ pack_id: packId }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success === false || !d.data?.checkout_url) {
          setCheckoutError(d.error?.message || 'Could not start checkout.');
          setCheckoutBusy(null);
          return;
        }
        window.location.href = d.data.checkout_url;
      })
      .catch(() => {
        setCheckoutError('Failed to reach the billing service.');
        setCheckoutBusy(null);
      });
  };

  if (authLoading) {
    return (
      <DashboardLayout title="Billing">
        <div className="h-40" />
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout title="Billing">
      <div className="space-y-8 max-w-4xl mx-auto font-sans text-primary">
        <div className="flex flex-col gap-2">
          <h2 className="font-display text-2xl font-bold text-primary tracking-tight">Coin wallet</h2>
          <p className="text-sm text-secondary max-w-xl">
            Breno is paid for with coins, not seats. Every member&apos;s usage draws from this one workspace wallet — coins never expire.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary">{error}</div>
        )}

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          <KpiTile
            label="Balance"
            value={balance === null ? '—' : balance.toLocaleString()}
            detail="coins available"
            icon={Coins}
            tone="primary"
            loading={loading}
          />
        </div>

        {canBuy && (
          <Card className="p-6 space-y-4">
            <h3 className="font-display font-bold text-primary text-sm flex items-center gap-2">
              <ShoppingCart size={16} className="text-brand-emerald dark:text-brand-mint" /> Buy coins
            </h3>
            {checkoutError && (
              <div className="p-3 border border-hairline bg-surface-subtle rounded-lg text-xs text-secondary">{checkoutError}</div>
            )}
            {packs.length === 0 ? (
              <p className="text-sm text-secondary">
                Coin purchases aren&apos;t set up for this workspace yet — ask whoever manages billing to add Stripe or Paystack keys.
              </p>
            ) : (
              <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
                {packs.map((p) => (
                  <button
                    key={p.id}
                    onClick={() => buy(p.id)}
                    disabled={checkoutBusy !== null}
                    className="flex flex-col items-center gap-1 rounded-xl border border-hairline p-4 hover:border-brand-emerald dark:hover:border-brand-mint transition-colors disabled:opacity-50"
                  >
                    {checkoutBusy === p.id ? (
                      <Loader2 size={18} className="animate-spin text-brand-emerald dark:text-brand-mint" />
                    ) : (
                      <span className="font-display font-bold text-lg text-primary">{p.coins.toLocaleString()}</span>
                    )}
                    <span className="text-[11px] text-secondary">coins</span>
                    <span className="text-xs font-semibold text-brand-emerald dark:text-brand-mint">{formatMoney(p.amount_minor, p.currency)}</span>
                  </button>
                ))}
              </div>
            )}
          </Card>
        )}

        <Card className="p-0 overflow-hidden">
          <div className="p-5 pb-0">
            <h3 className="font-display font-bold text-primary text-sm">Recent activity</h3>
          </div>
          {loading && <div className="h-24 mx-5 my-4 rounded-xl bg-surface-subtle animate-pulse" />}
          {!loading && ledger.length === 0 && (
            <p className="py-12 text-center text-sm text-secondary">No activity yet.</p>
          )}
          {!loading && ledger.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs mt-2">
                <thead>
                  <tr className="border-b border-hairline text-[11px] uppercase font-bold tracking-wider text-secondary bg-surface-subtle">
                    <th className="px-5 py-3">When</th>
                    <th className="px-4 py-3">Kind</th>
                    <th className="px-4 py-3">Reason</th>
                    <th className="px-4 py-3 text-right">Coins</th>
                  </tr>
                </thead>
                <tbody>
                  {ledger.map((e) => (
                    <tr key={e.id} className="border-b border-hairline last:border-0 hover:bg-surface-subtle transition-colors">
                      <td className="px-5 py-3 text-secondary whitespace-nowrap">{new Date(e.created_at).toLocaleString()}</td>
                      <td className="px-4 py-3 text-primary">{KIND_LABEL[e.kind] ?? e.kind}</td>
                      <td className="px-4 py-3 text-secondary">{e.reason || '—'}</td>
                      <td className={`px-4 py-3 text-right font-mono font-bold flex items-center justify-end gap-1 ${e.amount >= 0 ? 'text-brand-emerald dark:text-brand-mint' : 'text-secondary'}`}>
                        {e.amount >= 0 ? <Plus size={11} /> : <Minus size={11} />}
                        {Math.abs(e.amount).toLocaleString()}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
    </DashboardLayout>
  );
}
