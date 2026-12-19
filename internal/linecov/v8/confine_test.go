// SPDX-License-Identifier: Apache-2.0

package v8

import (
	"os"
	"path/filepath"
	"testing"
)

const testMap = `{"version":3,"sources":["a.ts"],"mappings":"AAAA"}`

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSourceMapConfined covers V1-5782: a sourceMappingURL comment is text in
// a script under analysis, so it may name a map under the repository root (or,
// with no root, under the script's directory) and nothing else. Every refused
// target holds a valid map, so a nil result proves it was not read.
func TestSourceMapConfined(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside", "secret.map")
	writeFile(t, outside, testMap)
	writeFile(t, filepath.Join(root, "out", "a.js.map"), testMap)
	writeFile(t, filepath.Join(root, "maps", "a.js.map"), testMap)
	script := filepath.Join(root, "out", "a.js")

	cases := []struct {
		name, root, url string
		want            bool
	}{
		{"sibling map", root, "a.js.map", true},
		{"sibling map without root", "", "a.js.map", true},
		{"map elsewhere under root", root, "../maps/a.js.map", true},
		{"map outside script dir without root", "", "../maps/a.js.map", false},
		{"parent escape", root, "../../outside/secret.map", false},
		{"absolute path", root, filepath.ToSlash(outside), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sm, _, err := readSourceMap(c.root, script, []byte("x\n//# sourceMappingURL="+c.url+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if got := sm != nil; got != c.want {
				t.Fatalf("map read = %v, want %v", got, c.want)
			}
		})
	}

	link := filepath.Join(root, "out", "link.js.map")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	sm, _, err := readSourceMap(root, script, []byte("//# sourceMappingURL=link.js.map"))
	if err != nil || sm != nil {
		t.Fatalf("symlink escape read: %+v %v", sm, err)
	}
}

// TestOptionsRootBoundsMaps covers V1-5782: Options.Root, which AddV8 uses, lets a
// script in the repository use a map elsewhere in it.
func TestOptionsRootBoundsMaps(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "maps", "a.js.map"), testMap)
	script := filepath.Join(root, "out", "a.js")
	for _, c := range []struct {
		root string
		want bool
	}{{root, true}, {"", false}} {
		sm, _, err := Options{Root: c.root}.sourceMap(script, []byte("x\n//# sourceMappingURL=../maps/a.js.map\n"))
		if err != nil || (sm != nil) != c.want {
			t.Fatalf("root %q: map %+v err %v, want map %v", c.root, sm, err, c.want)
		}
	}
}

// TestAddLCOVReadsOnlyUnderBase covers V1-5782: an SF file outside base is
// not read for a sourceMappingURL, so its map cannot count lines in base,
// while the same script under base still counts through its map.
func TestAddLCOVReadsOnlyUnderBase(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	writeFile(t, filepath.Join(root, "a.ts"), "x\n")
	writeFile(t, filepath.Join(root, "out", "a.js"), "x\n//# sourceMappingURL=a.js.map\n")
	writeFile(t, filepath.Join(root, "out", "a.js.map"), `{"version":3,"sources":["../a.ts"],"mappings":"AAAA"}`)
	writeFile(t, filepath.Join(base, "outside", "a.js"), "x\n//# sourceMappingURL=a.js.map\n")
	writeFile(t, filepath.Join(base, "outside", "a.js.map"), `{"version":3,"sources":["../repo/a.ts"],"mappings":"AAAA"}`)
	for _, c := range []struct {
		sf   string
		want int
	}{{"out/a.js", 1}, {"../outside/a.js", 0}} {
		l := Lines{}
		if err := l.AddLCOV([]byte("SF:"+c.sf+"\nDA:1,1\nend_of_record\n"), root, RepoScope(root, nil)); err != nil {
			t.Fatal(err)
		}
		if len(l) != c.want {
			t.Fatalf("SF %s: got %v, want %d files", c.sf, l, c.want)
		}
	}
}
