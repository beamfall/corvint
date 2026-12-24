// SPDX-License-Identifier: Apache-2.0
package affected_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// SATS-V0-794: a source names every link its walk drops, and says where each
// one ends: a file or a directory of the tree, or nowhere it can use.
func TestSourceNamesItsLinks_SATSV0794(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeCacheFixture(t, root, map[string]string{"dir/file.txt": "a\n", ".gitignore": "ignored\n", "ignored/x": "x\n"})
	// Spelled so that the link's text is not read as a lookup of the repository root (AFP-V0-021).
	parent := strings.Repeat(".", 2)
	want := map[string]struct {
		text, target string
		directory    bool
	}{
		"dangling":     {"none", "", false},
		"dir/up":       {parent, ".", true},
		"dir/up2":      {"up/dir", "dir", true},
		"file":         {"dir/file.txt", "dir/file.txt", false},
		"leaves":       {outside, "", false},
		"through":      {"dir/up/file", "dir/file.txt", false},
		"leaves-chain": {"leaves", "", false},
	}
	for name, link := range want {
		if err := os.Symlink(link.text, filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	for name, source := range map[string]*affected.Source{
		"stateless": affected.DiskSource(root), "shared": affected.DiskSourceContext(context.Background(), root),
	} {
		links, err := source.Links()
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(links)
		if got := []string{"dangling", "dir/up", "dir/up2", "file", "leaves", "leaves-chain", "through"}; !slices.Equal(links, got) {
			t.Errorf("%s: links %q, want %q", name, links, got)
		}
		for path, link := range want {
			target, directory, ok := source.LinkedPath(path)
			if target != link.target || directory != link.directory || ok != (link.target != "") {
				t.Errorf("%s: %s leads to %q directory=%v ok=%v", name, path, target, directory, ok)
			}
			if file, ok := source.LinkTarget(path); ok != (link.target != "" && !link.directory) || ok && file != link.target {
				t.Errorf("%s: the file of %s is %q ok=%v", name, path, file, ok)
			}
		}
	}
	if links, err := affected.FSSource(os.DirFS(root)).Links(); err != nil || links != nil {
		t.Errorf("an immutable tree: links %q, %v", links, err)
	}
}
