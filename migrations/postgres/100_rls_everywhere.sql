-- 100: Row-level security for every remaining tenant-scoped table (10A).
--
-- 28 tables carried the policy from 023/032/043/076/078/081/082/083/084/087/090;
-- the other 63 tables with an org_id/workspace_id column did not, so for those
-- the database had no opinion at all about which workspace a row belonged to —
-- the application's own org filter was the only thing standing between one
-- workspace and another's rows. This migration puts the same policy on the 43
-- of them whose access is genuinely single-workspace. The remaining 20 are
-- exempt, named and justified below; a test
-- (`postgres/rls_pg_test.go`, TestRLSCoversEveryTenantTable) enumerates
-- the catalog and fails if a table with a tenant column is neither covered here
-- nor on that list, so a new table cannot quietly arrive without the decision
-- being made.
--
-- The mechanism is unchanged from 076: policies key off `app.current_org`,
-- which the pool sets per connection from the request/worker context
-- (`postgres.WithOrgID`/`ScopeToOrg`), and which is empty — excluding every row
-- — when nothing set it. FORCE means the table owner is subject to it too, so
-- this is not a promise about who connects.

-- ── Tables whose tenant column is org_id ────────────────────────────────────
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY[
        -- Agents: every statement in the agent repository filters org_id, and
        -- the background workers (digest, orchestrator, workflow engine) set
        -- the org on the context before they touch one.
        'agent_decisions', 'agent_goals', 'agent_messages', 'agent_plans',
        'agent_reflections', 'agent_tasks', 'agent_model_bindings',
        -- Platform records: audit service, calendar service, org settings,
        -- provider settings, usage metering — all read and written with an
        -- explicit org, none with a global scan.
        'audit_logs', 'calendar_events', 'organization_settings',
        'provider_settings', 'usage_events',
        -- Graph: candidates and metrics are written and read per workspace by
        -- the discovery/merge services and the Neo4j metrics cache.
        'canonical_entities', 'entity_merge_candidates',
        'relationship_candidates', 'graph_health_scores', 'graph_metrics',
        -- Governance and compliance.
        'compliance_audits', 'compliance_policies', 'policy_violations',
        -- Knowledge: labels, signals, sources, comments, links, collections.
        'knowledge_comments', 'knowledge_signals', 'knowledge_sources',
        'collections', 'document_links',
        -- Memory, meetings, quizzes, workflows.
        'conversation_memory', 'execution_memory', 'memory_feedback',
        'daily_briefings', 'meeting_action_items', 'meetings',
        'quiz_questions', 'quizzes', 'workflow_runs', 'workflow_templates',
        -- Metrics tables with no cross-workspace reader at all.
        'learning_metrics', 'learning_patterns', 'transcription_logs',
        -- The event store and its triggers: SaveEvent/ReplayAggregate/
        -- TakeSnapshot all carry org_id, and the router reads by org.
        'event_store', 'event_snapshots', 'event_triggers'
    ]
    LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_isolation', t);
        EXECUTE format('CREATE POLICY %I ON %I USING (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid) WITH CHECK (org_id = NULLIF(current_setting(''app.current_org'', true), '''')::uuid)', t || '_tenant_isolation', t);
    END LOOP;
END $$;

-- ── Tables whose tenant column is workspace_id ──────────────────────────────
-- Both columns are `UUID NOT NULL REFERENCES organizations(id)` (070), so the
-- workspace is the org under another name — the same shape 076 used for
-- `actions`. Kept as their own statements rather than folded into the loop
-- above so the column each policy reads stays visible.
ALTER TABLE knowledge_labels ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_labels FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS knowledge_labels_tenant_isolation ON knowledge_labels;
CREATE POLICY knowledge_labels_tenant_isolation ON knowledge_labels
    USING (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

ALTER TABLE label_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE label_grants FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS label_grants_tenant_isolation ON label_grants;
CREATE POLICY label_grants_tenant_isolation ON label_grants
    USING (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid)
    WITH CHECK (workspace_id = NULLIF(current_setting('app.current_org', true), '')::uuid);

-- ── Deliberately NOT covered, and why ───────────────────────────────────────
-- Each of these has a tenant column and none of them gets a policy. They fall
-- into three kinds; the same list, with the same reasons, is the allowlist in
-- TestRLSCoversEveryTenantTable.
--
-- (1) Global work queues. The row is *claimed* by whichever replica is free,
--     so the claim statement must see every workspace's rows — and the worker
--     then adopts the org the row names (postgres.ScopeToOrg) before touching
--     anything else. A policy here would make the queue silently empty:
--       sync_jobs (092), processing_jobs, import_jobs, export_jobs,
--       scheduled_notifications, event_outbox, event_dlq.
--     event_outbox/event_dlq are the dispatcher's: it polls with no tenant and
--     writes the dead-letter row from context.Background().
--
-- (2) Lookups that run before the tenant is known, or that are the tenant
--     lookup itself. The caller cannot supply an org to a policy that is what
--     tells it the org:
--       connectors (the queue's dueQuery and the webhook route join),
--       connector_webhook_routes (an external key → the workspace that owns
--         it; this is the cross-tenant read the design intends),
--       organization_members (resolved by the auth middleware before it sets
--         the request's org), org_invitations (accepted by token),
--       mfa_challenges (by token, mid-login), oauth_grants (by refresh token),
--       mcp_access_tokens (by token hash, pre-tenant),
--       whatsapp_links (inbound webhook, keyed by phone number),
--       zoom_accounts (Zoom webhook, keyed by account id),
--       artifact_share_links (public share token → the artifact's workspace).
--
-- (3) Billing, where the payment provider's webhook arrives with no session:
--     coin_wallets (autotopup enumerates every wallet) and coin_ledger
--     (purchases are recorded from the Stripe/Paystack webhook path).
--
-- feature_flags is a fourth kind on its own: `org_id IS NULL` means a global
-- flag (008), so the row that every workspace reads is one a policy keyed on
-- the current org would hide.
--
-- Known gap, recorded rather than papered over: `sync_logs` and
-- `connector_health` are keyed by connector_id and have no org column at all,
-- so no policy can be written for them. Their exposure is bounded by the
-- application's own join to the connector, which is itself exempt for the
-- queue's sake. Giving them an org_id is the fix and is not attempted here.
