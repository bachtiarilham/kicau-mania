package service

import (
	"context"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func (o *Objects) PutAd(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	_, err := o.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(o.Bucket), Key: aws.String(key), Body: body,
		ContentLength: aws.Int64(size), ContentType: aws.String("video/mp4"),
	})
	return failure(err)
}

func (o *Objects) OpenAd(ctx context.Context, key string) (io.ReadCloser, error) {
	result, err := o.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, failure(err)
	}
	return result.Body, nil
}

func (o *Objects) DeleteAd(ctx context.Context, key string) error {
	_, err := o.Client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(key)})
	return failure(err)
}

func (o *Objects) PlayAd(ctx context.Context, key string) (string, error) {
	r, err := s3.NewPresignClient(o.Client).PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(o.Bucket), Key: aws.String(key),
	}, s3.WithPresignExpires(10*time.Minute))
	if err != nil {
		return "", failure(err)
	}
	return r.URL, nil
}
