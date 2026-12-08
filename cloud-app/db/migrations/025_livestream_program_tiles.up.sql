ALTER TABLE media.live_programs ADD COLUMN tiles jsonb NOT NULL DEFAULT '[]'::jsonb;
