package logger

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type MediaScope struct {
	Arena    string `json:"arena,omitempty"`
	Run      string `json:"run,omitempty"`
	Pipeline int64  `json:"pipeline,omitempty"`
	Role     string `json:"role,omitempty"`
	Slot     int    `json:"slot"`
}
type mediaScopeKey struct{}
type mediaEvent struct {
	MediaScope
	At    time.Time      `json:"at"`
	Us    int64          `json:"elapsed_us"`
	Event string         `json:"event"`
	Lost  uint64         `json:"lost"`
	Data  map[string]any `json:"data,omitempty"`
}

var traceStart = time.Now()
var traceLost atomic.Uint64
var mediaEvents chan mediaEvent
var mediaMu sync.RWMutex

func OpenMediaTrace(path string) (func(), error) {
	if path == "" {
		return func() {}, nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	mediaMu.Lock()
	defer mediaMu.Unlock()
	if mediaEvents != nil {
		file.Close()
		return nil, os.ErrExist
	}
	queue := make(chan mediaEvent, 1024)
	mediaEvents = queue
	traceLost.Store(0)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer file.Close()
		out := json.NewEncoder(file)
		for e := range queue {
			if out.Encode(e) != nil {
				traceLost.Add(1)
			}
		}
	}()
	queue <- mediaEvent{At: time.Now().UTC(), Event: "edge_start", Data: map[string]any{"pid": os.Getpid()}}
	return sync.OnceFunc(func() { mediaMu.Lock(); mediaEvents = nil; close(queue); mediaMu.Unlock(); <-done }), nil
}
func MediaTraceEnabled() bool { mediaMu.RLock(); defer mediaMu.RUnlock(); return mediaEvents != nil }
func WithMediaScope(ctx context.Context, s MediaScope) context.Context {
	return context.WithValue(ctx, mediaScopeKey{}, s)
}
func TraceMedia(ctx context.Context, event string, data map[string]any) {
	mediaMu.RLock()
	defer mediaMu.RUnlock()
	if mediaEvents == nil {
		return
	}
	s, _ := ctx.Value(mediaScopeKey{}).(MediaScope)
	now := time.Now()
	select {
	case mediaEvents <- mediaEvent{s, now.UTC(), now.Sub(traceStart).Microseconds(), event, traceLost.Load(), data}:
	default:
		traceLost.Add(1)
	}
}
