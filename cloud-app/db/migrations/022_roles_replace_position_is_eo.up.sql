BEGIN;

UPDATE iam.roles SET name = 'PESERTA_LOMBA' WHERE name = 'PESERTA';
UPDATE iam.roles SET name = 'OPERATOR_MEGA_APPS' WHERE name = 'OPERATOR';
UPDATE iam.roles SET name = 'ADMINISTRATOR_MEGA_APPS' WHERE name = 'ADMIN';
UPDATE iam.roles SET name = 'JURI_LAPANGAN' WHERE name = 'JURI';

INSERT INTO iam.roles (name) VALUES
    ('PEMILIK_BURUNG'),
    ('PESERTA_LOMBA'),
    ('JURI_KEPALA'),
    ('JURI_LAPANGAN'),
    ('JURI_APPS'),
    ('KOORDINATOR'),
    ('OPERATOR_MEGA_APPS'),
    ('ADMINISTRATOR_MEGA_APPS'),
    ('PEMILIK_EVENT_ORGANIZER'),
    ('SUPERADMIN')
ON CONFLICT (name) DO NOTHING;

INSERT INTO iam.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM iam.users u
CROSS JOIN iam.roles r
WHERE u.is_eo = true
  AND r.name = 'PEMILIK_EVENT_ORGANIZER'
ON CONFLICT DO NOTHING;

INSERT INTO iam.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM iam.users u
CROSS JOIN iam.roles r
WHERE u.position IS NOT NULL
  AND (u.position ILIKE '%kepala juri%' OR u.position ILIKE '%juri kepala%' OR u.position ILIKE '%juri pengawas%')
  AND r.name = 'JURI_KEPALA'
ON CONFLICT DO NOTHING;

UPDATE iam.arena_user_roles aur
SET role_id = jk.id
FROM iam.users u, iam.roles jl, iam.roles jk
WHERE aur.user_id = u.id
  AND aur.role_id = jl.id
  AND jl.name = 'JURI_LAPANGAN'
  AND jk.name = 'JURI_KEPALA'
  AND u.position IS NOT NULL
  AND (u.position ILIKE '%kepala juri%' OR u.position ILIKE '%juri kepala%' OR u.position ILIKE '%juri pengawas%')
  AND NOT EXISTS (
      SELECT 1 FROM iam.arena_user_roles ex
      WHERE ex.arena_id = aur.arena_id AND ex.user_id = aur.user_id AND ex.role_id = jk.id
  );

DELETE FROM iam.user_roles ur
USING iam.users u, iam.roles jl, iam.roles jk
WHERE ur.user_id = u.id
  AND ur.role_id = jl.id
  AND jl.name = 'JURI_LAPANGAN'
  AND jk.name = 'JURI_KEPALA'
  AND u.position IS NOT NULL
  AND (u.position ILIKE '%kepala juri%' OR u.position ILIKE '%juri kepala%' OR u.position ILIKE '%juri pengawas%')
  AND EXISTS (
      SELECT 1 FROM iam.user_roles ex
      WHERE ex.user_id = ur.user_id AND ex.role_id = jk.id
  );

INSERT INTO iam.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM iam.users u
CROSS JOIN iam.roles r
WHERE u.position IS NOT NULL
  AND u.position ILIKE '%juri apps%'
  AND r.name = 'JURI_APPS'
ON CONFLICT DO NOTHING;

INSERT INTO iam.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM iam.users u
CROSS JOIN iam.roles r
WHERE u.position IS NOT NULL
  AND u.position ILIKE '%koordinator%'
  AND r.name = 'KOORDINATOR'
ON CONFLICT DO NOTHING;

INSERT INTO iam.user_roles (user_id, role_id)
SELECT u.id, r.id
FROM iam.users u
CROSS JOIN iam.roles r
WHERE u.position IS NOT NULL
  AND u.position ILIKE '%pemilik%'
  AND r.name = 'PEMILIK_BURUNG'
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION iam.user_master_snapshot(u iam.users) RETURNS jsonb LANGUAGE sql IMMUTABLE
SET search_path=pg_catalog AS $$
    SELECT jsonb_build_object(
        'name', u.name,
        'phone', u.phone,
        'email', u.email,
        'is_active', u.is_active,
        'is_deleted', u.deleted_at IS NOT NULL
    );
$$;

ALTER TABLE iam.users
    DROP COLUMN IF EXISTS position,
    DROP COLUMN IF EXISTS is_eo;

COMMIT;
