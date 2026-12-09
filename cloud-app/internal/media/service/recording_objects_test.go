package service

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordingPreviewEncodesPlayableMP4(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("Install FFmpeg to verify the recording preview")
	}
	ctx := t.Context()
	clip := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=size=160x90:rate=10", "-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "1", "-c:v", "libx264", "-c:a", "aac", "-f", "matroska", "pipe:1")
	sample, err := clip.Output()
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "preview.mp4")
	if err := encodeRecordingPreview(ctx, bytes.NewReader(sample), destination); err != nil {
		t.Fatal(err)
	}
	decode := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-ss", "0.5", "-i", destination, "-f", "null", "-")
	out, err := decode.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Video: h264") || !strings.Contains(string(out), "Audio: aac") {
		t.Fatalf("preview did not decode as H.264/AAC: %v\n%s", err, out)
	}
}
