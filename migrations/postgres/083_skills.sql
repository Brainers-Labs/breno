-- 083: skills (ADR-019). A skill is a living organizational procedure
-- (docs 02 §Skills): purpose, trigger, required context and tools, steps,
-- decision rules, exceptions, approval points, expected output, evidence
-- requirements and success metrics — versioned, reviewed, revertible.
-- Drafts (candidates) are never used by an agent: only a skill's approved
-- version reaches an agent at run time.

CREATE TABLE IF NOT EXISTS skills (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    owner_id         UUID REFERENCES users(id) ON DELETE SET NULL,
    status           TEXT NOT NULL DEFAULT 'active',
    -- The version agents use; NULL until a version is approved.
    approved_version INTEGER,
    latest_version   INTEGER NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_skill_status CHECK (status IN ('active', 'archived'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_skills_org_name ON skills (org_id, lower(name)) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS skill_versions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    skill_id              UUID NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    org_id                UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    version               INTEGER NOT NULL,
    -- candidate → approved | rejected; approved → superseded by the next.
    state                 TEXT NOT NULL DEFAULT 'candidate',
    purpose               TEXT NOT NULL,
    trigger               TEXT NOT NULL DEFAULT '',
    required_context      TEXT[] NOT NULL DEFAULT '{}',
    required_tools        TEXT[] NOT NULL DEFAULT '{}',
    steps                 JSONB NOT NULL DEFAULT '[]'::jsonb,
    decision_rules        TEXT[] NOT NULL DEFAULT '{}',
    exceptions            TEXT[] NOT NULL DEFAULT '{}',
    approval_points       TEXT[] NOT NULL DEFAULT '{}',
    expected_output       TEXT NOT NULL DEFAULT '',
    evidence_requirements TEXT[] NOT NULL DEFAULT '{}',
    success_metrics       TEXT[] NOT NULL DEFAULT '{}',
    -- manual | teach (drafted from a demonstration) | revert (copy of an
    -- earlier version); source_ref points at what it came from.
    source                TEXT NOT NULL DEFAULT 'manual',
    source_ref            JSONB NOT NULL DEFAULT '{}'::jsonb,
    based_on_version      INTEGER,
    created_by            UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reviewed_by           UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at           TIMESTAMPTZ,
    review_note           TEXT NOT NULL DEFAULT '',
    last_validated_at     TIMESTAMPTZ,
    CONSTRAINT uq_skill_version UNIQUE (skill_id, version),
    CONSTRAINT chk_skill_version_state CHECK (state IN ('candidate', 'approved', 'rejected', 'superseded')),
    CONSTRAINT chk_skill_version_source CHECK (source IN ('manual', 'teach', 'revert')),
    CONSTRAINT chk_skill_version_reviewed CHECK (state = 'candidate' OR reviewed_at IS NOT NULL)
);
-- At most one approved version per skill.
CREATE UNIQUE INDEX IF NOT EXISTS uq_skill_approved ON skill_versions (skill_id) WHERE state = 'approved';

-- Skills an agent version follows (their approved versions, at run time).
ALTER TABLE agent_versions ADD COLUMN IF NOT EXISTS skill_ids UUID[] NOT NULL DEFAULT '{}';

-- Tenant isolation (same mechanism as 023/076/078).
ALTER TABLE skills ENABLE ROW LEVEL SECURITY;
ALTER TABLE skills FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS skills_tenant_isolation ON skills;
CREATE POLICY skills_tenant_isolation ON skills
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE skill_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE skill_versions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS skill_versions_tenant_isolation ON skill_versions;
CREATE POLICY skill_versions_tenant_isolation ON skill_versions
    USING (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('app.current_org', true), '')::uuid);
