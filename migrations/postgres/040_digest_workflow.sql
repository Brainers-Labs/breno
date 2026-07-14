-- 040: Seed the flagship weekly-org-digest workflow (P5.4) for every org.
-- Nodes are the blueprint's named roles; HumanApproval suspends the run
-- before the side-effectful publish step (P5.3). Idempotent per org.

INSERT INTO workflow_templates (org_id, name, description, trigger_event)
SELECT o.id, 'weekly-org-digest',
       'Weekly organizational digest: research → write → verify → human approval → publish → memorize',
       'manual'
FROM organizations o
WHERE NOT EXISTS (
    SELECT 1 FROM workflow_templates t WHERE t.org_id = o.id AND t.name = 'weekly-org-digest'
);

INSERT INTO workflow_versions (workflow_template_id, version_number, definition, status)
SELECT t.id, 1, '{
  "steps": [
    {"node_id": "research", "agent_name": "DigestResearcher", "goal": "Gather the week''s knowledge-base changes and open decisions", "depends_on": []},
    {"node_id": "write", "agent_name": "DigestWriter", "goal": "Draft the weekly digest from the findings", "depends_on": ["research"]},
    {"node_id": "critique", "agent_name": "DigestCritic", "goal": "Verify the digest against the findings", "depends_on": ["write"]},
    {"node_id": "human_approval", "agent_name": "HumanApproval", "goal": "Leadership approves the digest before publication", "depends_on": ["critique"]},
    {"node_id": "publish", "agent_name": "DigestPublisher", "goal": "Publish the approved digest into the knowledge base", "depends_on": ["human_approval"]},
    {"node_id": "memorize", "agent_name": "DigestMemory", "goal": "Record the execution and remember the digest", "depends_on": ["publish"]}
  ]
}'::jsonb, 'Active'
FROM workflow_templates t
WHERE t.name = 'weekly-org-digest'
  AND NOT EXISTS (
    SELECT 1 FROM workflow_versions v WHERE v.workflow_template_id = t.id AND v.version_number = 1
  );
