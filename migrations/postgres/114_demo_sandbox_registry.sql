-- 114: keep the demo sandbox registry after the workspace is purged.
--
-- 112 added an organizations FK to every org-scoped table, including
-- demo_sandboxes, to satisfy the cascade guard. That is wrong for this table:
-- 107 created it as the record that a visitor's workspace was wiped, and the
-- row deliberately outlives the workspace and account (its columns are also
-- unique, so a cascade would erase the audit trail). The sandbox purge updates
-- wiped_at/wipe_reason before deleting the workspace; this migration restores
-- the no-FK shape.

ALTER TABLE demo_sandboxes DROP CONSTRAINT IF EXISTS fk_demo_sandboxes_org;
