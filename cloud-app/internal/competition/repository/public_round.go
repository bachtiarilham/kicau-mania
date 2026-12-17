package repository

import (
	"context"

	"kicau.cloud/control/internal/competition/model"
	"kicau.cloud/control/internal/infra/postgres"
)

func (r *roundRepoImpl) ListPublic(ctx context.Context, arenaID string, eventID, cursor *string, limit int) ([]model.PublicRound, error) {
	return postgres.QueryMany[model.PublicRound](ctx, r.store, `
  SELECT r.id::text AS id, r.arena_id::text AS arena_id, r.event_id::text AS event_id,
         e.title AS event_title, r.round_number, r.title, c.name AS category_name,
         s.name AS bird_species_name, r.status, r.start_time, r.end_time
  FROM competition.rounds r
  JOIN competition.events e ON e.id = r.event_id AND e.arena_id = r.arena_id
  JOIN asset.arenas a ON a.id = r.arena_id
  JOIN asset.bird_species s ON s.id = r.bird_species_id
  LEFT JOIN competition.categories c ON c.id = r.category_id AND c.arena_id = r.arena_id
  WHERE r.arena_id = $1::text::bigint AND a.is_active
    AND NOT r.is_deleted AND NOT e.is_deleted
    AND e.status IN ('SCHEDULED', 'ACTIVE') AND r.status <> 'CANCELLED'
    AND ($2::text::bigint IS NULL OR r.event_id = $2::text::bigint)
    AND ($3::text::bigint IS NULL OR r.id > $3::text::bigint)
  ORDER BY r.id
  LIMIT $4`, arenaID, eventID, cursor, limit)
}

func (r *roundRepoImpl) ListPublicParticipants(ctx context.Context, arenaID string, roundIDs []string) ([]model.PublicRoundParticipant, error) {
	return postgres.QueryMany[model.PublicRoundParticipant](ctx, r.store, `
  SELECT t.round_id::text AS round_id, t.registration_number,
         b.bird_code, b.name AS bird_name, g.number AS gantangan_number
  FROM competition.registrations t
  JOIN asset.birds b ON b.id = t.bird_id
  LEFT JOIN asset.gantangan g ON g.id = t.gantangan_id AND g.arena_id = t.arena_id
  WHERE t.arena_id = $1::text::bigint AND t.round_id = ANY($2::text[]::bigint[])
    AND NOT t.is_deleted AND t.status = 'CONFIRMED'
  ORDER BY t.round_id, g.number, t.id`, arenaID, roundIDs)
}
