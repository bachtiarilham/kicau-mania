BEGIN;
SET LOCAL lock_timeout = '10s';

LOCK TABLE iam.user_roles, iam.arena_user_roles IN ACCESS EXCLUSIVE MODE;

ALTER TABLE iam.arena_user_roles
    ALTER COLUMN arena_id DROP NOT NULL,
    DROP CONSTRAINT arena_user_roles_arena_id_user_id_role_id_key,
    ADD CONSTRAINT arena_user_roles_arena_id_user_id_role_id_key
        UNIQUE NULLS NOT DISTINCT (arena_id, user_id, role_id);

INSERT INTO iam.arena_user_roles (arena_id, user_id, role_id)
SELECT NULL, user_id, role_id
FROM iam.user_roles;

DO $$
BEGIN
    IF EXISTS (
        SELECT user_id, role_id FROM iam.user_roles
        EXCEPT
        SELECT user_id, role_id FROM iam.arena_user_roles WHERE arena_id IS NULL
    ) THEN
        RAISE EXCEPTION 'Global role assignments were not fully migrated';
    END IF;
END $$;

DROP TABLE iam.user_roles;

COMMIT;
