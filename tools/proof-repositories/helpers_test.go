// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testDay     = "2026-12-22"
	testSource  = "https://api.example.invalid/fixture"
	fixtureSeed = "0123456789abcdef0123456789abcdef01234567"
)

// wantRefusal fails unless err carries the refusal code and names each part.
func wantRefusal(t *testing.T, err error, code string, parts ...string) {
	t.Helper()
	var r *refusal
	if !errors.As(err, &r) || r.Code != code {
		t.Fatalf("got %v, want refusal %s", err, code)
	}
	for _, p := range parts {
		if !strings.Contains(r.Detail, p) {
			t.Fatalf("refusal %q does not name %q", err, p)
		}
	}
}

func number(v float64) observation {
	return observation{Status: observed, Value: &v, Method: "fixture", Source: testSource, Date: testDay}
}

// suite is a suite time of 20 runs that each took v minutes.
func suite(v float64) suiteTime {
	s := suiteTime{observation: number(v), Workflow: "test.yml", Count: 20}
	for i := range s.Count {
		s.Runs = append(s.Runs, suiteRun{ID: int64(100 - i), Attempt: 1, Event: "push",
			CreatedAt: fmt.Sprintf("2026-12-21T10:%02d:00Z", 59-i), Commit: strings.Repeat("c", 40), Minutes: v})
	}
	return s
}

func text(v string) observation {
	return observation{Status: observed, Text: v, Method: "fixture", Source: testSource, Date: testDay}
}

func unread(status, reason string) observation { return observation{Status: status, Reason: reason} }

func untouchedFixture() *untouched {
	return &untouched{Result: resultUntouched, Searches: []search{{Scope: "fixture", Query: "fixture/x", Date: testDay, Matches: []match{}}}}
}

func testRule() rule {
	return rule{
		Profile: ruleProfile, Licences: []string{"MIT", "Apache-2.0", "BSD-2-Clause", "BSD-3-Clause"},
		MinTests: 500, MaxSuiteMinutes: 30, SuiteTime: suiteRule, MinGreenRatePercent: 85, GreenRateWindowDays: 90,
		MinMergedPullRequests: 100, MergedPullRequestWindowMonths: 12, PlaywrightRequiresRunningApp: true,
		Named: map[string]string{
			"go": "fixture/go", "vitest": "fixture/vitest", "jest": "fixture/jest", "playwright": "fixture/playwright",
			"pytest": "fixture/pytest", "rspec": "fixture/rspec", "minitest": "fixture/minitest",
		},
	}
}

func testManifest(runner string) manifest {
	m := manifest{Profile: manifestProfile, Role: "named", Runner: runner, Alternates: []string{}, Notes: []string{}}
	m.Repository = pin{Slug: "fixture/" + runner, URL: "https://github.com/fixture/" + runner, SHA: strings.Repeat("a", 40), CommitDate: testDay}
	m.Lockfiles = []lockfile{{Path: "deps.lock", Kind: "lockfile", SHA256: strings.Repeat("b", 64)}}
	m.Toolchains = []toolchain{{Name: runner, Version: "1.0.0", Source: testSource}}
	m.ImageDigest = unread(notObserved, "fixture")
	m.Measured = measurements{
		Licence: text("MIT"), Tests: number(900), SuiteMinutes: suite(12), MergedPullRequests: number(300),
		GreenRate: greenRate{Status: observed, Workflow: "test.yml", Successful: 160, Completed: 180, Percent: 88.9,
			WindowStart: "2026-09-24", WindowEnd: testDay, Source: testSource, Date: testDay},
	}
	if runner == "playwright" {
		build, app := unread(notObserved, "fixture"), text("yes")
		m.BrowserBuild, m.Measured.RunningApp = &build, &app
	}
	return m
}

func testEntry(family string, n string) poolEntry {
	slug := "fixture/" + family + "-" + n
	return poolEntry{Slug: slug, URL: "https://github.com/" + slug, Runner: families[familyIndex(family)].Runners[0],
		Licence: text("MIT"), MergedPullRequests: number(300), Untouched: untouchedFixture(), Notes: []string{}}
}

func testPool(family string) pool {
	p := pool{Profile: poolProfile, Family: family, Fixture: true}
	for _, n := range []string{"e", "a", "d", "b", "c"} {
		p.Entries = append(p.Entries, testEntry(family, n))
	}
	return p
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeHashed writes v and its hash file.
func writeHashed(t *testing.T, path string, v any) {
	t.Helper()
	writeJSON(t, path, v)
	if err := writeHashFile(path); err != nil {
		t.Fatal(err)
	}
}

// writePools writes four fixture pools, changed by edit, without sealing them.
func writePools(t *testing.T, dir string, edit func(*pool)) {
	t.Helper()
	for _, f := range families {
		p := testPool(f.Name)
		if edit != nil {
			edit(&p)
		}
		writeJSON(t, poolPath(dir, f.Name), p)
	}
}

func sealedPools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writePools(t, dir, nil)
	if _, err := sealPools(context.Background(), dir, testRule(), nil); err != nil {
		t.Fatal(err)
	}
	return dir
}

// poolsIn reads the sealed pools in dir.
func poolsIn(t *testing.T, dir string) []pool {
	t.Helper()
	ps, err := loadPools(boundedRead, dir)
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

// writeWithout writes v as JSON without the field at path, or with it null.
// A path names object keys; a list on the way is entered at its first item.
func writeWithout(t *testing.T, file string, v any, path string, null bool) {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	keys := strings.Split(path, ".")
	at := doc
	for _, k := range keys[:len(keys)-1] {
		next := at[k]
		if list, ok := next.([]any); ok {
			next = list[0]
		}
		at = next.(map[string]any)
	}
	last := keys[len(keys)-1]
	if _, ok := at[last]; !ok {
		t.Fatalf("the document has no %s", path)
	}
	if delete(at, last); null {
		at[last] = nil
	}
	writeJSON(t, file, doc)
}

// cli runs one command line and returns its exit code and output.
func cli(args ...string) (int, string) {
	var out bytes.Buffer
	code := run(context.Background(), args, &out)
	return code, out.String()
}

// gitRepo is a synthetic Git repository in a temporary directory.
type gitRepo struct {
	t    *testing.T
	root string
}

func newGitRepo(t *testing.T) gitRepo {
	t.Helper()
	r := gitRepo{t, t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	// A fetch of a bare SHA from a local path needs this on older servers.
	r.git("config", "uploadpack.allowAnySHA1InWant", "true")
	return r
}

func (r gitRepo) git(args ...string) string {
	r.t.Helper()
	out, err := git(context.Background(), r.root, args...)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

func (r gitRepo) write(name, body string) {
	r.t.Helper()
	path := filepath.Join(r.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r gitRepo) commit(message string) string {
	r.t.Helper()
	r.git("add", "--all")
	r.git("commit", "--quiet", "-m", message)
	return r.git("rev-parse", "HEAD")
}
