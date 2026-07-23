-- Collections (PE audit item 1b): user-curated groups of library items, e.g.
-- "a project's notes" or "a course's readings". Deliberately not built on
-- top of `spaces` (migrations for ADR-010) — spaces are an org-wide
-- visibility/access-control primitive gated to org admins, the wrong shape
-- for "put these notes in a folder", which any user should be able to do for
-- their own items regardless of role.
CREATE TABLE IF NOT EXISTS collections (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    org_id     UUID NOT NULL,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_collections_org_user ON collections(org_id, user_id);

CREATE TABLE IF NOT EXISTS collection_documents (
    collection_id UUID NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    doc_id        UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    added_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (collection_id, doc_id)
);

CREATE INDEX IF NOT EXISTS idx_collection_documents_doc_id ON collection_documents(doc_id);
