// SPDX-License-Identifier: Apache-2.0

package affected_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

const (
	v15853ComputedMakefile = "ARGS = $(if $(VERBOSE),-v)\n\ntool:\n\tgo run ./cmd/tool $(ARGS)\n"
	v15853PlainWorkflow    = "jobs:\n  plain:\n    steps:\n      - run: echo ok\n"
	v15853ToolUnit         = "driver:make:Makefile#tool"
)

func TestDriverFrontierDirection_V15853(t *testing.T) {
	for _, claimant := range []affected.FrontierDirection{affected.Driver{}, affected.RegisteredDriver{}} {
		if got := claimant.FrontierDirection(affected.FrontierDriverComputedInvocation); got != affected.FrontierOutbound {
			t.Errorf("%T.FrontierDirection(%q) = %q, want %q", claimant, affected.FrontierDriverComputedInvocation, got, affected.FrontierOutbound)
		}
		for _, reason := range []string{affected.FrontierDriverUnparsableFile, "driver:unknown", ""} {
			if got := claimant.FrontierDirection(reason); got != affected.FrontierInbound {
				t.Errorf("%T.FrontierDirection(%q) = %q, want %q", claimant, reason, got, affected.FrontierInbound)
			}
		}
	}
}

// V1-5853 (a): a changed Go file whose tests live in another package and whose
// only uncertain reader is a computed Makefile target must not be refused with
// NO_SELECTABLE_TEST, and the computed target stays selected as a site.
func TestDriverComputedInvocationClearsFalseNoSelectableTest_V15853(t *testing.T) {
	graph := driverGraph(t, map[string]string{
		"Makefile":                  v15853ComputedMakefile,
		".github/workflows/ci.yml":  v15853PlainWorkflow,
		"cmd/tool/main.go":          "package main\n\nfunc main() {}\n",
		"lib/lib.go":                "package lib\n\nfunc Value() int { return 1 }\n",
		"consumer/consumer.go":      "package consumer\n\nimport \"example.test/m/lib\"\n\nvar Value = lib.Value\n",
		"consumer/consumer_test.go": "package consumer\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) { _ = Value() }\n",
	}, nil)
	if !computedSite(t, graph, v15853ToolUnit) {
		t.Fatalf("%s is not a computed invocation site", v15853ToolUnit)
	}
	plan := affected.Select(graph, []string{"lib/lib.go"})
	selected := driverSelected(t, plan)
	if len(plan.Uncovered) != 0 {
		t.Fatalf("uncovered = %+v, want none", plan.Uncovered)
	}
	if !reflect.DeepEqual(plan.SelectedTests(), []string{"consumer/consumer_test.go"}) {
		t.Fatalf("selected tests = %v, want [consumer/consumer_test.go]", plan.SelectedTests())
	}
	wantDriverSelection(t, selected, []string{v15853ToolUnit}, []string{"driver:ci:.github/workflows/ci.yml#plain"})
	got := selected[v15853ToolUnit]
	if got.Kind != affected.SelectionKindDriverTarget || !slices.Equal(got.Argv, []string{"make", "tool"}) || got.Witness.Kind != affected.WitnessFrontierSite {
		t.Errorf("tool selection = %+v, want DRIVER_TARGET [make tool] with FRONTIER_SITE witness", got)
	}
}

// V1-5853 (b): an unparsable workflow file stays INBOUND and keeps
// NO_SELECTABLE_TEST in plan.Unknown.
func TestDriverUnparsableWorkflowKeepsNoSelectableTest_V15853(t *testing.T) {
	graph := driverGraph(t, map[string]string{
		"Makefile":                  "check:\n\tgo test ./core/...\n",
		".github/workflows/ci.yml":  "jobs:\n  unit:\n    steps:\n      - !unsupported {run: 'go test ./core/...'}\n",
		"lib/lib.go":                "package lib\n\nfunc Value() int { return 1 }\n",
		"consumer/consumer.go":      "package consumer\n\nimport \"example.test/m/lib\"\n\nvar Value = lib.Value\n",
		"consumer/consumer_test.go": "package consumer\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) { _ = Value() }\n",
	}, nil)
	unit, found := graph.Unit("driver:ci:.github/workflows/ci.yml#*")
	if !found || !slices.Contains(unit.Frontier, affected.FrontierDriverUnparsableFile) {
		t.Fatalf("unparsable workflow unit missing %s frontier: found=%v frontier=%v", affected.FrontierDriverUnparsableFile, found, unit.Frontier)
	}
	plan := affected.Select(graph, []string{"lib/lib.go"})
	if plan.Scope != affected.ScopeUnknown {
		t.Fatalf("scope = %s, want %s", plan.Scope, affected.ScopeUnknown)
	}
	if len(plan.Uncovered) != 0 {
		t.Fatalf("uncovered = %+v, want none", plan.Uncovered)
	}
	wantNoTest := affected.Unknown{Reason: affected.UnknownNoSelectableTest, Detail: "go:example.test/m/lib"}
	if !slices.Contains(plan.Unknown, wantNoTest) {
		t.Errorf("unknown = %+v, want %+v", plan.Unknown, wantNoTest)
	}
	if !slices.ContainsFunc(plan.Unknown, func(u affected.Unknown) bool {
		return u.Reason == affected.UnknownLanguageFrontier && u.Detail == affected.FrontierDriverUnparsableFile
	}) {
		t.Errorf("unknown = %+v, want %s frontier", plan.Unknown, affected.FrontierDriverUnparsableFile)
	}
}

// V1-5853 (c) and safety (AZU-V0-006): a changed file with no selectable test
// is still reported as uncovered (and not silently dropped), a selected
// computed target stays selected without raising NO_SELECTABLE_TEST unknown,
// and an unselected computed driver unit prevents claiming a proven gap.
func TestDriverUncoveredAndSafety_V15853(t *testing.T) {
	wantGap := []affected.Unknown{{Reason: affected.UnknownNoSelectableTest, Detail: "go:example.test/m/lonely"}}

	t.Run("no_selectable_test_with_selected_computed_target", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 v15853ComputedMakefile,
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"cmd/tool/main.go":         "package main\n\nfunc main() {}\n",
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		plan := affected.Select(graph, []string{"lonely/lonely.go"})
		selected := driverSelected(t, plan)
		wantDriverSelection(t, selected, []string{v15853ToolUnit}, []string{"driver:ci:.github/workflows/ci.yml#plain"})
		if !reflect.DeepEqual(plan.Uncovered, wantGap) {
			t.Fatalf("uncovered = %+v, want %+v", plan.Uncovered, wantGap)
		}
	})

	t.Run("no_selectable_test_without_computed_target", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "check:\n\tgo test ./core/...\n",
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		plan := affected.Select(graph, []string{"lonely/lonely.go"})
		if plan.Scope != affected.ScopeBounded || len(plan.Unknown) != 0 {
			t.Fatalf("scope = %s, unknown = %+v; want BOUNDED with none", plan.Scope, plan.Unknown)
		}
		if len(plan.Selected) != 0 {
			t.Fatalf("selected = %+v, want none", plan.Selected)
		}
		if !reflect.DeepEqual(plan.Uncovered, wantGap) {
			t.Fatalf("uncovered = %+v, want %+v", plan.Uncovered, wantGap)
		}
	})

	t.Run("unselected_computed_pattern_rule_prevents_uncovered_claim", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "%.out:\n\t$(TOOL) $<\n",
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"a/a.go":                   "package a\n\nfunc A() int { return 1 }\n",
			"a/a_test.go":              "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
			"z/z.go":                   "package z\n\nfunc Z() int { return 1 }\n",
			"z/z_test.go":              "package z\n\nimport \"testing\"\n\nfunc TestZ(t *testing.T) { Z() }\n",
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		if !computedSite(t, graph, "driver:make:Makefile#%.out") {
			t.Fatalf("pattern rule is not a computed invocation site")
		}
		// The site's witness names the first dirty path; the claim must not
		// depend on whether that is the untested one.
		for _, dirty := range [][]string{{"lonely/lonely.go"}, {"a/a.go", "lonely/lonely.go"}, {"lonely/lonely.go", "z/z.go"}} {
			plan := affected.Select(graph, dirty)
			if len(driverSelections(plan)) != 0 {
				t.Fatalf("%v: unselectable pattern rule selected: %+v", dirty, driverSelections(plan))
			}
			if plan.Scope != affected.ScopeUnknown || len(plan.Uncovered) != 0 || !reflect.DeepEqual(plan.Unknown, wantGap) {
				t.Fatalf("%v: scope = %s, unknown = %+v, uncovered = %+v; want UNKNOWN with %+v", dirty, plan.Scope, plan.Unknown, plan.Uncovered, wantGap)
			}
		}
	})
}
