-- 050: Active organization for multi-org membership (PE Phase A).
--
-- organization_members has always allowed a user to belong to many orgs
-- (UNIQUE(org_id,user_id)), but login/refresh resolved the session's org with an
-- arbitrary single-row join, pinning a user to one unpredictable org. This adds
-- the user's *chosen* active org so the resolution is deterministic and a switch
-- can persist across logins. The session's org still lives only in the JWT; this
-- column is the durable default the token is minted from.
ALTER TABLE users ADD COLUMN IF NOT EXISTS active_org_id UUID REFERENCES organizations(id);

-- Backfill: point each existing user at their most recently joined org so no
-- session changes behavior on first login after this migration.
UPDATE users u
SET active_org_id = m.org_id
FROM (
    SELECT DISTINCT ON (user_id) user_id, org_id
    FROM organization_members
    WHERE deleted_at IS NULL
    ORDER BY user_id, created_at DESC
) m
WHERE m.user_id = u.id AND u.active_org_id IS NULL;

-- The membership list ("which orgs am I in") and login both filter by user_id
-- alone; the UNIQUE(org_id,user_id) index is org-first, so it can't serve that.
CREATE INDEX IF NOT EXISTS idx_org_members_user
    ON organization_members (user_id)
    WHERE deleted_at IS NULL;
