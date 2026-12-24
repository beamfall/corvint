// SPDX-License-Identifier: Apache-2.0

package languages

import (
	"context"
	"slices"
	"strings"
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
// (AFP-V0-884). The launched file is itself a test, so its coverage is proven
// and no reader of it is carried (AFP-V0-788).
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
				"ci/x_test.sh": "#!/bin/sh\necho x\n",
				"tool/idle.py": "import importlib\nimportlib.import_module(name)\nrun(['sh', 'ci/x_test.sh'])\n",
				test.file:      test.body,
			})
			graph, err := affected.Build(context.Background(), root, All()...)
			if err != nil {
				t.Fatal(err)
			}
			plan := affected.Select(graph, []string{"ci/x_test.sh"})
			var reached bool
			for _, selected := range plan.Selected {
				reached = reached || slices.Contains(selected.Witness.Via, "python:tool.idle")
			}
			if !slices.Contains(plan.SelectedTests(), "ci/x_test.sh") || reached != test.want {
				t.Fatalf("launching module on a selected chain: %v, want %v; plan %+v", reached, test.want, plan)
			}
			python := slices.ContainsFunc(plan.Unknown, func(unknown affected.Unknown) bool { return strings.HasPrefix(unknown.Detail, "python:dynamic-import") })
			if !test.want && python {
				t.Fatalf("an idle launch made Python take part: %+v", plan.Unknown)
			}
		})
	}
}

// TestAFPV0788ShellEdgeProvesNoCoverage: a shell test that runs or sources a
// script adds itself to the selection. The tests of a user of a test-less
// reader of the script stay selected, whatever form names the script and
// whatever language the reader is in (AFP-V0-788, AZU-V0-006).
func TestAFPV0788ShellEdgeProvesNoCoverage(t *testing.T) {
	const root = "ROOT=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")/..\" && pwd)\"\n"
	for reader, users := range map[string]map[string]string{
		"shell": {
			"lib/r.sh":     "grep -q echo script/a.sh\n",
			"ci/u_test.sh": "#!/bin/bash\n. lib/r.sh\n",
		},
		"typescript": {
			"package.json":  "{\"devDependencies\":{\"vitest\":\"1.0.0\"},\"scripts\":{\"test\":\"vitest\"}}\n",
			"src/r.ts":      "import { readFileSync } from \"fs\";\nexport const text = readFileSync(\"script/a.sh\", \"utf8\");\n",
			"src/u.test.ts": "import { text } from \"./r\";\ntest(\"u\", () => { text; });\n",
		},
		"go": {
			"go.mod":            "module example.test/g\n",
			"reader/reader.go":  "package reader\nconst Path = \"script/a.sh\"\n",
			"user/user.go":      "package user\nimport _ \"example.test/g/reader\"\n",
			"user/user_test.go": "package user\n",
		},
	} {
		want := "ci/u_test.sh"
		for _, name := range []string{"src/u.test.ts", "user/user_test.go"} {
			if users[name] != "" {
				want = name
			}
		}
		for form, job := range map[string]string{
			"plain":            "bash script/a.sh\n",
			"sourced":          ". script/a.sh\n",
			"suffix removed":   root + "F=script/a.sh.txt\nbash \"$ROOT/${F%.txt}\"\n",
			"prefix removed":   root + "F=x/script/a.sh\nbash \"$ROOT/${F#x/}\"\n",
			"source, computed": root + "F=script/a.sh.txt\n. \"$ROOT/${F%.txt}\"\n",
			"written script":   root + "cat >run.sh <<EOF\nbash $ROOT/script/a.sh\nEOF\nbash run.sh\n",
			"command text":     "bash -lc \"bash script/a.sh\"\n",
		} {
			t.Run(reader+"/"+form, func(t *testing.T) {
				directory := t.TempDir()
				files := map[string]string{"script/a.sh": "#!/bin/bash\necho x\n"}
				for name, text := range users {
					files[name] = text
				}
				plan := func() []string {
					writeFixture(t, directory, files)
					graph, err := affected.Build(context.Background(), directory, All()...)
					if err != nil {
						t.Fatal(err)
					}
					return affected.Select(graph, []string{"script/a.sh"}).SelectedTests()
				}
				if got := plan(); !slices.Equal(got, []string{want}) {
					t.Fatalf("without the job: selected %q, want %q", got, want)
				}
				files["ci/job_test.sh"] = "#!/bin/bash\n" + job
				if got := plan(); !slices.Contains(got, want) || !slices.Contains(got, "ci/job_test.sh") || len(got) != 2 {
					t.Fatalf("with the job: selected %q, want ci/job_test.sh and %q", got, want)
				}
			})
		}
	}
}
