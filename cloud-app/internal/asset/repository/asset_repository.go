package repository

import (
	"context"

	"kicau.cloud/control/internal/asset/contract"
	"kicau.cloud/control/internal/asset/model"
	"kicau.cloud/control/internal/infra/postgres"
)

// ---------------- Arenas ----------------

type arenaRepoImpl struct{ store *postgres.Store }

func NewArenaRepository(s *postgres.Store) contract.ArenaRepository {
	return &arenaRepoImpl{store: s}
}

func (r *arenaRepoImpl) GetByID(ctx context.Context, id string) (*model.ArenaView, error) {
	query := `SELECT id, name, address, timezone, is_active, criteria_locked_at, created_at, updated_at FROM asset.arenas WHERE id = $1::text::bigint`
	return postgres.QueryOne[model.ArenaView](ctx, r.store, query, id)
}

func (r *arenaRepoImpl) List(ctx context.Context, cursor *string, limit int) ([]model.ArenaView, error) {
	query := `SELECT id, name, address, timezone, is_active, criteria_locked_at, created_at, updated_at FROM asset.arenas WHERE ($1::text::bigint IS NULL OR id > $1::text::bigint) ORDER BY id LIMIT $2`
	return postgres.QueryMany[model.ArenaView](ctx, r.store, query, cursor, limit)
}

func (r *arenaRepoImpl) Create(ctx context.Context, req *model.CreateArenaRequest) (*model.ArenaView, error) {
	query := `INSERT INTO asset.arenas(name, address, timezone, is_active) VALUES($1, $2, $3, $4) RETURNING id`
	row, err := r.store.QueryRow(ctx, query, req.Name, req.Address, req.Timezone, req.IsActive)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *arenaRepoImpl) Update(ctx context.Context, id string, name, address, timezone *string, isActive *bool) (*model.ArenaView, error) {
	query := `
		UPDATE asset.arenas SET
			name = coalesce($2, name),
			address = coalesce($3, address),
			timezone = coalesce($4, timezone),
			is_active = coalesce($5, is_active),
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::text::bigint
	`
	err := r.store.ExecSQL(ctx, query, id, name, address, timezone, isActive)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *arenaRepoImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM asset.arenas WHERE id = $1::text::bigint`
	return r.store.ExecSQL(ctx, query, id)
}

func (r *arenaRepoImpl) Lock(ctx context.Context, id string) (*model.ArenaView, error) {
	query := `SELECT id, name, address, timezone, is_active, criteria_locked_at, created_at, updated_at FROM asset.arenas WHERE id = $1::text::bigint FOR UPDATE`
	return postgres.QueryOne[model.ArenaView](ctx, r.store, query, id)
}

func (r *arenaRepoImpl) AssignRole(ctx context.Context, userID, arenaID, role string) error {
	query := `INSERT INTO iam.arena_user_roles(user_id, arena_id, role_id) SELECT $1::text::bigint, $2::text::bigint, id FROM iam.roles WHERE name = $3 ON CONFLICT (arena_id, user_id, role_id) DO NOTHING`
	return r.store.ExecSQL(ctx, query, userID, arenaID, role)
}

func (r *arenaRepoImpl) ClearAssignments(ctx context.Context, arenaID string) error {
	query := `DELETE FROM iam.arena_user_roles WHERE arena_id = $1::text::bigint`
	return r.store.ExecSQL(ctx, query, arenaID)
}

// ---------------- Gantangan ----------------

type gantanganRepoImpl struct{ store *postgres.Store }

func NewGantanganRepository(s *postgres.Store) contract.GantanganRepository {
	return &gantanganRepoImpl{store: s}
}

func (r *gantanganRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.GantanganView, error) {
	query := `
		SELECT g.id, g.arena_id, a.name AS arena_name, g.number, g.description, g.baris, g.kolom
		FROM asset.gantangan g
		JOIN asset.arenas a ON a.id = g.arena_id
		WHERE g.arena_id = $1::text::bigint AND g.id = $2::text::bigint
	`
	return postgres.QueryOne[model.GantanganView](ctx, r.store, query, arenaID, id)
}

func (r *gantanganRepoImpl) List(ctx context.Context, arenaID string, cursor *string, limit int) ([]model.GantanganView, error) {
	query := `
		SELECT g.id, g.arena_id, a.name AS arena_name, g.number, g.description, g.baris, g.kolom
		FROM asset.gantangan g
		JOIN asset.arenas a ON a.id = g.arena_id
		WHERE g.arena_id = $1::text::bigint
		  AND ($2::text IS NULL OR (g.number, g.id) > (
		      SELECT number, id FROM asset.gantangan
		      WHERE arena_id = $1::text::bigint AND id = $2::text::bigint
		  ))
		ORDER BY g.number, g.id LIMIT $3
	`
	return postgres.QueryMany[model.GantanganView](ctx, r.store, query, arenaID, cursor, limit)
}

func (r *gantanganRepoImpl) Create(ctx context.Context, arenaID string, number int, desc *string, baris, kolom int) (*model.GantanganView, error) {
	query := `INSERT INTO asset.gantangan(arena_id, number, description, baris, kolom) VALUES($1::text::bigint, $2, $3, $4, $5) RETURNING id`
	row, err := r.store.QueryRow(ctx, query, arenaID, number, desc, baris, kolom)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *gantanganRepoImpl) Update(ctx context.Context, arenaID, id string, number *int, desc *string, baris, kolom *int) (*model.GantanganView, error) {
	query := `
		UPDATE asset.gantangan SET
			number = coalesce($3, number),
			description = coalesce($4, description),
			baris = coalesce($5, baris),
			kolom = coalesce($6, kolom)
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint
	`
	err := r.store.ExecSQL(ctx, query, arenaID, id, number, desc, baris, kolom)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *gantanganRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `DELETE FROM asset.gantangan WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

// ---------------- Bird Species ----------------

type birdSpeciesRepoImpl struct{ store *postgres.Store }

func NewBirdSpeciesRepository(s *postgres.Store) contract.BirdSpeciesRepository {
	return &birdSpeciesRepoImpl{store: s}
}

func (r *birdSpeciesRepoImpl) GetByID(ctx context.Context, id string) (*model.BirdSpeciesView, error) {
	query := `SELECT id, name, created_at, updated_at, alter_name_1, alter_name_2, alter_name_3 FROM asset.bird_species WHERE id = $1::text::bigint`
	return postgres.QueryOne[model.BirdSpeciesView](ctx, r.store, query, id)
}

func (r *birdSpeciesRepoImpl) List(ctx context.Context, cursor *string, limit int) ([]model.BirdSpeciesView, error) {
	query := `SELECT id, name, created_at, updated_at, alter_name_1, alter_name_2, alter_name_3 FROM asset.bird_species WHERE ($1::text::bigint IS NULL OR id > $1::text::bigint) ORDER BY name, id LIMIT $2`
	return postgres.QueryMany[model.BirdSpeciesView](ctx, r.store, query, cursor, limit)
}

func (r *birdSpeciesRepoImpl) Create(ctx context.Context, req *model.BirdSpeciesRequest) (*model.BirdSpeciesView, error) {
	query := `INSERT INTO asset.bird_species(name, alter_name_1, alter_name_2, alter_name_3)
		VALUES ($1, NULLIF(btrim($2), ''), NULLIF(btrim($3), ''), NULLIF(btrim($4), ''))
		RETURNING id`
	row, err := r.store.QueryRow(ctx, query, req.Name, req.AlterName1, req.AlterName2, req.AlterName3)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *birdSpeciesRepoImpl) Update(ctx context.Context, id string, req *model.BirdSpeciesRequest) (*model.BirdSpeciesView, error) {
	query := `UPDATE asset.bird_species SET
			name = $2,
			alter_name_1 = CASE WHEN $3::text IS NULL THEN alter_name_1 ELSE NULLIF(btrim($3), '') END,
			alter_name_2 = CASE WHEN $4::text IS NULL THEN alter_name_2 ELSE NULLIF(btrim($4), '') END,
			alter_name_3 = CASE WHEN $5::text IS NULL THEN alter_name_3 ELSE NULLIF(btrim($5), '') END,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1::text::bigint`
	err := r.store.ExecSQL(ctx, query, id, req.Name, req.AlterName1, req.AlterName2, req.AlterName3)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *birdSpeciesRepoImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM asset.bird_species WHERE id = $1::text::bigint`
	return r.store.ExecSQL(ctx, query, id)
}

// ---------------- Birds ----------------

type birdRepoImpl struct{ store *postgres.Store }

func NewBirdRepository(s *postgres.Store) contract.BirdRepository {
	return &birdRepoImpl{store: s}
}

func (r *birdRepoImpl) SetMutationContext(ctx context.Context, actorID string, arenaID *string) error {
	query := `SELECT set_config('app.actor_id', $1::text, true), set_config('app.arena_id', coalesce($2::text, ''), true)`
	return r.store.ExecSQL(ctx, query, actorID, arenaID)
}

func (r *birdRepoImpl) GetByID(ctx context.Context, id string) (*model.BirdView, error) {
	query := `
		SELECT b.id, b.bird_code, b.name, b.owner_id, u.name AS owner_name, b.bird_species_id, s.name AS bird_species_name,
		       b.created_at, b.updated_at, b.version, b.deleted_at
		FROM asset.birds b
		JOIN iam.users u ON u.id = b.owner_id
		JOIN asset.bird_species s ON s.id = b.bird_species_id
		WHERE b.id = $1::text::bigint AND b.deleted_at IS NULL
	`
	return postgres.QueryOne[model.BirdView](ctx, r.store, query, id)
}

func (r *birdRepoImpl) List(ctx context.Context, ownerID, search, cursor *string, limit int) ([]model.BirdView, error) {
	query := `
		SELECT b.id, b.bird_code, b.name, b.owner_id, u.name AS owner_name, b.bird_species_id, s.name AS bird_species_name,
		       b.created_at, b.updated_at, b.version, b.deleted_at
		FROM asset.birds b
		JOIN iam.users u ON u.id = b.owner_id
		JOIN asset.bird_species s ON s.id = b.bird_species_id
		WHERE b.deleted_at IS NULL
		  AND ($1::text::bigint IS NULL OR b.owner_id = $1::text::bigint)
		  AND ($2::text::bigint IS NULL OR b.id > $2::text::bigint)
		  AND ($3::text IS NULL OR strpos(lower(concat_ws(' ', b.name, b.bird_code, u.name, s.name)), lower($3)) > 0)
		ORDER BY b.id
		LIMIT $4
	`
	return postgres.QueryMany[model.BirdView](ctx, r.store, query, ownerID, cursor, search, limit)
}

func (r *birdRepoImpl) Create(ctx context.Context, req *model.CreateBirdRequest) (*model.BirdView, error) {
	query := `INSERT INTO asset.birds(name, owner_id, bird_species_id) VALUES($1, $2::text::bigint, $3::text::bigint) RETURNING id`
	row, err := r.store.QueryRow(ctx, query, req.Name, req.OwnerID, req.BirdSpeciesID)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *birdRepoImpl) Update(ctx context.Context, id string, req *model.UpdateBirdRequest) (*model.BirdView, error) {
	query := `
		UPDATE asset.birds SET
			name = coalesce($3, name),
			bird_species_id = coalesce($4::text::bigint, bird_species_id)
		WHERE id = $1::text::bigint AND version = $2 AND deleted_at IS NULL
	`
	err := r.store.ExecSQL(ctx, query, id, req.ExpectedVersion, req.Name, req.BirdSpeciesID)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *birdRepoImpl) Delete(ctx context.Context, id string, expectedVersion int) error {
	query := `UPDATE asset.birds SET deleted_at = CURRENT_TIMESTAMP WHERE id = $1::text::bigint AND version = $2`
	return r.store.ExecSQL(ctx, query, id, expectedVersion)
}

func (r *birdRepoImpl) Lock(ctx context.Context, id string, expectedVersion int) (*model.BirdView, error) {
	query := `SELECT id, bird_code, name, owner_id, owner_name, bird_species_id, bird_species_name, created_at, updated_at, version, deleted_at FROM asset.birds WHERE id = $1::text::bigint AND version = $2 AND deleted_at IS NULL FOR UPDATE`
	return postgres.QueryOne[model.BirdView](ctx, r.store, query, id, expectedVersion)
}

func (r *birdRepoImpl) UpdateOwner(ctx context.Context, id string, expectedVersion int, newOwnerID string) error {
	query := `UPDATE asset.birds SET owner_id = $3::text::bigint WHERE id = $1::text::bigint AND version = $2 AND deleted_at IS NULL`
	return r.store.ExecSQL(ctx, query, id, expectedVersion, newOwnerID)
}

func (r *birdRepoImpl) AddOwnershipHistory(ctx context.Context, birdID, ownerID string, notes *string) error {
	query := `INSERT INTO asset.bird_ownership_history(bird_id, user_id, notes) VALUES($1::text::bigint, $2::text::bigint, $3)`
	return r.store.ExecSQL(ctx, query, birdID, ownerID, notes)
}

func (r *birdRepoImpl) OwnershipHistory(ctx context.Context, birdID string) ([]model.BirdOwnershipView, error) {
	query := `
		SELECT h.id, h.bird_id, b.bird_code, b.name AS bird_name, h.user_id, u.name AS owner_name, h.ownership_date, h.notes
		FROM asset.bird_ownership_history h
		JOIN asset.birds b ON b.id = h.bird_id
		JOIN iam.users u ON u.id = h.user_id
		WHERE h.bird_id = $1::text::bigint
		ORDER BY h.ownership_date DESC
	`
	return postgres.QueryMany[model.BirdOwnershipView](ctx, r.store, query, birdID)
}

func (r *birdRepoImpl) Awards(ctx context.Context, birdID string, cursor *string, limit int) ([]model.AwardView, error) {
	query := `
		SELECT h.id, h.bird_id, b.bird_code, b.name AS bird_name, h.registration_id, t.arena_id, t.round_id, r.event_id,
		       h.award_name,
		       CASE WHEN h.registration_id IS NULL THEN 'EXTERNAL' ELSE 'INTERNAL' END AS source_type,
		       CASE WHEN h.registration_id IS NULL THEN h.event_name ELSE e.title END AS event_name,
		       CASE WHEN h.registration_id IS NULL THEN h.organizer_name ELSE eo.name END AS organizer_name,
		       h.rank, h.awarded_at,
		       h.certificate_url IS NOT NULL AS has_certificate, h.created_at, h.updated_at
		FROM asset.bird_award_certificate_history h
		JOIN asset.birds b ON b.id = h.bird_id
		LEFT JOIN competition.registrations t ON t.id = h.registration_id
		LEFT JOIN competition.rounds r ON r.id = t.round_id
		LEFT JOIN competition.events e ON e.id = r.event_id
		LEFT JOIN iam.users eo ON eo.id = e.owner_id
		WHERE h.bird_id = $1::text::bigint AND ($2::text::bigint IS NULL OR h.id > $2::text::bigint)
		ORDER BY h.id
		LIMIT $3
	`
	return postgres.QueryMany[model.AwardView](ctx, r.store, query, birdID, cursor, limit)
}

func (r *birdRepoImpl) Award(ctx context.Context, birdID, awardID string) (*model.AwardView, error) {
	query := `
		SELECT h.id, h.bird_id, b.bird_code, b.name AS bird_name, h.registration_id, t.arena_id, t.round_id, r.event_id,
		       h.award_name,
		       CASE WHEN h.registration_id IS NULL THEN 'EXTERNAL' ELSE 'INTERNAL' END AS source_type,
		       CASE WHEN h.registration_id IS NULL THEN h.event_name ELSE e.title END AS event_name,
		       CASE WHEN h.registration_id IS NULL THEN h.organizer_name ELSE eo.name END AS organizer_name,
		       h.rank, h.awarded_at,
		       h.certificate_url IS NOT NULL AS has_certificate, h.created_at, h.updated_at
		FROM asset.bird_award_certificate_history h
		JOIN asset.birds b ON b.id = h.bird_id
		LEFT JOIN competition.registrations t ON t.id = h.registration_id
		LEFT JOIN competition.rounds r ON r.id = t.round_id
		LEFT JOIN competition.events e ON e.id = r.event_id
		LEFT JOIN iam.users eo ON eo.id = e.owner_id
		WHERE h.bird_id = $1::text::bigint AND h.id = $2::text::bigint
	`
	return postgres.QueryOne[model.AwardView](ctx, r.store, query, birdID, awardID)
}

// ---------------- Categories ----------------

type categoryRepoImpl struct{ store *postgres.Store }

func NewCategoryRepository(s *postgres.Store) contract.CategoryRepository {
	return &categoryRepoImpl{store: s}
}

func (r *categoryRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.CategoryView, error) {
	query := `SELECT id, arena_id, code, name FROM competition.categories WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	return postgres.QueryOne[model.CategoryView](ctx, r.store, query, arenaID, id)
}

func (r *categoryRepoImpl) List(ctx context.Context, arenaID string, cursor *string, limit int) ([]model.CategoryView, error) {
	query := `SELECT id, arena_id, code, name FROM competition.categories WHERE arena_id = $1::text::bigint AND ($2::text::bigint IS NULL OR id > $2::text::bigint) ORDER BY code, id LIMIT $3`
	return postgres.QueryMany[model.CategoryView](ctx, r.store, query, arenaID, cursor, limit)
}

func (r *categoryRepoImpl) Create(ctx context.Context, arenaID, code, name string) (*model.CategoryView, error) {
	query := `INSERT INTO competition.categories(arena_id, code, name) VALUES($1::text::bigint, $2, $3) RETURNING id`
	row, err := r.store.QueryRow(ctx, query, arenaID, code, name)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *categoryRepoImpl) Update(ctx context.Context, arenaID, id string, code, name *string) (*model.CategoryView, error) {
	query := `
		UPDATE competition.categories SET
			code = coalesce($3, code),
			name = coalesce($4, name)
		WHERE arena_id = $1::text::bigint AND id = $2::text::bigint
	`
	err := r.store.ExecSQL(ctx, query, arenaID, id, code, name)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *categoryRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `DELETE FROM competition.categories WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

// ---------------- Criteria ----------------

type criteriaRepoImpl struct{ store *postgres.Store }

func NewCriteriaRepository(s *postgres.Store) contract.CriteriaRepository {
	return &criteriaRepoImpl{store: s}
}

func (r *criteriaRepoImpl) GetByID(ctx context.Context, arenaID, id string) (*model.ScoreCriteriaView, error) {
	query := `SELECT id, arena_id, criteria_name FROM judging.score_criteria WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	return postgres.QueryOne[model.ScoreCriteriaView](ctx, r.store, query, arenaID, id)
}

func (r *criteriaRepoImpl) List(ctx context.Context, arenaID string) ([]model.ScoreCriteriaView, error) {
	query := `SELECT id, arena_id, criteria_name FROM judging.score_criteria WHERE arena_id = $1::text::bigint ORDER BY criteria_name, id`
	return postgres.QueryMany[model.ScoreCriteriaView](ctx, r.store, query, arenaID)
}

func (r *criteriaRepoImpl) Create(ctx context.Context, arenaID, criteriaName string) (*model.ScoreCriteriaView, error) {
	query := `INSERT INTO judging.score_criteria(arena_id, criteria_name) VALUES($1::text::bigint, $2) RETURNING id`
	row, err := r.store.QueryRow(ctx, query, arenaID, criteriaName)
	if err != nil {
		return nil, err
	}
	var id string
	if err := row.Scan(&id); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *criteriaRepoImpl) Update(ctx context.Context, arenaID, id string, criteriaName string) (*model.ScoreCriteriaView, error) {
	query := `UPDATE judging.score_criteria SET criteria_name = $3 WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	err := r.store.ExecSQL(ctx, query, arenaID, id, criteriaName)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, arenaID, id)
}

func (r *criteriaRepoImpl) Delete(ctx context.Context, arenaID, id string) error {
	query := `DELETE FROM judging.score_criteria WHERE arena_id = $1::text::bigint AND id = $2::text::bigint`
	return r.store.ExecSQL(ctx, query, arenaID, id)
}

func (r *criteriaRepoImpl) LockCriteria(ctx context.Context, arenaID string) error {
	query := `UPDATE asset.arenas SET criteria_locked_at = coalesce(criteria_locked_at, CURRENT_TIMESTAMP) WHERE id = $1::text::bigint`
	return r.store.ExecSQL(ctx, query, arenaID)
}
