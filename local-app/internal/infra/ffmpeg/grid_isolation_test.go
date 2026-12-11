package ffmpeg

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"image/jpeg"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/streaming/model"
)

type testIngest struct {
	net.Listener
	mu      sync.Mutex
	offline bool
	conns   map[net.Conn]bool
}

func (p *testIngest) disconnect(offline bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.offline = offline
	if offline {
		for c := range p.conns {
			c.Close()
		}
	}
}

func proxyIngest(t *testing.T) *testIngest {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &testIngest{Listener: ln, conns: map[net.Conn]bool{}}
	t.Cleanup(func() { p.Close(); p.disconnect(true) })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			if p.offline {
				p.mu.Unlock()
				c.Close()
				continue
			}
			p.conns[c] = true
			p.mu.Unlock()
			go func() {
				defer func() { p.mu.Lock(); delete(p.conns, c); p.mu.Unlock(); c.Close() }()
				hub, err := net.DialTimeout("tcp", "127.0.0.1:8554", time.Second)
				if err != nil {
					return
				}
				defer hub.Close()
				go func() { io.Copy(hub, c); hub.Close() }()
				io.Copy(c, hub)
			}()
		}
	}()
	return p
}

func TestTwoCameraGridIsolation(t *testing.T) {
	if os.Getenv("KICAU_TEST_TWO_CAMERAS") != "1" {
		t.Skip("requires both local camera feeds")
	}
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "runtime", "mediamtx.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Paths map[string]struct{ Source string }
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	var sources []model.ProgramSource
	var hubSources []string
	var proxies []*testIngest
	for _, ip := range []string{"192.168.1.117", "192.168.1.118"} {
		id := ""
		for name, c := range cfg.Paths {
			u, e := url.Parse(c.Source)
			if e == nil && u.Hostname() == ip && u.Scheme == "rtsp" {
				if id != "" {
					t.Fatal("ambiguous camera")
				}
				id = name
			}
		}
		if id == "" {
			t.Fatalf("missing camera %s", ip)
		}
		p := proxyIngest(t)
		proxies = append(proxies, p)
		sources = append(sources, model.ProgramSource{CropX: 0.75, CropY: 0.75, PanX: float64(len(sources)*2 - 1), PanY: 0.5, URL: "rtsp://" + p.Addr().String() + "/" + url.PathEscape(id)})
		hubSources = append(hubSources, "rtsp://127.0.0.1:8554/"+url.PathEscape(id))
	}
	trace := filepath.Join(t.TempDir(), "isolation.jsonl")
	if dir := os.Getenv("KICAU_TEST_TRACE_DIR"); dir != "" {
		trace = filepath.Join(dir, "isolation-"+time.Now().Format("150405.000")+".jsonl")
	}
	stop, err := logger.OpenMediaTrace(trace)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	for i, source := range hubSources {
		frame, err := CalibrationFrame(ctx, filepath.Join(root, "bin", "ffmpeg.exe"), source)
		if err != nil {
			t.Fatalf("reference %d: %v", i, err)
		}
		image, err := jpeg.DecodeConfig(bytes.NewReader(frame))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("reference %d: %dx%d", i, image.Width, image.Height)
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	f := Restreamer{Binary: filepath.Join(root, "bin", "ffmpeg.exe"), GridAudioSource: sources[0].URL}
	go func() {
		done <- f.runGrid(ctx, sources, func() { close(ready) }, func(args []string) []string {
			args = publicOutput(args, os.DevNull, "23", "3M", "6M")
			return append(args[:slices.Index(args, "-tls_verify")], "-f", "flv", "-y", os.DevNull)
		})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("startup: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	time.Sleep(5 * time.Second)
	stress := os.Getenv("KICAU_TEST_CONCURRENT_FHD") == "1"
	var focusDone []chan error
	var activation time.Time
	if stress {
		activation = time.Now()
		for i, source := range hubSources {
			camera := sources[i]
			camera.URL = source
			args := focusOutput(focusInput(camera), os.DevNull)
			args = append(args[:slices.Index(args, "-tls_verify")], "-t", "22", "-f", "flv", "-y", os.DevNull)
			cmd := exec.CommandContext(ctx, f.Binary, args...)
			result := make(chan error, 1)
			focusDone = append(focusDone, result)
			go func() {
				var stats bytes.Buffer
				cmd.Stderr = &stats
				err := cmd.Run()
				if err == nil && !bytes.Contains(stats.Bytes(), []byte("progress=end")) {
					err = io.ErrUnexpectedEOF
				}
				result <- err
			}()
		}
		time.Sleep(3 * time.Second)
	}
	var cuts [2]time.Time
	for i, p := range proxies {
		cuts[i] = time.Now()
		t.Logf("cut slot=%d utc=%s", i, cuts[i].UTC().Format(time.RFC3339Nano))
		p.disconnect(true)
		time.Sleep(6 * time.Second)
		p.disconnect(false)
		time.Sleep(8 * time.Second)
	}
	for i, result := range focusDone {
		if err := <-result; err != nil {
			t.Errorf("focus %d: %v", i, err)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("grid did not exit")
	}
	stop()
	file, err := os.Open(trace)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	var started, stopped, drops int
	var writes, fallback, healthy, recovered, progress [2]int
	var unexpected [2]int
	var last time.Time
	var maxGap time.Duration
	for scanner.Scan() {
		var ev struct {
			At    time.Time
			Event string
			Lost  int
			Data  struct {
				Slot     int `json:"camera_slot"`
				Fallback bool
				Frame    int
			}
		}
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.Lost != 0 {
			t.Fatal("lost trace data")
		}
		switch ev.Event {
		case "encoder_start":
			started++
		case "encoder_stop":
			stopped++
		case "grid_drop_pending":
			drops++
		case "grid_write":
			if (ev.At.After(cuts[0]) || stress && ev.At.After(activation)) && !last.IsZero() {
				maxGap = max(maxGap, ev.At.Sub(last))
			}
			last = ev.At
		}
		for i, cut := range cuts {
			d := ev.At.Sub(cut)
			if d < 0 || d >= 14*time.Second {
				continue
			}
			if ev.Event == "grid_write" {
				writes[i]++
			}
			if ev.Event == "encoder_progress" && ev.Data.Frame > 0 {
				progress[i]++
			}
			if ev.Event == "tile_draw" && ev.Data.Fallback {
				if ev.Data.Slot != i {
					unexpected[i]++
					continue
				}
				fallback[i]++
			}
			if ev.Event == "tile_frame" {
				if ev.Data.Slot != i && d < 6*time.Second {
					healthy[i]++
				}
				if ev.Data.Slot == i && d > 6*time.Second {
					recovered[i]++
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("start=%d stop=%d writes=%v encoder_samples=%v fallback=%v healthy_frames=%v recovered_frames=%v max_gap=%v queue_drops=%d", started, stopped, writes, progress, fallback, healthy, recovered, maxGap, drops)
	if started != 1 || stopped != 1 || maxGap > 300*time.Millisecond {
		t.Error("grid interrupted")
	}
	for i := range cuts {
		if unexpected[i] > 0 {
			t.Errorf("healthy camera %d fell back %d times", 1-i, unexpected[i])
		}
		if writes[i] < 137 || progress[i] < 20 || fallback[i] == 0 || healthy[i] < 15 || recovered[i] < 5 {
			t.Errorf("isolation failed for slot %d", i)
		}
	}
}
