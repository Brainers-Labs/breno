-- 049: card thumbnails.
--
-- A card is carried visually by its source's image; without one a grid of
-- captures reads as a wall of text. Stored as the remote URL rather than
-- copied bytes: these are public images on the source's own CDN, and holding a
-- reference avoids both the storage and the copyright question.

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS thumbnail_url TEXT;
