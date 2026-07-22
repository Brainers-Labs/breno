-- 062: Group chat turns into conversations, scoped per user.
--
-- search_history had org_id (018) but no user_id — in a multi-member org,
-- every member's questions were indistinguishable in the same pool, and there
-- was no way to group a back-and-forth into one thread for a "chat history"
-- sidebar. Both are additive/nullable: existing rows simply don't show up in
-- anyone's personal history or conversation list, which is fine for a UX
-- feature (not a compliance backfill).

ALTER TABLE search_history ADD COLUMN IF NOT EXISTS user_id UUID;
ALTER TABLE search_history ADD COLUMN IF NOT EXISTS conversation_id UUID;

CREATE INDEX IF NOT EXISTS idx_search_history_user_conversation
    ON search_history(org_id, user_id, conversation_id, created_at DESC);
