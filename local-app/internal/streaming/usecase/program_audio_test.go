package usecase

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kicau.local/edge/internal/streaming/model"
	"kicau.local/edge/internal/streaming/worker"
)

func TestProgramAudioBatchesPublishedCamerasAndResubscribes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	source := make(chan chan []byte, 2)
	batches := make(chan model.ProgramAudioBatch, 2)
	program := &ProgramAudio{
		Cameras: []model.ProgramAudioCamera{{ChannelID: "cam2", Name: "C2"}, {ChannelID: "cam1", Name: "C1"}},
		Subscribe: func() (<-chan []byte, func(), error) {
			queue := make(chan []byte, 8)
			source <- queue
			return queue, func() {}, nil
		},
		Send: func(ctx context.Context, batch model.ProgramAudioBatch) error {
			select {
			case batches <- batch:
			case <-ctx.Done():
			}
			return nil
		},
	}
	jobs := worker.ProgramWorker{}
	done := jobs.Start(func() { program.publish(ctx, "round-fixture", jobs) })
	defer func() {
		cancel()
		<-done
	}()
	next := func() chan []byte {
		t.Helper()
		select {
		case messages := <-source:
			return messages
		case <-time.After(3 * time.Second):
			t.Fatal("missing metric subscription")
			return nil
		}
	}
	first := next()
	close(first)
	messages := next()
	at := time.Now().Truncate(200 * time.Millisecond)
	for _, metric := range []model.Metric{
		{ChannelID: "arena-overview", At: at, PeakDBFS: -1},
		{ChannelID: "cam1", At: at, PeakDBFS: -9},
		{ChannelID: "cam1", At: at.Add(time.Millisecond), PeakDBFS: -6},
	} {
		payload, err := json.Marshal(metric)
		if err != nil {
			t.Fatal(err)
		}
		messages <- payload
	}
	select {
	case batch := <-batches:
		if batch.RunID != "round-fixture" || len(batch.Cameras) != 2 || batch.Cameras[0].ChannelID != "cam2" ||
			len(batch.Samples) != 1 || batch.Samples[0].ChannelID != "cam1" || batch.Samples[0].PeakDBFS != -6 {
			t.Fatalf("unexpected audio batch %+v", batch)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no audio batch published")
	}
}
