-- 101: the audit trail is append-only, enforced by the database.
--
-- The Audit screen tells people the trail is kept as an immutable record, and
-- the docs call audit_logs an "immutable log". Until now that was a habit of
-- the code, not a property of the database: nothing stopped an UPDATE or a
-- DELETE from any role, including the application's own. A bug, a stray
-- migration or a compromised endpoint could have quietly rewritten history.
--
-- This migration makes the claim true at the one place that can enforce it:
--
--   * a row trigger refuses every UPDATE and DELETE on audit_logs, for every
--     role, the table owner and superusers included (triggers fire for them);
--   * a statement trigger refuses TRUNCATE;
--   * UPDATE, DELETE and TRUNCATE are revoked from PUBLIC and, where it is not
--     the table's owner, from brainers_app, so the ordinary app connection is
--     stopped one step earlier, by privileges.
--
-- The one thing that must still be able to remove audit rows is deleting a
-- whole workspace: audit_logs.org_id references organizations ON DELETE
-- CASCADE (097), and a workspace that is erased takes its trail with it (the
-- complete-purge guarantee). The cascade runs inside the foreign-key trigger
-- (pg_trigger_depth() > 1) and only after the organization row is already
-- gone. A DELETE statement issued directly is depth 1, and an organization
-- that still exists never qualifies, so neither can be used to trim a live
-- workspace's history. Retention (security.retention_applied) never touches
-- this table, and account erasure scrubs authentication_events, not this
-- table, so no existing path is affected; a test pins each of those.
--
-- What this does not do, said plainly: a database superuser or the table
-- owner can still DROP the trigger. It protects against the application, other
-- roles and mistakes, not against the person who owns the database. Making
-- tampering by that person detectable (a hash chain over rows) is a separate
-- piece of work.
--
-- Rows written before this migration are covered from now on; nothing is
-- rewritten and no existing row changes.

CREATE OR REPLACE FUNCTION audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
BEGIN
    -- The cascade from a deleted workspace: inside the foreign-key trigger,
    -- and the organization is already gone.
    IF TG_OP = 'DELETE'
       AND pg_trigger_depth() > 1
       AND NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = OLD.org_id) THEN
        RETURN OLD;
    END IF;

    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = '42501',
              HINT = 'Audit rows are written once and never changed. A workspace''s trail is removed only when the workspace itself is deleted.';
END;
$$;

DROP TRIGGER IF EXISTS audit_logs_no_update_delete ON audit_logs;
CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_append_only();

DROP TRIGGER IF EXISTS audit_logs_no_truncate ON audit_logs;
CREATE TRIGGER audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_append_only();

-- Privileges, one step before the trigger. Skipped for a role that owns the
-- table: the owner's own privileges are what the foreign-key cascade runs
-- with, and revoking them would break workspace deletion.
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM PUBLIC;

DO $$
DECLARE tbl_owner TEXT;
BEGIN
    SELECT pg_get_userbyid(c.relowner) INTO tbl_owner FROM pg_class c WHERE c.oid = 'audit_logs'::regclass;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_app') AND tbl_owner <> 'brainers_app' THEN
        EXECUTE 'REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM brainers_app';
    END IF;
END
$$;
