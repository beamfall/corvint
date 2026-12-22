// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/doccorpus"
)

// rcfTree maps every path under dir to its mode and, for a file, its digest.
func rcfTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		tree[path] = info.Mode().String()
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			tree[path] += " " + doccorpus.Digest(raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// RCF-V1-008: a run directory that holds anything the preparation did not make is refused before any
// change: HEAD, its branch and every file, those inside .git included, stay as they were, and the
// refusal proposes another directory, not a removal.
func TestRCFV1008PrepareRefusesWhatItDidNotMake(t *testing.T) {
	source, repo := rcfFixtureRepository(t, "full")
	repo.URL, repo.Scopes = source, []string{"proof.go"}
	clone := func(t *testing.T, dir string) {
		cemGit(t, source, "clone", "-q", source, filepath.Join(dir, "fixture"))
		cemGit(t, filepath.Join(dir, "fixture"), "checkout", "-q", "-B", "mine")
	}
	prepare := func(repositories ...rcfRepository) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if _, err := rcfPrepare(dir, repositories, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	write := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { cemWrite(t, dir, name, "mine\n") }
	}
	for _, test := range []struct {
		name, want string
		setup      []func(*testing.T, string)
	}{
		{"clean checkout", "did not make this directory", []func(*testing.T, string){clone}},
		{"checkout with an untracked file", "did not make this directory", []func(*testing.T, string){clone, write("fixture/note.txt")}},
		{"report", "did not make this directory", []func(*testing.T, string){write("report.json")}},
		{"configuration", "did not make this directory", []func(*testing.T, string){write("config.json")}},
		{"foreign marker", "was not written by make rcf-qualify", []func(*testing.T, string){write(rcfMarker)}},
		{"configuration changed later", "config.json is not the file", []func(*testing.T, string){prepare(repo), write("config.json")}},
		{"checkout replaced later", "is not a checkout make rcf-qualify made", []func(*testing.T, string){prepare(repo), func(t *testing.T, dir string) {
			if err := os.RemoveAll(filepath.Join(dir, "fixture")); err != nil {
				t.Fatal(err)
			}
		}, clone}},
		{"branch in its own checkout", "is on a branch", []func(*testing.T, string){prepare(repo), func(t *testing.T, dir string) {
			cemGit(t, filepath.Join(dir, "fixture"), "checkout", "-q", "-b", "mine")
		}}},
		{"commit in its own checkout", "did not check out", []func(*testing.T, string){prepare(repo), func(t *testing.T, dir string) {
			cemGit(t, filepath.Join(dir, "fixture"), "commit", "-q", "--allow-empty", "-m", "mine")
		}}},
		{"untracked file in its own checkout", "has local changes", []func(*testing.T, string){prepare(repo), write("fixture/note.txt")}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, setup := range test.setup {
				setup(t, dir)
			}
			before := rcfTree(t, dir)
			_, err := rcfPrepare(dir, []rcfRepository{repo}, nil)
			if after := rcfTree(t, dir); !maps.Equal(before, after) { // .git/HEAD and the refs included
				for path := range after {
					if before[path] != after[path] {
						t.Errorf("changed or added: %s", path)
					}
				}
				for path := range before {
					if _, ok := after[path]; !ok {
						t.Errorf("removed: %s", path)
					}
				}
			}
			if err == nil {
				t.Fatal("the directory was accepted")
			}
			for _, want := range []string{test.want, "nothing was changed", "a new or empty directory"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal lacks %q: %v", want, err)
				}
			}
			if strings.Contains(err.Error(), "remove") {
				t.Errorf("refusal proposes a removal: %v", err)
			}
		})
	}
}

// RCF-V1-008: a run that stopped between marking a checkout and git init is finished by the next
// one, and an earlier report is kept under another name.
func TestRCFV1008PrepareResumesItsOwnDirectory(t *testing.T) {
	source, repo := rcfFixtureRepository(t, "full")
	repo.URL, repo.Scopes = source, []string{"proof.go"}
	dir := t.TempDir()
	cemWrite(t, dir, rcfMarker, rcfMarkerText)
	cemWrite(t, dir, "fixture/.git/"+rcfMarker, rcfMarkerText)
	for _, content := range []string{"first\n", "second\n"} {
		cemWrite(t, dir, "report.json", content)
		if _, err := rcfPrepare(dir, []rcfRepository{repo}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"report.1.json": "first\n", "report.2.json": "second\n"} {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(raw) != want {
			t.Errorf("%s: %q, %v", name, raw, err)
		}
	}
	if head := cemGit(t, filepath.Join(dir, "fixture"), "rev-parse", "HEAD"); head != repo.Commit {
		t.Errorf("HEAD %s, want %s", head, repo.Commit)
	}
}
