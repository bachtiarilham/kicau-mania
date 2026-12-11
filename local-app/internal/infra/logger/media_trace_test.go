package logger

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestCorrelatedEventsAndConcurrentShutdown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "edge.jsonl")
	closeTrace, err := OpenMediaTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTrace()
	ctx := WithMediaScope(context.Background(), MediaScope{Run: "session", Role: "grid", Slot: -1})
	TraceMedia(ctx, "grid_create", nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				TraceMedia(ctx, "sample", nil)
			}
		})
	}
	closeTrace()
	wg.Wait()
	if MediaTraceEnabled() {
		t.Fatal("trace still active")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	var first, grid mediaEvent
	if decoder.Decode(&first) != nil || decoder.Decode(&grid) != nil || first.Event != "edge_start" || grid.Event != "grid_create" || grid.Run != "session" || grid.At.IsZero() {
		t.Fatal("missing correlated mediaEvents")
	}
}
