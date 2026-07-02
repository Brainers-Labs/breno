-- Database query optimizations: core index specifications for retrieval paths
CREATE INDEX IF NOT EXISTS idx_organizations_deleted_at ON organizations(deleted_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_deleted_at ON users(deleted_at) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_knowledge_sources_org_id ON knowledge_sources(org_id);
CREATE INDEX IF NOT EXISTS idx_knowledge_sources_deleted_at ON knowledge_sources(deleted_at) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_documents_org_id ON documents(org_id);
CREATE INDEX IF NOT EXISTS idx_documents_source_id ON documents(source_id);
CREATE INDEX IF NOT EXISTS idx_documents_hash ON documents(content_hash);
CREATE INDEX IF NOT EXISTS idx_documents_deleted_at ON documents(deleted_at) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_evidence_doc_id ON evidence(doc_id);
CREATE INDEX IF NOT EXISTS idx_evidence_deleted_at ON evidence(deleted_at) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_processing_jobs_doc_id ON processing_jobs(doc_id);
CREATE INDEX IF NOT EXISTS idx_processing_jobs_status ON processing_jobs(status);

CREATE INDEX IF NOT EXISTS idx_audit_logs_actor_id ON audit_logs(actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs(action);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at);
