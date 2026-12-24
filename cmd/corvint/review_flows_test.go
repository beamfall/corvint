// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

// RVE-V1-003: a file's pass does not stand for a linked test the runner reported as skipped, and
// a slice's pass does not stand for the linked test's whole file.
func TestRVEV1003LinkedTestNeedsItsOwnPass(t *testing.T) {
	const file, key = "e2e/a.spec.ts", "playwright:e2e/a.spec.ts::pays"
	source := sessiontest.SourceIdentity{Head: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40)}
	pays, wanders := "playwright:e2e/a.spec.ts::pays", "playwright:e2e/a.spec.ts::wanders"
	links := []appflows.EvaluatedLink{}
	link := appflows.EvaluatedLink{}
	link.Flow, link.From = "checkout", "happy"
	link.Target = appflows.LinkTarget{Type: "test", Path: file, TestKey: "a.spec.ts > pays"}
	links = append(links, link)
	for name, test := range map[string]struct {
		key   string
		slice string
		tests []contract.Result
		want  string
	}{
		"no per-test results":             {key: key},
		"passed":                          {key: key, tests: []contract.Result{{ID: pays, Outcome: "pass"}, {ID: wanders, Outcome: "skip"}}},
		"skipped":                         {key: key, tests: []contract.Result{{ID: pays, Outcome: "skip"}, {ID: wanders, Outcome: "pass"}}, want: "linked-test-not-passed"},
		"not listed":                      {key: key, tests: []contract.Result{{ID: wanders, Outcome: "pass"}}, want: "linked-test-not-passed"},
		"title key, every test passed":    {key: link.Target.TestKey, tests: []contract.Result{{ID: pays, Outcome: "pass"}, {ID: wanders, Outcome: "pass"}}},
		"title key, another test skipped": {key: link.Target.TestKey, tests: []contract.Result{{ID: pays, Outcome: "pass"}, {ID: wanders, Outcome: "skip"}}, want: "linked-test-not-passed"},
		"a slice of the file":             {key: key, slice: "0/2", want: "partial-run"},
	} {
		t.Run(name, func(t *testing.T) {
			evidence := &reviewEvidence{rows: map[string][]reviewRow{"playwright:" + file: {{pass: true, invocation: &sessiontest.Invocation{Tests: test.tests}}}}}
			state := &reviewState{source: source, evidence: evidence}
			variation := appflows.StatusVariation{VariationID: "happy", Tests: []appflows.StatusTest{{TestKey: test.key, Result: "passed", Slice: test.slice, SourceCommit: source.Head, SourceTree: source.Tree}}}
			if got := state.variationGap("checkout", variation, links); got != test.want {
				t.Fatalf("gap %q, want %q", got, test.want)
			}
		})
	}
}

// RVE-V1-004: a test without an accepted link counts although another test of its file has one.
func TestRVEV1004UnassignedTestOfALinkedFile(t *testing.T) {
	state := &reviewState{}
	one := 1
	plan := &affected.E2EPlan{}
	plan.Inventory.State = "MATCHED"
	state.checkInventory(plan, true, appflows.StatusReport{Unassigned: &one}, nil)
	if len(state.findings) != 1 || state.findings[0].Kind != reviewcheck.FindingUnassignedE2E {
		t.Fatalf("findings %+v", state.findings)
	}
}

// RVE-V1-002: an E2E file the plan selects and no planned unit runs is listed, unless a provider or
// a declared Playwright suite runs the whole project.
func TestRVEV1002SelectedFileWithoutAUnit(t *testing.T) {
	plan := &affected.E2EPlan{Selected: []affected.E2ESelection{{Path: "e2e/a.spec.ts"}, {Path: "e2e/b.spec.ts"}}}
	for unit, want := range map[string]int{"playwright:e2e/a.spec.ts": 1, "go:x": 2, "declared:playwright@.": 0} {
		state := &reviewState{manifest: sessiontest.Manifest{Units: []sessiontest.Unit{{Unit: unit}}}}
		state.checkSelectedFiles(plan)
		if len(state.findings) != want || (want == 1 && (state.findings[0].Subject != "e2e/b.spec.ts" || state.findings[0].Reason != "no-planned-unit")) {
			t.Fatalf("%s: findings %+v", unit, state.findings)
		}
	}
}

// RVE-V1-003, RVE-V1-004: an unsettled E2E plan, a truncated status report, a hidden gap and an
// inventory nobody derived each leave their input NOT_OBSERVED.
func TestRVEV1003FlowInputsThatAreNotObserved(t *testing.T) {
	plan := &affected.E2EPlan{Scope: affected.E2EScopeFull}
	for name, test := range map[string]struct {
		truncated, settled, hidden bool
		stock                      string
		flows, inventory           string
	}{
		"settled":        {settled: true, stock: "MATCHED", flows: "OBSERVED", inventory: "OBSERVED"},
		"truncated":      {truncated: true, settled: true, stock: "MATCHED", flows: "NOT_OBSERVED flow-status-truncated", inventory: "OBSERVED"},
		"plan unsettled": {stock: "MATCHED", flows: "NOT_OBSERVED e2e-plan-full", inventory: "NOT_OBSERVED e2e-plan-full"},
		"hidden gap":     {settled: true, hidden: true, stock: "MATCHED", flows: "NOT_OBSERVED reach-unknown", inventory: "OBSERVED"},
		"no inventory":   {settled: true, stock: "STALE", flows: "OBSERVED", inventory: "NOT_OBSERVED inventory-not-derived: STALE"},
	} {
		state := &reviewState{}
		plan.Inventory.State = test.stock
		state.flowsInput(plan, test.truncated, test.settled, test.hidden)
		state.checkInventory(plan, test.settled, appflows.StatusReport{}, nil)
		body := reviewcheck.Body{Inputs: state.inputs}
		flows, inventory := strings.TrimSpace(reviewInput(body, reviewcheck.InputFlows)), strings.TrimSpace(reviewInput(body, reviewcheck.InputInventory))
		if flows != test.flows || inventory != test.inventory {
			t.Fatalf("%s: flows %q, inventory %q", name, flows, inventory)
		}
	}
}

// RVE-V1-003: a declaration the range removes, a declaration without an E2E plan and intents that
// cannot be read are gaps, never a repository without flows.
func TestRVEV1003UnreadableFlowsAreIncomplete(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root, base := flowReviewRepo(t, false, nil, nil)
	check := func(plan *affected.E2EPlan, want string) {
		t.Helper()
		state := &reviewState{ctx: context.Background(), in: reviewInvocation{Root: root, Base: base}, git: git, evidence: &reviewEvidence{}}
		state.source.Head, state.source.Tree = mustRev(t, root, "HEAD"), mustRev(t, root, "HEAD^{tree}")
		if err := state.checkFlows(plan, 0); err != nil {
			t.Fatal(err)
		}
		for _, kind := range []string{reviewcheck.InputFlows, reviewcheck.InputInventory} {
			if got := reviewInput(reviewcheck.Body{Inputs: state.inputs}, kind); !strings.HasPrefix(got, want) {
				t.Fatalf("%s input %q, want %q", kind, got, want)
			}
		}
	}
	check(nil, "NOT_OBSERVED e2e-not-planned")
	shopWrite(t, root, map[string]string{"flows/checkout.json": "{"})
	shopCommit(t, root, "break an intent")
	check(&affected.E2EPlan{}, "NOT_OBSERVED flow-intents-unreadable")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(appflows.FlowsDeclarationPath))); err != nil {
		t.Fatal(err)
	}
	shopCommit(t, root, "remove the declaration")
	check(nil, "NOT_OBSERVED flows-declaration-removed")
}
