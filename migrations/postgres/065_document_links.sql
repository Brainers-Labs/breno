-- Manual document-to-document links (PE audit item 1a): a user-curated
-- graph layer alongside the existing AI-inferred entity connections.
-- Undirected in meaning (linking A to B is the same as B to A), stored with
-- a single canonical row per pair rather than two.
CREATE TABLE IF NOT EXISTS document_links (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id     UUID NOT NULL,
    doc_id_a   UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    doc_id_b   UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT document_links_no_self_link CHECK (doc_id_a <> doc_id_b),
    -- Canonical ordering (doc_id_a < doc_id_b) is enforced in application
    -- code, not here — a CHECK can't compare UUIDs by insertion order
    -- portably, and the unique index below still stops true duplicates.
    CONSTRAINT document_links_unique_pair UNIQUE (org_id, doc_id_a, doc_id_b)
);

CREATE INDEX IF NOT EXISTS idx_document_links_doc_id_a ON document_links(doc_id_a);
CREATE INDEX IF NOT EXISTS idx_document_links_doc_id_b ON document_links(doc_id_b);
