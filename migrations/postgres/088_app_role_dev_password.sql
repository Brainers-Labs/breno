-- 088: retire the published dev password of the brainers_app role.
--
-- Migration 023 created brainers_app with PASSWORD 'brainers_app_dev'. Any
-- database still accepting that password lets anyone who has read this repo
-- log in as the application. Old migrations are never rewritten, so this one
-- repairs existing databases in place, conservatively:
--
--   * Only when the stored password still IS the dev default (verified
--     against pg_authid, md5 or SCRAM-SHA-256) is it cleared (PASSWORD NULL).
--     A password an operator already set is left untouched, and the role keeps
--     LOGIN, its grants, and any trust/peer/cert authentication.
--   * pg_authid is readable only by superusers. When this runs as anything
--     else (e.g. production migrating as brainers_app itself) it is a no-op
--     with a NOTICE; the API's production fail-fast refuses DB_PASSWORD equal
--     to the dev default instead.
--
-- After this runs, password logins as brainers_app need a password set by an
-- operator, e.g. from the Kubernetes secret (infra/k8s/secret.example.yaml):
--     ALTER ROLE brainers_app PASSWORD '<DB_PASSWORD from the secret>';
-- docker-compose development connects as the postgres superuser and is not
-- affected.

CREATE OR REPLACE FUNCTION pg_temp.breno_hmac256(k BYTEA, m BYTEA) RETURNS BYTEA
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
    ik BYTEA;
    ok BYTEA;
    i  INT;
BEGIN
    IF length(k) > 64 THEN
        k := sha256(k);
    END IF;
    k := k || decode(repeat('00', 64 - length(k)), 'hex');
    ik := k;
    ok := k;
    FOR i IN 0..63 LOOP
        ik := set_byte(ik, i, get_byte(k, i) # 54);  -- 0x36
        ok := set_byte(ok, i, get_byte(k, i) # 92);  -- 0x5c
    END LOOP;
    RETURN sha256(ok || sha256(ik || m));
END $$;

-- True when `stored` (a pg_authid.rolpassword) is a hash of `pw`.
CREATE OR REPLACE FUNCTION pg_temp.breno_password_is(stored TEXT, rolname TEXT, pw TEXT) RETURNS BOOLEAN
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
    iter   INT;
    salt   BYTEA;
    u      BYTEA;
    acc    BYTEA;
    i      INT;
    j      INT;
    pwb    BYTEA := convert_to(pw, 'UTF8');
BEGIN
    IF stored IS NULL THEN
        RETURN FALSE;
    END IF;
    IF stored LIKE 'md5%' THEN
        RETURN stored = 'md5' || md5(pw || rolname);
    END IF;
    IF stored NOT LIKE 'SCRAM-SHA-256$%' THEN
        RETURN FALSE;
    END IF;
    -- SCRAM-SHA-256$<iter>:<salt>$<StoredKey>:<ServerKey>
    iter := split_part(split_part(stored, '$', 2), ':', 1)::INT;
    salt := decode(split_part(split_part(stored, '$', 2), ':', 2), 'base64');
    -- SaltedPassword = PBKDF2-HMAC-SHA256(pw, salt, iter), one 32-byte block.
    u := pg_temp.breno_hmac256(pwb, salt || '\x00000001'::BYTEA);
    acc := u;
    FOR i IN 2..iter LOOP
        u := pg_temp.breno_hmac256(pwb, u);
        FOR j IN 0..31 LOOP
            acc := set_byte(acc, j, get_byte(acc, j) # get_byte(u, j));
        END LOOP;
    END LOOP;
    -- StoredKey = SHA256(HMAC(SaltedPassword, "Client Key"))
    RETURN sha256(pg_temp.breno_hmac256(acc, convert_to('Client Key', 'UTF8')))
         = decode(split_part(split_part(stored, '$', 3), ':', 1), 'base64');
END $$;

DO $$
DECLARE
    stored TEXT;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'brainers_app') THEN
        RETURN;
    END IF;
    IF NOT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) THEN
        RAISE NOTICE '088: not running as a superuser; cannot check brainers_app''s password. If it is still the dev default, run: ALTER ROLE brainers_app PASSWORD NULL (or set a real one).';
        RETURN;
    END IF;
    SELECT rolpassword INTO stored FROM pg_authid WHERE rolname = 'brainers_app';
    IF pg_temp.breno_password_is(stored, 'brainers_app', 'brainers_app_dev') THEN
        ALTER ROLE brainers_app PASSWORD NULL;
        RAISE NOTICE '088: brainers_app still had the dev default password; it has been cleared. Set a real one with ALTER ROLE brainers_app PASSWORD ...';
    END IF;
END $$;

DROP FUNCTION pg_temp.breno_password_is(TEXT, TEXT, TEXT);
DROP FUNCTION pg_temp.breno_hmac256(BYTEA, BYTEA);
