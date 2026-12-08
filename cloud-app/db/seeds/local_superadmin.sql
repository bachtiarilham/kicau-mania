SELECT pg_advisory_xact_lock(753122);

DO $fixture$
DECLARE
    fixture_uuid constant uuid := '6d6f636b-0001-4000-8000-000000000013';
    fixture_email constant text := 'superadmin@mock.kicau.test';
    fixture_id bigint;
    superadmin_role bigint;
BEGIN
    SELECT id INTO STRICT superadmin_role FROM iam.roles WHERE name = 'SUPERADMIN';
    SELECT numeric_id INTO fixture_id
    FROM migration_ids.legacy
    WHERE entity = 'iam.users' AND legacy_uuid = fixture_uuid;

    IF fixture_id IS NULL THEN
        fixture_id := nextval(pg_get_serial_sequence('iam.users', 'id'));
        INSERT INTO migration_ids.legacy (entity, legacy_uuid, numeric_id)
        VALUES ('iam.users', fixture_uuid, fixture_id);
    END IF;

    PERFORM set_config('app.actor_id', fixture_id::text, true);

    INSERT INTO iam.users (id, name, email, password_hash, email_verified_at, is_active)
    VALUES (
        fixture_id,
        'Superadmin Mock',
        fixture_email,
        'argon2id$v=19$m=65536,t=3,p=2$JvJoW2v11Lqh49+ZUxe4ng$iOJv7xl7mjtlkzFv3kyfae7A+cPBFMV06Ji9YpVrkJM',
        CURRENT_TIMESTAMP,
        true
    )
    ON CONFLICT (id) DO NOTHING;

    IF NOT EXISTS (SELECT 1 FROM iam.users WHERE id = fixture_id AND email = fixture_email) THEN
        RAISE EXCEPTION 'Local Superadmin fixture ID is already in use';
    END IF;

    INSERT INTO iam.arena_user_roles (arena_id, user_id, role_id)
    VALUES (NULL, fixture_id, superadmin_role)
    ON CONFLICT (arena_id, user_id, role_id) DO NOTHING;
END $fixture$;
