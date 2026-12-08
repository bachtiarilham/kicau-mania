#!/usr/bin/env bash
set -Eeuo pipefail
# shellcheck source=common.sh
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

read -r -p 'Email akun cloud Superadmin: ' account_email
[[ -n $account_email ]] || { echo 'Email akun wajib diisi' >&2; exit 2; }

lock_database
granted=$(pg_psql -Atq -v account_email="$account_email" -f - <<'SQL'
WITH eligible AS (
    SELECT u.id AS user_id, r.id AS role_id
    FROM iam.users AS u
    CROSS JOIN iam.roles AS r
    WHERE lower(btrim(u.email)) = lower(btrim(:'account_email'))
      AND lower(btrim(u.email)) NOT LIKE '%@mock.kicau.test'
      AND u.is_active
      AND u.deleted_at IS NULL
      AND u.email_verified_at IS NOT NULL
      AND NULLIF(btrim(u.password_hash), '') IS NOT NULL
      AND r.name = 'SUPERADMIN'
    FOR UPDATE OF u
), granted AS (
    INSERT INTO iam.arena_user_roles (arena_id, user_id, role_id)
    SELECT NULL, user_id, role_id FROM eligible
    ON CONFLICT (arena_id, user_id, role_id) DO NOTHING
    RETURNING user_id
)
SELECT EXISTS (SELECT FROM granted) OR EXISTS (
    SELECT FROM eligible
    JOIN iam.arena_user_roles AS ur USING (user_id, role_id)
    WHERE ur.arena_id IS NULL
);
SQL
)
[[ $granted == t ]] || {
    echo 'Akun harus aktif, terverifikasi, memiliki password, dan memakai email non-fixture. Pastikan migrasi 026 sudah diterapkan.' >&2
    exit 1
}
echo 'Role global SUPERADMIN tersedia. Masuk kembali di desktop dengan kredensial akun tersebut.'
