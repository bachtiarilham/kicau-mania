package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/infra/media"
	"kicau.local/edge/internal/infra/runtime/subprocess"
	"kicau.local/edge/internal/streaming/model"
)

type Restreamer struct {
	Binary, Probe   string
	GridAudioSource string
	GridFPS         int
}

func (f Restreamer) Restream(ctx context.Context, source, target string, public bool) (media.Process, error) {
	if _, err := (Inspector{ProbeBinary: f.Probe}).Probe(ctx, source); err != nil {
		return nil, err
	}
	args := append(input(source), "-map", "0:v:0", "-map", "0:a:0?")
	if public {
		return f.publish(ctx, args, target, false)
	}
	args = append(args, "-c", "copy")
	if strings.HasPrefix(target, "rtsp") {
		args = append(args, "-f", "rtsp", "-rtsp_transport", "tcp", target)
	} else {
		args = append(args, "-f", "flv", target)
	}
	return subprocess.Start(ctx, f.Binary, args, nil)
}

func portraitFilter(s model.ProgramSource) string {
	if s.CropX <= 0 {
		s.CropX = 1
	}
	if s.CropY <= 0 {
		s.CropY = 1
	}
	return fmt.Sprintf("crop=w='8*max(1,floor(min(iw*%.12f/8,ih*%.12f/10)+0.00000001))':h='ow*5/4':x='2*floor((iw-ow)*(1+%.12f)/4)':y='2*floor((ih-oh)*(1+%.12f)/4)'", s.CropX, s.CropY, s.PanX, s.PanY)
}

func focusInput(source model.ProgramSource) []string {
	return append(inputWithOptions(source.URL, "-analyzeduration", "150000", "-probesize", "256000", "-threads", "2"), "-map", "0:v:0", "-map", "0:a:0?",
		"-vf", "setpts=PTS-STARTPTS,"+portraitFilter(source)+",scale=w='min(iw,1080)':h='min(ih,1350)',setsar=1",
		"-af", "asetpts=PTS-STARTPTS")
}

func (f Restreamer) PublishFocus(ctx context.Context, source model.ProgramSource, target string) error {
	if !model.ValidSRTDestination(target) {
		return errors.New("public program requires an SRT destination")
	}
	args := focusInput(source)
	p, err := f.publish(ctx, args, target, true)
	if err != nil {
		return err
	}
	defer logger.TraceMedia(ctx, "encoder_stop", map[string]any{"pid": subprocess.PID(p)})
	return p.Err()
}

func overviewInput(source string) []string {
	return append(inputWithOptions(source, "-threads", "2"), "-map", "0:v:0", "-map", "0:a:0?",
		"-vf", "setpts=PTS-STARTPTS,scale=w='min(iw,1920)':h='min(ih,1080)':force_original_aspect_ratio=decrease:force_divisible_by=2",
		"-af", "asetpts=PTS-STARTPTS", "-threads:v", "2", "-filter_threads", "1")
}

func (f Restreamer) PublishOverview(ctx context.Context, source, target string, ready func()) error {
	if !model.ValidSRTDestination(target) {
		return errors.New("public program requires an SRT destination")
	}
	args := publicOutput(overviewInput(source), target, "22", "4M", "8M")
	p, err := f.startPublic(ctx, args)
	if err != nil {
		return err
	}
	ready()
	defer logger.TraceMedia(ctx, "encoder_stop", map[string]any{"pid": subprocess.PID(p)})
	return p.Err()
}

func (f Restreamer) publish(ctx context.Context, args []string, target string, focus bool) (media.Process, error) {
	if !model.ValidSRTDestination(target) && !strings.HasPrefix(target, "rtmps://") {
		return nil, errors.New("public relay requires a valid destination")
	}
	if focus {
		args = focusOutput(args, target)
	} else {
		args = publicOutput(args, target, "23", "3M", "6M")
	}
	return f.startPublic(ctx, args)
}

func (f Restreamer) startPublic(ctx context.Context, args []string) (media.Process, error) {
	ctx, cancel := context.WithCancel(ctx)
	ready := make(chan struct{})
	diagnostics := &progress{trace: ctx, ready: func() { logger.TraceMedia(ctx, "first_output", nil); close(ready) }}
	p, err := subprocess.StartWithDiagnostics(ctx, f.Binary, args, nil, diagnostics)
	if err != nil {
		cancel()
		return nil, err
	}
	logger.TraceMedia(ctx, "encoder_start", map[string]any{"pid": subprocess.PID(p)})
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
		go func() {
			defer cancel()
			watchPublicOutput(ctx, cancel, p.Done(), diagnostics)
		}()
		return p, nil
	case <-p.Done():
		cancel()
		return nil, errors.New("public relay exited before sending media")
	case <-ctx.Done():
		cancel()
		<-p.Done()
		return nil, ctx.Err()
	case <-timer.C:
		cancel()
		<-p.Done()
		return nil, errors.New("public relay timed out before sending media")
	}
}

func watchPublicOutput(ctx context.Context, cancel context.CancelFunc, done <-chan struct{}, diagnostics *progress) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case now := <-ticker.C:
			last := diagnostics.lastFrameAt.Load()
			if last != 0 && now.Sub(time.Unix(0, last)) > 4*time.Second {
				logger.TraceMedia(ctx, "encoder_stalled", nil)
				cancel()
				return
			}
		}
	}
}

func focusOutput(args []string, target string) []string {
	return publicOutput(append(args, "-threads:v", "2"), target, "20", "6M", "12M")
}

func publicOutput(args []string, target, crf, maxRate, buffer string) []string {
	args = append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-pix_fmt", "yuv420p", "-crf", crf, "-maxrate", maxRate, "-bufsize", buffer,
		"-force_key_frames", "expr:gte(t,n_forced*0.5)", "-forced-idr", "1", "-fps_mode", "vfr",
		"-c:a", "aac", "-b:a", "128k",
		"-progress", "pipe:2", "-nostats", "-stats_period", "0.5",
	)
	if strings.HasPrefix(target, "srt://") {
		return append(args, "-muxdelay", "0", "-muxpreload", "0", "-flush_packets", "1", "-f", "mpegts", target)
	}
	return append(args, "-tls_verify", "1", "-f", "flv", target)
}
