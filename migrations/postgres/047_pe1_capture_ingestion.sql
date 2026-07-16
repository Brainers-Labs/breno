-- Migration 047: PE1 Capture Ingestion
ALTER TABLE documents 
    ADD COLUMN source_url TEXT,
    ADD COLUMN capture_metadata JSONB DEFAULT '{}';

CREATE TABLE IF NOT EXISTS transcription_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id UUID NOT NULL,
    user_id UUID,
    doc_id UUID REFERENCES documents(id) ON DELETE CASCADE,
    duration_seconds INT NOT NULL DEFAULT 0,
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(50) NOT NULL,
    error_msg TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_documents_source_url ON documents(source_url) WHERE source_url IS NOT NULL;
