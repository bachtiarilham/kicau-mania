package ffmpeg

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"kicau.local/edge/internal/streaming/model"
)

func TestPortraitFilterMatchesReferencePixels(t *testing.T) {
	binary := filepath.Join("..", "..", "..", "bin", "ffmpeg.exe")
	if _, err := os.Stat(binary); err != nil {
		binary, err = exec.LookPath("ffmpeg")
		if err != nil {
			t.Skip("ffmpeg unavailable")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	frame := func(filter string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=2304x1296:rate=1", "-vf", filter, "-frames:v", "1", "-pix_fmt", "yuv420p", "-f", "rawvideo", "pipe:1")
		var diagnostic bytes.Buffer
		cmd.Stderr = &diagnostic
		data, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v %s", err, diagnostic.String())
		}
		return data
	}
	for _, tt := range []struct {
		source model.ProgramSource
		want   string
	}{
		{model.ProgramSource{}, "crop=1032:1290:636:2"},
		{model.ProgramSource{CropX: 0.5, CropY: 0.5, PanX: 1, PanY: -1}, "crop=512:640:1792:0"},
		{model.ProgramSource{CropX: 0.5, CropY: 0.5, PanX: -1, PanY: 1}, "crop=512:640:0:656"},
	} {
		if !bytes.Equal(frame(portraitFilter(tt.source)), frame(tt.want)) {
			t.Fatalf("wrong pixels for %s", tt.want)
		}
	}
}
