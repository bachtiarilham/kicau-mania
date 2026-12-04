package repository

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/media/model"
)

const audioHistoryTTL = time.Minute

type AudioMetrics struct{ Client *redis.Client }

func audioKey(arena, run string) string {
	return "km:live-audio:" + arena + ":" + run + ":"
}

func (s AudioMetrics) Save(ctx context.Context, arena string, batch model.AudioMetricBatch) error {
	if s.Client == nil {
		return apperror.ErrUnavailable
	}
	prefix := audioKey(arena, batch.RunID)
	cameras, err := json.Marshal(batch.Cameras)
	if err != nil {
		return err
	}
	buckets := make(map[int64]map[string]any)
	for _, sample := range batch.Samples {
		second := sample.AtMS / 1000
		fields := buckets[second]
		if fields == nil {
			fields = make(map[string]any)
			buckets[second] = fields
		}
		payload, err := json.Marshal(sample)
		if err != nil {
			return err
		}
		field := sample.ChannelID + ":" + strconv.FormatInt(sample.AtMS/model.AudioMetricIntervalMS, 10)
		fields[field] = payload
	}
	_, err = s.Client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, prefix+"cameras", cameras, audioHistoryTTL)
		for second, fields := range buckets {
			key := prefix + strconv.FormatInt(second, 10)
			pipe.HSet(ctx, key, fields)
			pipe.ExpireAt(ctx, key, time.Unix(second+1, 0).Add(audioHistoryTTL))
		}
		return nil
	})
	if err != nil {
		return apperror.ErrUnavailable
	}
	return nil
}

func (s AudioMetrics) Available(ctx context.Context, arena, run string) bool {
	return s.Client != nil && s.Client.WithTimeout(100*time.Millisecond).Exists(ctx, audioKey(arena, run)+"cameras").Val() == 1
}

func (s AudioMetrics) Read(ctx context.Context, arena, run string, from, to int64) (model.AudioMetricHistory, error) {
	out := model.AudioMetricHistory{RunID: run, Cameras: []model.AudioMetricSeries{}}
	if s.Client == nil {
		return out, apperror.ErrUnavailable
	}
	prefix := audioKey(arena, run)
	var roster *redis.StringCmd
	var buckets []*redis.MapStringStringCmd
	_, err := s.Client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		roster = pipe.Get(ctx, prefix+"cameras")
		for second := from / 1000; second <= to/1000; second++ {
			buckets = append(buckets, pipe.HGetAll(ctx, prefix+strconv.FormatInt(second, 10)))
		}
		return nil
	})
	if err != nil && !errors.Is(err, redis.Nil) {
		return out, apperror.ErrUnavailable
	}
	if errors.Is(roster.Err(), redis.Nil) {
		return out, nil
	}
	var cameras []model.AudioMetricCamera
	if roster.Err() != nil || json.Unmarshal([]byte(roster.Val()), &cameras) != nil {
		return out, apperror.ErrUnavailable
	}
	index := make(map[string]int, len(cameras))
	for _, camera := range cameras {
		index[camera.ChannelID] = len(out.Cameras)
		out.Cameras = append(out.Cameras, model.AudioMetricSeries{AudioMetricCamera: camera, Samples: []model.AudioMetricPoint{}})
	}
	for _, bucket := range buckets {
		if bucket.Err() != nil {
			return out, apperror.ErrUnavailable
		}
		for _, payload := range bucket.Val() {
			var sample model.AudioMetricSample
			if json.Unmarshal([]byte(payload), &sample) != nil {
				return out, apperror.ErrUnavailable
			}
			if i, ok := index[sample.ChannelID]; ok && from <= sample.AtMS && sample.AtMS <= to {
				out.Cameras[i].Samples = append(out.Cameras[i].Samples, sample.AudioMetricPoint)
			}
		}
	}
	for i := range out.Cameras {
		slices.SortFunc(out.Cameras[i].Samples, func(a, b model.AudioMetricPoint) int {
			return int(a.AtMS - b.AtMS)
		})
	}
	return out, nil
}
