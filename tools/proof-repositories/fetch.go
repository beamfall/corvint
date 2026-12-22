// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// checkLockfiles compares every hashed dependency file with the checkout. A
// path that is not a regular file inside root is a mismatch.
func checkLockfiles(root string, m manifest) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	for _, l := range m.Lockfiles {
		name := filepath.FromSlash(l.Path)
		st, err := dir.Lstat(name)
		if err != nil {
			return refuse("pin-mismatch", "%s: %v", l.Path, err)
		}
		if !st.Mode().IsRegular() {
			return refuse("pin-mismatch", "%s is not a regular file", l.Path)
		}
		f, err := dir.Open(name)
		if err != nil {
			return refuse("pin-mismatch", "%s: %v", l.Path, err)
		}
		body, err := boundedReadAll(f, l.Path)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		if got := sha(body); got != l.SHA256 {
			return refuse("pin-mismatch", "%s is %s, the manifest pins %s", l.Path, got, l.SHA256)
		}
	}
	return nil
}

// verifyCheckout refuses a checkout that is not the manifest's pin.
func verifyCheckout(ctx context.Context, root string, m manifest) error {
	if err := checkHead(ctx, root, m.Repository.SHA); err != nil {
		return err
	}
	if err := checkLockfiles(root, m); err != nil {
		return err
	}
	return checkUnmodified(ctx, root)
}

func checkHead(ctx context.Context, root, want string) error {
	head, err := git(ctx, root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	if head != want {
		return refuse("pin-mismatch", "the checkout is at %s, the pin is %s", head, want)
	}
	return nil
}

func checkUnmodified(ctx context.Context, root string) error {
	dirty, err := git(ctx, root, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if dirty != "" {
		return refuse("pin-mismatch", "tracked files differ from the pin: %.200s", dirty)
	}
	return nil
}

// fetchPin fetches one commit into a new directory and verifies it. It
// executes nothing from the repository, and leaves no directory on a refusal.
func fetchPin(ctx context.Context, m manifest, from, dest string) (err error) {
	if err := os.Mkdir(dest, 0o755); errors.Is(err, os.ErrExist) { //nolint:gosec // G301: a checkout of a public repository, no secrets inside
		return refuse("destination-exists", "%s exists", dest)
	} else if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dest))
		}
	}()
	if _, err := git(ctx, dest, "init", "--quiet"); err != nil {
		return err
	}
	if _, err := git(ctx, dest, "fetch", "--quiet", "--depth", "1", "--no-tags", "--", from, m.Repository.SHA); err != nil {
		return refuse("pin-unavailable", "%s at %s: %v", m.Repository.Slug, m.Repository.SHA, err)
	}
	if _, err := git(ctx, dest, "checkout", "--quiet", "--detach", m.Repository.SHA); err != nil {
		return err
	}
	return verifyCheckout(ctx, dest, m)
}
