package jstestprovider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"
)

// openRegular opens the regular file path for reading. A run may have replaced
// the file with a FIFO, whose plain open waits for a writer; that and any other
// kind of file is refused instead.
func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0) //nolint:gosec // G304: the caller's own configured path, only read
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not-regular")
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// digestFile hashes one file's content. An empty path digests as "" so a
// caller can distinguish "not configured" from "hashed"; a named file that
// cannot be read is an error.
func digestFile(path string) (string, error) {
	return digestFileContext(context.Background(), path)
}

// digestChunk is how much digestFileContext hashes between cancellation
// checks.
const digestChunk = 1 << 20

// digestFileContext is digestFile that stops when ctx ends (V1-3020).
func digestFileContext(ctx context.Context, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, err := openRegular(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := io.CopyN(h, f, digestChunk)
		if err == io.EOF || (err == nil && n < digestChunk) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// digestFiles hashes each path independently, keyed by the path given.
func digestFiles(ctx context.Context, paths []string) (map[string]string, error) {
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		d, err := digestFileContext(ctx, p)
		if err != nil {
			return nil, err
		}
		out[p] = d
	}
	return out, nil
}

// digestCombined hashes the concatenation of several files' own digests, in
// a stable order, so the result changes if any one of them changes. Used to
// bind package.json + lockfile as a single package identity.
func digestCombined(ctx context.Context, paths ...string) (string, error) {
	h := sha256.New()
	for _, p := range paths {
		d, err := digestFileContext(ctx, p)
		if err != nil {
			return "", err
		}
		io.WriteString(h, p)
		io.WriteString(h, "=")
		io.WriteString(h, d)
		io.WriteString(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// DigestAppBuildDir hashes every regular file under dir (relative path plus
// content), sorted for determinism, into one app-build identity digest. A
// missing or empty directory returns an explicit AppBuildIdentity rather
// than a digest of nothing, so "not built yet" is never mistaken for "built
// and empty." An entry that does not resolve to a regular file (a symlink to
// a directory, a dangling symlink) makes the identity unknown as well.
func DigestAppBuildDir(dir string) (AppBuildIdentity, error) {
	return digestAppBuildDir(context.Background(), dir)
}

// closingAppBuild is the app build identity after the run, bounded by closingContext. Running out of
// time is an error, not an unknown identity: an unknown identity is never stale, so a build the run
// replaced would otherwise read as unremarkable. A caller's cancellation is reported by the caller.
func (c Config) closingAppBuild(ctx context.Context, dir string) (AppBuildIdentity, error) {
	closing, cancel := c.closingContext(ctx)
	defer cancel()
	id, err := digestAppBuildDir(closing, dir)
	switch {
	case err == nil:
		return id, nil
	case ctx.Err() != nil:
		return AppBuildIdentity{Unknown: true, Reason: "run was cancelled before the app build was read again"}, nil
	case closing.Err() != nil:
		return AppBuildIdentity{}, fmt.Errorf("app build directory could not be read again within the timeout: %w", closing.Err())
	}
	return AppBuildIdentity{}, err
}

func digestAppBuildDir(ctx context.Context, dir string) (AppBuildIdentity, error) {
	if dir == "" {
		return AppBuildIdentity{Unknown: true, Reason: "no app build directory configured"}, nil
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return AppBuildIdentity{Unknown: true, Reason: "app build directory not found: " + dir}, nil
	}
	var rels []string
	var unbindable string
	files := map[string]string{}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			unbindable = rel
			return filepath.SkipAll
		}
		digest, err := digestFileContext(ctx, path)
		if err != nil {
			return err
		}
		rels = append(rels, rel)
		files[rel] = digest
		return nil
	})
	if err != nil {
		return AppBuildIdentity{}, err
	}
	if unbindable != "" {
		return AppBuildIdentity{Unknown: true, Reason: "app build entry is not a regular file: " + unbindable}, nil
	}
	if len(rels) == 0 {
		return AppBuildIdentity{Unknown: true, Reason: "app build directory is empty: " + dir}, nil
	}
	sort.Strings(rels)
	h := sha256.New()
	for _, rel := range rels {
		io.WriteString(h, rel)
		io.WriteString(h, "=")
		io.WriteString(h, files[rel])
		io.WriteString(h, "\n")
	}
	return AppBuildIdentity{Digest: hex.EncodeToString(h.Sum(nil))}, nil
}
