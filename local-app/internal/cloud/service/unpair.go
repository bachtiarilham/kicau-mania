package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/recording/model"
)

func (b *Bridge) Unpair(ctx context.Context, engineID string, pending []model.Recording) error {
	if !safeID.MatchString(engineID) {
		return apperror.ErrInvalid
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	var pairing Pairing
	if err := b.load("pairing.bin", &pairing, true); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if pairing.EngineID != engineID {
		return apperror.Public(apperror.ErrConflict, "Hubungan arena sudah berubah. Muat ulang pengaturan.")
	}
	if len(b.active) > 0 {
		return apperror.Public(apperror.ErrConflict, "Tunggu unggahan rekaman selesai sebelum melepas hubungan.")
	}
	for _, recording := range pending {
		if !safeID.MatchString(recording.RoundID) || !safeID.MatchString(recording.ID) {
			return apperror.ErrInvalid
		}
		var mapping Ingestion
		if err := b.load("session-"+recording.RoundID+".json", &mapping, false); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if mapping.EngineID != engineID || !slices.ContainsFunc(mapping.Mappings, func(item Mapping) bool {
			return item.ChannelID == recording.ChannelID
		}) {
			continue
		}
		var progress Progress
		_ = b.load("upload-"+recording.ID+".json", &progress, false)
		if progress.State != "UPLOADED" {
			return apperror.Public(apperror.ErrConflict, "Selesaikan unggahan rekaman arena ini sebelum melepas hubungan.")
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := b.call(ctx, pairing, "DELETE", "/engine-pairing", nil, nil); err != nil {
		return apperror.Public(err, "Cloud belum bisa mencabut akses. Coba lepas hubungan lagi.")
	}
	return os.Remove(filepath.Join(b.dir, "pairing.bin"))
}
