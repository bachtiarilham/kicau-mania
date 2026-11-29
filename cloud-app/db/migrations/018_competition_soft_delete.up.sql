BEGIN;

ALTER TABLE competition.events ADD COLUMN is_deleted boolean NOT NULL DEFAULT false;
ALTER TABLE competition.rounds ADD COLUMN is_deleted boolean NOT NULL DEFAULT false;
ALTER TABLE competition.registrations ADD COLUMN is_deleted boolean NOT NULL DEFAULT false;

REVOKE DELETE ON competition.events, competition.rounds, competition.registrations FROM kicau_cloud_app;

ALTER TABLE competition.rounds DROP CONSTRAINT rounds_arena_id_event_id_round_number_key;
CREATE UNIQUE INDEX rounds_active_number_uidx
    ON competition.rounds(arena_id, event_id, round_number) WHERE NOT is_deleted;

ALTER TABLE competition.registrations DROP CONSTRAINT registrations_round_id_bird_id_key;
CREATE UNIQUE INDEX registrations_active_bird_uidx
    ON competition.registrations(round_id, bird_id) WHERE NOT is_deleted;
DROP INDEX competition.registrations_confirmed_gantangan_uidx;
CREATE UNIQUE INDEX registrations_confirmed_gantangan_uidx
    ON competition.registrations(round_id, gantangan_id)
    WHERE status = 'CONFIRMED' AND NOT is_deleted;

CREATE OR REPLACE VIEW cloud_read.v_events AS
WITH counts AS (SELECT event_id, count(*) AS round_count FROM competition.rounds WHERE NOT is_deleted GROUP BY event_id)
SELECT e.id, e.arena_id, a.name AS arena_name, e.owner_id, u.name AS organizer_name,
       e.title, e.description, e.event_date, e.status, e.created_at, e.updated_at,
       coalesce(c.round_count, 0) AS round_count,
       e.location, e.grand_prize, e.pic_name, e.min_participants, e.max_participants
FROM competition.events e JOIN asset.arenas a ON a.id = e.arena_id
JOIN iam.users u ON u.id = e.owner_id LEFT JOIN counts c ON c.event_id = e.id
WHERE NOT e.is_deleted;

CREATE OR REPLACE VIEW cloud_read.v_rounds AS
WITH counts AS (
    SELECT round_id, count(*) AS registration_count,
           count(*) FILTER (WHERE status = 'CONFIRMED' AND payment_status = 'VERIFIED' AND participant_status = 'ACTIVE') AS active_participant_count,
           count(*) FILTER (WHERE participant_status = 'DISQUALIFIED') AS disqualified_count
    FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id
)
SELECT r.id, r.arena_id, r.event_id, e.title AS event_title, e.owner_id,
       r.category_id, c.code AS category_code, c.name AS category_name,
       r.bird_species_id, s.name AS bird_species_name, r.round_number, r.title,
       r.status, r.created_at, r.updated_at, coalesce(n.registration_count, 0) AS registration_count,
       coalesce(n.active_participant_count, 0) AS active_participant_count,
       coalesce(n.disqualified_count, 0) AS disqualified_count,
       r.start_time, r.end_time, r.coordinator_name, r.head_judge_name,
       r.field_judge_1, r.field_judge_2, r.field_judge_3, r.field_judge_4,
       r.monitor_judge_1, r.monitor_judge_2, r.monitor_judge_3, r.monitor_judge_4
FROM competition.rounds r JOIN competition.events e ON e.id = r.event_id
JOIN asset.bird_species s ON s.id = r.bird_species_id
LEFT JOIN competition.categories c ON c.id = r.category_id
LEFT JOIN counts n ON n.round_id = r.id
WHERE NOT r.is_deleted AND NOT e.is_deleted;

CREATE OR REPLACE VIEW cloud_read.v_registrations AS
SELECT t.id, t.user_id, u.name AS registrant_name, u.phone AS registrant_phone,
       t.arena_id, t.round_id, r.event_id, r.round_number, r.title AS round_title,
       t.bird_id, b.bird_code, b.name AS bird_name, b.owner_id, b.bird_species_id,
       t.gantangan_id, g.number AS gantangan_number, g.baris, g.kolom,
       t.entry_fee, t.payment_method, t.payment_status,
       t.payment_proof IS NOT NULL AS has_payment_proof, t.payment_proof_mime,
       t.verified_at, t.status, t.participant_status, t.disqualification_reason,
       t.disqualified_at, t.created_at, t.updated_at,
       t.registration_number, t.registration_date, t.participant_name, t.participant_phone,
       t.owner_name, t.owner_phone
FROM competition.registrations t JOIN iam.users u ON u.id = t.user_id
JOIN competition.rounds r ON r.id = t.round_id AND NOT r.is_deleted
JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
JOIN asset.birds b ON b.id = t.bird_id
LEFT JOIN asset.gantangan g ON g.id = t.gantangan_id
WHERE NOT t.is_deleted;

CREATE OR REPLACE VIEW cloud_read.v_round_score_summary AS
WITH totals AS (
    SELECT registration_id, count(*) AS score_count, count(DISTINCT user_id) AS scoring_judge_count,
           sum(score_value) AS total_score, avg(score_value) AS average_score
    FROM judging.round_scores GROUP BY registration_id
), judges AS (
    SELECT round_id, count(*) AS judge_count FROM judging.round_judges GROUP BY round_id
), criteria AS (
    SELECT arena_id, count(*) AS criteria_count FROM judging.score_criteria GROUP BY arena_id
)
SELECT t.id AS registration_id, t.arena_id, r.event_id, t.round_id, t.bird_id, t.gantangan_id,
       coalesce(s.score_count, 0) AS score_count, coalesce(s.scoring_judge_count, 0) AS scoring_judge_count,
       coalesce(j.judge_count, 0) * coalesce(c.criteria_count, 0) AS expected_score_count,
       coalesce(j.judge_count, 0) AS judge_count, coalesce(c.criteria_count, 0) AS criteria_count,
       s.total_score, s.average_score,
       (coalesce(j.judge_count, 0) > 0 AND coalesce(c.criteria_count, 0) > 0 AND
        coalesce(s.score_count, 0) = j.judge_count * c.criteria_count) AS is_complete
FROM competition.registrations t JOIN competition.rounds r ON r.id = t.round_id
JOIN competition.events e ON e.id = r.event_id
LEFT JOIN totals s ON s.registration_id = t.id
LEFT JOIN judges j ON j.round_id = t.round_id LEFT JOIN criteria c ON c.arena_id = t.arena_id
WHERE NOT t.is_deleted AND NOT r.is_deleted AND NOT e.is_deleted
  AND t.status = 'CONFIRMED' AND t.payment_status = 'VERIFIED' AND t.participant_status = 'ACTIVE';

COMMIT;
