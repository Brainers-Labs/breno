-- 048: plan-aware feature gates (PE0).
--
-- Editions ship different surfaces per plan, so a flag can now require a
-- minimum plan. NULL means "every plan", which is what every existing flag
-- gets — their behaviour is unchanged.

ALTER TABLE feature_flags
    ADD COLUMN IF NOT EXISTS min_plan VARCHAR(32);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'feature_flags_min_plan_chk'
    ) THEN
        ALTER TABLE feature_flags
            ADD CONSTRAINT feature_flags_min_plan_chk
            CHECK (min_plan IS NULL OR min_plan IN ('free', 'basic', 'pro'));
    END IF;
END $$;
