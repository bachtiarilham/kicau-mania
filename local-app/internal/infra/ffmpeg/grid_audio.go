package ffmpeg

import (
	"context"
	"net"
	"sync"
	"time"

	"kicau.local/edge/internal/infra/logger"
)

const (
	audioRate       = "48000"
	audioFrameBytes = 1920
	audioTick       = 20 * time.Millisecond
)

type gridAudio struct {
	mu     sync.Mutex
	frames []byte
}

func (a *gridAudio) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	const capacity = 25 * audioFrameBytes
	if len(p) >= capacity {
		a.frames = append(a.frames[:0], p[len(p)-capacity:]...)
	} else {
		discard := max(0, len(a.frames)+len(p)-capacity)
		retained := copy(a.frames, a.frames[discard:])
		a.frames = append(a.frames[:retained], p...)
	}
	return len(p), nil
}

func (a *gridAudio) frame(dst []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	clear(dst)
	n := min(len(dst), len(a.frames)) / 2 * 2
	copy(dst, a.frames[:n])
	a.frames = a.frames[:copy(a.frames, a.frames[n:])]
}

func (a *gridAudio) reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.frames = a.frames[:0]
}

func (a *gridAudio) serve(ctx context.Context, listener net.Listener) {
	closeListener := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer closeListener()
	defer listener.Close()
	conn, err := listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	closeConn := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer closeConn()
	ticker := time.NewTicker(audioTick)
	defer ticker.Stop()
	frame := make([]byte, audioFrameBytes)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.frame(frame)
			start := time.Now()
			if _, err := conn.Write(frame); err != nil {
				if ctx.Err() == nil {
					logger.TraceMedia(ctx, "grid_audio_pipe_closed", nil)
				}
				return
			}
			if blocked := time.Since(start); blocked >= time.Second {
				logger.TraceMedia(ctx, "grid_audio_pipe_resumed", map[string]any{"write_us": blocked.Microseconds()})
			}
		}
	}
}
