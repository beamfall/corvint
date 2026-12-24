// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	ruleProfile = "proof-repositories-rule/1"

	pass = "PASS"
	fail = "FAIL"
)

// rule is the selection rule (PRR-V1-001). Named binds the seven slugs, so a
// later swap changes the rule's hash.
// MaxSuiteMinutes limits the elapsed CI time that SuiteTime defines.
type rule struct {
	Profile                       string            `json:"profile"`
	Licences                      []string          `json:"licences"`
	MinTests                      float64           `json:"minTests"`
	MaxSuiteMinutes               float64           `json:"maxSuiteMinutes"`
	SuiteTime                     suiteDefinition   `json:"suiteTime"`
	MinGreenRatePercent           float64           `json:"minGreenRatePercent"`
	GreenRateWindowDays           int               `json:"greenRateWindowDays"`
	MinMergedPullRequests         float64           `json:"minMergedPullRequests"`
	MergedPullRequestWindowMonths int               `json:"mergedPullRequestWindowMonths"`
	PlaywrightRequiresRunningApp  bool              `json:"playwrightRequiresRunningApp"`
	Named                         map[string]string `json:"named"`
}

func (r rule) validate() error {
	if r.Profile != ruleProfile || len(r.Licences) == 0 || r.MinTests <= 0 || r.MaxSuiteMinutes <= 0 || r.MinGreenRatePercent <= 0 ||
		r.GreenRateWindowDays <= 0 || r.MinMergedPullRequests <= 0 || r.MergedPullRequestWindowMonths <= 0 {
		return refuse("rule-invalid", "profile %q needs every threshold", r.Profile)
	}
	if !r.SuiteTime.known() {
		return refuse("rule-invalid", "suiteTime is not the definition this tool applies")
	}
	if len(r.Named) != len(runners) {
		return refuse("rule-invalid", "%d named repositories, want %d", len(r.Named), len(runners))
	}
	for _, n := range runners {
		if !slugPattern.MatchString(r.Named[n]) {
			return refuse("rule-invalid", "no named repository for %s", n)
		}
	}
	return nil
}

// loadRule reads the rule for a command: every command that uses the rule
// comes through here. A rule that differs from its hash file, or from a hash
// committed for it, is refused, so an edited rule with a new hash file beside
// it is refused as well.
func loadRule(ctx context.Context, path string) (r rule, hashed bool, err error) {
	r, hashed, err = readRule(path)
	if err != nil {
		return r, hashed, err
	}
	return r, hashed, checkCommittedHashes(ctx, path)
}

// readRule reads the rule without its history. A rule with no hash file is not
// hashed yet, which callers report.
func readRule(path string) (r rule, hashed bool, err error) {
	if _, err = os.Lstat(hashPath(path)); errors.Is(err, os.ErrNotExist) {
		if err = readEvidence(path, &r); err != nil {
			return r, false, err
		}
		return r, false, r.validate()
	}
	body, err := readHashed(path, "rule-unhashed", "rule-hash-mismatch", &r)
	if err != nil {
		return r, false, err
	}
	if err := requireFields(path, body, &r); err != nil {
		return r, true, err
	}
	return r, true, r.validate()
}

// criterion is one rule check. Result is PASS, FAIL or the observation's own
// NOT_OBSERVED or NOT_RUN.
type criterion struct {
	Name, Result, Value, Source string
}

func judge(name string, o observation, value string, ok func() bool) criterion {
	if o.Status != observed {
		return criterion{name, o.Status, o.Reason, ""}
	}
	c := criterion{name, fail, value, o.Source}
	if ok() {
		c.Result = pass
	}
	return c
}

func judgeNumber(name string, o observation, unit string, ok func(float64) bool) criterion {
	v := 0.0
	if o.Value != nil {
		v = *o.Value
	}
	return judge(name, o, fmt.Sprintf("%g %s", v, unit), func() bool { return o.Value != nil && ok(v) })
}

func judgeLicence(r rule, o observation) criterion {
	return judge("licence", o, o.Text, func() bool { return slices.Contains(r.Licences, o.Text) })
}

func judgeActivity(r rule, o observation) criterion {
	return judgeNumber("merged-pull-requests", o, fmt.Sprintf("merged in %d months", r.MergedPullRequestWindowMonths),
		func(v float64) bool { return v >= r.MinMergedPullRequests })
}

// evaluate checks every rule criterion of one named repository.
func evaluate(r rule, m manifest) []criterion {
	g := m.Measured.GreenRate
	green := criterion{"green-rate", g.Status, g.Reason, ""}
	if g.Status == observed {
		green = criterion{"green-rate", fail, fmt.Sprintf("%.1f percent (%d of %d)", g.Percent, g.Successful, g.Completed), g.Source}
		// The exact ratio decides; the rounded percent is only for reading.
		if 100*float64(g.Successful) >= r.MinGreenRatePercent*float64(g.Completed) {
			green.Result = pass
		}
	}
	suite := m.Measured.SuiteMinutes
	cs := []criterion{
		judgeLicence(r, m.Measured.Licence),
		judgeNumber("tests", m.Measured.Tests, "tests", func(v float64) bool { return v >= r.MinTests }),
		judgeNumber("suite-minutes", suite.observation, fmt.Sprintf("minutes, median of %d runs", suite.Count), func(v float64) bool { return v <= r.MaxSuiteMinutes }),
		green,
		judgeActivity(r, m.Measured.MergedPullRequests),
	}
	if app := m.Measured.RunningApp; app != nil && r.PlaywrightRequiresRunningApp {
		cs = append(cs, judge("running-app", *app, app.Text, func() bool { return app.Text == "yes" }))
	}
	return cs
}

var criterionNames = []string{"licence", "tests", "suite-minutes", "green-rate", "merged-pull-requests", "running-app"}

// checkWindow refuses a green rate read over another window than the rule's.
// Both dates are days of the window, so 90 days end 89 days after the start.
func checkWindow(r rule, m manifest) error {
	g := m.Measured.GreenRate
	if g.Status != observed {
		return nil
	}
	start, err1 := time.Parse(time.DateOnly, g.WindowStart)
	end, err2 := time.Parse(time.DateOnly, g.WindowEnd)
	if err1 != nil || err2 != nil || end.Sub(start) != time.Duration(r.GreenRateWindowDays-1)*24*time.Hour {
		return refuse("manifest-invalid", "%s: greenRate window %s to %s is not %d days", m.Runner, g.WindowStart, g.WindowEnd, r.GreenRateWindowDays)
	}
	return nil
}

// requirePass refuses unless every criterion was measured and passes.
func requirePass(r rule, m manifest) error {
	if err := checkWindow(r, m); err != nil {
		return err
	}
	cs := evaluate(r, m)
	for _, c := range cs {
		if c.Result == fail {
			return refuse("rule-failed", "%s: %s fails %s: %s", m.Runner, m.Repository.Slug, c.Name, c.Value)
		}
	}
	for _, c := range cs {
		if c.Result != pass {
			return refuse("rule-values-unmeasured", "%s: %s %s is %s: %s", m.Runner, m.Repository.Slug, c.Name, c.Result, c.Value)
		}
	}
	return nil
}

// checkNotHeldOut keeps pool members out of the named set (PRR-V1-002).
func checkNotHeldOut(m manifest, pools []pool) error {
	for _, p := range pools {
		for _, e := range p.Entries {
			if e.Slug == m.Repository.Slug || slices.Contains(m.Alternates, e.Slug) {
				return refuse("held-out-repository", "%s is in the %s pool and cannot be a named repository or an alternate", e.Slug, p.Family)
			}
		}
	}
	return nil
}

// primaries are the repositories the G12a table in the change's design.md
// chose first. Any other named repository is a swap and needs its record.
var primaries = map[string]pin{
	"go":         {Slug: "prometheus/prometheus"},
	"vitest":     {Slug: "vuejs/core"},
	"jest":       {Slug: "prettier/prettier"},
	"playwright": {Slug: "freecodecamp/freecodecamp"},
	"pytest":     {Slug: "pydantic/pydantic"},
	"rspec":      {Slug: "rubocop/rubocop"},
	"minitest":   {Slug: "rails/rails", Subdirectory: "activesupport"},
}

func isPrimary(m manifest) bool {
	p := primaries[m.Runner]
	return m.Repository.Slug == p.Slug && m.Repository.Subdirectory == p.Subdirectory
}

// failsCriterion reports whether a measured value misses the named criterion.
// A value of the wrong kind proves no failure.
func failsCriterion(r rule, name string, o observation) bool {
	switch name {
	case "licence":
		return o.Text != "" && !slices.Contains(r.Licences, o.Text)
	case "running-app":
		return o.Text == "no"
	}
	if o.Value == nil {
		return false
	}
	switch v := *o.Value; name {
	case "tests":
		return v < r.MinTests
	case "suite-minutes":
		return v > r.MaxSuiteMinutes
	case "green-rate":
		return v < r.MinGreenRatePercent
	case "merged-pull-requests":
		return v < r.MinMergedPullRequests
	}
	return false
}

// unmeasurable reports a swap whose primary cannot be measured by the rule
// (PRR-V1-010): the source the rule reads does not exist for it. Only the green
// rate and the suite time qualify, and the evidence must say why, when, and
// where in the replaced repository that shows.
func (s *swap) unmeasurable() bool {
	e := s.Evidence
	if s.FailedCriterion != "green-rate" && s.FailedCriterion != "suite-minutes" {
		return false
	}
	if e.Status != notObserved || strings.TrimSpace(e.Reason) == "" || !validDate(e.Date) {
		return false
	}
	return inRepository(e.Source, s.Replaces)
}

// inRepository reports a GitHub page or API address of the repository: the
// slug must be the path's own owner and name segments.
func inRepository(source, slug string) bool {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	root := "/"
	switch strings.ToLower(u.Host) {
	case "github.com":
	case "api.github.com":
		root = "/repos/"
	default:
		return false
	}
	// A dot segment would lead out of the repository.
	if path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/") {
		return false
	}
	want := root + slug + "/"
	at := u.EscapedPath() + "/"
	return len(at) >= len(want) && strings.EqualFold(at[:len(want)], want)
}

// checkSwap checks a replacement for a primary that fails the rule or cannot
// be measured by it (PRR-V1-010).
func checkSwap(r rule, m manifest, pools []pool) error {
	if err := checkNotHeldOut(m, pools); err != nil {
		return err
	}
	if m.Runner == "minitest" && m.Repository.Slug == "rails/rails" {
		return refuse("owner-decision-required", "a second Rails component does not add diversity; the owner decides that swap")
	}
	s := m.Swap
	if s == nil || !slugPattern.MatchString(s.Replaces) || s.Replaces == m.Repository.Slug || !slices.Contains(criterionNames, s.FailedCriterion) {
		return refuse("swap-not-reported", "%s: the manifest names no replaced repository and failed criterion", m.Runner)
	}
	unmeasurable := s.unmeasurable()
	if p := s.Evidence.problem(); p != "" || s.Evidence.Status != observed && !unmeasurable {
		return refuse("swap-not-reported", "%s: the failed criterion's evidence is neither a measured value nor proof that the rule cannot measure it", m.Runner)
	}
	if want := primaries[m.Runner].Slug; s.Replaces != want {
		return refuse("swap-not-justified", "%s: the swap replaces %s, but the primary is %s", m.Runner, s.Replaces, want)
	}
	if !unmeasurable && !failsCriterion(r, s.FailedCriterion, s.Evidence) {
		return refuse("swap-not-justified", "%s: the evidence does not show that %s fails %s", m.Runner, s.Replaces, s.FailedCriterion)
	}
	if err := s.Untouched.check(m.Repository.Slug); err != nil {
		return err
	}
	return requirePass(r, m)
}

// loadNamed reads the seven named manifests.
func loadNamed(dir string) ([]manifest, error) {
	var ms []manifest
	for _, n := range runners {
		path := filepath.Join(dir, n+".json")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil, refuse("named-repository-missing", "no manifest %s", path)
		}
		m, err := loadManifest(path)
		if err != nil {
			return nil, err
		}
		if m.Runner != n || m.Role != "named" {
			return nil, refuse("manifest-invalid", "%s holds a %s manifest for %s", path, m.Role, m.Runner)
		}
		ms = append(ms, m)
	}
	return ms, nil
}

// checkRuleReady refuses to hash the rule until the seven named repositories
// are measured and pass, and none is held out.
func checkRuleReady(r rule, named []manifest, pools []pool) error {
	for _, m := range named {
		if r.Named[m.Runner] != m.Repository.Slug {
			return refuse("rule-invalid", "the rule names %s for %s, its manifest %s", r.Named[m.Runner], m.Runner, m.Repository.Slug)
		}
		if err := checkNotHeldOut(m, pools); err != nil {
			return err
		}
		if m.Swap != nil || !isPrimary(m) {
			if err := checkSwap(r, m, pools); err != nil {
				return err
			}
		}
		if err := requirePass(r, m); err != nil {
			return err
		}
	}
	return nil
}
