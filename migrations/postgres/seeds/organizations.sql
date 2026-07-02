-- Seeding organization reference metrics
INSERT INTO organizations (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'Default Hackathon Dev Org')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, email, name)
VALUES ('00000000-0000-0000-0000-000000000002', 'admin@company-brain.dev', 'Administrator Developer')
ON CONFLICT (email) DO NOTHING;
