package ffmpeg

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/infra/runtime/subprocess"
	"kicau.local/edge/internal/streaming/model"
)

const (
	gridWidth  = 1280
	gridHeight = 720
	gridRate   = 10
)

type gridLayout struct {
	columns, rows int
	width, height int
}

type gridFrame struct {
	pixels                []byte
	tick, begin, composed time.Time
}

type gridQueue struct {
	free    chan []byte
	pending chan gridFrame
}

func newGridQueue(size int) *gridQueue {
	q := &gridQueue{free: make(chan []byte, 3), pending: make(chan gridFrame, 1)}
	for range cap(q.free) {
		q.free <- make([]byte, size)
	}
	return q
}

func (q *gridQueue) buffer() []byte { return <-q.free }

func (q *gridQueue) offer(frame gridFrame) bool {
	select {
	case q.pending <- frame:
		return false
	default:
	}
	select {
	case old := <-q.pending:
		q.free <- old.pixels
		q.pending <- frame
		return true
	case q.pending <- frame:
		return false
	}
}

func layoutGrid(count int) gridLayout {
	columns := min(count, int(math.Ceil(math.Sqrt(float64(count)*1.5))))
	rows := (count + columns - 1) / columns
	width := gridWidth / columns / 2 * 2
	height := min(gridHeight/rows, width*9/16) / 2 * 2
	return gridLayout{columns: columns, rows: rows, width: width, height: height}
}

func (g gridLayout) position(index int) (int, int) {
	row, column := index/g.columns, index%g.columns
	return column*gridWidth/g.columns + (gridWidth/g.columns-g.width)/2,
		row*gridHeight/g.rows + (gridHeight/g.rows-g.height)/2
}

func ProgramTiles(cameras []model.ProgramAudioCamera, numbers []int) []model.ProgramTile {
	if len(cameras) == 0 || len(cameras) > 24 {
		return nil
	}
	layout := layoutGrid(len(cameras))
	tiles := make([]model.ProgramTile, len(cameras))
	for i, camera := range cameras {
		x, y := layout.position(i)
		number := 0
		if i < len(numbers) {
			number = numbers[i]
		}
		tiles[i] = model.ProgramTile{
			Name: camera.Name, Number: number, Focus: true, X: float64(x) / gridWidth, Y: float64(y) / gridHeight,
			Width: float64(layout.width) / gridWidth, Height: float64(layout.height) / gridHeight,
		}
	}
	return tiles
}

type gridTile struct {
	trace           context.Context
	slot            int
	mu              sync.Mutex
	pending, latest []byte
	size            int
	updated         time.Time
}

func (t *gridTile) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	size := len(data)
	for len(data) > 0 {
		n := min(len(data), cap(t.pending)-len(t.pending))
		t.pending = append(t.pending, data[:n]...)
		data = data[n:]
		if len(t.pending) == cap(t.pending) {
			t.pending, t.latest = t.latest[:0], t.pending
			t.updated = time.Now()
			if t.trace != nil {
				logger.TraceMedia(t.trace, "tile_frame", map[string]any{"camera_slot": t.slot})
			}
		}
	}
	return size, nil
}

func (t *gridTile) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = t.pending[:0]
}

func (t *gridTile) draw(frame []byte, x, y, w, h int, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	available := len(t.latest) == t.size && now.Sub(t.updated) < 3*time.Second
	if t.trace != nil {
		logger.TraceMedia(t.trace, "tile_draw", map[string]any{"camera_slot": t.slot, "fallback": !available, "last_frame": t.updated.UTC()})
	}
	for row := range h {
		offset := ((y+row)*gridWidth + x) * 3
		dst := frame[offset : offset+w*3]
		if available {
			copy(dst, t.latest[row*w*3:(row+1)*w*3])
		} else {
			for i := range dst {
				dst[i] = 30
			}
		}
	}
}

func (f Restreamer) PublishGrid(ctx context.Context, sources []string, target string, ready func()) error {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "rtmps" || u.Hostname() == "" || u.User != nil || len(sources) == 0 || len(sources) > 24 {
		return errors.New("invalid public grid")
	}
	return f.runGrid(ctx, sources, ready, func(args []string) []string {
		return publicOutput(args, target, "23", "3M", "6M")
	})
}

func (f Restreamer) runGrid(ctx context.Context, sources []string, ready func(), output func([]string) []string) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()

	g := layoutGrid(len(sources))
	width, height := strconv.Itoa(g.width), strconv.Itoa(g.height)
	filter := "fps=6,scale=" + width + ":" + height + ":force_original_aspect_ratio=decrease,pad=" + width + ":" + height + ":(ow-iw)/2:(oh-ih)/2"
	tiles := make([]*gridTile, 0, len(sources))
	for slot, source := range sources {
		size := g.width * g.height * 3
		tile := &gridTile{pending: make([]byte, 0, size), latest: make([]byte, 0, size), size: size}
		if logger.MediaTraceEnabled() {
			tile.trace = ctx
			tile.slot = slot
		}
		tiles = append(tiles, tile)
		workers.Go(func() {
			args := []string{"-hide_banner", "-loglevel", "error", "-threads", "1", "-filter_threads", "1",
				"-rtsp_transport", "tcp", "-timeout", "3000000", "-i", source,
				"-an", "-vf", filter, "-threads", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1"}
			f.runGridInput(ctx, args, tile, tile.reset, slot)
		})
	}
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	args := []string{"-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pixel_format", "rgb24",
		"-video_size", strconv.Itoa(gridWidth) + "x" + strconv.Itoa(gridHeight), "-framerate", strconv.Itoa(gridRate), "-i", "pipe:0"}
	if f.GridAudioSource != "" {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return err
		}
		defer listener.Close()
		audio := &gridAudio{}
		workers.Go(func() { audio.serve(ctx, listener) })
		workers.Go(func() {
			capture := append(input(f.GridAudioSource), "-map", "0:a:0", "-vn", "-ac", "1", "-ar", audioRate, "-f", "s16le", "pipe:1")
			f.runGridInput(ctx, capture, audio, audio.reset, -1)
		})
		args = append(args, "-f", "s16le", "-ar", audioRate, "-ac", "1",
			"-probesize", "32", "-analyzeduration", "0", "-i", "tcp://"+listener.Addr().String(), "-map", "0:v:0", "-map", "1:a:0")
	} else {
		args = append(args, "-an")
	}
	started := make(chan struct{})
	encoder, err := subprocess.StartWithInput(ctx, f.Binary, output(args), reader, &progress{trace: ctx, ready: func() {
		logger.TraceMedia(ctx, "first_output", nil)
		ready()
		close(started)
	}})
	if err != nil {
		return err
	}
	logger.TraceMedia(ctx, "encoder_start", map[string]any{"pid": subprocess.PID(encoder)})
	defer logger.TraceMedia(ctx, "encoder_stop", map[string]any{"pid": subprocess.PID(encoder)})
	queue := newGridQueue(gridWidth * gridHeight * 3)
	workers.Go(func() {
		defer writer.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case f := <-queue.pending:
				write := time.Now()
				_, err := writer.Write(f.pixels)
				queue.free <- f.pixels
				if err != nil {
					return
				}
				if logger.MediaTraceEnabled() {
					logger.TraceMedia(ctx, "grid_write", map[string]any{"tick": f.tick.UTC(), "late_us": f.begin.Sub(f.tick).Microseconds(), "compose_us": f.composed.Sub(f.begin).Microseconds(), "queued_us": write.Sub(f.composed).Microseconds(), "write_us": time.Since(write).Microseconds()})
				}
			}
		}
	})
	workers.Go(func() {
		ticker := time.NewTicker(time.Second / gridRate)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				begin := time.Now()
				frame := queue.buffer()
				for index, tile := range tiles {
					x, y := g.position(index)
					tile.draw(frame, x, y, g.width, g.height, now)
				}
				if queue.offer(gridFrame{pixels: frame, tick: now, begin: begin, composed: time.Now()}) {
					logger.TraceMedia(ctx, "grid_drop_pending", nil)
				}
			}
		}
	})
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-started:
	case <-timer.C:
		cancel()
		_ = writer.Close()
		<-encoder.Done()
		return errors.New("grid publisher timed out")
	case <-ctx.Done():
		_ = writer.Close()
		<-encoder.Done()
		return ctx.Err()
	case <-encoder.Done():
		return encoder.Err()
	}
	select {
	case <-ctx.Done():
		_ = writer.Close()
		<-encoder.Done()
		return ctx.Err()
	case <-encoder.Done():
		return encoder.Err()
	}
}

func (f Restreamer) runGridInput(ctx context.Context, args []string, dst io.Writer, reset func(), slot int) {
	for ctx.Err() == nil {
		reset()
		if child, err := subprocess.Start(ctx, f.Binary, args, dst); err == nil {
			logger.TraceMedia(ctx, "input_start", map[string]any{"camera_slot": slot, "pid": subprocess.PID(child)})
			<-child.Done()
			logger.TraceMedia(ctx, "input_exit", map[string]any{"camera_slot": slot, "pid": subprocess.PID(child), "cancelled": ctx.Err() != nil, "failed": child.Err() != nil})
		} else {
			logger.TraceMedia(ctx, "input_start_failed", map[string]any{"camera_slot": slot})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
