BEGIN;
UPDATE media.live_grants SET closed_at = now() WHERE closed_at IS NULL AND channel_id LIKE 'web-grid-%';
DROP TABLE media.live_ad_playlists;
DROP TABLE media.live_programs;
COMMIT;
