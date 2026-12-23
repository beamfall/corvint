// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// agentTopLevel is the working tree holding directory, or empty when no directory above it
// holds a .git entry.
func agentTopLevel(ctx context.Context, directory string) (string, error) {
	directory, err := normalizeRoot(directory)
	if err != nil {
		return "", err
	}
	for parent := directory; ; parent = filepath.Dir(parent) {
		if _, err := os.Lstat(filepath.Join(parent, ".git")); err == nil {
			break
		}
		if parent == filepath.Dir(parent) {
			return "", nil
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	output, err := agentGit(ctx, git, directory, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return normalizeRoot(strings.TrimSuffix(string(output), "\n"))
}
