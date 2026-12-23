// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"os"
	"path/filepath"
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
		"no match list":      {func(p *pool) { p.Entries[1].Untouched.Searches[0].Matches = nil }, "untouched-search-missing", "fixture/python-a"},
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
		_, err := sealPools(context.Background(), dir, testRule(), nil)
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
	_, err := sealPools(context.Background(), dir, testRule(), nil)
	wantRefusal(t, err, "touched-repository", "go-chi/chi", "run-001")

	dir = t.TempDir()
	writePools(t, dir, nil)
	_, err = sealPools(context.Background(), dir, testRule(), []string{"fixture/ruby-c"})
	wantRefusal(t, err, "named-repository", "fixture/ruby-c")
}

func TestSealedPoolUnchanged_PRR_V1_011(t *testing.T) {
	dir := sealedPools(t)
	if _, err := sealPools(context.Background(), dir, testRule(), nil); err != nil {
		t.Fatalf("sealing sealed, unchanged pools: %v", err)
	}
	p := testPool("ruby")
	p.Entries = append(p.Entries, testEntry("ruby", "f"))
	writeJSON(t, poolPath(dir, "ruby"), p)
	_, err := sealPools(context.Background(), dir, testRule(), nil)
	wantRefusal(t, err, "pool-hash-mismatch", "ruby")
	_, err = computeDraw(boundedRead, dir, fixtureSeed)
	wantRefusal(t, err, "pool-hash-mismatch", "ruby")
	if err := os.Remove(poolPath(dir, "ruby") + ".sha256"); err != nil {
		t.Fatal(err)
	}
	_, err = computeDraw(boundedRead, dir, fixtureSeed)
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

// resealed changes the ruby pool, deletes its hash file and seals again.
func resealed(t *testing.T, pools, extra string) error {
	t.Helper()
	path := poolPath(pools, "ruby")
	p := testPool("ruby")
	p.Fixture, p.Entries = false, append(p.Entries, testEntry("ruby", extra))
	writeJSON(t, path, p)
	if err := os.Remove(hashPath(path)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	_, err := sealPools(context.Background(), pools, testRule(), nil)
	if _, statErr := os.Stat(hashPath(path)); err != nil && !os.IsNotExist(statErr) {
		t.Fatal("a refused seal wrote a hash")
	}
	return err
}

// A draft hash on an unpublished branch is not a seal.
func TestSupersededDraftIsNoSeal_PRR_V1_011(t *testing.T) {
	repo, pools := candidateRepo(t, "")
	// The first pools stay on a side branch; main never had them.
	repo.git("branch", "draft")
	repo.git("reset", "--quiet", "--soft", "HEAD~1")
	repo.git("reset", "--quiet")
	if err := resealed(t, pools, "f"); err != nil {
		t.Fatalf("a draft on another branch blocks the seal: %v", err)
	}
	repo.commit("seal the final pools")
	if _, err := sealPools(context.Background(), pools, testRule(), nil); err != nil {
		t.Fatalf("sealing unchanged pools again: %v", err)
	}
	// Tagged, the final pools bind, and the draft still does not.
	repo.git("tag", seedTag)
	if _, err := sealPools(context.Background(), pools, testRule(), nil); err != nil {
		t.Fatalf("sealing the tagged pools again: %v", err)
	}
}

// Deleting the hash file does not unseal a pool that main or the first
// candidate tag holds, and later commits do not either.
func TestCommittedSealBinds_PRR_V1_011(t *testing.T) {
	repo, pools := candidateRepo(t, "")
	wantRefusal(t, resealed(t, pools, "f"), "pool-hash-mismatch", "ruby", "refs/heads/main")

	repo, pools = candidateRepo(t, seedTag)
	wantRefusal(t, resealed(t, pools, "f"), "pool-hash-mismatch", "ruby", "refs/tags/"+seedTag)
	repo.commit("delete the hash and change the pool")
	repo.git("tag", "v1.0.0-rc.6")
	repo.git("tag", "v1.0.0-rc.3")
	repo.git("tag", "v1.0.0-rc.4")
	wantRefusal(t, resealed(t, pools, "g"), "pool-hash-mismatch", "refs/tags/"+seedTag)

	// Published main counts before a local one that has moved on.
	repo, pools = candidateRepo(t, "")
	repo.git("push", "--quiet", "origin", "main")
	if err := os.Remove(hashPath(poolPath(pools, "ruby"))); err != nil {
		t.Fatal(err)
	}
	repo.commit("delete the hash")
	wantRefusal(t, resealed(t, pools, "f"), "pool-hash-mismatch", "refs/remotes/origin/main")
}

// v1.0.0-rc.4 was pushed without the pools. It is no seal: they are still
// sealed after it, in time for v1.0.0-rc.5.
func TestEarlierCandidateIsNoSeal_PRR_V1_011(t *testing.T) {
	repo, pools := candidateRepo(t, "")
	repo.git("tag", "v1.0.0-rc.4", "HEAD~1")
	if _, err := sealPools(context.Background(), pools, testRule(), nil); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, resealed(t, pools, "f"), "pool-hash-mismatch", "refs/heads/main")
	repo.git("tag", "v1.0.0-rc.5", "HEAD~1")
	wantRefusal(t, resealed(t, pools, "g"), "pool-not-sealed-before-tag", "v1.0.0-rc.5")
}

// A seal that cannot be compared is refused.
func TestUnreadableSealRefused_PRR_V1_011(t *testing.T) {
	repo, pools := candidateRepo(t, "")
	repo.git("branch", "--move", "main", "trunk")
	wantRefusal(t, resealed(t, pools, "f"), "seal-ref-unreadable", "no main branch")

	repo, pools = candidateRepo(t, seedTag)
	// Main is readable; it must not stand in for the broken tag.
	repo.git("push", "--quiet", "origin", "main")
	broken := filepath.Join(repo.root, ".git", "refs", "tags", seedTag)
	if err := os.WriteFile(broken, []byte("no commit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, resealed(t, pools, "f"), "seal-ref-unreadable", seedTag)

	repo, pools = candidateRepo(t, seedTag)
	object := repo.git("rev-parse", "HEAD:heldout/pool-ruby.json")
	if err := os.Remove(filepath.Join(repo.root, ".git", "objects", object[:2], object[2:])); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, resealed(t, pools, "f"), "seal-ref-unreadable", seedTag)

	// A candidate tagged without sealed pools leaves nothing to seal.
	repo, pools = candidateRepo(t, "")
	repo.git("tag", seedTag, "HEAD~1")
	wantRefusal(t, resealed(t, pools, "f"), "pool-not-sealed-before-tag", "pool-go.json")
}
