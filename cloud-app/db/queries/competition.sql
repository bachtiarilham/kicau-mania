-- ERD 2026-11-15. Parameters are bound by pgx, never string interpolation.
-- UseCase validates authorization, semantics and transaction/lock order; see README.md.

-- name: EventList
-- params: arena_id bigint, cursor bigint nullable, limit int
WITH counts AS (SELECT event_id,count(*) AS round_count FROM competition.rounds WHERE NOT is_deleted GROUP BY event_id) SELECT jsonb_build_object('id',e.id,'arena_id',e.arena_id,'arena_name',a.name,'arena_address',a.address,'category_id',e.category_id,'category_code',cat.code,'category_name',cat.name,'event_time_start',to_char(DATE '2000-01-01'+e.event_time_start,'HH24:MI'),'event_time_end',to_char(DATE '2000-01-01'+e.event_time_end,'HH24:MI'),'owner_id',e.owner_id,'organizer_name',u.name,'title',e.title,'event_date',e.event_date,'status',e.status,'created_at',e.created_at,'updated_at',e.updated_at,'round_count',coalesce(c.round_count,0),'grand_prize',e.grand_prize,'min_participants',e.min_participants,'max_participants',e.max_participants) FROM competition.events e JOIN asset.arenas a ON a.id=e.arena_id JOIN iam.users u ON u.id=e.owner_id LEFT JOIN competition.categories cat ON cat.id=e.category_id AND cat.arena_id=e.arena_id LEFT JOIN counts c ON c.event_id=e.id WHERE NOT e.is_deleted AND e.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR e.id>$2) ORDER BY e.id LIMIT $3::int;

-- name: EventGet
-- params: arena_id bigint, id bigint
WITH counts AS (SELECT event_id,count(*) AS round_count FROM competition.rounds WHERE NOT is_deleted GROUP BY event_id) SELECT jsonb_build_object('id',e.id,'arena_id',e.arena_id,'arena_name',a.name,'arena_address',a.address,'category_id',e.category_id,'category_code',cat.code,'category_name',cat.name,'event_time_start',to_char(DATE '2000-01-01'+e.event_time_start,'HH24:MI'),'event_time_end',to_char(DATE '2000-01-01'+e.event_time_end,'HH24:MI'),'owner_id',e.owner_id,'organizer_name',u.name,'title',e.title,'event_date',e.event_date,'status',e.status,'created_at',e.created_at,'updated_at',e.updated_at,'round_count',coalesce(c.round_count,0),'grand_prize',e.grand_prize,'min_participants',e.min_participants,'max_participants',e.max_participants) FROM competition.events e JOIN asset.arenas a ON a.id=e.arena_id JOIN iam.users u ON u.id=e.owner_id LEFT JOIN competition.categories cat ON cat.id=e.category_id AND cat.arena_id=e.arena_id LEFT JOIN counts c ON c.event_id=e.id WHERE NOT e.is_deleted AND e.arena_id=$1::text::bigint AND e.id=$2::text::bigint;

-- name: EventCreate
-- params: arena_id bigint, owner_id bigint, title text, event_date date, status text, grand_prize text nullable, min_participants int nullable, max_participants int nullable, category_id bigint nullable, event_time_start time nullable, event_time_end time nullable
INSERT INTO competition.events(arena_id,owner_id,title,event_date,status,grand_prize,min_participants,max_participants,category_id,event_time_start,event_time_end)
VALUES($1::text::bigint,$2::text::bigint,$3::text,$4::date,$5::text,$6,coalesce($7::int,0),coalesce($8::int,0),$9::text::bigint,$10::text::time,$11::text::time) RETURNING jsonb_build_object('id',id);

-- name: EventUpdate
-- params: arena_id bigint, id bigint, patch jsonb
UPDATE competition.events SET owner_id=CASE WHEN $3::jsonb ? 'owner_id' THEN ($3::jsonb->>'owner_id')::bigint ELSE owner_id END,
 title=CASE WHEN $3::jsonb ? 'title' THEN ($3::jsonb->>'title')::text ELSE title END,
 event_date=CASE WHEN $3::jsonb ? 'event_date' THEN ($3::jsonb->>'event_date')::date ELSE event_date END,
 status=CASE WHEN $3::jsonb ? 'status' THEN ($3::jsonb->>'status')::text ELSE status END,
 grand_prize=CASE WHEN $3::jsonb ? 'grand_prize' THEN ($3::jsonb->>'grand_prize')::text ELSE grand_prize END,
 min_participants=CASE WHEN $3::jsonb ? 'min_participants' THEN ($3::jsonb->>'min_participants')::int ELSE min_participants END,
 max_participants=CASE WHEN $3::jsonb ? 'max_participants' THEN ($3::jsonb->>'max_participants')::int ELSE max_participants END,
 category_id=CASE WHEN $3::jsonb ? 'category_id' THEN ($3::jsonb->>'category_id')::bigint ELSE category_id END,
 event_time_start=CASE WHEN $3::jsonb ? 'event_time_start' THEN ($3::jsonb->>'event_time_start')::time ELSE event_time_start END,
 event_time_end=CASE WHEN $3::jsonb ? 'event_time_end' THEN ($3::jsonb->>'event_time_end')::time ELSE event_time_end END,
 updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: EventDelete
-- params: arena_id bigint, id bigint
UPDATE competition.events SET is_deleted=true,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND NOT is_deleted RETURNING jsonb_build_object('id',id);

-- name: CategoryList
-- params: arena_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'code',code,'name',name) FROM competition.categories WHERE arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR id>$2) ORDER BY id LIMIT $3::int;

-- name: CategoryGet
-- params: arena_id bigint, id bigint
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'code',code,'name',name) FROM competition.categories WHERE arena_id=$1::text::bigint AND id=$2::text::bigint;

-- name: CategoryCreate
-- params: arena_id bigint, code text, name text
INSERT INTO competition.categories(arena_id,code,name) VALUES($1::text::bigint,$2::text,$3::text) RETURNING jsonb_build_object('id',id);

-- name: CategoryUpdate
-- params: arena_id bigint, id bigint, patch jsonb
UPDATE competition.categories SET code=CASE WHEN $3::jsonb ? 'code' THEN ($3::jsonb->>'code')::text ELSE code END,
 name=CASE WHEN $3::jsonb ? 'name' THEN ($3::jsonb->>'name')::text ELSE name END WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: CategoryDelete
-- params: arena_id bigint, id bigint
DELETE FROM competition.categories WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: RoundList
-- params: arena_id bigint, cursor bigint nullable, limit int
WITH counts AS (SELECT round_id,count(*) AS registration_count,count(*) FILTER (WHERE status='CONFIRMED' AND payment_status='VERIFIED' AND participant_status='ACTIVE') AS active_participant_count,count(*) FILTER (WHERE participant_status='DISQUALIFIED') AS disqualified_count FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id) SELECT jsonb_build_object('id',r.id,'arena_id',r.arena_id,'event_id',r.event_id,'event_title',e.title,'owner_id',e.owner_id,'category_id',r.category_id,'category_code',c.code,'category_name',c.name,'bird_species_id',r.bird_species_id,'bird_species_name',s.name,'round_number',r.round_number,'title',r.title,'status',r.status,'created_at',r.created_at,'updated_at',r.updated_at,'registration_count',coalesce(n.registration_count,0),'active_participant_count',coalesce(n.active_participant_count,0),'disqualified_count',coalesce(n.disqualified_count,0),'start_time',r.start_time,'end_time',r.end_time,'coordinator_name',r.coordinator_name,'head_judge_name',r.head_judge_name,'field_judge_1',r.field_judge_1,'field_judge_2',r.field_judge_2,'field_judge_3',r.field_judge_3,'field_judge_4',r.field_judge_4,'monitor_judge_1',r.monitor_judge_1,'monitor_judge_2',r.monitor_judge_2,'monitor_judge_3',r.monitor_judge_3,'monitor_judge_4',r.monitor_judge_4) FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id JOIN asset.bird_species s ON s.id=r.bird_species_id LEFT JOIN competition.categories c ON c.id=r.category_id LEFT JOIN counts n ON n.round_id=r.id WHERE NOT r.is_deleted AND NOT e.is_deleted AND r.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR r.id>$2) ORDER BY r.id LIMIT $3::int;

-- name: RoundGet
-- params: arena_id bigint, id bigint
WITH counts AS (SELECT round_id,count(*) AS registration_count,count(*) FILTER (WHERE status='CONFIRMED' AND payment_status='VERIFIED' AND participant_status='ACTIVE') AS active_participant_count,count(*) FILTER (WHERE participant_status='DISQUALIFIED') AS disqualified_count FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id) SELECT jsonb_build_object('id',r.id,'arena_id',r.arena_id,'event_id',r.event_id,'event_title',e.title,'owner_id',e.owner_id,'category_id',r.category_id,'category_code',c.code,'category_name',c.name,'bird_species_id',r.bird_species_id,'bird_species_name',s.name,'round_number',r.round_number,'title',r.title,'status',r.status,'created_at',r.created_at,'updated_at',r.updated_at,'registration_count',coalesce(n.registration_count,0),'active_participant_count',coalesce(n.active_participant_count,0),'disqualified_count',coalesce(n.disqualified_count,0),'start_time',r.start_time,'end_time',r.end_time,'coordinator_name',r.coordinator_name,'head_judge_name',r.head_judge_name,'field_judge_1',r.field_judge_1,'field_judge_2',r.field_judge_2,'field_judge_3',r.field_judge_3,'field_judge_4',r.field_judge_4,'monitor_judge_1',r.monitor_judge_1,'monitor_judge_2',r.monitor_judge_2,'monitor_judge_3',r.monitor_judge_3,'monitor_judge_4',r.monitor_judge_4) FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id JOIN asset.bird_species s ON s.id=r.bird_species_id LEFT JOIN competition.categories c ON c.id=r.category_id LEFT JOIN counts n ON n.round_id=r.id WHERE NOT r.is_deleted AND NOT e.is_deleted AND r.arena_id=$1::text::bigint AND r.id=$2::text::bigint;

-- name: RoundCreate
-- params: arena_id bigint, event_id bigint, category_id bigint, bird_species_id bigint, round_number int, title text, start_time text nullable, end_time text nullable, coordinator_name text nullable, head_judge_name text nullable, field_judge_1 text nullable, field_judge_2 text nullable, field_judge_3 text nullable, field_judge_4 text nullable, monitor_judge_1 text nullable, monitor_judge_2 text nullable, monitor_judge_3 text nullable, monitor_judge_4 text nullable
INSERT INTO competition.rounds(arena_id,event_id,category_id,bird_species_id,round_number,title,start_time,end_time,coordinator_name,head_judge_name,field_judge_1,field_judge_2,field_judge_3,field_judge_4,monitor_judge_1,monitor_judge_2,monitor_judge_3,monitor_judge_4) VALUES($1::text::bigint,$2::text::bigint,$3::text::bigint,$4::text::bigint,$5::int,$6::text,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18) RETURNING jsonb_build_object('id',id);

-- name: RoundUpdate
-- params: arena_id bigint, id bigint, patch jsonb
UPDATE competition.rounds SET event_id=CASE WHEN $3::jsonb ? 'event_id' THEN ($3::jsonb->>'event_id')::uuid ELSE event_id END,
 category_id=CASE WHEN $3::jsonb ? 'category_id' THEN ($3::jsonb->>'category_id')::uuid ELSE category_id END,
 bird_species_id=CASE WHEN $3::jsonb ? 'bird_species_id' THEN ($3::jsonb->>'bird_species_id')::uuid ELSE bird_species_id END,
 round_number=CASE WHEN $3::jsonb ? 'round_number' THEN ($3::jsonb->>'round_number')::int ELSE round_number END,
 title=CASE WHEN $3::jsonb ? 'title' THEN ($3::jsonb->>'title')::text ELSE title END,
 start_time=CASE WHEN $3::jsonb ? 'start_time' THEN ($3::jsonb->>'start_time')::text ELSE start_time END,
 end_time=CASE WHEN $3::jsonb ? 'end_time' THEN ($3::jsonb->>'end_time')::text ELSE end_time END,
 coordinator_name=CASE WHEN $3::jsonb ? 'coordinator_name' THEN ($3::jsonb->>'coordinator_name')::text ELSE coordinator_name END,
 head_judge_name=CASE WHEN $3::jsonb ? 'head_judge_name' THEN ($3::jsonb->>'head_judge_name')::text ELSE head_judge_name END,
 field_judge_1=CASE WHEN $3::jsonb ? 'field_judge_1' THEN ($3::jsonb->>'field_judge_1')::text ELSE field_judge_1 END,
 field_judge_2=CASE WHEN $3::jsonb ? 'field_judge_2' THEN ($3::jsonb->>'field_judge_2')::text ELSE field_judge_2 END,
 field_judge_3=CASE WHEN $3::jsonb ? 'field_judge_3' THEN ($3::jsonb->>'field_judge_3')::text ELSE field_judge_3 END,
 field_judge_4=CASE WHEN $3::jsonb ? 'field_judge_4' THEN ($3::jsonb->>'field_judge_4')::text ELSE field_judge_4 END,
 monitor_judge_1=CASE WHEN $3::jsonb ? 'monitor_judge_1' THEN ($3::jsonb->>'monitor_judge_1')::text ELSE monitor_judge_1 END,
 monitor_judge_2=CASE WHEN $3::jsonb ? 'monitor_judge_2' THEN ($3::jsonb->>'monitor_judge_2')::text ELSE monitor_judge_2 END,
 monitor_judge_3=CASE WHEN $3::jsonb ? 'monitor_judge_3' THEN ($3::jsonb->>'monitor_judge_3')::text ELSE monitor_judge_3 END,
 monitor_judge_4=CASE WHEN $3::jsonb ? 'monitor_judge_4' THEN ($3::jsonb->>'monitor_judge_4')::text ELSE monitor_judge_4 END,
 updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: RoundDelete
-- params: arena_id bigint, id bigint
UPDATE competition.rounds SET is_deleted=true,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND NOT is_deleted RETURNING jsonb_build_object('id',id);

-- name: ArenaLock
-- params: arena_id bigint
SELECT jsonb_build_object('id',id,'is_active',is_active,'criteria_locked_at',criteria_locked_at) FROM asset.arenas WHERE id=$1::text::bigint FOR UPDATE;

-- name: RoundLock
-- params: arena_id bigint, round_id bigint
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'status',status,'bird_species_id',bird_species_id,'event_id',event_id) FROM competition.rounds WHERE arena_id=$1::text::bigint AND id=$2::text::bigint FOR UPDATE;

-- name: RoundSetStatus
-- params: arena_id bigint, round_id bigint, expected_status text, new_status text
UPDATE competition.rounds SET status=$4,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status=$3 RETURNING jsonb_build_object('id',id,'status',status);

-- name: ArenaLockCriteria
-- params: arena_id bigint
UPDATE asset.arenas SET criteria_locked_at=coalesce(criteria_locked_at,CURRENT_TIMESTAMP) WHERE id=$1::text::bigint;

-- name: RegistrationList
-- params: arena_id bigint, round_id bigint nullable, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR t.round_id=$2) AND ($3::text::bigint IS NULL OR t.id>$3) ORDER BY t.id LIMIT $4::int;

-- name: RegistrationGet
-- params: arena_id bigint, registration_id bigint
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.arena_id=$1::text::bigint AND t.id=$2::text::bigint;

-- name: RegistrationLock
-- params: arena_id bigint, registration_id bigint
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'round_id',round_id,'bird_id',bird_id,'user_id',user_id,'status',status,'payment_status',payment_status,'participant_status',participant_status) FROM competition.registrations WHERE arena_id=$1::text::bigint AND id=$2::text::bigint FOR UPDATE;

-- name: RegistrationCreate
-- params: registrant_id bigint, arena_id bigint, round_id bigint, bird_id bigint, gantangan_id bigint nullable, entry_fee numeric, payment_method text nullable, registration_number text nullable, registration_date date nullable
INSERT INTO competition.registrations(user_id,arena_id,round_id,bird_id,gantangan_id,entry_fee,payment_method,registration_number,registration_date) SELECT u.id,$2::text::bigint,r.id,b.id,NULLIF($5::text,'')::bigint,$6::numeric,NULLIF($7,''),$8,coalesce($9::date,CURRENT_DATE) FROM iam.users u CROSS JOIN asset.birds b JOIN competition.rounds r ON r.bird_species_id=b.bird_species_id JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted WHERE u.id=$1::text::bigint AND u.deleted_at IS NULL AND u.is_active AND b.id=$4::text::bigint AND b.deleted_at IS NULL AND b.owner_id=u.id AND r.id=$3::text::bigint AND r.arena_id=$2::text::bigint AND NOT r.is_deleted RETURNING jsonb_build_object('id',id);

-- name: RegistrationSetProof
-- params: arena_id bigint, registration_id bigint, image_bytes bytea, image_mime text
UPDATE competition.registrations SET payment_proof=$3::bytea,payment_proof_mime=$4,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status='PENDING_PAYMENT' AND payment_status<>'VERIFIED' RETURNING jsonb_build_object('id',id);

-- name: RegistrationVerifyPayment
-- params: arena_id bigint, registration_id bigint
UPDATE competition.registrations SET payment_status='VERIFIED',verified_at=CURRENT_TIMESTAMP,status='CONFIRMED',updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status='PENDING_PAYMENT' RETURNING jsonb_build_object('id',id);

-- name: RegistrationRejectPayment
-- params: arena_id bigint, registration_id bigint
UPDATE competition.registrations SET payment_status='REJECTED',verified_at=NULL,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status='PENDING_PAYMENT' RETURNING jsonb_build_object('id',id);

-- name: RegistrationCancel
-- params: arena_id bigint, registration_id bigint
UPDATE competition.registrations SET status='CANCELLED',updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND status<>'CANCELLED' RETURNING jsonb_build_object('id',id);

-- name: ParticipantDisqualify
-- params: arena_id bigint, registration_id bigint, reason text
UPDATE competition.registrations SET participant_status='DISQUALIFIED',disqualification_reason=$3,disqualified_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP WHERE arena_id=$1::text::bigint AND id=$2::text::bigint AND participant_status='ACTIVE' RETURNING jsonb_build_object('id',id);

-- name: RegistrationProofInternal
-- params: arena_id bigint, registration_id bigint
SELECT jsonb_build_object('payment_proof_base64',encode(payment_proof,'base64'),'payment_proof_mime',payment_proof_mime) FROM competition.registrations WHERE arena_id=$1::text::bigint AND id=$2::text::bigint;

-- name: RoundParticipants
-- params: arena_id bigint, round_id bigint
SELECT jsonb_build_object('id',t.id,'user_id',t.user_id,'registrant_name',u.name,'registrant_phone',u.phone,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'round_number',r.round_number,'round_title',r.title,'bird_id',t.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'owner_id',b.owner_id,'bird_species_id',b.bird_species_id,'gantangan_id',t.gantangan_id,'gantangan_number',g.number,'baris',g.baris,'kolom',g.kolom,'entry_fee',t.entry_fee,'payment_method',t.payment_method,'payment_status',t.payment_status,'has_payment_proof',t.payment_proof IS NOT NULL,'payment_proof_mime',t.payment_proof_mime,'verified_at',t.verified_at,'status',t.status,'participant_status',t.participant_status,'disqualification_reason',t.disqualification_reason,'disqualified_at',t.disqualified_at,'created_at',t.created_at,'updated_at',t.updated_at,'registration_number',t.registration_number,'registration_date',t.registration_date,'owner_name',owner.name,'owner_phone',owner.phone) FROM competition.registrations t JOIN iam.users u ON u.id=t.user_id JOIN competition.rounds r ON r.id=t.round_id AND NOT r.is_deleted JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN asset.birds b ON b.id=t.bird_id JOIN iam.users owner ON owner.id=b.owner_id LEFT JOIN asset.gantangan g ON g.id=t.gantangan_id WHERE NOT t.is_deleted AND t.arena_id=$1::text::bigint AND t.round_id=$2::text::bigint AND t.status='CONFIRMED' AND t.payment_status='VERIFIED' ORDER BY g.number,t.id;

-- name: EOArenaHistory
-- params: eo_user_id bigint
SELECT jsonb_build_object('owner_id',e.owner_id,'organizer_name',u.name,'arena_id',e.arena_id,'arena_name',a.name,'event_count',count(*),'held_event_count',count(*) FILTER (WHERE e.status IN ('ACTIVE','COMPLETED')),'scheduled_event_count',count(*) FILTER (WHERE e.status='SCHEDULED'),'cancelled_event_count',count(*) FILTER (WHERE e.status='CANCELLED'),'first_held_event_date',min(e.event_date) FILTER (WHERE e.status IN ('ACTIVE','COMPLETED')),'last_held_event_date',max(e.event_date) FILTER (WHERE e.status IN ('ACTIVE','COMPLETED'))) FROM competition.events e JOIN iam.users u ON u.id=e.owner_id JOIN asset.arenas a ON a.id=e.arena_id WHERE e.owner_id=$1::text::bigint GROUP BY e.owner_id,u.name,e.arena_id,a.name ORDER BY e.arena_id;
