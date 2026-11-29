DO $fixture$
DECLARE
    fixture_id constant uuid := '6d6f636b-0001-4000-8000-000000000013';
    fixture_email constant text := 'superadmin@mock.kicau.test';
    superadmin_role uuid;
BEGIN
    SELECT id INTO superadmin_role FROM iam.roles WHERE name = 'SUPERADMIN';
    IF superadmin_role IS NULL THEN
        RAISE EXCEPTION 'Local Superadmin fixture requires migration 016';
    END IF;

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

    INSERT INTO iam.user_roles (user_id, role_id)
    VALUES (fixture_id, superadmin_role)
    ON CONFLICT (user_id, role_id) DO NOTHING;
END $fixture$;
