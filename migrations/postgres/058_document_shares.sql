-- Library item public share links (item 8, session PE follow-up): mirrors
-- quiz_shares (055) exactly — a random token is the entire access control,
-- same documented tradeoff, same no-org-scoping-on-read shape.
CREATE TABLE IF NOT EXISTS document_shares (
    token      VARCHAR(64) PRIMARY KEY,
    doc_id     UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_document_shares_doc_id ON document_shares(doc_id);
