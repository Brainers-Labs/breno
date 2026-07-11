-- 033: Governance is org self-service, not a platform-super-admin function.
-- The /governance/policies routes were gated behind system:manage, which the
-- Organization Owner policy explicitly excludes (017) — so an org's own admin
-- could never manage their org's policies (403). Give governance its own
-- permission and grant it to the Organization Owner.

INSERT INTO permissions (id, resource, action, description)
VALUES ('00000000-0000-0000-0000-000000000028', 'governance', 'manage', 'Manage organization governance policies')
ON CONFLICT DO NOTHING;

-- Grant to the Organization Owner Policy (the Super Admin Policy already
-- covers every permission, so it needs no change).
INSERT INTO policy_permissions (policy_id, permission_id, effect)
VALUES ('00000000-0000-0000-0000-000000000031', '00000000-0000-0000-0000-000000000028', 'allow')
ON CONFLICT DO NOTHING;
