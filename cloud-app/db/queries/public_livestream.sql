-- name: LiveLockEngine
SELECT jsonb_build_object('id', e.id)
FROM media.ingest_engines e JOIN asset.arenas a ON a.id = e.arena_id
WHERE e.id = $1::text::bigint AND e.token_hash = $2 AND e.revoked_at IS NULL AND a.is_active
FOR UPDATE OF e;

-- name: LiveSession
SELECT jsonb_build_object('channel_id', channel_id, 'credential_hash', credential_hash,
    'active', closed_at IS NULL AND expires_at > now())
FROM media.live_grants
WHERE engine_id = $1::text::bigint AND session_id = $2 ORDER BY channel_id COLLATE "C";

-- name: LiveClosePrevious
UPDATE media.live_grants SET closed_at = NOW()
WHERE engine_id = $1::text::bigint AND session_id <> $2 AND closed_at IS NULL AND NOT starts_with(channel_id, 'web-grid-') AND NOT starts_with(channel_id, 'web-focus-') AND NOT starts_with(channel_id, 'web-overview-');

-- name: LiveInsertGrant
INSERT INTO media.live_grants (engine_id, session_id, channel_id, path, credential_hash, pairing_hash, expires_at)
VALUES ($1::text::bigint, $2, $3, $4, $5, $6, NOW() + make_interval(secs => $7::integer));

-- name: LiveCloseSession
UPDATE media.live_grants g SET closed_at = NOW() FROM media.ingest_engines e
WHERE g.engine_id = e.id AND e.id = $1::text::bigint AND e.token_hash = $3
  AND g.session_id = $2 AND g.closed_at IS NULL;

-- name: LiveAuthorizePublisher
UPDATE media.live_grants g SET publisher_id = $3::text::uuid
FROM media.ingest_engines e, asset.arenas a
WHERE e.id = g.engine_id AND a.id = e.arena_id AND g.path = $1
  AND g.credential_hash = $2 AND g.pairing_hash = e.token_hash
  AND g.closed_at IS NULL AND g.expires_at > now() AND e.revoked_at IS NULL AND a.is_active
RETURNING jsonb_build_object('expires_at', CASE WHEN NOT starts_with(g.channel_id, 'web-grid-') AND NOT starts_with(g.channel_id, 'web-focus-') AND NOT starts_with(g.channel_id, 'web-overview-') THEN g.expires_at END);

-- name: LiveCatalogCameras
SELECT jsonb_build_object('id', g.path, 'name', g.channel_id, 'arena_id', a.id::text,
    'arena_name', a.name, 'publisher_id', COALESCE(g.publisher_id::text, ''))
FROM media.live_grants g
JOIN media.ingest_engines e ON e.id = g.engine_id
JOIN asset.arenas a ON a.id = e.arena_id
WHERE g.closed_at IS NULL AND g.expires_at > now() AND g.pairing_hash = e.token_hash
  AND e.revoked_at IS NULL AND a.is_active
ORDER BY a.name, a.id, g.channel_id, e.id;
