-- 097: a workspace purge that is complete by construction.
--
-- Deleting a workspace used to mean `DELETE FROM organizations` and hope. It
-- could not even do that: `users.active_org_id` referenced the row with no ON
-- DELETE action, so the delete always failed and the sweep fell back to hiding
-- the workspace — the "soft-delete fallback" in PurgeDeleted. Behind that, 43
-- tables carry `org_id` with no foreign key to `organizations`, so even once the
-- delete succeeded their rows would have been left behind: knowledge, memory,
-- audit trail, everything, still readable by id.
--
-- Both are fixed here. The 43 tables get ON DELETE CASCADE rather than being
-- deleted by a list in Go, because a list in Go is a list a new table can be
-- forgotten from; with the constraint, a table created tomorrow that carries
-- `org_id` either cascades or fails loudly at the first purge.
-- `TestEveryOrgTableCascades` (internal/integration) fails when a table with
-- `org_id` has neither a cascading foreign key nor an entry in its allowlist —
-- which is empty, and is meant to stay that way.
--
-- Row counts for the deletion receipt are gathered by the purge itself from
-- information_schema for the same reason: the receipt describes what was
-- actually there, not what a constant says should have been.

-- ---------------------------------------------------------------------------
-- 1. The blocking reference: a user's active workspace is now optional, and
--    losing the workspace once and for all leaves them with none rather than
--    making the workspace undeletable.
-- ---------------------------------------------------------------------------
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_active_org_id_fkey;
ALTER TABLE users ADD CONSTRAINT users_active_org_id_fkey
    FOREIGN KEY (active_org_id) REFERENCES organizations(id) ON DELETE SET NULL;

-- ---------------------------------------------------------------------------
-- 2. The org-scoped tables that had no reference at all (generated from
--    information_schema on a fully migrated database).
-- ---------------------------------------------------------------------------
ALTER TABLE agent_decisions ADD CONSTRAINT fk_agent_decisions_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE agent_goals ADD CONSTRAINT fk_agent_goals_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE agent_messages ADD CONSTRAINT fk_agent_messages_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE agent_plans ADD CONSTRAINT fk_agent_plans_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE agent_reflections ADD CONSTRAINT fk_agent_reflections_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE agent_tasks ADD CONSTRAINT fk_agent_tasks_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE audit_logs ADD CONSTRAINT fk_audit_logs_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE canonical_entities ADD CONSTRAINT fk_canonical_entities_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE collections ADD CONSTRAINT fk_collections_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE compliance_audits ADD CONSTRAINT fk_compliance_audits_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE compliance_policies ADD CONSTRAINT fk_compliance_policies_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE conversation_memory ADD CONSTRAINT fk_conversation_memory_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE decision_memory ADD CONSTRAINT fk_decision_memory_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE document_links ADD CONSTRAINT fk_document_links_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE entity_merge_candidates ADD CONSTRAINT fk_entity_merge_candidates_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE event_dlq ADD CONSTRAINT fk_event_dlq_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE event_outbox ADD CONSTRAINT fk_event_outbox_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE event_snapshots ADD CONSTRAINT fk_event_snapshots_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE event_store ADD CONSTRAINT fk_event_store_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE event_triggers ADD CONSTRAINT fk_event_triggers_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE execution_memory ADD CONSTRAINT fk_execution_memory_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE graph_health_scores ADD CONSTRAINT fk_graph_health_scores_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE graph_metrics ADD CONSTRAINT fk_graph_metrics_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE knowledge_comments ADD CONSTRAINT fk_knowledge_comments_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE knowledge_conflicts ADD CONSTRAINT fk_knowledge_conflicts_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE knowledge_shares ADD CONSTRAINT fk_knowledge_shares_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE knowledge_signals ADD CONSTRAINT fk_knowledge_signals_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE knowledge_spaces ADD CONSTRAINT fk_knowledge_spaces_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE learning_metrics ADD CONSTRAINT fk_learning_metrics_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE learning_patterns ADD CONSTRAINT fk_learning_patterns_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE meeting_action_items ADD CONSTRAINT fk_meeting_action_items_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE memory_feedback ADD CONSTRAINT fk_memory_feedback_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE memory_records ADD CONSTRAINT fk_memory_records_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE policy_violations ADD CONSTRAINT fk_policy_violations_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE processing_jobs ADD CONSTRAINT fk_processing_jobs_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE quiz_questions ADD CONSTRAINT fk_quiz_questions_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE relationship_candidates ADD CONSTRAINT fk_relationship_candidates_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE search_history ADD CONSTRAINT fk_search_history_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE transcription_logs ADD CONSTRAINT fk_transcription_logs_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE trust_alerts ADD CONSTRAINT fk_trust_alerts_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE usage_events ADD CONSTRAINT fk_usage_events_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE workflow_runs ADD CONSTRAINT fk_workflow_runs_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE workflow_templates ADD CONSTRAINT fk_workflow_templates_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;

-- ---------------------------------------------------------------------------
-- 3. The deletion receipt.
--
-- A workspace's owner is entitled to a record of what was destroyed, and the
-- record has to outlive the workspace — so this table deliberately has no
-- foreign key to `organizations` and is append-only, enforced by trigger rather
-- than by convention. It carries no personal data: a uuid, the workspace's name
-- as it was at the time, when it happened, and per-table row counts.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS deletion_receipts (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    subject_type        TEXT        NOT NULL,
    subject_id          UUID        NOT NULL,
    subject_label       TEXT        NOT NULL DEFAULT '',
    requested_by        UUID,
    deleted_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    rows_deleted        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    files_deleted       INTEGER     NOT NULL DEFAULT 0,
    graph_nodes_deleted INTEGER     NOT NULL DEFAULT 0,
    leftovers           JSONB       NOT NULL DEFAULT '[]'::jsonb,
    CONSTRAINT chk_deletion_receipts_subject CHECK (subject_type IN ('workspace', 'account'))
);

CREATE INDEX IF NOT EXISTS idx_deletion_receipts_subject
    ON deletion_receipts (subject_type, subject_id, deleted_at DESC);

CREATE OR REPLACE FUNCTION deletion_receipts_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'deletion_receipts is append-only: a receipt is evidence, not a record to edit';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_deletion_receipts_append_only ON deletion_receipts;
CREATE TRIGGER trg_deletion_receipts_append_only
    BEFORE UPDATE OR DELETE ON deletion_receipts
    FOR EACH ROW EXECUTE FUNCTION deletion_receipts_append_only();
