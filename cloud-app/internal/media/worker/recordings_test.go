package worker

import (
	"context"
	"errors"
	"testing"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
)

type purgeFixture struct {
	row    core.Record
	purged bool
}

func (f *purgeFixture) One(context.Context, string, ...any) (core.Record, error) {
	if f.purged {
		return nil, apperror.ErrNotFound
	}
	return f.row, nil
}

func (f *purgeFixture) Many(context.Context, string, ...any) ([]core.Record, error) {
	return nil, errors.New("unexpected query")
}

func (f *purgeFixture) Exec(_ context.Context, name string, _ ...any) error {
	if name != "RecordingPurged" {
		return errors.New("unexpected write")
	}
	f.purged = true
	return nil
}

func (f *purgeFixture) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type failingPreviewDelete struct {
	RecordingStorage
	keys map[string]bool
	fail bool
}

func (s *failingPreviewDelete) DeleteRecording(_ context.Context, key string) error {
	if s.fail && key == "recording-previews/1.mp4" {
		return apperror.ErrUnavailable
	}
	if !s.keys[key] {
		return apperror.ErrNotFound
	}
	delete(s.keys, key)
	return nil
}

func TestPurgeRetriesAfterPartialDeletion(t *testing.T) {
	const original, preview = "arenas/1/engines/1/1.mkv", "recording-previews/1.mp4"
	db := &purgeFixture{row: core.Record{"object_key": original, "preview_key": preview}}
	storage := &failingPreviewDelete{keys: map[string]bool{original: true, preview: true}, fail: true}
	worker := Recordings{DB: db, Storage: storage}
	if err := worker.purgeAsset(t.Context(), "1"); !errors.Is(err, apperror.ErrUnavailable) || db.purged || storage.keys[original] || !storage.keys[preview] {
		t.Fatalf("unexpected partial deletion: %v, purged=%t, keys=%v", err, db.purged, storage.keys)
	}
	storage.fail = false
	restarted := Recordings{DB: db, Storage: storage}
	if err := restarted.purgeAsset(t.Context(), "1"); err != nil || !db.purged || len(storage.keys) != 0 {
		t.Fatalf("retry did not finish purge: %v, purged=%t, keys=%v", err, db.purged, storage.keys)
	}
}
