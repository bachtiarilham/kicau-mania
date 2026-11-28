package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/competition/model"
)

const roundDurationMinutes = 10
const roundBreakMinutes = 20
const roundBlockMinutes = roundDurationMinutes + roundBreakMinutes
const eventDayMinutes = 24 * 60

func (u *CompetitionUsecase) CreateRoundBatch(ctx context.Context, arenaID, eventID string, input model.RoundBatchRequest) ([]model.RoundView, error) {
	if len(input.Rounds) < 1 || len(input.Rounds) > eventDayMinutes/roundBlockMinutes {
		return nil, apperror.Invalid("Jumlah ronde harus antara 1 dan 48")
	}
	if len(input.Staff.Field) > 4 || len(input.Staff.Monitor) > 4 {
		return nil, apperror.Invalid("Maksimal empat juri lapangan dan empat juri monitor")
	}
	for i, item := range input.Rounds {
		if strings.TrimSpace(item.Title) == "" {
			return nil, apperror.Invalid(fmt.Sprintf("Isi nama ronde pada baris %d", i+1))
		}
		if strings.TrimSpace(item.BirdSpeciesID) == "" {
			return nil, apperror.Invalid(fmt.Sprintf("Pilih jenis burung pada baris %d", i+1))
		}
	}

	var created []model.RoundView
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		if err := u.events.Lock(txCtx, arenaID, eventID); err != nil {
			return err
		}
		last, err := u.rounds.LastForEvent(txCtx, arenaID, eventID)
		if err != nil {
			return err
		}
		start, valid := clockMinutes(input.StartTime)
		if !valid {
			return apperror.Invalid("Isi jam mulai ronde pertama dalam format JJ:MM")
		}
		first := 1
		staff := input.Staff
		if last != nil {
			first = last.RoundNumber + 1
			staff = model.RoundBatchStaff{
				Coordinator: last.CoordinatorName, HeadJudge: last.HeadJudgeName,
				Field:   []*string{last.FieldJudge1, last.FieldJudge2, last.FieldJudge3, last.FieldJudge4},
				Monitor: []*string{last.MonitorJudge1, last.MonitorJudge2, last.MonitorJudge3, last.MonitorJudge4},
			}
			next := 0
			if lastStart, ok := optionalClockMinutes(last.StartTime); ok {
				next = lastStart + roundBlockMinutes
			}
			if lastEnd, ok := optionalClockMinutes(last.EndTime); ok {
				next = max(next, lastEnd+roundBreakMinutes)
			}
			if start < next {
				return apperror.Invalid("Jam mulai harus memberi jeda minimal 20 menit setelah ronde terakhir")
			}
		}
		if start+len(input.Rounds)*roundBlockMinutes > eventDayMinutes {
			return apperror.Invalid("Jadwal ronde dan istirahat harus selesai pada tanggal event")
		}

		var field, monitor [4]*string
		copy(field[:], staff.Field)
		copy(monitor[:], staff.Monitor)
		batch := make([]model.RoundView, 0, len(input.Rounds))
		for i, item := range input.Rounds {
			begin := formatClock(start + i*roundBlockMinutes)
			end := formatClock(start + i*roundBlockMinutes + roundDurationMinutes)
			row, err := u.CreateRound(txCtx, arenaID, &model.CreateRoundRequest{
				EventID: eventID, Title: strings.TrimSpace(item.Title), BirdSpeciesID: item.BirdSpeciesID, RoundNumber: first + i,
				StartTime: &begin, EndTime: &end, CoordinatorName: staff.Coordinator, HeadJudgeName: staff.HeadJudge,
				FieldJudge1: field[0], FieldJudge2: field[1], FieldJudge3: field[2], FieldJudge4: field[3],
				MonitorJudge1: monitor[0], MonitorJudge2: monitor[1], MonitorJudge3: monitor[2], MonitorJudge4: monitor[3],
			})
			if err != nil {
				return err
			}
			batch = append(batch, *row)
		}
		created = batch
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func clockMinutes(value string) (int, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if clock, err := time.Parse(layout, value); err == nil {
			return clock.Hour()*60 + clock.Minute(), true
		}
	}
	return 0, false
}

func optionalClockMinutes(value *string) (int, bool) {
	if value == nil {
		return 0, false
	}
	return clockMinutes(*value)
}

func formatClock(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}
