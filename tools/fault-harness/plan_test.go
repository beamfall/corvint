// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/languages"
)

// receiptOf is a bounded receipt that selects sel.
func receiptOf(t *testing.T, sel ...any) receipt {
	t.Helper()
	body, err := json.Marshal(map[string]any{"ok": true, "plan": map[string]any{"scope": "BOUNDED", "selected": sel, "unknown": []any{}}})
	if err != nil {
		t.Fatal(err)
	}
	var r receipt
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// TestPlanEntriesOfRealUnits_FIH_V1_006_008 selects every test of a tree that
// holds all seven runners with the providers `corvint affected` uses, and maps
// each runner's plan: no unit of the runner is lost, each entry is the unit
// its adapter reports tests under, and all other selections are counted.
func TestPlanEntriesOfRealUnits_FIH_V1_006_008(t *testing.T) {
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	repo.write("unit/package.json", `{"name":"unit","devDependencies":{"vitest":"1.0.0"}}`)
	repo.write("unit/a.test.ts", "import { test } from 'vitest'\ntest('a', () => {})\n")
	repo.write("old/package.json", `{"name":"old","devDependencies":{"jest":"29.0.0"}}`)
	repo.write("old/b.test.js", "import { test } from '@jest/globals'\ntest('b', () => {})\n")
	repo.write("e2e/package.json", `{"name":"e2e","devDependencies":{"@playwright/test":"1.0.0"}}`)
	repo.write("e2e/c.spec.ts", "import { test } from '@playwright/test'\ntest('c', async () => {})\n")
	repo.write("pkg/__init__.py", "")
	repo.write("tests/__init__.py", "")
	repo.write("tests/sub/test_d.py", "def test_d():\n    assert True\n")
	repo.write("Gemfile", "source 'https://rubygems.org'\ngem 'rspec'\ngem 'minitest'\n")
	repo.write("spec/e_spec.rb", "RSpec.describe 'e' do\n  it('works') { expect(1).to eq(1) }\nend\n")
	repo.write("test/f_test.rb", "require 'minitest/autorun'\nclass FTest < Minitest::Test\n  def test_f\n    assert true\n  end\nend\n")
	repo.commit("seven runners")
	files := strings.Split(repo.git("ls-files"), "\n")
	graph, err := affected.Build(context.Background(), repo.root, languages.All()...)
	if err != nil {
		t.Fatal(err)
	}
	var sel []any
	for _, s := range affected.Select(graph, files).Selected {
		sel = append(sel, s)
	}
	r := receiptOf(t, sel...)
	for runner, want := range map[string]struct{ prefix, unit string }{
		"go":         {"go:", "go:oracle.invalid/leaf"},
		"vitest":     {"typescript:vitest:", "vitest:unit/a.test.ts"},
		"jest":       {"typescript:jest:", "jest:old/b.test.js"},
		"playwright": {"typescript:playwright:", "playwright:e2e/c.spec.ts"},
		"pytest":     {"python:", "pytest:tests/sub/test_d.py"},
		"rspec":      {"ruby:rspec:", "rspec:spec/e_spec.rb"},
		"minitest":   {"ruby:minitest:", "minitest:test/f_test.rb"},
	} {
		printed := 0
		for _, s := range r.Plan.Selected {
			if strings.HasPrefix(s.UnitID, want.prefix) {
				printed++
			}
		}
		entries, other, err := planEntries(runner, r, files)
		if err != nil {
			t.Errorf("%s: %v", runner, err)
			continue
		}
		if printed == 0 || len(entries) != printed || !unitSelected(entries, want.unit) {
			t.Errorf("%s: affected printed %d units with prefix %q, the plan keeps %+v", runner, printed, want.prefix, entries)
		}
		counted := 0
		for _, n := range other {
			counted += n
		}
		if len(entries)+counted != len(r.Plan.Selected) {
			t.Errorf("%s: %d entries and %v of %d selections", runner, len(entries), other, len(r.Plan.Selected))
		}
	}
	if len(runners) != 7 {
		t.Errorf("this test covers seven runners, the harness lists %v", runners)
	}
}

// TestPlanEntriesRefuse_FIH_V1_006 feeds units the measurement cannot place:
// each is an error, never a skipped unit.
func TestPlanEntriesRefuse_FIH_V1_006(t *testing.T) {
	files := []string{"a/b.py", "tests/test_x.py", "web/x.test.ts", "spec/x_spec.rb"}
	unit := func(id string) any { return selection{UnitID: id, Witness: witness{Kind: "OWN"}} }
	for name, tc := range map[string]struct{ runner, unit, kind string }{
		"unknown namespace":           {"go", "cobol:x", ""},
		"canonical ID":                {"pytest", "pytest:tests/test_x.py", ""},
		"no namespace":                {"go", "x", ""},
		"unknown kind":                {"go", "go:example.invalid/x", "SOMETHING_NEW"},
		"driver without its kind":     {"go", "driver:make:test", ""},
		"unknown typescript runner":   {"jest", "typescript:karma:web/x.test.ts", ""},
		"typescript runner not known": {"jest", "typescript:unknown:web/x.test.ts", ""},
		"typescript file not tracked": {"vitest", "typescript:vitest:web/y.test.ts", ""},
		"ruby file not tracked":       {"rspec", "ruby:rspec:spec/y_spec", ""},
		"python module not tracked":   {"pytest", "python:tests.test_y", ""},
		"python module with no test":  {"pytest", "python:a.b", ""},
	} {
		r := receiptOf(t, selection{UnitID: tc.unit, Kind: tc.kind, Witness: witness{Kind: "OWN"}})
		if entries, other, err := planEntries(tc.runner, r, files); err == nil || !strings.Contains(err.Error(), tc.unit) {
			t.Errorf("%s: entries %v, other %v, error %v", name, entries, other, err)
		}
	}
	// A runner Corvint could not name matters only to a plan that narrows a
	// TypeScript suite; an UNKNOWN plan runs the whole suite.
	ambiguous := receiptOf(t, unit("typescript:unknown:web/x.test.ts"))
	if _, other, err := planEntries("go", ambiguous, files); err != nil || other["unknown"] != 1 {
		t.Errorf("another language: %v %v", other, err)
	}
	ambiguous.Plan.Unknown = []json.RawMessage{json.RawMessage(`{}`)}
	if _, other, err := planEntries("jest", ambiguous, files); err != nil || other["unknown"] != 1 {
		t.Errorf("unknown plan: %v %v", other, err)
	}
	mixed := receiptOf(t, unit("python:tests.test_x"), unit("ruby:rspec:spec/x_spec"),
		selection{UnitID: "driver:ci:x", Kind: "CI_JOB"}, selection{UnitID: "driver:make:x", Kind: "DRIVER_TARGET"}, selection{UnitID: "declared-consumer:x", Kind: "DECLARED_CONSUMER"})
	entries, other, err := planEntries("pytest", mixed, files)
	if want := map[string]int{"rspec": 1, "CI_JOB": 1, "DRIVER_TARGET": 1, "DECLARED_CONSUMER": 1}; err != nil || !maps.Equal(other, want) || !reflect.DeepEqual(entries, []planEntry{{Unit: "pytest:tests/test_x.py"}}) {
		t.Errorf("mixed plan: %v %v %v", entries, other, err)
	}
}

// TestUnitWithoutTests_FIH_V1_006: a planned unit in which the whole suite ran
// no test is recorded and left out of the selected run, which a runner such
// as pytest would refuse.
func TestUnitWithoutTests_FIH_V1_006(t *testing.T) {
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	head := repo.commit("head")
	const leaf, other, empty = "go:oracle.invalid/leaf", "go:oracle.invalid/leaf/other", "go:oracle.invalid/leaf/helpers"
	a := &scriptedAdapter{answer: func(root string, _ []planEntry) (RunResult, error) {
		body, _ := os.ReadFile(filepath.Join(root, "leaf.go"))
		res := RunResult{leaf + "#TestValue": Pass, other + "#TestDouble": Pass}
		if bytes.Contains(body, []byte("return 2")) {
			res[leaf+"#TestValue"] = Fail
		}
		return res, nil
	}}
	planner, mode := fakePlanner(t)
	setMode(t, mode, leaf, empty)
	h := newHarness(runConfig{Source: repo.root, Clones: t.TempDir(), Binary: planner, Adapter: a})
	f := fault{ID: "m1", Path: "leaf.go", Line: 3, Offset: len("package leaf\n\nfunc Value() int { return "), Before: "1", After: "2", Operator: "constant-replacement"}
	c := h.runCase(context.Background(), harnessCase{ID: "a", Kind: "mutants", BaseSHA: head, HeadSHA: head, Faults: []fault{f}})
	if len(c.Faults) != 1 || c.Faults[0].PlanKind != "NARROWED" || len(c.Faults[0].Misses) != 0 {
		t.Fatalf("case %+v", c)
	}
	last := a.runs[len(a.runs)-1]
	if fr := c.Faults[0]; !reflect.DeepEqual(last, []planEntry{{Unit: leaf}}) || !unitSelected(fr.Plan, empty) || !slices.Equal(fr.PlanNoTests, []string{empty}) {
		t.Errorf("selected run %v, plan %v, without tests %v", last, fr.Plan, fr.PlanNoTests)
	}
}

// TestInventedKill_FIH_V1_005_010: at an older head one test fails without any
// fault, though it passes at the pin. It is no kill under the cost measures;
// it is recorded as not evidence, and the real kill beside it still counts.
func TestInventedKill_FIH_V1_005_010(t *testing.T) {
	repo := newFixtureRepo(t)
	repo.writeGoModule()
	base := repo.commit("base")
	repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 2 - 1 }\n")
	head := repo.commit("older head")
	repo.write("leaf.go", "package leaf\n\nfunc Value() int { return 1 * 1 }\n")
	pin := repo.commit("pin")
	const unit = "go:oracle.invalid/leaf"
	const value, stale = unit + "#TestValue", unit + "#TestStale"
	for _, tc := range []struct {
		name          string
		cfg           runConfig
		realKill      bool
		aloneOnly     bool // TestStale fails only when it runs without the rest
		status        string
		kills, reject []string
	}{
		{"no measures", runConfig{}, true, false, faultKilled, []string{value}, nil},
		{"measure 1", runConfig{PinSHA: pin}, true, false, faultKilled, []string{value}, []string{stale}},
		{"both measures", runConfig{PinSHA: pin, ConfirmFailingOnly: true}, true, false, faultKilled, []string{value}, []string{stale}},
		{"nothing real", runConfig{PinSHA: pin, ConfirmFailingOnly: true}, false, false, faultNoKill, nil, []string{stale}},
		{"fails alone", runConfig{PinSHA: head, ConfirmFailingOnly: true}, true, true, faultKilled, []string{value}, []string{stale}},
	} {
		var trees []string
		a := &scriptedAdapter{answer: func(root string, entries []planEntry) (RunResult, error) {
			body, _ := os.ReadFile(filepath.Join(root, "leaf.go"))
			tree := "pin"
			if bytes.Contains(body, []byte("2 + 1")) {
				tree = "faulted"
			} else if bytes.Contains(body, []byte("2 - 1")) {
				tree = "head"
			}
			trees = append(trees, tree)
			res := RunResult{value: Pass, stale: Pass, unit + "/other#TestDouble": Pass}
			if tree == "faulted" && tc.realKill {
				res[value] = Fail
			}
			if tc.aloneOnly && (entries != nil || tree == "faulted") || !tc.aloneOnly && tree != "pin" {
				res[stale] = Fail
			}
			for id := range res {
				if entries != nil && !selects(entries, id) {
					delete(res, id)
				}
			}
			return res, nil
		}}
		cfg := tc.cfg
		planner, mode := fakePlanner(t)
		setMode(t, mode, unit)
		cfg.Source, cfg.Clones, cfg.Adapter, cfg.Binary = repo.root, t.TempDir(), a, planner
		f := fault{ID: "m1", Path: "leaf.go", Line: 3, Offset: len("package leaf\n\nfunc Value() int { return 2 "), Before: "-", After: "+", Operator: "arithmetic-swap"}
		c := newHarness(cfg).runCase(context.Background(), harnessCase{ID: "a", Kind: "mutants", BaseSHA: base, HeadSHA: head, Faults: []fault{f}})
		if len(c.Faults) != 1 {
			t.Errorf("%s: %+v", tc.name, c)
			continue
		}
		fr := c.Faults[0]
		if fr.Status != tc.status || !slices.Equal(fr.Kills, tc.kills) || !slices.Equal(fr.NotEvidence, tc.reject) || len(fr.Misses) != 0 {
			t.Errorf("%s: %s, kills %v, not evidence %v, misses %v: %s", tc.name, fr.Status, fr.Kills, fr.NotEvidence, fr.Misses, fr.Detail)
		}
		// The selected run sees the faulted tree again, not the clean head.
		if fr.Status == faultKilled && trees[len(trees)-1] != "faulted" {
			t.Errorf("%s: the selected run saw %v", tc.name, trees)
		}
	}
}

// runnerAdapter is a scripted adapter of another runner.
type runnerAdapter struct {
	*scriptedAdapter
	runner string
}

func (a runnerAdapter) Runner() string { return a.runner }

// TestUnknownRunnerFiles_FIH_V1_006: a test file whose runner Corvint could not
// name, in a measurement of a runner that may run it, stops the case with an
// error that names the files. It is never dropped and never a miss.
func TestUnknownRunnerFiles_FIH_V1_006(t *testing.T) {
	own := func(id string) any { return selection{UnitID: id, Witness: witness{Kind: "OWN"}} }
	files := []string{"web/x.test.ts", "web/y.test.ts", "web/z.test.ts"}
	r := receiptOf(t, own("typescript:unknown:web/x.test.ts"), own("typescript:jest:web/y.test.ts"), own("typescript:unknown:web/z.test.ts"))
	if entries, _, err := planEntries("jest", r, files); err == nil || !strings.Contains(err.Error(), "web/x.test.ts") || !strings.Contains(err.Error(), "web/z.test.ts") {
		t.Errorf("narrowed plan: %v, %v", entries, err)
	}

	repo := newFixtureRepo(t)
	repo.writeGoModule()
	repo.write("web/x.test.ts", "test('x', () => {});\n")
	repo.write("web/y.test.ts", "import { test } from '@jest/globals';\ntest('y', () => {});\n")
	head := repo.commit("head")
	const x, y = "jest:web/x.test.ts#x", "jest:web/y.test.ts#y"
	planned := func(scope string, units ...string) string {
		var sel []any
		for _, u := range units {
			sel = append(sel, own(u))
		}
		body, err := json.Marshal(map[string]any{"ok": true, "plan": map[string]any{"scope": scope, "selected": sel, "unknown": []any{}}, "summary": map[string]any{"line": "fixture"}})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "plan.json"), body, 0o600); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, "planner")
		if err := execfile.WriteFile(bin, []byte("#!/bin/sh\ncat '"+filepath.Join(dir, "plan.json")+"'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return bin
	}
	for _, tc := range []struct {
		name, runner, planner string
		suite                 []string // the first test fails with the fault
		status, names         string
	}{
		{"unknown plan", "jest", planned("UNKNOWN", "typescript:unknown:web/x.test.ts"), []string{x, y}, caseError, "web/x.test.ts"},
		{"file left out of the plan", "jest", planned("BOUNDED", "typescript:jest:web/y.test.ts"), []string{x, y}, caseError, "web/x.test.ts"},
		{"file the runner does not run", "jest", planned("BOUNDED", "typescript:jest:web/y.test.ts"), []string{y}, caseCounted, ""},
		{"another runner", "minitest", planned("UNKNOWN", "typescript:unknown:web/x.test.ts"), []string{"minitest:test/a_test.rb#A#test_a"}, caseCounted, ""},
	} {
		a := &scriptedAdapter{answer: func(root string, _ []planEntry) (RunResult, error) {
			res := RunResult{}
			for _, id := range tc.suite {
				res[id] = Pass
			}
			if body, _ := os.ReadFile(filepath.Join(root, "leaf.go")); bytes.Contains(body, []byte("return 2")) {
				res[tc.suite[0]] = Fail
			}
			return res, nil
		}}
		h := newHarness(runConfig{Source: repo.root, Clones: t.TempDir(), Binary: tc.planner, Adapter: runnerAdapter{a, tc.runner}})
		f := fault{ID: "m1", Path: "leaf.go", Line: 3, Offset: len("package leaf\n\nfunc Value() int { return "), Before: "1", After: "2", Operator: "constant-replacement"}
		c := h.runCase(context.Background(), harnessCase{ID: "a", Kind: "mutants", BaseSHA: head, HeadSHA: head, Faults: []fault{f}})
		if c.Status != tc.status || !strings.Contains(c.Error, tc.names) || len(c.Faults) != 1 || len(c.Faults[0].Misses) != 0 {
			t.Errorf("%s: %+v", tc.name, c)
		}
	}
}
