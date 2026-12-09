package worker

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/infra/logger"
)

type RecordingData interface {
	One(context.Context, string, ...any) (core.Record, error)
	Many(context.Context, string, ...any) ([]core.Record, error)
	Exec(context.Context, string, ...any) error
	Do(context.Context, func(context.Context) error) error
}

type RecordingStorage interface {
	DeleteRecording(context.Context, string) error
	EncodeRecordingPreview(context.Context, string, string) error
	PutRecordingPreview(context.Context, string, io.ReadSeeker, int64) error
}

type Recordings struct {
	DB           RecordingData
	Storage      RecordingStorage
	PurgeEnabled bool
}

func (w Recordings) Run(ctx context.Context) {
	var group sync.WaitGroup
	if w.PurgeEnabled {
		group.Go(func() { w.runPeriodic(ctx, time.Minute, w.purge) })
	}
	group.Go(func() { w.runPeriodic(ctx, 2*time.Second, w.preview) })
	group.Wait()
}

func (w Recordings) runPeriodic(ctx context.Context, interval time.Duration, run func(context.Context) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := run(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("recording worker failed", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w Recordings) purge(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	const batchSize = 100
	var expiry, id any
	for {
		rows, err := w.DB.Many(ctx, "RecordingPurgeBatch", expiry, id, batchSize)
		if err != nil {
			return err
		}
		for _, row := range rows {
			expiry, id = core.Text(row, "expires_at"), core.Text(row, "id")
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := w.purgeAsset(ctx, core.Text(row, "id")); err != nil {
				logger.Warn("could not purge recording", zap.Any("recording_id", id), zap.Error(err))
			}
		}
		if len(rows) < batchSize {
			break
		}
	}
	pending, err := w.DB.One(ctx, "RecordingPurgeDue")
	if err == nil {
		if count := core.Number(pending, "count"); count > 0 {
			logger.Warn("recordings still pending purge", zap.Int("count", count))
		}
	}
	return err
}

func (w Recordings) purgeAsset(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return w.DB.Do(ctx, func(ctx context.Context) error {
		row, err := w.DB.One(ctx, "RecordingPurgeLock", id)
		if errors.Is(err, apperror.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		key := core.Text(row, "object_key")
		preview := core.Text(row, "preview_key")
		if !strings.HasPrefix(key, "arenas/") || (preview != "" && preview != "recording-previews/"+id+".mp4") {
			return errors.New("unexpected recording object key")
		}
		for _, key := range []string{key, preview} {
			if key != "" {
				if err := w.Storage.DeleteRecording(ctx, key); err != nil && !errors.Is(err, apperror.ErrNotFound) {
					return err
				}
			}
		}
		return w.DB.Exec(ctx, "RecordingPurged", id)
	})
}

func (w Recordings) preview(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	claim, stopClaim := context.WithTimeout(ctx, 5*time.Second)
	row, err := w.DB.One(claim, "RecordingPreviewClaim")
	stopClaim()
	if errors.Is(err, apperror.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	id := core.Text(row, "id")
	expiry, err := time.Parse(time.RFC3339Nano, core.Text(row, "expires_at"))
	if err != nil {
		return err
	}
	conversionCtx, stopConversion := context.WithDeadline(ctx, expiry.Add(-30*time.Second))
	defer stopConversion()

	dir, err := os.MkdirTemp("", "kicau-recording-preview-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	destination := filepath.Join(dir, "preview.mp4")
	if err := w.Storage.EncodeRecordingPreview(conversionCtx, core.Text(row, "object_key"), destination); err != nil {
		logger.Warn("could not encode recording", zap.String("recording_id", id), zap.Error(err))
		return nil
	}
	file, err := os.Open(destination)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return errors.New("encoded recording is empty")
	}
	return w.DB.Do(conversionCtx, func(ctx context.Context) error {
		if _, err := w.DB.One(ctx, "RecordingPreviewLock", id); err != nil {
			return err
		}
		if err := w.Storage.PutRecordingPreview(ctx, core.Text(row, "preview_key"), file, info.Size()); err != nil {
			return err
		}
		return w.DB.Exec(ctx, "RecordingPreviewReady", id)
	})
}
