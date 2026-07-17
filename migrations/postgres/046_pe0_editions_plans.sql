-- 046: editions and plans (PE0)
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS account_type VARCHAR(32) NOT NULL DEFAULT 'organization';
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS plan VARCHAR(32) NOT NULL DEFAULT 'basic';

-- Update existing organizations to sensible defaults
UPDATE organizations SET account_type = 'organization', plan = 'basic' WHERE account_type IS NULL OR plan IS NULL;

-- Add cross-column check constraint to ensure only valid edition + plan combinations exist
ALTER TABLE organizations ADD CONSTRAINT chk_org_edition_plan CHECK (
    (account_type = 'personal' AND plan IN ('free', 'pro')) OR
    (account_type = 'organization' AND plan IN ('basic', 'pro'))
);

-- Index the columns for faster routing and gating checks
CREATE INDEX IF NOT EXISTS idx_organizations_edition_plan ON organizations (account_type, plan);
