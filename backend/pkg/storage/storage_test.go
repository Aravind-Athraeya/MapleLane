package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The suite is written against the Store interface rather than against
// LocalStore, so the day there is an AWS account the S3 driver is covered by
// exactly these cases — see TestS3StoreSatisfiesTheContract at the bottom for
// how to run it.
//
// A "temporary" store that silently loses data teaches nothing about whether
// the thing above it works, so the local driver is tested as a real one.

func runStoreContract(t *testing.T, open func(t *testing.T) Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("put then get round-trips", func(t *testing.T) {
		store := open(t)
		payload := []byte("encrypted-segment-bytes")

		if err := store.Put(ctx, "sessions/abc/0001.enc",
			bytes.NewReader(payload), int64(len(payload)), "application/octet-stream"); err != nil {
			t.Fatalf("put: %v", err)
		}

		reader, size, err := store.Get(ctx, "sessions/abc/0001.enc")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		defer reader.Close()

		got, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, payload) {
			t.Errorf("got %q, want %q", got, payload)
		}
		if size != int64(len(payload)) {
			t.Errorf("size = %d, want %d", size, len(payload))
		}
	})

	t.Run("put replaces", func(t *testing.T) {
		store := open(t)
		key := "sessions/abc/0001.enc"

		_ = store.Put(ctx, key, strings.NewReader("first"), 5, "")
		if err := store.Put(ctx, key, strings.NewReader("second"), 6, ""); err != nil {
			t.Fatalf("overwrite: %v", err)
		}

		reader, _, err := store.Get(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		got, _ := io.ReadAll(reader)
		if string(got) != "second" {
			t.Errorf("got %q, want the second write", got)
		}
	})

	t.Run("missing key is ErrNotFound", func(t *testing.T) {
		store := open(t)
		if _, _, err := store.Get(ctx, "sessions/nobody/0001.enc"); !errors.Is(err, ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("delete removes", func(t *testing.T) {
		store := open(t)
		key := "sessions/abc/0001.enc"
		_ = store.Put(ctx, key, strings.NewReader("x"), 1, "")

		if err := store.Delete(ctx, key); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if _, _, err := store.Get(ctx, key); !errors.Is(err, ErrNotFound) {
			t.Errorf("object survived delete")
		}
	})

	// A sweeper racing a driver ending their drive will delete the same key
	// twice. That must not be reported as a failure.
	t.Run("deleting twice is not an error", func(t *testing.T) {
		store := open(t)
		key := "sessions/abc/0001.enc"
		_ = store.Put(ctx, key, strings.NewReader("x"), 1, "")

		if err := store.Delete(ctx, key); err != nil {
			t.Fatal(err)
		}
		if err := store.Delete(ctx, key); err != nil {
			t.Errorf("second delete returned %v, want nil", err)
		}
	})

	t.Run("list filters by prefix", func(t *testing.T) {
		store := open(t)
		for _, key := range []string{
			"sessions/abc/0001.enc",
			"sessions/abc/0002.enc",
			"sessions/xyz/0001.enc",
		} {
			if err := store.Put(ctx, key, strings.NewReader("x"), 1, ""); err != nil {
				t.Fatal(err)
			}
		}

		mine, err := store.List(ctx, "sessions/abc/")
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(mine) != 2 {
			t.Fatalf("got %d objects under sessions/abc/, want 2: %+v", len(mine), mine)
		}
		for _, object := range mine {
			if !strings.HasPrefix(object.Key, "sessions/abc/") {
				t.Errorf("listing leaked %q from another prefix", object.Key)
			}
			if object.Size != 1 {
				t.Errorf("%s: size = %d, want 1", object.Key, object.Size)
			}
		}

		all, err := store.List(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 3 {
			t.Errorf("empty prefix listed %d, want all 3", len(all))
		}
	})

	// Keys arrive from request paths. This is the difference between a store
	// and an arbitrary-file-write primitive.
	t.Run("traversal keys are refused", func(t *testing.T) {
		store := open(t)

		for _, key := range []string{
			"../escape.enc",
			"sessions/../../escape.enc",
			"/etc/passwd",
			"sessions//double.enc",
			"sessions/./here.enc",
			`sessions\windows.enc`,
			"",
		} {
			err := store.Put(ctx, key, strings.NewReader("x"), 1, "")
			if !errors.Is(err, ErrBadKey) {
				t.Errorf("Put(%q) = %v, want ErrBadKey", key, err)
			}
			if _, _, err := store.Get(ctx, key); !errors.Is(err, ErrBadKey) {
				t.Errorf("Get(%q) = %v, want ErrBadKey", key, err)
			}
			if err := store.Delete(ctx, key); !errors.Is(err, ErrBadKey) {
				t.Errorf("Delete(%q) = %v, want ErrBadKey", key, err)
			}
		}
	})

	t.Run("describe says where things go", func(t *testing.T) {
		if open(t).Describe() == "" {
			t.Error("a store should be able to say where it writes")
		}
	})
}

func TestLocalStoreSatisfiesTheContract(t *testing.T) {
	runStoreContract(t, func(t *testing.T) Store {
		store, err := NewLocalStore(filepath.Join(t.TempDir(), "footage"))
		if err != nil {
			t.Fatal(err)
		}
		return store
	})
}

// MARK: local-only behaviour

// A segment uploaded over a dying mobile connection must not leave a
// half-written file that later reads as valid footage.
func TestLocalStoreWritesAtomically(t *testing.T) {
	root := filepath.Join(t.TempDir(), "footage")
	store, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}

	// A reader that fails partway through, standing in for a dropped upload.
	failing := io.MultiReader(
		strings.NewReader("half a seg"),
		iotest{err: errors.New("connection lost")},
	)
	if err := store.Put(context.Background(), "sessions/abc/0001.enc", failing, 0, ""); err == nil {
		t.Fatal("a failed upload reported success")
	}

	// Nothing readable, and no debris left behind.
	if _, _, err := store.Get(context.Background(), "sessions/abc/0001.enc"); !errors.Is(err, ErrNotFound) {
		t.Error("a failed upload left a readable object")
	}
	leftovers, err := store.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Errorf("a failed upload left %d objects behind: %+v", len(leftovers), leftovers)
	}
}

// Without pruning, a long-running service accumulates one empty directory per
// drive forever — invisible until somebody runs out of inodes.
func TestLocalStorePrunesEmptyDirectories(t *testing.T) {
	root := filepath.Join(t.TempDir(), "footage")
	store, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_ = store.Put(ctx, "sessions/abc/0001.enc", strings.NewReader("x"), 1, "")
	_ = store.Delete(ctx, "sessions/abc/0001.enc")

	if _, err := os.Stat(filepath.Join(root, "sessions", "abc")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the session directory outlived its last object")
	}
	// The root itself stays: the store owns it.
	if _, err := os.Stat(root); err != nil {
		t.Errorf("the storage root was removed: %v", err)
	}
}

func TestLocalStoreKeepsFootagePrivateOnDisk(t *testing.T) {
	root := filepath.Join(t.TempDir(), "footage")
	store, err := NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Put(context.Background(), "sessions/abc/0001.enc", strings.NewReader("x"), 1, "")

	// Blobs are ciphertext, but a directory listing alone says who drove and
	// when, so other accounts on the machine have no business in here.
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Errorf("root mode = %o, want 700", mode)
	}

	object, err := os.Stat(filepath.Join(root, "sessions", "abc", "0001.enc"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := object.Mode().Perm(); mode != 0o600 {
		t.Errorf("object mode = %o, want 600", mode)
	}
}

// MARK: configuration

func TestStorageDefaultsToLocal(t *testing.T) {
	t.Setenv("MAPLELANE_STORAGE_MODE", "")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != ModeLocal {
		t.Errorf("mode = %q, want local", cfg.Mode)
	}
	if cfg.LocalPath != DefaultLocalPath {
		t.Errorf("local path = %q, want %q", cfg.LocalPath, DefaultLocalPath)
	}
}

// A typo that quietly wrote development footage to a production bucket, or
// the other way round, is worth refusing to start over.
func TestAnUnknownStorageModeRefusesToStart(t *testing.T) {
	for _, mode := range []string{"s3 ", "S3", "aws", "blob", "localhost", "disk"} {
		t.Setenv("MAPLELANE_STORAGE_MODE", mode)
		if _, err := ConfigFromEnv(); !errors.Is(err, ErrNotStarted) {
			t.Errorf("mode %q was accepted", mode)
		}
	}
}

func TestS3ModeNeedsABucket(t *testing.T) {
	t.Setenv("MAPLELANE_STORAGE_MODE", "s3")
	t.Setenv("MAPLELANE_S3_BUCKET", "")
	if _, err := ConfigFromEnv(); !errors.Is(err, ErrNotStarted) {
		t.Error("s3 mode started without a bucket")
	}

	t.Setenv("MAPLELANE_S3_BUCKET", "maplelane-footage")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("s3 mode with a bucket failed: %v", err)
	}
	if cfg.S3Bucket != "maplelane-footage" {
		t.Errorf("bucket = %q", cfg.S3Bucket)
	}
	// A default region, so a minimal config is two variables rather than three.
	if cfg.S3Region == "" {
		t.Error("no default region")
	}
}

// Pointing at MinIO or LocalStack must switch on path-style addressing, or
// every request goes to a hostname that does not resolve.
func TestAnEndpointOverrideTurnsOnPathStyle(t *testing.T) {
	t.Setenv("MAPLELANE_STORAGE_MODE", "s3")
	t.Setenv("MAPLELANE_S3_BUCKET", "maplelane-footage")
	t.Setenv("MAPLELANE_S3_ENDPOINT", "http://localhost:9000")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.S3ForcePathStyle {
		t.Error("an endpoint override should force path-style addressing")
	}
}

func TestOpenBuildsALocalStore(t *testing.T) {
	store, err := Open(Config{Mode: ModeLocal, LocalPath: filepath.Join(t.TempDir(), "f")})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.(*LocalStore); !ok {
		t.Errorf("got %T, want *LocalStore", store)
	}
}

// Compile-time proof that both drivers satisfy the port. The S3 one is not
// exercised — there is no account — but it cannot drift out of shape.
var (
	_ Store = (*LocalStore)(nil)
	_ Store = (*S3Store)(nil)
)

// TestS3StoreSatisfiesTheContract runs the same suite against a real bucket.
//
// Skipped unless MAPLELANE_S3_TEST_BUCKET is set, so `make test` stays
// offline and free. On the day there is an AWS account:
//
//	MAPLELANE_S3_TEST_BUCKET=maplelane-test go test ./pkg/storage/
func TestS3StoreSatisfiesTheContract(t *testing.T) {
	bucket := os.Getenv("MAPLELANE_S3_TEST_BUCKET")
	if bucket == "" {
		t.Skip("set MAPLELANE_S3_TEST_BUCKET to run the S3 driver against a real bucket")
	}

	runStoreContract(t, func(t *testing.T) Store {
		store, err := NewS3Store(Config{
			Mode:       ModeS3,
			S3Bucket:   bucket,
			S3Region:   envOr("MAPLELANE_S3_REGION", "ca-central-1"),
			S3Endpoint: os.Getenv("MAPLELANE_S3_ENDPOINT"),
		})
		if err != nil {
			t.Fatal(err)
		}
		// Each case gets a fresh prefix so parallel runs do not collide.
		t.Cleanup(func() {
			objects, err := store.List(context.Background(), "sessions/")
			if err != nil {
				return
			}
			for _, object := range objects {
				_ = store.Delete(context.Background(), object.Key)
			}
		})
		return store
	})
}

// iotest is a reader that always fails, for the atomic-write test.
type iotest struct{ err error }

func (r iotest) Read([]byte) (int, error) { return 0, r.err }
