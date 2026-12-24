// SPDX-License-Identifier: Apache-2.0
package affected_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
)

// AFP-V0-900: a graph cached for a tree outside every module is not served once a manifest appears
// above the root, and is served while none does.
func TestAFPV0900ManifestAboveTheRootInvalidatesTheCache(t *testing.T) {
	pinnable(t)
	for _, manifest := range []string{"go.mod", "go.work"} {
		t.Run(manifest, func(t *testing.T) {
			parent, cache := t.TempDir(), privateCacheDir(t)
			root := filepath.Join(parent, "repo")
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
			writeCacheFixture(t, root, map[string]string{"tests/copied_test.go": "package copied\n"})
			build := func() (*affected.Graph, affected.CacheOutcome) {
				t.Helper()
				graph, outcome, err := affected.BuildCached(context.Background(), root, cache, graphCacheIdentity, golang.New())
				if err != nil {
					t.Fatal(err)
				}
				return graph, outcome
			}
			if graph, outcome := build(); !outcome.Stored || slices.Contains(graph.Frontier(), golang.FrontierModulePath) {
				t.Fatalf("first build: %+v %v", outcome, graph.Frontier())
			}
			if _, outcome := build(); !outcome.Hit {
				t.Fatalf("second build is no hit: %+v", outcome)
			}
			if err := os.WriteFile(filepath.Join(parent, manifest), []byte("module example.test/parent\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if graph, outcome := build(); outcome.Hit || !slices.Contains(graph.Frontier(), golang.FrontierModulePath) {
				t.Fatalf("after the manifest: %+v %v", outcome, graph.Frontier())
			}
		})
	}
}

// AFP-V0-900: a root reached through a symbolic link has two chains of directories above it. Both
// are read, and a source with nothing above it proves nothing.
func TestAFPV0900AbsentAboveReadsBothPathsOfTheRoot(t *testing.T) {
	for _, test := range []struct {
		manifest string
		want     bool
	}{{"none.txt", true}, {"given/go.mod", false}, {"real/go.mod", false}, {"real/repo/go.mod", true}} {
		top := t.TempDir()
		writeCacheFixture(t, top, map[string]string{"real/held/repo/a.txt": "", "given/a.txt": "", "real/repo/a.txt": "", test.manifest: "module m\n"})
		if err := os.Symlink(filepath.Join(top, "real", "held"), filepath.Join(top, "given", "link")); err != nil {
			t.Skip(err)
		}
		root := filepath.Join(top, "given", "link", "repo")
		if got := affected.DiskSource(root).AbsentAbove("go.mod", "go.work"); got != test.want {
			t.Errorf("%s: absent above = %v, want %v", test.manifest, got, test.want)
		}
	}
	if affected.FSSource(os.DirFS(t.TempDir())).AbsentAbove("go.mod") {
		t.Error("a tree source proves absence above it")
	}
}
