BEGIN;

ALTER TABLE media.recording_assets
    ADD COLUMN uploaded_at timestamptz,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN purged_at timestamptz,
    ADD COLUMN preview_key text,
    ADD COLUMN preview_ready_at timestamptz,
    ADD COLUMN preview_retry_at timestamptz;

UPDATE media.recording_assets
SET uploaded_at = updated_at, expires_at = updated_at + INTERVAL '120 hours'
WHERE state = 'UPLOADED';

CREATE FUNCTION media.set_recording_upload_deadline() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.state = 'UPLOADED' AND NEW.uploaded_at IS NULL THEN
        NEW.uploaded_at := statement_timestamp();
        NEW.expires_at := NEW.uploaded_at + INTERVAL '120 hours';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER recording_upload_deadline
    BEFORE INSERT OR UPDATE OF state ON media.recording_assets
    FOR EACH ROW EXECUTE FUNCTION media.set_recording_upload_deadline();

CREATE INDEX recording_assets_retention_due
    ON media.recording_assets (expires_at, id)
    WHERE state = 'UPLOADED' AND purged_at IS NULL;

COMMIT;
