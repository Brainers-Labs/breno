-- 027: Extend the existing feature_flags table (from 008) for progressive
-- delivery (H5.3): add a rollout percentage and allow per-org rows.
-- 008 created feature_flags(id, org_id, key UNIQUE, enabled, ...). The global
-- UNIQUE(key) prevents per-org overrides, so we replace it with scoped partial
-- unique indexes.

ALTER TABLE feature_flags
    ADD COLUMN IF NOT EXISTS rollout_percentage INT NOT NULL DEFAULT 100;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'feature_flags_rollout_pct_chk'
    ) THEN
        ALTER TABLE feature_flags
            ADD CONSTRAINT feature_flags_rollout_pct_chk
            CHECK (rollout_percentage BETWEEN 0 AND 100);
    END IF;
END $$;

-- Drop the global UNIQUE(key) so the same flag can have a global row plus
-- per-org override rows.
ALTER TABLE feature_flags DROP CONSTRAINT IF EXISTS feature_flags_key_key;

-- Exactly one global row per key, and at most one row per (key, org).
CREATE UNIQUE INDEX IF NOT EXISTS idx_feature_flags_global
    ON feature_flags (key) WHERE org_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_feature_flags_org
    ON feature_flags (key, org_id) WHERE org_id IS NOT NULL;
