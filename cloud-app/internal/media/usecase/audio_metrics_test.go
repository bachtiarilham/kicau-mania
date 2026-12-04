package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
	"kicau.cloud/control/internal/media/usecase"
)

type audioMetricsFixture struct {
	usecase.AudioMetricStore
	writes int
}

func (s *audioMetricsFixture) Save(context.Context, string, model.AudioMetricBatch) error {
	s.writes++
	return nil
}

func TestAudioMetricsRequireCurrentRunAndOwningPairing(t *testing.T) {
	const run = "0123456789abcdef0123456789abcdef"
	const token = "paired-test-engine"
	digest := sha256.Sum256([]byte(token))
	row := core.Record{
		"active": true, "mode": "ROUND", "run_id": run, "engine_id": "7", "pairing_hash": hex.EncodeToString(digest[:]),
	}
	db := &mockData{oneFn: func(_ context.Context, query string, args ...any) (core.Record, error) {
		if query != "LiveProgramGet" || args[0] != "2" {
			t.Fatalf("unexpected program lookup: %s %v", query, args)
		}
		return row, nil
	}}
	fixture := &audioMetricsFixture{}
	u := usecase.UseCase{DB: db, AudioMetrics: fixture}
	at := time.Now().UnixMilli()
	engine := core.Record{"id": "7", "arena_id": "2"}
	batch := model.AudioMetricBatch{
		RunID: run, Cameras: []model.AudioMetricCamera{{ChannelID: "a", Name: "A"}, {ChannelID: "b", Name: "B"}},
		Samples: []model.AudioMetricSample{
			{ChannelID: "a", AudioMetricPoint: model.AudioMetricPoint{AtMS: at, PeakDBFS: -10, RMSDBFS: -15}},
		},
	}
	if err := u.SaveAudioMetrics(t.Context(), engine, token, batch); err != nil || fixture.writes != 1 {
		t.Fatalf("owner write = %v, writes = %d", err, fixture.writes)
	}
	if err := u.SaveAudioMetrics(t.Context(), engine, "different-pairing", batch); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("wrong pair = %v", err)
	}
	row["mode"] = "ADS"
	if err := u.SaveAudioMetrics(t.Context(), engine, token, batch); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("write outside ROUND = %v", err)
	}
	if _, err := u.ReadAudioMetrics(t.Context(), "2", run, at-2000, at); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("read outside ROUND = %v", err)
	}
	row["mode"], row["run_id"] = "ROUND", "ffffffffffffffffffffffffffffffff"
	if _, err := u.ReadAudioMetrics(t.Context(), "2", run, at-2000, at); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("read old run = %v", err)
	}
	if _, err := u.ReadAudioMetrics(t.Context(), "2", run, at-12001, at); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatalf("read oversized time range = %v", err)
	}
	if fixture.writes != 1 {
		t.Fatal("rejected samples reached storage")
	}
}
