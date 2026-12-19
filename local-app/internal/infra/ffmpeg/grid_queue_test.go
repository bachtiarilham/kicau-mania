package ffmpeg

import (
	"context"
	"strings"
	"testing"
	"time"

	"kicau.local/edge/internal/streaming/model"
)

func TestFocusNormalizesEachNewInputWithoutRequiringAudio(t *testing.T) {
	args := strings.Join(focusInput(model.ProgramSource{URL: "rtsp://localhost/test"}), " ")
	for _, want := range []string{"-rtsp_transport udp", "-map 0:a:0?", "-vf setpts=PTS-STARTPTS,crop=", "-af asetpts=PTS-STARTPTS"} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %s", want)
		}
	}
}

func TestPublicStreamsShareKeyframeIntervalWithFocusSpecificProbe(t *testing.T) {
	focus := strings.Join(focusOutput(focusInput(model.ProgramSource{URL: "camera"}), "out"), " ")
	grid := strings.Join(publicOutput(input("camera"), "out", "23", "3M", "6M"), " ")
	if !strings.Contains(focus, "-analyzeduration 150000 -probesize 256000 -threads 2 -i camera") || !strings.Contains(focus, "n_forced*0.5)") {
		t.Fatal(focus)
	}
	if strings.Contains(grid, "probesize") || !strings.Contains(grid, "n_forced*0.5)") {
		t.Fatal(grid)
	}
}

func TestSRTPublicOutputUsesMPEGTS(t *testing.T) {
	target := "srt://127.0.0.1:8890?mode=caller"
	args := strings.Join(publicOutput(nil, target, "23", "5M", "2500k"), " ")
	if !strings.Contains(args, "-f mpegts "+target) || !strings.Contains(args, "-forced-idr 1") || strings.Contains(args, "-tls_verify") || strings.Contains(args, "-f flv") {
		t.Fatal("unexpected SRT output arguments")
	}
}

func TestPublicOutputWatchdogCancelsStalledEncoder(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	diagnostics := &progress{}
	diagnostics.lastFrameAt.Store(time.Now().Add(-5 * time.Second).UnixNano())
	watchPublicOutput(ctx, cancel, make(chan struct{}), diagnostics)
	if ctx.Err() != context.Canceled {
		t.Fatalf("stalled encoder was not cancelled: %v", ctx.Err())
	}
}

func TestReconnectingTileDiscardsPartialFrameOnly(t *testing.T) {
	newTile := func() *gridTile { return &gridTile{size: 3, pending: make([]byte, 0, 3), latest: make([]byte, 0, 3)} }
	left, right := newTile(), newTile()
	left.Write([]byte{1, 1, 1, 9, 9})
	right.Write([]byte{2, 2, 2})
	left.reset()
	frame := make([]byte, 6)
	draw := func(now time.Time) { left.draw(frame, 0, 0, 1, 1, now); right.draw(frame, 1, 0, 1, 1, now) }
	draw(time.Now())
	if frame[0] != 1 || frame[3] != 2 {
		t.Fatal("reconnect discarded last complete frame")
	}
	left.updated = time.Now().Add(-4 * time.Second)
	draw(time.Now())
	if frame[0] != 30 || frame[3] != 2 {
		t.Fatal("fallback leaked to healthy camera")
	}
	left.Write([]byte{3, 3, 3})
	draw(time.Now())
	if frame[0] != 3 || frame[2] != 3 || frame[3] != 2 {
		t.Fatal("partial frame crossed reconnect")
	}
}

func TestGridTilePlaysBufferedFramesInOrderAndBoundsLatency(t *testing.T) {
	tile := &gridTile{size: 3, pending: make([]byte, 0, 3), latest: make([]byte, 0, 3)}
	frame := make([]byte, 3)
	draw := func(want byte) {
		t.Helper()
		tile.draw(frame, 0, 0, 1, 1, time.Now())
		if frame[0] != want {
			t.Fatalf("displayed %d, want %d", frame[0], want)
		}
	}
	tile.Write([]byte{1, 1, 1})
	draw(1)
	tile.Write([]byte{2, 2, 2})
	draw(1)
	tile.Write([]byte{3, 3, 3, 4, 4, 4})
	draw(2)
	draw(3)
	draw(4)
	draw(4)
	for n := byte(5); n <= 10; n++ {
		tile.Write([]byte{n, n, n})
	}
	for n := byte(7); n <= 10; n++ {
		draw(n)
	}
}

func TestGridBackpressureKeepsLatestWithoutTouchingInFlightFrame(t *testing.T) {
	q := newGridQueue(8)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	first := q.buffer()
	first[0] = 1
	q.offer(gridFrame{pixels: first})
	held := <-q.pending
	done := make(chan int, 1)
	go func() {
		drops := 0
		for n := 2; n <= 200; n++ {
			b := q.buffer()
			b[0] = byte(n)
			if q.offer(gridFrame{pixels: b}) {
				drops++
			}
		}
		done <- drops
	}()
	select {
	case <-ctx.Done():
		t.Fatal("encoder blocked composition")
	case n := <-done:
		if n != 198 {
			t.Fatalf("dropped %d", n)
		}
	}
	if held.pixels[0] != 1 || (<-q.pending).pixels[0] != 200 {
		t.Fatal("in-flight or latest frame corrupted")
	}
}
