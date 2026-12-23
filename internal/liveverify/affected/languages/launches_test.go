// SPDX-License-Identifier: Apache-2.0

package languages

import (
	"context"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// TestAFPV0884LaunchEdgeProvesNoCoverage: a Python test that names a program
// adds itself to the selection. The tests of the code that uses a test-less
// reader of the same program stay selected (AFP-V0-884, AZU-V0-006).
func TestAFPV0884LaunchEdgeProvesNoCoverage(t *testing.T) {
	for name, launch := range map[string]string{
		"file":              "x = 'tool/gen.py'\n",
		"module":            "x = ['-m', 'tool.gen']\n",
		"through a program": "x = 'tool/first.py'\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{
				"go.mod":            "module example.test/g\n",
				"reader/reader.go":  "package reader\nconst Path = \"tool/gen.py\"\n",
				"user/user.go":      "package user\nimport _ \"example.test/g/reader\"\n",
				"user/user_test.go": "package user\n",
				"tool/gen.py":       "x = 1\n",
				"tool/first.py":     "import gen\n",
			}
			plan := func() []string {
				writeFixture(t, root, files)
				graph, err := affected.Build(context.Background(), root, All()...)
				if err != nil {
					t.Fatal(err)
				}
				return affected.Select(graph, []string{"tool/gen.py"}).SelectedTests()
			}
			if got, want := plan(), []string{"user/user_test.go"}; !slices.Equal(got, want) {
				t.Fatalf("without the launch: selected %q, want %q", got, want)
			}
			files["tests/test_gen.py"] = launch
			if got, want := plan(), []string{"tests/test_gen.py", "user/user_test.go"}; !slices.Equal(got, want) {
				t.Fatalf("with the launch: selected %q, want %q", got, want)
			}
		})
	}
}

// TestAFPV0884IdleLaunchAddsNothing: a launch by a module nothing selectable
// reaches adds no edge, so its plugin takes no part in the plan; a make target
// or a test that runs the module, also through other files, restores the edge
// (AFP-V0-884).
func TestAFPV0884IdleLaunchAddsNothing(t *testing.T) {
	for name, test := range map[string]struct {
		file, body string
		want       bool
	}{
		"nothing runs it":    {"notes.txt", "tool/idle.py\n", false},
		"another idle one":   {"tool/more.py", "run([python, 'tool/idle.py'])\n", false},
		"a vet of the tree":  {"Makefile", "check:\n\tgo vet ./...\n", false},
		"make target":        {"Makefile", "check:\n\tpython3 tool/idle.py\n", true},
		"python test":        {"tests/test_idle.py", "run([python, 'tool/idle.py'])\n", true},
		"python test import": {"tests/test_idle.py", "from tool import idle\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, map[string]string{
				"ci/x.sh":      "#!/bin/sh\necho x\n",
				"ci/x_test.sh": "#!/bin/sh\nsh ci/x.sh\n",
				"tool/idle.py": "import importlib\nimportlib.import_module(name)\nrun(['sh', 'ci/x.sh'])\n",
				test.file:      test.body,
			})
			graph, err := affected.Build(context.Background(), root, All()...)
			if err != nil {
				t.Fatal(err)
			}
			plan := affected.Select(graph, []string{"ci/x.sh"})
			var reached bool
			for _, selected := range plan.Selected {
				reached = reached || slices.Contains(selected.Witness.Via, "python:tool.idle")
			}
			if !slices.Contains(plan.SelectedTests(), "ci/x_test.sh") || reached != test.want {
				t.Fatalf("launching module on a selected chain: %v, want %v; plan %+v", reached, test.want, plan)
			}
			python := slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool { return unknown.Detail == "python:dynamic-import" })
			if !test.want && python {
				t.Fatalf("an idle launch made Python take part: %+v", plan.Unknown)
			}
		})
	}
}
