-- Migration 005: Expand document lifecycle status states for Phase 2.6
-- Replaces the original limited status constraint with the full lifecycle state machine

ALTER TABLE documents DROP CONSTRAINT IF EXISTS chk_documents_status;
ALTER TABLE documents ADD CONSTRAINT chk_documents_status CHECK (status IN (
    'uploading',
    'uploaded',
    'validating',
    'validated',
    'storing',
    'stored',
    'extracting',
    'text_extracted',
    'queued',
    'processing',
    'completed',
    'failed'
));

ALTER TABLE processing_jobs DROP CONSTRAINT IF EXISTS chk_processing_jobs_status;
ALTER TABLE processing_jobs ADD CONSTRAINT chk_processing_jobs_status CHECK (status IN (
    'queued',
    'processing',
    'completed',
    'failed',
    'cancelled'
));
