-- 113: the runtime's own session id, so a control-plane restart can find the
-- OpenCode/DSH session it was driving without putting it in free-form context.
ALTER TABLE agent_sessions
    ADD COLUMN runtime_session_id TEXT NOT NULL DEFAULT '';
