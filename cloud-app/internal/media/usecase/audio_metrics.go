package usecase

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

type AudioMetricStore interface {
	Save(context.Context, string, model.AudioMetricBatch) error
	Available(context.Context, string, string) bool
	Read(context.Context, string, string, int64, int64) (model.AudioMetricHistory, error)
}

func (u *UseCase) SaveAudioMetrics(ctx context.Context, engine core.Record, token string, batch model.AudioMetricBatch) error {
	if err := validateAudioBatch(batch, time.Now().UnixMilli()); err != nil {
		return err
	}
	arena := text(engine, "arena_id")
	program, err := u.activeAudioRun(ctx, arena, batch.RunID)
	if err != nil {
		return err
	}
	if text(program, "engine_id") != text(engine, "id") || text(program, "pairing_hash") != hash(token) {
		return apperror.ErrForbidden
	}
	if u.AudioMetrics == nil {
		return apperror.ErrUnavailable
	}
	return u.AudioMetrics.Save(ctx, arena, batch)
}

func validateAudioBatch(batch model.AudioMetricBatch, now int64) error {
	if !programID.MatchString(batch.RunID) || len(batch.Cameras) == 0 || len(batch.Cameras) > model.AudioMetricMaxCameras ||
		batch.Samples == nil || len(batch.Samples) > model.AudioMetricMaxCameras*5 {
		return apperror.ErrInvalid
	}
	channels := make(map[string]bool, len(batch.Cameras))
	for _, camera := range batch.Cameras {
		if !liveID.MatchString(camera.ChannelID) || channels[camera.ChannelID] || !utf8.ValidString(camera.Name) ||
			len(camera.Name) > 120 || strings.TrimSpace(camera.Name) == "" || strings.ContainsFunc(camera.Name, unicode.IsControl) {
			return apperror.ErrInvalid
		}
		channels[camera.ChannelID] = true
	}
	for _, sample := range batch.Samples {
		if !channels[sample.ChannelID] || sample.AtMS < now-10_000 || sample.AtMS > now+2_000 ||
			!audioLevel(sample.PeakDBFS) || !audioLevel(sample.RMSDBFS) || sample.RMSDBFS > sample.PeakDBFS {
			return apperror.ErrInvalid
		}
	}
	return nil
}

func audioLevel(value float64) bool {
	return !math.IsNaN(value) && value >= -120 && value <= 0
}

func (u *UseCase) ReadAudioMetrics(ctx context.Context, arena, run string, from, to int64) (model.AudioMetricHistory, error) {
	if from <= 0 || to < from || to-from > 12_000 {
		return model.AudioMetricHistory{}, apperror.ErrInvalid
	}
	if _, err := u.activeAudioRun(ctx, arena, run); err != nil {
		return model.AudioMetricHistory{}, err
	}
	if u.AudioMetrics == nil {
		return model.AudioMetricHistory{}, apperror.ErrUnavailable
	}
	return u.AudioMetrics.Read(ctx, arena, run, from, to)
}

func (u *UseCase) activeAudioRun(ctx context.Context, arena, run string) (core.Record, error) {
	if !liveArenaID.MatchString(arena) || !programID.MatchString(run) {
		return nil, apperror.ErrInvalid
	}
	if _, err := strconv.ParseInt(arena, 10, 64); err != nil {
		return nil, apperror.ErrInvalid
	}
	program, err := u.DB.One(ctx, "LiveProgramGet", arena)
	if err != nil {
		return nil, err
	}
	if !core.Flag(program, "active") || text(program, "mode") != model.ProgramModeRound || text(program, "run_id") != run {
		return nil, apperror.ErrNotFound
	}
	return program, nil
}
