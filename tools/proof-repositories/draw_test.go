// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// secondReader reproduces a draw with no code shared with computeDraw: a
// byte-by-byte remainder instead of a big integer, over slugs it sorts itself.
func secondReader(seed, family string, slugs []string) (int, string) {
	sum := sha256.Sum256([]byte(seed + family))
	rem := 0
	for _, b := range sum {
		rem = (rem*256 + int(b)) % len(slugs)
	}
	slugs = slices.Clone(slugs)
	slices.Sort(slugs)
	return rem, slugs[rem]
}

func TestDeterministicDraw_PRR_V1_004(t *testing.T) {
	dir := sealedPools(t)
	first, err := computeDraw(dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	second, err := computeDraw(dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Families) != 4 || !slices.Equal(first.Families, second.Families) {
		t.Fatalf("two draws differ: %+v %+v", first, second)
	}
	for _, f := range first.Families {
		var slugs []string
		for _, e := range testPool(f.Family).Entries {
			slugs = append(slugs, e.Slug)
		}
		if index, slug := secondReader(fixtureSeed, f.Family, slugs); index != f.Index || slug != f.Slug || f.PoolSize != 5 {
			t.Fatalf("%+v, the second reader draws %d %s", f, index, slug)
		}
	}
	for _, seed := range []string{"", "v1.0.0-rc.4", strings.ToUpper(fixtureSeed), fixtureSeed[:39]} {
		_, err := computeDraw(dir, seed)
		wantRefusal(t, err, "seed-invalid")
	}
}

// The committed fixture draw pins the algorithm: its indexes were computed
// outside this program (see testdata/fixture-draw/README.md).
func TestFixtureDraw_PRR_V1_004(t *testing.T) {
	dir := filepath.Join("testdata", "fixture-draw")
	code, out := cli("verify-draw", "--draw", filepath.Join(dir, "draw.json"), "--pools", dir)
	if code != 0 || !strings.Contains(out, "FIXTURE") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestNoRedraw_PRR_V1_004(t *testing.T) {
	dir := sealedPools(t)
	out := filepath.Join(t.TempDir(), "draw.json")
	if code, msg := cli("draw", "--fixture-seed", fixtureSeed, "--pools", dir, "--out", out); code != 0 || !strings.Contains(msg, "FIXTURE") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	for _, seed := range []string{fixtureSeed, strings.Repeat("e", 40)} {
		if code, msg := cli("draw", "--fixture-seed", seed, "--pools", dir, "--out", out); code != 1 || !strings.Contains(msg, "refused: held-out-already-drawn") {
			t.Fatalf("exit %d: %s", code, msg)
		}
	}
}

// candidateRepo commits sealed pools, tags them and pushes the tag.
func candidateRepo(t *testing.T, tag string) (repo gitRepo, pools string) {
	t.Helper()
	repo = newGitRepo(t)
	remote := t.TempDir()
	repo.git("init", "--quiet", "--bare", remote)
	repo.git("remote", "add", "origin", remote)
	pools = filepath.Join(repo.root, "heldout")
	writePools(t, pools, func(p *pool) { p.Fixture = false })
	if _, err := sealPools(pools, testRule(), nil); err != nil {
		t.Fatal(err)
	}
	repo.commit("seal")
	if tag != "" {
		repo.git("tag", "-a", "-m", tag, tag)
		repo.git("push", "--quiet", "origin", "refs/tags/"+tag)
	}
	return repo, pools
}

func TestDrawFromTag_PRR_V1_004(t *testing.T) {
	ctx := context.Background()
	repo, pools := candidateRepo(t, firstCandidateTag)
	req := drawRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: filepath.Join(pools, "draw.json")}
	d, err := drawFromTag(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if d.Fixture || d.Seed != repo.git("rev-parse", "HEAD") || d.Tag != firstCandidateTag {
		t.Fatalf("draw %+v", d)
	}
	// A record that was committed and then deleted still forbids a redraw.
	repo.commit("draw")
	if err := os.Remove(req.Out); err != nil {
		t.Fatal(err)
	}
	repo.commit("delete the draw")
	_, err = drawFromTag(ctx, req)
	wantRefusal(t, err, "held-out-already-drawn")

	repo, pools = candidateRepo(t, "")
	req = drawRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: filepath.Join(pools, "draw.json")}
	_, err = drawFromTag(ctx, req)
	wantRefusal(t, err, "candidate-tag-missing")
	repo.git("tag", firstCandidateTag)
	_, err = drawFromTag(ctx, req)
	wantRefusal(t, err, "candidate-tag-not-pushed")
	for _, tag := range []string{"v1.0.0-rc.3", "v1.0.0-rc.5", "v1.0.0"} {
		req.Tag = tag
		_, err = drawFromTag(ctx, req)
		wantRefusal(t, err, "seed-not-first-candidate", tag)
	}

	// Pools sealed after the tag cannot be drawn from.
	repo, pools = candidateRepo(t, firstCandidateTag)
	writePools(t, pools, func(p *pool) { p.Fixture, p.Entries = false, append(p.Entries, testEntry(p.Family, "z")) })
	for _, f := range families {
		if err := writeHashFile(poolPath(pools, f.Name)); err != nil {
			t.Fatal(err)
		}
	}
	repo.commit("reseal")
	req = drawRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: filepath.Join(pools, "draw.json")}
	_, err = drawFromTag(ctx, req)
	wantRefusal(t, err, "pool-not-sealed-before-tag")
}

func listChecks(d draw) drawnChecks {
	c := drawnChecks{Profile: checksProfile, Fixture: d.Fixture}
	for _, f := range d.Families {
		c.Families = append(c.Families, drawnCheck{Family: f.Family, Slug: f.Slug, Runner: families[familyIndex(f.Family)].Runners[0],
			SHA: strings.Repeat("c", 40), Licence: text("MIT"), MergedPullRequests: number(300), Untouched: untouchedFixture()})
	}
	return c
}

func TestDrawnList_PRR_V1_004_005(t *testing.T) {
	dir := sealedPools(t)
	d, err := computeDraw(dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	d.Fixture = true
	c := listChecks(d)
	c.Families[0].MergedPullRequests = number(12)
	c.Families[1].Untouched.Searches[0].Matches = []match{{Path: "run", Kind: "run"}}
	c.Families[2].Unusable = &unusable{Check: "pin", Detail: "repository deleted"}
	l, err := freezeList(d, c, testRule())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ status, check string }{{statusUnusable, "merged-pull-requests"}, {statusVoid, "untouched"}, {statusUnusable, "pin"}, {statusUsable, ""}} {
		if e := l.Families[i]; e.Status != want.status || e.FailedCheck != want.check || e.Slug != d.Families[i].Slug {
			t.Fatalf("family %s: %+v, want %+v", e.Family, e, want)
		}
	}
	c.Families[3].Slug = "fixture/ruby-other"
	_, err = freezeList(d, c, testRule())
	wantRefusal(t, err, "held-out-not-drawn", "fixture/ruby-other")
	c = listChecks(d)
	c.Families = c.Families[:3]
	_, err = freezeList(d, c, testRule())
	wantRefusal(t, err, "checks-incomplete", "ruby")
	c = listChecks(d)
	c.Families[0].Licence = unread(notObserved, "x")
	_, err = freezeList(d, c, testRule())
	wantRefusal(t, err, "checks-incomplete", "licence")
	c = listChecks(d)
	c.Fixture = false
	_, err = freezeList(d, c, testRule())
	wantRefusal(t, err, "fixture-evidence")
}

func TestVerifyDraw_PRR_V1_004(t *testing.T) {
	dir := sealedPools(t)
	d, err := computeDraw(dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	// A record that is neither tagged nor marked as a fixture proves nothing.
	wantRefusal(t, verifyDraw(d, dir), "seed-not-first-candidate")
	d.Fixture = true
	if err := verifyDraw(d, dir); err != nil {
		t.Fatal(err)
	}
	real := d
	real.Fixture, real.Tag = false, firstCandidateTag
	wantRefusal(t, verifyDraw(real, dir), "fixture-evidence")
	d.Families[1].Index = (d.Families[1].Index + 1) % 5
	wantRefusal(t, verifyDraw(d, dir), "draw-mismatch", "js-ts")
}
