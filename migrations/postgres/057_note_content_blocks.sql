-- Block-based note editor (Phase 2): evidence gains an optional structured
-- content column alongside the existing plain-text extraction. NULL means
-- "no block structure saved yet" — every pre-existing row (captures,
-- uploads, bulk imports) keeps rendering from extracted_text unchanged; a
-- row only gains content_json the first time it's opened in the new editor.
ALTER TABLE evidence ADD COLUMN IF NOT EXISTS content_json JSONB;
