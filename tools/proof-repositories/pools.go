// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
		if s.Scope == "" || s.Query == "" || !validDate(s.Date) {
			return refuse("untouched-search-missing", "%s has a search with no scope, query or date", slug)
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
func loadPool(dir, family string) (pool, string, error) {
	var p pool
	body, err := readHashed(poolPath(dir, family), "pool-not-sealed", "pool-hash-mismatch", &p)
	if err != nil {
		return p, "", err
	}
	if p.Profile != poolProfile || p.Family != family || len(p.Entries) < minPoolSize {
		return p, "", refuse("pool-invalid", "%s holds no sealed %s pool", poolPath(dir, family), family)
	}
	return p, sha(body), nil
}

func loadPools(dir string) ([]pool, error) {
	var ps []pool
	for _, f := range families {
		p, _, err := loadPool(dir, f.Name)
		if err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, nil
}

// sealPools checks all four pools, then writes their hash files. One failing
// pool seals none. A sealed pool that changed is refused, never resealed.
func sealPools(dir string, r rule, alsoNamed []string) (map[string]string, error) {
	named := slices.Clone(alsoNamed)
	for _, s := range r.Named {
		named = append(named, s)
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
	}
	for _, f := range families {
		if err := writeHashFile(poolPath(dir, f.Name)); err != nil {
			return nil, err
		}
	}
	return sums, nil
}
