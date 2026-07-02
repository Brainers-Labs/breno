-- Seeding sample documents indexes and evidence records
INSERT INTO knowledge_sources (id, org_id, name, source_type)
VALUES ('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', 'Local Upload Folder', 'document_upload')
ON CONFLICT (id) DO NOTHING;

INSERT INTO documents (id, org_id, source_id, title, content_hash, storage_path, status)
VALUES (
    '00000000-0000-0000-0000-000000000004',
    '00000000-0000-0000-0000-000000000001',
    '00000000-0000-0000-0000-000000000003',
    'ADR-008: Local Development Infrastructure',
    '8f4a62173e89df9c8b742a7e28bdf02d919aefcb10c4d8721e7845fef1092a4e',
    '/var/storage/adr-008.md',
    'completed'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO evidence (id, doc_id, extracted_text, confidence_score)
VALUES (
    '00000000-0000-0000-0000-000000000005',
    '00000000-0000-0000-0000-000000000004',
    'The development runtime is isolated inside Docker containers running Postgres 17 and Neo4j 5.',
    0.95
)
ON CONFLICT (id) DO NOTHING;
