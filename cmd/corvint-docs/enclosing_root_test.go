package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A stray empty .git directory above an operand is not named as its repository.
func TestEnclosingRepositoryRootSkipsAnEmptyGitDirectory(t *testing.T) {
	top := t.TempDir()
	stray := filepath.Join(top, "stray")
	leaf := filepath.Join(stray, "leaf")
	for _, directory := range []string{filepath.Join(top, ".git"), filepath.Join(stray, ".git"), leaf} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(top, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := enclosingRepositoryRoot(leaf); got != top {
		t.Fatalf("enclosing root %q, want %q", got, top)
	}
	if err := os.Remove(filepath.Join(stray, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stray, ".git"), []byte("gitdir: elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := enclosingRepositoryRoot(leaf); got != stray {
		t.Fatalf("linked worktree root %q, want %q", got, stray)
	}
}
