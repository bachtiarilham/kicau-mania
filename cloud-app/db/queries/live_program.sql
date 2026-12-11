-- name: LiveProgramLockArena
SELECT jsonb_build_object('id', id::text, 'name', name)
FROM asset.arenas WHERE id = $1::text::bigint AND is_active FOR UPDATE;

-- name: LiveProgramGet
SELECT jsonb_build_object('instance', p.instance_id, 'engine_id', p.engine_id::text,
    'pairing_hash', p.pairing_hash, 'run_id', p.run_id, 'mode', p.mode, 'tiles', p.tiles,
    'primary_enabled', p.primary_enabled, 'primary', p.primary_playback,
    'has_overview', EXISTS (SELECT FROM media.live_grants o WHERE o.engine_id=p.engine_id AND o.session_id=p.instance_id AND o.channel_id='web-overview-' || p.instance_id AND o.closed_at IS NULL),
    'active', a.is_active AND p.expires_at > now() AND e.revoked_at IS NULL AND e.token_hash = p.pairing_hash)
FROM media.live_programs p JOIN media.ingest_engines e ON e.id = p.engine_id
JOIN asset.arenas a ON a.id = p.arena_id
WHERE p.arena_id = $1::text::bigint;

-- name: LiveProgramPut
INSERT INTO media.live_programs (arena_id, engine_id, pairing_hash, instance_id, mode, run_id, tiles, primary_enabled, expires_at)
VALUES ($1::text::bigint, $2::text::bigint, $3, $4, $5, $6, $7::jsonb, $8, now() + interval '15 seconds')
ON CONFLICT (arena_id) DO UPDATE SET engine_id = excluded.engine_id, pairing_hash = excluded.pairing_hash,
    instance_id = excluded.instance_id, mode = excluded.mode, run_id = excluded.run_id, tiles = excluded.tiles, primary_enabled = excluded.primary_enabled,
    primary_playback = CASE WHEN media.live_programs.instance_id = excluded.instance_id AND media.live_programs.engine_id = excluded.engine_id
        AND media.live_programs.pairing_hash = excluded.pairing_hash THEN media.live_programs.primary_playback ELSE '{"type":"OVERVIEW"}'::jsonb END,
    expires_at = excluded.expires_at;

-- name: LiveProgramSetPrimary
UPDATE media.live_programs SET primary_playback = $3::jsonb
WHERE arena_id = $1::text::bigint AND instance_id = $2;

-- name: LiveProgramDelete
DELETE FROM media.live_programs WHERE arena_id = $1::text::bigint AND engine_id = $2::text::bigint AND instance_id = $3;

-- name: LiveProgramUpsertGrant
INSERT INTO media.live_grants (engine_id, session_id, channel_id, path, credential_hash, pairing_hash, expires_at)
VALUES ($1::text::bigint, $2, $3, $4, $5, $6, now() + interval '15 seconds')
ON CONFLICT (engine_id, session_id, channel_id) DO UPDATE SET expires_at = excluded.expires_at,
    closed_at = NULL, credential_hash = excluded.credential_hash, pairing_hash = excluded.pairing_hash;

-- name: LiveProgramFocusGrants
SELECT jsonb_build_object('channel_id', channel_id)
FROM media.live_grants
WHERE engine_id = $1::text::bigint AND session_id = $2 AND pairing_hash = $3
  AND starts_with(channel_id, 'web-focus-') AND closed_at IS NULL AND expires_at > now();

-- name: LiveProgramCatalog
SELECT jsonb_build_object('arena_id', a.id::text, 'arena_name', a.name, 'mode', p.mode,
    'primary', CASE WHEN p.primary_enabled THEN p.primary_playback END,
    'overview_path', coalesce(o.path, ''), 'path', coalesce(g.path, ''), 'run_id', p.run_id, 'tiles', p.tiles, 'revision', coalesce(l.revision, 0), 'ads', coalesce(l.ads, '[]'::jsonb))
FROM media.live_programs p
JOIN asset.arenas a ON a.id = p.arena_id
JOIN media.ingest_engines e ON e.id = p.engine_id AND e.arena_id = p.arena_id AND e.token_hash = p.pairing_hash
LEFT JOIN media.live_ad_playlists l ON l.arena_id = a.id
LEFT JOIN media.live_grants g ON g.engine_id = p.engine_id AND g.session_id = p.run_id
   AND g.channel_id = 'web-grid-' || p.run_id AND g.pairing_hash = p.pairing_hash AND g.closed_at IS NULL
   AND g.expires_at > now() AND g.publisher_id IS NOT NULL
LEFT JOIN media.live_grants o ON o.engine_id = p.engine_id AND o.session_id = p.instance_id
   AND o.channel_id = 'web-overview-' || p.instance_id AND o.pairing_hash = p.pairing_hash AND o.closed_at IS NULL
   AND o.expires_at > now() AND o.publisher_id IS NOT NULL
WHERE p.expires_at > now() AND a.is_active AND e.revoked_at IS NULL
ORDER BY a.name, a.id;

-- name: LiveAdsGet
SELECT jsonb_build_object('arena_name', a.name, 'revision', coalesce(p.revision, 0), 'ads', coalesce(p.ads, '[]'::jsonb))
FROM asset.arenas a LEFT JOIN media.live_ad_playlists p ON p.arena_id = a.id
WHERE a.id = $1::text::bigint AND a.is_active;

-- name: LiveAdsPut
INSERT INTO media.live_ad_playlists (arena_id, revision, ads)
VALUES ($1::text::bigint, $2::bigint, $3::jsonb)
ON CONFLICT (arena_id) DO UPDATE SET revision = excluded.revision, ads = excluded.ads;

-- name: LiveAdPublic
SELECT jsonb_build_object('arena_id', a.id::text)
FROM asset.arenas a
JOIN media.live_ad_playlists l ON l.arena_id = a.id
JOIN media.live_programs p ON p.arena_id = a.id
JOIN media.ingest_engines e ON e.id = p.engine_id AND e.arena_id = a.id AND e.token_hash = p.pairing_hash
WHERE a.id = $1::text::bigint AND a.is_active AND p.expires_at > now() AND e.revoked_at IS NULL
AND l.ads @> jsonb_build_array(jsonb_build_object('id', $2::text));
