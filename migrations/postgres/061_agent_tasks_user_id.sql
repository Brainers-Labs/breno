-- agent_tasks previously carried only org_id — fine while every agent was
-- read-only advice, but NotificationAgent needs to know WHICH user in the
-- org asked to be reminded (a multi-member org submitting a task has no
-- other way to know who "notify me" refers to). Nullable: workflow-driven
-- tasks and existing rows have no specific submitting user, and that's a
-- valid state, not an error — NotificationAgent's own repo query treats an
-- absent user_id as "nothing to schedule" rather than crashing.
ALTER TABLE agent_tasks ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users(id) ON DELETE SET NULL;
