// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"math/big"
	"os"
	"path/filepath"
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
func computeDraw(dir, seed string) (draw, error) {
	d := draw{Profile: drawProfile, Algorithm: drawAlgorithm, Seed: seed}
	if !hexSHA1.MatchString(seed) {
		return d, refuse("seed-invalid", "%q is not a full lower-case commit SHA", seed)
	}
	for _, f := range families {
		p, sum, err := loadPool(dir, f.Name)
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

// verifyDraw recomputes a record from its seed and the sealed pools.
func verifyDraw(d draw, dir string) error {
	if d.Profile != drawProfile || d.Algorithm != drawAlgorithm {
		return refuse("draw-invalid", "profile %q, algorithm %q", d.Profile, d.Algorithm)
	}
	if !d.Fixture && d.Tag != firstCandidateTag {
		return refuse("seed-not-first-candidate", "%q is not %s", d.Tag, firstCandidateTag)
	}
	pools, err := loadPools(dir)
	if err != nil {
		return err
	}
	for _, p := range pools {
		if p.Fixture && !d.Fixture {
			return refuse("fixture-evidence", "the %s pool is a fixture", p.Family)
		}
	}
	want, err := computeDraw(dir, d.Seed)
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
	out, err := git(ctx, repo, "ls-remote", "--", remote, ref, ref+"^{}")
	if err != nil {
		return "", err
	}
	pushed := ""
	for line := range strings.Lines(out) {
		// An annotated tag also lists the commit it peels to; that one counts.
		if fields := strings.Fields(line); len(fields) == 2 && (pushed == "" || strings.HasSuffix(fields[1], "^{}")) {
			pushed = fields[0]
		}
	}
	if pushed != local {
		return "", refuse("candidate-tag-not-pushed", "%s is not pushed at %s; the remote has %q", tag, local, pushed)
	}
	return local, nil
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

// drawFromTag performs the one real draw. It refuses once any commit in the
// repository has held the record, even if the file was deleted since.
func drawFromTag(ctx context.Context, q drawRequest) (draw, error) {
	var d draw
	if q.Tag != firstCandidateTag {
		return d, refuse("seed-not-first-candidate", "%q is not %s, the first pushed candidate tag", q.Tag, firstCandidateTag)
	}
	out, err := repoPath(ctx, q.Repo, q.Out)
	if err != nil {
		return d, err
	}
	if _, err := os.Lstat(q.Out); !errors.Is(err, os.ErrNotExist) {
		return d, refuse("held-out-already-drawn", "%s exists", out)
	}
	if shallow, err := git(ctx, q.Repo, "rev-parse", "--is-shallow-repository"); err != nil {
		return d, err
	} else if shallow != "false" {
		return d, refuse("history-incomplete", "a shallow clone cannot prove that no draw was committed")
	}
	if past, err := git(ctx, q.Repo, "log", "--all", "--max-count=1", "--format=%H", "--", ":(top,literal)"+out); err != nil {
		return d, err
	} else if past != "" {
		return d, refuse("held-out-already-drawn", "commit %s holds or removes %s", past, out)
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
		p, _, err := loadPool(q.Pools, f.Name)
		if err != nil {
			return d, err
		}
		if p.Fixture {
			return d, refuse("fixture-evidence", "the %s pool is a fixture", f.Name)
		}
	}
	if d, err = computeDraw(q.Pools, seed); err != nil {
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

// freezeList turns the draw and its checks into the drawn list. A failing
// repository keeps its place with the failed check; nothing replaces it.
func freezeList(d draw, c drawnChecks, r rule) (drawnList, error) {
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
		if !slices.Contains(families[familyIndex(f.Family)].Runners, e.Runner) {
			return l, refuse("checks-invalid", "%s: runner %q", e.Slug, e.Runner)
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
