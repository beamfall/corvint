// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

const (
	drawProfile   = "proof-repositories-draw/1"
	checksProfile = "proof-repositories-draw-checks/1"
	listProfile   = "proof-repositories-held-out-list/1"
	drawAlgorithm = "sha256(seed || family), big-endian, modulo pool size, over slugs in byte order"

	// firstCandidateTag is the first pushed candidate tag (REL-V1-002). Its
	// commit is the only seed, whatever later candidates are tagged.
	firstCandidateTag = "v1.0.0-rc.4"

	statusUsable   = "usable"
	statusUnusable = "unusable"
	statusVoid     = "void"
)

type drawnFamily struct {
	Family     string `json:"family"`
	PoolSHA256 string `json:"poolSha256"`
	PoolSize   int    `json:"poolSize"`
	Index      int    `json:"index"`
	Slug       string `json:"slug"`
}

type draw struct {
	Profile   string        `json:"profile"`
	Fixture   bool          `json:"fixture"`
	Algorithm string        `json:"algorithm"`
	Seed      string        `json:"seed"`
	Tag       string        `json:"tag,omitempty"`
	Families  []drawnFamily `json:"families"`
}

// computeDraw is a pure function of the seed and the four sealed pools. The
// seed enters as its 40 ASCII hex digits.
func computeDraw(read reader, dir, seed string) (draw, error) {
	d := draw{Profile: drawProfile, Algorithm: drawAlgorithm, Seed: seed}
	if !hexSHA1.MatchString(seed) {
		return d, refuse("seed-invalid", "%q is not a full lower-case commit SHA", seed)
	}
	for _, f := range families {
		p, sum, err := loadPool(read, dir, f.Name)
		if err != nil {
			return d, err
		}
		slugs := make([]string, 0, len(p.Entries))
		for _, e := range p.Entries {
			slugs = append(slugs, e.Slug)
		}
		slices.Sort(slugs)
		h := sha256.Sum256([]byte(seed + f.Name))
		index := int(new(big.Int).Mod(new(big.Int).SetBytes(h[:]), big.NewInt(int64(len(slugs)))).Int64())
		d.Families = append(d.Families, drawnFamily{f.Name, sum, len(slugs), index, slugs[index]})
	}
	return d, nil
}

// verifyDraw recomputes a record from its seed and the sealed pools that read
// returns. It cannot tell whether the seed is the candidate's commit; proveDraw
// does that for a real draw.
func verifyDraw(read reader, d draw, dir string) error {
	if d.Profile != drawProfile || d.Algorithm != drawAlgorithm {
		return refuse("draw-invalid", "profile %q, algorithm %q", d.Profile, d.Algorithm)
	}
	if !d.Fixture && d.Tag != firstCandidateTag {
		return refuse("seed-not-first-candidate", "%q is not %s", d.Tag, firstCandidateTag)
	}
	pools, err := loadPools(read, dir)
	if err != nil {
		return err
	}
	for _, p := range pools {
		if p.Fixture && !d.Fixture {
			return refuse("fixture-evidence", "the %s pool is a fixture", p.Family)
		}
	}
	want, err := computeDraw(read, dir, d.Seed)
	if err != nil {
		return err
	}
	if len(d.Families) != len(want.Families) {
		return refuse("draw-mismatch", "%d families, want %d", len(d.Families), len(want.Families))
	}
	for i, w := range want.Families {
		if d.Families[i] != w {
			return refuse("draw-mismatch", "%s: recorded %+v, recomputed %+v", w.Family, d.Families[i], w)
		}
	}
	return nil
}

type drawRequest struct {
	Repo, Remote, Tag, Pools, Out string
}

// tagCommit returns the tag's commit when the remote has the same tag.
func tagCommit(ctx context.Context, repo, remote, tag string) (string, error) {
	ref := "refs/tags/" + tag
	local, err := git(ctx, repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil {
		return "", refuse("candidate-tag-missing", "%s is not in this repository", tag)
	}
	if self, err := isOwnRepository(ctx, repo, remote); err != nil {
		return "", err
	} else if self {
		return "", refuse("candidate-tag-not-pushed", "the remote %q is this repository", remote)
	}
	out, err := git(ctx, repo, "ls-remote", "--", remote, ref, ref+"^{}")
	if err != nil {
		return "", err
	}
	pushed := ""
	for line := range strings.Lines(out) {
		// Git also lists longer names that end in ref, such as a branch
		// refs/heads/refs/tags/NAME. An annotated tag also lists the commit it
		// peels to; that one counts.
		if fields := strings.Fields(line); len(fields) == 2 && (fields[1] == ref && pushed == "" || fields[1] == ref+"^{}") {
			pushed = fields[0]
		}
	}
	if pushed != local {
		return "", refuse("candidate-tag-not-pushed", "%s is not pushed at %s; the remote has %q", tag, local, pushed)
	}
	return local, nil
}

// isOwnRepository reports whether the remote is a local address of the
// repository itself or of one of its worktrees, where every local tag looks
// pushed. An address that is not local names no directory here.
func isOwnRepository(ctx context.Context, repo, remote string) (bool, error) {
	url, err := git(ctx, repo, "ls-remote", "--get-url", "--", remote)
	if err != nil {
		return false, err
	}
	top, err := git(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return false, err
	}
	dir, err := remoteDir(ctx, top, url)
	if err != nil {
		return false, err
	}
	common := func(args ...string) (os.FileInfo, error) {
		path, err := git(ctx, top, append(args, "rev-parse", "--path-format=absolute", "--git-common-dir")...)
		if err != nil {
			return nil, err
		}
		return os.Stat(path)
	}
	own, err := common()
	if err != nil {
		return false, err
	}
	// Git tries these names in this order and opens the first repository.
	for _, suffix := range []string{"/.git", "", ".git/.git", ".git"} {
		if other, err := common("--git-dir=" + dir + suffix); err == nil {
			return os.SameFile(own, other), nil
		}
	}
	return false, nil // ls-remote decides
}

var percentByte = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// remoteDir returns the path that Git opens for a local remote address. In a
// file URL Git decodes percent escapes, keeps invalid ones and ignores the
// host; in a plain path it expands a leading ~.
func remoteDir(ctx context.Context, top, address string) (string, error) {
	dir, isURL := strings.CutPrefix(address, "file://")
	if isURL {
		dir = percentByte.ReplaceAllStringFunc(dir, func(escape string) string {
			b, _ := hex.DecodeString(escape[1:])
			return string(b)
		})
		if slash := strings.IndexByte(dir, '/'); slash > 0 && !filepath.IsAbs(dir) {
			dir = dir[slash:]
		}
	} else if strings.HasPrefix(dir, "~") {
		var err error
		if dir, err = git(ctx, top, "-c", "proof.remote="+dir, "config", "--type=path", "--get", "proof.remote"); err != nil {
			return "", err
		}
	}
	if !filepath.IsAbs(dir) {
		dir = top + "/" + dir
	}
	return strings.TrimRight(dir, "/"), nil
}

// repoPath returns path relative to the repository's top level, with slashes.
func repoPath(ctx context.Context, repo, path string) (string, error) {
	top, err := git(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	if top, err = filepath.EvalSymlinks(top); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(top, filepath.Join(dir, filepath.Base(abs)))
	if err != nil {
		return "", err
	}
	if rel = filepath.ToSlash(rel); !localPath(rel) {
		return "", refuse("outside-repository", "%s is not inside %s", path, top)
	}
	return rel, nil
}

// atCommit reads files as one commit of the repository holds them.
func atCommit(ctx context.Context, repo, commit string) reader {
	return func(path string) ([]byte, error) {
		rel, err := repoPath(ctx, repo, path)
		if err != nil {
			return nil, err
		}
		return gitRaw(ctx, repo, "cat-file", "blob", commit+":"+rel)
	}
}

// checkDrawPlace refuses a real draw from pools, or into a record, at another
// place in the repository. A copy of the pools has no record beside it, so it
// would open a second draw once the tag has moved.
func checkDrawPlace(ctx context.Context, repo string, records ...string) error {
	for _, path := range records {
		if rel, err := repoPath(ctx, repo, path); err != nil {
			return err
		} else if rel != drawFile {
			return refuse("draw-invalid", "a real draw reads the pools in %s and its record is %s, not %s", poolsDir, drawFile, rel)
		}
	}
	return nil
}

// drawCommits lists the commits that hold or remove the draw record, from every
// ref of the clone. --full-history also walks a merged side branch that added
// and deleted the record, which plain git log leaves out.
func drawCommits(ctx context.Context, repo string) ([]string, error) {
	if shallow, err := git(ctx, repo, "rev-parse", "--is-shallow-repository"); err != nil {
		return nil, err
	} else if shallow != "false" {
		return nil, refuse("history-incomplete", "a shallow clone cannot prove that no draw was committed")
	}
	out, err := git(ctx, repo, "log", "--all", "--full-history", "--format=%H", "--", ":(top,literal)"+drawFile)
	return strings.Fields(out), err
}

// checkOneSeed refuses a seed when the record in its one place, on disk or in
// any commit that drawCommits lists, has another seed or cannot be read. The
// caller has checked that q.Pools is that place.
func checkOneSeed(ctx context.Context, q drawRequest, seed string) error {
	record := filepath.Join(q.Pools, "draw.json")
	check := func(read reader, where string) error {
		var d draw
		if body, err := read(record); err != nil {
			return refuse("held-out-already-drawn", "%s %s cannot be read: %v", drawFile, where, err)
		} else if err := decodeStrict(body, &d); err != nil {
			return refuse("held-out-already-drawn", "%s %s cannot be read: %v", drawFile, where, err)
		}
		if d.Seed != seed {
			return refuse("held-out-already-drawn", "%s %s has the seed %q, not %s", drawFile, where, d.Seed, seed)
		}
		return nil
	}
	if _, err := os.Lstat(record); err == nil {
		if err := check(boundedRead, "on disk"); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	commits, err := drawCommits(ctx, q.Repo)
	if err != nil {
		return err
	}
	for _, commit := range commits {
		held, err := git(ctx, q.Repo, "ls-tree", "--full-tree", "--name-only", commit, "--", drawFile)
		if err != nil {
			return err
		}
		if held == "" {
			continue // the commit that deleted it
		}
		if err := check(atCommit(ctx, q.Repo, commit), "in commit "+commit); err != nil {
			return err
		}
	}
	return nil
}

// proveDraw checks a draw record and returns the pools it was drawn from. For
// a real draw the seed must be the first candidate tag's commit, no other seed
// may be recorded, and the pools are the ones that commit holds, whatever the
// record or the disk says. A
// fixture is checked against the pools on disk and stays a fixture.
func proveDraw(ctx context.Context, q drawRequest, d draw) ([]pool, error) {
	read := reader(boundedRead)
	if !d.Fixture && d.Tag == firstCandidateTag {
		if err := checkDrawPlace(ctx, q.Repo, filepath.Join(q.Pools, "draw.json")); err != nil {
			return nil, err
		}
		seed, err := tagCommit(ctx, q.Repo, q.Remote, firstCandidateTag)
		if err != nil {
			return nil, err
		}
		if d.Seed != seed {
			return nil, refuse("seed-not-first-candidate", "the seed %s is not %s, the commit of %s", d.Seed, seed, firstCandidateTag)
		}
		if err := checkOneSeed(ctx, q, seed); err != nil {
			return nil, err
		}
		read = atCommit(ctx, q.Repo, seed)
	}
	if err := verifyDraw(read, d, q.Pools); err != nil {
		return nil, err
	}
	return loadPools(read, q.Pools)
}

// proveList recomputes the draw a real list claims and rebuilds the list from
// its own check results, so neither a changed slug nor a changed status passes
// because the file was hashed again.
func proveList(ctx context.Context, q drawRequest, l drawnList, r rule) error {
	seed, err := tagCommit(ctx, q.Repo, q.Remote, firstCandidateTag)
	if err != nil {
		return err
	}
	if l.Seed != seed {
		return refuse("seed-not-first-candidate", "the list's seed %s is not %s, the commit of %s", l.Seed, seed, firstCandidateTag)
	}
	d, err := computeDraw(atCommit(ctx, q.Repo, seed), q.Pools, seed)
	if err != nil {
		return err
	}
	d.Tag = firstCandidateTag
	pools, err := proveDraw(ctx, q, d)
	if err != nil {
		return err
	}
	c := drawnChecks{Profile: checksProfile}
	for _, e := range l.Families {
		c.Families = append(c.Families, e.drawnCheck)
	}
	want, err := freezeList(d, c, r, pools)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(l, want) {
		return refuse("held-out-list-changed", "its checks give another status than the list records")
	}
	return nil
}

// drawFromTag performs the one real draw. It refuses once any commit that a ref
// of the clone reaches has held the record, even if the file was deleted since.
func drawFromTag(ctx context.Context, q drawRequest) (draw, error) {
	var d draw
	if q.Tag != firstCandidateTag {
		return d, refuse("seed-not-first-candidate", "%q is not %s, the first pushed candidate tag", q.Tag, firstCandidateTag)
	}
	if err := checkDrawPlace(ctx, q.Repo, filepath.Join(q.Pools, "draw.json"), q.Out); err != nil {
		return d, err
	}
	out, err := repoPath(ctx, q.Repo, q.Out)
	if err != nil {
		return d, err
	}
	if _, err := os.Lstat(q.Out); !errors.Is(err, os.ErrNotExist) {
		return d, refuse("held-out-already-drawn", "%s exists", out)
	}
	if past, err := drawCommits(ctx, q.Repo); err != nil {
		return d, err
	} else if len(past) > 0 {
		return d, refuse("held-out-already-drawn", "commit %s holds or removes %s", past[0], out)
	}
	seed, err := tagCommit(ctx, q.Repo, q.Remote, q.Tag)
	if err != nil {
		return d, err
	}
	for _, f := range families {
		for _, path := range []string{poolPath(q.Pools, f.Name), hashPath(poolPath(q.Pools, f.Name))} {
			rel, err := repoPath(ctx, q.Repo, path)
			if err != nil {
				return d, err
			}
			body, err := boundedRead(path)
			if err != nil {
				return d, refuse("pool-not-sealed", "%v", err)
			}
			tagged, err := gitRaw(ctx, q.Repo, "cat-file", "blob", seed+":"+rel)
			if err != nil || !bytes.Equal(tagged, body) {
				return d, refuse("pool-not-sealed-before-tag", "%s differs from %s", rel, q.Tag)
			}
		}
		p, _, err := loadPool(boundedRead, q.Pools, f.Name)
		if err != nil {
			return d, err
		}
		if p.Fixture {
			return d, refuse("fixture-evidence", "the %s pool is a fixture", f.Name)
		}
	}
	if d, err = computeDraw(boundedRead, q.Pools, seed); err != nil {
		return d, err
	}
	d.Tag = q.Tag
	return d, createJSON(q.Out, "held-out-already-drawn", d)
}

type unusable struct {
	Check  string `json:"check"`
	Detail string `json:"detail"`
}

// drawnCheck is what was measured on one drawn repository after the draw.
type drawnCheck struct {
	Family             string      `json:"family"`
	Slug               string      `json:"slug"`
	Runner             string      `json:"runner"`
	SHA                string      `json:"sha"`
	Licence            observation `json:"licence"`
	MergedPullRequests observation `json:"mergedPullRequests"`
	Untouched          *untouched  `json:"untouched"`
	Unusable           *unusable   `json:"unusable,omitempty"`
}

type drawnChecks struct {
	Profile  string       `json:"profile"`
	Fixture  bool         `json:"fixture"`
	Families []drawnCheck `json:"families"`
}

type listEntry struct {
	drawnCheck
	Status      string `json:"status"`
	FailedCheck string `json:"failedCheck,omitempty"`
}

type drawnList struct {
	Profile  string      `json:"profile"`
	Fixture  bool        `json:"fixture"`
	Seed     string      `json:"seed"`
	Families []listEntry `json:"families"`
}

// poolRunner returns the runner of a pool entry, or "" when there is none.
func poolRunner(pools []pool, family, slug string) string {
	for _, p := range pools {
		for _, e := range p.Entries {
			if p.Family == family && e.Slug == slug {
				return e.Runner
			}
		}
	}
	return ""
}

// freezeList turns the draw and its checks into the drawn list. A failing
// repository keeps its place with the failed check; nothing replaces it.
func freezeList(d draw, c drawnChecks, r rule, pools []pool) (drawnList, error) {
	l := drawnList{Profile: listProfile, Fixture: d.Fixture, Seed: d.Seed}
	if c.Profile != checksProfile {
		return l, refuse("checks-invalid", "profile %q", c.Profile)
	}
	if c.Fixture != d.Fixture {
		return l, refuse("fixture-evidence", "the draw and its checks are not both real or both fixtures")
	}
	if len(c.Families) > len(d.Families) {
		return l, refuse("checks-invalid", "%d checks for %d drawn repositories", len(c.Families), len(d.Families))
	}
	for i, f := range d.Families {
		if i >= len(c.Families) {
			return l, refuse("checks-incomplete", "no checks for %s, drawn for %s", f.Slug, f.Family)
		}
		e := listEntry{drawnCheck: c.Families[i], Status: statusUsable}
		if e.Family != f.Family || e.Slug != f.Slug {
			return l, refuse("held-out-not-drawn", "%s was not drawn for %s; %s was", e.Slug, f.Family, f.Slug)
		}
		if want := poolRunner(pools, f.Family, f.Slug); want == "" || e.Runner != want {
			return l, refuse("checks-invalid", "%s: runner %q, its pool entry says %q", e.Slug, e.Runner, want)
		}
		for _, o := range []observation{e.Licence, e.MergedPullRequests} {
			if msg := o.problem(); msg != "" {
				return l, refuse("checks-incomplete", "%s: a measured value %s", e.Slug, msg)
			}
		}
		var touch *refusal
		if err := e.Untouched.check(e.Slug); errors.As(err, &touch) && touch.Code == "touched-repository" {
			e.Status, e.FailedCheck = statusVoid, "untouched"
		} else if err != nil {
			return l, refuse("checks-incomplete", "%v", err)
		}
		switch {
		case e.Status == statusVoid:
		case e.Unusable != nil:
			if e.Unusable.Check == "" || e.Unusable.Detail == "" {
				return l, refuse("checks-incomplete", "%s is unusable with no failed check", e.Slug)
			}
			e.Status, e.FailedCheck = statusUnusable, e.Unusable.Check
		default:
			if !hexSHA1.MatchString(e.SHA) {
				return l, refuse("checks-incomplete", "%s has no pinned SHA", e.Slug)
			}
			for _, c := range []criterion{judgeLicence(r, e.Licence), judgeActivity(r, e.MergedPullRequests)} {
				if c.Result == fail {
					e.Status, e.FailedCheck = statusUnusable, c.Name
					break
				} else if c.Result != pass {
					return l, refuse("checks-incomplete", "%s: %s is %s", e.Slug, c.Name, c.Result)
				}
			}
		}
		l.Families = append(l.Families, e)
	}
	return l, nil
}
