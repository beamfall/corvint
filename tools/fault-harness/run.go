// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/python"
	"github.com/Beamfall/corvint/internal/testid"
)

// confirmRuns is the number of faulted runs a kill needs, and of baseline runs
// (FIH-V1-004, FIH-V1-005).
const confirmRuns = 3

// harnessCase is one sealed PR: the faults put into the tree at HeadSHA, whose
// plan is computed against BaseSHA.
type harnessCase struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"` // revert, mutants or non-code
	PR             int     `json:"pr"`
	BaseSHA        string  `json:"baseSha"`
	HeadSHA        string  `json:"headSha"`
	FillsShortfall bool    `json:"fillsShortfall,omitempty"`
	Faults         []fault `json:"faults"`
}

// Fault statuses.
const (
	faultKilled = "KILLED"  // at least one confirmed kill
	faultNoKill = "NO_KILL" // no confirmed kill, or the faulted tree did not build or run
	faultError  = "ERROR"   // a failed measurement after a confirmed kill
)

// Drop reasons of a fault without a confirmed kill, for the verdict's count.
const (
	dropNoFailure  = "no-confirmed-kill"       // no test failed in all faulted runs and passed every baseline run
	dropTreeBroken = "tree-does-not-run"       // the faulted tree did not build, or no outcome came of it
	dropNoEvidence = "fails-without-the-fault" // every failing test also fails on the clean head
)

type faultResult struct {
	ID       string      `json:"id"`
	Status   string      `json:"status"`
	Planned  bool        `json:"planned"`
	PlanKind string      `json:"planKind,omitempty"` // NARROWED, FULL or UNKNOWN
	Tier     string      `json:"tier,omitempty"`
	Plan     []planEntry `json:"plan,omitempty"`
	// PlanOther counts the selections other measurements own, by selection
	// kind or runner. PlanNoTests lists the units of Plan that have no test
	// in the first faulted run; the selected run leaves them out.
	PlanOther      map[string]int `json:"planOther,omitempty"`
	PlanNoTests    []string       `json:"planNoTests,omitempty"`
	DependentUnits []string       `json:"dependentUnits,omitempty"`
	Kills          []string       `json:"kills,omitempty"`
	// NotEvidence lists the tests that failed in every faulted run but did
	// not pass the same runs of the case head without the fault
	// (FIH-V1-005): they are no kills.
	NotEvidence []string `json:"notEvidence,omitempty"`
	Misses      []string `json:"misses,omitempty"`
	Detail      string   `json:"detail,omitempty"`
	// Dropped is the drop reason of a NO_KILL fault.
	Dropped string `json:"dropped,omitempty"`
}

// Case statuses.
const (
	caseCounted  = "KILLED"   // at least one fault has a confirmed kill
	caseDropped  = "NO_KILL"  // no fault was killed (FIH-V1-005)
	caseExcluded = "EXCLUDED" // a pinned input could not be reproduced
	caseError    = "ERROR"
)

type caseResult struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	PR             int    `json:"pr"`
	HeadSHA        string `json:"headSha"`
	Status         string `json:"status"`
	ExcludedReason string `json:"excludedReason,omitempty"`
	// ExcludedEvidence is the pin-unavailable refusal the run recorded:
	// the head and the failed checkout or rev-parse.
	ExcludedEvidence string        `json:"excludedEvidence,omitempty"`
	Error            string        `json:"error,omitempty"`
	Faults           []faultResult `json:"faults"`
}

// baselineRuns holds the three full-suite runs at one head and their
// evaluation.
type baselineRuns struct {
	SHA    string
	Runs   []RunResult
	Record baselineRecord
}

// passedEveryRun lists the tests that passed in all runs.
func passedEveryRun(runs []RunResult) map[string]bool {
	clean := map[string]bool{}
	if len(runs) == 0 {
		return clean
	}
	for id, o := range runs[0] {
		if o != Pass {
			continue
		}
		ok := true
		for _, r := range runs[1:] {
			ok = ok && r[id] == Pass
		}
		if ok {
			clean[id] = true
		}
	}
	return clean
}

// confirmKills returns the tests that failed in every faulted run and passed
// in every baseline run (FIH-V1-005). Two failures in three are no kill.
func confirmKills(baseline, faulted []RunResult) []string {
	if len(baseline) != confirmRuns || len(faulted) != confirmRuns {
		return nil
	}
	clean := passedEveryRun(baseline)
	var kills []string
	for id, o := range faulted[0] {
		if o != Fail || !clean[id] {
			continue
		}
		ok := true
		for _, r := range faulted[1:] {
			ok = ok && r[id] == Fail
		}
		if ok {
			kills = append(kills, id)
		}
	}
	slices.Sort(kills)
	return kills
}

// findMisses returns each confirmed kill the selected run did not execute and
// see fail (FIH-V1-006). A miss is never waived as a flake.
func findMisses(kills []string, entries []planEntry, selected RunResult) []string {
	var misses []string
	for _, k := range kills {
		if !selects(entries, k) || selected[k] != Fail {
			misses = append(misses, k)
		}
	}
	return misses
}

// planEntries maps the selections of a receipt to the entries runner executes,
// under the unit its adapter reports tests by. files are the tree's tracked
// files. Selections that belong to another measurement (driver targets, CI
// jobs, declared consumers, another runner's units) are counted in other. No
// selection is skipped: one of an unknown kind or namespace, or one of the
// runner's own that names no tracked test file, is an error (FIH-V1-006).
func planEntries(runner string, r receipt, files []string) (out []planEntry, other map[string]int, err error) {
	other = map[string]int{}
	tracked := map[string]bool{}
	for _, f := range files {
		tracked[f] = true
	}
	var pythonFiles map[string][]string
	var unnamed []string
	for _, s := range r.Plan.Selected {
		switch s.Kind {
		case "":
		case affected.SelectionKindDriverTarget, affected.SelectionKindCIJob, "DECLARED_CONSUMER":
			other[s.Kind]++
			continue
		default:
			return nil, nil, fmt.Errorf("plan selects %q of unknown kind %q", s.UnitID, s.Kind)
		}
		owner, ok := testid.UnitRunner(s.UnitID)
		if !ok {
			return nil, nil, fmt.Errorf("plan selects unit %q in no known runner namespace", s.UnitID)
		}
		if owner != runner {
			// A test file whose runner Corvint could not name may be this
			// runner's. A plan with unknowns runs the whole suite anyway.
			if owner == testid.UnknownRunner && slices.Contains([]string{testid.Vitest, testid.Jest, testid.Playwright}, runner) &&
				r.Plan.Scope != "UNKNOWN" && len(r.Plan.Unknown) == 0 {
				unnamed = append(unnamed, s.UnitID)
			}
			other[owner]++
			continue
		}
		units := []string{s.UnitID}
		switch runner {
		case testid.Go: // the Go adapter reports tests under the printed unit
		case testid.Pytest:
			if pythonFiles == nil {
				pythonFiles = python.TestFiles(files)
			}
			units = nil
			for _, f := range pythonFiles[s.UnitID] {
				id, err := testid.New(testid.Pytest, f)
				if err != nil {
					return nil, nil, err
				}
				units = append(units, id.String())
			}
			if len(units) > 1 && len(s.Run) > 0 {
				return nil, nil, fmt.Errorf("plan names tests of unit %q, which holds %d files", s.UnitID, len(units))
			}
		default:
			id, ok := testid.FromUnit(s.UnitID, nil)
			if !ok || !tracked[id.File] {
				units = nil
				break
			}
			units = []string{id.String()}
		}
		if len(units) == 0 {
			return nil, nil, fmt.Errorf("plan selects unit %q, which names no tracked %s test file", s.UnitID, runner)
		}
		for _, u := range units {
			out = append(out, planEntry{Unit: u, Run: slices.Clone(s.Run)})
		}
	}
	if err := unknownRunnerError(runner, unnamed); err != nil {
		return nil, nil, err
	}
	slices.SortFunc(out, func(a, b planEntry) int { return strings.Compare(a.Unit, b.Unit) })
	return out, other, nil
}

// splitRunnable parts entries into those whose unit has a test in the suite run
// and the units without one, such as a conftest.py the planner lists as a test
// file. A runner refuses a selected file that reports no test.
func splitRunnable(entries []planEntry, suite RunResult) (runnable []planEntry, without []string) {
	units := map[string]bool{}
	for id := range suite {
		units[testUnit(id)] = true
	}
	for _, e := range entries {
		if units[e.Unit] {
			runnable = append(runnable, e)
		} else {
			without = append(without, e.Unit)
		}
	}
	return runnable, without
}

// planKind classifies a receipt: UNKNOWN when it is not bounded or names
// unknowns, FULL when it runs every unit of the suite whole, else NARROWED.
func planKind(r receipt, entries []planEntry, suite []RunResult) string {
	if r.Plan.Scope == "UNKNOWN" || len(r.Plan.Unknown) > 0 {
		return "UNKNOWN"
	}
	whole := map[string]bool{}
	for _, e := range entries {
		if len(e.Run) == 0 {
			whole[e.Unit] = true
		}
	}
	for _, run := range suite {
		for id := range run {
			if !whole[testUnit(id)] {
				return "NARROWED"
			}
		}
	}
	return "FULL"
}

type runConfig struct {
	Source  string // read-only source repository
	Clones  string // existing private parent for per-case clones
	Binary  string // planner binary
	Adapter Adapter
	// Unrunnable names tests declared unrunnable in the pinned image.
	Unrunnable []string
	// PinSHA, when set, is the one commit whose baseline serves every case
	// (FIH-V1-010 measure 1); empty measures each case head.
	PinSHA string
	// ConfirmFailingOnly confirms kills by rerunning only the tests that
	// failed in the first faulted run (FIH-V1-010 measure 2).
	ConfirmFailingOnly bool
}

// maxCostMeasures counts the FIH-V1-010 measures the harness applies itself.
// The third, a second reference host, is the operator's.
const maxCostMeasures = 2

// harness carries the baselines measured so far, one per measured commit.
type harness struct {
	cfg runConfig
	// git runs the clone's Git steps; nil is the real git. Tests replace it
	// to stop a step deterministically.
	git       func(ctx context.Context, root string, args ...string) (string, error)
	baselines map[string]baselineRuns
	order     []string               // commits in the order their baselines ran
	clean     map[string][]RunResult // runs without a fault, by head and entries
	suites    map[string]RunResult   // one whole run without a fault, by head
}

// baselineRecords returns the evaluated baselines in the order they ran.
func (h *harness) baselineRecords() []baselineRecord {
	out := []baselineRecord{}
	for _, sha := range h.order {
		out = append(out, h.baselines[sha].Record)
	}
	return out
}

func newHarness(cfg runConfig) *harness {
	return &harness{cfg: cfg, baselines: map[string]baselineRuns{}, clean: map[string][]RunResult{}, suites: map[string]RunResult{}}
}

// measureBaseline runs the whole suite three times in root, checked out at
// commit, and evaluates it.
func (h *harness) measureBaseline(ctx context.Context, root, commit string) (baselineRuns, error) {
	base := baselineRuns{SHA: commit}
	for i := 0; i < confirmRuns; i++ {
		run, err := h.cfg.Adapter.Run(ctx, root, nil)
		if err != nil {
			return base, fmt.Errorf("baseline run %d: %w", i+1, err)
		}
		base.Runs = append(base.Runs, run)
	}
	var err error
	base.Record, err = evaluateBaseline(commit, base.Runs, h.cfg.Unrunnable)
	return base, err
}

// baselineFor returns the baseline of the case head checked out in root, or of
// the repository pin under FIH-V1-010 measure 1, and measures it once.
func (h *harness) baselineFor(ctx context.Context, root, head string) (base baselineRuns, err error) {
	commit := head
	if h.cfg.PinSHA != "" {
		commit = h.cfg.PinSHA
	}
	if base, ok := h.baselines[commit]; ok {
		return base, nil
	}
	if commit != head {
		pinned, cleanup, err := h.clone(ctx, "baseline-"+commit, commit)
		if err != nil {
			return base, fmt.Errorf("baseline of the repository pin: %w", err)
		}
		defer func() { err = errors.Join(err, cleanup()) }()
		root = pinned
	}
	if base, err = h.measureBaseline(ctx, root, commit); err != nil {
		return base, err
	}
	h.baselines[commit] = base
	h.order = append(h.order, commit)
	return base, nil
}

// unprovenFailures lists the tests that failed in every faulted run and did not
// pass every run of a baseline measured at another commit than the case head.
// That baseline cannot say whether the fault made them fail (FIH-V1-010). A
// test the operator declared unrunnable is left out, as in every baseline.
func (h *harness) unprovenFailures(base baselineRuns, head string, faulted []RunResult) []string {
	if base.SHA == head || len(faulted) != confirmRuns {
		return nil
	}
	clean := passedEveryRun(base.Runs)
	var out []string
	for id, o := range faulted[0] {
		if o == Fail && faulted[1][id] == Fail && faulted[2][id] == Fail && !clean[id] && !slices.Contains(h.cfg.Unrunnable, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// checkNothingLost refuses a whole faulted run that lacks a test the baseline
// passed: a runner that stopped early reports the rest nowhere, and a kill among
// them would be lost (FIH-V1-005). When the baseline ran another commit, a whole
// run of the clean head tells a lost test from one the change itself removed.
func (h *harness) checkNothingLost(ctx context.Context, root, head string, base baselineRuns, run RunResult) error {
	absent := func(tests map[string]bool) []string {
		var ids []string
		for id := range tests {
			if _, ok := run[id]; !ok {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		return ids
	}
	ids := absent(passedEveryRun(base.Runs))
	if len(ids) > 0 && base.SHA != head {
		suite, err := h.cleanSuite(ctx, root, head)
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(id string) bool { _, ok := suite[id]; return !ok })
	}
	if len(ids) == 0 {
		return nil
	}
	return lostOutcomes("%d test(s) that pass without the fault have no result, first %s", len(ids), ids[0])
}

// checkAgainstHead refuses a whole faulted run that lacks a test the clean head
// passes. One whole run of the head decides it, unless a test is absent: a test
// whose name changes from run to run always is, so three runs must then agree.
func (h *harness) checkAgainstHead(ctx context.Context, root, head string, run RunResult) error {
	suite, err := h.cleanSuite(ctx, root, head)
	if err != nil {
		return err
	}
	lost := h.checkNothingLost(ctx, root, head, baselineRuns{SHA: head, Runs: []RunResult{suite}}, run)
	if lost == nil {
		return nil
	}
	clean, err := h.cleanRuns(ctx, root, head, nil)
	if err != nil {
		return err
	}
	return h.checkNothingLost(ctx, root, head, baselineRuns{SHA: head, Runs: clean}, run)
}

// failingEntries names the tests that failed in run and that a rerun can still
// confirm as kills: those that passed every baseline run and, when the baseline
// ran another commit than head, every other one too.
func (h *harness) failingEntries(base baselineRuns, head string, run RunResult) []planEntry {
	clean := passedEveryRun(base.Runs)
	candidate := func(id string) bool {
		return clean[id] || base.SHA != head && !slices.Contains(h.cfg.Unrunnable, id)
	}
	byUnit := map[string][]string{}
	for id, o := range run {
		if unit, name, ok := strings.Cut(id, "#"); ok && o == Fail && candidate(id) {
			byUnit[unit] = append(byUnit[unit], name)
		}
	}
	var out []planEntry
	for unit, names := range byUnit {
		slices.Sort(names)
		out = append(out, planEntry{Unit: unit, Run: names})
	}
	slices.SortFunc(out, func(a, b planEntry) int { return strings.Compare(a.Unit, b.Unit) })
	return out
}

// unselectedFailure names a test that failed in run, that a rerun could confirm
// as a kill (failingEntries) and that plan does not select, or "".
func (h *harness) unselectedFailure(base baselineRuns, head string, run RunResult, plan []planEntry) string {
	for _, e := range h.failingEntries(base, head, run) {
		for _, name := range e.Run {
			if id := e.Unit + "#" + name; !selects(plan, id) {
				return id
			}
		}
	}
	return ""
}

// runCase clones the source at the case head, measures the baseline
// once, then puts each fault in and confirms kills and misses. The clone is
// removed afterwards; the source is never written.
func (h *harness) runCase(ctx context.Context, c harnessCase) (r caseResult) {
	r = caseResult{ID: c.ID, Kind: c.Kind, PR: c.PR, HeadSHA: c.HeadSHA, Status: caseError, Faults: []faultResult{}}
	err := func() error {
		root, cleanup, err := h.clone(ctx, c.ID, c.HeadSHA)
		if err != nil {
			if refusalCode(err) == "pin-unavailable" {
				// The refusal names the unavailable head and the failed
				// checkout or rev-parse; verdict admits the exclusion only
				// with it (review P2-A).
				r.Status, r.ExcludedReason, r.ExcludedEvidence = caseExcluded, "pin-unavailable", err.Error()
				return nil
			}
			return err
		}
		defer func() {
			if err := cleanup(); err != nil {
				r.Status, r.Error = caseError, "clone cleanup: "+err.Error()
			}
		}()
		base, err := h.baselineFor(ctx, root, c.HeadSHA)
		if err != nil {
			return err
		}
		killed := false
		for _, f := range c.Faults {
			fr := h.runFault(ctx, root, c, f, base)
			r.Faults = append(r.Faults, fr)
			switch fr.Status {
			case faultError:
				return fmt.Errorf("fault %s: %s", f.ID, fr.Detail)
			case faultKilled:
				killed = true
			}
		}
		r.Status = caseDropped
		if killed {
			r.Status = caseCounted
		}
		return nil
	}()
	if err != nil {
		r.Status, r.Error = caseError, err.Error()
	}
	return r
}

func (h *harness) runFault(ctx context.Context, root string, c harnessCase, f fault, base baselineRuns) (fr faultResult) {
	fr = faultResult{ID: f.ID, Status: faultError}
	fail := func(err error) faultResult { fr.Detail = err.Error(); return fr }
	if err := checkoutClean(ctx, root, c.HeadSHA); err != nil {
		return fail(err)
	}
	if err := applyFault(ctx, root, f); err != nil {
		return fail(err)
	}
	paths, err := commitAll(ctx, root, "fault "+f.ID)
	if err != nil {
		return fail(err)
	}
	if len(paths) == 0 {
		return fail(errors.New("fault changed no tracked path (possibly ignored file)"))
	}
	// The plan and the dependent units are recorded for every fault, killed
	// or not, so a quarantined test the plan omits is counted (FIH-V1-004).
	p, err := plan(ctx, root, h.cfg.Binary, c.BaseSHA)
	if err != nil {
		return fail(err)
	}
	fr.Tier = p.Plan.Tier
	files, err := git(ctx, root, "ls-files", "-z")
	if err != nil {
		return fail(err)
	}
	if fr.Plan, fr.PlanOther, err = planEntries(h.cfg.Adapter.Runner(), p, strings.Split(files, "\x00")); err != nil {
		return fail(err)
	}
	if err := unattributed(ctx, root, h.cfg.Adapter.Runner(), p, base.Runs); err != nil {
		return fail(err)
	}
	fr.PlanKind = planKind(p, fr.Plan, base.Runs)
	diff, err := git(ctx, root, "diff", "--name-only", "--no-renames", c.BaseSHA, "HEAD")
	if err != nil {
		return fail(err)
	}
	if diff != "" {
		if fr.DependentUnits, err = h.cfg.Adapter.DependentUnits(ctx, root, strings.Split(diff, "\n")); err != nil {
			return fail(err)
		}
	}
	fr.Planned = true
	var faulted []RunResult
	var whole []bool      // by faulted run: it ran the whole suite
	var rerun []planEntry // nil runs the whole suite
	for i := 0; i < confirmRuns; i++ {
		run, err := h.cfg.Adapter.Run(ctx, root, rerun)
		if err == nil && rerun != nil {
			_, err = checkRan(h.cfg.Adapter.Runner(), rerun, run)
		}
		if err != nil && rerun != nil && !stopped(ctx, err) {
			// The failing tests alone gave no clean outcomes. Only the
			// whole suite can then say whether the fault is killed.
			rerun = nil
			run, err = h.cfg.Adapter.Run(ctx, root, nil)
		}
		if err != nil {
			// Cancellation, the harness's own wall timeout or an unproved
			// process cleanup says nothing about the fault: it is a failed measurement, so the verdict
			// is INVALID (G3). So is a run that lost part of its outcomes.
			if stopped(ctx, err) || errors.Is(err, errLostOutcomes) {
				return fail(fmt.Errorf("faulted run %d: %w", i+1, err))
			}
			// So is one after a test the plan leaves out failed, in an earlier
			// run or in another Go package: dropping it would hide the miss.
			reported := slices.Clone(faulted)
			if partial := (*brokenPackages)(nil); errors.As(err, &partial) {
				reported = append(reported, partial.Reported)
			}
			for _, r := range reported {
				if id := h.unselectedFailure(base, c.HeadSHA, r, fr.Plan); id != "" && fr.PlanKind != "UNKNOWN" {
					return fail(fmt.Errorf("faulted run %d broke, but test %s, which the plan does not select, failed: %w", i+1, id, err))
				}
			}
			// A fault-induced build failure or crash, including the
			// runner's own test timeout panic, is not counted (G3,
			// AEO-V0-004): it joins the dropped count.
			fr.Status, fr.Dropped, fr.Detail = faultNoKill, dropTreeBroken, fmt.Sprintf("faulted run %d: %v", i+1, err)
			return fr
		}
		if rerun == nil {
			if err := h.checkNothingLost(ctx, root, c.HeadSHA, base, run); err != nil {
				return fail(fmt.Errorf("faulted run %d: %w", i+1, err))
			}
		}
		faulted, whole = append(faulted, run), append(whole, rerun == nil)
		if i > 0 {
			continue
		}
		if err := unattributed(ctx, root, h.cfg.Adapter.Runner(), p, faulted); err != nil {
			return fail(err)
		}
		if h.cfg.PinSHA != "" {
			// The pin's suite is not the head's, so whether the plan is
			// the whole suite is read from the head's own run.
			fr.PlanKind = planKind(p, fr.Plan, faulted)
		}
		if h.cfg.ConfirmFailingOnly {
			if base.SHA != c.HeadSHA {
				// The reruns below never run the whole suite again, so this is
				// where a test the pin lacks is found missing.
				if err := h.checkAgainstHead(ctx, root, c.HeadSHA, run); err != nil {
					return fail(fmt.Errorf("faulted run %d: %w", i+1, err))
				}
			}
			if rerun = h.failingEntries(base, c.HeadSHA, run); len(rerun) == 0 {
				break
			}
		}
	}
	fr.Kills = confirmKills(base.Runs, faulted)
	unproven := h.unprovenFailures(base, c.HeadSHA, faulted)
	fr.Kills = append(fr.Kills, unproven...)
	if len(fr.Kills) == 0 {
		fr.Status, fr.Dropped, fr.Detail = faultNoKill, dropNoFailure, "no test failed in all faulted runs after passing every baseline run"
		return fr
	}
	if base.SHA != c.HeadSHA || rerun != nil {
		// The baseline ran another tree, or other tests together, than the
		// faulted runs: only the same runs without the fault show that the
		// fault made these tests fail.
		clean, err := h.cleanRuns(ctx, root, c.HeadSHA, rerun)
		if err != nil {
			return fail(err)
		}
		passed := passedEveryRun(clean)
		if rerun == nil {
			// These runs also show the tests the baseline's commit lacks.
			for i, run := range faulted {
				if !whole[i] {
					continue
				}
				if err := h.checkNothingLost(ctx, root, c.HeadSHA, baselineRuns{SHA: c.HeadSHA, Runs: clean}, run); err != nil {
					return fail(fmt.Errorf("faulted run %d: %w", i+1, err))
				}
			}
		}
		if at := slices.IndexFunc(unproven, func(id string) bool { return !passed[id] }); at >= 0 {
			return fail(fmt.Errorf("test %s fails with the fault, but it did not pass every baseline run at %s nor three runs of the case head without the fault, so nothing says whether the fault is its cause", unproven[at], base.SHA))
		}
		fr.NotEvidence = slices.DeleteFunc(slices.Clone(fr.Kills), func(id string) bool { return passed[id] })
		fr.Kills = slices.DeleteFunc(fr.Kills, func(id string) bool { return !passed[id] })
		slices.Sort(fr.Kills)
		if len(fr.Kills) == 0 {
			fr.Status, fr.Dropped, fr.Kills = faultNoKill, dropNoEvidence, nil
			fr.Detail = "every failing test also fails without the fault"
			return fr
		}
	}
	var runnable []planEntry
	runnable, fr.PlanNoTests = splitRunnable(fr.Plan, faulted[0])
	if fr.PlanKind == "NARROWED" {
		selected := RunResult{}
		if len(runnable) > 0 {
			if selected, err = h.cfg.Adapter.Run(ctx, root, runnable); err != nil {
				return fail(fmt.Errorf("selected run: %w", err))
			}
		}
		fr.Misses = findMisses(fr.Kills, fr.Plan, selected)
	}
	fr.Status = faultKilled
	return fr
}

// cleanRuns runs entries (nil: the whole suite) three times on the case head
// without a fault and puts the faulted commit back. The runs are kept per head
// and entries. A run that gives no clean outcomes is an error: nothing then says
// whether the failures seen with the fault are kills.
func (h *harness) cleanRuns(ctx context.Context, root, head string, entries []planEntry) (runs []RunResult, err error) {
	key, err := json.Marshal([]any{head, entries})
	if err != nil {
		return nil, err
	}
	if runs, ok := h.clean[string(key)]; ok {
		return runs, nil
	}
	if runs, err = h.runWithoutFault(ctx, root, head, entries, confirmRuns); err != nil {
		return nil, err
	}
	h.clean[string(key)] = runs
	if entries == nil {
		h.suites[head] = runs[0]
	}
	return runs, nil
}

// cleanSuite is one whole run of the case head without a fault, kept per head.
func (h *harness) cleanSuite(ctx context.Context, root, head string) (RunResult, error) {
	if run, ok := h.suites[head]; ok {
		return run, nil
	}
	runs, err := h.runWithoutFault(ctx, root, head, nil, 1)
	if err != nil {
		return nil, err
	}
	h.suites[head] = runs[0]
	return runs[0], nil
}

func (h *harness) runWithoutFault(ctx context.Context, root, head string, entries []planEntry, n int) ([]RunResult, error) {
	faulted, err := git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	if err := checkoutClean(ctx, root, head); err != nil {
		return nil, err
	}
	var runs []RunResult
	for i := range n {
		run, err := h.cfg.Adapter.Run(ctx, root, entries)
		if err != nil {
			return nil, fmt.Errorf("run %d without the fault: %w", i+1, err)
		}
		runs = append(runs, run)
	}
	return runs, checkoutClean(ctx, root, faulted)
}

// checkoutClean puts root at commit and removes every other file.
func checkoutClean(ctx context.Context, root, commit string) error {
	if _, err := git(ctx, root, "reset", "--quiet", "--hard", commit); err != nil {
		return err
	}
	_, err := git(ctx, root, "clean", "-fdxq")
	return err
}

// clone makes a private clone of the source at sha under the clone parent.
func (h *harness) clone(ctx context.Context, id, sha string) (string, func() error, error) {
	source, err := filepath.EvalSymlinks(h.cfg.Source)
	if err != nil {
		return "", nil, err
	}
	parent, err := filepath.EvalSymlinks(h.cfg.Clones)
	if err != nil {
		return "", nil, err
	}
	if rel, err := filepath.Rel(source, parent); err != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return "", nil, errors.New("clone parent must be outside source repository")
	}
	root := filepath.Join(parent, id)
	// Reserve the destination atomically so a concurrent run sharing the
	// parent can neither reuse nor delete this case's clone.
	if err := os.Mkdir(root, 0o700); err != nil {
		return "", nil, fmt.Errorf("clone destination already exists or is unreadable: %s: %w", root, err)
	}
	cleanup := func() error { return os.RemoveAll(root) }
	run := h.git
	if run == nil {
		run = git
	}
	if _, err := run(ctx, parent, "clone", "--quiet", "--no-hardlinks", "--shared", "--no-checkout", source, root); err != nil {
		return "", nil, errors.Join(ctx.Err(), err, cleanup())
	}
	// A checkout or rev-parse stopped by cancellation, the wall bound or an
	// unproved cleanup is a failed measurement, not an unreproducible pin
	// inside the exclusion budget. ctx.Err() leads each join so a cancelled
	// step whose own error is nil still returns an error.
	if _, err := run(ctx, root, "checkout", "--quiet", "--detach", sha); err != nil {
		if stopped(ctx, err) {
			return "", nil, errors.Join(ctx.Err(), err, cleanup())
		}
		return "", nil, errors.Join(refuse("pin-unavailable", "%s: %v", sha, err), cleanup())
	}
	if head, err := run(ctx, root, "rev-parse", "HEAD"); err != nil || head != sha {
		if stopped(ctx, err) {
			return "", nil, errors.Join(ctx.Err(), err, cleanup())
		}
		return "", nil, errors.Join(refuse("pin-unavailable", "clone head %s is not %s", head, sha), err, cleanup())
	}
	return root, cleanup, nil
}
