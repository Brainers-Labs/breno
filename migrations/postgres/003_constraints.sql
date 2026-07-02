-- Integrity constraints setup: foreign key cascading references and value limits
ALTER TABLE knowledge_sources
    ADD CONSTRAINT fk_knowledge_sources_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;

ALTER TABLE documents
    ADD CONSTRAINT fk_documents_org
    FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE,
    ADD CONSTRAINT fk_documents_source
    FOREIGN KEY (source_id) REFERENCES knowledge_sources(id) ON DELETE SET NULL;

ALTER TABLE evidence
    ADD CONSTRAINT fk_evidence_doc
    FOREIGN KEY (doc_id) REFERENCES documents(id) ON DELETE CASCADE;

ALTER TABLE processing_jobs
    ADD CONSTRAINT fk_processing_jobs_doc
    FOREIGN KEY (doc_id) REFERENCES documents(id) ON DELETE CASCADE;

-- Enforce strict status formats validation constraints
ALTER TABLE documents
    ADD CONSTRAINT chk_documents_status
    CHECK (status IN ('pending', 'processing', 'completed', 'failed'));

ALTER TABLE processing_jobs
    ADD CONSTRAINT chk_processing_jobs_status
    CHECK (status IN ('queued', 'active', 'succeeded', 'failed'));
