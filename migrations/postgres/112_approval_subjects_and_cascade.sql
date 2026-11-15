-- 112: approvals must accept the subjects the code already creates, and every
-- org-scoped table must be reachable from a workspace purge.
--
-- 108 introduced `mcp_capture` approvals but the 078 check constraint still
-- only allowed `action` and `workflow_step`, so `capture_note` failed at the
-- database. `harness_session` is added now for the C0 approval bridge.
--
-- 107/108 also created `demo_sandboxes` and `mcp_capture_drafts` without the
-- organizations FK that TestEveryOrgTableCascades requires. Orphan rows (an
-- org already gone) are removed before the constraints are added.

ALTER TABLE approvals DROP CONSTRAINT IF EXISTS chk_approval_subject;
ALTER TABLE approvals ADD CONSTRAINT chk_approval_subject CHECK (
    subject_type IN ('action', 'workflow_step', 'mcp_capture', 'harness_session')
);

DELETE FROM demo_sandboxes d
WHERE NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = d.org_id);

DELETE FROM mcp_capture_drafts m
WHERE NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = m.org_id);

ALTER TABLE demo_sandboxes DROP CONSTRAINT IF EXISTS fk_demo_sandboxes_org;
ALTER TABLE demo_sandboxes ADD CONSTRAINT fk_demo_sandboxes_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;

ALTER TABLE mcp_capture_drafts DROP CONSTRAINT IF EXISTS fk_mcp_capture_drafts_org;
ALTER TABLE mcp_capture_drafts ADD CONSTRAINT fk_mcp_capture_drafts_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
