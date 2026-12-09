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
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()

	g := layoutGrid(len(sources))
	width, height := strconv.Itoa(g.width), strconv.Itoa(g.height)
	filter := "fps=6,scale=" + width + ":" + height + ":force_original_aspect_ratio=decrease,pad=" + width + ":" + height + ":(ow-iw)/2:(oh-ih)/2"
	tiles := make([]*gridTile, 0, len(sources))
	for _, source := range sources {
		size := g.width * g.height * 3
		tile := &gridTile{pending: make([]byte, 0, size), latest: make([]byte, 0, size), size: size}
		tiles = append(tiles, tile)
		workers.Go(func() {
			args := []string{"-hide_banner", "-loglevel", "error", "-threads", "1", "-filter_threads", "1",
				"-rtsp_transport", "tcp", "-timeout", "3000000", "-i", source,
				"-an", "-vf", filter, "-threads", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1"}
			f.runGridInput(ctx, args, tile, tile.reset)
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
			f.runGridInput(ctx, capture, audio, audio.reset)
		})
		args = append(args, "-f", "s16le", "-ar", audioRate, "-ac", "1",
			"-probesize", "32", "-analyzeduration", "0", "-i", "tcp://"+listener.Addr().String(), "-map", "0:v:0", "-map", "1:a:0")
	} else {
		args = append(args, "-an")
	}
	started := make(chan struct{})
	encoder, err := subprocess.StartWithInput(ctx, f.Binary, publicOutput(args, target, "23", "3M", "6M"), reader, &progress{ready: func() {
		ready()
		close(started)
	}})
	if err != nil {
		return err
	}
	workers.Go(func() {
		defer writer.Close()
		ticker := time.NewTicker(time.Second / gridRate)
		defer ticker.Stop()
		frame := make([]byte, gridWidth*gridHeight*3)
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				for index, tile := range tiles {
					x, y := g.position(index)
					tile.draw(frame, x, y, g.width, g.height, now)
				}
				if _, err := writer.Write(frame); err != nil {
					return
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

func (f Restreamer) runGridInput(ctx context.Context, args []string, dst io.Writer, reset func()) {
	for ctx.Err() == nil {
		reset()
		if child, err := subprocess.Start(ctx, f.Binary, args, dst); err == nil {
			<-child.Done()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
