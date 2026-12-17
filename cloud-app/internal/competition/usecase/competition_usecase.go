package usecase

import (
	"context"
	"slices"
	"strings"

	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/competition/contract"
	"kicau.cloud/control/internal/competition/model"
	core "kicau.cloud/control/internal/core/model"
)

type CompetitionUsecase struct {
	tx      contract.TransactionManager
	events  contract.EventRepository
	rounds  contract.RoundRepository
	regs    contract.RegistrationRepository
	judging contract.JudgingRepository
	proofs  contract.RegistrationProofStorage
}

func NewCompetitionUsecase(
	tx contract.TransactionManager,
	events contract.EventRepository,
	rounds contract.RoundRepository,
	regs contract.RegistrationRepository,
	judging contract.JudgingRepository,
	proofs contract.RegistrationProofStorage,
) *CompetitionUsecase {
	return &CompetitionUsecase{
		tx:      tx,
		events:  events,
		rounds:  rounds,
		regs:    regs,
		judging: judging,
		proofs:  proofs,
	}
}

// ---------------- Events ----------------

func (u *CompetitionUsecase) GetEvent(ctx context.Context, arenaID, id string) (*model.EventView, error) {
	return u.events.GetByID(ctx, arenaID, id)
}

func (u *CompetitionUsecase) ListEvents(ctx context.Context, arenaID string, cursor *string, limit int) ([]model.EventView, error) {
	if limit < 1 || limit > 100 {
		limit = 25
	}
	return u.events.List(ctx, arenaID, cursor, limit+1)
}

func (u *CompetitionUsecase) ListPublicEvents(ctx context.Context, arenaID, cursor string, limit int) ([]model.PublicEvent, error) {
	if (arenaID != "" && !core.NumericID(arenaID)) || (cursor != "" && !core.NumericID(cursor)) || limit < 1 || limit > 100 {
		return nil, apperror.ErrInvalid
	}
	return u.events.ListPublic(ctx, arenaID, cursor, []string{"SCHEDULED", "ACTIVE"}, limit+1)
}

func (u *CompetitionUsecase) CreateEvent(ctx context.Context, arenaID string, req *model.CreateEventRequest) (*model.EventView, error) {
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.EventDate) == "" {
		return nil, apperror.Invalid("Judul dan tanggal event wajib diisi")
	}
	if req.Status == "" {
		req.Status = "SCHEDULED"
	}
	if err := validateEventHours(req); err != nil {
		return nil, err
	}
	if err := u.validateHeadJudge(ctx, req.HeadJudgeID); err != nil {
		return nil, err
	}
	return u.events.Create(ctx, arenaID, req)
}

func (u *CompetitionUsecase) UpdateEvent(ctx context.Context, arenaID, id string, req *model.CreateEventRequest) (*model.EventView, error) {
	if err := validateEventHours(req); err != nil {
		return nil, err
	}
	if req.HeadJudgeID != "" {
		if err := u.validateHeadJudge(ctx, req.HeadJudgeID); err != nil {
			return nil, err
		}
	}
	return u.events.Update(ctx, arenaID, id, req)
}

func (u *CompetitionUsecase) validateHeadJudge(ctx context.Context, id string) error {
	if !core.NumericID(id) {
		return apperror.Invalid("Pilih ketua dewan juri terlebih dahulu")
	}
	eligible, err := u.events.IsActiveHeadJudge(ctx, id)
	if err != nil {
		return err
	}
	if !eligible {
		return apperror.Invalid("Pilih akun ketua dewan juri yang aktif")
	}
	return nil
}

func validateEventHours(req *model.CreateEventRequest) error {
	start, end := req.EventTimeStart, req.EventTimeEnd
	if start.Present != end.Present || (start.Value == nil) != (end.Value == nil) {
		return apperror.Invalid("Isi jam mulai dan jam selesai event secara lengkap")
	}
	if start.Value == nil {
		return nil
	}
	from, fromOK := clockMinutes(*start.Value)
	until, untilOK := clockMinutes(*end.Value)
	if len(*start.Value) != 5 || len(*end.Value) != 5 || !fromOK || !untilOK || until < from {
		return apperror.Invalid("Jam event harus berformat JJ:MM dan jam selesai tidak boleh sebelum jam mulai")
	}
	return nil
}

func (u *CompetitionUsecase) DeleteEvent(ctx context.Context, arenaID, id string) error {
	return u.events.Delete(ctx, arenaID, id)
}

// ---------------- Rounds ----------------

func (u *CompetitionUsecase) GetRound(ctx context.Context, arenaID, id string) (*model.RoundView, error) {
	return u.rounds.GetByID(ctx, arenaID, id)
}

func (u *CompetitionUsecase) ListRounds(ctx context.Context, arenaID string, eventID, cursor *string, limit int) ([]model.RoundWithParticipants, error) {
	rows, err := u.rounds.List(ctx, arenaID, eventID, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	ids := make([]string, min(limit, len(rows)))
	for i := range ids {
		ids[i] = rows[i].ID
	}
	byRound, err := u.publicParticipants(ctx, arenaID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]model.RoundWithParticipants, 0, len(rows))
	for _, row := range rows {
		out = append(out, model.RoundWithParticipants{RoundView: row, Participants: participantsForRound(byRound, row.ID)})
	}
	return out, nil
}

func (u *CompetitionUsecase) ListPublicRounds(ctx context.Context, arenaID string, eventID, cursor *string, limit int) ([]model.PublicRound, error) {
	rows, err := u.rounds.ListPublic(ctx, arenaID, eventID, cursor, limit+1)
	if err != nil {
		return nil, err
	}
	ids := make([]string, min(limit, len(rows)))
	for i := range ids {
		ids[i] = rows[i].ID
	}
	byRound, err := u.publicParticipants(ctx, arenaID, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Participants = participantsForRound(byRound, rows[i].ID)
	}
	return rows, nil
}

func (u *CompetitionUsecase) publicParticipants(ctx context.Context, arenaID string, ids []string) (map[string][]model.PublicRoundParticipant, error) {
	byRound := make(map[string][]model.PublicRoundParticipant, len(ids))
	if len(ids) == 0 {
		return byRound, nil
	}
	rows, err := u.rounds.ListPublicParticipants(ctx, arenaID, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		byRound[row.RoundID] = append(byRound[row.RoundID], row)
	}
	return byRound, nil
}

func participantsForRound(byRound map[string][]model.PublicRoundParticipant, id string) []model.PublicRoundParticipant {
	if rows := byRound[id]; rows != nil {
		return rows
	}
	return []model.PublicRoundParticipant{}
}

func (u *CompetitionUsecase) CreateRound(ctx context.Context, arenaID string, req *model.CreateRoundRequest) (*model.RoundView, error) {
	switch {
	case strings.TrimSpace(req.Title) == "":
		return nil, apperror.Invalid("Nama ronde wajib diisi")
	case strings.TrimSpace(req.EventID) == "":
		return nil, apperror.Invalid("Pilih event untuk ronde ini")
	case strings.TrimSpace(req.BirdSpeciesID) == "":
		return nil, apperror.Invalid("Pilih jenis burung untuk ronde ini")
	case req.RoundNumber < 1:
		return nil, apperror.Invalid("Nomor ronde harus minimal 1")
	}
	if err := validateRoundJudges(requestJudgeNames(req)); err != nil {
		return nil, err
	}
	return u.rounds.Create(ctx, arenaID, req)
}

func (u *CompetitionUsecase) UpdateRound(ctx context.Context, arenaID, id string, req *model.CreateRoundRequest) (*model.RoundView, error) {
	names := requestJudgeNames(req)
	if !slices.ContainsFunc(names, func(name *string) bool { return name != nil }) {
		return u.rounds.Update(ctx, arenaID, id, req)
	}
	var updated *model.RoundView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		if _, err := u.rounds.Lock(txCtx, arenaID, id); err != nil {
			return err
		}
		current, err := u.rounds.GetByID(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		previous := [...]*string{current.HeadJudgeName, current.FieldJudge1, current.FieldJudge2, current.FieldJudge3,
			current.FieldJudge4, current.MonitorJudge1, current.MonitorJudge2, current.MonitorJudge3, current.MonitorJudge4}
		for i, name := range names {
			if name == nil {
				names[i] = previous[i]
			}
		}
		if err := validateRoundJudges(names); err != nil {
			return err
		}
		updated, err = u.rounds.Update(txCtx, arenaID, id, req)
		return err
	})
	return updated, err
}

func requestJudgeNames(req *model.CreateRoundRequest) []*string {
	return []*string{req.HeadJudgeName, req.FieldJudge1, req.FieldJudge2, req.FieldJudge3, req.FieldJudge4,
		req.MonitorJudge1, req.MonitorJudge2, req.MonitorJudge3, req.MonitorJudge4}
}

func validateRoundJudges(names []*string) error {
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if name == nil {
			continue
		}
		key := strings.ToLower(strings.Join(strings.Fields(*name), " "))
		if key == "" {
			continue
		}
		if seen[key] {
			return apperror.Invalid("Juri yang sama hanya boleh dipilih sekali per ronde")
		}
		seen[key] = true
	}
	return nil
}

func (u *CompetitionUsecase) DeleteRound(ctx context.Context, arenaID, id string) error {
	return u.rounds.Delete(ctx, arenaID, id)
}

func (u *CompetitionUsecase) RoundAction(ctx context.Context, arenaID, id, action, expectedStatus string) (*model.RoundView, error) {
	newStatus := ""
	switch action {
	case "start":
		newStatus = "RUNNING"
	case "begin-judging":
		newStatus = "JUDGING"
	case "close":
		newStatus = "CLOSED"
	case "cancel":
		newStatus = "CANCELLED"
	default:
		return nil, apperror.Invalid("Aksi ronde tidak valid")
	}

	var updated *model.RoundView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		r, err := u.rounds.Lock(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		if expectedStatus != "" && r.Status != expectedStatus {
			return apperror.ErrConflict
		}
		res, err := u.rounds.SetStatus(txCtx, arenaID, id, r.Status, newStatus)
		if err != nil {
			return err
		}
		updated = res
		return nil
	})
	return updated, err
}

// ---------------- Registrations ----------------

func (u *CompetitionUsecase) DeleteRegistration(ctx context.Context, arenaID, id string) error {
	return u.regs.Delete(ctx, arenaID, id)
}

func (u *CompetitionUsecase) GetRegistration(ctx context.Context, arenaID, id string) (*model.RegistrationView, error) {
	return u.regs.GetByID(ctx, arenaID, id)
}

func (u *CompetitionUsecase) ListRegistrations(ctx context.Context, arenaID string, eventID, roundID, cursor *string, limit int) ([]model.RegistrationView, error) {
	if limit < 1 || limit > 100 {
		limit = 25
	}
	return u.regs.List(ctx, arenaID, eventID, roundID, cursor, limit+1)
}

func (u *CompetitionUsecase) CreateRegistration(ctx context.Context, arenaID string, req *model.CreateRegistrationRequest) (*model.RegistrationView, error) {
	var created *model.RegistrationView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		if err := u.validateRegistrationBird(txCtx, arenaID, req); err != nil {
			return err
		}
		var err error
		created, err = u.regs.Create(txCtx, arenaID, req)
		return err
	})
	return created, err
}

func (u *CompetitionUsecase) validateRegistrationBird(ctx context.Context, arenaID string, req *model.CreateRegistrationRequest) error {
	if req.UserID == "" || req.RoundID == "" || req.BirdID == "" {
		return apperror.Invalid("Data pendaftaran tidak lengkap")
	}
	bird, err := u.regs.LockRegistrationBird(ctx, arenaID, req.RoundID, req.BirdID)
	if err != nil {
		return err
	}
	if bird.OwnerID != req.UserID {
		return apperror.Invalid("Burung bukan milik peserta yang dipilih")
	}
	if bird.BirdSpeciesID != bird.RoundSpeciesID {
		return apperror.Invalid("Spesies burung harus sesuai dengan ronde")
	}
	return nil
}

func (u *CompetitionUsecase) UpdateRegistration(ctx context.Context, arenaID, id string, req *model.CreateRegistrationRequest) (*model.RegistrationView, error) {
	var updated *model.RegistrationView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		reg, err := u.regs.Lock(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		if paymentOpen(reg.Status) {
			if err := u.validateRegistrationBird(txCtx, arenaID, req); err != nil {
				return err
			}
			updated, err = u.regs.Update(txCtx, arenaID, id, req)
			return err
		}
		if reg.Status == model.RegistrationConfirmed && reg.GantanganID == nil && req.GantanganID != nil && strings.TrimSpace(*req.GantanganID) != "" {
			updated, err = u.regs.AssignGantangan(txCtx, arenaID, id, strings.TrimSpace(*req.GantanganID))
			return err
		}
		return apperror.ErrConflict
	})
	return updated, err
}

func paymentOpen(status string) bool {
	return status == model.RegistrationPendingPayment || status == model.RegistrationPaymentRejected
}

func (u *CompetitionUsecase) TicketAction(ctx context.Context, arenaID, id, action, reason string) (*model.RegistrationView, error) {
	if action == "disqualify" && strings.TrimSpace(reason) == "" {
		return nil, apperror.Invalid("Alasan diskualifikasi wajib diisi")
	}
	var updated *model.RegistrationView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		reg, err := u.regs.Lock(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		switch action {
		case "verify":
			if !paymentOpen(reg.Status) {
				return apperror.ErrConflict
			}
			if reg.PaymentMethod != nil && *reg.PaymentMethod == "TRANSFER" && !reg.HasPaymentProof {
				return apperror.Public(apperror.ErrConflict, "Bukti pembayaran transfer wajib diunggah")
			}
			updated, err = u.regs.VerifyPayment(txCtx, arenaID, id)
		case "reject":
			if reg.Status != model.RegistrationPendingPayment {
				return apperror.ErrConflict
			}
			updated, err = u.regs.RejectPayment(txCtx, arenaID, id)
		case "cancel":
			if reg.Status == model.RegistrationCancelled {
				return apperror.ErrConflict
			}
			updated, err = u.regs.Cancel(txCtx, arenaID, id)
		case "disqualify":
			if reg.Status != model.RegistrationConfirmed {
				return apperror.ErrConflict
			}
			updated, err = u.regs.Disqualify(txCtx, arenaID, id, reason)
		case "requalify":
			if reg.Status != model.RegistrationDisqualified {
				return apperror.ErrConflict
			}
			updated, err = u.regs.Requalify(txCtx, arenaID, id)
		default:
			return apperror.Invalid("Aksi tiket tidak valid")
		}
		return err
	})
	return updated, err
}

func (u *CompetitionUsecase) RoundParticipants(ctx context.Context, arenaID, roundID string) ([]model.RegistrationView, error) {
	return u.regs.RoundParticipants(ctx, arenaID, roundID)
}

// ---------------- Judging ----------------

func (u *CompetitionUsecase) RoundJudges(ctx context.Context, arenaID, roundID string) ([]model.RoundJudgeView, error) {
	return u.judging.RoundJudges(ctx, arenaID, roundID)
}

func (u *CompetitionUsecase) AssignJudge(ctx context.Context, arenaID, roundID, judgeUserID string, remove bool) error {
	if remove {
		return u.judging.RemoveJudge(ctx, arenaID, roundID, judgeUserID)
	}
	return u.judging.AssignJudge(ctx, arenaID, roundID, judgeUserID)
}

func (u *CompetitionUsecase) SaveScores(ctx context.Context, arenaID, roundID, registrationID, judgeUserID string, scores []model.ScoreItemRequest) error {
	return u.tx.Do(ctx, func(txCtx context.Context) error {
		reg, err := u.regs.Lock(txCtx, arenaID, registrationID)
		if err != nil {
			return err
		}
		if reg.RoundID != roundID {
			return apperror.ErrNotFound
		}
		if reg.Status != model.RegistrationConfirmed {
			return apperror.ErrConflict
		}
		for _, s := range scores {
			if err := u.judging.SaveScore(txCtx, arenaID, roundID, registrationID, judgeUserID, s.CriteriaID, s.ScoreValue); err != nil {
				return err
			}
		}
		return nil
	})
}

func (u *CompetitionUsecase) ReadScores(ctx context.Context, arenaID, roundID, registrationID string) ([]model.ScoreView, error) {
	return u.judging.ReadScores(ctx, arenaID, roundID, registrationID)
}

func (u *CompetitionUsecase) RoundRecap(ctx context.Context, arenaID, roundID string) ([]model.ScoreSummaryView, error) {
	return u.judging.RoundRecap(ctx, arenaID, roundID)
}
