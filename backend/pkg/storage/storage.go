// Package storage holds footage blobs, on local disk during development and
// in S3 when there is an account to put them in.
//
// Two rules shape everything here:
//
// Every blob is **ciphertext**. The phone seals each segment before it
// uploads, so neither driver can read what it holds, and neither needs to.
// That is why swapping one for the other is a config change rather than a
// privacy decision — the store is a dumb shelf either way.
//
// Keys are **opaque and caller-chosen**. This package does not know what a
// drive session is, or that footage expires after fifteen minutes. It stores
// bytes under a key and deletes them when told. Retention policy lives with
// the thing that understands drives.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

// Errors a caller can act on.
var (
	ErrNotFound   = errors.New("no object at that key")
	ErrBadKey     = errors.New("key is not a safe relative path")
	ErrNotStarted = errors.New("storage is not configured")
)

// Object is what a listing returns.
type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
}

// Store is the port. Two implementations: LocalStore and S3Store.
type Store interface {
	// Put writes an object, replacing any existing one at that key.
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error

	// Get opens an object. The caller closes the reader.
	Get(ctx context.Context, key string) (io.ReadCloser, int64, error)

	// Delete removes an object. Deleting one that is already gone is not an
	// error: a sweeper that races with a driver ending their drive should not
	// report a failure for doing its job twice.
	Delete(ctx context.Context, key string) error

	// List returns objects under a prefix.
	List(ctx context.Context, prefix string) ([]Object, error)

	// Describe says where things are going, for a startup log.
	Describe() string
}

// Mode picks the driver.
type Mode string

const (
	// ModeLocal writes under the backend's own folder. The default, so a
	// clone of this repository runs with no account anywhere.
	ModeLocal Mode = "local"
	// ModeS3 writes to an S3 bucket.
	ModeS3 Mode = "s3"
)

// Config is resolved from the environment.
type Config struct {
	Mode Mode

	// LocalPath is where ModeLocal writes. Relative paths resolve against the
	// working directory, which for `make run` is the backend folder.
	LocalPath string

	// S3 settings, unused in ModeLocal.
	S3Bucket string
	S3Region string
	// S3Endpoint overrides the AWS endpoint. Set it to point at MinIO or
	// LocalStack; leave it empty for real S3.
	S3Endpoint string
	// S3ForcePathStyle is needed by most S3-compatible servers, which do not
	// do virtual-host-style bucket addressing.
	S3ForcePathStyle bool
}

// DefaultLocalPath keeps footage inside the backend folder, so development
// data is obvious, easy to delete, and impossible to confuse with anything
// the operating system owns. It is gitignored.
const DefaultLocalPath = "var/footage"

// ConfigFromEnv reads MAPLELANE_STORAGE_*.
//
// Defaults to local. An unrecognised mode is an error rather than a silent
// fallback: a typo that quietly wrote development footage to a production
// bucket, or the other way round, is worth refusing to start over.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Mode:             Mode(strings.TrimSpace(envOr("MAPLELANE_STORAGE_MODE", string(ModeLocal)))),
		LocalPath:        envOr("MAPLELANE_STORAGE_LOCAL_PATH", DefaultLocalPath),
		S3Bucket:         os.Getenv("MAPLELANE_S3_BUCKET"),
		S3Region:         envOr("MAPLELANE_S3_REGION", "ca-central-1"),
		S3Endpoint:       os.Getenv("MAPLELANE_S3_ENDPOINT"),
		S3ForcePathStyle: os.Getenv("MAPLELANE_S3_ENDPOINT") != "",
	}

	switch cfg.Mode {
	case ModeLocal:
		if cfg.LocalPath == "" {
			return Config{}, fmt.Errorf("%w: MAPLELANE_STORAGE_LOCAL_PATH is empty", ErrNotStarted)
		}
	case ModeS3:
		if cfg.S3Bucket == "" {
			return Config{}, fmt.Errorf(
				"%w: MAPLELANE_STORAGE_MODE=s3 needs MAPLELANE_S3_BUCKET", ErrNotStarted)
		}
	default:
		return Config{}, fmt.Errorf(
			"%w: unknown MAPLELANE_STORAGE_MODE %q, expected local or s3",
			ErrNotStarted, cfg.Mode)
	}

	return cfg, nil
}

// Open builds the store a config describes.
func Open(cfg Config) (Store, error) {
	switch cfg.Mode {
	case ModeLocal:
		return NewLocalStore(cfg.LocalPath)
	case ModeS3:
		return NewS3Store(cfg)
	default:
		return nil, fmt.Errorf("%w: unknown mode %q", ErrNotStarted, cfg.Mode)
	}
}

// safeKey rejects anything that could escape the root.
//
// Keys arrive from request paths, so this is the difference between a store
// and an arbitrary-file-write primitive. Rejected: absolute paths, "..", and
// empty segments. Checked here rather than in the local driver alone so that
// both drivers agree on what a key is, and a key safe on disk is also a
// sensible S3 key.
func safeKey(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("%w: empty", ErrBadKey)
	}
	if strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return "", fmt.Errorf("%w: %q must be a relative, slash-separated path", ErrBadKey, key)
	}

	cleaned := path.Clean(key)
	if cleaned != key {
		return "", fmt.Errorf("%w: %q is not already clean", ErrBadKey, key)
	}
	for _, segment := range strings.Split(cleaned, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("%w: %q contains %q", ErrBadKey, key, segment)
		}
	}
	return cleaned, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
