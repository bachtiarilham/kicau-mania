package app

import (
	"context"
	"path/filepath"
	"slices"

	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/recording/model"
	"kicau.local/edge/internal/recording/repository"
)

func (m *Coordinator) cloudUnpairReady(ctx context.Context) ([]model.Recording, error) {
	round := m.roundClock.Current()
	if round != nil && (round.State == "PREPARING" || round.State == "RUNNING") {
		return nil, apperror.Public(apperror.ErrConflict, "Akhiri ronde sebelum melepas hubungan arena.")
	}
	m.mu.RLock()
	runtime := m.current
	m.mu.RUnlock()
	if runtime == nil {
		queue, err := repository.NewFiles(filepath.Join(m.base.DataDir, "queue"))
		if err != nil {
			return nil, err
		}
		records, err := queue.List(ctx)
		return slices.DeleteFunc(records, func(recording model.Recording) bool {
			return recording.Superseded || recording.State != "READY"
		}), err
	}
	if runtime.program.Status().Enabled {
		return nil, apperror.Public(apperror.ErrConflict, "Matikan Siaran web di layar operator sebelum melepas hubungan arena.")
	}
	session, err := runtime.container.Sessions.Current(ctx)
	if err != nil {
		return nil, err
	}
	if session != nil && !model.Terminal(session.State) {
		return nil, apperror.Public(apperror.ErrConflict, "Tunggu rekaman dan finalisasi selesai sebelum melepas hubungan arena.")
	}

	var pending []model.Recording
	for cursor := ""; ; {
		records, next, err := runtime.container.Saving.RecordingsFiltered(ctx, cursor, 100, "", "", "READY")
		if err != nil {
			return nil, err
		}
		pending = append(pending, records...)
		if next == "" {
			return pending, nil
		}
		cursor = next
	}
}
