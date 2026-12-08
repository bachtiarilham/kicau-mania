BEGIN;

ALTER TABLE competition.registrations
    ADD COLUMN participant_name varchar(150),
    ADD COLUMN participant_phone varchar(30),
    ADD COLUMN owner_name varchar(150),
    ADD COLUMN owner_phone varchar(30);

ALTER TABLE competition.events
    ADD COLUMN description text,
    ADD COLUMN location varchar(255),
    ADD COLUMN pic_name varchar(150);

UPDATE competition.events
SET description = '<!--KICAU_OVERVIEW:' || jsonb_build_object(
    'competition_schedule',
    to_char(DATE '2000-01-01' + event_time_start, 'HH24:MI') || ' – ' ||
    to_char(DATE '2000-01-01' + event_time_end, 'HH24:MI')
)::text || '-->'
WHERE event_time_start IS NOT NULL;

DROP INDEX competition.events_category_arena_idx;

ALTER TABLE competition.events
    DROP COLUMN category_id,
    DROP COLUMN event_time_start,
    DROP COLUMN event_time_end;

COMMIT;
