-- 073: Personal Memory Taxonomy (Layer 3)
-- Adds explicit cognitive taxonomy categories per BRENO_VISION_AND_PRODUCT_SPLIT.md §3.2.
-- Categories: who_i_am, what_im_doing, what_happened, what_i_know, what_i_promised, what_breno_learned, what_breno_is_supposed_to_do

ALTER TABLE memory_records ADD COLUMN IF NOT EXISTS category TEXT;

-- Index for category-filtered retrieval within a workspace
CREATE INDEX IF NOT EXISTS idx_memory_records_category
    ON memory_records(workspace_id, category) WHERE category IS NOT NULL;

-- Backfill known patterns
UPDATE memory_records SET category = 'what_i_promised' WHERE key LIKE 'commitment:%' AND category IS NULL;
UPDATE memory_records SET category = 'what_happened' WHERE (key LIKE 'qa:%' OR key LIKE 'workflow_summary_%' OR key LIKE 'meeting:%') AND category IS NULL;
UPDATE memory_records SET category = 'what_breno_learned' WHERE (key LIKE 'correction:%' OR key LIKE 'pattern:%') AND category IS NULL;
UPDATE memory_records SET category = 'what_i_know' WHERE (key LIKE 'doc:%' OR key LIKE 'url:%' OR key LIKE 'snippet:%') AND category IS NULL;

-- Default remaining rows to 'what_i_know' if NULL
UPDATE memory_records SET category = 'what_i_know' WHERE category IS NULL;
