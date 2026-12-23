// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
)

const prFactsProfile = "fault-harness-pr-facts/1"

// prFacts are the PR facts git cannot supply. Whoever holds the hosting
// service's data writes them; this tool never uses the network.
type prFacts struct {
	Profile string   `json:"profile"`
	PRs     []prFact `json:"prs"`
}

type prFact struct {
	Number    int      `json:"number"`
	MergedAt  string   `json:"mergedAt"` // YYYY-MM-DD
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	ClosesBug bool     `json:"closesBug"`
	BaseSHA   string   `json:"baseSha"`
	HeadSHA   string   `json:"headSha"`
}

// ownedByRunner classifies one path as the runner's source or as a test file;
// neither for any other file. Only the runners with an adapter have an answer.
func ownedByRunner(runner, name string) (source, test bool) {
	base := path.Base(name)
	dirs := strings.Split(path.Dir(name), "/")
	switch runner {
	case "go":
		if path.Ext(base) != ".go" || slices.Contains(dirs, "testdata") || slices.Contains(dirs, "vendor") {
			return false, false
		}
		test = strings.HasSuffix(base, "_test.go")
	case "pytest":
		if path.Ext(base) != ".py" {
			return false, false
		}
		test = strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || base == "conftest.py" ||
			slices.Contains(dirs, "tests") || slices.Contains(dirs, "test")
	case "vitest", "jest":
		if !slices.Contains([]string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts", ".vue"}, path.Ext(base)) || strings.HasSuffix(base, ".d.ts") {
			return false, false
		}
		stem := strings.TrimSuffix(base, path.Ext(base))
		test = strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") || slices.Contains(dirs, "__tests__")
	case "rspec":
		if path.Ext(base) != ".rb" {
			return false, false
		}
		test = strings.HasSuffix(base, "_spec.rb") || slices.Contains(dirs, "spec")
	case "minitest":
		if path.Ext(base) != ".rb" {
			return false, false
		}
		test = strings.HasSuffix(base, "_test.rb") || slices.Contains(dirs, "test")
	default:
		return false, false
	}
	return !test, test
}

// revertObserver measures what A17 asks of a candidate revert, at the pin.
type revertObserver struct {
	h      *harness
	rule   revertRule
	root   string // the clone at the pin
	pin    string
	base   []RunResult
	counts map[string]int
}

// observe fills in the facts of one PR. ok is false for a PR that cannot
// qualify whatever its revert does; nothing is run for it.
func (o *revertObserver) observe(ctx context.Context, f prFact) (c candidatePR, ok bool, err error) {
	c = candidatePR{Number: f.Number, MergedAt: f.MergedAt, Title: f.Title, Labels: f.Labels, ClosesBug: f.ClosesBug, SourceFiles: []string{}, TestFiles: []string{}}
	if c.Labels == nil {
		c.Labels = []string{}
	}
	if !o.rule.isFix(c) {
		o.counts["not a fix"]++
		return c, false, nil
	}
	names, err := gitRaw(ctx, o.root, "diff", "--name-only", "-z", "--no-renames", f.BaseSHA, f.HeadSHA)
	if err != nil {
		if stopped(ctx, err) {
			return c, false, err
		}
		return c, false, refuse("pin-unavailable", "PR %d: %v", f.Number, err)
	}
	for _, name := range strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00") {
		source, test := ownedByRunner(o.h.cfg.Adapter.Runner(), name)
		if source {
			c.SourceFiles = append(c.SourceFiles, name)
		} else if test {
			c.TestFiles = append(c.TestFiles, name)
		}
	}
	if len(c.SourceFiles) == 0 || len(c.TestFiles) == 0 {
		o.counts["changes no source or no test"]++
		return c, false, nil
	}
	if _, err := git(ctx, o.root, "reset", "--quiet", "--hard", o.pin); err != nil {
		return c, false, err
	}
	if _, err := git(ctx, o.root, "clean", "-fdxq"); err != nil {
		return c, false, err
	}
	if err := applyRevert(ctx, o.root, revertFault{FixBase: f.BaseSHA, FixHead: f.HeadSHA, Paths: c.SourceFiles}); err != nil {
		if stopped(ctx, err) {
			return c, false, err
		}
		o.counts["revert does not apply"]++
		return c, true, nil
	}
	c.RevertApplies = true
	clean := passedEveryRun(o.base)
	fails := map[string]int{}
	for i := 0; i < o.rule.ConfirmRuns; i++ {
		run, err := o.h.cfg.Adapter.Run(ctx, o.root, nil)
		if err != nil {
			if stopped(ctx, err) {
				return c, false, fmt.Errorf("PR %d run %d: %w", f.Number, i+1, err)
			}
			// The adapter does not tell a build failure from a crash.
			// Neither gives a test outcome, so neither can qualify.
			c.RevertFailRuns = 0
			o.counts["revert does not build or run"]++
			return c, true, nil
		}
		best := 0
		for id, outcome := range run {
			if outcome == Fail && clean[id] {
				fails[id]++
			}
			best = max(best, fails[id])
		}
		c.RevertBuilds, c.RevertFailRuns = true, best
		if best <= i {
			o.counts["no test fails in every run"]++
			return c, true, nil // no test can still reach every run
		}
	}
	o.counts["qualifies"]++
	return c, true, nil
}

// observeReverts measures the fixes of the rule's frame, and of its extended
// frame only when the first holds too few, as the rule itself reads them.
func observeReverts(ctx context.Context, h *harness, p loadedPreregistration, rule revertRule, prs []prFact, notes io.Writer) (out candidates, err error) {
	out = candidates{Profile: candidatesProfile, PRs: []candidatePR{}}
	pin, err := time.Parse(time.DateOnly, p.Repository.PinDate)
	if err != nil {
		return out, err
	}
	seen := map[int]bool{}
	for _, f := range prs {
		if _, err := time.Parse(time.DateOnly, f.MergedAt); err != nil || f.Number <= 0 || seen[f.Number] || !hexSHA1.MatchString(f.BaseSHA) || !hexSHA1.MatchString(f.HeadSHA) {
			return out, fmt.Errorf("PR %d is repeated or lacks a merge date or full commits", f.Number)
		}
		seen[f.Number] = true
	}
	root, cleanup, err := h.clone(ctx, "reverts-"+p.Repository.SHA, p.Repository.SHA)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, cleanup()) }()
	base, err := h.measureBaseline(ctx, root, p.Repository.SHA)
	if err != nil {
		return out, err
	}
	o := &revertObserver{h: h, rule: rule, root: root, pin: p.Repository.SHA, base: base.Runs, counts: map[string]int{}}
	pass := func(from, to time.Time) (qualifying int, err error) {
		for _, f := range prs {
			merged, _ := time.Parse(time.DateOnly, f.MergedAt) // checked above
			if !merged.After(from) || merged.After(to) {
				continue
			}
			c, ok, err := o.observe(ctx, f)
			if err != nil {
				return 0, err
			}
			if !ok {
				continue
			}
			out.PRs = append(out.PRs, c)
			if rule.qualifies(c, from, to) {
				qualifying++
			}
			fmt.Fprintf(notes, "PR %d: applies %t, builds %t, failing runs %d\n", c.Number, c.RevertApplies, c.RevertBuilds, c.RevertFailRuns)
		}
		return qualifying, nil
	}
	frame := pin.AddDate(0, -rule.FrameMonths, 0)
	n, err := pass(frame, pin)
	if err == nil && n < rule.Take {
		_, err = pass(pin.AddDate(0, -rule.ExtendedFrameMonths, 0), frame)
	}
	for _, reason := range slices.Sorted(maps.Keys(o.counts)) {
		fmt.Fprintf(notes, "%d: %s\n", o.counts[reason], reason)
	}
	return out, err
}

func runObserveRevertsCommand(ctx context.Context, args []string, w io.Writer) int {
	fs := flags("observe-reverts", "--preregistration FILE --hash FILE --rule FILE --facts FILE --root DIR --clones DIR --out FILE [--RUNNER ARGV] [--timeout D]",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --rule revert-rule.json --facts go.pr-facts.json --root REPO_DIR --clones /tmp/fh-clones --out go.candidates.json", w)
	prereg := fs.String("preregistration", "", "pre-registration file")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	rulePath := fs.String("rule", "", "reverted-fix rule file whose SHA-256 the pre-registration holds (A17)")
	factsPath := fs.String("facts", "", "merged PRs with title, labels, date and commits ("+prFactsProfile+")")
	root := fs.String("root", "", "source repository holding the pin and every PR commit (read only)")
	clones := fs.String("clones", "", "existing private clone parent; the clone is removed at the end")
	goTest := fs.String("go-test", "go test", "space-separated argv prefix that runs `go test`")
	pytest := fs.String("pytest", "python -m pytest", "space-separated argv prefix that runs pytest")
	moreRunners := addRunnerFlags(fs)
	timeout := fs.Duration("timeout", 30*time.Minute, "wall bound per adapter command")
	out := fs.String("out", "", "write the observed facts ("+candidatesProfile+") for select-reverts and seal")
	if code := parse(fs, args, prereg, rulePath, factsPath, root, clones, out); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	rule, _, err := loadRule(*rulePath, p.RevertRule.SHA256)
	if err != nil {
		return refused(w, err)
	}
	body, err := boundedRead(*factsPath, 16<<20)
	if err != nil {
		return refused(w, err)
	}
	var facts prFacts
	if err := decodeStrict(body, &facts); err != nil {
		return refused(w, err)
	}
	if facts.Profile != prFactsProfile {
		return refused(w, fmt.Errorf("PR facts profile %q, want %s", facts.Profile, prFactsProfile))
	}
	adapter, err := adapterFor(p.Runner, moreRunners.apply(adapterOptions{GoTest: strings.Fields(*goTest), Pytest: strings.Fields(*pytest), Timeout: *timeout}))
	if err != nil {
		return refused(w, err)
	}
	cfg, err := resolveRun(*root, *clones, "git") // no planner runs here
	if err != nil {
		return refused(w, err)
	}
	cfg.Adapter = adapter
	observed, err := observeReverts(ctx, newHarness(cfg), p, rule, facts.PRs, w)
	if err != nil {
		return refused(w, err)
	}
	if err := report(w, *out, observed); err != nil {
		return refused(w, err)
	}
	return 0
}
