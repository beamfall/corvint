// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testsource"
)

// checkFlows lists the changed flow variations without a passing linked test (RVE-V1-003) and the
// inventory tests no reviewed link names (RVE-V1-004).
func (s *reviewState) checkFlows(plan *affected.E2EPlan, passed int) error {
	both := func(state, reason string) {
		s.input(reviewcheck.InputFlows, state, reason)
		s.input(reviewcheck.InputInventory, state, reason)
	}
	missing := func(reason string) { both(reviewcheck.StateNotObserved, reason) }
	changed, err := s.changedPaths()
	if err != nil {
		return err
	}
	declaration, err := appflows.ReadFlowsDeclaration(s.in.Root)
	switch {
	case err != nil:
		missing("flows-declaration-invalid: " + err.Error())
		return nil
	case declaration == nil && changed[appflows.FlowsDeclarationPath]:
		missing("flows-declaration-removed")
		return nil
	case declaration == nil:
		return s.checkUndeclaredE2E()
	case plan == nil:
		missing("e2e-not-planned")
		return nil
	}
	set, err := appflows.LoadIntentsAt(s.ctx, s.in.Root, declaration.Dir, "HEAD")
	if err != nil {
		missing("flow-intents-unreadable: " + err.Error())
		return nil
	}
	document, err := s.evidence.flowDocument(s.source)
	if err != nil {
		return err
	}
	results := appflows.Results{}
	if len(document) > runevidence.MaxRecordBytes {
		missing("results-too-large")
		return nil
	}
	if document != nil {
		if results.Records, err = appflows.ReceiptRecords(s.ctx, s.in.Root, "review", document); err != nil {
			missing("results-unreadable: " + err.Error())
			return nil
		}
	}
	status := func(base string) (appflows.StatusReport, error) {
		var report appflows.StatusReport
		raw, err := appflows.FlowStatus(s.ctx, s.in.Root, set, appflows.StatusOptions{Base: base, Results: results})
		if err == nil {
			err = json.Unmarshal(raw, &report)
		}
		return report, err
	}
	whole, err := status("")
	if err != nil {
		missing("flow-status-failed: " + err.Error())
		return nil
	}
	reached, err := status(s.in.Base)
	if err != nil {
		missing("flow-status-failed: " + err.Error())
		return nil
	}
	links, err := appflows.EvaluateLinks(s.ctx, s.in.Root, set, "HEAD")
	if err != nil {
		missing("flow-links-unreadable: " + err.Error())
		return nil
	}

	// The changed variations are those the impact join reaches, and every variation of a flow whose
	// own intent changed.
	selected := map[string]bool{}
	reachUnknown := reached.ImpactGraph == nil || reached.ImpactGraph.Scope != affected.E2EScopeBounded
	for _, flow := range reached.Flows {
		reachUnknown = reachUnknown || flow.Reason != ""
		for _, variation := range flow.Variations {
			selected[flow.FlowID+"\x00"+variation.VariationID] = true
		}
	}
	// With a reach that is not proved, an unreached variation may be a changed one: only a passing
	// linked test for each of them settles the input.
	unreachedGap := false
	for _, flow := range whole.Flows {
		edited := changed[appflows.FlowsDeclarationPath] || changed[set.IntentPath(flow.FlowID)]
		for _, variation := range flow.Variations {
			reason := s.variationGap(flow.FlowID, variation, links)
			switch {
			case reason == "":
			case !edited && !selected[flow.FlowID+"\x00"+variation.VariationID]:
				unreachedGap = true
			default:
				s.finding(reviewcheck.FindingUntestedVariation, flow.FlowID+"/"+variation.VariationID, reason, "")
			}
		}
	}
	settled := plan.Scope == affected.E2EScopeBounded || (passed == len(s.manifest.Units) && s.fullSetSettles(plan))
	s.flowsInput(plan, whole.Truncated || reached.Truncated, settled, (reachUnknown || plan.Scope != affected.E2EScopeBounded) && unreachedGap)
	s.checkInventory(plan, settled, whole, links)
	s.checkSelectedFiles(plan)
	return nil
}

// checkUndeclaredE2E answers for a repository with no flow declaration. It has no variation to test
// and no link, so each Playwright test file of the head is unassigned. The inventory is observed only
// when the head shows no sign of Playwright: a configuration, or a source that names the module, with
// no test file found may keep its tests where the reading does not look.
func (s *reviewState) checkUndeclaredE2E() error {
	s.input(reviewcheck.InputFlows, reviewcheck.StateObserved, "not-declared")
	report, err := testsource.UnselectedFiles(testsource.OpenRepo(s.ctx, s.in.Root), testsource.UnselectedOptions{Revision: s.source.Head})
	if err != nil {
		s.input(reviewcheck.InputInventory, reviewcheck.StateNotObserved, "inventory-not-derived: "+err.Error())
		return nil
	}
	uses := slices.ContainsFunc(report.Runners, func(runner testsource.SelectionRunner) bool { return runner.Runner == testsource.RunnerPlaywright })
	if !uses {
		if uses, err = s.namesPlaywright(); err != nil {
			return err
		}
	}
	found, open := 0, ""
	for _, file := range report.Files {
		switch {
		case file.Framework == testsource.RunnerPlaywright || (file.Runner == testsource.RunnerPlaywright && file.Selection == testsource.SelectionSelected):
			found++
			s.finding(reviewcheck.FindingUnassignedE2E, file.Path, "no-link", "")
		case uses && file.Selection == testsource.SelectionUncertain && open == "":
			open = file.Path + ": " + file.Reason
		}
	}
	switch {
	case open != "":
		s.input(reviewcheck.InputInventory, reviewcheck.StateNotObserved, "inventory-not-derived: "+open)
	case uses && found == 0:
		s.input(reviewcheck.InputInventory, reviewcheck.StateNotObserved, "inventory-not-derived: the head uses Playwright and no test file of it was found")
	default:
		s.input(reviewcheck.InputInventory, reviewcheck.StateObserved, "not-declared")
	}
	return nil
}

// namesPlaywright reports a JavaScript or TypeScript source of the head that names a Playwright test
// module, the component testing ones included.
func (s *reviewState) namesPlaywright() (bool, error) {
	arguments := []string{"grep", "-q", "-F", "-e", "playwright/test", "-e", "playwright/experimental-ct-", s.source.Head, "--"}
	for _, extension := range []string{"js", "jsx", "mjs", "cjs", "ts", "tsx", "mts", "cts"} {
		arguments = append(arguments, "*."+extension)
	}
	err := hermeticGitCommand(s.ctx, s.git, s.in.Root, arguments...).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

// flowsInput records whether the flow findings cover every changed variation: not with test rows
// dropped from a report, an E2E plan that is not settled, or a gap an unproved reach may hide.
func (s *reviewState) flowsInput(plan *affected.E2EPlan, truncated, settled, hiddenGap bool) {
	switch {
	case truncated:
		s.input(reviewcheck.InputFlows, reviewcheck.StateNotObserved, "flow-status-truncated")
	case !settled:
		s.input(reviewcheck.InputFlows, reviewcheck.StateNotObserved, e2eReason(plan))
	case hiddenGap:
		s.input(reviewcheck.InputFlows, reviewcheck.StateNotObserved, "reach-unknown")
	default:
		s.input(reviewcheck.InputFlows, reviewcheck.StateObserved, "")
	}
}

// fullSetSettles reports whether passing every unit answers a FULL E2E plan: only when the plan is
// full because the change reaches everything, never when a link, the inventory or the declaration is
// itself stale, unreviewed or unreadable.
func (s *reviewState) fullSetSettles(plan *affected.E2EPlan) bool {
	if plan.Scope != affected.E2EScopeFull || s.manifest.Scope != sessiontest.ScopeFull {
		return false
	}
	for _, unknown := range plan.Unknown {
		if unknown.Reason != affected.UnknownE2EGlobalPath && unknown.Reason != affected.UnknownE2EPlanUnbounded {
			return false
		}
	}
	return true
}

// checkSelectedFiles lists the E2E files the plan selects that no unit of it would run, so a
// selected file never goes missing between the two (RVE-V1-002).
func (s *reviewState) checkSelectedFiles(plan *affected.E2EPlan) {
	units := map[string]bool{}
	for _, unit := range s.manifest.Units {
		if unit.Adapter == sessiontest.AdapterProvider || strings.HasPrefix(unit.Unit, "declared:playwright@") {
			return
		}
		units[unit.Unit] = true
	}
	for _, selection := range plan.Selected {
		if !units["playwright:"+selection.Path] {
			s.finding(reviewcheck.FindingSelectedNotRun, selection.Path, "no-planned-unit", "")
		}
	}
}

// checkInventory lists the inventory tests without a reviewed link.
func (s *reviewState) checkInventory(plan *affected.E2EPlan, settled bool, status appflows.StatusReport, links []appflows.EvaluatedLink) {
	for _, file := range plan.Inventory.Unlinked {
		s.finding(reviewcheck.FindingUnassignedE2E, file, "no-link", "")
	}
	if status.Unassigned != nil && *status.Unassigned > 0 {
		s.finding(reviewcheck.FindingUnassignedE2E, appflows.FlowsDeclarationPath, fmt.Sprintf("%d inventory tests have no accepted link", *status.Unassigned), "")
	}
	reviewed, state := map[string]bool{}, map[string]string{}
	for _, link := range links {
		if link.Target.Type != "test" || link.Target.Path == "" {
			continue
		}
		if link.ReviewState == appflows.ReviewReviewed {
			reviewed[link.Target.Path] = true
		} else {
			state[link.Target.Path] = max(state[link.Target.Path], link.ReviewState)
		}
	}
	for file, worst := range state {
		if !reviewed[file] {
			s.finding(reviewcheck.FindingUnassignedE2E, file, "link-"+worst, "")
		}
	}
	switch {
	case !settled:
		s.input(reviewcheck.InputInventory, reviewcheck.StateNotObserved, e2eReason(plan))
	case plan.Inventory.State != "MATCHED" && status.Inventory.State != appflows.InventoryComplete:
		s.input(reviewcheck.InputInventory, reviewcheck.StateNotObserved, "inventory-not-derived: "+plan.Inventory.Source+" "+plan.Inventory.State)
	default:
		s.input(reviewcheck.InputInventory, reviewcheck.StateObserved, "")
	}
}

// variationGap is "" when a linked test of the variation passed on the head tree and none failed.
func (s *reviewState) variationGap(flow string, variation appflows.StatusVariation, links []appflows.EvaluatedLink) string {
	if variation.Code == appflows.GapNoTest || len(variation.Tests) == 0 {
		return "no-linked-test"
	}
	passed, reason := false, ""
	for _, test := range variation.Tests {
		switch {
		case test.Result == "failed" || test.Result == "timedOut":
			return "failed"
		case test.Result != "passed" || test.Reason != "" || test.Stale || test.SourceCommit != s.source.Head || test.SourceTree != s.source.Tree:
			reason = "no-passing-test"
		case test.Slice != "":
			reason = "partial-run"
		case !s.evidence.linkedTestPassed(test.TestKey, linkedFile(flow, variation.VariationID, test.TestKey, links)):
			reason = "linked-test-not-passed"
		default:
			passed = true
		}
	}
	if passed {
		return ""
	}
	return reason
}

// linkedFile is the test file a variation's link gives for a test key.
func linkedFile(flow, variation, key string, links []appflows.EvaluatedLink) string {
	if id, err := testid.Parse(key); err == nil {
		return id.File
	}
	for _, link := range links {
		if link.Flow == flow && link.From == variation && link.Target.Type == "test" && link.Target.TestKey == key {
			return link.Target.Path
		}
	}
	return ""
}

// linkedTestPassed checks a linked test against the per-test results a test contract reported: a
// file's pass hides a skipped test. A key that names one test needs that test's pass; a title key
// that names none by ID needs every test of the file. A runner that reports files alone leaves the
// file's pass as the only answer.
func (e *reviewEvidence) linkedTestPassed(key, file string) bool {
	id, err := testid.Parse(key)
	canonical := err == nil
	if canonical && id.IsFileLevel() {
		return true
	}
	listed, matched := false, false
	for _, rows := range e.rows {
		for _, row := range rows {
			if !row.pass {
				continue
			}
			for _, test := range row.invocation.Tests {
				testID, err := testid.Parse(test.ID)
				if err != nil || testID.File != file {
					continue
				}
				listed = true
				if canonical && !testid.Matches(key, test.ID) {
					continue
				}
				if test.Outcome != "pass" {
					return false
				}
				matched = true
			}
		}
	}
	return !listed || matched
}

// flowDocument gives the counted outcomes as one receipt document for the flow join, nil with none:
// a unit's failures, else its whole pass, else the slices that passed. An outcome that does not
// count is left out, so the join reads it as NOT_OBSERVED.
func (e *reviewEvidence) flowDocument(source sessiontest.SourceIdentity) ([]byte, error) {
	type outcome struct {
		Outcome string `json:"outcome"`
		Slice   string `json:"slice"`
		TestID  string `json:"testId,omitempty"`
		Unit    string `json:"unit"`
	}
	type invocation struct {
		Adapter  string    `json:"adapter"`
		Outcomes []outcome `json:"outcomes"`
		Version  string    `json:"version"`
	}
	type identity struct {
		Head string `json:"head"`
		Tree string `json:"tree"`
	}
	document := struct {
		Invocations []invocation `json:"invocations"`
		Profile     string       `json:"profile"`
		Source      identity     `json:"source"`
	}{Invocations: []invocation{}, Profile: sessiontest.ReceiptProfile, Source: identity{Head: source.Head, Tree: source.Tree}}
	add := func(row reviewRow, slice string) {
		document.Invocations = append(document.Invocations, invocation{Adapter: row.invocation.Adapter, Version: row.invocation.Version,
			Outcomes: []outcome{{Outcome: row.outcome.Outcome, Slice: slice, TestID: row.outcome.TestID, Unit: row.outcome.Unit}}})
	}
	units := make([]string, 0, len(e.rows))
	for unit := range e.rows {
		units = append(units, unit)
	}
	slices.Sort(units)
	for _, unit := range units {
		failed, passes, whole := false, []reviewRow{}, -1
		for _, row := range e.rows[unit] {
			if row.failed {
				failed = true
				if failedOutcome(row.outcome.Outcome) {
					add(row, sessiontest.SliceWhole)
				}
			}
			if row.pass && row.outcome.Outcome == sessiontest.OutcomePass {
				if row.outcome.Slice == sessiontest.SliceWhole || row.invocation.Adapter == sessiontest.AdapterContract {
					whole = len(passes)
				}
				passes = append(passes, row)
			}
		}
		switch {
		case failed || len(passes) == 0:
		case whole >= 0:
			add(passes[whole], sessiontest.SliceWhole)
		case e.wholePartition(passes):
			add(passes[0], sessiontest.SliceWhole)
		default:
			for _, row := range passes {
				add(row, row.outcome.Slice)
			}
		}
	}
	if len(document.Invocations) == 0 {
		return nil, nil
	}
	return json.Marshal(document)
}

// changedPaths are the paths that differ between the base and the head.
func (s *reviewState) changedPaths() (map[string]bool, error) {
	raw, err := hermeticGitCommand(s.ctx, s.git, s.in.Root, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", s.in.Base, s.source.Head, "--").Output()
	if err != nil {
		return nil, err
	}
	changed := map[string]bool{}
	for name := range bytes.SplitSeq(raw, []byte{0}) {
		if len(name) != 0 {
			changed[filepath.ToSlash(string(name))] = true
		}
	}
	return changed, nil
}
