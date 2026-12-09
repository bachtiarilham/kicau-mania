package service

import (
	"context"
	"io"
	"os/exec"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func (o *Objects) DeleteRecording(ctx context.Context, key string) error {
	_, err := o.Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(o.Bucket),
		Key:    aws.String(key),
	})
	return failure(err)
}

func (o *Objects) EncodeRecordingPreview(ctx context.Context, key, destination string) error {
	source, err := o.Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(o.Bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return failure(err)
	}
	defer source.Body.Close()
	return encodeRecordingPreview(ctx, source.Body, destination)
}

func encodeRecordingPreview(ctx context.Context, source io.Reader, destination string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-i", "pipe:0", "-map", "0:v:0", "-map", "0:a:0?", "-c:v", "libx264",
		"-preset", "veryfast", "-maxrate", "2500k", "-bufsize", "5000k", "-threads", "2", "-pix_fmt", "yuv420p", "-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2",
		"-c:a", "aac", "-movflags", "+faststart", "-f", "mp4", "-y", destination)
	cmd.Stdin = source
	return cmd.Run()
}

func (o *Objects) PutRecordingPreview(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	_, err := o.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(o.Bucket), Key: aws.String(key), Body: body,
		ContentLength: aws.Int64(size), ContentType: aws.String("video/mp4"),
		CacheControl: aws.String("private, no-store"),
	})
	return failure(err)
}
