BEGIN;

DROP MATERIALIZED VIEW IF EXISTS cloud_read.mv_round_score_summary;
DROP MATERIALIZED VIEW IF EXISTS cloud_read.mv_arena_dashboard;
DROP SCHEMA IF EXISTS cloud_read CASCADE;

COMMIT;
