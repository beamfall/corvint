// SPDX-License-Identifier: Apache-2.0

package affected_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/shell"
)

// V1-5814: a `case "$var" in <glob>)` arm in a driver shell command is not
// modelled as an execution edge to files the glob matches.
func TestDriverShellCasePatternNoExecutionEdge_V1_5814(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"script/check-pins.sh":     "#!/bin/sh\necho ok\n",
		"script/gate-host.sh":      "#!/bin/sh\nscript/check-pins.sh\n",
		"tools/gate/gate-entry.sh": "#!/bin/sh\nscript/gate-host.sh\n",
		"script/gate_host_test.sh": "#!/bin/sh\nscript/gate-host.sh\n",
		"tools/gate/targets.mk":    "race-short:\n\tcase \"$$PATH_ITEM\" in go.mod|tools/gate/*|script/race-test.sh) echo hit ;; esac\n",
		".github/workflows/ci.yml": strings.Join([]string{
			"name: ci",
			"on: [push]",
			"jobs:",
			"  race:",
			"    runs-on: ubuntu-latest",
			"    steps:",
			"      - run: |",
			"          case \"$PATH_ITEM\" in",
			"            go.mod|tools/gate/*|script/race-test.sh)",
			"              echo hit",
			"              ;;",
			"          esac",
			"",
		}, "\n"),
	})
	graph, err := affected.Build(t.Context(), root, shell.New(), affected.Driver{})
	if err != nil {
		t.Fatal(err)
	}
	const (
		raceTarget = "driver:make:tools/gate/targets.mk#race-short"
		raceJob    = "driver:ci:.github/workflows/ci.yml#race"
		gateEntry  = "shell:tools/gate/gate-entry.sh"
	)
	for _, id := range []string{raceTarget, raceJob} {
		unit, found := graph.Unit(id)
		if !found {
			t.Fatalf("%s is not a unit", id)
		}
		for _, unwanted := range []string{"go.mod", "script/race-test.sh", "tools/gate"} {
			if slices.Contains(unit.PathImports, unwanted) {
				t.Errorf("%s PathImports %v unexpectedly contains %s", id, unit.PathImports, unwanted)
			}
		}
		if slices.Contains(unit.Imports, gateEntry) {
			t.Errorf("%s Imports %v unexpectedly links %s", id, unit.Imports, gateEntry)
		}
	}
	plan := affected.Select(graph, []string{"script/check-pins.sh"})
	selected := map[string]affected.Selection{}
	for _, item := range plan.Selected {
		selected[item.UnitID] = item
	}
	if _, ok := selected["shell:script/gate_host_test.sh"]; !ok {
		t.Fatalf("real reader shell:script/gate_host_test.sh missing from selection: %v", selected)
	}
	for _, id := range []string{raceTarget, raceJob} {
		if item, ok := selected[id]; ok {
			t.Errorf("%s unexpectedly selected: %+v", id, item.Witness)
		}
	}
}

// V1-5814: a Make target with no prerequisite on an included target and no
// call into it does not link through that target in witness chains, while an
// explicit prerequisite on the included target keeps its dependency edge and
// make:include retains its frontier claim.
func TestDriverMakeUnrelatedTargetDoesNotLinkThroughIncludedTarget_V1_5814(t *testing.T) {
	const (
		raceShort = "driver:make:tools/gate/targets.mk#race-short"
		backupGen = "driver:make:Makefile#backup-fixture-generate"
		caller    = "driver:make:Makefile#race-caller"
	)

	t.Run("included-makefile", func(t *testing.T) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"Makefile": strings.Join([]string{
				"include tools/gate/targets.mk",
				"",
				"backup-fixture-generate:",
				"\tscript/backup-fixtures.sh generate",
				"",
				"race-caller: race-short",
				"\techo done",
				"",
			}, "\n"),
			"tools/gate/targets.mk": strings.Join([]string{
				"race-short:",
				"\tscript/race-test.sh short",
				"",
			}, "\n"),
			"script/race-test.sh":       "#!/bin/sh\necho race\n",
			"script/backup-fixtures.sh": "#!/bin/sh\necho backup\n",
		})
		graph, err := affected.Build(t.Context(), root, shell.New(), affected.Driver{})
		if err != nil {
			t.Fatal(err)
		}
		backupUnit, found := graph.Unit(backupGen)
		if !found {
			t.Fatalf("%s is not a unit", backupGen)
		}
		if slices.Contains(backupUnit.Imports, raceShort) {
			t.Fatalf("%s Imports %v unexpectedly links %s", backupGen, backupUnit.Imports, raceShort)
		}
		if !computedSite(t, graph, backupGen) {
			t.Fatalf("%s lost FrontierDriverComputedInvocation for make:include", backupGen)
		}
		callerUnit, found := graph.Unit(caller)
		if !found {
			t.Fatalf("%s is not a unit", caller)
		}
		if !slices.Contains(callerUnit.Imports, raceShort) {
			t.Fatalf("%s Imports %v missing explicit prerequisite %s", caller, callerUnit.Imports, raceShort)
		}
		selected := driverSelections(affected.Select(graph, []string{"script/race-test.sh"}))
		backupSel, ok := selected[backupGen]
		if !ok {
			t.Fatalf("%s not selected as frontier site", backupGen)
		}
		if slices.Contains(backupSel.Witness.Via, raceShort) {
			t.Fatalf("%s witness linked through %s: %+v", backupGen, raceShort, backupSel.Witness)
		}
		if backupSel.Witness.Kind != affected.WitnessFrontierSite {
			t.Fatalf("%s witness kind = %s; want %s", backupGen, backupSel.Witness.Kind, affected.WitnessFrontierSite)
		}
		callerSel, ok := selected[caller]
		if !ok {
			t.Fatalf("%s not selected", caller)
		}
		if callerSel.Witness.Kind != affected.WitnessDependency || !slices.Contains(callerSel.Witness.Via, raceShort) {
			t.Fatalf("%s witness = %+v; want %s via %s", caller, callerSel.Witness, affected.WitnessDependency, raceShort)
		}
	})

	t.Run("same-makefile-no-include", func(t *testing.T) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"Makefile": strings.Join([]string{
				"backup-fixture-generate:",
				"\tscript/backup-fixtures.sh generate",
				"",
				"race-short:",
				"\tscript/race-test.sh short",
				"",
			}, "\n"),
			"script/race-test.sh":       "#!/bin/sh\necho race\n",
			"script/backup-fixtures.sh": "#!/bin/sh\necho backup\n",
		})
		graph, err := affected.Build(t.Context(), root, shell.New(), affected.Driver{})
		if err != nil {
			t.Fatal(err)
		}
		selected := driverSelections(affected.Select(graph, []string{"script/race-test.sh"}))
		if sel, ok := selected[backupGen]; ok {
			t.Fatalf("%s unexpectedly selected: %+v", backupGen, sel.Witness)
		}
		if _, ok := selected["driver:make:Makefile#race-short"]; !ok {
			t.Fatalf("driver:make:Makefile#race-short missing from selection: %v", selected)
		}
	})
}
