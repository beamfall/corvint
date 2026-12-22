// SPDX-License-Identifier: Apache-2.0

package golang_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// lowerIncludedBound keeps these trees small: the walks compare against the
// bound and do nothing else with it, and
// TestBoundedSubtreeAtTheShippedBound_AFPV0008 covers its real value.
func lowerIncludedBound(t *testing.T) {
	t.Helper()
	saved := affected.IncludedDirectoryBound
	affected.IncludedDirectoryBound = 40
	t.Cleanup(func() { affected.IncludedDirectoryBound = saved })
}

// boundedNoGoTree is a repository with no Go source whose hidden `.build`
// subtree, like a warm SwiftPM build directory, exceeds the per-subtree
// IncludedDirectoryBound. late, when set, is a file placed after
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
	for index := 0; index < affected.IncludedDirectoryBound; index++ {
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
	lowerIncludedBound(t)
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
	lowerIncludedBound(t)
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
	lowerIncludedBound(t)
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

// boundedGoTree is boundedNoGoTree in a repository with a Go module: core and
// its importer app, an unrelated other, and Go inside a hidden directory the
// bounded walk does reach.
func boundedGoTree(late string) map[string]string {
	files := boundedNoGoTree(late)
	for name, content := range map[string]string{
		"go.mod":              "module example.test/bounded\n\ngo 1.27.0\n",
		"core/core.go":        "package core\n",
		"core/core_test.go":   "package core\n",
		"app/app.go":          "package app\n\nimport _ \"example.test/bounded/core\"\n",
		"app/app_test.go":     "package app\n",
		"other/other.go":      "package other\n",
		"other/other_test.go": "package other\n",
		".build/a/seen.go":    "package a\n",
	} {
		files[name] = content
	}
	return files
}

// AFP-V0-008, V1-5822: with Go observed, a bounded subtree is still exact when a
// complete walk claims only the files the bounded walk saw. A package whose
// source the bound hid, even one that imports the changed package, keeps the
// frontier and so the full plan.
func TestBoundedSubtreeWithObservedGoIsExact_AFPV0008(t *testing.T) {
	lowerIncludedBound(t)
	importer := "package late\n\nimport _ \"example.test/bounded/core\"\n"
	for _, tc := range []struct {
		name, late, content string
		exact               bool
	}{
		{name: "nothing hidden", exact: true},
		{name: "importer past the bound", late: ".build/zz/late.go", content: importer},
		{name: "module past the bound", late: ".build/zz/go.mod", content: "module example.test/late\n"},
	} {
		files := boundedGoTree(tc.late)
		if tc.late != "" {
			files[tc.late] = tc.content
		}
		check := func(t *testing.T, graph *affected.Graph) {
			t.Helper()
			plan := affected.Select(graph, []string{"core/core.go"})
			if slices.ContainsFunc(plan.Unknown, isWalkBounded) == tc.exact {
				t.Fatalf("exact=%t unknown=%v", tc.exact, plan.Unknown)
			}
			if !tc.exact {
				if plan.Scope != affected.ScopeUnknown {
					t.Fatalf("scope=%s", plan.Scope)
				}
				return
			}
			selected := plan.SelectedTests()
			for _, want := range []string{"core/core_test.go", "app/app_test.go"} {
				if !slices.Contains(selected, want) {
					t.Fatalf("selected=%v lacks %s", selected, want)
				}
			}
			if plan.Scope != affected.ScopeBounded || slices.Contains(selected, "other/other_test.go") {
				t.Fatalf("scope=%s selected=%v unknown=%v", plan.Scope, selected, plan.Unknown)
			}
		}
		t.Run(tc.name+"/disk", func(t *testing.T) {
			graph, err := affected.Build(context.Background(), writeTree(t, files), golang.New())
			if err != nil {
				t.Fatal(err)
			}
			check(t, graph)
		})
		t.Run(tc.name+"/fs", func(t *testing.T) {
			result, err := golang.New().UnitsSource(affected.FSSource(mapFS(files)))
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) == tc.exact {
				t.Fatalf("exact=%t frontier=%v", tc.exact, result.Frontier)
			}
		})
	}
}

// AFP-V0-008, V1-5822: with a subtree bounded, a symlinked Go name is a finding
// when the repository has Go, past the bound and also where the bounded walk
// did reach, because that walk drops a link silently.
func TestBoundedSubtreeSymlinkWithObservedGoKeepsTheFrontier_AFPV0008(t *testing.T) {
	lowerIncludedBound(t)
	for _, link := range []string{".build/zz/late.go", "core/link.go"} {
		t.Run(filepath.Base(link), func(t *testing.T) {
			files := boundedGoTree("")
			files[filepath.ToSlash(filepath.Dir(link))+"/target.txt"] = "package late\n"
			root := writeTree(t, files)
			if err := os.Symlink("target.txt", filepath.Join(root, filepath.FromSlash(link))); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			result, err := golang.New().Units(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) {
				t.Fatalf("frontier=%v", result.Frontier)
			}
		})
	}
}

// AFP-V0-008, V1-5822: past the bound, only a Go name or a directory has to be
// nameable. An unrelated file no unit can name leaves the view exact.
func TestBoundedSubtreeWithUnnameableEntries_AFPV0008(t *testing.T) {
	lowerIncludedBound(t)
	for _, tc := range []struct {
		name, late string
		exact      bool
	}{
		{name: "unrelated file", late: `build/zz/a\b.txt`, exact: true},
		{name: "unrelated hidden file", late: `.build/zz/a\b.txt`, exact: true},
		{name: "Go file", late: `build/zz/a\b.go`},
		{name: "hidden Go file", late: `.build/zz/a\b.go`},
		{name: "Go file in an unnameable directory", late: `build/zz/a\b/late.go`},
		{name: "unnameable directory without Go", late: `build/zz/a\b/keep.txt`},
		{name: "hidden unnameable directory without Go", late: `.build/zz/a\b/keep.txt`},
	} {
		files := map[string]string{"Package.swift": "// swift-tools-version:5.9\n", tc.late: ""}
		for index := 0; index < affected.IncludedDirectoryBound; index++ {
			files[fmt.Sprintf("%s/checkouts/entry-%05d", strings.SplitN(tc.late, "/", 2)[0], index)] = ""
		}
		check := func(t *testing.T, result affected.Result, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) == tc.exact {
				t.Fatalf("exact=%t frontier=%v", tc.exact, result.Frontier)
			}
		}
		t.Run(tc.name+"/disk", func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("a backslash separates path components on windows")
			}
			result, err := golang.New().Units(context.Background(), writeTree(t, files))
			check(t, result, err)
		})
		t.Run(tc.name+"/fs", func(t *testing.T) {
			result, err := golang.New().UnitsSource(affected.FSSource(mapFS(files)))
			check(t, result, err)
		})
	}
}

// AFP-V0-008, V1-5822: a directory past the bound that cannot be listed may hold
// Go, so it keeps the frontier.
func TestBoundedSubtreeWithUnreadableDirectoryKeepsTheFrontier_AFPV0008(t *testing.T) {
	lowerIncludedBound(t)
	root := writeTree(t, boundedGoTree(""))
	sealed := filepath.Join(root, ".build", "zz")
	if err := os.Chmod(sealed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sealed, 0o700) })
	if _, err := os.ReadDir(sealed); err == nil {
		t.Skip("this user or platform can list a directory without permission bits")
	}
	result, err := golang.New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) {
		t.Fatalf("frontier=%v", result.Frontier)
	}
}

// AFP-V0-008, V1-5822: the shipped bound is 20,000 entries. The tree is in memory,
// so its size costs no disk writes.
func TestBoundedSubtreeAtTheShippedBound_AFPV0008(t *testing.T) {
	if affected.MaxIncludedDirectoryEntries != 20_000 || affected.IncludedDirectoryBound != affected.MaxIncludedDirectoryEntries {
		t.Fatalf("bound=%d applied=%d, want 20000", affected.MaxIncludedDirectoryEntries, affected.IncludedDirectoryBound)
	}
	for _, tc := range []struct {
		late  string
		exact bool
	}{
		{late: "", exact: true},
		{late: ".build/zz/late.go", exact: false},
	} {
		result, err := golang.New().UnitsSource(affected.FSSource(mapFS(boundedGoTree(tc.late))))
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) == tc.exact {
			t.Fatalf("late=%q exact=%t frontier=%v", tc.late, tc.exact, result.Frontier)
		}
	}
}

// AFP-V0-008, V1-5822: a linked checkout both walks skip does not defeat the proof,
// and one the bound hid does, because its module manifest was never observed.
func TestBoundedSubtreeBesideALinkedCheckout_AFPV0008(t *testing.T) {
	lowerIncludedBound(t)
	for _, tc := range []struct {
		lane  string
		exact bool
	}{
		{lane: ".build/a/lane", exact: true},
		{lane: ".build/zz/lane", exact: false},
	} {
		t.Run(filepath.Base(filepath.Dir(tc.lane)), func(t *testing.T) {
			root, err := filepath.EvalSymlinks(writeTree(t, map[string]string{
				"go.mod":       "module example.test/bounded\n\ngo 1.27.0\n",
				"core/core.go": "package core\n",
			}))
			if err != nil {
				t.Fatal(err)
			}
			git := func(args ...string) {
				t.Helper()
				command := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.test", "-c", "commit.gpgsign=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)...)
				command.Dir = root
				command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
				if output, err := command.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, output)
				}
			}
			git("init", "-q")
			git("add", ".")
			git("commit", "-qm", "initial")
			git("worktree", "add", "-q", "--detach", tc.lane, "HEAD")
			for index := 0; index < affected.IncludedDirectoryBound; index++ {
				name := filepath.Join(root, ".build", "checkouts", fmt.Sprintf("entry-%05d", index))
				if index == 0 {
					if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(name, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			result, err := golang.New().UnitsSource(affected.DiskSourceContext(context.Background(), root))
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(result.Frontier, golang.FrontierIncludedDirectoryWalkBounded) == tc.exact {
				t.Fatalf("exact=%t frontier=%v", tc.exact, result.Frontier)
			}
		})
	}
}
