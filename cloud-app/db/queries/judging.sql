-- ERD 2026-11-15. Parameters are bound by pgx, never string interpolation.
-- UseCase validates authorization, semantics and transaction/lock order; see README.md.

-- name: ScoreCriterionList
-- params: arena_id bigint, cursor bigint nullable, limit int
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'criteria_name',criteria_name) FROM judging.score_criteria WHERE arena_id=$1::text::bigint AND ($2::text::bigint IS NULL OR id>$2) ORDER BY id LIMIT $3::int;

-- name: ScoreCriterionGet
-- params: arena_id bigint, id bigint
SELECT jsonb_build_object('id',id,'arena_id',arena_id,'criteria_name',criteria_name) FROM judging.score_criteria WHERE arena_id=$1::text::bigint AND id=$2::text::bigint;

-- name: ScoreCriterionCreate
-- params: arena_id bigint, criteria_name text
INSERT INTO judging.score_criteria(arena_id,criteria_name) VALUES($1::text::bigint,$2::text) RETURNING jsonb_build_object('id',id);

-- name: ScoreCriterionUpdate
-- params: arena_id bigint, id bigint, patch jsonb
UPDATE judging.score_criteria SET criteria_name=CASE WHEN $3::jsonb ? 'criteria_name' THEN ($3::jsonb->>'criteria_name')::text ELSE criteria_name END WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: ScoreCriterionDelete
-- params: arena_id bigint, id bigint
DELETE FROM judging.score_criteria WHERE arena_id=$1::text::bigint AND id=$2::text::bigint RETURNING jsonb_build_object('id',id);

-- name: RoundJudgeAssign
-- params: arena_id bigint, round_id bigint, judge_user_id bigint
INSERT INTO judging.round_judges(round_id,judge_user_id) SELECT r.id,u.id FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted CROSS JOIN iam.users u WHERE r.id=$2::text::bigint AND r.arena_id=$1::text::bigint AND NOT r.is_deleted AND u.id=$3::text::bigint AND u.deleted_at IS NULL AND u.is_active ON CONFLICT(round_id,judge_user_id) DO NOTHING RETURNING jsonb_build_object('id',id);

-- name: RoundJudgeRemove
-- params: arena_id bigint, round_id bigint, judge_user_id bigint
DELETE FROM judging.round_judges j USING competition.rounds r JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted WHERE j.round_id=r.id AND NOT r.is_deleted AND r.arena_id=$1::text::bigint AND r.id=$2::text::bigint AND j.judge_user_id=$3::text::bigint RETURNING jsonb_build_object('id',j.id);

-- name: RoundJudgeList
-- params: arena_id bigint, round_id bigint
SELECT jsonb_build_object('id',j.id,'arena_id',r.arena_id,'round_id',j.round_id,'judge_user_id',j.judge_user_id,'judge_name',u.name) FROM judging.round_judges j JOIN competition.rounds r ON r.id=j.round_id JOIN iam.users u ON u.id=j.judge_user_id WHERE r.arena_id=$1::text::bigint AND j.round_id=$2::text::bigint ORDER BY j.judge_user_id,j.id;

-- name: JudgeRoundList
-- params: judge_user_id bigint, cursor bigint nullable, limit int
WITH counts AS (SELECT round_id,count(*) AS registration_count,count(*) FILTER (WHERE status='CONFIRMED' AND payment_status='VERIFIED' AND participant_status='ACTIVE') AS active_participant_count,count(*) FILTER (WHERE participant_status='DISQUALIFIED') AS disqualified_count FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id) SELECT jsonb_build_object('id',r.id,'arena_id',r.arena_id,'event_id',r.event_id,'event_title',e.title,'owner_id',e.owner_id,'category_id',r.category_id,'category_code',c.code,'category_name',c.name,'bird_species_id',r.bird_species_id,'bird_species_name',s.name,'round_number',r.round_number,'title',r.title,'status',r.status,'created_at',r.created_at,'updated_at',r.updated_at,'registration_count',coalesce(n.registration_count,0),'active_participant_count',coalesce(n.active_participant_count,0),'disqualified_count',coalesce(n.disqualified_count,0),'start_time',r.start_time,'end_time',r.end_time,'coordinator_name',r.coordinator_name,'head_judge_name',r.head_judge_name,'field_judge_1',r.field_judge_1,'field_judge_2',r.field_judge_2,'field_judge_3',r.field_judge_3,'field_judge_4',r.field_judge_4,'monitor_judge_1',r.monitor_judge_1,'monitor_judge_2',r.monitor_judge_2,'monitor_judge_3',r.monitor_judge_3,'monitor_judge_4',r.monitor_judge_4) FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id JOIN asset.bird_species s ON s.id=r.bird_species_id LEFT JOIN competition.categories c ON c.id=r.category_id LEFT JOIN counts n ON n.round_id=r.id WHERE NOT r.is_deleted AND NOT e.is_deleted AND EXISTS(SELECT FROM judging.round_judges j WHERE j.round_id=r.id AND j.judge_user_id=$1::text::bigint) AND EXISTS(SELECT FROM iam.arena_user_roles a JOIN iam.roles rl ON rl.id=a.role_id WHERE a.user_id=$1::text::bigint AND a.arena_id=r.arena_id AND rl.name IN ('JURI_KEPALA','JURI_LAPANGAN','JURI_MONITOR')) AND ($2::text::bigint IS NULL OR r.id>$2) ORDER BY r.id LIMIT $3::int;

-- name: ScoreList
-- params: arena_id bigint, registration_id bigint, judge_user_id bigint
SELECT jsonb_build_object('id',s.id,'arena_id',s.arena_id,'round_id',s.round_id,'registration_id',s.registration_id,'user_id',s.user_id,'judge_name',u.name,'criteria_id',s.criteria_id,'criteria_name',c.criteria_name,'score_value',s.score_value,'created_at',s.created_at,'updated_at',s.updated_at) FROM judging.round_scores s JOIN iam.users u ON u.id=s.user_id JOIN judging.score_criteria c ON c.id=s.criteria_id WHERE s.arena_id=$1::text::bigint AND s.registration_id=$2::text::bigint AND s.user_id=$3::text::bigint ORDER BY s.criteria_id,s.id;

-- name: ScoreUpsert
-- params: arena_id bigint, round_id bigint, registration_id bigint, judge_user_id bigint, criterion_id bigint, score numeric
INSERT INTO judging.round_scores(arena_id,round_id,registration_id,user_id,criteria_id,score_value) SELECT r.arena_id,r.id,t.id,u.id,$5::text::bigint,$6::numeric FROM competition.rounds r JOIN competition.events e ON e.id=r.event_id AND NOT e.is_deleted JOIN competition.registrations t ON t.round_id=r.id AND NOT t.is_deleted CROSS JOIN iam.users u WHERE r.arena_id=$1::text::bigint AND r.id=$2::text::bigint AND NOT r.is_deleted AND t.id=$3::text::bigint AND u.id=$4::text::bigint AND u.deleted_at IS NULL AND u.is_active AND r.status='JUDGING' AND t.status='CONFIRMED' AND t.payment_status='VERIFIED' AND t.participant_status='ACTIVE' ON CONFLICT(round_id,registration_id,user_id,criteria_id) DO UPDATE SET score_value=excluded.score_value,updated_at=clock_timestamp() RETURNING jsonb_build_object('id',id,'score_value',score_value);

-- name: RoundLiveSummary
-- params: arena_id bigint, round_id bigint
WITH totals AS (SELECT registration_id,count(*) AS score_count,count(DISTINCT user_id) AS scoring_judge_count,sum(score_value) AS total_score,avg(score_value) AS average_score FROM judging.round_scores GROUP BY registration_id), judges AS (SELECT round_id,count(*) AS judge_count FROM judging.round_judges GROUP BY round_id), criteria AS (SELECT arena_id,count(*) AS criteria_count FROM judging.score_criteria GROUP BY arena_id) SELECT jsonb_build_object('registration_id',t.id,'arena_id',t.arena_id,'event_id',r.event_id,'round_id',t.round_id,'bird_id',t.bird_id,'gantangan_id',t.gantangan_id,'score_count',coalesce(s.score_count,0),'scoring_judge_count',coalesce(s.scoring_judge_count,0),'expected_score_count',coalesce(j.judge_count,0)*coalesce(c.criteria_count,0),'judge_count',coalesce(j.judge_count,0),'criteria_count',coalesce(c.criteria_count,0),'total_score',s.total_score,'average_score',s.average_score,'is_complete',(coalesce(j.judge_count,0)>0 AND coalesce(c.criteria_count,0)>0 AND coalesce(s.score_count,0)=j.judge_count*c.criteria_count)) FROM competition.registrations t JOIN competition.rounds r ON r.id=t.round_id JOIN competition.events e ON e.id=r.event_id LEFT JOIN totals s ON s.registration_id=t.id LEFT JOIN judges j ON j.round_id=t.round_id LEFT JOIN criteria c ON c.arena_id=t.arena_id WHERE NOT t.is_deleted AND NOT r.is_deleted AND NOT e.is_deleted AND t.status='CONFIRMED' AND t.payment_status='VERIFIED' AND t.participant_status='ACTIVE' AND t.arena_id=$1::text::bigint AND t.round_id=$2::text::bigint ORDER BY s.average_score DESC NULLS LAST,t.id;

-- name: RoundCompleteness
-- params: arena_id bigint, round_id bigint
WITH totals AS (SELECT registration_id,count(*) AS score_count FROM judging.round_scores GROUP BY registration_id), judges AS (SELECT round_id,count(*) AS judge_count FROM judging.round_judges GROUP BY round_id), criteria AS (SELECT arena_id,count(*) AS criteria_count FROM judging.score_criteria GROUP BY arena_id), summary AS (SELECT (coalesce(j.judge_count,0)>0 AND coalesce(c.criteria_count,0)>0 AND coalesce(s.score_count,0)=j.judge_count*c.criteria_count) AS is_complete FROM competition.registrations t JOIN competition.rounds r ON r.id=t.round_id JOIN competition.events e ON e.id=r.event_id LEFT JOIN totals s ON s.registration_id=t.id LEFT JOIN judges j ON j.round_id=t.round_id LEFT JOIN criteria c ON c.arena_id=t.arena_id WHERE NOT t.is_deleted AND NOT r.is_deleted AND NOT e.is_deleted AND t.status='CONFIRMED' AND t.payment_status='VERIFIED' AND t.participant_status='ACTIVE' AND t.arena_id=$1::text::bigint AND t.round_id=$2::text::bigint) SELECT jsonb_build_object('participant_count',count(*),'complete_count',count(*) FILTER(WHERE is_complete),'all_complete',count(*)>0 AND bool_and(is_complete)) FROM summary;
