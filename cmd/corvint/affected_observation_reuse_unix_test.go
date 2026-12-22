// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// AFP-V0-9952: `affected --base` prints the same bytes from a
// cold cache, from a warm one whose verdict reuses the plan's observation,
// and with no cache at all, before and after an edit of the tree.
func TestAFPV09952AffectedCachedPlanMatchesUncached(t *testing.T) {
	outcomes := observeAffectedCache(t)
	root, base := sliceFixture(t)
	useAffectedUserCacheDir(t, t.TempDir(), nil)
	for _, edit := range []struct{ name, body string }{
		{"a/a.go", "package a\n\nfunc A() int { return 2 }\n"},
		{"b/b_test.go", "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { _ = B(); _ = 1 }\n"},
		{"c/c.go", "package c\n\nimport \"example.test/m/a\"\n\nfunc C() int { return a.A() }\n"},
	} {
		path := filepath.Join(root, edit.name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(edit.body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, want, stderr, code := runAffectedCLI(t, root, "--base", base, "--no-cache")
		if code != 0 || len(want) == 0 {
			t.Fatalf("%s --no-cache: exit %d: %s", edit.name, code, stderr)
		}
		for _, hit := range []bool{false, true, true} {
			*outcomes = nil
			_, got, stderr, code := runAffectedCLI(t, root, "--base", base)
			if code != 0 || !bytes.Equal(got, want) {
				t.Fatalf("%s, hit %v: exit %d: %s\ngot  %s\nwant %s", edit.name, hit, code, stderr, got, want)
			}
			if len(*outcomes) != 1 || (*outcomes)[0].Hit != hit {
				t.Fatalf("%s: outcomes %+v, want one with hit %v", edit.name, *outcomes, hit)
			}
		}
	}
}
