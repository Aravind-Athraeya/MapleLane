package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LocalStore writes footage to the backend's own folder.
//
// The development default, and deliberately so: a clone of this repository
// records, uploads and plays back footage with no AWS account, no credentials
// and no network. When there is an account, MAPLELANE_STORAGE_MODE=s3 swaps
// the driver and nothing above this package changes.
//
// It is a real implementation rather than a stub — atomic writes, prefix
// listing, traversal-safe keys — because a "temporary" store that loses data
// teaches you nothing about whether the thing above it works.
type LocalStore struct {
	root string
}

// NewLocalStore creates the root if it does not exist.
func NewLocalStore(root string) (*LocalStore, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}
	// 0o700: footage is ciphertext, but the directory listing alone says who
	// drove and when, so other accounts on the machine have no business in it.
	if err := os.MkdirAll(absolute, 0o700); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	return &LocalStore{root: absolute}, nil
}

func (s *LocalStore) Describe() string {
	return "local disk at " + s.root
}

// path resolves a key, refusing anything that escapes the root.
func (s *LocalStore) path(key string) (string, error) {
	cleaned, err := safeKey(key)
	if err != nil {
		return "", err
	}
	full := filepath.Join(s.root, filepath.FromSlash(cleaned))

	// Belt and braces. safeKey should make this impossible, but a store that
	// can be talked into writing outside its root is the worst bug this file
	// could have, so it is checked twice.
	if !strings.HasPrefix(full, s.root+string(os.PathSeparator)) {
		return "", fmt.Errorf("%w: %q escapes the storage root", ErrBadKey, key)
	}
	return full, nil
}

// Put writes atomically: a temp file, then a rename.
//
// A segment uploaded over a dying mobile connection must not leave a
// half-written file that later reads as valid footage. Rename is atomic on
// the same filesystem, so a reader sees either the whole object or none.
func (s *LocalStore) Put(
	ctx context.Context, key string, body io.Reader, size int64, contentType string,
) error {
	full, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return fmt.Errorf("create object directory: %w", err)
	}

	temp, err := os.CreateTemp(filepath.Dir(full), ".partial-*")
	if err != nil {
		return fmt.Errorf("create temp object: %w", err)
	}
	tempName := temp.Name()
	defer func() {
		temp.Close()
		// Harmless when the rename succeeded; the file is gone by then.
		os.Remove(tempName)
	}()

	if _, err := io.Copy(temp, body); err != nil {
		return fmt.Errorf("write object: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("flush object: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close object: %w", err)
	}
	if err := os.Chmod(tempName, 0o600); err != nil {
		return fmt.Errorf("set object mode: %w", err)
	}
	if err := os.Rename(tempName, full); err != nil {
		return fmt.Errorf("commit object: %w", err)
	}
	return nil
}

func (s *LocalStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	full, err := s.path(key)
	if err != nil {
		return nil, 0, err
	}

	file, err := os.Open(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("open object: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, fmt.Errorf("stat object: %w", err)
	}
	return file, info.Size(), nil
}

// Delete removes an object, and prunes directories it leaves empty.
//
// Without the prune, a long-running service accumulates one empty directory
// per drive forever — invisible until somebody runs out of inodes.
func (s *LocalStore) Delete(ctx context.Context, key string) error {
	full, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete object: %w", err)
	}

	// Walk up while directories are empty, stopping at the root.
	dir := filepath.Dir(full)
	for dir != s.root {
		if err := os.Remove(dir); err != nil {
			return nil // not empty, or gone: either way there is nothing to do
		}
		dir = filepath.Dir(dir)
	}
	return nil
}

func (s *LocalStore) List(ctx context.Context, prefix string) ([]Object, error) {
	// An empty prefix lists everything; otherwise it must be a safe key-ish
	// path so a listing cannot walk out of the root either.
	if prefix != "" {
		if _, err := safeKey(strings.TrimSuffix(prefix, "/")); err != nil {
			return nil, err
		}
	}

	var objects []Object
	err := filepath.WalkDir(s.root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		// Partial writes are not objects.
		if strings.HasPrefix(entry.Name(), ".partial-") {
			return nil
		}

		relative, err := filepath.Rel(s.root, full)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(relative)
		if prefix != "" && !strings.HasPrefix(key, prefix) {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		objects = append(objects, Object{
			Key:          key,
			Size:         info.Size(),
			LastModified: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}
	return objects, nil
}

// Root is where this store writes, for tests and for the startup log.
func (s *LocalStore) Root() string { return s.root }
