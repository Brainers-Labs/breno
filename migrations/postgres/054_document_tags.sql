-- 054: document tags.
--
-- The personal card grid groups by date but has no way to group by topic.
-- Tags are free-text labels the user attaches at capture time or from a
-- card's detail view; stored as a native array rather than a join table
-- since a card's own tag list, not cross-card tag search, is the only
-- query shape today.

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS tags TEXT[] NOT NULL DEFAULT '{}';
