-- name: RecordingParticipantRole
SELECT jsonb_build_object('id', ur.user_id)
FROM iam.arena_user_roles ur JOIN iam.roles r ON r.id=ur.role_id
WHERE ur.user_id=$1::text::bigint AND ur.arena_id IS NULL AND r.name='PESERTA_LOMBA';

-- name: ParticipantRecordingList
SELECT to_jsonb(recording) FROM (
    SELECT a.id, a.public_code, a.object_key, a.expires_at, a.preview_key, a.preview_ready_at,
        m.snapshot->>'bird_name' AS bird_name, ev.title AS event_title, r.title AS round_title,
        r.round_number, g.number AS gantangan_number
    FROM media.recording_assets a
    JOIN media.ingest_mappings m USING (ingestion_id, channel_id)
    JOIN competition.registrations t ON t.id=m.registration_id
    JOIN media.ingest_sessions s ON s.id=a.ingestion_id
    JOIN competition.rounds r ON r.id=s.round_id
    JOIN competition.events ev ON ev.id=r.event_id
    JOIN asset.gantangan g ON g.id=m.gantangan_id
    WHERE t.user_id=$1::text::bigint AND a.state='UPLOADED'
      AND a.purged_at IS NULL AND a.expires_at > statement_timestamp()
      AND ($2::text::bigint IS NULL OR a.id < $2::text::bigint)
    ORDER BY a.id DESC LIMIT $3::int
) recording ORDER BY recording.id DESC;

-- name: ParticipantRecordingGet
SELECT to_jsonb(recording) FROM (
    SELECT a.id, a.public_code, a.object_key, a.expires_at, a.preview_key, a.preview_ready_at,
        m.snapshot->>'bird_name' AS bird_name, ev.title AS event_title, r.title AS round_title,
        r.round_number, g.number AS gantangan_number
    FROM media.recording_assets a
    JOIN media.ingest_mappings m USING (ingestion_id, channel_id)
    JOIN competition.registrations t ON t.id=m.registration_id
    JOIN media.ingest_sessions s ON s.id=a.ingestion_id
    JOIN competition.rounds r ON r.id=s.round_id
    JOIN competition.events ev ON ev.id=r.event_id
    JOIN asset.gantangan g ON g.id=m.gantangan_id
    WHERE t.user_id=$1::text::bigint AND a.state='UPLOADED'
      AND a.purged_at IS NULL AND a.expires_at > statement_timestamp()
      AND a.public_code=$2::uuid
) recording;

-- name: RecordingPurgeBatch
SELECT jsonb_build_object('id', id, 'expires_at', expires_at) FROM media.recording_assets
WHERE state='UPLOADED' AND purged_at IS NULL AND expires_at <= statement_timestamp()
  AND ($1::text::timestamptz IS NULL OR (expires_at, id) > ($1::text::timestamptz, $2::text::bigint))
ORDER BY expires_at,id LIMIT $3::int;

-- name: RecordingPurgeDue
SELECT jsonb_build_object('count', count(*)) FROM media.recording_assets
WHERE state='UPLOADED' AND purged_at IS NULL AND expires_at <= statement_timestamp();

-- name: RecordingPurgeLock
SELECT jsonb_build_object('object_key', object_key, 'preview_key', preview_key)
FROM media.recording_assets
WHERE id=$1::text::bigint AND state='UPLOADED' AND purged_at IS NULL AND expires_at <= statement_timestamp()
FOR UPDATE SKIP LOCKED;

-- name: RecordingPurged
UPDATE media.recording_assets SET purged_at=statement_timestamp() WHERE id=$1::text::bigint;

-- name: RecordingPreviewClaim
WITH candidate AS (
    SELECT id FROM media.recording_assets
    WHERE state='UPLOADED' AND purged_at IS NULL AND expires_at > statement_timestamp()+INTERVAL '30 seconds'
      AND object_key LIKE '%.mkv' AND preview_ready_at IS NULL
      AND (preview_retry_at IS NULL OR preview_retry_at <= statement_timestamp())
    ORDER BY id DESC LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE media.recording_assets a
SET preview_key=COALESCE(preview_key, 'recording-previews/' || a.id || '.mp4'),
    preview_retry_at=statement_timestamp()+INTERVAL '25 minutes'
FROM candidate WHERE a.id=candidate.id
RETURNING jsonb_build_object('id', a.id, 'object_key', a.object_key, 'preview_key', a.preview_key, 'expires_at', a.expires_at);

-- name: RecordingPreviewLock
SELECT jsonb_build_object('id', id) FROM media.recording_assets
WHERE id=$1::text::bigint AND purged_at IS NULL AND expires_at > statement_timestamp()
FOR UPDATE;

-- name: RecordingPreviewReady
UPDATE media.recording_assets SET preview_ready_at=statement_timestamp(), preview_retry_at=NULL
WHERE id=$1::text::bigint;
