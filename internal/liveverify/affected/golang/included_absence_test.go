// SPDX-License-Identifier: Apache-2.0

package golang_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// boundedNoGoTree is a repository with no Go source whose hidden `.build`
// subtree, like a warm SwiftPM build directory, exceeds the per-subtree
// MaxIncludedDirectoryEntries bound. late, when set, is a file placed after
// every filler entry, so the bounded walk never reaches it.
func boundedNoGoTree(late string) map[string]string {
	files := map[string]string{
		"Package.swift":            "// swift-tools-version:5.9\n",
		"Sources/App/App.swift":    "struct App {}\n",
		"Tests/AppTests/T.swift":   "import XCTest\n",
		".build/debug/description": "warm\n",
		// .build/zz exists before any late file so that adding one changes
		// only zz's listing, which only the absence walk stamps.
		".build/zz/keep.txt": "",
	}
	for index := 0; index < affected.MaxIncludedDirectoryEntries; index++ {
		files[fmt.Sprintf(".build/checkouts/entry-%05d", index)] = ""
	}
	if late != "" {
		files[late] = "package late\n"
	}
	return files
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func mapFS(files map[string]string) fstest.MapFS {
	tree := fstest.MapFS{}
	for name, content := range files {
		tree[name] = &fstest.MapFile{Data: []byte(content), Mode: 0o600}
	}
	return tree
}

// AFP-V0-008, V1-5793: a bounded included subtree that holds no file named like Go
// in a repository with no Go source is an exact empty view, on disk and on an
// immutable source; a Go-named file the bounded walk skipped keeps the
// frontier.
func TestBoundedSubtreeWithoutGoNamesIsExact_AFPV0008(t *testing.T) {
	for _, tc := range []struct {
		name     string
		late     string
		frontier bool
	}{
		{name: "no Go anywhere", frontier: false},
		{name: "Go source past the bound", late: ".build/zz/late.go", frontier: true},
		{name: "go.mod past the bound", late: ".build/zz/go.mod", frontier: true},
	} {
		files := boundedNoGoTree(tc.late)
		want := []string(nil)
		if tc.frontier {
			want = []string{golang.FrontierIncludedDirectoryWalkBounded}
		}
		t.Run(tc.name+"/disk", func(t *testing.T) {
			root := writeTree(t, files)
			result, err := golang.New().Units(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Units) != 0 || !slices.Equal(result.Frontier, want) {
				t.Fatalf("units=%d frontier=%v want %v", len(result.Units), result.Frontier, want)
			}
		})
		t.Run(tc.name+"/fs", func(t *testing.T) {
			result, err := golang.New().UnitsSource(affected.FSSource(mapFS(files)))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Units) != 0 || !slices.Equal(result.Frontier, want) {
				t.Fatalf("units=%d frontier=%v want %v", len(result.Units), result.Frontier, want)
			}
		})
	}
}

// AFP-V0-008, V1-5793: a cached graph that relied on the absence proof is pinned to
// the listings that proof read, so a Go file added past the bound is seen.
func TestCachedAbsenceIsInvalidatedByALateGoFile_AFPV0008(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the graph cache pins change times only on darwin and linux (AFP-V0-392)")
	}
	saved := affected.GraphCacheRacyWindow
	affected.GraphCacheRacyWindow = 0
	t.Cleanup(func() { affected.GraphCacheRacyWindow = saved })
	root := writeTree(t, boundedNoGoTree(""))
	// BuildCached creates this directory 0700; t.TempDir itself may be
	// group-writable, which the cache refuses (V1-3521).
	cacheDir := filepath.Join(t.TempDir(), "graph-cache")
	if _, outcome, err := affected.BuildCached(context.Background(), root, cacheDir, "test-identity", golang.New()); err != nil || !outcome.Stored {
		t.Fatalf("first build: outcome=%+v err=%v", outcome, err)
	}
	graph, outcome, err := affected.BuildCached(context.Background(), root, cacheDir, "test-identity", golang.New())
	if err != nil || !outcome.Hit {
		t.Fatalf("second build missed the cache: outcome=%+v err=%v", outcome, err)
	}
	if plan := affected.Select(graph, []string{"Sources/App/App.swift"}); slices.ContainsFunc(plan.Unknown, isWalkBounded) {
		t.Fatalf("absence proof kept the frontier: %v", plan.Unknown)
	}
	late := filepath.Join(root, ".build", "zz", "late.go")
	if err := os.MkdirAll(filepath.Dir(late), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(late, []byte("package late\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	graph, outcome, err = affected.BuildCached(context.Background(), root, cacheDir, "test-identity", golang.New())
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Hit {
		t.Fatalf("stale cache hit after a Go file appeared past the bound: %+v", outcome)
	}
	if plan := affected.Select(graph, []string{"Sources/App/App.swift"}); !slices.ContainsFunc(plan.Unknown, isWalkBounded) {
		t.Fatalf("late Go file lost the frontier: %v", plan.Unknown)
	}
}

func isWalkBounded(unknown affected.Unknown) bool {
	return unknown.Reason == affected.UnknownLanguageFrontier && unknown.Detail == golang.FrontierIncludedDirectoryWalkBounded
}

// AFP-V0-008, V1-5793: a symlinked .go file or go.mod past the bound is a file the
// Go toolchain reads through the link, so the absence proof keeps the frontier.
func TestBoundedSubtreeSymlinkedGoNamesKeepTheFrontier_AFPV0008(t *testing.T) {
	for _, late := range []string{".build/zz/late.go", ".build/zz/go.mod"} {
		t.Run(filepath.Base(late), func(t *testing.T) {
			files := boundedNoGoTree("")
			// The link target has no Go-like name, so only the link's own
			// name can reveal the file.
			files[".build/zz/target.txt"] = "package late\n"
			root := writeTree(t, files)
			if err := os.Symlink("target.txt", filepath.Join(root, filepath.FromSlash(late))); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			result, err := golang.New().Units(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{golang.FrontierIncludedDirectoryWalkBounded}
			if len(result.Units) != 0 || !slices.Equal(result.Frontier, want) {
				t.Fatalf("units=%d frontier=%v want %v", len(result.Units), result.Frontier, want)
			}
		})
	}
}
