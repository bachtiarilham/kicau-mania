-- ERD 2026-11-15. Parameters are bound by pgx, never string interpolation.
-- UseCase validates authorization, semantics and transaction/lock order; see README.md.

-- name: SetMutationContext
-- params: actor_id bigint, arena_id bigint nullable
SELECT jsonb_build_object('actor_id',set_config('app.actor_id',$1::text::bigint::text,true),'arena_id',set_config('app.arena_id',coalesce($2::text::bigint::text,''),true));

-- name: ActorGlobalRoles
-- params: actor_id bigint
SELECT jsonb_build_object('id',r.id,'name',r.name) FROM iam.roles r JOIN iam.user_roles u ON u.role_id=r.id WHERE u.user_id=$1::text::bigint ORDER BY r.name,r.id;

-- name: ActorArenaRoles
-- params: actor_id bigint, arena_id bigint
SELECT jsonb_build_object('id',r.id,'name',r.name) FROM iam.roles r JOIN iam.arena_user_roles u ON u.role_id=r.id WHERE u.user_id=$1::text::bigint AND u.arena_id=$2::text::bigint ORDER BY r.name,r.id;

-- name: ParticipantCreate
-- params: new_user_id bigint, name text, phone text nullable, email text nullable, password_hash text nullable
INSERT INTO iam.users(id,name,phone,email,password_hash) VALUES($1::text::bigint,$2,$3,lower(btrim($4)),$5) RETURNING jsonb_build_object('id',id,'version',version);

-- name: ParticipantAssignRole
-- params: user_id bigint
INSERT INTO iam.user_roles(user_id,role_id) SELECT $1::text::bigint,id FROM iam.roles WHERE name='PESERTA' ON CONFLICT(user_id,role_id) DO NOTHING RETURNING jsonb_build_object('id',id);

-- name: ParticipantList
-- params: cursor bigint nullable, limit int
SELECT jsonb_build_object('id',v.id,'name',v.name,'phone',v.phone,'email',v.email,'email_verified_at',v.email_verified_at,'is_active',v.is_active,'is_eo',v.is_eo,'has_password',v.password_hash IS NOT NULL,'created_at',v.created_at,'updated_at',v.updated_at,'version',v.version,'deleted_at',v.deleted_at,'nickname',v.nickname,'address',v.address,'position',v.position) FROM iam.users v WHERE v.deleted_at IS NULL AND EXISTS(SELECT FROM iam.user_roles ur JOIN iam.roles r ON r.id=ur.role_id WHERE ur.user_id=v.id AND r.name='PESERTA') AND ($1::text::bigint IS NULL OR v.id>$1) ORDER BY v.id LIMIT $2::int;

-- name: MasterUserGet
-- params: user_id bigint
SELECT jsonb_build_object('id',id,'name',name,'phone',phone,'email',email,'email_verified_at',email_verified_at,'is_active',is_active,'is_eo',is_eo,'has_password',password_hash IS NOT NULL,'created_at',created_at,'updated_at',updated_at,'version',version,'deleted_at',deleted_at,'nickname',nickname,'address',address,'position',position) FROM iam.users WHERE id=$1::text::bigint AND deleted_at IS NULL;

-- name: MasterUserLock
-- params: user_id bigint
SELECT jsonb_build_object('id',id,'version',version,'deleted_at',deleted_at,'is_active',is_active,'is_eo',is_eo) FROM iam.users WHERE id=$1::text::bigint FOR UPDATE;

-- name: MasterUserUpdate
-- params: user_id bigint, expected_version int, patch jsonb (name/phone/email/is_active/is_eo/nickname/address/position)
UPDATE iam.users SET name=CASE WHEN $3::jsonb ? 'name' THEN ($3::jsonb->>'name')::text ELSE name END,
 phone=CASE WHEN $3::jsonb ? 'phone' THEN ($3::jsonb->>'phone')::text ELSE phone END,
 email=CASE WHEN $3::jsonb ? 'email' THEN lower(btrim(($3::jsonb->>'email')::text)) ELSE email END,
 is_active=CASE WHEN $3::jsonb ? 'is_active' THEN ($3::jsonb->>'is_active')::boolean ELSE is_active END,
 is_eo=CASE WHEN $3::jsonb ? 'is_eo' THEN ($3::jsonb->>'is_eo')::boolean ELSE is_eo END,
 nickname=CASE WHEN $3::jsonb ? 'nickname' THEN ($3::jsonb->>'nickname')::text ELSE nickname END,
 address=CASE WHEN $3::jsonb ? 'address' THEN ($3::jsonb->>'address')::text ELSE address END,
 position=CASE WHEN $3::jsonb ? 'position' THEN ($3::jsonb->>'position')::text ELSE position END WHERE id=$1::text::bigint AND version=$2::int AND deleted_at IS NULL RETURNING jsonb_build_object('id',id,'version',version);

-- name: MasterUserSoftDelete
-- params: user_id bigint, expected_version int
UPDATE iam.users SET deleted_at=coalesce(deleted_at,CURRENT_TIMESTAMP) WHERE id=$1::text::bigint AND version=$2::int RETURNING jsonb_build_object('id',id,'version',version);

-- name: MasterUserHistory
-- params: user_id bigint, after_version int, limit int
SELECT jsonb_build_object('id',h.id,'user_id',h.user_id,'version',h.version,'snapshot',h.snapshot,'change_type',h.change_type,'actor_id',h.actor_id,'arena_id',h.arena_id,'recorded_at',h.recorded_at,'actor_name',u.name) FROM iam.user_master_history h LEFT JOIN iam.users u ON u.id=h.actor_id WHERE h.user_id=$1::text::bigint AND h.version>$2::int ORDER BY h.version,h.id LIMIT $3::int;

-- name: AssignArenaRole
-- params: user_id bigint, arena_id bigint, role_name text
INSERT INTO iam.arena_user_roles(user_id,arena_id,role_id) SELECT u.id,$2::text::bigint,r.id FROM iam.users u CROSS JOIN iam.roles r WHERE u.id=$1::text::bigint AND u.deleted_at IS NULL AND u.is_active AND r.name=$3 ON CONFLICT(arena_id,user_id,role_id) DO NOTHING RETURNING jsonb_build_object('id',id);

-- name: AssignGlobalRole
-- params: user_id bigint, role_name text (ADMIN/OPERATOR/JURI/PESERTA); ADMIN-authorized UseCase only
INSERT INTO iam.user_roles(user_id,role_id) SELECT u.id,r.id FROM iam.users u CROSS JOIN iam.roles r WHERE u.id=$1::text::bigint AND u.deleted_at IS NULL AND u.is_active AND r.name=$2 AND r.name IN ('ADMIN','OPERATOR','JURI','PESERTA') ON CONFLICT(user_id,role_id) DO NOTHING RETURNING jsonb_build_object('id',id);

-- name: RemoveArenaRole
-- params: user_id bigint, arena_id bigint, role_name text
DELETE FROM iam.arena_user_roles u USING iam.roles r WHERE u.role_id=r.id AND u.user_id=$1::text::bigint AND u.arena_id=$2::text::bigint AND r.name=$3 RETURNING jsonb_build_object('id',u.id);
