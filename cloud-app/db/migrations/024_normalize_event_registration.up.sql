BEGIN;

ALTER TABLE competition.events
    ADD COLUMN category_id bigint,
    ADD COLUMN event_time_start time without time zone,
    ADD COLUMN event_time_end time without time zone,
    ADD CONSTRAINT events_category_arena_fkey
        FOREIGN KEY (category_id, arena_id) REFERENCES competition.categories(id, arena_id),
    ADD CONSTRAINT events_time_pair_check CHECK (
        (event_time_start IS NULL AND event_time_end IS NULL)
        OR (event_time_start IS NOT NULL AND event_time_end IS NOT NULL
            AND event_time_start < TIME '24:00' AND event_time_end < TIME '24:00'
            AND event_time_start <= event_time_end)
    );

CREATE INDEX events_category_arena_idx ON competition.events(category_id, arena_id);

WITH extracted AS (
    SELECT id, substring(description FROM '<!--KICAU_OVERVIEW:(.*)-->[[:space:]]*$') AS metadata
    FROM competition.events
), schedules AS (
    SELECT id, CASE WHEN pg_input_is_valid(metadata, 'jsonb')
        THEN metadata::jsonb ->> 'competition_schedule' END AS schedule
    FROM extracted
), hours AS (
    SELECT id, regexp_match(schedule,
        '^([01][0-9]:[0-5][0-9]|2[0-3]:[0-5][0-9])(?:[[:space:]]*–[[:space:]]*|[[:space:]]+)([01][0-9]:[0-5][0-9]|2[0-3]:[0-5][0-9])$') AS pair
    FROM schedules
)
UPDATE competition.events e
SET event_time_start = h.pair[1]::time,
    event_time_end = h.pair[2]::time
FROM hours h
WHERE h.id = e.id AND h.pair[1] <= h.pair[2];

ALTER TABLE competition.events
    DROP COLUMN description,
    DROP COLUMN location,
    DROP COLUMN pic_name;

ALTER TABLE competition.registrations
    DROP COLUMN participant_name,
    DROP COLUMN participant_phone,
    DROP COLUMN owner_name,
    DROP COLUMN owner_phone;

COMMIT;
