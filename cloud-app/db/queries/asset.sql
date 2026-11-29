-- ERD 2026-11-15. Parameters are bound by pgx, never string interpolation.
-- UseCase validates authorization, semantics and transaction/lock order; see README.md.

-- name: ArenaList
-- params: cursor bigint nullable, limit int
SELECT jsonb_build_object('id',id,'name',name,'address',address,'timezone',timezone,'is_active',is_active,'criteria_locked_at',criteria_locked_at,'created_at',created_at,'updated_at',updated_at) FROM asset.arenas WHERE ($1::text::bigint IS NULL OR id>$1) ORDER BY id LIMIT $2::int;

-- name: ArenaGet
-- params: id bigint
SELECT jsonb_build_object('id',id,'name',name,'address',address,'timezone',timezone,'is_active',is_active,'criteria_locked_at',criteria_locked_at,'created_at',created_at,'updated_at',updated_at) FROM asset.arenas WHERE id=$1::text::bigint;

-- name: ArenaCreate
-- params: name text, address text, timezone text, is_active boolean
INSERT INTO asset.arenas(name,address,timezone,is_active) VALUES($1::text,$2::text,$3::text,$4::boolean) RETURNING jsonb_build_object('id',id);

-- name: ArenaUpdate
-- params: id bigint, patch jsonb
UPDATE asset.arenas SET name=CASE WHEN $2::jsonb ? 'name' THEN ($2::jsonb->>'name')::text ELSE name END,
 address=CASE WHEN $2::jsonb ? 'address' THEN ($2::jsonb->>'address')::text ELSE address END,
 timezone=CASE WHEN $2::jsonb ? 'timezone' THEN ($2::jsonb->>'timezone')::text ELSE timezone END,
 is_active=CASE WHEN $2::jsonb ? 'is_active' THEN ($2::jsonb->>'is_active')::boolean ELSE is_active END,
 updated_at=CURRENT_TIMESTAMP WHERE id=$1::text::bigint RETURNING jsonb_build_object('id',id);

-- name: ArenaDelete
-- params: id bigint
DELETE FROM asset.arenas WHERE id=$1::text::bigint RETURNING jsonb_build_object('id',id);

-- name: GantanganList
-- params: arena_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',g.id,'arena_id',g.arena_id,'arena_name',a.name,'number',g.number,'description',g.description,'baris',g.baris,'kolom',g.kolom) FROM asset.gantangan g JOIN asset.arenas a ON a.id=g.arena_id WHERE g.arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR g.id>$2) ORDER BY g.id LIMIT $3::int;

-- name: GantanganGet
-- params: arena_id bigint, id bigint
SELECT jsonb_build_object('id',g.id,'arena_id',g.arena_id,'arena_name',a.name,'number',g.number,'description',g.description,'baris',g.baris,'kolom',g.kolom) FROM asset.gantangan g JOIN asset.arenas a ON a.id=g.arena_id WHERE g.arena_id=$1::text::bigint AND g.id=$2::text::bigint;

-- name: GantanganCreate
-- params: arena_id bigint, number integer, description text, baris integer, kolom integer
INSERT INTO asset.gantangan(arena_id,number,description,baris,kolom) VALUES($1::text::bigint,$2::integer,$3::text,$4::integer,$5::integer) RETURNING jsonb_build_object('id',id);

-- name: GantanganUpdate
-- params: arena_id bigint, id bigint, patch jsonb
UPDATE asset.gantangan SET number=CASE WHEN $3::jsonb ? 'number' THEN ($3::jsonb->>'number')::integer ELSE number END,
 description=CASE WHEN $3::jsonb ? 'description' THEN ($3::jsonb->>'description')::text ELSE description END,
 baris=CASE WHEN $3::jsonb ? 'baris' THEN ($3::jsonb->>'baris')::integer ELSE baris END,
 kolom=CASE WHEN $3::jsonb ? 'kolom' THEN ($3::jsonb->>'kolom')::integer ELSE kolom END WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: GantanganDelete
-- params: arena_id bigint, id bigint
DELETE FROM asset.gantangan WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: BirdSpeciesList
-- params: cursor bigint nullable, limit int
SELECT jsonb_build_object('id',id,'name',name,'created_at',created_at,'updated_at',updated_at,'alter_name_1',alter_name_1,'alter_name_2',alter_name_2,'alter_name_3',alter_name_3) FROM asset.bird_species WHERE ($1::text::bigint IS NULL OR id>$1) ORDER BY id LIMIT $2::int;

-- name: BirdSpeciesGet
-- params: id bigint
SELECT jsonb_build_object('id',id,'name',name,'created_at',created_at,'updated_at',updated_at,'alter_name_1',alter_name_1,'alter_name_2',alter_name_2,'alter_name_3',alter_name_3) FROM asset.bird_species WHERE id=$1::text::bigint;

-- name: BirdSpeciesCreate
-- params: name text
INSERT INTO asset.bird_species(name) VALUES($1::text) RETURNING jsonb_build_object('id',id);

-- name: BirdSpeciesUpdate
-- params: id bigint, patch jsonb
UPDATE asset.bird_species SET name=CASE WHEN $2::jsonb ? 'name' THEN ($2::jsonb->>'name')::text ELSE name END,
 alter_name_1=CASE WHEN $2::jsonb ? 'alter_name_1' THEN NULLIF(btrim($2->>'alter_name_1'), '') ELSE alter_name_1 END,
 alter_name_2=CASE WHEN $2::jsonb ? 'alter_name_2' THEN NULLIF(btrim($2->>'alter_name_2'), '') ELSE alter_name_2 END,
 alter_name_3=CASE WHEN $2::jsonb ? 'alter_name_3' THEN NULLIF(btrim($2->>'alter_name_3'), '') ELSE alter_name_3 END,
 updated_at=CURRENT_TIMESTAMP WHERE id=$1::text::bigint RETURNING jsonb_build_object('id',id);

-- name: BirdSpeciesDelete
-- params: id bigint
DELETE FROM asset.bird_species WHERE id=$1::text::bigint RETURNING jsonb_build_object('id',id);

-- name: BirdList
-- params: owner_id bigint nullable, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',b.id,'bird_code',b.bird_code,'name',b.name,'owner_id',b.owner_id,'owner_name',u.name,'bird_species_id',b.bird_species_id,'bird_species_name',s.name,'created_at',b.created_at,'updated_at',b.updated_at,'version',b.version,'deleted_at',b.deleted_at) FROM asset.birds b JOIN iam.users u ON u.id=b.owner_id JOIN asset.bird_species s ON s.id=b.bird_species_id WHERE b.deleted_at IS NULL AND ($1::text::bigint IS NULL OR b.owner_id=$1) AND ($2::text::bigint IS NULL OR b.id>$2) ORDER BY b.id LIMIT $3::int;

-- name: BirdGet
-- params: bird_id bigint
SELECT jsonb_build_object('id',b.id,'bird_code',b.bird_code,'name',b.name,'owner_id',b.owner_id,'owner_name',u.name,'bird_species_id',b.bird_species_id,'bird_species_name',s.name,'created_at',b.created_at,'updated_at',b.updated_at,'version',b.version,'deleted_at',b.deleted_at) FROM asset.birds b JOIN iam.users u ON u.id=b.owner_id JOIN asset.bird_species s ON s.id=b.bird_species_id WHERE b.id=$1::text::bigint AND b.deleted_at IS NULL;

-- name: BirdLock
-- params: bird_id bigint
SELECT jsonb_build_object('id',id,'owner_id',owner_id,'bird_species_id',bird_species_id,'version',version,'deleted_at',deleted_at) FROM asset.birds WHERE id=$1::text::bigint FOR UPDATE;

-- name: BirdCreate
-- params: name text, owner_id bigint, species_id bigint
WITH b AS (INSERT INTO asset.birds(name,owner_id,bird_species_id) VALUES($1,$2::text::bigint,$3::text::bigint) RETURNING id,owner_id,version), h AS (INSERT INTO asset.bird_ownership_history(bird_id,user_id) SELECT id,owner_id FROM b RETURNING id) SELECT jsonb_build_object('id',b.id,'version',b.version) FROM b;

-- name: BirdUpdate
-- params: bird_id bigint, expected_version int, patch jsonb (name/bird_species_id)
UPDATE asset.birds SET name=CASE WHEN $3::jsonb?'name' THEN $3->>'name' ELSE name END,bird_species_id=CASE WHEN $3::jsonb?'bird_species_id' THEN ($3->>'bird_species_id')::bigint ELSE bird_species_id END WHERE id=$1::text::bigint AND version=$2::int AND deleted_at IS NULL RETURNING jsonb_build_object('id',id,'version',version);

-- name: BirdTransferOwner
-- params: bird_id bigint, expected_version int, new_owner_id bigint, notes text nullable
WITH old AS (SELECT id,owner_id,version FROM asset.birds WHERE id=$1::text::bigint AND deleted_at IS NULL FOR UPDATE), changed AS (UPDATE asset.birds b SET owner_id=$3::text::bigint FROM old WHERE b.id=old.id AND old.version=$2::int AND old.owner_id<>$3::text::bigint AND EXISTS(SELECT FROM iam.users u WHERE u.id=$3::text::bigint AND u.deleted_at IS NULL AND u.is_active) RETURNING b.id,b.owner_id,b.version), history AS (INSERT INTO asset.bird_ownership_history(bird_id,user_id,notes) SELECT id,owner_id,$4 FROM changed RETURNING id) SELECT jsonb_build_object('id',id,'version',version,'changed',true) FROM changed UNION ALL SELECT jsonb_build_object('id',id,'version',version,'changed',false) FROM old WHERE version=$2::int AND owner_id=$3::text::bigint AND NOT EXISTS(SELECT FROM changed);

-- name: BirdSoftDelete
-- params: bird_id bigint, expected_version int
UPDATE asset.birds SET deleted_at=coalesce(deleted_at,CURRENT_TIMESTAMP) WHERE id=$1::text::bigint AND version=$2::int RETURNING jsonb_build_object('id',id,'version',version);

-- name: BirdMasterHistory
-- params: bird_id bigint, after_version int, limit int
SELECT jsonb_build_object('id',h.id,'bird_id',h.bird_id,'version',h.version,'snapshot',h.snapshot,'change_type',h.change_type,'actor_id',h.actor_id,'arena_id',h.arena_id,'recorded_at',h.recorded_at,'actor_name',u.name) FROM asset.bird_master_history h LEFT JOIN iam.users u ON u.id=h.actor_id WHERE h.bird_id=$1::text::bigint AND h.version>$2::int ORDER BY h.version,h.id LIMIT $3::int;

-- name: BirdOwnershipHistory
-- params: bird_id bigint
SELECT jsonb_build_object('id',h.id,'bird_id',h.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'user_id',h.user_id,'owner_name',u.name,'ownership_date',h.ownership_date,'notes',h.notes) FROM asset.bird_ownership_history h JOIN asset.birds b ON b.id=h.bird_id JOIN iam.users u ON u.id=h.user_id WHERE h.bird_id=$1::text::bigint ORDER BY h.ownership_date,h.id;

-- name: BirdAwardList
-- params: bird_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',h.id,'bird_id',h.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'registration_id',h.registration_id,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'award_name',h.award_name,'source_type',CASE WHEN h.registration_id IS NULL THEN 'EXTERNAL' ELSE 'INTERNAL' END,'event_name',CASE WHEN h.registration_id IS NULL THEN h.event_name ELSE e.title END,'organizer_name',CASE WHEN h.registration_id IS NULL THEN h.organizer_name ELSE eo.name END,'rank',h.rank,'awarded_at',h.awarded_at,'has_certificate',h.certificate_url IS NOT NULL,'created_at',h.created_at,'updated_at',h.updated_at) FROM asset.bird_award_certificate_history h JOIN asset.birds b ON b.id=h.bird_id LEFT JOIN competition.registrations t ON t.id=h.registration_id LEFT JOIN competition.rounds r ON r.id=t.round_id LEFT JOIN competition.events e ON e.id=r.event_id LEFT JOIN iam.users eo ON eo.id=e.owner_id WHERE h.bird_id=$1::text::bigint AND ($2::text::bigint IS NULL OR h.id>$2) ORDER BY h.id LIMIT $3::int;

-- name: BirdAwardGet
-- params: bird_id bigint, award_id bigint
SELECT jsonb_build_object('id',h.id,'bird_id',h.bird_id,'bird_code',b.bird_code,'bird_name',b.name,'registration_id',h.registration_id,'arena_id',t.arena_id,'round_id',t.round_id,'event_id',r.event_id,'award_name',h.award_name,'source_type',CASE WHEN h.registration_id IS NULL THEN 'EXTERNAL' ELSE 'INTERNAL' END,'event_name',CASE WHEN h.registration_id IS NULL THEN h.event_name ELSE e.title END,'organizer_name',CASE WHEN h.registration_id IS NULL THEN h.organizer_name ELSE eo.name END,'rank',h.rank,'awarded_at',h.awarded_at,'has_certificate',h.certificate_url IS NOT NULL,'created_at',h.created_at,'updated_at',h.updated_at) FROM asset.bird_award_certificate_history h JOIN asset.birds b ON b.id=h.bird_id LEFT JOIN competition.registrations t ON t.id=h.registration_id LEFT JOIN competition.rounds r ON r.id=t.round_id LEFT JOIN competition.events e ON e.id=r.event_id LEFT JOIN iam.users eo ON eo.id=e.owner_id WHERE h.bird_id=$1::text::bigint AND h.id=$2::text::bigint;

-- name: BirdAwardCreate
-- params: bird_id bigint, registration_id bigint nullable, award_name text, event_name text nullable, organizer_name text nullable, rank int nullable, awarded_at date, certificate_url text nullable
INSERT INTO asset.bird_award_certificate_history(bird_id,registration_id,award_name,event_name,organizer_name,rank,awarded_at,certificate_url) VALUES($1::text::bigint,$2::text::bigint,$3,$4,$5,$6::int,$7::date,$8) RETURNING jsonb_build_object('id',id);

-- name: BirdAwardUpdate
-- params: bird_id bigint, award_id bigint, award_name text, event_name text nullable, organizer_name text nullable, rank int nullable, awarded_at date, certificate_url text nullable
UPDATE asset.bird_award_certificate_history SET award_name=$3,event_name=$4,organizer_name=$5,rank=$6::int,awarded_at=$7::date,certificate_url=$8,updated_at=CURRENT_TIMESTAMP WHERE bird_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: BirdAwardDelete
-- params: bird_id bigint, award_id bigint
DELETE FROM asset.bird_award_certificate_history WHERE bird_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: BirdAwardCertificateInternal
-- params: award_id bigint
SELECT jsonb_build_object('id',id,'bird_id',bird_id,'certificate_url',certificate_url) FROM asset.bird_award_certificate_history WHERE id=$1::text::bigint;
