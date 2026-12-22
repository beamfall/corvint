// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	poolProfile     = "proof-repositories-pool/1"
	resultUntouched = "untouched"
	// mentionOnly marks a match that only names the repository, for example as
	// a candidate in this change. Any other kind is a touch.
	mentionOnly = "candidate-mention"
	minPoolSize = 5
)

// families are the held-out families in record order, with the blocking
// runners a member can use.
var families = []struct {
	Name    string
	Runners []string
}{
	{"go", []string{"go"}},
	{"js-ts", []string{"vitest", "jest", "playwright"}},
	{"python", []string{"pytest"}},
	{"ruby", []string{"rspec", "minitest"}},
}

func familyIndex(name string) int {
	for i, f := range families {
		if f.Name == name {
			return i
		}
	}
	return -1
}

// knownTouched repositories were used by Corvint and are never held out.
var knownTouched = map[string]string{"go-chi/chi": "run-001 used it"}

type match struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// search is one query for earlier Corvint use of a repository.
type search struct {
	Scope   string  `json:"scope"`
	Query   string  `json:"query"`
	Date    string  `json:"date"`
	Matches []match `json:"matches"`
}

type untouched struct {
	Result   string   `json:"result"`
	Searches []search `json:"searches"`
}

func (u *untouched) check(slug string) error {
	if u == nil || len(u.Searches) == 0 {
		return refuse("untouched-search-missing", "%s records no search for earlier Corvint use", slug)
	}
	for _, s := range u.Searches {
		// An absent match list is not a search that found nothing.
		if s.Scope == "" || s.Query == "" || !validDate(s.Date) || s.Matches == nil {
			return refuse("untouched-search-missing", "%s has a search with no scope, query, date or match list", slug)
		}
		for _, m := range s.Matches {
			if m.Kind != mentionOnly {
				return refuse("touched-repository", "%s: %s is a %q match", slug, m.Path, m.Kind)
			}
		}
	}
	if u.Result != resultUntouched {
		return refuse("touched-repository", "%s records the result %q", slug, u.Result)
	}
	return nil
}

type poolEntry struct {
	Slug               string      `json:"slug"`
	URL                string      `json:"url"`
	Runner             string      `json:"runner"`
	Licence            observation `json:"licence"`
	MergedPullRequests observation `json:"mergedPullRequests"`
	Untouched          *untouched  `json:"untouched"`
	Notes              []string    `json:"notes"`
}

type pool struct {
	Profile string      `json:"profile"`
	Family  string      `json:"family"`
	Fixture bool        `json:"fixture,omitempty"`
	Entries []poolEntry `json:"entries"`
}

func poolPath(dir, family string) string { return filepath.Join(dir, "pool-"+family+".json") }

// check refuses a pool that cannot be sealed. named holds every repository
// outside the held-out set.
func (p pool) check(r rule, named []string) error {
	f := familyIndex(p.Family)
	if p.Profile != poolProfile || f < 0 {
		return refuse("pool-invalid", "profile %q, family %q", p.Profile, p.Family)
	}
	if len(p.Entries) < minPoolSize {
		return refuse("pool-too-small", "the %s pool has %d entries, want at least %d", p.Family, len(p.Entries), minPoolSize)
	}
	seen := map[string]bool{}
	for _, e := range p.Entries {
		if !slugPattern.MatchString(e.Slug) {
			return refuse("pool-invalid", "%s is not a lower-case owner/name", e.Slug)
		}
		if seen[e.Slug] {
			return refuse("pool-invalid", "%s is listed twice", e.Slug)
		}
		seen[e.Slug] = true
		if why, ok := knownTouched[e.Slug]; ok {
			return refuse("touched-repository", "%s: %s", e.Slug, why)
		}
		if slices.Contains(named, e.Slug) {
			return refuse("named-repository", "%s is a named repository or an alternate", e.Slug)
		}
		if !sameURL(e.URL, e.Slug) || !slices.Contains(families[f].Runners, e.Runner) {
			return refuse("pool-invalid", "%s needs its own URL and a %s runner, not %q", e.Slug, p.Family, e.Runner)
		}
		for _, o := range []observation{e.Licence, e.MergedPullRequests} {
			if msg := o.problem(); msg != "" {
				return refuse("pool-invalid", "%s: a measured value %s", e.Slug, msg)
			}
		}
		for _, c := range []criterion{judgeLicence(r, e.Licence), judgeActivity(r, e.MergedPullRequests)} {
			if c.Result != pass {
				return refuse("candidate-failed", "%s: %s is %s: %s", e.Slug, c.Name, c.Result, c.Value)
			}
		}
		if err := e.Untouched.check(e.Slug); err != nil {
			return err
		}
	}
	return nil
}

// loadPool reads a sealed pool and returns its digest.
func loadPool(read reader, dir, family string) (pool, string, error) {
	var p pool
	body, err := readHashedFrom(read, poolPath(dir, family), "pool-not-sealed", "pool-hash-mismatch", &p)
	if err != nil {
		return p, "", err
	}
	if p.Profile != poolProfile || p.Family != family || len(p.Entries) < minPoolSize {
		return p, "", refuse("pool-invalid", "%s holds no sealed %s pool", poolPath(dir, family), family)
	}
	return p, sha(body), nil
}

func loadPools(read reader, dir string) ([]pool, error) {
	var ps []pool
	for _, f := range families {
		p, _, err := loadPool(read, dir, f.Name)
		if err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, nil
}

// sealRef is the commit whose pools count as sealed.
type sealRef struct {
	name   string
	tagged bool
	repo   string
	commit string
}

// findSealRef names the commit that binds the pools in dir: the first
// candidate tag from firstCandidateTag on (PRR-V1-011) or, before any exists,
// the main branch, as published if the clone knows origin's. Commits on other
// refs are drafts. Outside a repository there is none; a repository in which
// the ref cannot be read is refused.
func findSealRef(ctx context.Context, dir string) (*sealRef, error) {
	tag, main, err := sealRefs(ctx, dir)
	if err != nil {
		return nil, err
	}
	ref := tag
	if ref == nil {
		ref = main
	}
	if ref == nil {
		return nil, nil
	}
	return ref, ref.resolve(ctx)
}

// sealRefs finds the first candidate tag and the main branch, unresolved. The
// tag is nil before the first candidate; both are nil outside a repository. A
// repository with neither is refused.
func sealRefs(ctx context.Context, dir string) (tag, main *sealRef, err error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, nil, err
	}
	if _, err := git(ctx, dir, "rev-parse", "--show-toplevel"); err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return nil, nil, nil
		}
		return nil, nil, refRefusal("%v", err)
	}
	const published, local = "refs/remotes/origin/main", "refs/heads/main"
	out, err := git(ctx, dir, "for-each-ref", "--format=%(refname)", "refs/tags", published, local)
	if err != nil {
		return nil, nil, refRefusal("%v", err)
	}
	first := 0
	for line := range strings.Lines(out) {
		name := strings.TrimSpace(line)
		// Git only warns about a broken ref and leaves it out.
		if !strings.HasPrefix(name, "refs/") {
			return nil, nil, refRefusal("%s", name)
		}
		candidate, isTag := strings.CutPrefix(name, "refs/tags/")
		switch {
		case isTag:
			if n := candidateNumber(candidate); n > 0 && (first == 0 || n < first) {
				first, tag = n, &sealRef{name: name, tagged: true, repo: dir}
			}
		case main == nil || name == published:
			main = &sealRef{name: name, repo: dir}
		}
	}
	if tag == nil && main == nil {
		return nil, nil, refRefusal("there is no candidate tag from %s on and no main branch to compare with", firstCandidateTag)
	}
	return tag, main, nil
}

func refRefusal(format string, a ...any) error { return refuse("seal-ref-unreadable", format, a...) }

func (s *sealRef) resolve(ctx context.Context) (err error) {
	if s.commit, err = git(ctx, s.repo, "rev-parse", "--verify", s.name+"^{commit}"); err != nil {
		return refRefusal("%s: %v", s.name, err)
	}
	return nil
}

// checkCommittedHashes refuses to hash a file again once a different hash of
// it was committed to main or tagged with the first candidate, even if that
// hash file has been deleted since. The history is read, so a shallow clone or
// a repository without a main branch is refused; a hash that only an unmerged
// branch holds is a draft and is not seen.
func checkCommittedHashes(ctx context.Context, path string) error {
	body, err := boundedRead(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tag, main, err := sealRefs(ctx, dir)
	if err != nil || tag == nil && main == nil {
		return err
	}
	if main == nil {
		return refRefusal("there is no main branch to compare %s with", path)
	}
	if out, err := git(ctx, dir, "rev-parse", "--is-shallow-repository"); err != nil || out != "false" {
		return refRefusal("a shallow clone does not show whether %s was hashed before", path)
	}
	rel, err := repoPath(ctx, dir, hashPath(path))
	if err != nil {
		return err
	}
	sum := sha(body)
	for _, ref := range []*sealRef{tag, main} {
		if ref == nil {
			continue
		}
		if err := ref.resolve(ctx); err != nil {
			return err
		}
		if err := ref.neverHashedOtherwise(ctx, path, rel, sum); err != nil {
			return err
		}
	}
	return nil
}

// neverHashedOtherwise reads every version of the hash file rel in the ref's
// history.
func (s *sealRef) neverHashedOtherwise(ctx context.Context, path, rel, sum string) error {
	commits, err := git(ctx, s.repo, "log", "--full-history", "--format=%H", s.commit, "--", ":(top,literal)"+rel)
	if err != nil {
		return refRefusal("%s: %v", s.name, err)
	}
	for _, commit := range strings.Fields(commits) {
		held, err := git(ctx, s.repo, "ls-tree", "--full-tree", "--name-only", commit, "--", rel)
		if err != nil {
			return refRefusal("%s: %v", s.name, err)
		}
		if held == "" {
			continue // the commit that deleted it
		}
		hashed, err := readHashFile(atCommit(ctx, s.repo, commit), hashPath(path))
		if err != nil {
			return refRefusal("%s: %v", s.name, err)
		}
		if hashed != sum {
			return refuse("rule-hash-mismatch", "%s is %s, but %s hashed it as %s in %s", path, sum, s.name, hashed, commit)
		}
	}
	return nil
}

// binds refuses a pool that differs from the one sealed at the ref. A main
// branch without a hash file has sealed nothing yet; a candidate tag without
// one was pushed too early, and sealing after it is refused.
func (s *sealRef) binds(ctx context.Context, dir, family, sum string) error {
	path := poolPath(dir, family)
	rel, err := repoPath(ctx, s.repo, hashPath(path))
	if err != nil {
		return err
	}
	held, err := git(ctx, s.repo, "ls-tree", "--full-tree", "--name-only", s.commit, "--", rel)
	if err != nil {
		return refuse("seal-ref-unreadable", "%s: %v", s.name, err)
	}
	if held == "" && s.tagged {
		return refuse("pool-not-sealed-before-tag", "%s has no %s", s.name, rel)
	}
	if held == "" {
		return nil
	}
	_, sealed, err := loadPool(atCommit(ctx, s.repo, s.commit), dir, family)
	if err != nil {
		return refuse("seal-ref-unreadable", "%s: %v", s.name, err)
	}
	if sealed != sum {
		return refuse("pool-hash-mismatch", "%s is %s, %s sealed it as %s", path, sum, s.name, sealed)
	}
	return nil
}

// sealPools checks all four pools, then writes their hash files. One failing
// pool seals none. A sealed pool that changed is refused, never resealed; the
// candidate tag or main counts, so deleting the hash file does not help.
func sealPools(ctx context.Context, dir string, r rule, alsoNamed []string) (map[string]string, error) {
	named := slices.Clone(alsoNamed)
	for _, s := range r.Named {
		named = append(named, s)
	}
	ref, err := findSealRef(ctx, dir)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	for _, f := range families {
		path := poolPath(dir, f.Name)
		var p pool
		var body []byte
		var err error
		if _, statErr := os.Lstat(hashPath(path)); errors.Is(statErr, os.ErrNotExist) {
			body, err = readStrict(path, &p)
		} else {
			body, err = readHashed(path, "pool-not-sealed", "pool-hash-mismatch", &p)
		}
		if err != nil {
			return nil, err
		}
		if p.Family != f.Name {
			return nil, refuse("pool-invalid", "%s holds the %q family", path, p.Family)
		}
		if err := p.check(r, named); err != nil {
			return nil, err
		}
		sums[f.Name] = sha(body)
		if ref != nil {
			if err := ref.binds(ctx, dir, f.Name, sums[f.Name]); err != nil {
				return nil, err
			}
		}
	}
	for _, f := range families {
		if err := writeHashFile(poolPath(dir, f.Name)); err != nil {
			return nil, err
		}
	}
	return sums, nil
}
