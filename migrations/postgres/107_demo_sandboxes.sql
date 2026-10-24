-- 107: sandbox demo links.
--
-- A sandbox link (mode 'sandbox') does not sign a visitor into an existing
-- workspace. Each use creates a brand-new workspace and owner for that visitor,
-- seeds it with demo data through the normal upload path, and erases it again
-- when they log out (or when the link expires or is revoked).
--
-- demo_sandboxes is the registry of those workspaces. Seeding and erasing only
-- ever act on a workspace named here, so the machinery cannot be pointed at a
-- real one. It deliberately has no foreign key to the workspace or user: the
-- row outlives them as the record that they were wiped.

ALTER TABLE demo_access_links ADD COLUMN IF NOT EXISTS mode TEXT NOT NULL DEFAULT 'viewer';
ALTER TABLE demo_access_links ALTER COLUMN org_id DROP NOT NULL;
ALTER TABLE demo_access_links ALTER COLUMN user_id DROP NOT NULL;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'demo_access_links_mode_shape') THEN
        ALTER TABLE demo_access_links ADD CONSTRAINT demo_access_links_mode_shape CHECK (
            (mode = 'viewer'  AND org_id IS NOT NULL AND user_id IS NOT NULL) OR
            (mode = 'sandbox' AND org_id IS NULL     AND user_id IS NULL));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS demo_sandboxes (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    link_id    UUID NOT NULL REFERENCES demo_access_links (id) ON DELETE CASCADE,
    org_id     UUID NOT NULL UNIQUE,
    user_id    UUID NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    wiped_at   TIMESTAMPTZ,
    wipe_reason TEXT
);
CREATE INDEX IF NOT EXISTS idx_demo_sandboxes_live ON demo_sandboxes (link_id) WHERE wiped_at IS NULL;
