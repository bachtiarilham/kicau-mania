BEGIN;
CREATE TABLE media.live_grants (
    engine_id bigint NOT NULL REFERENCES media.ingest_engines(id) ON DELETE CASCADE,
    session_id text NOT NULL,
    channel_id text NOT NULL,
    path text NOT NULL,
    credential_hash text NOT NULL,
    pairing_hash text NOT NULL,
    publisher_id uuid,
    expires_at timestamptz NOT NULL,
    closed_at timestamptz,
    PRIMARY KEY (engine_id, session_id, channel_id)
);
CREATE INDEX live_grants_path_idx ON media.live_grants (path) WHERE closed_at IS NULL;
GRANT SELECT, INSERT, UPDATE ON media.live_grants TO kicau_cloud_app;
COMMIT;
