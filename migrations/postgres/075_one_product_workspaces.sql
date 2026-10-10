-- 075: One product (Master Documentation ADR-009).
--
-- There is no Personal vs Enterprise edition any more: every tenant is a
-- workspace that starts with one member and grows into a team and an
-- organization. This migration removes the edition split from the data model:
--
--   1. plans      — one ladder: solo → team → organization → enterprise
--   2. roles      — one membership vocabulary: owner | admin | member | viewer
--   3. flags      — plan gates re-expressed on the new ladder
--   4. memory     — scope is about who may see a memory (private | workspace),
--                   not which edition it was captured in
--
-- organizations.account_type is kept for history only; application code no
-- longer reads it.

-- ── 1. Plans ────────────────────────────────────────────────────────────────
ALTER TABLE organizations DROP CONSTRAINT IF EXISTS chk_org_edition_plan;

UPDATE organizations SET plan = CASE
    WHEN account_type = 'personal'     AND plan = 'pro'   THEN 'team'
    WHEN account_type = 'personal'                        THEN 'solo'
    WHEN account_type = 'organization' AND plan = 'pro'   THEN 'organization'
    WHEN account_type = 'organization'                    THEN 'team'
    ELSE 'solo'
END
WHERE plan NOT IN ('solo', 'team', 'organization', 'enterprise');

ALTER TABLE organizations ALTER COLUMN plan SET DEFAULT 'solo';
ALTER TABLE organizations DROP CONSTRAINT IF EXISTS chk_org_plan;
ALTER TABLE organizations ADD CONSTRAINT chk_org_plan
    CHECK (plan IN ('solo', 'team', 'organization', 'enterprise'));

COMMENT ON COLUMN organizations.account_type IS
    'DEPRECATED (075): historical edition marker. One product — do not branch on it.';

-- ── 2. Membership roles ─────────────────────────────────────────────────────
-- Exactly one owner per workspace: the creator when recorded, otherwise the
-- earliest admin-like member. Other admin-like spellings become admin.
WITH admin_like AS (
    SELECT om.id, om.org_id, om.user_id, om.created_at, o.created_by
    FROM organization_members om
    JOIN organizations o ON o.id = om.org_id
    WHERE om.deleted_at IS NULL
      AND lower(om.role) IN ('admin', 'owner', 'organization owner', 'super admin')
),
ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY org_id
               ORDER BY (user_id = created_by) DESC NULLS LAST, created_at, id
           ) AS rn
    FROM admin_like
)
UPDATE organization_members om
SET role = CASE WHEN r.rn = 1 THEN 'owner' ELSE 'admin' END
FROM ranked r
WHERE om.id = r.id;

UPDATE organization_members
SET role = CASE
    WHEN lower(role) IN ('admin', 'owner', 'organization owner', 'super admin') THEN 'admin'
    WHEN lower(role) IN ('viewer', 'read-only viewer')                          THEN 'viewer'
    ELSE 'member'
END
WHERE role NOT IN ('owner', 'admin', 'member', 'viewer');

ALTER TABLE organization_members ALTER COLUMN role SET DEFAULT 'member';
ALTER TABLE organization_members DROP CONSTRAINT IF EXISTS chk_member_role;
ALTER TABLE organization_members ADD CONSTRAINT chk_member_role
    CHECK (role IN ('owner', 'admin', 'member', 'viewer'));

-- At most one active owner per workspace.
CREATE UNIQUE INDEX IF NOT EXISTS uq_one_owner_per_workspace
    ON organization_members (org_id)
    WHERE role = 'owner' AND deleted_at IS NULL;

-- Invitations carry the role the invitee will get.
UPDATE org_invitations SET role = CASE
    WHEN lower(role) IN ('admin', 'owner', 'organization owner', 'super admin') THEN 'admin'
    WHEN lower(role) IN ('viewer', 'read-only viewer')                          THEN 'viewer'
    ELSE 'member'
END
WHERE role NOT IN ('admin', 'member', 'viewer');
ALTER TABLE org_invitations ALTER COLUMN role SET DEFAULT 'member';
ALTER TABLE org_invitations DROP CONSTRAINT IF EXISTS chk_invitation_role;
ALTER TABLE org_invitations ADD CONSTRAINT chk_invitation_role
    CHECK (role IN ('admin', 'member', 'viewer'));

-- ── 3. Plan-gated feature flags ─────────────────────────────────────────────
ALTER TABLE feature_flags DROP CONSTRAINT IF EXISTS feature_flags_min_plan_chk;
UPDATE feature_flags SET min_plan = CASE min_plan
    WHEN 'free'  THEN 'solo'
    WHEN 'basic' THEN 'team'
    WHEN 'pro'   THEN 'organization'
    ELSE min_plan
END
WHERE min_plan IS NOT NULL;
ALTER TABLE feature_flags ADD CONSTRAINT feature_flags_min_plan_chk
    CHECK (min_plan IS NULL OR min_plan IN ('solo', 'team', 'organization', 'enterprise'));

-- ── 4. Memory visibility ────────────────────────────────────────────────────
-- 'personal' memories were captured as the user's own (their commitments,
-- snippets, uploads): they become private to that user. A personal memory
-- with no recorded owner in a single-owner workspace belongs to that owner.
UPDATE memory_records m
SET owner_id = om.user_id
FROM organization_members om
WHERE m.scope = 'personal'
  AND m.owner_id IS NULL
  AND om.org_id = m.org_id
  AND om.role = 'owner'
  AND om.deleted_at IS NULL;

UPDATE memory_records SET scope = CASE
    WHEN scope = 'personal' AND owner_id IS NOT NULL THEN 'private'
    ELSE 'workspace'
END
WHERE scope IS NULL OR scope NOT IN ('private', 'workspace');

ALTER TABLE memory_records ALTER COLUMN scope SET DEFAULT 'workspace';
ALTER TABLE memory_records DROP CONSTRAINT IF EXISTS chk_memory_scope;
ALTER TABLE memory_records ADD CONSTRAINT chk_memory_scope
    CHECK (scope IN ('private', 'workspace'));
-- A private memory must have an owner, or nobody could ever read it.
ALTER TABLE memory_records DROP CONSTRAINT IF EXISTS chk_private_memory_owner;
ALTER TABLE memory_records ADD CONSTRAINT chk_private_memory_owner
    CHECK (scope <> 'private' OR owner_id IS NOT NULL);

CREATE INDEX IF NOT EXISTS idx_memory_records_visibility
    ON memory_records (org_id, scope, owner_id);
