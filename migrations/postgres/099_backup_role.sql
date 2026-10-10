-- 099: the backup role.
--
-- A pg_dump run as brainers_app cannot read a table under FORCE ROW LEVEL
-- SECURITY: pg_dump sets row_security = off to get every row, the policy
-- refuses that without BYPASSRLS, and the dump dies with
--
--   ERROR: query would be affected by row-level security policy for table ...
--
-- So the old infra/k8s/cronjob-backup.yaml, which dumped as brainers_app,
-- never produced a backup at all — every run failed. (Verified: that is the
-- exact error, not a silently empty archive.)
--
-- brainers_backup exists so the backup path can read every tenant's rows
-- without being the application.
--
-- The fix is a role that is allowed to bypass the policies, and BYPASSRLS is
-- that permission. It is granted here to brainers_backup alone:
--
--   * brainers_app must NEVER have it. The API's production fail-fast
--     (config.CheckDBRole) refuses to boot when its own role has BYPASSRLS,
--     because BYPASSRLS on the app role silently disables every tenant policy
--     added by migration 023 and 076-077 — the isolation 10A paid for.
--   * The backup role only ever reads (pg_read_all_data below), so it can
--     leak nothing by itself; the credential lives in a Secret and reaches
--     only the backup and restore jobs.
--
-- Creating a BYPASSRLS role needs BYPASSRLS or superuser. Where the migrating
-- role has neither — a locked-down production migrator — this file is a no-op
-- with a NOTICE and the operator creates the role out of band as a superuser;
-- docs/runbooks/restore.md carries the exact statement.
--
-- Rollback: DROP ROLE brainers_backup; (after revoking it from the jobs).

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_backup') THEN
        RAISE NOTICE '099: brainers_backup already exists; leaving its attributes alone';
        RETURN;
    END IF;
    IF NOT (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user) THEN
        RAISE NOTICE '099: current role may not create a BYPASSRLS role; create brainers_backup as a superuser (see docs/runbooks/restore.md). Skipping.';
        RETURN;
    END IF;
    CREATE ROLE brainers_backup LOGIN BYPASSRLS;
    RAISE NOTICE '099: created brainers_backup (LOGIN, BYPASSRLS). Set its password from the backup Secret: ALTER ROLE brainers_backup PASSWORD ''<DB_BACKUP_PASSWORD>'';';
END $$;

-- Read access for the dump. pg_read_all_data is a predefined role rather than
-- a one-off GRANT ... ON ALL TABLES because it also covers tables that later
-- migrations create; the one-off form would silently leave them out of the
-- backup as soon as the next feature shipped.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_backup') THEN
        RETURN;
    END IF;
    BEGIN
        GRANT pg_read_all_data TO brainers_backup;
    EXCEPTION WHEN insufficient_privilege THEN
        RAISE NOTICE '099: could not grant pg_read_all_data to brainers_backup; grant it as a superuser.';
    END;
    BEGIN
        EXECUTE format('GRANT CONNECT ON DATABASE %I TO brainers_backup', current_database());
        GRANT USAGE ON SCHEMA public TO brainers_backup;
    EXCEPTION WHEN insufficient_privilege THEN
        RAISE NOTICE '099: could not grant CONNECT/USAGE to brainers_backup; grant them as a superuser.';
    END;
END $$;
