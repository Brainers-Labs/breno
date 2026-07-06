-- 017: Repair RBAC — link roles to policies.
-- Before this migration there was no relationship between roles and policies,
-- so the permission lookup joined every policy_permission row to every user
-- with any role, granting all permissions to everyone.

-- 1. The missing join table
CREATE TABLE IF NOT EXISTS role_policies (
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    policy_id UUID NOT NULL REFERENCES policies(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, policy_id)
);

CREATE INDEX IF NOT EXISTS idx_role_policies_role ON role_policies(role_id);

-- 2. Per-role policies (009 only seeded the all-permissions Super Admin Policy)
INSERT INTO policies (id, name, description)
VALUES
    ('00000000-0000-0000-0000-000000000031', 'Organization Owner Policy', 'Full management of the active organization'),
    ('00000000-0000-0000-0000-000000000032', 'Standard User Policy', 'Read-only access to shared organization resources')
ON CONFLICT (name) DO NOTHING;

-- Organization Owner: everything except system:manage
INSERT INTO policy_permissions (policy_id, permission_id, effect)
SELECT '00000000-0000-0000-0000-000000000031', id, 'allow'
FROM permissions
WHERE NOT (resource = 'system' AND action = 'manage')
ON CONFLICT DO NOTHING;

-- Standard User: read-only surface
INSERT INTO policy_permissions (policy_id, permission_id, effect)
SELECT '00000000-0000-0000-0000-000000000032', id, 'allow'
FROM permissions
WHERE action = 'read' AND resource IN ('users', 'providers', 'settings')
ON CONFLICT DO NOTHING;

-- 3. Bind roles to their policies
INSERT INTO role_policies (role_id, policy_id)
VALUES
    ('00000000-0000-0000-0000-000000000010', '00000000-0000-0000-0000-000000000030'), -- Super Admin -> Super Admin Policy
    ('00000000-0000-0000-0000-000000000011', '00000000-0000-0000-0000-000000000031'), -- Organization Owner -> Owner Policy
    ('00000000-0000-0000-0000-000000000012', '00000000-0000-0000-0000-000000000032')  -- Standard User -> Standard User Policy
ON CONFLICT DO NOTHING;
