ALTER TABLE media.live_programs ADD COLUMN primary_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN primary_playback jsonb NOT NULL DEFAULT '{"type":"OVERVIEW"}'::jsonb;
