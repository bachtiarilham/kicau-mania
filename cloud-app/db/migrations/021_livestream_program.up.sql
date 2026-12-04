BEGIN;
CREATE TABLE media.live_programs (
    arena_id bigint PRIMARY KEY REFERENCES asset.arenas(id) ON DELETE CASCADE,
    engine_id bigint NOT NULL REFERENCES media.ingest_engines(id) ON DELETE CASCADE,
    pairing_hash text NOT NULL,
    instance_id text NOT NULL,
    mode text NOT NULL CHECK (mode IN ('ADS', 'ROUND')),
    run_id text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE TABLE media.live_ad_playlists (
    arena_id bigint PRIMARY KEY REFERENCES asset.arenas(id) ON DELETE CASCADE,
    revision bigint NOT NULL DEFAULT 0,
    ads jsonb NOT NULL DEFAULT '[]'
);
GRANT SELECT, INSERT, UPDATE, DELETE ON media.live_programs TO kicau_cloud_app;
GRANT SELECT, INSERT, UPDATE ON media.live_ad_playlists TO kicau_cloud_app;
COMMIT;
