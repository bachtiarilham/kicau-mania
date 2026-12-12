package ffmpeg

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/streaming/model"
)

func TestGridHLSPublisher(t *testing.T) {
	target := os.Getenv("KICAU_TEST_GRID_RTMP")
	if target == "" {
		t.Skip("requires isolated loopback MediaMTX")
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "rtmp" && u.Scheme != "rtmps") || u.Hostname() != "127.0.0.1" || u.User != nil {
		t.Fatal("test destination must be loopback RTMP or RTMPS")
	}
	ca := os.Getenv("KICAU_TEST_GRID_CA")
	if u.Scheme == "rtmps" && ca == "" {
		t.Fatal("KICAU_TEST_GRID_CA is required for loopback RTMPS")
	}
	source := labSource(t, "KICAU_TEST_GRID_SOURCE", "rtsp://127.0.0.1:8554/gantangan02")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Second)
	defer cancel()
	if stopFile := os.Getenv("KICAU_TEST_GRID_STOP"); stopFile != "" {
		go func() {
			tick := time.NewTicker(150 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if _, err := os.Stat(stopFile); err == nil {
						cancel()
						return
					}
				}
			}
		}()
	}
	if file := os.Getenv("KICAU_TEST_GRID_TRACE"); file != "" {
		stop, err := logger.OpenMediaTrace(file)
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
	}
	grid := Restreamer{Binary: filepath.Join("..", "..", "..", "bin", "ffmpeg.exe"), GridAudioSource: source}
	ready := make(chan struct{})
	err = grid.runGrid(ctx, []model.ProgramSource{{URL: source}}, func() { close(ready) }, func(args []string) []string {
		args = publicOutput(args, target, "23", "3M", "6M")
		i := slices.Index(args, "-tls_verify")
		if u.Scheme == "rtmps" {
			result := append(slices.Clone(args[:i]), "-ca_file", ca)
			return append(result, args[i:]...)
		}
		return append(args[:i], args[i+2:]...)
	})
	if ctx.Err() == nil {
		t.Fatalf("grid stopped before the test ended: %v", err)
	}
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatal("grid test timed out before the observer signaled completion")
	}
	if err != nil && err != context.Canceled {
		t.Fatal(err)
	}
	select {
	case <-ready:
	default:
		t.Fatal("grid never published a frame")
	}
}

func TestLabEncoderArguments(t *testing.T) {
	file := os.Getenv("KICAU_TEST_HLS_ARGS")
	if file == "" {
		t.Skip("requires an isolated HLS lab")
	}
	source := labSource(t, "KICAU_TEST_GRID_SOURCE", "rtsp://127.0.0.1:8554/gantangan02")
	overviewSource := labSource(t, "KICAU_TEST_OVERVIEW_SOURCE", "rtsp://127.0.0.1:8554/arena-overview")
	focus := focusOutput(focusInput(model.ProgramSource{URL: source}), "%TARGET%")
	overview := publicOutput(overviewInput(overviewSource), "%TARGET%", "22", "4M", "8M")
	reduced := slices.Clone(overview)
	for i, s := range reduced {
		if strings.HasPrefix(s, "setpts=PTS-STARTPTS,scale") {
			reduced[i] = strings.ReplaceAll(strings.ReplaceAll(s, "1920", "1280"), "1080", "720")
		}
	}
	args := map[string][]string{"focus": focus, "1080": overview, "720": reduced}
	for key, a := range args {
		i := slices.Index(a, "-tls_verify")
		args[key] = append(a[:i], a[i+2:]...)
	}
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func labSource(t *testing.T, key, fallback string) string {
	t.Helper()
	if source := os.Getenv(key); source != "" {
		u, err := url.Parse(source)
		if err != nil || u.Scheme != "rtsp" || u.Hostname() != "127.0.0.1" || u.User != nil {
			t.Fatalf("%s must be a loopback RTSP source", key)
		}
		return source
	}
	return fallback
}
