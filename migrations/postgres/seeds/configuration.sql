-- Seeding system configurations reference properties
INSERT INTO system_configuration (key, value, description)
VALUES 
    ('glm.api.model', 'glm-4', 'Default AI foundation model for extraction traversal sessions'),
    ('cache.ttl.seconds', '3600', 'Cache expiration parameters default for search tags matches')
ON CONFLICT (key) DO NOTHING;
