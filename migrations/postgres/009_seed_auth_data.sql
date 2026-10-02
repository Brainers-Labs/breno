-- Seed data for Auth & Tenancy settings: set default admin password and roles
-- Default credentials: admin@company-brain.dev / password123
UPDATE users 
SET password_hash = '$2a$10$f4kEX1tGAFn7o49jl75AietssE1LafYJFzjp8l0Vx5U9qyuAs.coa', status = 'active'
WHERE email = 'admin@company-brain.dev';

-- Seed default roles
INSERT INTO roles (id, name, description)
VALUES 
    ('00000000-0000-0000-0000-000000000010', 'Super Admin', 'Root administrative control'),
    ('00000000-0000-0000-0000-000000000011', 'Organization Owner', 'Full control over active organization context'),
    ('00000000-0000-0000-0000-000000000012', 'Standard User', 'Default interactive member')
ON CONFLICT (name) DO NOTHING;

-- Seed default membership
INSERT INTO organization_members (org_id, user_id, role)
VALUES ('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'Super Admin')
ON CONFLICT (org_id, user_id) DO NOTHING;

-- Link admin user to Super Admin role
INSERT INTO user_roles (user_id, role_id)
VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000010')
ON CONFLICT DO NOTHING;

-- Seed permissions
INSERT INTO permissions (id, resource, action, description)
VALUES 
    ('00000000-0000-0000-0000-000000000020', 'users', 'read', 'View user profiles list'),
    ('00000000-0000-0000-0000-000000000021', 'users', 'write', 'Invite/Update/Delete users'),
    ('00000000-0000-0000-0000-000000000022', 'providers', 'read', 'View active providers list'),
    ('00000000-0000-0000-0000-000000000023', 'providers', 'write', 'Manage provider settings'),
    ('00000000-0000-0000-0000-000000000024', 'settings', 'read', 'View configurations settings'),
    ('00000000-0000-0000-0000-000000000025', 'settings', 'write', 'Update configuration settings overrides'),
    ('00000000-0000-0000-0000-000000000026', 'audit', 'read', 'View forensic audit logs'),
    ('00000000-0000-0000-0000-000000000027', 'system', 'manage', 'Deep health monitoring access')
ON CONFLICT (resource, action) DO NOTHING;

-- Seed dynamic policies
INSERT INTO policies (id, name, description)
VALUES ('00000000-0000-0000-0000-000000000030', 'Super Admin Policy', 'Bypasses all constraint checks')
ON CONFLICT (name) DO NOTHING;

-- Link dynamic permissions to policies
INSERT INTO policy_permissions (policy_id, permission_id, effect)
SELECT '00000000-0000-0000-0000-000000000030', id, 'allow' FROM permissions
ON CONFLICT DO NOTHING;
