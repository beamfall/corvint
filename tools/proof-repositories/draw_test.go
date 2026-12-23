// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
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
	first, err := computeDraw(boundedRead, dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	second, err := computeDraw(boundedRead, dir, fixtureSeed)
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
		_, err := computeDraw(boundedRead, dir, seed)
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
	repo.git("commit", "--quiet", "--allow-empty", "-m", "base")
	pools = filepath.Join(repo.root, filepath.FromSlash(poolsDir))
	writePools(t, pools, func(p *pool) { p.Fixture = false })
	if _, err := sealPools(context.Background(), pools, testRule(), nil); err != nil {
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

// moveSeedTag moves the seed tag to HEAD, here and on the remote.
func moveSeedTag(repo gitRepo) {
	repo.git("tag", "--force", "-a", "-m", "moved", firstCandidateTag)
	repo.git("push", "--quiet", "--force", "origin", "refs/tags/"+firstCandidateTag)
}

// Moving the seed tag after the draw voids the record and the list; it does not
// open a second draw.
func TestMovedTagRefused_PRR_V1_004(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	record := filepath.Join(r.pools, "draw.json")
	writeJSON(t, record, r.d)
	r.repo.commit("record the draw")
	moveSeedTag(r.repo)
	for name, args := range map[string][]string{
		"verify-draw": {"verify-draw", "--draw", record},
		"freeze-list": {"freeze-list", "--draw", record, "--checks", r.checks, "--rule", r.rule, "--out", filepath.Join(t.TempDir(), "list.json")},
	} {
		if code, out := cli(append(args, r.flags()...)...); code != 1 || !strings.Contains(out, "refused: seed-not-first-candidate") {
			t.Fatalf("%s: exit %d: %s", name, code, out)
		}
	}
	pushHeldOutTag(r.repo) // the gate wants the candidate itself checked out
	_, err := heldoutGate(context.Background(), gateRequest{Repo: r.repo.root, Remote: "origin", Tag: firstHeldOutTag, List: r.list, Pools: r.pools,
		Rule: r.rule, Family: "go", Checkout: r.repo.root, Box: "fixture-box", OS: "linux"})
	wantRefusal(t, err, "seed-not-first-candidate")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	_, err = drawFromTag(context.Background(), drawRequest{Repo: r.repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: r.pools, Out: record})
	wantRefusal(t, err, "held-out-already-drawn")
}

// A record committed and deleted on a side branch still forbids a second draw
// after the merge, when plain git log no longer walks that branch.
func TestDrawDeletedOnMergedBranch_PRR_V1_004(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	record := filepath.Join(r.pools, "draw.json")
	r.repo.git("checkout", "--quiet", "-b", "side")
	writeJSON(t, record, r.d)
	r.repo.commit("record the draw")
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	r.repo.commit("delete the draw")
	r.repo.git("checkout", "--quiet", "main")
	r.repo.write("other", "x\n")
	r.repo.commit("main moves on")
	r.repo.git("merge", "--quiet", "--no-ff", "-m", "merge side", "side")
	r.repo.git("branch", "--quiet", "--delete", "--force", "side")
	moveSeedTag(r.repo)
	_, err := drawFromTag(context.Background(), drawRequest{Repo: r.repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: r.pools, Out: record})
	wantRefusal(t, err, "held-out-already-drawn")
}

// The pools and the record have one place. A copy of the pools, or another
// record name, does not open a second draw once the tag has moved.
func TestDrawHasOnePlace_PRR_V1_004(t *testing.T) {
	ctx := context.Background()
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	writeJSON(t, filepath.Join(r.pools, "draw.json"), r.d)
	alt := filepath.Join(r.repo.root, "alt")
	if err := os.CopyFS(alt, os.DirFS(r.pools)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(alt, "draw.json")); err != nil {
		t.Fatal(err)
	}
	r.repo.commit("record the draw and copy the pools")
	moveSeedTag(r.repo)
	for _, try := range [][2]string{
		{alt, filepath.Join(alt, "draw.json")},
		{alt, filepath.Join(r.pools, "draw.json")},
		{r.pools, filepath.Join(r.pools, "draw-2.json")},
		{r.pools, filepath.Join(r.repo.root, "draw.json")},
	} {
		_, err := drawFromTag(ctx, drawRequest{Repo: r.repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: try[0], Out: try[1]})
		wantRefusal(t, err, "draw-invalid", drawFile)
	}
	for _, path := range []string{filepath.Join(alt, "draw.json"), filepath.Join(r.pools, "draw-2.json"), filepath.Join(r.repo.root, "draw.json")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("a refused draw wrote %s", path)
		}
	}
	// A record made by hand from the copied pools is not proved either.
	d, err := computeDraw(boundedRead, alt, r.repo.git("rev-parse", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	d.Tag = firstCandidateTag
	_, err = proveDraw(ctx, drawRequest{Repo: r.repo.root, Remote: "origin", Pools: alt}, d)
	wantRefusal(t, err, "draw-invalid", drawFile)
}

// Only the tag itself, on another repository, counts as pushed.
func TestUnpushedTagRefused_PRR_V1_004(t *testing.T) {
	ctx := context.Background()
	repo, pools := candidateRepo(t, "")
	repo.git("tag", firstCandidateTag)
	req := drawRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: filepath.Join(pools, "draw.json")}
	repo.git("push", "--quiet", "origin", "HEAD:refs/heads/refs/tags/"+firstCandidateTag)
	_, err := drawFromTag(ctx, req)
	wantRefusal(t, err, "candidate-tag-not-pushed", `the remote has ""`)

	repo.git("remote", "add", "self", repo.root)
	home := t.TempDir()
	t.Setenv("HOME", home)
	worktree := filepath.Join(home, "worktree.git")
	repo.git("worktree", "add", "--quiet", "--detach", worktree)
	dir, base := filepath.Split(repo.root)
	encoded := fmt.Sprintf("%s%%%02x%s", dir, base[0], base[1:])
	for _, remote := range []string{".", "self", repo.root, "file://" + repo.root, filepath.Join(repo.root, ".git"), worktree,
		// Git opens the clone under each of these addresses too.
		"file://" + encoded, "file://localhost" + repo.root, repo.root + "/",
		strings.TrimSuffix(worktree, ".git"), filepath.Join(worktree, ".git"), "~/worktree",
	} {
		repo.git("ls-remote", "--exit-code", "--", remote, "refs/tags/"+firstCandidateTag)
		req.Remote = remote
		_, err := drawFromTag(ctx, req)
		wantRefusal(t, err, "candidate-tag-not-pushed", "is this repository")
	}
}

// While a record with one seed is on disk or in the history, nothing made from
// another seed is proved, even when the moved tag has that seed.
func TestSecondDrawRecordRefused_PRR_V1_004(t *testing.T) {
	remove := func(t *testing.T, r realDraw, record string) {
		if err := os.Remove(record); err != nil {
			t.Fatal(err)
		}
	}
	for name, first := range map[string]func(*testing.T, realDraw, string){
		"committed": func(t *testing.T, r realDraw, record string) { r.repo.commit("record the draw") },
		"deleted": func(t *testing.T, r realDraw, record string) {
			r.repo.commit("record the draw")
			remove(t, r, record)
			r.repo.commit("delete the draw")
		},
		"unreadable in history": func(t *testing.T, r realDraw, record string) {
			if err := os.WriteFile(record, []byte("{}{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			r.repo.commit("break the draw")
			remove(t, r, record)
			r.repo.commit("delete the draw")
		},
		"on disk": func(t *testing.T, r realDraw, record string) {
			r.repo.git("commit", "--quiet", "--allow-empty", "-m", "main moves on")
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			r := newRealDraw(t, strings.Repeat("c", 40), nil)
			record := filepath.Join(r.pools, "draw.json")
			writeJSON(t, record, r.d)
			if code, out := cli(append([]string{"verify-draw", "--draw", record}, r.flags()...)...); code != 0 {
				t.Fatalf("the first draw: exit %d: %s", code, out)
			}
			first(t, r, record)
			if name != "unreadable in history" {
				if code, out := cli(append([]string{"verify-draw", "--draw", r.draw}, r.flags()...)...); code != 0 {
					t.Fatalf("the first draw: exit %d: %s", code, out)
				}
			}
			moveSeedTag(r.repo)
			second, err := computeDraw(boundedRead, r.pools, r.repo.git("rev-parse", "HEAD"))
			if err != nil {
				t.Fatal(err)
			}
			second.Tag = firstCandidateTag
			dir := t.TempDir()
			draw, checks, list := filepath.Join(dir, "draw.json"), filepath.Join(dir, "checks.json"), filepath.Join(dir, "list.json")
			writeJSON(t, draw, second)
			writeJSON(t, checks, listChecks(second))
			for _, args := range [][]string{
				{"verify-draw", "--draw", draw},
				{"freeze-list", "--draw", draw, "--checks", checks, "--rule", r.rule, "--out", list},
			} {
				if code, out := cli(append(args, r.flags()...)...); code != 1 || !strings.Contains(out, "refused: held-out-already-drawn") {
					t.Fatalf("%s: exit %d: %s", args[0], code, out)
				}
			}
			if name == "on disk" {
				return // the gate refuses the modified checkout first
			}
			l, err := freezeList(second, listChecks(second), testRule(), poolsIn(t, r.pools))
			if err != nil {
				t.Fatal(err)
			}
			writeHashed(t, list, l)
			pushHeldOutTag(r.repo) // the gate wants the candidate itself checked out
			_, err = heldoutGate(ctx, gateRequest{Repo: r.repo.root, Remote: "origin", Tag: firstHeldOutTag, List: list, Pools: r.pools,
				Rule: r.rule, Family: "go", Checkout: r.repo.root, Box: "fixture-box", OS: "linux"})
			wantRefusal(t, err, "held-out-already-drawn")
		})
	}
}

// A shallow clone cannot show every record, so no real draw is proved in it.
func TestShallowCloneProvesNoDraw_PRR_V1_004(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	clone := filepath.Join(t.TempDir(), "clone")
	r.repo.git("clone", "--quiet", "--depth", "1", "--branch", firstCandidateTag, "file://"+r.repo.root, clone)
	pools := filepath.Join(clone, filepath.FromSlash(poolsDir))
	q := drawRequest{Repo: clone, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: filepath.Join(pools, "draw.json")}
	_, err := proveDraw(context.Background(), q, r.d)
	wantRefusal(t, err, "history-incomplete")
	_, err = drawFromTag(context.Background(), q)
	wantRefusal(t, err, "history-incomplete")
}

// Neither a replace ref nor a graft hides a deleted record, and an inherited
// variable does not bring them back.
func TestReplacedHistoryRefused_PRR_V1_004(t *testing.T) {
	for name, hide := range map[string]func(*testing.T, realDraw){
		"replace ref": func(t *testing.T, r realDraw) { r.repo.git("replace", "--graft", "HEAD") },
		"graft file": func(t *testing.T, r realDraw) {
			r.repo.git("config", "advice.graftFileDeprecated", "false")
			r.repo.write(".git/info/grafts", r.repo.git("rev-parse", "HEAD")+"\n")
		},
		"inherited graft file": func(t *testing.T, r realDraw) {
			grafts := filepath.Join(t.TempDir(), "grafts")
			if err := os.WriteFile(grafts, []byte(r.repo.git("rev-parse", "HEAD")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_GRAFT_FILE", grafts)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GIT_NO_REPLACE_OBJECTS", "")
			r := newRealDraw(t, strings.Repeat("c", 40), nil)
			record := filepath.Join(r.pools, "draw.json")
			writeJSON(t, record, r.d)
			r.repo.commit("record the draw")
			if err := os.Remove(record); err != nil {
				t.Fatal(err)
			}
			r.repo.commit("delete the draw")
			moveSeedTag(r.repo)
			hide(t, r)
			_, err := drawFromTag(context.Background(), drawRequest{Repo: r.repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: r.pools, Out: record})
			wantRefusal(t, err, "held-out-already-drawn", "holds or removes")
		})
	}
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
	d, err := computeDraw(boundedRead, dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	d.Fixture = true
	pools := poolsIn(t, dir)
	c := listChecks(d)
	c.Families[0].MergedPullRequests = number(12)
	c.Families[1].Untouched.Searches[0].Matches = []match{{Path: "run", Kind: "run"}}
	c.Families[2].Unusable = &unusable{Check: "pin", Detail: "repository deleted"}
	l, err := freezeList(d, c, testRule(), pools)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ status, check string }{{statusUnusable, "merged-pull-requests"}, {statusVoid, "untouched"}, {statusUnusable, "pin"}, {statusUsable, ""}} {
		if e := l.Families[i]; e.Status != want.status || e.FailedCheck != want.check || e.Slug != d.Families[i].Slug {
			t.Fatalf("family %s: %+v, want %+v", e.Family, e, want)
		}
	}
	c.Families[3].Slug = "fixture/ruby-other"
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "held-out-not-drawn", "fixture/ruby-other")
	c = listChecks(d)
	c.Families = c.Families[:3]
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "checks-incomplete", "ruby")
	c = listChecks(d)
	c.Families[0].Licence = unread(notObserved, "x")
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "checks-incomplete", "licence")
	c = listChecks(d)
	c.Families[0].Licence.Source = ""
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "checks-incomplete", "source")
	c = listChecks(d)
	c.Families[1].Runner = "jest" // a js-ts runner, but the pool entry says vitest
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "checks-invalid", "jest", "vitest")
	c = listChecks(d)
	c.Fixture = false
	_, err = freezeList(d, c, testRule(), pools)
	wantRefusal(t, err, "fixture-evidence")
}

func TestVerifyDraw_PRR_V1_004(t *testing.T) {
	dir := sealedPools(t)
	d, err := computeDraw(boundedRead, dir, fixtureSeed)
	if err != nil {
		t.Fatal(err)
	}
	// A record that is neither tagged nor marked as a fixture proves nothing.
	wantRefusal(t, verifyDraw(boundedRead, d, dir), "seed-not-first-candidate")
	d.Fixture = true
	if err := verifyDraw(boundedRead, d, dir); err != nil {
		t.Fatal(err)
	}
	real := d
	real.Fixture, real.Tag = false, firstCandidateTag
	wantRefusal(t, verifyDraw(boundedRead, real, dir), "fixture-evidence")
	d.Families[1].Index = (d.Families[1].Index + 1) % 5
	wantRefusal(t, verifyDraw(boundedRead, d, dir), "draw-mismatch", "js-ts")
}

// realDraw draws from a pushed candidate tag and freezes the list.
type realDraw struct {
	repo            gitRepo
	pools, rule     string
	draw, list, sha string
	checks          string
	d               draw
	l               drawnList
}

func (r realDraw) flags() []string { return []string{"--repo", r.repo.root, "--pools", r.pools} }

func newRealDraw(t *testing.T, sha string, edit func(*drawnChecks)) realDraw {
	t.Helper()
	repo, pools := candidateRepo(t, firstCandidateTag)
	pushHeldOutTag(repo)
	dir := t.TempDir()
	r := realDraw{repo: repo, pools: pools, rule: filepath.Join(dir, "rule.json"), draw: filepath.Join(pools, "draw.json"),
		list: filepath.Join(dir, "list.json"), checks: filepath.Join(dir, "checks.json"), sha: sha}
	writeHashed(t, r.rule, testRule())
	var err error
	if r.d, err = drawFromTag(context.Background(), drawRequest{Repo: repo.root, Remote: "origin", Tag: firstCandidateTag, Pools: pools, Out: r.draw}); err != nil {
		t.Fatal(err)
	}
	c := listChecks(r.d)
	for i := range c.Families {
		c.Families[i].SHA = sha
	}
	if edit != nil {
		edit(&c)
	}
	writeJSON(t, r.checks, c)
	// The candidate checkout must stay unmodified for the gate.
	moved := filepath.Join(dir, "draw.json")
	if err := os.Rename(r.draw, moved); err != nil {
		t.Fatal(err)
	}
	r.draw = moved
	if code, out := cli(append([]string{"freeze-list", "--draw", r.draw, "--checks", r.checks, "--rule", r.rule, "--out", r.list}, r.flags()...)...); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := readStrict(r.list, &r.l); err != nil {
		t.Fatal(err)
	}
	return r
}

// A label does not make a seed the candidate's commit, and a pool edited after
// the tag is not the pool that was drawn from.
func TestDrawIsProvedFromTag_PRR_V1_004(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	verify := func(d draw) (int, string) {
		path := filepath.Join(t.TempDir(), "draw.json")
		writeJSON(t, path, d)
		return cli(append([]string{"verify-draw", "--draw", path}, r.flags()...)...)
	}
	freeze := func(d draw) (int, string) {
		dir := t.TempDir()
		writeJSON(t, filepath.Join(dir, "draw.json"), d)
		writeJSON(t, filepath.Join(dir, "checks.json"), listChecks(d))
		return cli(append([]string{"freeze-list", "--draw", filepath.Join(dir, "draw.json"), "--checks", filepath.Join(dir, "checks.json"),
			"--rule", r.rule, "--out", filepath.Join(dir, "list.json")}, r.flags()...)...)
	}
	if code, out := verify(r.d); code != 0 || strings.Contains(out, "FIXTURE") {
		t.Fatalf("exit %d: %s", code, out)
	}
	ground, err := computeDraw(boundedRead, r.pools, "0000000000000000000000000000000000000352")
	if err != nil {
		t.Fatal(err)
	}
	ground.Tag = firstCandidateTag
	for name, try := range map[string]func(draw) (int, string){"verify-draw": verify, "freeze-list": freeze} {
		if code, out := try(ground); code != 1 || !strings.Contains(out, "refused: seed-not-first-candidate") {
			t.Fatalf("%s took a chosen seed: exit %d: %s", name, code, out)
		}
	}

	// The same seed over pools changed and hashed again after the tag.
	writePools(t, r.pools, func(p *pool) { p.Fixture, p.Entries = false, append(p.Entries, testEntry(p.Family, "z")) })
	for _, f := range families {
		if err := writeHashFile(poolPath(r.pools, f.Name)); err != nil {
			t.Fatal(err)
		}
	}
	later, err := computeDraw(boundedRead, r.pools, r.d.Seed)
	if err != nil {
		t.Fatal(err)
	}
	later.Tag = firstCandidateTag
	for name, try := range map[string]func(draw) (int, string){"verify-draw": verify, "freeze-list": freeze} {
		if code, out := try(later); code != 1 || !strings.Contains(out, "refused: draw-mismatch") {
			t.Fatalf("%s read pools from disk: exit %d: %s", name, code, out)
		}
	}
	if code, out := verify(r.d); code != 0 {
		t.Fatalf("the real draw needs the tagged pools only: exit %d: %s", code, out)
	}
}

func TestFreezeListNeedsHashedRule_PRR_V1_001_004(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	if err := os.Remove(hashPath(r.rule)); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "list.json")
	code, msg := cli(append([]string{"freeze-list", "--draw", r.draw, "--checks", r.checks, "--rule", r.rule, "--out", out}, r.flags()...)...)
	if code != 1 || !strings.Contains(msg, "refused: rule-unhashed") {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a refused list was written")
	}
}

// Absent evidence in the draw record or the checks is refused, not read as zero.
func TestDrawEvidenceIsStated_PRR_V1_004_005(t *testing.T) {
	r := newRealDraw(t, strings.Repeat("c", 40), nil)
	for path, v := range map[string]any{
		"fixture": r.d, "seed": r.d, "families": r.d, "families.index": r.d,
		"families.sha": listChecks(r.d), "families.licence": listChecks(r.d), "families.untouched": listChecks(r.d),
		"families.untouched.searches.matches": listChecks(r.d), "families.mergedPullRequests.status": listChecks(r.d),
	} {
		for _, null := range []bool{false, true} {
			dir := t.TempDir()
			drawPath, checks := r.draw, r.checks
			if _, ok := v.(draw); ok {
				drawPath = filepath.Join(dir, "draw.json")
				writeWithout(t, drawPath, v, path, null)
			} else {
				checks = filepath.Join(dir, "checks.json")
				writeWithout(t, checks, v, path, null)
			}
			code, out := cli(append([]string{"freeze-list", "--draw", drawPath, "--checks", checks, "--rule", r.rule, "--out", filepath.Join(dir, "l.json")}, r.flags()...)...)
			if code != 1 || !strings.Contains(out, "refused: evidence-missing") {
				t.Fatalf("%s (null %v): exit %d: %s", path, null, code, out)
			}
		}
	}
}

func TestFixtureListIsMarked_PRR_V1_004(t *testing.T) {
	dir := filepath.Join("testdata", "fixture-draw")
	var d draw
	if _, err := readStrict(filepath.Join(dir, "draw.json"), &d); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	rulePath, checks := filepath.Join(tmp, "rule.json"), filepath.Join(tmp, "checks.json")
	writeJSON(t, rulePath, testRule())
	writeJSON(t, checks, listChecks(d))
	code, out := cli("freeze-list", "--draw", filepath.Join(dir, "draw.json"), "--checks", checks, "--rule", rulePath, "--pools", dir, "--out", filepath.Join(tmp, "list.json"))
	if code != 0 || !strings.Contains(out, "FIXTURE list; not release evidence") {
		t.Fatalf("exit %d: %s", code, out)
	}
}
