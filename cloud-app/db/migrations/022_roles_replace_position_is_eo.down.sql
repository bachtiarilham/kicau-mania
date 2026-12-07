BEGIN;

ALTER TABLE iam.users
    ADD COLUMN IF NOT EXISTS position varchar(100),
    ADD COLUMN IF NOT EXISTS is_eo boolean NOT NULL DEFAULT false;

CREATE OR REPLACE FUNCTION iam.user_master_snapshot(u iam.users) RETURNS jsonb LANGUAGE sql IMMUTABLE
SET search_path=pg_catalog AS $$
    SELECT jsonb_build_object(
        'name', u.name,
        'phone', u.phone,
        'email', u.email,
        'is_active', u.is_active,
        'is_eo', u.is_eo,
        'is_deleted', u.deleted_at IS NOT NULL
    );
$$;

UPDATE iam.users u
SET is_eo = true
FROM iam.user_roles ur
JOIN iam.roles r ON r.id = ur.role_id
WHERE ur.user_id = u.id
  AND r.name = 'PEMILIK_EVENT_ORGANIZER';

DELETE FROM iam.user_roles
WHERE role_id IN (
    SELECT id FROM iam.roles
    WHERE name IN ('PEMILIK_BURUNG', 'KOORDINATOR', 'PEMILIK_EVENT_ORGANIZER')
);

DELETE FROM iam.arena_user_roles
WHERE role_id IN (
    SELECT id FROM iam.roles
    WHERE name IN ('PEMILIK_BURUNG', 'KOORDINATOR', 'PEMILIK_EVENT_ORGANIZER')
);

INSERT INTO iam.user_roles (user_id, role_id)
SELECT ur.user_id, jl.id
FROM iam.user_roles ur
JOIN iam.roles old_r ON old_r.id = ur.role_id
CROSS JOIN iam.roles jl
WHERE old_r.name IN ('JURI_KEPALA', 'JURI_APPS')
  AND jl.name = 'JURI_LAPANGAN'
ON CONFLICT DO NOTHING;

DELETE FROM iam.user_roles
WHERE role_id IN (SELECT id FROM iam.roles WHERE name IN ('JURI_KEPALA', 'JURI_APPS'));

UPDATE iam.arena_user_roles aur
SET role_id = jl.id
FROM iam.roles old_r, iam.roles jl
WHERE aur.role_id = old_r.id
  AND old_r.name IN ('JURI_KEPALA', 'JURI_APPS')
  AND jl.name = 'JURI_LAPANGAN'
  AND NOT EXISTS (
      SELECT 1 FROM iam.arena_user_roles ex
      WHERE ex.arena_id = aur.arena_id AND ex.user_id = aur.user_id AND ex.role_id = jl.id
  );

DELETE FROM iam.arena_user_roles
WHERE role_id IN (SELECT id FROM iam.roles WHERE name IN ('JURI_KEPALA', 'JURI_APPS'));

DELETE FROM iam.roles
WHERE name IN ('PEMILIK_BURUNG', 'JURI_KEPALA', 'JURI_APPS', 'KOORDINATOR', 'PEMILIK_EVENT_ORGANIZER');

UPDATE iam.roles SET name = 'PESERTA' WHERE name = 'PESERTA_LOMBA';
UPDATE iam.roles SET name = 'OPERATOR' WHERE name = 'OPERATOR_MEGA_APPS';
UPDATE iam.roles SET name = 'ADMIN' WHERE name = 'ADMINISTRATOR_MEGA_APPS';
UPDATE iam.roles SET name = 'JURI' WHERE name = 'JURI_LAPANGAN';

COMMIT;
