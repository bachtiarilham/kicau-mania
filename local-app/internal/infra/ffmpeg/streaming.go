package ffmpeg

import (
	"context"
	"errors"
	"strings"
	"time"

	"kicau.local/edge/internal/infra/media"
	"kicau.local/edge/internal/infra/runtime/subprocess"
)

type Restreamer struct {
	Binary, Probe   string
	GridAudioSource string
}

func (f Restreamer) Restream(ctx context.Context, source, target string, public bool) (media.Process, error) {
	if _, err := (Inspector{ProbeBinary: f.Probe}).Probe(ctx, source); err != nil {
		return nil, err
	}
	args := append(input(source), "-map", "0:v:0", "-map", "0:a:0?")
	if public {
		return f.publish(ctx, args, target)
	}
	args = append(args, "-c", "copy")
	if strings.HasPrefix(target, "rtsp") {
		args = append(args, "-f", "rtsp", "-rtsp_transport", "tcp", target)
	} else {
		args = append(args, "-f", "flv", target)
	}
	return subprocess.Start(ctx, f.Binary, args, nil)
}

func (f Restreamer) publish(ctx context.Context, args []string, target string) (media.Process, error) {
	if !strings.HasPrefix(target, "rtmps://") {
		return nil, errors.New("public relay requires an RTMPS destination")
	}
	args = publicOutput(args, target)
	ready := make(chan struct{})
	p, err := subprocess.StartWithDiagnostics(ctx, f.Binary, args, nil, &progress{ready: func() { close(ready) }})
	if err != nil {
		return nil, err
	}
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
		return p, nil
	case <-p.Done():
		return nil, errors.New("public relay exited before sending media")
	case <-ctx.Done():
		<-p.Done()
		return nil, ctx.Err()
	case <-timer.C:
		p.Stop()
		return nil, errors.New("public relay timed out before sending media")
	}
}

func publicOutput(args []string, target string) []string {
	return append(args,
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-pix_fmt", "yuv420p", "-crf", "23", "-maxrate", "3M", "-bufsize", "6M",
		"-force_key_frames", "expr:gte(t,n_forced*2)",
		"-c:a", "aac", "-b:a", "128k",
		"-progress", "pipe:2", "-nostats", "-stats_period", "0.5",
		"-tls_verify", "1", "-f", "flv", target,
	)
}
