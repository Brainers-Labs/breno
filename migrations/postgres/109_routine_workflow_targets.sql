-- 109: routines may target a workflow template instead of an agent
-- definition (the digest trigger: a routine fires the seeded
-- weekly-org-digest template on a schedule, and its HumanApproval node
-- gates publication as always). Exactly one target is set.

ALTER TABLE routines ALTER COLUMN agent_definition_id DROP NOT NULL;
ALTER TABLE routines ADD COLUMN workflow_template_id UUID REFERENCES workflow_templates(id) ON DELETE CASCADE;
ALTER TABLE routines ADD CONSTRAINT chk_routine_target
    CHECK (num_nonnulls(agent_definition_id, workflow_template_id) = 1);
CREATE INDEX IF NOT EXISTS idx_routines_template ON routines (workflow_template_id) WHERE workflow_template_id IS NOT NULL;

ALTER TABLE routine_runs ADD COLUMN workflow_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL;
