package repository

import (
	"context"
	"errors"

	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/competition/contract"
	"kicau.cloud/control/internal/competition/model"
	"kicau.cloud/control/internal/infra/postgres"
)

// ---------------- Events ----------------

type eventRepoImpl struct{ store *postgres.Store }

func NewEventRepository(s *postgres.Store) contract.EventRepository {
	return &eventRepoImpl{store: s}
}

func (r *eventRepoImpl) Lock(ctx context.Context, arenaID, id string) error {
	_, err := postgres.QueryOne[struct{ ID string }](ctx, r.store,
		`SELECT id FROM competition.events WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted FOR UPDATE`, arenaID, id)
	return err
}

func (r *eventRepoImpl) IsActiveHeadJudge(ctx context.Context, id string) (bool, error) {
	row, err := postgres.QueryOne[struct{ Eligible bool }](ctx, r.store, `
  SELECT EXISTS (
   SELECT 1 FROM iam.users u JOIN iam.arena_user_roles ur ON ur.user_id = u.id
   JOIN iam.roles role ON role.id = ur.role_id
   WHERE u.id = $1::text::bigint AND u.is_active AND u.deleted_at IS NULL
     AND ur.arena_id IS NULL AND role.name = 'JURI_KEPALA'
  ) AS eligible`, id)
	if err != nil {
		return false, err
	}
	return row.Eligible, nil
}

func (r *eventRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.EventView, error) {
	query := `
		WITH counts AS (SELECT event_id, count(*) AS round_count FROM competition.rounds WHERE NOT is_deleted GROUP BY event_id)
		SELECT e.id, e.arena_id, a.name AS arena_name, a.address AS arena_address, e.owner_id, u.name AS organizer_name, e.title,
               e.head_judge_id::text AS head_judge_id, judge.name AS head_judge_name,
		       e.event_date, e.status, e.created_at, e.updated_at, coalesce(c.round_count, 0) AS round_count,
		       e.grand_prize, e.min_participants, e.max_participants,
		       e.category_id::text AS category_id, cat.name AS category_name, cat.code AS category_code,
		       to_char(DATE '2000-01-01' + e.event_time_start, 'HH24:MI') AS event_time_start,
		       to_char(DATE '2000-01-01' + e.event_time_end, 'HH24:MI') AS event_time_end
		FROM competition.events e
		JOIN asset.arenas a ON a.id = e.arena_id
		JOIN iam.users u ON u.id = e.owner_id
        LEFT JOIN iam.users judge ON judge.id = e.head_judge_id
		LEFT JOIN competition.categories cat ON cat.id = e.category_id AND cat.arena_id = e.arena_id
		LEFT JOIN counts c ON c.event_id = e.id
		WHERE NOT e.is_deleted AND e.arena_id = $1::text::bigint AND e.id = $2::text::bigint
	`
	return postgres.QueryOne[model.EventView](ctx, r.store, query, arenaID, id)
}

func (r *eventRepoImpl) List(ctx context.Context, arenaID string, cursor *string, limit int) ([]model.EventView, error) {
	query := `
		WITH counts AS (SELECT event_id, count(*) AS round_count FROM competition.rounds WHERE NOT is_deleted GROUP BY event_id)
		SELECT e.id, e.arena_id, a.name AS arena_name, a.address AS arena_address, e.owner_id, u.name AS organizer_name, e.title,
               e.head_judge_id::text AS head_judge_id, judge.name AS head_judge_name,
		       e.event_date, e.status, e.created_at, e.updated_at, coalesce(c.round_count, 0) AS round_count,
		       e.grand_prize, e.min_participants, e.max_participants,
		       e.category_id::text AS category_id, cat.name AS category_name, cat.code AS category_code,
		       to_char(DATE '2000-01-01' + e.event_time_start, 'HH24:MI') AS event_time_start,
		       to_char(DATE '2000-01-01' + e.event_time_end, 'HH24:MI') AS event_time_end
		FROM competition.events e
		JOIN asset.arenas a ON a.id = e.arena_id
		JOIN iam.users u ON u.id = e.owner_id
        LEFT JOIN iam.users judge ON judge.id = e.head_judge_id
		LEFT JOIN competition.categories cat ON cat.id = e.category_id AND cat.arena_id = e.arena_id
		LEFT JOIN counts c ON c.event_id = e.id
		WHERE NOT e.is_deleted AND e.arena_id = $1::text::bigint AND ($2::text::bigint IS NULL OR e.id > $2::text::bigint)
		ORDER BY e.id
		LIMIT $3
	`
	return postgres.QueryMany[model.EventView](ctx, r.store, query, arenaID, cursor, limit)
}

func (r *eventRepoImpl) ListPublic(ctx context.Context, arenaID, cursor string, statuses []string, limit int) ([]model.PublicEvent, error) {
	query := `
		SELECT e.id::text AS id, e.title, e.status, to_char(e.event_date, 'YYYY-MM-DD') AS event_date,
		       to_char(DATE '2000-01-01' + e.event_time_start, 'HH24:MI') AS event_time_start,
		       to_char(DATE '2000-01-01' + e.event_time_end, 'HH24:MI') AS event_time_end,
		       a.id::text AS arena_id, a.name AS arena_name, a.address AS arena_address,
		       a.timezone AS arena_timezone, cat.name AS category_name
		FROM competition.events e
		JOIN asset.arenas a ON a.id = e.arena_id
		LEFT JOIN competition.categories cat ON cat.id = e.category_id AND cat.arena_id = e.arena_id
		WHERE NOT e.is_deleted AND a.is_active AND e.status = ANY($3::text[])
		  AND ($1 = '' OR e.arena_id = NULLIF($1, '')::bigint)
		  AND ($2 = '' OR (e.event_date, e.id) > (
		      SELECT event_date, id FROM competition.events WHERE id = NULLIF($2, '')::bigint
		  ))
		ORDER BY e.event_date, e.id
		LIMIT $4
	`
	return postgres.QueryMany[model.PublicEvent](ctx, r.store, query, arenaID, cursor, statuses, limit)
}

func (r *eventRepoImpl) Create(ctx context.Context, arenaID string, req *model.CreateEventRequest) (*model.EventView, error) {
	query := `
		INSERT INTO competition.events(arena_id, owner_id, title, event_date, status, grand_prize, min_participants, max_participants, category_id, event_time_start, event_time_end, head_judge_id)
		VALUES($1::text::bigint, $2::text::bigint, $3, $4::date, $5, $6, $7, $8, $9::text::bigint, $10::text::time, $11::text::time, $12::text::bigint)
		RETURNING id::text
	`
	row, err := r.store.QueryRow(ctx, query, arenaID, req.OwnerID, req.Title, req.EventDate, req.Status, req.GrandPrize, req.MinParticipants, req.MaxParticipants, req.CategoryID.Value, req.EventTimeStart.Value, req.EventTimeEnd.Value, req.HeadJudgeID)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *eventRepoImpl) Update(ctx context.Context, arenaID, id string, req *model.CreateEventRequest) (*model.EventView, error) {
	query := `
		UPDATE competition.events SET
			owner_id = coalesce(NULLIF($3::text, '')::bigint, owner_id),
			title = coalesce(NULLIF($4, ''), title),
			event_date = coalesce(NULLIF($5::text, '')::date, event_date),
			status = coalesce(NULLIF($6, ''), status),
			grand_prize = coalesce($7, grand_prize),
			min_participants = $8,
			max_participants = $9,
			category_id = CASE WHEN $10::boolean THEN $11::text::bigint ELSE category_id END,
			event_time_start = CASE WHEN $12::boolean THEN $13::text::time ELSE event_time_start END,
			event_time_end = CASE WHEN $12::boolean THEN $14::text::time ELSE event_time_end END,
            head_judge_id = coalesce(NULLIF($15::text, '')::bigint, head_judge_id),
			updated_at = CURRENT_TIMESTAMP
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted
	`
	err := r.store.ExecSQL(ctx, query, arenaID, id, req.OwnerID, req.Title, req.EventDate, req.Status, req.GrandPrize, req.MinParticipants, req.MaxParticipants, req.CategoryID.Present, req.CategoryID.Value, req.EventTimeStart.Present, req.EventTimeStart.Value, req.EventTimeEnd.Value, req.HeadJudgeID)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *eventRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `UPDATE competition.events SET is_deleted = true, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

// ---------------- Rounds ----------------

type roundRepoImpl struct{ store *postgres.Store }

func NewRoundRepository(s *postgres.Store) contract.RoundRepository {
	return &roundRepoImpl{store: s}
}

func (r *roundRepoImpl) LastForEvent(ctx context.Context, arenaID, eventID string) (*model.RoundView, error) {
	row, err := postgres.QueryOne[model.RoundView](ctx, r.store, `
		SELECT r.round_number, r.start_time, r.end_time, r.coordinator_name, r.head_judge_name,
		       r.field_judge_1, r.field_judge_2, r.field_judge_3, r.field_judge_4,
		       r.monitor_judge_1, r.monitor_judge_2, r.monitor_judge_3, r.monitor_judge_4
		FROM competition.rounds r
		JOIN competition.events e ON e.id = r.event_id
		WHERE NOT r.is_deleted AND NOT e.is_deleted
		  AND r.arena_id = $1::text::bigint AND r.event_id = $2::text::bigint
		ORDER BY r.round_number DESC LIMIT 1
	`, arenaID, eventID)
	if errors.Is(err, apperror.ErrNotFound) {
		return nil, nil
	}
	return row, err
}
func (r *roundRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.RoundView, error) {
	query := `
		WITH counts AS (
			SELECT round_id, count(*) AS registration_count,
			       count(*) FILTER (WHERE status = 'CONFIRMED') AS active_participant_count,
			       count(*) FILTER (WHERE status = 'DISQUALIFIED') AS disqualified_count
			FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id
		)
		SELECT r.id, r.arena_id, r.event_id, e.title AS event_title, e.owner_id, r.category_id, c.code AS category_code, c.name AS category_name,
		       r.bird_species_id, s.name AS bird_species_name, r.round_number, r.title, r.status, r.created_at, r.updated_at,
		       coalesce(n.registration_count, 0) AS registration_count,
		       coalesce(n.active_participant_count, 0) AS active_participant_count,
		       coalesce(n.disqualified_count, 0) AS disqualified_count,
		       r.start_time, r.end_time, r.coordinator_name, r.head_judge_name,
		       r.field_judge_1, r.field_judge_2, r.field_judge_3, r.field_judge_4,
		       r.monitor_judge_1, r.monitor_judge_2, r.monitor_judge_3, r.monitor_judge_4
		FROM competition.rounds r
		JOIN competition.events e ON e.id = r.event_id
		JOIN asset.bird_species s ON s.id = r.bird_species_id
		LEFT JOIN competition.categories c ON c.id = r.category_id
		LEFT JOIN counts n ON n.round_id = r.id
		WHERE NOT r.is_deleted AND NOT e.is_deleted
		  AND r.arena_id = $1::text::bigint AND r.id = $2::text::bigint
	`
	return postgres.QueryOne[model.RoundView](ctx, r.store, query, arenaID, id)
}

func (r *roundRepoImpl) List(ctx context.Context, arenaID string, eventID, cursor *string, limit int) ([]model.RoundView, error) {
	query := `
		WITH counts AS (
			SELECT round_id, count(*) AS registration_count,
			       count(*) FILTER (WHERE status = 'CONFIRMED') AS active_participant_count,
			       count(*) FILTER (WHERE status = 'DISQUALIFIED') AS disqualified_count
			FROM competition.registrations WHERE NOT is_deleted GROUP BY round_id
		)
		SELECT r.id, r.arena_id, r.event_id, e.title AS event_title, e.owner_id, r.category_id, c.code AS category_code, c.name AS category_name,
		       r.bird_species_id, s.name AS bird_species_name, r.round_number, r.title, r.status, r.created_at, r.updated_at,
		       coalesce(n.registration_count, 0) AS registration_count,
		       coalesce(n.active_participant_count, 0) AS active_participant_count,
		       coalesce(n.disqualified_count, 0) AS disqualified_count,
		       r.start_time, r.end_time, r.coordinator_name, r.head_judge_name,
		       r.field_judge_1, r.field_judge_2, r.field_judge_3, r.field_judge_4,
		       r.monitor_judge_1, r.monitor_judge_2, r.monitor_judge_3, r.monitor_judge_4
		FROM competition.rounds r
		JOIN competition.events e ON e.id = r.event_id
		JOIN asset.bird_species s ON s.id = r.bird_species_id
		LEFT JOIN competition.categories c ON c.id = r.category_id
		LEFT JOIN counts n ON n.round_id = r.id
		WHERE NOT r.is_deleted AND NOT e.is_deleted
		  AND r.arena_id = $1::text::bigint AND ($2::text::bigint IS NULL OR r.id > $2::text::bigint)
		  AND ($3::text::bigint IS NULL OR r.event_id = $3::text::bigint)
		ORDER BY r.id
		LIMIT $4
	`
	return postgres.QueryMany[model.RoundView](ctx, r.store, query, arenaID, cursor, eventID, limit)
}

func (r *roundRepoImpl) Create(ctx context.Context, arenaID string, req *model.CreateRoundRequest) (*model.RoundView, error) {
	query := `
		INSERT INTO competition.rounds(arena_id, event_id, category_id, bird_species_id, round_number, title,
		                               start_time, end_time, coordinator_name, head_judge_name,
		                               field_judge_1, field_judge_2, field_judge_3, field_judge_4,
		                               monitor_judge_1, monitor_judge_2, monitor_judge_3, monitor_judge_4)
		SELECT e.arena_id, e.id, $3::text::bigint, $4::text::bigint, $5::integer, $6::text,
		       $7::text, $8::text, $9::text, $10::text,
		       $11::text, $12::text, $13::text, $14::text,
		       $15::text, $16::text, $17::text, $18::text
		FROM competition.events e
		WHERE e.arena_id = $1::text::bigint AND e.id = $2::text::bigint AND NOT e.is_deleted
		FOR SHARE OF e
		RETURNING id
	`
	row, err := r.store.QueryRow(ctx, query, arenaID, req.EventID, req.CategoryID, req.BirdSpeciesID, req.RoundNumber, req.Title, req.StartTime, req.EndTime, req.CoordinatorName, req.HeadJudgeName, req.FieldJudge1, req.FieldJudge2, req.FieldJudge3, req.FieldJudge4, req.MonitorJudge1, req.MonitorJudge2, req.MonitorJudge3, req.MonitorJudge4)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, postgres.Classify(err)
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *roundRepoImpl) Update(ctx context.Context, arenaID, id string, req *model.CreateRoundRequest) (*model.RoundView, error) {
	query := `
		UPDATE competition.rounds SET
			event_id = coalesce(nullif($3::text, '')::bigint, event_id),
			category_id = coalesce($4::text::bigint, category_id),
			bird_species_id = coalesce(nullif($5::text, '')::bigint, bird_species_id),
			round_number = coalesce(nullif($6, 0), round_number),
			title = coalesce(nullif($7, ''), title),
			start_time = coalesce($8, start_time),
			end_time = coalesce($9, end_time),
			coordinator_name = coalesce($10, coordinator_name),
			head_judge_name = coalesce($11, head_judge_name),
			field_judge_1 = coalesce($12, field_judge_1),
			field_judge_2 = coalesce($13, field_judge_2),
			field_judge_3 = coalesce($14, field_judge_3),
			field_judge_4 = coalesce($15, field_judge_4),
			monitor_judge_1 = coalesce($16, monitor_judge_1),
			monitor_judge_2 = coalesce($17, monitor_judge_2),
			monitor_judge_3 = coalesce($18, monitor_judge_3),
			monitor_judge_4 = coalesce($19, monitor_judge_4),
			updated_at = CURRENT_TIMESTAMP
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted
		  AND EXISTS (SELECT FROM competition.events e WHERE e.id = competition.rounds.event_id AND NOT e.is_deleted)
		  AND EXISTS (SELECT FROM competition.events e
		              WHERE e.id = coalesce(nullif($3::text, '')::bigint, competition.rounds.event_id)
		                AND e.arena_id = competition.rounds.arena_id AND NOT e.is_deleted)
		RETURNING id::text
	`
	row, err := r.store.QueryRow(ctx, query, arenaID, id, req.EventID, req.CategoryID, req.BirdSpeciesID, req.RoundNumber, req.Title, req.StartTime, req.EndTime, req.CoordinatorName, req.HeadJudgeName, req.FieldJudge1, req.FieldJudge2, req.FieldJudge3, req.FieldJudge4, req.MonitorJudge1, req.MonitorJudge2, req.MonitorJudge3, req.MonitorJudge4)
	if err != nil {
		return nil, err
	}
	var updatedID string
	if err := row.Scan(&updatedID); err != nil {
		return nil, postgres.Classify(err)
	}
	return r.GetByID(ctx, arenaID, updatedID)
}

func (r *roundRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `UPDATE competition.rounds SET is_deleted = true, updated_at = CURRENT_TIMESTAMP
	          WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

func (r *roundRepoImpl) Lock(ctx context.Context, arenaID, id string) (*model.RoundView, error) {
	query := `
		SELECT status
		FROM competition.rounds
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted AND EXISTS (SELECT FROM competition.events e WHERE e.id = competition.rounds.event_id AND NOT e.is_deleted) FOR UPDATE
	`
	return postgres.QueryOne[model.RoundView](ctx, r.store, query, arenaID, id)
}

func (r *roundRepoImpl) SetStatus(ctx context.Context, arenaID, id, expectedStatus, newStatus string) (*model.RoundView, error) {
	query := `UPDATE competition.rounds SET status = $4, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted AND EXISTS (SELECT FROM competition.events e WHERE e.id = competition.rounds.event_id AND NOT e.is_deleted) AND status = $3`
	if err := r.store.ExecSQL(ctx, query, arenaID, id, expectedStatus, newStatus); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

// ---------------- Registrations ----------------

type registrationRepoImpl struct{ store *postgres.Store }

func NewRegistrationRepository(s *postgres.Store) contract.RegistrationRepository {
	return &registrationRepoImpl{store: s}
}

func (r *registrationRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `
		SELECT t.id, t.user_id, u.name AS registrant_name, u.phone AS registrant_phone, t.arena_id, t.round_id, r.event_id,
		       r.round_number, r.title AS round_title, t.bird_id, b.bird_code, b.name AS bird_name, b.owner_id, b.bird_species_id,
		       t.gantangan_id, g.number AS gantangan_number, g.baris, g.kolom, t.entry_fee, t.payment_method,
		       t.payment_proof_url IS NOT NULL AS has_payment_proof, t.verified_at, t.status,
		       t.disqualification_reason, t.disqualified_at, t.created_at, t.updated_at,
		       t.registration_number, t.registration_date, owner.name AS owner_name, owner.phone AS owner_phone
		FROM competition.registrations t
		JOIN iam.users u ON u.id = t.user_id
		JOIN competition.rounds r ON r.id = t.round_id AND NOT r.is_deleted
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		JOIN asset.birds b ON b.id = t.bird_id
		JOIN iam.users owner ON owner.id = b.owner_id
		LEFT JOIN asset.gantangan g ON g.id = t.gantangan_id
		WHERE NOT t.is_deleted AND t.arena_id = $1::text::bigint AND t.id = $2::text::bigint
	`
	return postgres.QueryOne[model.RegistrationView](ctx, r.store, query, arenaID, id)
}

func (r *registrationRepoImpl) List(ctx context.Context, arenaID string, eventID, roundID, cursor *string, limit int) ([]model.RegistrationView, error) {
	query := `
		SELECT t.id, t.user_id, u.name AS registrant_name, u.phone AS registrant_phone, t.arena_id, t.round_id, r.event_id,
		       r.round_number, r.title AS round_title, t.bird_id, b.bird_code, b.name AS bird_name, b.owner_id, b.bird_species_id,
		       t.gantangan_id, g.number AS gantangan_number, g.baris, g.kolom, t.entry_fee, t.payment_method,
		       t.payment_proof_url IS NOT NULL AS has_payment_proof, t.verified_at, t.status,
		       t.disqualification_reason, t.disqualified_at, t.created_at, t.updated_at,
		       t.registration_number, t.registration_date, owner.name AS owner_name, owner.phone AS owner_phone
		FROM competition.registrations t
		JOIN iam.users u ON u.id = t.user_id
		JOIN competition.rounds r ON r.id = t.round_id AND NOT r.is_deleted
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		JOIN asset.birds b ON b.id = t.bird_id
		JOIN iam.users owner ON owner.id = b.owner_id
		LEFT JOIN asset.gantangan g ON g.id = t.gantangan_id
		WHERE NOT t.is_deleted
		  AND t.arena_id = $1::text::bigint
		  AND ($2::text::bigint IS NULL OR t.round_id = $2::text::bigint)
		  AND ($3::text::bigint IS NULL OR t.id > $3::text::bigint)
		  AND ($4::text::bigint IS NULL OR r.event_id = $4::text::bigint)
		ORDER BY t.id
		LIMIT $5
	`
	return postgres.QueryMany[model.RegistrationView](ctx, r.store, query, arenaID, roundID, cursor, eventID, limit)
}

func (r *registrationRepoImpl) LockRegistrationBird(ctx context.Context, arenaID, roundID, birdID string) (*model.RegistrationBird, error) {
	query := `
		SELECT b.owner_id, b.bird_species_id, r.bird_species_id AS round_species_id
		FROM competition.rounds r
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		JOIN asset.birds b ON b.id = $3::text::bigint AND b.deleted_at IS NULL
		WHERE r.arena_id = $1::text::bigint AND r.id = $2::text::bigint AND NOT r.is_deleted
		FOR SHARE OF b, r, e
	`
	return postgres.QueryOne[model.RegistrationBird](ctx, r.store, query, arenaID, roundID, birdID)
}

func (r *registrationRepoImpl) Create(ctx context.Context, arenaID string, req *model.CreateRegistrationRequest) (*model.RegistrationView, error) {
	query := `
		INSERT INTO competition.registrations(user_id, arena_id, round_id, bird_id, gantangan_id, entry_fee, payment_method,
		                                      registration_number, registration_date)
		SELECT u.id, $2::text::bigint, r.id, b.id, NULLIF($5::text, '')::bigint, $6::numeric, NULLIF($7, ''),
		       $8, coalesce($9::date, CURRENT_DATE)
		FROM iam.users u
		CROSS JOIN asset.birds b
		JOIN competition.rounds r ON r.bird_species_id = b.bird_species_id
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		WHERE u.id = $1::text::bigint AND u.deleted_at IS NULL AND u.is_active
		  AND b.id = $4::text::bigint AND b.deleted_at IS NULL
		  AND r.id = $3::text::bigint AND r.arena_id = $2::text::bigint AND NOT r.is_deleted
		RETURNING id
	`
	row, err := r.store.QueryRow(ctx, query, req.UserID, arenaID, req.RoundID, req.BirdID, req.GantanganID, req.EntryFee, req.PaymentMethod, req.RegistrationNumber, req.RegistrationDate)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, postgres.Classify(err)
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `UPDATE competition.registrations SET is_deleted = true, updated_at = CURRENT_TIMESTAMP
	          WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

func (r *registrationRepoImpl) Update(ctx context.Context, arenaID, id string, req *model.CreateRegistrationRequest) (*model.RegistrationView, error) {
	query := `
		UPDATE competition.registrations SET
			user_id = $3::text::bigint,
			round_id = $4::text::bigint,
			bird_id = $5::text::bigint,
			gantangan_id = CASE WHEN $6::text IS NULL THEN gantangan_id ELSE NULLIF($6, '')::bigint END,
			entry_fee = $7::numeric,
			payment_method = COALESCE(NULLIF($8, ''), payment_method),
			registration_number = COALESCE(NULLIF($9, ''), registration_number),
			registration_date = COALESCE($10::date, registration_date, CURRENT_DATE),
			updated_at = CURRENT_TIMESTAMP
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted
	`
	if err := r.store.ExecSQL(ctx, query, arenaID, id, req.UserID, req.RoundID, req.BirdID, req.GantanganID, req.EntryFee, req.PaymentMethod, req.RegistrationNumber, req.RegistrationDate); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) AssignGantangan(ctx context.Context, arenaID, id, gantanganID string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET gantangan_id = $3::text::bigint, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id, gantanganID); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) Lock(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `
		SELECT id, user_id, arena_id, round_id, bird_id, gantangan_id, entry_fee, payment_method,
		       payment_proof_url, payment_proof_url IS NOT NULL AS has_payment_proof, verified_at, status,
		       disqualification_reason, disqualified_at, created_at, updated_at,
		       registration_number, registration_date
		FROM competition.registrations
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted
		FOR UPDATE
	`
	return postgres.QueryOne[model.RegistrationView](ctx, r.store, query, arenaID, id)
}

func (r *registrationRepoImpl) VerifyPayment(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET verified_at = CURRENT_TIMESTAMP, status = 'CONFIRMED', updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) RejectPayment(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET status = 'PAYMENT_REJECTED', verified_at = NULL, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) Cancel(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET status = 'CANCELLED', updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) Disqualify(ctx context.Context, arenaID, id, reason string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET status = 'DISQUALIFIED', disqualification_reason = $3, disqualified_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id, reason); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) Requalify(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	query := `UPDATE competition.registrations SET status = 'CONFIRMED', disqualification_reason = NULL, disqualified_at = NULL, updated_at = CURRENT_TIMESTAMP WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	if err := r.store.ExecSQL(ctx, query, arenaID, id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *registrationRepoImpl) SetProofURL(ctx context.Context, arenaID, id, url string) error {
	query := `UPDATE competition.registrations SET payment_proof_url = $3, updated_at = CURRENT_TIMESTAMP
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint AND NOT is_deleted`
	return r.store.ExecSQL(ctx, query, arenaID, id, url)
}

func (r *registrationRepoImpl) ProofURL(ctx context.Context, arenaID, id string) (*string, error) {
	row, err := r.store.QueryRow(ctx, `SELECT payment_proof_url FROM competition.registrations
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`, arenaID, id)
	if err != nil {
		return nil, err
	}
	var url *string
	err = row.Scan(&url)
	return url, postgres.Classify(err)
}

func (r *registrationRepoImpl) RoundParticipants(ctx context.Context, arenaID, roundID string) ([]model.RegistrationView, error) {
	query := `
		SELECT t.id, t.user_id, u.name AS registrant_name, u.phone AS registrant_phone, t.arena_id, t.round_id, r.event_id,
		       r.round_number, r.title AS round_title, t.bird_id, b.bird_code, b.name AS bird_name, b.owner_id, b.bird_species_id,
		       t.gantangan_id, g.number AS gantangan_number, g.baris, g.kolom, t.entry_fee, t.payment_method,
		       t.payment_proof_url IS NOT NULL AS has_payment_proof, t.verified_at, t.status,
		       t.disqualification_reason, t.disqualified_at, t.created_at, t.updated_at,
		       t.registration_number, t.registration_date, owner.name AS owner_name, owner.phone AS owner_phone
		FROM competition.registrations t
		JOIN iam.users u ON u.id = t.user_id
		JOIN competition.rounds r ON r.id = t.round_id AND NOT r.is_deleted
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		JOIN asset.birds b ON b.id = t.bird_id
		JOIN iam.users owner ON owner.id = b.owner_id
		LEFT JOIN asset.gantangan g ON g.id = t.gantangan_id
		WHERE NOT t.is_deleted AND t.arena_id = $1::text::bigint AND t.round_id = $2::text::bigint AND t.status IN ('CONFIRMED', 'DISQUALIFIED')
		ORDER BY g.number, t.id
	`
	return postgres.QueryMany[model.RegistrationView](ctx, r.store, query, arenaID, roundID)
}

// ---------------- Judging ----------------

type judgingRepoImpl struct{ store *postgres.Store }

func NewJudgingRepository(s *postgres.Store) contract.JudgingRepository {
	return &judgingRepoImpl{store: s}
}

func (r *judgingRepoImpl) RoundJudges(ctx context.Context, arenaID, roundID string) ([]model.RoundJudgeView, error) {
	query := `
		SELECT j.id, r.arena_id, j.round_id, j.judge_user_id, u.name AS judge_name
		FROM judging.round_judges j
		JOIN competition.rounds r ON r.id = j.round_id
		JOIN iam.users u ON u.id = j.judge_user_id
		WHERE r.arena_id = $1::text::bigint AND j.round_id = $2::text::bigint
	`
	return postgres.QueryMany[model.RoundJudgeView](ctx, r.store, query, arenaID, roundID)
}

func (r *judgingRepoImpl) AssignJudge(ctx context.Context, arenaID, roundID, judgeUserID string) error {
	query := `
		INSERT INTO judging.round_judges(round_id, judge_user_id)
		SELECT r.id, $2::text::bigint
		FROM competition.rounds r
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		WHERE r.id = $1::text::bigint AND r.arena_id = $3::text::bigint AND NOT r.is_deleted
		ON CONFLICT DO NOTHING
	`
	return r.store.ExecSQL(ctx, query, roundID, judgeUserID, arenaID)
}

func (r *judgingRepoImpl) RemoveJudge(ctx context.Context, arenaID, roundID, judgeUserID string) error {
	query := `
		DELETE FROM judging.round_judges j
		USING competition.rounds r
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		WHERE j.round_id = r.id AND r.id = $1::text::bigint AND j.judge_user_id = $2::text::bigint AND r.arena_id = $3::text::bigint AND NOT r.is_deleted
	`
	return r.store.ExecSQL(ctx, query, roundID, judgeUserID, arenaID)
}

func (r *judgingRepoImpl) SaveScore(ctx context.Context, arenaID, roundID, registrationID, judgeUserID, criteriaID string, scoreValue float64) error {
	query := `
		INSERT INTO judging.round_scores(arena_id, round_id, registration_id, user_id, criteria_id, score_value)
		SELECT t.arena_id, t.round_id, t.id, $4::text::bigint, $5::text::bigint, $6::numeric
		FROM competition.registrations t
		JOIN competition.rounds r ON r.id = t.round_id AND NOT r.is_deleted
		JOIN competition.events e ON e.id = r.event_id AND NOT e.is_deleted
		WHERE NOT t.is_deleted AND t.arena_id = $1::text::bigint AND t.round_id = $2::text::bigint AND t.id = $3::text::bigint
		ON CONFLICT (round_id, registration_id, user_id, criteria_id)
		DO UPDATE SET score_value = EXCLUDED.score_value, updated_at = CURRENT_TIMESTAMP
	`
	return r.store.ExecSQL(ctx, query, arenaID, roundID, registrationID, judgeUserID, criteriaID, scoreValue)
}

func (r *judgingRepoImpl) ReadScores(ctx context.Context, arenaID, roundID, registrationID string) ([]model.ScoreView, error) {
	query := `
		SELECT s.id, s.arena_id, s.round_id, s.registration_id, s.user_id, u.name AS judge_name, s.criteria_id, c.criteria_name,
		       s.score_value, s.created_at, s.updated_at
		FROM judging.round_scores s
		JOIN iam.users u ON u.id = s.user_id
		JOIN judging.score_criteria c ON c.id = s.criteria_id
		WHERE s.arena_id = $1::text::bigint AND s.round_id = $2::text::bigint AND s.registration_id = $3::text::bigint
		ORDER BY s.id
	`
	return postgres.QueryMany[model.ScoreView](ctx, r.store, query, arenaID, roundID, registrationID)
}

func (r *judgingRepoImpl) RoundRecap(ctx context.Context, arenaID, roundID string) ([]model.ScoreSummaryView, error) {
	query := `
		WITH totals AS (
			SELECT registration_id, count(*) AS score_count, count(DISTINCT user_id) AS scoring_judge_count,
			       sum(score_value) AS total_score, avg(score_value) AS average_score
			FROM judging.round_scores GROUP BY registration_id
		), judges AS (
			SELECT round_id, count(*) AS judge_count FROM judging.round_judges GROUP BY round_id
		), criteria AS (
			SELECT arena_id, count(*) AS criteria_count FROM judging.score_criteria GROUP BY arena_id
		)
		SELECT t.id AS registration_id, t.arena_id, r.event_id, t.round_id, t.bird_id, t.gantangan_id,
		       coalesce(s.score_count, 0) AS score_count, coalesce(s.scoring_judge_count, 0) AS scoring_judge_count,
		       coalesce(j.judge_count, 0) * coalesce(c.criteria_count, 0) AS expected_score_count,
		       coalesce(j.judge_count, 0) AS judge_count, coalesce(c.criteria_count, 0) AS criteria_count,
		       s.total_score, s.average_score,
		       (coalesce(j.judge_count, 0) > 0 AND coalesce(c.criteria_count, 0) > 0 AND
		        coalesce(s.score_count, 0) = j.judge_count * c.criteria_count) AS is_complete
		FROM competition.registrations t
		JOIN competition.rounds r ON r.id = t.round_id
		JOIN competition.events e ON e.id = r.event_id
		LEFT JOIN totals s ON s.registration_id = t.id
		LEFT JOIN judges j ON j.round_id = t.round_id
		LEFT JOIN criteria c ON c.arena_id = t.arena_id
		WHERE NOT t.is_deleted AND NOT r.is_deleted AND NOT e.is_deleted
		  AND t.status = 'CONFIRMED'
		  AND t.arena_id = $1::text::bigint AND t.round_id = $2::text::bigint
		ORDER BY s.total_score DESC NULLS LAST, t.gantangan_id
	`
	return postgres.QueryMany[model.ScoreSummaryView](ctx, r.store, query, arenaID, roundID)
}
