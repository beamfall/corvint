// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"strings"
	"testing"
)

func TestSealPools_PRR_V1_005_011(t *testing.T) {
	editPython := func(edit func(*pool)) func(*pool) {
		return func(p *pool) {
			if p.Family == "python" {
				edit(p)
			}
		}
	}
	for name, tc := range map[string]struct {
		edit func(*pool)
		code string
		part string
	}{
		"short pool":         {func(p *pool) { p.Entries = p.Entries[:4] }, "pool-too-small", "python"},
		"no search":          {func(p *pool) { p.Entries[1].Untouched = nil }, "untouched-search-missing", "fixture/python-a"},
		"empty search list":  {func(p *pool) { p.Entries[1].Untouched.Searches = nil }, "untouched-search-missing", "fixture/python-a"},
		"search undated":     {func(p *pool) { p.Entries[1].Untouched.Searches[0].Date = "" }, "untouched-search-missing", "fixture/python-a"},
		"touched":            {func(p *pool) { p.Entries[1].Untouched.Result = "touched" }, "touched-repository", "fixture/python-a"},
		"a fix keyed to it":  {func(p *pool) { p.Entries[1].Untouched.Searches[0].Matches = []match{{Path: "x", Kind: "fix"}} }, "touched-repository", "fixture/python-a"},
		"unclassified match": {func(p *pool) { p.Entries[1].Untouched.Searches[0].Matches = []match{{Path: "x", Kind: ""}} }, "touched-repository", "fixture/python-a"},
		"inactive":           {func(p *pool) { p.Entries[1].MergedPullRequests = number(99) }, "candidate-failed", "fixture/python-a"},
		"unlicensed":         {func(p *pool) { p.Entries[1].Licence = text("NOASSERTION") }, "candidate-failed", "fixture/python-a"},
		"unmeasured":         {func(p *pool) { p.Entries[1].MergedPullRequests = unread(notObserved, "x") }, "candidate-failed", "fixture/python-a"},
		"twice":              {func(p *pool) { p.Entries[1].Slug = p.Entries[0].Slug }, "pool-invalid", "twice"},
		"wrong runner":       {func(p *pool) { p.Entries[1].Runner = "jest" }, "pool-invalid", "fixture/python-a"},
		"upper case slug":    {func(p *pool) { p.Entries[1].Slug = "Fixture/python-a" }, "pool-invalid", "Fixture/python-a"},
		"named repository":   {func(p *pool) { p.Entries[1].Slug = "fixture/pytest" }, "named-repository", "fixture/pytest"},
	} {
		dir := t.TempDir()
		writePools(t, dir, editPython(tc.edit))
		_, err := sealPools(dir, testRule(), nil)
		t.Run(name, func(t *testing.T) { wantRefusal(t, err, tc.code, tc.part) })
		for _, f := range families {
			if _, err := os.Stat(poolPath(dir, f.Name) + ".sha256"); !os.IsNotExist(err) {
				t.Fatalf("%s: a refused seal wrote a hash", name)
			}
		}
	}

	dir := t.TempDir()
	writePools(t, dir, func(p *pool) {
		if p.Family == "go" {
			p.Entries[0].Slug = "go-chi/chi"
		}
	})
	_, err := sealPools(dir, testRule(), nil)
	wantRefusal(t, err, "touched-repository", "go-chi/chi", "run-001")

	dir = t.TempDir()
	writePools(t, dir, nil)
	_, err = sealPools(dir, testRule(), []string{"fixture/ruby-c"})
	wantRefusal(t, err, "named-repository", "fixture/ruby-c")
}

func TestSealedPoolUnchanged_PRR_V1_011(t *testing.T) {
	dir := sealedPools(t)
	if _, err := sealPools(dir, testRule(), nil); err != nil {
		t.Fatalf("sealing sealed, unchanged pools: %v", err)
	}
	p := testPool("ruby")
	p.Entries = append(p.Entries, testEntry("ruby", "f"))
	writeJSON(t, poolPath(dir, "ruby"), p)
	_, err := sealPools(dir, testRule(), nil)
	wantRefusal(t, err, "pool-hash-mismatch", "ruby")
	_, err = computeDraw(dir, fixtureSeed)
	wantRefusal(t, err, "pool-hash-mismatch", "ruby")
	if err := os.Remove(poolPath(dir, "ruby") + ".sha256"); err != nil {
		t.Fatal(err)
	}
	_, err = computeDraw(dir, fixtureSeed)
	wantRefusal(t, err, "pool-not-sealed", "ruby")
}

func TestSealCommand_PRR_V1_011(t *testing.T) {
	rulePath, named := namedDir(t, nil)
	dir := t.TempDir()
	writePools(t, dir, nil)
	code, out := cli("seal-pools", "--rule", rulePath, "--named", named, "--pools", dir)
	if code != 0 || !strings.Contains(out, "rule: not hashed yet") || strings.Count(out, "sealed") != 4 {
		t.Fatalf("exit %d: %s", code, out)
	}
}
