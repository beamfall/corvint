// SPDX-License-Identifier: Apache-2.0

package affected

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// V1-5814: case patterns in shell text are data patterns, not executed
// commands, while arm bodies, command substitutions, non-statement `case`
// arguments and unbalanced or unfollowed forms still record their paths.
func TestDriverShellCasePatterns_V1_5814(t *testing.T) {
	for _, tc := range []struct {
		name       string
		script     string
		wantPaths  []string
		caseBounds bool
	}{
		{
			name: "patterns-own-line",
			script: "case \"$path\" in\n" +
				"  go.mod|tools/gate/*|script/race-test.sh)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  nil,
			caseBounds: true,
		},
		{
			name: "single-path-pattern",
			script: "case \"$path\" in\n" +
				"  tools/gate/run.sh)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  nil,
			caseBounds: true,
		},
		{
			name:       "arm-body-followed",
			script:     "case \"$path\" in\n  a) bash tools/gate/run.sh ;;\nesac\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: true,
		},
		{
			name:       "one-line-multiple-arms",
			script:     "case x in a) bash tools/a.sh ;; b|c) bash tools/b.sh ;; esac\n",
			wantPaths:  []string{"tools/a.sh", "tools/b.sh"},
			caseBounds: true,
		},
		{
			name:       "one-line-path-patterns",
			script:     "case \"$path\" in tools/a.sh) echo a ;; tools/b.sh|tools/c/*) bash tools/run.sh ;; esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "optional-leading-open-paren",
			script: "case \"$path\" in\n" +
				"  (go.mod|tools/gate/*)\n" +
				"    bash tools/run.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "fallthrough-terminators",
			script: "case \"$path\" in\n" +
				"  tools/a/*)\n" +
				"    bash tools/one.sh\n" +
				"    ;&\n" +
				"  tools/b.sh)\n" +
				"    bash tools/two.sh\n" +
				"    ;;&\n" +
				"  tools/c.sh)\n" +
				"    bash tools/three.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/one.sh", "tools/three.sh", "tools/two.sh"},
			caseBounds: true,
		},
		{
			name: "nested-case",
			script: "case \"$outer\" in\n" +
				"  tools/outer/*)\n" +
				"    case \"$inner\" in\n" +
				"      tools/inner.sh|script/inner/*)\n" +
				"        bash tools/run.sh\n" +
				"        ;;\n" +
				"    esac\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "quoted-patterns",
			script: "case \"$path\" in\n" +
				"  \"tools/gate/run.sh\"|'script/race-test.sh'|\"a)b\")\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name: "comment-between-arms",
			script: "case \"$path\" in\n" +
				"  # first arm\n" +
				"  tools/gate/*)\n" +
				"    echo one\n" +
				"    ;;\n" +
				"  # comment between arms\n" +
				"  script/race-test.sh)\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"  # trailing comment\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name: "last-arm-without-double-semi",
			script: "case \"$path\" in\n" +
				"  tools/gate/*)\n" +
				"    bash tools/a.sh\n" +
				"    ;;\n" +
				"  script/race-test.sh)\n" +
				"    bash tools/b.sh\n" +
				"esac\n",
			wantPaths:  []string{"tools/a.sh", "tools/b.sh"},
			caseBounds: true,
		},
		{
			name: "newline-before-in",
			script: "case \"$path\"\n" +
				"in\n" +
				"  tools/gate/*)\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name:       "after-then-inline",
			script:     "if true; then case \"$path\" in tools/gate/*) bash tools/real.sh ;; esac; fi\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name:       "case-as-argument-next-line",
			script:     "echo case x in\ntools/gate/run.sh\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: false,
		},
		{
			name:       "case-as-argument-inline",
			script:     "echo case x in tools/gate/run.sh\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: false,
		},
		{
			name: "command-subst-in-pattern",
			script: "case \"$path\" in\n" +
				"  $(tools/pat.sh))\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/pat.sh"},
			caseBounds: true,
		},
		{
			name: "command-subst-in-case-word",
			script: "case \"$(tools/subject.sh)\" in\n" +
				"  tools/gate/*)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/subject.sh"},
			caseBounds: true,
		},
		{
			name: "backtick-in-pattern",
			script: "case \"$path\" in\n" +
				"  `tools/bt.sh`)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/bt.sh"},
			caseBounds: true,
		},
		{
			name: "unbalanced-missing-esac",
			script: "case \"$path\" in\n" +
				"  go.mod|tools/gate/*|script/race-test.sh)\n" +
				"    echo hit\n" +
				"    ;;\n",
			wantPaths:  []string{"go.mod", "script/race-test.sh", "tools/gate"},
			caseBounds: true,
		},
		{
			name: "unbalanced-nested-missing-outer-esac",
			script: "case \"$outer\" in\n" +
				"  tools/outer.sh)\n" +
				"    case \"$inner\" in\n" +
				"      tools/inner.sh)\n" +
				"        echo hit\n" +
				"        ;;\n" +
				"    esac\n" +
				"    ;;\n",
			wantPaths:  []string{"tools/inner.sh", "tools/outer.sh"},
			caseBounds: true,
		},
		{
			name: "malformed-pattern-missing-paren",
			script: "case \"$path\" in\n" +
				"  tools/gate/run.sh\n" +
				"  echo hit\n" +
				"esac\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scan := narrowableScan(tc.script)
			got := driverSorted(scan.paths)
			if !slices.Equal(got, tc.wantPaths) {
				t.Fatalf("paths = %v; want %v", got, tc.wantPaths)
			}
			if tc.caseBounds {
				if scan.revoked == "" {
					t.Errorf("revoked = empty; want case statement to remain revoked")
				}
				if !scan.uncertified {
					t.Errorf("uncertified = false; want case statement to remain uncertified")
				}
				if !scan.runOpen {
					t.Errorf("runOpen = false; want case statement to remain unfollowed")
				}
			}
		})
	}
}

type casePlanShellLanguage struct {
	units []Unit
}

func (casePlanShellLanguage) Name() string       { return "shell" }
func (casePlanShellLanguage) Owns(p string) bool { return strings.HasSuffix(p, ".sh") }
func (l casePlanShellLanguage) Units(context.Context, string) (Result, error) {
	return Result{Units: l.units}, nil
}
func (l casePlanShellLanguage) UnitsSource(*Source) (Result, error) {
	return Result{Units: l.units}, nil
}

func casePlanWorkflow(script string) string {
	var out strings.Builder
	out.WriteString("name: ci\non: [push]\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: |\n")
	for _, line := range strings.Split(script, "\n") {
		out.WriteString("          ")
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

func casePlanWorkflowInDir(dir, script string) string {
	var out strings.Builder
	out.WriteString(casePlanWorkflow(script))
	out.WriteString("        working-directory: ")
	out.WriteString(dir)
	out.WriteByte('\n')
	return out.String()
}

// V1-5814 repair: verify plan-level selection for both workflow steps and make
// recipes when only the transitive dependency sub/lib/dep.sh is dirty.
func TestDriverShellCasePlanSelection_V1_5814(t *testing.T) {
	const (
		makeUnit = "driver:make:Makefile#check"
		jobUnit  = "driver:ci:.github/workflows/ci.yml#check"
	)
	shellLang := casePlanShellLanguage{
		units: []Unit{
			{ID: "shell:sub/lib/dep.sh", Sources: []string{"sub/lib/dep.sh"}},
			{ID: "shell:sub/tools/run.sh", Sources: []string{"sub/tools/run.sh"}, Imports: []string{"shell:sub/lib/dep.sh"}},
		},
	}
	for _, tc := range []struct {
		name           string
		workflowScript string
		makeRecipe     string
		wantSelected   bool
		wantDependency bool
		wantComputed   bool
	}{
		{
			name:           "p1-script1-arm-chdir",
			workflowScript: "case \"$1\" in (a|b) cd sub ;; esac\ntools/run.sh",
			makeRecipe:     "case \"$$1\" in (a|b) cd sub ;; esac; \\\n\ttools/run.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-script2-subshell-case",
			workflowScript: "cd sub\n(case \"$1\" in a) tools/run.sh ;; esac)",
			makeRecipe:     "cd sub; \\\n\t(case \"$$1\" in a) tools/run.sh ;; esac)",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-script3-subshell-after-esac",
			workflowScript: "cd sub\n(case \"$1\" in a) : ;; esac; tools/run.sh)",
			makeRecipe:     "cd sub; \\\n\t(case \"$$1\" in a) : ;; esac; tools/run.sh)",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-script4-no-subshell-case",
			workflowScript: "cd sub\ncase \"$1\" in a) tools/run.sh ;; esac",
			makeRecipe:     "cd sub; \\\n\tcase \"$$1\" in a) tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-nested-case-chdir",
			workflowScript: "case \"$1\" in\n  a)\n    case \"$2\" in\n      x) cd sub ;;\n    esac\n    tools/run.sh\n    ;;\nesac",
			makeRecipe:     "case \"$$1\" in a) case \"$$2\" in x) cd sub ;; esac; tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-nested-case-same-cwd",
			workflowScript: "cd sub\ncase \"$1\" in\n  a)\n    case \"$2\" in\n      x) : ;;\n    esac\n    tools/run.sh\n    ;;\nesac",
			makeRecipe:     "cd sub; \\\n\tcase \"$$1\" in a) case \"$$2\" in x) : ;; esac; tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-nested-subshell-inside-arm",
			workflowScript: "cd sub\ncase \"$1\" in\n  a)\n    (cd other; :)\n    tools/run.sh\n    ;;\nesac",
			makeRecipe:     "cd sub; \\\n\tcase \"$$1\" in a) (cd other; :); tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-fallthrough-semi-amp-chdir",
			workflowScript: "case \"$1\" in\n  a) cd sub ;&\n  b) tools/run.sh ;;\nesac",
			makeRecipe:     "case \"$$1\" in a) cd sub ;& b) tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-fallthrough-double-semi-amp-chdir",
			workflowScript: "case \"$1\" in\n  a) cd sub ;;&\n  b) : ;;\n  c) tools/run.sh ;;\nesac",
			makeRecipe:     "case \"$$1\" in a) cd sub ;;& b) : ;; c) tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p1-last-arm-chdir-without-double-semi",
			workflowScript: "case \"$1\" in\n  a) cd sub\nesac\ntools/run.sh",
			makeRecipe:     "case \"$$1\" in a) cd sub; esac; tools/run.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p2-sudo-expansion",
			workflowScript: "case $1 in sub/tools/run.sh) sudo -n \"$1\" ;; esac",
			makeRecipe:     "case $$1 in sub/tools/run.sh) sudo -n \"$$1\" ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p2-docker-expansion",
			workflowScript: "case $1 in sub/tools/run.sh) docker run --rm img \"$1\" ;; esac",
			makeRecipe:     "case $$1 in sub/tools/run.sh) docker run --rm img \"$$1\" ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p2-make-expansion",
			workflowScript: "case $1 in sub/tools/run.sh) make \"$1\" ;; esac",
			makeRecipe:     "case $$1 in sub/tools/run.sh) make \"$$1\" ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p2-var-and-at-expansion",
			workflowScript: "case $x in sub/tools/run.sh) docker run --rm img $x ;; *) sudo -n \"$@\" ;; esac",
			makeRecipe:     "case $$x in sub/tools/run.sh) docker run --rm img $$x ;; *) sudo -n \"$$@\" ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p3-pattern-cmd-subst",
			workflowScript: "case \"$1\" in $(echo a)) echo hit ;; esac",
			makeRecipe:     "case \"$$1\" in $$(echo a)) echo hit ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p3-pattern-backtick",
			workflowScript: "case \"$1\" in `echo a`) echo hit ;; esac",
			makeRecipe:     "case \"$$1\" in `echo a`) echo hit ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "p3-pattern-quoted-backtick",
			workflowScript: "case \"$1\" in \"`echo a`\") echo hit ;; esac",
			makeRecipe:     "case \"$$1\" in \"`echo a`\") echo hit ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "gate-helper-pattern-not-selected",
			workflowScript: "case \"$1\" in\n  sub/tools/run.sh|sub/tools/*)\n    echo \"$1\"\n    ;;\nesac",
			makeRecipe:     "case \"$$1\" in sub/tools/run.sh|sub/tools/*) echo \"$$1\" ;; esac",
			wantSelected:   false,
		},
		{
			name:           "if-chdir-before-case-script-path",
			workflowScript: "if [ \"$1\" = z ]; then cd sub; else cd other; fi; case \"$1\" in z) tools/run.sh ;; esac",
			makeRecipe:     "if [ \"$$1\" = z ]; then cd sub; else cd other; fi; case \"$$1\" in z) tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"sub/lib/dep.sh":           {Data: []byte("#!/bin/sh\necho dep\n")},
				"sub/tools/run.sh":         {Data: []byte("#!/bin/sh\nsub/lib/dep.sh\n")},
				"Makefile":                 {Data: []byte("check:\n\t" + tc.makeRecipe + "\n")},
				".github/workflows/ci.yml": {Data: []byte(casePlanWorkflow(tc.workflowScript))},
			}
			graph, err := BuildFS(files, shellLang, Driver{})
			if err != nil {
				t.Fatal(err)
			}
			selected := witnesses(Select(graph, []string{"sub/lib/dep.sh"}))
			for _, id := range []string{makeUnit, jobUnit} {
				unit, found := graph.Unit(id)
				if !found {
					t.Fatalf("%s missing from graph", id)
				}
				witness, ok := selected[id]
				if ok != tc.wantSelected {
					t.Fatalf("%s selected=%v (witness=%+v, paths=%v, frontier=%v); want %v", id, ok, witness, unit.PathImports, unit.Frontier, tc.wantSelected)
				}
				if tc.wantDependency && witness.Kind != WitnessDependency {
					t.Errorf("%s witness kind = %s; want %s (paths=%v, frontier=%v)", id, witness.Kind, WitnessDependency, unit.PathImports, unit.Frontier)
				}
				if tc.wantComputed && !slices.Contains(unit.Frontier, FrontierDriverComputedInvocation) {
					t.Errorf("%s frontier = %v; want %s", id, unit.Frontier, FrontierDriverComputedInvocation)
				}
				if !tc.wantSelected && len(unit.Frontier) != 0 {
					t.Errorf("%s frontier = %v; want empty", id, unit.Frontier)
				}
			}
		})
	}
}

// V1-5814 P3-1: command substitutions and backquotes in case patterns keep
// scan.computed true while still scanning the embedded command.
func TestDriverShellCasePatternSubstComputed_V1_5814(t *testing.T) {
	for _, tc := range []struct {
		name      string
		script    string
		wantPaths []string
	}{
		{
			name:      "cmd-subst",
			script:    "case \"$path\" in\n  $(tools/pat.sh))\n    echo hit\n    ;;\nesac\n",
			wantPaths: []string{"tools/pat.sh"},
		},
		{
			name:      "quoted-cmd-subst",
			script:    "case \"$path\" in\n  \"$(tools/pat.sh)\")\n    echo hit\n    ;;\nesac\n",
			wantPaths: []string{"tools/pat.sh"},
		},
		{
			name:      "backtick",
			script:    "case \"$path\" in\n  `tools/bt.sh`)\n    echo hit\n    ;;\nesac\n",
			wantPaths: []string{"tools/bt.sh"},
		},
		{
			name:      "quoted-backtick",
			script:    "case \"$path\" in\n  \"`tools/bt.sh`\")\n    echo hit\n    ;;\nesac\n",
			wantPaths: []string{"tools/bt.sh"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scan := narrowableScan(tc.script)
			if !scan.computed {
				t.Fatalf("computed = false; want true (reasons=%v)", scan.reasons)
			}
			got := driverSorted(scan.paths)
			if !slices.Equal(got, tc.wantPaths) {
				t.Fatalf("paths = %v; want %v", got, tc.wantPaths)
			}
		})
	}
}

type casePlanGoLanguage struct {
	units []Unit
}

func (casePlanGoLanguage) Name() string       { return "go" }
func (casePlanGoLanguage) Owns(p string) bool { return strings.HasSuffix(p, ".go") }
func (l casePlanGoLanguage) Units(context.Context, string) (Result, error) {
	return Result{Units: l.units}, nil
}
func (l casePlanGoLanguage) UnitsSource(*Source) (Result, error) {
	return Result{Units: l.units}, nil
}

// V1-5814: from the first case to the end of the script the working directory
// is unknown (""), so relative Go patterns select all matching owners; scripts
// without case stay unchanged.
func TestDriverShellCaseChdirPlanSelection_V1_5814(t *testing.T) {
	const (
		makeUnit = "driver:make:Makefile#check"
		jobUnit  = "driver:ci:.github/workflows/ci.yml#check"
	)
	goLang := casePlanGoLanguage{
		units: []Unit{
			{ID: "go:example.test/m/sub/pk", Sources: []string{"sub/pk/pk.go"}},
			{ID: "go:example.test/m/other/pk", Sources: []string{"other/pk/pk.go"}},
		},
	}
	for _, tc := range []struct {
		name           string
		workflowScript string
		makeRecipe     string
		wantSub        bool
		wantOther      bool
		wantWildcard   bool
	}{
		{
			name:           "if-chdir-before-case-arm",
			workflowScript: `if [ "$1" = z ]; then cd sub; else cd other; fi; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:     `if [ "$$1" = z ]; then cd sub; else cd other; fi; case "$$1" in z) go test ./pk ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "if-chdir-after-esac",
			workflowScript: `if [ "$1" = z ]; then cd sub; else cd other; fi; case "$1" in z) : ;; esac; go test ./pk`,
			makeRecipe:     `if [ "$$1" = z ]; then cd sub; else cd other; fi; case "$$1" in z) : ;; esac; go test ./pk`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "func-body-chdir-before-case",
			workflowScript: `cd sub; site() { cd ../other; go vet ./pk; }; case "$1" in z) go test ./pk ;; b) site ;; esac`,
			makeRecipe:     `cd sub; site() { cd ../other; go vet ./pk; }; case "$$1" in z) go test ./pk ;; b) site ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "pushd-popd-before-case",
			workflowScript: `pushd sub; pushd ../other; popd; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:     `pushd sub; pushd ../other; popd; case "$$1" in z) go test ./pk ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "and-list-chdir-before-case",
			workflowScript: `[ "$1" = z ] && cd other; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:     `[ "$$1" = z ] && cd other; case "$$1" in z) go test ./pk ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "loop-chdir-before-case",
			workflowScript: `for x in 1 2; do cd other; done; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:     `for x in 1 2; do cd other; done; case "$$1" in z) go test ./pk ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "unconditional-cd-before-case-broad",
			workflowScript: `cd sub; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:     `cd sub; case "$$1" in z) go test ./pk ;; esac`,
			wantSub:        true,
			wantOther:      true,
			wantWildcard:   true,
		},
		{
			name:           "no-case-pushd-popd-unchanged",
			workflowScript: `pushd sub; pushd ../other; popd; go test ./pk`,
			makeRecipe:     `pushd sub; pushd ../other; popd; go test ./pk`,
			wantSub:        false,
			wantOther:      true,
			wantWildcard:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"go.mod":                   {Data: []byte("module example.test/m\n\ngo 1.27\n")},
				"sub/pk/pk.go":             {Data: []byte("package pk\n")},
				"other/pk/pk.go":           {Data: []byte("package pk\n")},
				"Makefile":                 {Data: []byte("check:\n\t" + tc.makeRecipe + "\n")},
				".github/workflows/ci.yml": {Data: []byte(casePlanWorkflow(tc.workflowScript))},
			}
			graph, err := BuildFS(files, goLang, Driver{})
			if err != nil {
				t.Fatal(err)
			}
			selectedSub := witnesses(Select(graph, []string{"sub/pk/pk.go"}))
			selectedOther := witnesses(Select(graph, []string{"other/pk/pk.go"}))
			for _, id := range []string{makeUnit, jobUnit} {
				unit, found := graph.Unit(id)
				if !found {
					t.Fatalf("%s missing from graph", id)
				}
				if hasWildcard := slices.Contains(unit.PathImports, "..."); hasWildcard != tc.wantWildcard {
					t.Errorf("%s PathImports=%v wildcard=%v; want %v", id, unit.PathImports, hasWildcard, tc.wantWildcard)
				}
				if w, ok := selectedSub[id]; ok != tc.wantSub {
					t.Errorf("%s sub/pk/pk.go selected=%v (witness=%+v, paths=%v, frontier=%v); want %v", id, ok, w, unit.PathImports, unit.Frontier, tc.wantSub)
				}
				if w, ok := selectedOther[id]; ok != tc.wantOther {
					t.Errorf("%s other/pk/pk.go selected=%v (witness=%+v, paths=%v, frontier=%v); want %v", id, ok, w, unit.PathImports, unit.Frontier, tc.wantOther)
				}
				if !tc.wantWildcard && len(unit.Frontier) != 0 {
					t.Errorf("%s frontier = %v; want empty", id, unit.Frontier)
				}
			}
		})
	}
}

// V1-5814: verify scripts a) to h) keep at least the broad selection of the
// pre-case-parser scanner (unfollowed commands with non-literal arguments
// anywhere in a script whose case pattern names a path, and unknown working
// directory from the first case to the end of the script), while a case
// pattern alone with no unfollowed command still runs nothing.
func TestDriverShellCaseBroadSelection_V1_5814(t *testing.T) {
	const (
		makeUnit = "driver:make:Makefile#check"
		jobUnit  = "driver:ci:.github/workflows/ci.yml#check"
	)
	shellLang := casePlanShellLanguage{
		units: []Unit{
			{ID: "shell:env.sh", Sources: []string{"env.sh"}},
			{ID: "shell:sub/lib/dep.sh", Sources: []string{"sub/lib/dep.sh"}},
			{ID: "shell:sub/tools/run.sh", Sources: []string{"sub/tools/run.sh"}, Imports: []string{"shell:sub/lib/dep.sh"}},
		},
	}
	goLang := casePlanGoLanguage{
		units: []Unit{
			{ID: "go:example.test/m/pk", Sources: []string{"pk/pk.go"}},
			{ID: "go:example.test/m/other/pk", Sources: []string{"other/pk/pk.go"}},
		},
	}
	for _, tc := range []struct {
		name              string
		workflowScript    string
		makeRecipe        string
		dirty             string
		wantSelected      bool
		wantComputed      bool
		wantPathWildcard  bool
		wantBuildWildcard bool
	}{
		{
			name:           "a-case-path-then-sudo",
			workflowScript: `case "$1" in sub/tools/run.sh) ;; *) exit 2 ;; esac; sudo -n "$1"`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) ;; *) exit 2 ;; esac; sudo -n "$$1"`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "b-case-path-then-docker",
			workflowScript: `case "$1" in sub/tools/run.sh) : ;; *) exit 2 ;; esac; docker run img --rm "$1"`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) : ;; *) exit 2 ;; esac; docker run img --rm "$$1"`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "root-glob-in-paired-arm",
			workflowScript: `case "$1" in (a) bash sub/tools/*.sh ;; esac`,
			makeRecipe:     `case "$$1" in (a) bash sub/tools/*.sh ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "root-glob-after-empty-case",
			workflowScript: `case "$1" in esac; bash sub/tools/*.sh`,
			makeRecipe:     `case "$$1" in esac; bash sub/tools/*.sh`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "root-glob-after-paired-case",
			workflowScript: `case "$1" in (a) : ;; esac; bash sub/tools/*.sh`,
			makeRecipe:     `case "$$1" in (a) : ;; esac; bash sub/tools/*.sh`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "c-case-glob-then-sudo",
			workflowScript: `case "$1" in sub/tools/*) ;; *) exit 2 ;; esac; sudo -n "$1"`,
			makeRecipe:     `case "$$1" in sub/tools/*) ;; *) exit 2 ;; esac; sudo -n "$$1"`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "d-sudo-before-case-path",
			workflowScript: `sudo -n "$1"; case "$1" in sub/tools/run.sh) ;; esac`,
			makeRecipe:     `sudo -n "$$1"; case "$$1" in sub/tools/run.sh) ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:             "e-dot-env-case-go-test",
			workflowScript:   `. ./env.sh; case "$1" in z) go test ./pk ;; esac`,
			makeRecipe:       `. ./env.sh; case "$$1" in z) go test ./pk ;; esac`,
			dirty:            "other/pk/pk.go",
			wantSelected:     true,
			wantPathWildcard: true,
		},
		{
			name:             "f-source-env-case-after-go-test",
			workflowScript:   `source ./env.sh; case "$1" in z) : ;; esac; go test ./pk`,
			makeRecipe:       `source ./env.sh; case "$$1" in z) : ;; esac; go test ./pk`,
			dirty:            "other/pk/pk.go",
			wantSelected:     true,
			wantPathWildcard: true,
		},
		{
			name:              "g-case-then-if-cd-go-vet",
			workflowScript:    `case "$1" in z) : ;; esac; if [ "$1" = z ]; then cd other; fi; go vet ./pk`,
			makeRecipe:        `case "$$1" in z) : ;; esac; if [ "$$1" = z ]; then cd other; fi; go vet ./pk`,
			dirty:             "pk/pk.go",
			wantSelected:      true,
			wantBuildWildcard: true,
		},
		{
			name:              "h-case-then-cd-missing-go-vet",
			workflowScript:    `case "$1" in z) : ;; esac; cd missing; go vet ./pk`,
			makeRecipe:        `case "$$1" in z) : ;; esac; cd missing; go vet ./pk`,
			dirty:             "pk/pk.go",
			wantSelected:      true,
			wantBuildWildcard: true,
		},
		{
			name:           "fed-pipe-docker",
			workflowScript: `case "$1" in sub/tools/run.sh) echo "$1" | docker run -i img ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo "$$1" | docker run -i img ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "fed-pipe-xargs",
			workflowScript: `case "$1" in sub/tools/run.sh) echo "$1" | xargs runner ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo "$$1" | xargs runner ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "fed-herestring-docker",
			workflowScript: `case "$1" in sub/tools/run.sh) docker run -i img <<< "$1" ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) docker run -i img <<< "$$1" ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "fed-redirect-input",
			workflowScript: `case "$1" in sub/tools/run.sh) runner < "$1" ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) runner < "$$1" ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "nonliteral-redirect-on-builtin",
			workflowScript: `case "$1" in sub/tools/run.sh) echo ok > "$1" ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo ok > "$$1" ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "herestring-fed-to-followed-nonbuiltin",
			workflowScript: `case "$1" in sub/tools/run.sh) go test example.test/m/pk <<< "literal" ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) go test example.test/m/pk <<< "literal" ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "plain-builtins-pipe-not-selected",
			workflowScript: `case "$1" in sub/tools/run.sh) echo "$1" | true ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo "$$1" | true ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   false,
		},
		{
			name:           "plain-builtin-literal-herestring-not-selected",
			workflowScript: `case "$1" in sub/tools/run.sh) echo ok <<< "literal" ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo ok <<< "literal" ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   false,
		},
		{
			name:           "pattern-alone-not-selected",
			workflowScript: `case "$1" in sub/tools/run.sh) echo yes ;; esac`,
			makeRecipe:     `case "$$1" in sub/tools/run.sh) echo yes ;; esac`,
			dirty:          "sub/lib/dep.sh",
			wantSelected:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"go.mod":                   {Data: []byte("module example.test/m\n\ngo 1.27\n")},
				"env.sh":                   {Data: []byte("#!/bin/sh\ncd other\n")},
				"sub/lib/dep.sh":           {Data: []byte("#!/bin/sh\necho dep\n")},
				"sub/tools/run.sh":         {Data: []byte("#!/bin/sh\n. sub/lib/dep.sh\n")},
				"pk/pk.go":                 {Data: []byte("package pk\n")},
				"other/pk/pk.go":           {Data: []byte("package pk\n")},
				"Makefile":                 {Data: []byte("check:\n\t" + tc.makeRecipe + "\n")},
				".github/workflows/ci.yml": {Data: []byte(casePlanWorkflow(tc.workflowScript))},
			}
			graph, err := BuildFS(files, shellLang, goLang, Driver{})
			if err != nil {
				t.Fatal(err)
			}
			selected := witnesses(Select(graph, []string{tc.dirty}))
			for _, id := range []string{makeUnit, jobUnit} {
				unit, found := graph.Unit(id)
				if !found {
					t.Fatalf("%s missing from graph", id)
				}
				witness, ok := selected[id]
				if ok != tc.wantSelected {
					t.Fatalf("%s dirty=%s selected=%v (witness=%+v, paths=%v, buildPaths=%v, frontier=%v); want %v", id, tc.dirty, ok, witness, unit.PathImports, unit.BuildPathImports, unit.Frontier, tc.wantSelected)
				}
				if tc.wantComputed && !slices.Contains(unit.Frontier, FrontierDriverComputedInvocation) {
					t.Errorf("%s frontier = %v; want %s", id, unit.Frontier, FrontierDriverComputedInvocation)
				}
				if tc.wantPathWildcard && !slices.Contains(unit.PathImports, "...") {
					t.Errorf("%s PathImports = %v; want ...", id, unit.PathImports)
				}
				if tc.wantBuildWildcard && !slices.Contains(unit.BuildPathImports, "...") {
					t.Errorf("%s BuildPathImports = %v; want ...", id, unit.BuildPathImports)
				}
				if !tc.wantSelected && (len(unit.PathImports) != 0 || len(unit.BuildPathImports) != 0 || len(unit.Frontier) != 0) {
					t.Errorf("%s paths=%v buildPaths=%v frontier=%v; want all empty", id, unit.PathImports, unit.BuildPathImports, unit.Frontier)
				}
			}
		})
	}
}

// V1-5814: verify non-root initial working directories (workflow
// working-directory: sub and sub/Makefile) do not silently drop relative
// script edges when a case arm or closing esac discards cwd.
func TestDriverShellCaseNonRootCwdSelection_V1_5814(t *testing.T) {
	const (
		makeUnit = "driver:make:sub/Makefile#check"
		jobUnit  = "driver:ci:.github/workflows/ci.yml#check"
	)
	shellLang := casePlanShellLanguage{
		units: []Unit{
			{ID: "shell:sub/lib/dep.sh", Sources: []string{"sub/lib/dep.sh"}},
			{ID: "shell:sub/tools/run.sh", Sources: []string{"sub/tools/run.sh"}, Imports: []string{"shell:sub/lib/dep.sh"}},
			{ID: "shell:other/run.sh", Sources: []string{"other/run.sh"}, Imports: []string{"shell:sub/lib/dep.sh"}},
		},
	}
	for _, tc := range []struct {
		name           string
		workflowScript string
		makeRecipe     string
		wantSelected   bool
		wantComputed   bool
	}{
		{
			name:           "input-a-paren-arm-relative-script",
			workflowScript: "case \"$1\" in\n  (a) tools/run.sh ;;\nesac",
			makeRecipe:     "case \"$$1\" in (a) tools/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "input-b-empty-case-then-relative-script",
			workflowScript: "case \"$1\" in esac\ntools/run.sh",
			makeRecipe:     "case \"$$1\" in esac; tools/run.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "input-c-paren-arm-parent-relative-script",
			workflowScript: "case \"$1\" in\n  (a) ../other/run.sh ;;\nesac",
			makeRecipe:     "case \"$$1\" in (a) ../other/run.sh ;; esac",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "subshell-case-then-relative-script",
			workflowScript: "(case \"$1\" in (a) : ;; esac)\ntools/run.sh",
			makeRecipe:     "(case \"$$1\" in (a) : ;; esac); tools/run.sh",
			wantSelected:   true,
			wantComputed:   true,
		},
		{
			name:           "pattern-alone-in-subdir-not-selected",
			workflowScript: "case \"$1\" in\n  sub/tools/run.sh|sub/tools/*)\n    echo hit\n    ;;\nesac",
			makeRecipe:     "case \"$$1\" in sub/tools/run.sh|sub/tools/*) echo hit ;; esac",
			wantSelected:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{
				"sub/lib/dep.sh":           {Data: []byte("#!/bin/sh\necho dep\n")},
				"sub/tools/run.sh":         {Data: []byte("#!/bin/sh\n. sub/lib/dep.sh\n")},
				"other/run.sh":             {Data: []byte("#!/bin/sh\n. sub/lib/dep.sh\n")},
				"sub/Makefile":             {Data: []byte("check:\n\t" + tc.makeRecipe + "\n")},
				".github/workflows/ci.yml": {Data: []byte(casePlanWorkflowInDir("sub", tc.workflowScript))},
			}
			graph, err := BuildFS(files, shellLang, Driver{})
			if err != nil {
				t.Fatal(err)
			}
			selected := witnesses(Select(graph, []string{"sub/lib/dep.sh"}))
			for _, id := range []string{makeUnit, jobUnit} {
				unit, found := graph.Unit(id)
				if !found {
					t.Fatalf("%s missing from graph", id)
				}
				witness, ok := selected[id]
				if ok != tc.wantSelected {
					t.Fatalf("%s selected=%v (witness=%+v, paths=%v, frontier=%v); want %v", id, ok, witness, unit.PathImports, unit.Frontier, tc.wantSelected)
				}
				if tc.wantComputed && !slices.Contains(unit.Frontier, FrontierDriverComputedInvocation) {
					t.Errorf("%s frontier = %v; want %s", id, unit.Frontier, FrontierDriverComputedInvocation)
				}
				if !tc.wantSelected && (len(unit.PathImports) != 0 || len(unit.BuildPathImports) != 0 || len(unit.Frontier) != 0) {
					t.Errorf("%s paths=%v buildPaths=%v frontier=%v; want all empty", id, unit.PathImports, unit.BuildPathImports, unit.Frontier)
				}
			}
		})
	}
}
