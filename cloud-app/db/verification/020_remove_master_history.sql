BEGIN;
SET LOCAL ROLE kicau_cloud_app;

DO $$
DECLARE
    owner_id bigint;
    bird_id bigint;
    species_id bigint;
    arena_id bigint;
    session_id bigint;
BEGIN
    IF to_regclass('iam.user_master_history') IS NOT NULL OR to_regclass('asset.bird_master_history') IS NOT NULL THEN
        RAISE EXCEPTION 'Master history tables still exist';
    END IF;

    PERFORM set_config('app.actor_id', '1', true);
    INSERT INTO iam.users(name) VALUES ('Migration QA owner') RETURNING id INTO owner_id;
    INSERT INTO iam.user_sessions(user_id, device_id, expires_at)
    VALUES (owner_id, 'migration-020', CURRENT_TIMESTAMP + INTERVAL '1 day') RETURNING id INTO session_id;

    UPDATE iam.users SET name = 'Migration QA owner updated' WHERE id = owner_id;
    UPDATE iam.users SET name = 'Migration QA owner updated' WHERE id = owner_id;
    IF (SELECT version FROM iam.users WHERE id = owner_id) <> 2 THEN
        RAISE EXCEPTION 'User version did not advance exactly once';
    END IF;
    IF (SELECT revoked_at FROM iam.user_sessions WHERE id = session_id) IS NOT NULL THEN
        RAISE EXCEPTION 'Editing the user revoked the session';
    END IF;

    INSERT INTO asset.arenas(name) VALUES ('Migration QA arena') RETURNING id INTO arena_id;
    INSERT INTO asset.gantangan(arena_id, number, baris, kolom) VALUES (arena_id, 1, 1, 1);
    INSERT INTO asset.bird_species(name) VALUES ('Migration QA species') RETURNING id INTO species_id;
    INSERT INTO asset.birds(name, owner_id, bird_species_id)
    VALUES ('Migration QA bird', owner_id, species_id) RETURNING id INTO bird_id;
    INSERT INTO asset.bird_ownership_history(bird_id, user_id, notes)
    VALUES (bird_id, owner_id, 'Migration QA ownership');

    UPDATE asset.birds SET name = 'Migration QA bird updated' WHERE id = bird_id;
    UPDATE asset.birds SET name = 'Migration QA bird updated' WHERE id = bird_id;
    IF (SELECT version FROM asset.birds WHERE id = bird_id) <> 2 THEN
        RAISE EXCEPTION 'Bird version did not advance exactly once';
    END IF;

    UPDATE iam.users SET deleted_at = CURRENT_TIMESTAMP WHERE id = owner_id;
    IF NOT EXISTS (SELECT FROM iam.users WHERE id = owner_id AND version = 3 AND NOT is_active) OR
       NOT EXISTS (SELECT FROM iam.user_sessions WHERE id = session_id AND revoked_at IS NOT NULL) THEN
        RAISE EXCEPTION 'Soft delete did not deactivate the user and revoke the session';
    END IF;
END;
$$;

ROLLBACK;
