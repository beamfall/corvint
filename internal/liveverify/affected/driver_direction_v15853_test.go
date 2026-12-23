// SPDX-License-Identifier: Apache-2.0

package affected_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/golang"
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

// V1-5853: a computed or unparsable driver unit reached with a non-FRONTIER_SITE
// witness (dependency, direct source, or path literal reader) still bears on
// another dirty unit and must keep lonely in Unknown instead of Uncovered.
func TestDriverNonFrontierWitnessPreventsUncoveredClaim_V1_5853(t *testing.T) {
	wantLonely := affected.Unknown{Reason: affected.UnknownNoSelectableTest, Detail: "go:example.test/m/lonely"}
	assertLonelyUnknown := func(t *testing.T, graph *affected.Graph, pair [2]string) {
		t.Helper()
		for _, dirty := range [][]string{{pair[0], pair[1]}, {pair[1], pair[0]}} {
			plan := affected.Select(graph, dirty)
			if plan.Scope != affected.ScopeUnknown {
				t.Fatalf("%v: scope = %s, want %s", dirty, plan.Scope, affected.ScopeUnknown)
			}
			if slices.Contains(plan.Uncovered, wantLonely) || len(plan.Uncovered) != 0 {
				t.Fatalf("%v: uncovered = %+v, want none", dirty, plan.Uncovered)
			}
			if !slices.Contains(plan.Unknown, wantLonely) {
				t.Fatalf("%v: unknown = %+v, want %+v", dirty, plan.Unknown, wantLonely)
			}
		}
	}

	t.Run("computed_pattern_rule_reached_by_dependency", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "%.out:\n\tgo test ./a\n\t$(TOOL) $<\n",
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"a/a.go":                   "package a\n\nfunc A() int { return 1 }\n",
			"a/a_test.go":              "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		unit, found := graph.Unit("driver:make:Makefile#%.out")
		if !found || !computedSite(t, graph, unit.ID) || !slices.Contains(unit.Imports, "go:example.test/m/a") {
			t.Fatalf("pattern rule unit = found:%v frontier:%v imports:%v", found, unit.Frontier, unit.Imports)
		}
		assertLonelyUnknown(t, graph, [2]string{"a/a.go", "lonely/lonely.go"})
	})

	t.Run("computed_pattern_rule_reached_by_direct_source", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "%.out:\n\t$(TOOL) $<\n",
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		if !computedSite(t, graph, "driver:make:Makefile#%.out") {
			t.Fatalf("pattern rule is not a computed invocation site")
		}
		assertLonelyUnknown(t, graph, [2]string{"Makefile", "lonely/lonely.go"})
	})

	t.Run("unparsable_workflow_reached_by_literal_reader_or_direct_source", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "check:\n\tgo test ./core/...\n",
			".github/workflows/ci.yml": "jobs:\n  unit:\n    steps:\n      - !unsupported {run: 'cat a/a.go'}\n",
			"a/a.go":                   "package a\n\nfunc A() int { return 1 }\n",
			"a/a_test.go":              "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		unit, found := graph.Unit("driver:ci:.github/workflows/ci.yml#*")
		if !found || !slices.Contains(unit.Frontier, affected.FrontierDriverUnparsableFile) || !slices.Contains(unit.PathTokens, "a/a.go") {
			t.Fatalf("unparsable workflow unit = found:%v frontier:%v tokens:%v", found, unit.Frontier, unit.PathTokens)
		}
		assertLonelyUnknown(t, graph, [2]string{"a/a.go", "lonely/lonely.go"})
		assertLonelyUnknown(t, graph, [2]string{".github/workflows/ci.yml", "lonely/lonely.go"})
	})

	t.Run("control_without_computed_or_unparsable_driver_reports_uncovered", func(t *testing.T) {
		graph := driverGraph(t, map[string]string{
			"Makefile":                 "%.out:\n\tgo test ./a\n",
			".github/workflows/ci.yml": v15853PlainWorkflow,
			"a/a.go":                   "package a\n\nfunc A() int { return 1 }\n",
			"a/a_test.go":              "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
			"lonely/lonely.go":         "package lonely\n\nfunc Alone() int { return 1 }\n",
		}, nil)
		if computedSite(t, graph, "driver:make:Makefile#%.out") {
			t.Fatalf("control pattern rule must not be a computed invocation site")
		}
		for _, dirty := range [][]string{{"a/a.go", "lonely/lonely.go"}, {"lonely/lonely.go", "a/a.go"}} {
			plan := affected.Select(graph, dirty)
			if plan.Scope != affected.ScopeBounded || len(plan.Unknown) != 0 {
				t.Fatalf("%v: scope = %s, unknown = %+v; want BOUNDED with none", dirty, plan.Scope, plan.Unknown)
			}
			if !reflect.DeepEqual(plan.Uncovered, []affected.Unknown{wantLonely}) {
				t.Fatalf("%v: uncovered = %+v, want [%+v]", dirty, plan.Uncovered, wantLonely)
			}
		}
	})
}

type v15853Language struct {
	name  string
	ext   string
	units []affected.Unit
}

func (l v15853Language) Name() string { return l.name }

func (l v15853Language) Owns(path string) bool { return strings.HasSuffix(path, l.ext) }

func (l v15853Language) Units(context.Context, string) (affected.Result, error) {
	return affected.Result{Units: l.units}, nil
}

// AFP-V0-811: when a non-Go unit has multiple dirty files and only a later one
// is Go-embedded, coverageGap must still treat the unit as uncertain.
func TestEmbeddedSecondDirtyFileKeepsUnknown_V1_5853(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":            "module example.test/m\n\ngo 1.27.0\n",
		"pkg/embed.go":      "package pkg\n\nimport _ \"embed\"\n\n//go:embed b.demo\nvar embedded []byte\n",
		"pkg/embed_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestEmbedded(t *testing.T) { if len(embedded) == 0 { t.Fatal(\"empty\") } }\n",
		"pkg/a.demo":        "a\n",
		"pkg/b.demo":        "b\n",
	}
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	demo := v15853Language{
		name: "demo",
		ext:  ".demo",
		units: []affected.Unit{{
			ID:      "demo:pkg",
			Sources: []string{"pkg/a.demo", "pkg/b.demo"},
		}},
	}
	graph, err := affected.Build(context.Background(), root, golang.New(), demo)
	if err != nil {
		t.Fatal(err)
	}
	unit, found := graph.Unit("go:example.test/m/pkg")
	if !found || !slices.Equal(unit.EmbedFiles, []string{"pkg/b.demo"}) {
		t.Fatalf("go embed unit = found:%v embedFiles:%v, want [pkg/b.demo]", found, unit.EmbedFiles)
	}
	wantUnknown := []affected.Unknown{{Reason: affected.UnknownNoSelectableTest, Detail: "demo:pkg"}}
	for _, dirty := range [][]string{{"pkg/a.demo", "pkg/b.demo"}, {"pkg/b.demo", "pkg/a.demo"}} {
		plan := affected.Select(graph, dirty)
		if !reflect.DeepEqual(plan.SelectedTests(), []string{"pkg/embed_test.go"}) {
			t.Fatalf("%v: selected tests = %v, want [pkg/embed_test.go]", dirty, plan.SelectedTests())
		}
		if plan.Scope != affected.ScopeUnknown || len(plan.Uncovered) != 0 || !reflect.DeepEqual(plan.Unknown, wantUnknown) {
			t.Fatalf("%v: scope = %s, unknown = %+v, uncovered = %+v; want UNKNOWN with %+v", dirty, plan.Scope, plan.Unknown, plan.Uncovered, wantUnknown)
		}
	}
}
