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
		{"absolute path joins under the script directory", root, filepath.ToSlash(outside), false},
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
	// An absolute symlink whose target stays under root still reads.
	inLink := filepath.Join(root, "out", "in.js.map")
	if err := os.Symlink(filepath.Join(root, "maps", "a.js.map"), inLink); err != nil {
		t.Fatal(err)
	}
	sm, _, err = readSourceMap(root, script, []byte("//# sourceMappingURL=in.js.map"))
	if err != nil || sm == nil {
		t.Fatalf("absolute in-root symlink refused: %+v %v", sm, err)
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

// TestAddLCOVBoundsMaps covers V1-5782 for LCOV: an SF script under base
// counts through a map under base, one outside base still counts through the
// map beside it, and a map named outside base is not read, so the script
// counts as itself.
func TestAddLCOVBoundsMaps(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	writeFile(t, filepath.Join(root, "a.ts"), "x\n")
	writeFile(t, filepath.Join(root, "out", "a.js"), "x\n//# sourceMappingURL=a.js.map\n")
	writeFile(t, filepath.Join(root, "out", "a.js.map"), `{"version":3,"sources":["../a.ts"],"mappings":"AAAA"}`)
	writeFile(t, filepath.Join(root, "out", "esc.js"), "x\n//# sourceMappingURL=../../outside/a.js.map\n")
	writeFile(t, filepath.Join(base, "outside", "a.js"), "x\n//# sourceMappingURL=a.js.map\n")
	writeFile(t, filepath.Join(base, "outside", "a.js.map"), `{"version":3,"sources":["../repo/a.ts"],"mappings":"AAAA"}`)
	cases := []struct {
		sf, want string
	}{{"out/a.js", "a.ts"}, {"../outside/a.js", "a.ts"}, {"out/esc.js", "out/esc.js"}}
	// A symlinked SF file, as a workspace link puts in place, still reads; its
	// map resolves beside the link, as before (out/a.js.map). Refusing the
	// link would count out/linked.js as itself.
	if err := os.Symlink(filepath.Join(base, "outside", "a.js"), filepath.Join(root, "out", "linked.js")); err == nil {
		cases = append(cases, struct{ sf, want string }{"out/linked.js", "a.ts"})
	}
	for _, c := range cases {
		l := Lines{}
		if err := l.AddLCOV([]byte("SF:"+c.sf+"\nDA:1,1\nend_of_record\n"), root, RepoScope(root, nil)); err != nil {
			t.Fatal(err)
		}
		if len(l) != 1 || !l[c.want][1] {
			t.Fatalf("SF %s: got %v, want %s line 1", c.sf, l, c.want)
		}
	}
}
