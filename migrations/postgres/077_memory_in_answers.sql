-- 077: Use memory when answering (Master Documentation: "remembers what
-- matters"; the mobile loop Capture → Breno remembers → Retrieve later).
--
-- The context orchestrator — which adds recalled memory and canonical-entity
-- context to every answer within a bounded token budget — was gated behind a
-- feature flag that was never seeded, so unknown-flag-means-off kept memory
-- out of every answer. Turn it on globally; per-workspace overrides can still
-- switch it off.
INSERT INTO feature_flags (key, enabled, description, rollout_percentage)
VALUES ('context_orchestrator', true,
        'Include recalled memory and entity context in answers', 100)
ON CONFLICT (key) WHERE org_id IS NULL
DO UPDATE SET enabled = true, rollout_percentage = 100, updated_at = NOW();

-- Answered questions are stored as working memory ("qa:<search_history id>").
-- They were written workspace-visible, but an answer can quote the asker's
-- private memories. Make each one private to the person who asked; drop any
-- whose asker can't be determined (working memory expires anyway).
UPDATE memory_records m
SET owner_id = sh.user_id, scope = 'private'
FROM search_history sh
WHERE m.key = 'qa:' || sh.id::text
  AND m.org_id = sh.org_id
  AND sh.user_id IS NOT NULL;

DELETE FROM memory_records
WHERE key LIKE 'qa:%' AND (owner_id IS NULL OR scope <> 'private');
