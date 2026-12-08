-- Additional application contracts for schema 010. No DDL or legacy aliases.

-- name: SchemaReady
SELECT jsonb_build_object('ready',true) WHERE NOT EXISTS(SELECT FROM unnest(ARRAY['migration_ids.legacy','iam.users','iam.arena_user_roles','asset.birds','asset.gantangan','asset.bird_ownership_history','competition.registrations','judging.round_scores','media.ingest_engines','media.ingest_sessions','media.ingest_mappings','media.recording_assets']) x(name) WHERE to_regclass(x.name) IS NULL) AND EXISTS(SELECT FROM pg_catalog.pg_index WHERE indrelid=to_regclass('iam.arena_user_roles') AND indexrelid=to_regclass('iam.arena_user_roles_arena_id_user_id_role_id_key') AND indnullsnotdistinct AND indisvalid) AND (SELECT count(*) FROM iam.roles WHERE name IN ('PEMILIK_BURUNG','PESERTA_LOMBA','JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR','KOORDINATOR','OPERATOR_MEGA_APPS','ADMINISTRATOR_MEGA_APPS','PEMILIK_EVENT_ORGANIZER','SUPERADMIN'))=10;

-- name: ActorProfile
-- params: user_id bigint
SELECT jsonb_build_object('id',v.id,'name',v.name,'phone',v.phone,'email',v.email,'email_verified_at',v.email_verified_at,'is_active',v.is_active,'has_password',v.password_hash IS NOT NULL,'created_at',v.created_at,'updated_at',v.updated_at,'version',v.version,'deleted_at',v.deleted_at,'nickname',v.nickname,'address',v.address,'roles',coalesce((SELECT jsonb_agg(r.name ORDER BY r.name) FROM iam.arena_user_roles u JOIN iam.roles r ON r.id=u.role_id WHERE u.user_id=v.id AND u.arena_id IS NULL),'[]'::jsonb),'arena_roles',coalesce((SELECT jsonb_agg(jsonb_build_object('arena_id',a.arena_id,'role',r.name) ORDER BY a.arena_id,r.name) FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=v.id AND a.arena_id IS NOT NULL),'[]'::jsonb)) FROM iam.users v WHERE v.id=$1::text::bigint AND v.deleted_at IS NULL AND v.is_active;

-- name: ActorArenas
-- params: actor_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',v.id,'name',v.name,'address',v.address,'timezone',v.timezone,'is_active',v.is_active,'criteria_locked_at',v.criteria_locked_at,'created_at',v.created_at,'updated_at',v.updated_at) FROM asset.arenas v WHERE ($2::text::bigint IS NULL OR v.id>$2) AND (EXISTS(SELECT FROM iam.arena_user_roles a WHERE a.arena_id=v.id AND a.user_id=$1::text::bigint) OR EXISTS(SELECT FROM competition.registrations t WHERE t.arena_id=v.id AND t.user_id=$1::text::bigint)) ORDER BY v.id LIMIT $3;

-- name: AccountList
-- params: cursor bigint nullable, limit int, role text nullable, search text nullable
SELECT jsonb_build_object('id',v.id,'name',v.name,'phone',v.phone,'email',v.email,'email_verified_at',v.email_verified_at,'is_active',v.is_active,'has_password',v.password_hash IS NOT NULL,'created_at',v.created_at,'updated_at',v.updated_at,'version',v.version,'deleted_at',v.deleted_at,'nickname',v.nickname,'address',v.address) FROM iam.users v WHERE v.deleted_at IS NULL AND ($1::text::bigint IS NULL OR v.id>$1) AND ($3::text IS NULL OR EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=v.id AND r.name=$3)) AND ($4::text IS NULL OR strpos(lower(concat_ws(' ',v.name,v.phone,v.email)),lower($4))>0) ORDER BY v.id LIMIT $2;

-- name: ActorAssignments
-- params: arena_id bigint
SELECT jsonb_build_object('id',v.id,'arena_id',v.arena_id,'user_id',v.user_id,'role_id',v.role_id,'role',r.name,'name',u.name,'email',u.email) FROM iam.arena_user_roles v JOIN iam.roles r ON r.id=v.role_id JOIN iam.users u ON u.id=v.user_id WHERE v.arena_id=$1::text::bigint ORDER BY r.name,u.name,v.id;

-- name: AssignmentCount
-- params: arena_id bigint
SELECT jsonb_build_object('count',count(*)) FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id JOIN iam.users u ON u.id=a.user_id WHERE a.arena_id=$1::text::bigint AND r.name='ADMINISTRATOR_MEGA_APPS' AND u.is_active AND u.deleted_at IS NULL;

-- name: PrivilegedAccount
-- params: target_id bigint, actor_id bigint
SELECT jsonb_build_object('privileged',EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=$1::text::bigint AND r.name IN ('ADMINISTRATOR_MEGA_APPS','OPERATOR_MEGA_APPS','JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR')),'manageable',NOT EXISTS(SELECT FROM iam.arena_user_roles g JOIN iam.roles z ON z.id=g.role_id WHERE g.user_id=$1::text::bigint AND g.arena_id IS NULL AND z.name='ADMINISTRATOR_MEGA_APPS') AND NOT EXISTS(SELECT FROM iam.arena_user_roles x JOIN iam.roles z ON z.id=x.role_id WHERE x.user_id=$1::text::bigint AND x.arena_id IS NOT NULL AND z.name IN ('ADMINISTRATOR_MEGA_APPS','OPERATOR_MEGA_APPS','JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR') AND NOT EXISTS(SELECT FROM iam.arena_user_roles y JOIN iam.roles ar ON ar.id=y.role_id WHERE y.user_id=$2::text::bigint AND y.arena_id=x.arena_id AND ar.name='ADMINISTRATOR_MEGA_APPS')) AND EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id JOIN iam.arena_user_roles t ON t.arena_id=a.arena_id WHERE a.user_id=$2::text::bigint AND r.name='ADMINISTRATOR_MEGA_APPS' AND t.user_id=$1::text::bigint));

-- name: AccountAdminScopes
-- params: user_id bigint
SELECT jsonb_build_object('id',a.arena_id) FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=$1::text::bigint AND a.arena_id IS NOT NULL AND r.name='ADMINISTRATOR_MEGA_APPS' ORDER BY a.arena_id;

-- name: RegistrationUpdate
-- params: arena_id bigint, registration_id bigint, user_id bigint, round_id bigint, bird_id bigint, gantangan_id bigint nullable, entry_fee numeric, payment_method text nullable, registration_number text nullable, registration_date date nullable
UPDATE competition.registrations SET user_id=$3::text::bigint,round_id=$4::text::bigint,bird_id=$5::text::bigint,gantangan_id=CASE WHEN $6::text IS NULL THEN gantangan_id ELSE NULLIF($6,'')::bigint END,entry_fee=$7::numeric,payment_method=COALESCE(NULLIF($8,''),payment_method),registration_number=COALESCE(NULLIF($9,''),registration_number),registration_date=coalesce($10::date,registration_date,CURRENT_DATE),updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status='PENDING_PAYMENT' AND payment_status<>'VERIFIED' AND EXISTS (
 SELECT FROM asset.birds b
 JOIN competition.rounds r ON r.bird_species_id=b.bird_species_id
 JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted
 WHERE b.id=$5::text::bigint AND b.owner_id=$3::text::bigint AND b.deleted_at IS NULL
   AND r.id=$4::text::bigint AND r.arena_id=$1::text::bigint AND NOT r.is_deleted
) RETURNING jsonb_build_object('id',id);

-- name: ParticipantRequalify
-- params: arena_id bigint, registration_id bigint
UPDATE competition.registrations SET participant_status='ACTIVE',disqualification_reason=NULL,disqualified_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND participant_status='DISQUALIFIED' RETURNING jsonb_build_object('id',id);

-- name: RoundRegistrations
-- params: arena_id bigint, round_id bigint
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.arena_id=$1::text::bigint AND t.round_id=$2::text::bigint ORDER BY t.id;

-- name: JudgeAccountForArena
-- params: user_id bigint, arena_id bigint
SELECT jsonb_build_object('id',v.id,'name',v.name,'phone',v.phone,'email',v.email,'email_verified_at',v.email_verified_at,'is_active',v.is_active,'has_password',v.password_hash IS NOT NULL,'created_at',v.created_at,'updated_at',v.updated_at,'version',v.version,'deleted_at',v.deleted_at,'nickname',v.nickname,'address',v.address) FROM iam.users v WHERE v.id=$1::text::bigint AND v.is_active AND v.deleted_at IS NULL AND EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=v.id AND a.arena_id=$2::text::bigint AND r.name IN ('JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR'));

-- name: CriteriaForArena
-- params: arena_id bigint
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'criteria_name',criteria_name) FROM judging.score_criteria WHERE arena_id=$1::text::bigint ORDER BY id;

-- name: BirdHasRegistrations
-- params: bird_id bigint
SELECT jsonb_build_object('used',EXISTS(SELECT FROM competition.registrations WHERE bird_id=$1::text::bigint));

-- name: ResetEmailVerification
-- params: user_id bigint
UPDATE iam.users SET email_verified_at=NULL WHERE id=$1::text::bigint;

-- name: AccountCredentialByID
-- params: user_id bigint
SELECT jsonb_build_object('id',id,'password_hash',password_hash) FROM iam.users WHERE id=$1::text::bigint AND deleted_at IS NULL AND is_active;

-- name: BootstrapAdminExists
SELECT jsonb_build_object('exists',EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.arena_id IS NULL AND r.name='ADMINISTRATOR_MEGA_APPS'));

-- name: SessionRevokeByID
-- params: session_id bigint
UPDATE iam.user_sessions SET revoked_at=CURRENT_TIMESTAMP WHERE id=$1::text::bigint AND revoked_at IS NULL;

-- name: ParticipantRegistrations
-- params: user_id bigint, cursor bigint nullable, limit int, arena_id bigint nullable
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.user_id=$1::text::bigint AND ($2::text::bigint IS NULL OR t.id>$2) AND ($4::text::bigint IS NULL OR t.arena_id=$4) ORDER BY t.id LIMIT $3;

-- name: AwardRaw
-- params: bird_id bigint, award_id bigint
SELECT jsonb_build_object('id',id,'bird_id',bird_id,'registration_id',registration_id,'certificate_url',certificate_url) FROM asset.bird_award_certificate_history WHERE bird_id=$1::text::bigint AND id=$2::text::bigint;

-- name: RoundFilteredList
-- params: arena_id bigint, event_id bigint nullable, cursor bigint nullable, limit int
WITH counts AS (SELECT round_id,count(*) AS registration_count,count(*) FILTER (WHERE status='CONFIRMED' AND payment_status='VERIFIED' AND participant_status='ACTIVE') AS active_participant_count,count(*) FILTER (WHERE participant_status='DISQUALIFIED') AS disqualified_count FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id) SELECT jsonb_build_object('id',r.id,'arena_id',r.arena_id,'event_id',r.event_id,'event_title',e.title,'owner_id',e.owner_id,'category_id',r.category_id,'category_code',c.code,'category_name',c.name,'bird_species_id',r.bird_species_id,'bird_species_name',s.name,'round_number',r.round_number,'title',r.title,'status',r.status,'created_at',r.created_at,'updated_at',r.updated_at,'registration_count',coalesce(n.registration_count,0),'active_participant_count',coalesce(n.active_participant_count,0),'disqualified_count',coalesce(n.disqualified_count,0),'start_time',r.start_time,'end_time',r.end_time,'coordinator_name',r.coordinator_name,'head_judge_name',r.head_judge_name,'field_judge_1',r.field_judge_1,'field_judge_2',r.field_judge_2,'field_judge_3',r.field_judge_3,'field_judge_4',r.field_judge_4,'monitor_judge_1',r.monitor_judge_1,'monitor_judge_2',r.monitor_judge_2,'monitor_judge_3',r.monitor_judge_3,'monitor_judge_4',r.monitor_judge_4) FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id JOIN asset.bird_species s ON s.id=r.bird_species_id LEFT JOIN competition.categories c ON c.id=r.category_id LEFT JOIN counts n ON n.round_id=r.id WHERE NOT r.is_deleted AND NOT e.is_deleted AND r.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR r.event_id=$2) AND ($3::text::bigint IS NULL OR r.id>$3) ORDER BY r.id LIMIT $4;

-- name: RegistrationFilteredList
-- params: arena_id bigint, round_id bigint nullable, event_id bigint nullable, cursor bigint nullable, limit int, bird_id bigint nullable
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR t.round_id=$2) AND ($3::text::bigint IS NULL OR r.event_id=$3) AND ($4::text::bigint IS NULL OR t.id>$4) AND ($6::text::bigint IS NULL OR t.bird_id=$6) ORDER BY t.id LIMIT $5;

-- name: JudgeAssignmentActive
-- params: arena_id bigint, round_id bigint, user_id bigint
SELECT jsonb_build_object('id',j.id,'arena_id',r.arena_id,'round_id',j.round_id,'judge_user_id',j.judge_user_id,'judge_name',u.name) FROM judging.round_judges j JOIN competition.rounds r ON r.id=j.round_id JOIN iam.users u ON u.id=j.judge_user_id WHERE r.arena_id=$1::text::bigint AND j.round_id=$2::text::bigint AND j.judge_user_id=$3::text::bigint AND EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles rl ON rl.id=a.role_id WHERE a.user_id=$3::text::bigint AND a.arena_id=$1::text::bigint AND rl.name IN ('JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR'));

-- name: ClearArenaAssignments
-- params: arena_id bigint
DELETE FROM iam.arena_user_roles WHERE arena_id=$1::text::bigint;

-- name: AccountCreate
-- params: user_id bigint, name text, phone text nullable, email text nullable, password_hash text nullable, is_active boolean, nickname text nullable, address text nullable
INSERT INTO iam.users(id,name,phone,email,password_hash,is_active,nickname,address) VALUES($1::text::bigint,$2,$3,lower(btrim($4)),$5,$6,$7,$8) RETURNING jsonb_build_object('id',id,'version',version);

-- name: BootstrapLock
SELECT pg_advisory_xact_lock(753125);

-- name: ArenaJudgeLookup
-- params: arena_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',v.id,'name',v.name,'phone',v.phone,'email',v.email,'email_verified_at',v.email_verified_at,'is_active',v.is_active,'has_password',v.password_hash IS NOT NULL,'created_at',v.created_at,'updated_at',v.updated_at,'version',v.version,'deleted_at',v.deleted_at,'nickname',v.nickname,'address',v.address) FROM iam.users v WHERE v.deleted_at IS NULL AND v.is_active AND ($2::text::bigint IS NULL OR v.id>$2) AND EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles r ON r.id=a.role_id WHERE a.user_id=v.id AND a.arena_id=$1::text::bigint AND r.name IN ('JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR')) ORDER BY v.id LIMIT $3;

-- name: UserHasOpenJudging
-- params: user_id bigint, arena_id bigint nullable
SELECT jsonb_build_object('assigned',EXISTS(SELECT FROM judging.round_judges j JOIN competition.rounds r ON r.id=j.round_id JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted WHERE NOT r.is_deleted AND j.judge_user_id=$1::text::bigint AND r.status IN ('RUNNING','JUDGING') AND ($2::text::bigint IS NULL OR r.arena_id=$2)));

-- name: BirdFilteredList
-- params: owner_id bigint nullable, cursor bigint nullable, limit int, search text nullable
SELECT jsonb_build_object('id',b.id,'bird_code',b.bird_code,'name',b.name,'owner_id',b.owner_id,'owner_name',u.name,'bird_species_id',b.bird_species_id,'bird_species_name',s.name,'created_at',b.created_at,'updated_at',b.updated_at,'version',b.version,'deleted_at',b.deleted_at) FROM asset.birds b JOIN iam.users u ON u.id=b.owner_id JOIN asset.bird_species s ON s.id=b.bird_species_id WHERE b.deleted_at IS NULL AND ($1::text::bigint IS NULL OR b.owner_id=$1) AND ($2::text::bigint IS NULL OR b.id>$2) AND ($4::text IS NULL OR strpos(lower(concat_ws(' ',b.name,b.bird_code,u.name,s.name)),lower($4))>0) ORDER BY b.id LIMIT $3;
