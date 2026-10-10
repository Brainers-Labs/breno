-- 086: Coin wallet and ledger (ADR-014, Phase 7 billing). A wallet belongs
-- to a workspace (a Solo workspace is a wallet of one); coin_ledger is
-- append-only and is the source of truth — coin_wallets.balance is a cache
-- kept in sync in the same transaction as every ledger insert, purely so
-- reading the balance doesn't require summing the whole ledger every time.

CREATE TABLE IF NOT EXISTS coin_wallets (
    org_id     UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    balance    BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS coin_ledger (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    -- purchase | grant | usage | refund | reversal
    kind         TEXT NOT NULL CHECK (kind IN ('purchase', 'grant', 'usage', 'refund', 'reversal')),
    -- Positive for purchase/grant/refund, negative for usage/reversal. The
    -- wallet balance is (and must always equal) SUM(amount) for its org.
    amount       BIGINT NOT NULL CHECK (amount <> 0),
    -- Idempotency key: a Stripe/Paystack event ID for purchases, a metering
    -- event's own idempotency key for usage. Unique per org so a retried
    -- webhook or job can never double-post.
    idempotency_key TEXT NOT NULL,
    -- purchase only: which rail and what was actually charged, in the
    -- purchase's own currency's minor unit (cents, kobo).
    provider     TEXT,
    currency     TEXT,
    charged_minor BIGINT,
    -- Free-form context: usage metric name, grant reason, refund cause, etc.
    reason       TEXT NOT NULL DEFAULT '',
    created_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_coin_ledger_idempotency ON coin_ledger (org_id, idempotency_key);
CREATE INDEX IF NOT EXISTS idx_coin_ledger_org_created ON coin_ledger (org_id, created_at DESC);
