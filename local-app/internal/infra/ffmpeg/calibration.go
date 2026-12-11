package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"time"

	"kicau.local/edge/internal/infra/runtime/subprocess"
)

func CalibrationFrame(ctx context.Context, binary, source string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	args := append(inputWithOptions(source, "-threads", "2"), "-map", "0:v:0", "-an", "-frames:v", "1", "-threads:v", "1", "-c:v", "mjpeg", "-q:v", "5", "-f", "image2pipe", "pipe:1")
	var dst bytes.Buffer
	child, err := subprocess.Start(ctx, binary, args, &dst)
	if err != nil {
		return nil, err
	}
	if err = child.Err(); err != nil {
		return nil, err
	}
	if _, err = jpeg.DecodeConfig(bytes.NewReader(dst.Bytes())); err != nil || dst.Len() > 5<<20 {
		return nil, errors.New("invalid calibration frame")
	}
	return dst.Bytes(), nil
}
