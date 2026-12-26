package storage

import (
	"context"
	"errors"
	"io"

	"raqimetry-image/internal/config"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type S3Storage struct {
	Client *s3.Client
	Bucket string
}

func NewS3Storage(lc fx.Lifecycle, cfg *config.Config, log *zap.SugaredLogger) (*S3Storage, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(
		context.Background(),
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.S3AccessKey, cfg.S3SecretKey, ""),
		),
	)
	if err != nil {
		return nil, err
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.S3Endpoint)
		o.UsePathStyle = cfg.S3UsePathStyle
	})

	st := &S3Storage{
		Client: client,
		Bucket: cfg.S3Bucket,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			_, err := client.HeadBucket(ctx, &s3.HeadBucketInput{
				Bucket: aws.String(cfg.S3Bucket),
			})
			if err != nil {
				var notFound *types.NotFound
				if errors.As(err, &notFound) {
					_, createErr := client.CreateBucket(ctx, &s3.CreateBucketInput{
						Bucket: aws.String(cfg.S3Bucket),
					})
					if createErr != nil {
						log.Errorw("gagal membuat bucket versitygw", "bucket", cfg.S3Bucket, "error", createErr)
						return createErr
					}
					log.Infow("bucket versitygw berhasil dibuat", "bucket", cfg.S3Bucket)
				} else {
					log.Warnw("cek bucket versitygw gagal, mencoba create bucket", "error", err)
					if _, createErr := client.CreateBucket(ctx, &s3.CreateBucketInput{
						Bucket: aws.String(cfg.S3Bucket),
					}); createErr != nil {
						log.Errorw("gagal koneksi ke versitygw", "endpoint", cfg.S3Endpoint, "error", createErr)
						return createErr
					}
				}
			}
			log.Infow("terkoneksi ke Versity S3 Gateway", "endpoint", cfg.S3Endpoint, "bucket", cfg.S3Bucket)
			return nil
		},
	})

	return st, nil
}

func (s *S3Storage) PutObject(ctx context.Context, key string, contentType string, body io.Reader, size int64) error {
	_, err := s.Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.Bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		Body:          body,
		ContentLength: aws.Int64(size),
	})
	return err
}

func (s *S3Storage) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}

func (s *S3Storage) DeleteObject(ctx context.Context, key string) error {
	_, err := s.Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.Bucket),
		Key:    aws.String(key),
	})
	return err
}

var Module = fx.Module("storage", fx.Provide(NewS3Storage))