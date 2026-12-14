package storage

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Store writes footage to an S3 bucket.
//
// Not exercised yet — there is no AWS account, and the development default is
// LocalStore. It is written in full rather than left as a TODO so that the
// switch is a config change on the day the account exists, and so that the
// shape of the interface was decided against a real second implementation
// rather than against one driver and an intention.
//
// Credentials come from the standard AWS chain: environment variables, the
// shared config file, or an instance role. This package deliberately does not
// read access keys from its own settings — a service that invents its own
// credential mechanism is a service that ends up with keys in a .env file
// somebody commits.
type S3Store struct {
	client *s3.Client
	bucket string
	where  string
}

// NewS3Store builds a client from the ambient AWS configuration.
func NewS3Store(cfg Config) (*S3Store, error) {
	if cfg.S3Bucket == "" {
		return nil, fmt.Errorf("%w: no bucket configured", ErrNotStarted)
	}

	loaded, err := awsconfig.LoadDefaultConfig(
		context.Background(),
		awsconfig.WithRegion(cfg.S3Region),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(loaded, func(o *s3.Options) {
		// An endpoint override points this at MinIO or LocalStack. Those need
		// path-style addressing, which real S3 also still accepts.
		if cfg.S3Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.S3Endpoint)
		}
		if cfg.S3ForcePathStyle {
			o.UsePathStyle = true
		}
	})

	where := fmt.Sprintf("s3://%s (%s)", cfg.S3Bucket, cfg.S3Region)
	if cfg.S3Endpoint != "" {
		where += " via " + cfg.S3Endpoint
	}

	return &S3Store{client: client, bucket: cfg.S3Bucket, where: where}, nil
}

func (s *S3Store) Describe() string { return s.where }

func (s *S3Store) Put(
	ctx context.Context, key string, body io.Reader, size int64, contentType string,
) error {
	cleaned, err := safeKey(key)
	if err != nil {
		return err
	}

	input := &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(cleaned),
		Body:   body,
	}
	if size > 0 {
		input.ContentLength = aws.Int64(size)
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}

	if _, err := s.client.PutObject(ctx, input); err != nil {
		return fmt.Errorf("put s3 object: %w", err)
	}
	return nil
}

func (s *S3Store) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	cleaned, err := safeKey(key)
	if err != nil {
		return nil, 0, err
	}

	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(cleaned),
	})
	if err != nil {
		var missing *types.NoSuchKey
		if errors.As(err, &missing) {
			return nil, 0, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return nil, 0, fmt.Errorf("get s3 object: %w", err)
	}

	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return out.Body, size, nil
}

// Delete removes an object. S3 treats deleting a missing key as success,
// which matches the contract: a sweeper racing a driver ending their drive
// should not report a failure for doing its job twice.
func (s *S3Store) Delete(ctx context.Context, key string) error {
	cleaned, err := safeKey(key)
	if err != nil {
		return err
	}

	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(cleaned),
	}); err != nil {
		return fmt.Errorf("delete s3 object: %w", err)
	}
	return nil
}

func (s *S3Store) List(ctx context.Context, prefix string) ([]Object, error) {
	if prefix != "" {
		if _, err := safeKey(trimTrailingSlash(prefix)); err != nil {
			return nil, err
		}
	}

	var objects []Object
	paginator := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(prefix),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list s3 objects: %w", err)
		}
		for _, item := range page.Contents {
			object := Object{Key: aws.ToString(item.Key)}
			if item.Size != nil {
				object.Size = *item.Size
			}
			if item.LastModified != nil {
				object.LastModified = *item.LastModified
			}
			objects = append(objects, object)
		}
	}
	return objects, nil
}

func trimTrailingSlash(s string) string {
	if len(s) > 0 && s[len(s)-1] == '/' {
		return s[:len(s)-1]
	}
	return s
}
