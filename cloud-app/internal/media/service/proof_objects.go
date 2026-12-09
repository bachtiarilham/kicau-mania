package service

import (
	"bytes"
	"context"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"kicau.cloud/control/internal/apperror"
)

func (o *Objects) PutProof(ctx context.Context, key string, data []byte, contentType string) (string, error) {
	location := "s3://" + o.Bucket + "/" + key
	_, err := o.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(o.Bucket), Key: aws.String(key), Body: bytes.NewReader(data),
		ContentLength: aws.Int64(int64(len(data))), ContentType: aws.String(contentType),
	})
	return location, failure(err)
}

func (o *Objects) GetProof(ctx context.Context, location string) ([]byte, string, error) {
	key, err := o.proofKey(location)
	if err != nil {
		return nil, "", err
	}
	object, err := o.Client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, "", failure(err)
	}
	defer object.Body.Close()
	mime := aws.ToString(object.ContentType)
	if mime != "image/jpeg" && mime != "image/png" {
		return nil, "", apperror.ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(object.Body, (5<<20)+1))
	if err != nil || len(data) == 0 || len(data) > 5<<20 {
		return nil, "", apperror.ErrUnavailable
	}
	return data, mime, nil
}

func (o *Objects) DeleteProof(ctx context.Context, location string) error {
	key, err := o.proofKey(location)
	if err != nil {
		return err
	}
	_, err = o.Client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(o.Bucket), Key: aws.String(key)})
	return failure(err)
}

func (o *Objects) proofKey(location string) (string, error) {
	key, ok := strings.CutPrefix(location, "s3://"+o.Bucket+"/")
	if !ok || !strings.HasPrefix(key, "registration-proofs/") {
		return "", apperror.ErrUnavailable
	}
	return key, nil
}
