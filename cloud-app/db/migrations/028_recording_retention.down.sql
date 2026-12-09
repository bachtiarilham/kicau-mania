BEGIN;
DROP TRIGGER recording_upload_deadline ON media.recording_assets;
DROP FUNCTION media.set_recording_upload_deadline();
DROP INDEX media.recording_assets_retention_due;
ALTER TABLE media.recording_assets
    DROP COLUMN preview_retry_at,
    DROP COLUMN preview_ready_at,
    DROP COLUMN preview_key,
    DROP COLUMN purged_at,
    DROP COLUMN expires_at,
    DROP COLUMN uploaded_at;
COMMIT;
