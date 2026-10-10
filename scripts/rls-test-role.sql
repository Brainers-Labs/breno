-- The non-superuser role the test suite runs as when row-level security is
-- enforced (10A).
--
-- Why a second role exists at all: every RLS policy in this schema is bypassed
-- for superusers and for a table's owner. CI applies the migrations as
-- `postgres`, so the whole suite has always run as a role the policies cannot
-- see — the isolation tests passed whether or not the policies were correct,
-- and a table with no policy at all looked exactly like a table with a good
-- one. Running the suite as brainers_rls_test (NOSUPERUSER, NOBYPASSRLS) is
-- what makes the policies load-bearing: a query with no org in its context now
-- returns nothing instead of everything.
--
-- The role is deliberately NOT the application role. brainers_app is the
-- role the API runs as; brainers_rls_test is a throwaway that CI creates,
-- grants to, and discards with the database. Keeping them apart means a
-- change to the test role's privileges can never quietly loosen production.
--
-- Usage (as a superuser, or any role with CREATEROLE):
--
--   psql -v ON_ERROR_STOP=1 -v rls_test_password="$RLS_TEST_PASSWORD" \
--        -d company_brain_test -f scripts/rls-test-role.sql
--
-- The password is passed in rather than written here: this file is committed,
-- and a credential in the repository is a credential in every fork. CI feeds
-- it from a job-local value; nothing else is secret about the role.
--
-- Run it AFTER the migrations: the grants below are on the tables that exist
-- at the time, and ALTER DEFAULT PRIVILEGES only covers objects created
-- afterwards by the role that runs this file.

\set ON_ERROR_STOP on

-- Create, or re-point at a new password. Two statements rather than a DO
-- block because psql does not interpolate :variables inside dollar-quoting.
SELECT format(
         'CREATE ROLE brainers_rls_test LOGIN NOSUPERUSER NOBYPASSRLS CREATEDB PASSWORD %L',
         :'rls_test_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_rls_test')
\gexec

SELECT format('ALTER ROLE brainers_rls_test PASSWORD %L', :'rls_test_password')
\gexec

-- CREATEDB is not decoration: the migrator tests create a scratch database,
-- apply every migration to it and drop it again. Without CREATEDB they fail
-- on the first line, and the one part of the system every deploy depends on
-- goes untested under the role that is supposed to be exercising it.

GRANT CONNECT ON DATABASE :"DBNAME" TO brainers_rls_test;

-- CREATE as well as USAGE: one test builds a throwaway table with an org_id and
-- no foreign key, to stand in for the mistake migration 097 exists to prevent,
-- and drops it again — the purge has to be shown reporting it rather than
-- assumed to notice. USAGE alone is enough to run statements through the
-- schema; building the probe needs CREATE.
GRANT USAGE, CREATE ON SCHEMA public TO brainers_rls_test;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO brainers_rls_test;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO brainers_rls_test;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO brainers_rls_test;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO brainers_rls_test;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO brainers_rls_test;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT EXECUTE ON FUNCTIONS TO brainers_rls_test;

-- POSTGIS/vector and friends are NOT granted here. The extension objects the
-- suite touches live in the extensions' own schemas (public, in this image),
-- and GRANT ... ON ALL TABLES above already reached them; what a non-superuser
-- cannot do is *create* an extension, which is why the CI database setup
-- installs them into template1 — see the comment in .github/workflows/ci.yml.
