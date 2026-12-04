package usecase

import (
	"context"
	"encoding/json"
	"time"

	"kicau.local/edge/internal/streaming/model"
)

type ProgramAudio struct {
	Cameras   []model.ProgramAudioCamera
	Subscribe func() (<-chan []byte, func(), error)
	Send      func(context.Context, model.ProgramAudioBatch) error
}

func (a *ProgramAudio) publish(ctx context.Context, run string, worker ProgramWorker) {
	messages, unsubscribe, err := a.Subscribe()
	if err != nil {
		return
	}
	defer func() { unsubscribe() }()
	cameras := make(map[string]bool, len(a.Cameras))
	for _, camera := range a.Cameras {
		cameras[camera.ChannelID] = true
	}
	batches := make(chan model.ProgramAudioBatch)
	done := worker.Start(func() {
		for batch := range batches {
			send, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
			_ = a.Send(send, batch)
			cancel()
		}
	})
	defer func() {
		close(batches)
		<-done
	}()

	const step = int64(200)
	type bucket struct {
		channel string
		at      int64
	}
	pending := make(map[bucket]model.ProgramAudioSample)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				unsubscribe()
				clear(pending)
				next, cancel, err := a.Subscribe()
				if err != nil {
					return
				}
				messages, unsubscribe = next, cancel
				continue
			}
			var sample model.Metric
			if json.Unmarshal(message, &sample) != nil || !cameras[sample.ChannelID] {
				continue
			}
			at := sample.At.UnixMilli()
			now := time.Now().UnixMilli()
			if at < now-2000 || at > now+200 {
				continue
			}
			key := bucket{sample.ChannelID, at / step * step}
			if last, ok := pending[key]; !ok || last.AtMS < at {
				pending[key] = model.ProgramAudioSample{
					ChannelID: sample.ChannelID, AtMS: at, PeakDBFS: sample.PeakDBFS, RMSDBFS: sample.RMSDBFS,
				}
			}
		case now := <-ticker.C:
			end := now.UnixMilli() / step * step
			samples := make([]model.ProgramAudioSample, 0, len(pending))
			for key, sample := range pending {
				if key.at >= end {
					continue
				}
				delete(pending, key)
				if key.at >= end-1000 {
					samples = append(samples, sample)
				}
			}
			select {
			case batches <- model.ProgramAudioBatch{RunID: run, Cameras: a.Cameras, Samples: samples}:
			default:
			}
		}
	}
}
