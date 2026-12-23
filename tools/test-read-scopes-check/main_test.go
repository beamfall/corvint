// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// up climbs one directory. It is built so that this file carries no
// parent-only literal, which would make the package a rule (d) reader.
var up = "." + "./"

// repository writes and indexes a module whose declared internal/cem/verify
// tests reach the root and name the tamper matrix, the V1-1340 shape, and whose
// declared fixtures/f tests name a tracked file without reaching the root.
func repository(t *testing.T, entries, literals string) string {
	t.Helper()
	files := map[string]string{
		"go.mod":                                "module example.test/m\n\ngo 1.27\n",
		"Makefile":                              "gate:\n", //corvint:fixture-path
		"protocol/cem-1.0/stable/manifest.json": "{}\n",
		"protocol/cem-1.0/stable/tamper-matrix/case.json": "{}\n",
		"testdata/case.json":                              "{}\n",
		".corvint/change.cem.json":                        "{}\n",
		"internal/cem/verify/testdata/case.json":          "{}\n",
		"internal/cem/verify/v.go":                        "package verify\n",
		"internal/cem/verify/root_test.go":                "package verify\n\nvar top = \"" + strings.Repeat(up, 3) + "\"\n\nvar parent = \"" + strings.TrimSuffix(up, "/") + "\"\n",
		"internal/cem/verify/matrix_test.go":              "package verify\n\nvar matrix = top + \"protocol/cem-1.0/stable/tamper-matrix\"\n\nvar folded = \"makefile\"\n\nvar shadowed = \"testdata/case.json\"\n\nvar evidence = \".corvint/change.cem.json\"\n",
		"fixtures/f/f.go":                                 "package f\n",
		"fixtures/f/f_test.go":                            "package f\n\nvar fixture = \"protocol/cem-1.0/stable/manifest.json\"\n",
		".corvint/test-read-scopes.json":                  `{"profile":"corvint-test-read-scopes/0","packages":{"fixtures/f":[],"internal/cem/verify":[` + entries + `]}}`,
	}
	if literals != "" {
		files[literalsPath] = literals
	}
	return writeRepository(t, files)
}

// writeRepository writes files into a new Git repository and stages them.
func writeRepository(t *testing.T, files map[string]string) string {
	t.Helper()
	return writeRepositoryAt(t, t.TempDir(), files)
}

// writeRepositoryAt writes files into a new Git repository at root.
func writeRepositoryAt(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

func TestUndeclaredRepositoryLiteralFailsNamingPackageAndPath_V1_1351(t *testing.T) {
	const matrix = `"protocol/cem-1.0/stable/tamper-matrix/"`
	// The root testdata/case.json is named by a literal that also names the
	// package's own testdata/case.json; every case but one declares it.
	const shadow = `,"testdata/case.json"`
	const head = `{"profile":"corvint-test-read-scope-literals/0","literals":`
	recorded := head + `{"internal/cem/verify":{"protocol/cem-1.0/stable/tamper-matrix":"fixture"}}}`
	for name, c := range map[string]struct {
		entries, literals string
		code              int
		want              string
	}{
		"declared entry":      {matrix + shadow, "", 0, "test-read-scopes-check: ok"},
		"declared parent":     {`"protocol/cem-1.0/stable/"` + shadow, "", 0, "test-read-scopes-check: ok"},
		"declared file below": {`"protocol/cem-1.0/stable/tamper-matrix/case.json"` + shadow, "", 0, "test-read-scopes-check: ok"},
		"entry removed":       {`"testdata/case.json"`, "", 1, "package internal/cem/verify: internal/cem/verify/matrix_test.go names protocol/cem-1.0/stable/tamper-matrix, outside its entries"},
		"sibling only":        {`"protocol/cem-1.0/stable/manifest.json"` + shadow, "", 1, "names protocol/cem-1.0/stable/tamper-matrix"},
		"root shadowed":       {matrix, "", 1, "internal/cem/verify/matrix_test.go names testdata/case.json, outside its entries"},
		"recorded literal":    {`"testdata/case.json"`, recorded, 0, "test-read-scopes-check: ok"},
		"stale record":        {matrix + shadow, recorded, 0, "records internal/cem/verify protocol/cem-1.0/stable/tamper-matrix, which no test file of the package names"},
		"empty reason":        {"", head + `{"internal/cem/verify":{"protocol/cem-1.0/stable/tamper-matrix":" "}}}`, 2, "want exactly"},
		"empty package":       {"", head + `{"internal/cem/verify":{}}}`, 2, "want exactly"},
		"unknown member":      {"", head + `{},"extra":1}`, 2, "want exactly"},
		"invalid scopes":      {`"/abs"`, "", 2, "is invalid"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(repository(t, c.entries, c.literals), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
		// fixtures/f does not reach the root, the climb to internal/cem is the
		// root lookup, a case-folded literal names no tracked path, and the
		// change-evidence map is tracked only until its seal.
		for _, never := range []string{"package fixtures/f", "names internal/cem,", "names Makefile", "names .corvint/change.cem.json"} { //corvint:fixture-path
			if strings.Contains(output, never) {
				t.Errorf("%s: output %q reports %q", name, output, never)
			}
		}
	}
}

// V1-3234: a token resolved only from the repository root is refused with the
// file, line and literal that locate the root and the rule that applies, and a
// token the package directory resolves names no culprit.
func TestRootResolvedRefusalNamesLocatingLiteralAndRule_V1_3234(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(repository(t, `"testdata/case.json"`, ""), &stdout, &stderr); code != 1 {
		t.Fatalf("code=%d want 1; stderr %q", code, stderr.String())
	}
	output := stderr.String()
	for _, want := range []string{
		"internal/cem/verify/matrix_test.go names protocol/cem-1.0/stable/tamper-matrix, outside its entries",
		"it is read from the repository root because internal/cem/verify/root_test.go:3 holds \"" + strings.Repeat(up, 3) + "\", which locates the root",
		"(AFP-V0-021: such a literal in any test file makes the package's tokens root-relative; only a token whose every literal lies in a temp-root-only test function is exempt, AFP-V0-828)",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output %q lacks %q", output, want)
		}
	}
	// A package whose tests never locate the root names its own path plainly.
	root := writeRepository(t, map[string]string{
		"go.mod":                         "module example.test/m\n\ngo 1.27\n",
		"p/p.go":                         "package p\n",
		"p/p_test.go":                    "package p\n\nvar fixture = \"" + up + "q/data.json\"\n",
		"q/data.json":                    "{}\n",
		".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"p":[]}}`,
	})
	stdout.Reset()
	stderr.Reset()
	code := run(root, &stdout, &stderr)
	if strings.Contains(stderr.String(), "from the repository root") || !strings.Contains(stderr.String(), "names q/data.json") {
		t.Errorf("code=%d: a package-directory read names a root culprit: %q", code, stderr.String())
	}
}

// V1-2117: a test that builds a tracked path from adjacent filepath.Join string
// segments, as cmd/corvint-cem-candidate/next_action_test.go did at d114cc62e,
// is reported when the path is outside its scope; the same segments joined onto
// a fixture root are not resolved from the repository root.
func TestJoinedSegmentsOutsideScopeFail_V1_2117(t *testing.T) {
	const recipe = "protocol/cem-1.0/stable/neutral-criterion/repository.recipe.json"
	test := "package main\n\nimport (\n\t\"path/filepath\"\n\t\"runtime\"\n)\n\n" +
		"func fixtureDirectory() string {\n\t_, file, _, _ := runtime.Caller(0)\n" +
		"\treturn filepath.Join(filepath.Dir(file), \"..\", \"..\", \"protocol\", \"cem-1.0\", \"stable\", \"neutral-criterion\")\n}\n\n" +
		"func fixtureRoot(root string) string { return filepath.Join(root, \"internal\", \"tasks\") }\n"
	for name, c := range map[string]struct {
		entries string
		code    int
		want    string
	}{
		"undeclared": {"", 1, "package cmd/corvint-cem-candidate: cmd/corvint-cem-candidate/next_action_test.go names protocol/cem-1.0/stable/neutral-criterion, outside its entries"},
		"declared":   {`"protocol/cem-1.0/stable/neutral-criterion/"`, 0, "test-read-scopes-check: ok"},
	} {
		root := writeRepository(t, map[string]string{
			"go.mod":                            "module example.test/m\n\ngo 1.27\n",
			recipe:                              "{}\n",
			"internal/tasks/t.go":               "package tasks\n",
			"cmd/corvint-cem-candidate/main.go": "package main\n\nfunc main() {}\n",
			"cmd/corvint-cem-candidate/next_action_test.go": test,
			".corvint/test-read-scopes.json":                `{"profile":"corvint-test-read-scopes/0","packages":{"cmd/corvint-cem-candidate":[` + c.entries + `]}}`,
		})
		var stdout, stderr bytes.Buffer
		code := run(root, &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
		if strings.Contains(output, "names internal/tasks") {
			t.Errorf("%s: a run joined onto a fixture root resolved from the repository root: %q", name, output)
		}
	}
}

// V1-2037: a declared package whose test runs go list -deps fails the check
// when a module package it transitively imports lies outside its scope, the
// #1288 shape (internal/gitnotes -> internal/cem/verify -> internal/cem/sim).
func TestGoListDependencyOutsideScopeFails_V1_2037(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	test := "package gitnotes\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n" +
		"func TestFetchesNothing(t *testing.T) {\n\tgoTool, _ := exec.LookPath(\"go\")\n" +
		"\t_, _ = exec.Command(goTool, \"list\", \"-deps\", \".\").Output()\n}\n"
	for name, c := range map[string]struct {
		entries string
		code    int
		want    string
	}{
		"transitive omitted": {`"go.mod","internal/cem/verify/"`, 1, "package internal/gitnotes: internal/gitnotes/gitnotes_test.go runs go list -deps, which loads internal/cem/sim, outside its entries"},
		"parent entry only":  {`"go.mod","internal/cem/sim/x.json","internal/cem/verify/"`, 1, "loads internal/cem/sim, outside"},
		"declared":           {`"go.mod","internal/cem/sim/","internal/cem/verify/"`, 0, "test-read-scopes-check: ok"},
	} {
		// A root with a space must not split go list's directory lines.
		for _, root := range []string{t.TempDir(), filepath.Join(t.TempDir(), "review work", "repo")} {
			root = writeRepositoryAt(t, root, map[string]string{
				"go.mod":                             "module example.test/m\n\ngo 1.27\n",
				"internal/cem/sim/s.go":              "package sim\n",
				"internal/cem/sim/x.json":            "{}\n",
				"internal/cem/verify/v.go":           "package verify\n\nimport _ \"example.test/m/internal/cem/sim\"\n",
				"internal/gitnotes/g.go":             "package gitnotes\n\nimport _ \"example.test/m/internal/cem/verify\"\n",
				"internal/gitnotes/gitnotes_test.go": test,
				".corvint/test-read-scopes.json":     `{"profile":"corvint-test-read-scopes/0","packages":{"internal/gitnotes":[` + c.entries + `]}}`,
			})
			var stdout, stderr bytes.Buffer
			code := run(root, &stdout, &stderr)
			output := stdout.String() + stderr.String()
			if code != c.code || !strings.Contains(output, c.want) {
				t.Errorf("%s under %q: code=%d want %d; output %q lacks %q", name, root, code, c.code, output, c.want)
			}
		}
	}
}

// V1-2952: a package whose tests launch a nested sandbox, recorded in
// .corvint/test-nested-sandboxes.json, fails the check when it is declared, the
// #1937 shape (internal/liveverify/mutate under the Landlock wrapper); the
// message names the package and the unbounded-readers units alternative.
func TestDeclaredNestedSandboxPackageFails_V1_2952(t *testing.T) {
	const mutate = "internal/liveverify/mutate"
	const sandboxes = `{"profile":"corvint-test-nested-sandboxes/0","packages":{"` + mutate + `":"bubblewrap (FPK-V0-142)"}}`
	for name, c := range map[string]struct {
		scopes, sandboxes string
		code              int
		want              string
	}{
		"declared":        {`{"` + mutate + `":[]}`, sandboxes, 1, "package internal/liveverify/mutate is declared in .corvint/test-read-scopes.json, but .corvint/test-nested-sandboxes.json records that its tests launch a nested sandbox (bubblewrap (FPK-V0-142)), which the confined CI shard refuses; remove its entry and add it to units of .corvint/unbounded-readers.json"},
		"undeclared":      {`{"internal/other":[]}`, sandboxes, 0, "test-read-scopes-check: ok"},
		"no record":       {`{"` + mutate + `":[]}`, "", 0, "test-read-scopes-check: ok"},
		"blank reason":    {`{}`, `{"profile":"corvint-test-nested-sandboxes/0","packages":{"` + mutate + `":" "}}`, 2, "want exactly"},
		"unclean package": {`{}`, `{"profile":"corvint-test-nested-sandboxes/0","packages":{"./x":"r"}}`, 2, "want exactly"},
		"unknown member":  {`{}`, `{"profile":"corvint-test-nested-sandboxes/0","packages":{},"extra":1}`, 2, "want exactly"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			mutate + "/m.go":                 "package mutate\n",
			mutate + "/m_test.go":            "package mutate\n",
			"internal/other/o.go":            "package other\n",
			"internal/other/o_test.go":       "package other\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":` + c.scopes + `}`,
		}
		if c.sandboxes != "" {
			files[sandboxesPath] = c.sandboxes
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
	}
}

// V1-3210: a declared package whose test builds repository source with go, the
// tools/compat-trial shape at d92b0a2a5 (procgroup.Spec{Argv: []string{goPath,
// "build", ...}} and "./fixtures/"+variant importing internal/archivepath),
// fails the check when a module package the build loads lies outside its
// scope, and passes once that directory is declared. A string slice that is
// no procgroup.Spec Argv is data (resolving its ./absent target would exit 2),
// and a recorded path keeps a build quiet.
func TestGoBuildDependencyOutsideScopeFails_V1_3210(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	test := "package main\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n\n\t\"example.test/m/internal/procgroup\"\n)\n\n" +
		"func TestBuilds(t *testing.T) {\n\tgoPath, _ := exec.LookPath(\"go\")\n\tvariant := \"a\"\n" +
		"\t_ = procgroup.Spec{Argv: []string{goPath, \"build\", \"-o\", \"./out\", \".\"}}\n" +
		"\t_ = procgroup.Spec{Argv: []string{goPath, \"build\", \"./fixtures/\" + variant}}\n" +
		"\t_ = []string{\"go\", \"test\", \"./absent\"}\n}\n"
	const head = `{"profile":"corvint-test-read-scope-literals/0","literals":`
	for name, c := range map[string]struct {
		entries, literals string
		code              int
		want, never       string
	}{
		"undeclared":         {`"go.mod","internal/hidden/","internal/procgroup/"`, "", 1, "package tools/trial: tools/trial/runner_test.go builds its own package with go, which reads its import closure, including internal/archivepath, outside its entries in .corvint/test-read-scopes.json; declare the directory there (AFP-V0-023)", "reads internal/hidden"},
		"fixture undeclared": {`"go.mod","internal/archivepath/","internal/procgroup/"`, "", 1, "which reads internal/hidden, outside", "reads internal/archivepath"},
		"declared":           {`"go.mod","internal/archivepath/","internal/hidden/","internal/procgroup/"`, "", 0, "test-read-scopes-check: ok", "builds repository source"},
		"recorded":           {`"go.mod","internal/hidden/","internal/procgroup/"`, head + `{"tools/trial":{"internal/archivepath":"a build the confined shard never runs"}}}`, 0, "test-read-scopes-check: ok", "which no test file of the package names"},
		"parent entry only":  {`"go.mod","internal/archivepath/x.json","internal/hidden/","internal/procgroup/"`, "", 1, "including internal/archivepath, outside", "reads internal/hidden"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"internal/procgroup/p.go":        "package procgroup\n\ntype Spec struct{ Argv []string }\n",
			"internal/archivepath/a.go":      "package archivepath\n",
			"internal/archivepath/x.json":    "{}\n",
			"internal/hidden/h.go":           "package hidden\n",
			"tools/trial/main.go":            "package main\n\nimport _ \"example.test/m/internal/archivepath\"\n\nfunc main() {}\n",
			"tools/trial/runner_test.go":     test,
			"tools/trial/fixtures/a/main.go": "package main\n\nimport _ \"example.test/m/internal/hidden\"\n\nfunc main() {}\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"tools/trial":[` + c.entries + `]}}`,
		}
		if c.literals != "" {
			files[literalsPath] = c.literals
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}

// V1-3210 review: `go test` and `go vet` also load the imports of the target's
// test files, and the separate value of a flag such as -tags is no target, so
// a flags-only `go build -tags x` still builds the package itself.
func TestGoTestDependencyAndFlagValues_V1_3210(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	test := "package main\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n" +
		"func TestBuilds(t *testing.T) {\n" +
		"\t_ = exec.Command(\"go\", \"build\", \"-tags\", \"feature\")\n" +
		"\t_ = exec.Command(\"go\", \"test\", \"-count\", \"1\", \"./fixture\")\n}\n"
	for name, c := range map[string]struct {
		entries     string
		code        int
		want, never string
	}{
		"test-only import undeclared": {`"go.mod","internal/built/"`, 1, "which reads internal/testonly, outside", "reads internal/built"},
		"flags-only build undeclared": {`"go.mod","internal/testonly/"`, 1, "including internal/built, outside", "reads internal/testonly"},
		"declared":                    {`"go.mod","internal/built/","internal/testonly/"`, 0, "test-read-scopes-check: ok", "builds repository source"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"internal/built/b.go":            "package built\n",
			"internal/testonly/o.go":         "package testonly\n",
			"tools/trial/main.go":            "package main\n\nimport _ \"example.test/m/internal/built\"\n\nfunc main() {}\n",
			"tools/trial/runner_test.go":     test,
			"tools/trial/fixture/f.go":       "package fixture\n",
			"tools/trial/fixture/f_test.go":  "package fixture\n\nimport _ \"example.test/m/internal/testonly\"\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"tools/trial":[` + c.entries + `]}}`,
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}

// AFP-V0-817 (V1-3326): a read-scope key naming a dependent nested module
// (AFP-V0-582) or a directory with no package unit is refused naming why no
// confined shard can enforce it; a root-module package key is accepted.
func TestUnsupportedReadScopeKeysNameTheirReason_V1_3326(t *testing.T) {
	for name, c := range map[string]struct {
		scopes string
		code   int
		want   string
	}{
		"root package":     {`{"internal/other":[]}`, 0, "test-read-scopes-check: ok"},
		"dependent module": {`{"internal/other":[],"tools/dep":[]}`, 2, `.corvint/test-read-scopes.json declares "tools/dep", the dependent nested module unit go:example.test/dep (AFP-V0-582), which has no files of its own and which the root module's go list ./... never lists, so no confined CI shard runs it under the AFP-V0-023 wrapper; remove the key`},
		"no package":       {`{"docs/notes":[],"internal/other":[]}`, 2, `.corvint/test-read-scopes.json declares "docs/notes", which holds no Go package unit of the root module, so no test process exists to confine; remove the key`},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"internal/other/o.go":            "package other\n",
			"internal/other/o_test.go":       "package other\n",
			"tools/dep/go.mod":               "module example.test/dep\n\ngo 1.27\n\nrequire example.test/m v0.0.0\n",
			"tools/dep/main.go":              "package main\n\nimport _ \"example.test/m/internal/other\"\n\nfunc main() {}\n",
			"docs/notes/readme.md":           "notes\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":` + c.scopes + `}`,
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
	}
}

// AFP-V0-981 (V1-3772): a declared package whose test stats a repository path
// joined from a parent-only literal and a value read from data fails the check,
// naming the file and line, until the package is declared an existence reader
// (AFP-V0-980). A stat of a temporary directory, or of a join of literals only,
// is no such check.
func TestStatOfDataDerivedPathFails_V1_3772(t *testing.T) {
	test := "package idx\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
		"func TestPaths(t *testing.T) {\n\tfor _, p := range []string{} {\n" +
		"\t\tif _, err := os.Stat(filepath.Join(\"" + up + strings.TrimSuffix(up, "/") + "\", p)); err != nil {\n\t\t\tt.Error(err)\n\t\t}\n\t}\n" +
		"\t_, _ = os.Lstat(filepath.Join(t.TempDir(), \"x\"))\n}\n"
	for name, c := range map[string]struct {
		existence string
		code      int
		want      string
	}{
		"undeclared": {"", 1, "package idx: idx/idx_test.go:11 stats a repository path read from data"},
		"declared":   {`{"profile":"corvint-existence-readers/0","entries":[{"package":"idx","manifests":["specs/INDEX.json"],"reason":"stats implementation paths"}]}`, 0, "test-read-scopes-check: ok"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"specs/INDEX.json":               "[]\n",
			"idx/idx.go":                     "package idx\n",
			"idx/idx_test.go":                test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"idx":["specs/"]}}`,
			// AFP-V0-3011 (2): an existence check of paths read from data keeps the tree.
			treesPath: `{"profile":"corvint-test-read-scope-trees/0","trees":{"idx":{"specs/":"idx/idx_test.go stats paths read from specs/INDEX.json"}}}`,
		}
		if c.existence != "" {
			files[".corvint/existence-readers.json"] = c.existence
		}
		root := writeRepository(t, files)
		var stdout, stderr bytes.Buffer
		code := run(root, &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || strings.Count(output, "stats a repository path") > 1 {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
	}
}

// AFP-V0-819: the checker builds a Go-only graph, which cannot observe the
// Playwright specs a declared Go-to-Playwright runtime edge names, so it must
// skip that edge rather than refuse it as holding no test file.
func TestCheckAcceptsCrossLanguageRuntimeEdge_AFP_V0_819(t *testing.T) {
	files := map[string]string{
		"go.mod":                      "module example.test/m\n\ngo 1.27\n",
		"server/server.go":            "package server\n\nfunc Handle() string { return \"ok\" }\n",
		"server/server_test.go":       "package server\n",
		"cmd/server/main.go":          "package main\n\nimport \"example.test/m/server\"\n\nfunc main() { println(server.Handle()) }\n",
		"e2e/login.spec.ts":           "import { test } from '@playwright/test';\ntest('login', async () => {});\n",
		".corvint/runtime-edges.json": `{"profile":"corvint-runtime-edges/0","edges":[{"tests":"e2e/","runs":"go:example.test/m/cmd/server","reason":"the Playwright specs drive the server"}]}`,
	}
	var stdout, stderr bytes.Buffer
	if code := run(writeRepository(t, files), &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d output %q", code, stdout.String()+stderr.String())
	}
}

// ASD-V0-895 (V1-3391): in a package whose tests locate the root, a literal on
// a line that ends with //corvint:fixture-path names no read, while the same
// path in an unmarked literal of that file is still refused.
func TestFixtureMarkedLiteralNamesNoRead_V1_3391(t *testing.T) {
	files := func(test string) map[string]string {
		return map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"docs/specs/a.md":                "# a\n",
			"p/p.go":                         "package p\n",
			"p/root_test.go":                 "package p\n\nvar top = \"" + strings.Repeat(up, 1) + "\"\n",
			"p/p_test.go":                    test + "var _ = top\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"p":[]}}`,
		}
	}
	marker := "//" + "corvint:fixture-path"
	for name, c := range map[string]struct {
		test string
		code int
	}{
		"marked":           {"package p\n\nvar fixture = \"docs/specs/a.md\" " + marker + "\n", 0},
		"marked multi":     {"package p\n\nvar fixture = []string{\n\t\"docs/specs\", " + marker + "\n\t\"docs/specs/a.md\", " + marker + "\n}\n", 0},
		"unmarked":         {"package p\n\nvar fixture = \"docs/specs/a.md\"\n", 1},
		"also unmarked":    {"package p\n\nvar fixture = \"docs/specs/a.md\" " + marker + "\n\nvar read = \"docs/specs/a.md\"\n", 1},
		"marker elsewhere": {"package p\n\n" + marker + "\nvar fixture = \"docs/specs/a.md\"\n", 1},
	} {
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files(c.test)), &stdout, &stderr)
		if code != c.code {
			t.Errorf("%s: code=%d want %d; stderr %q", name, code, c.code, stderr.String())
		}
		if c.code == 1 && !strings.Contains(stderr.String(), "names docs/specs/a.md") ||
			c.code == 1 && !strings.Contains(stderr.String(), "or end the line of a fixture-only literal with "+marker+" (ASD-V0-895)") {
			t.Errorf("%s: refusal %q lacks the path or the marker hint", name, stderr.String())
		}
	}
}

// V1-3658: a test that runs `go build .` of its own package reads the
// package's import closure under confinement, so the finding stays, but it
// names the own-package remedies (re-executing the test binary, or recording
// a build the confined shard never runs), and the recorded exemption keeps it
// quiet.
func TestOwnPackageBuildNamesRemedies_V1_3658(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	test := "package main\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n" +
		"func TestTree(t *testing.T) {\n\t_ = exec.Command(\"go\", \"build\", \"-o\", \"bin\", \".\")\n}\n"
	const head = `{"profile":"corvint-test-read-scope-literals/0","literals":`
	for name, c := range map[string]struct {
		literals    string
		code        int
		want, never string
	}{
		"undeclared": {"", 1, "builds its own package with go, which reads its import closure, including internal/dep, outside", "builds repository source with go"},
		"remedies":   {"", 1, "re-execute os.Args[0]", "builds repository source with go"},
		"recorded":   {head + `{"tools/trial":{"internal/dep":"the confined shard skips the tree build"}}}`, 0, "test-read-scopes-check: ok", "builds its own package"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"internal/dep/d.go":              "package dep\n",
			"tools/trial/main.go":            "package main\n\nimport _ \"example.test/m/internal/dep\"\n\nfunc main() {}\n",
			"tools/trial/tree_test.go":       test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"tools/trial":["go.mod"]}}`,
		}
		if c.literals != "" {
			files[literalsPath] = c.literals
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}

// TestASDV0982ParseFileAndGoListAreMemoizedPerRun pins ASD-V0-982: a test file
// is parsed once per name and content, an edited body is parsed afresh, and the
// next check run starts with empty memos.
func TestASDV0982ParseFileAndGoListAreMemoizedPerRun(t *testing.T) {
	parsedFiles.Clear()
	body := []byte("package p\n\nfunc f() {}\n")
	_, first, err := parseFile("p_test.go", body)
	if err != nil {
		t.Fatal(err)
	}
	if _, again, _ := parseFile("p_test.go", append([]byte(nil), body...)); again != first {
		t.Fatal("the same name and content were parsed twice")
	}
	if _, edited, _ := parseFile("p_test.go", []byte("package p\n\nfunc g() {}\n")); edited == first {
		t.Fatal("an edited body returned the earlier syntax tree")
	}
	listedDependencies.Store("k", &listing{})
	root := repository(t, "", "")
	if _, _, err := check(root); err != nil {
		t.Fatal(err)
	}
	if _, ok := listedDependencies.Load("k"); ok {
		t.Fatal("check kept the go list memo of an earlier run")
	}
	if _, ok := parsedFiles.Load(parsedKey{"p_test.go", string(body)}); ok {
		t.Fatal("check kept the parse memo of an earlier run")
	}
}

// ASD-V0-610, V1-4117 case 1: a package whose tests find the repository root
// by walking up with filepath.Dir until go.mod exists, or by climbing from a
// runtime.Caller path with nested Dir calls, reads its tokens from the root,
// as a parent-only literal makes it, so filepath.Join(root, "docs/...") is
// checked; the finding names the climb.
func TestRootClimbMakesTokensRootRelative_ASD_V0_610(t *testing.T) {
	walk := "package walk\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
		"func moduleRoot() string {\n\tdirectory, _ := os.Getwd()\n\tfor {\n" +
		"\t\tif _, err := os.Stat(filepath.Join(directory, \"go.mod\")); err == nil {\n\t\t\treturn directory\n\t\t}\n" +
		"\t\tdirectory = filepath.Dir(directory)\n\t}\n}\n\n" +
		"func TestRead(t *testing.T) {\n\t_, _ = os.ReadFile(filepath.Join(moduleRoot(), \"docs/fixture/spec.md\"))\n}\n"
	caller := "package caller\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"runtime\"\n\t\"testing\"\n)\n\n" +
		"func TestRead(t *testing.T) {\n\t_, file, _, _ := runtime.Caller(0)\n" +
		"\troot := filepath.Dir(filepath.Dir(filepath.Dir(file)))\n" +
		"\t_, _ = os.ReadFile(filepath.Join(root, \"docs/fixture/spec.md\"))\n}\n"
	// Two Dir calls from internal/shallow stop at internal/, not the root.
	shallow := strings.Replace(strings.ReplaceAll(caller, "caller", "shallow"), "filepath.Dir(filepath.Dir(filepath.Dir(file)))", "filepath.Dir(filepath.Dir(file))", 1)
	for name, c := range map[string]struct {
		pkg, test, entries string
		code               int
		want               string
	}{
		"walk undeclared":   {"internal/walk", walk, `"go.mod"`, 1, "package internal/walk: internal/walk/walk_test.go names docs/fixture/spec.md, outside its entries"},
		"walk named":        {"internal/walk", walk, `"go.mod"`, 1, "internal/walk/walk_test.go:11 walks up with Dir until go.mod exists, which locates the root"},
		"walk declared":     {"internal/walk", walk, `"docs/fixture/spec.md","go.mod"`, 0, "test-read-scopes-check: ok"},
		"caller undeclared": {"internal/caller", caller, `"go.mod"`, 1, "internal/caller/caller_test.go:12 climbs 2 directories from a runtime.Caller path, which locates the root"},
		"caller declared":   {"internal/caller", caller, `"docs/fixture/","go.mod"`, 0, "test-read-scopes-check: ok"},
		"caller short":      {"internal/shallow", shallow, `"go.mod"`, 0, "test-read-scopes-check: ok"},
	} {
		base := path.Base(c.pkg)
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"docs/fixture/spec.md":           "# spec\n",
			c.pkg + "/p.go":                  "package " + base + "\n",
			c.pkg + "/" + base + "_test.go":  c.test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"` + c.pkg + `":[` + c.entries + `]}}`,
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q", name, code, c.code, output, c.want)
		}
	}
}

// ASD-V0-611, V1-4117 case 2: a go build of "../../cmd/"+pkg inside a range
// over a []string of literal names loads only those commands, the
// internal/perfbudget shape, not every package under cmd/.
func TestRangeConcatenationNarrowsBuildTargets_ASD_V0_611(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	test := "package trial\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n" +
		"func TestBuilds(t *testing.T) {\n\tfor _, pkg := range []string{\"a\"} {\n" +
		"\t\t_ = exec.Command(\"go\", \"build\", \"-o\", \"bin\", \"" + up + up + "cmd/\"+pkg)\n\t}\n}\n"
	for name, c := range map[string]struct {
		entries     string
		code        int
		want, never string
	}{
		"named only": {`"cmd/a/","go.mod","internal/dep/"`, 0, "test-read-scopes-check: ok", "internal/other"},
		"undeclared": {`"cmd/a/","go.mod"`, 1, "builds repository source with go, which reads internal/dep, outside", "internal/other"},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"internal/dep/d.go":              "package dep\n",
			"internal/other/o.go":            "package other\n",
			"cmd/a/main.go":                  "package main\n\nimport _ \"example.test/m/internal/dep\"\n\nfunc main() {}\n",
			"cmd/b/main.go":                  "package main\n\nimport _ \"example.test/m/internal/other\"\n\nfunc main() {}\n",
			"tools/trial/t.go":               "package trial\n",
			"tools/trial/trial_test.go":      test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"tools/trial":[` + c.entries + `]}}`,
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}

// ASD-V0-612, V1-4117 case 3: a go command target that names no repository
// directory is a finding of its package, not an abort, so one run reports it
// for every package and still reports the other findings.
func TestUnresolvedGoTargetsAreAllReported_ASD_V0_612(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool unavailable")
	}
	build := func(pkg string) string {
		return "package " + pkg + "\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n" +
			"func TestBuilds(t *testing.T) {\n\t_ = exec.Command(\"go\", \"build\", \"./absent\")\n}\n"
	}
	files := map[string]string{
		"go.mod":               "module example.test/m\n\ngo 1.27\n",
		"internal/x/x.go":      "package x\n",
		"internal/x/x_test.go": build("x"),
		"internal/y/y.go":      "package y\n",
		"internal/y/y_test.go": build("y"),
		"internal/z/z.go":      "package z\n",
		"internal/z/z_test.go": "package z\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"func TestRead(t *testing.T) {\n\t_, _ = os.ReadFile(\"" + up + up + "docs/fixture/spec.md\")\n}\n",
		"docs/fixture/spec.md":           "# spec\n",
		".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"internal/x":["go.mod"],"internal/y":["go.mod"],"internal/z":["go.mod"]}}`,
	}
	var stdout, stderr bytes.Buffer
	code := run(writeRepository(t, files), &stdout, &stderr)
	output := stdout.String() + stderr.String()
	if code != 1 {
		t.Fatalf("code=%d want 1: %s", code, output)
	}
	for _, want := range []string{
		"package internal/x: internal/x/x_test.go runs a go command on ./absent, which names no repository directory; spell the target as a literal package path",
		"package internal/y: internal/y/y_test.go runs a go command on ./absent, which names no repository directory",
		"package internal/z: internal/z/z_test.go names docs/fixture/spec.md, outside",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output lacks %q:\n%s", want, output)
		}
	}
}

// ASD-V0-613, V1-4152: in a package whose tests locate the root, a path that
// is expected text, an argument of t.Errorf, the searched-for argument of
// strings.Contains, or an operand of ==, names no read; the same path passed
// to os.ReadFile, even inside an assertion, or in any other literal of the
// file is still refused.
func TestAssertionLiteralNamesNoRead_ASD_V0_613(t *testing.T) {
	files := func(test string) map[string]string {
		return map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"docs/specs/a.md":                "# a\n",
			"p/p.go":                         "package p\n",
			"p/root_test.go":                 "package p\n\nvar top = \"" + up + "\"\n",
			"p/p_test.go":                    test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"p":[]}}`,
		}
	}
	head := "package p\n\nimport (\n\t\"os\"\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestT(t *testing.T) {\n\tout := \"\"\n\t_ = os.Args\n\t_ = top\n"
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"errorf":       {"\tt.Errorf(\"want docs/specs/a.md, got %s\", out)\n\tt.Error(\"docs/specs/a.md\")\n", 0},
		"contains":     {"\tif !strings.Contains(out, \"docs/specs/a.md\") {\n\t\tt.Fail()\n\t}\n", 0},
		"bytes":        {"\t_ = strings.HasSuffix(out, string([]byte(\"docs/specs/a.md\")))\n", 0},
		"equal":        {"\tif out != \"docs/specs/a.md\" {\n\t\tt.Fail()\n\t}\n", 0},
		"read in call": {"\t_, err := os.ReadFile(\"docs/specs/a.md\")\n\tt.Log(err)\n", 1},
		"read inside":  {"\tt.Log(os.ReadFile(\"docs/specs/a.md\"))\n", 1},
		"first arg":    {"\t_ = strings.Contains(\"docs/specs/a.md\", out)\n", 1},
		"also read":    {"\tt.Errorf(\"docs/specs/a.md\")\n\t_, _ = os.ReadFile(\"docs/specs/a.md\")\n", 1},
	} {
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files(head+c.body+"}\n")), &stdout, &stderr)
		if code != c.code {
			t.Errorf("%s: code=%d want %d; stderr %q", name, code, c.code, stderr.String())
		}
	}
}

// AFP-V0-2541 (V1-4532): dropping a declared package whose tests then read
// outside it is reported here, naming the unbounded-readers record to edit,
// unless that record already lists the package or no commit declares it.
func TestDroppedDeclarationNamesTheRatchetEntry_AFP_V0_2541(t *testing.T) {
	const entries = `"protocol/cem-1.0/stable/tamper-matrix/","testdata/case.json"`
	const want = "package internal/cem/verify is declared in " + ".corvint/test-read-scopes.json at HEAD and not in the working tree"
	root := repository(t, entries, "")
	git := func(args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", root, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "user.name=t", "-c", "user.email=t@example.test", "-c", "commit.gpgsign=false"}, args...)...)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(state string, code int, want string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		got := run(root, &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if got != code || !strings.Contains(output, want) {
			t.Fatalf("%s: code=%d want %d; output %q lacks %q", state, got, code, output, want)
		}
		return output
	}
	dropped := `{"profile":"corvint-test-read-scopes/0","packages":{"fixtures/f":[]}}`
	write(".corvint/test-read-scopes.json", dropped)
	check("no commit", 0, "test-read-scopes-check: ok")
	write(".corvint/test-read-scopes.json", `{"profile":"corvint-test-read-scopes/0","packages":{"fixtures/f":[],"internal/cem/verify":[`+entries+`]}}`)
	git("add", "-A")
	git("commit", "-q", "-m", "declared")
	check("declared at HEAD", 0, "test-read-scopes-check: ok")
	write(".corvint/test-read-scopes.json", dropped)
	output := check("dropped", 1, want)
	for _, name := range []string{unboundedPath, `add "internal/cem/verify" to units`, "AFP-V0-2541"} {
		if !strings.Contains(output, name) {
			t.Errorf("the dropped-declaration report lacks %q: %s", name, output)
		}
	}
	write(unboundedPath, `{"profile":"corvint-unbounded-reader-set/0","units":["internal/cem/verify"],"reasons":{"internal/cem/verify":"reaches the root"}}`)
	check("recorded in the ratchet", 0, "test-read-scopes-check: ok")
	// A dropped package whose tests stay inside it is bounded, so nothing is reported.
	write(".corvint/test-read-scopes.json", `{"profile":"corvint-test-read-scopes/0","packages":{"internal/cem/verify":[`+entries+`]}}`)
	if output := check("bounded package dropped", 0, "test-read-scopes-check: ok"); strings.Contains(output, "fixtures/f is declared") {
		t.Fatalf("a bounded dropped package was reported: %s", output)
	}
}

// AFP-V0-3010 (V1-4993): a declared entry naming a whole top-level directory
// selects the package for every edit under that tree, so it fails unless
// .corvint/test-read-scope-trees.json records a reason that begins with the
// tracked file holding the read; the failure carries a fix: line. A narrowed
// entry needs no reason, a reason the declaration no longer uses is reported
// without failing, and a record outside the grammar exits 2.
func TestWholeTreeEntryNeedsAReason_AFP_V0_3010(t *testing.T) {
	const reason = `"pkg/p/p_test.go walks internal/ for every Go file"`
	record := func(trees string) string {
		return `{"profile":"corvint-test-read-scope-trees/0","trees":` + trees + `}`
	}
	for name, c := range map[string]struct {
		entries, trees string
		code           int
		want, absent   string
	}{
		"no record": {`"internal/"`, "", 1,
			"package pkg/p declares the whole top-level tree internal/ in .corvint/test-read-scopes.json, which selects its tests for every edit under internal/, and .corvint/test-read-scope-trees.json gives no reason for it (AFP-V0-3010)\nfix: narrow \"internal/\" to the paths", ""},
		"no reason for this tree": {`"docs/","internal/"`, record(`{"pkg/p":{"internal/":` + reason + `}}`), 1,
			"declares the whole top-level tree docs/", "tree internal/"},
		"reason names a tracked file": {`"internal/"`, record(`{"pkg/p":{"internal/":` + reason + `}}`), 0,
			"test-read-scopes-check: ok", "fix:"},
		"reason names no tracked file": {`"internal/"`, record(`{"pkg/p":{"internal/":"walks internal/"}}`), 1,
			`its reason in .corvint/test-read-scope-trees.json begins with "walks", which is no tracked file of the repository`, ""},
		"reason names a directory": {`"internal/"`, record(`{"pkg/p":{"internal/":"internal/other walks it"}}`), 1,
			`begins with "internal/other"`, ""},
		"narrowed entry": {`"internal/other/"`, "", 0, "test-read-scopes-check: ok", "whole top-level"},
		"stale reason": {`"internal/other/"`, record(`{"pkg/p":{"internal/":` + reason + `}}`), 0,
			"test-read-scopes-check: .corvint/test-read-scope-trees.json records a reason for pkg/p internal/, which .corvint/test-read-scopes.json no longer declares for that Go package; remove it (AFP-V0-3010)", ""},
		"blank reason":       {`"internal/"`, record(`{"pkg/p":{"internal/":" "}}`), 2, "want exactly", ""},
		"entry below a tree": {`"internal/"`, record(`{"pkg/p":{"internal/other/":` + reason + `}}`), 2, "want exactly", ""},
		"unknown member":     {`"internal/"`, `{"profile":"corvint-test-read-scope-trees/0","trees":{},"extra":1}`, 2, "want exactly", ""},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"pkg/p/p.go":                     "package p\n",
			"pkg/p/p_test.go":                "package p\n",
			"internal/other/o.go":            "package other\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"pkg/p":[` + c.entries + `]}}`,
		}
		if c.trees != "" {
			files[treesPath] = c.trees
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || c.absent != "" && strings.Contains(output, c.absent) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or holds %q", name, code, c.code, output, c.want, c.absent)
		}
	}
}

// V1-4451: a parent-only literal counts per test file, not per package, so
// lexer_difference_test.go holding a parent literal does not widen
// naming_test.go's fixture literals. A real root-relative read in the same
// file, a read in file B through a root helper in file A (direct or
// transitive), a helper in file B receiving a root from file A, and
// package-wide TestMain/Chdir root locators are still flagged.
func TestParentLiteralCountsPerFileNotPerPackage_V1_4451(t *testing.T) {
	parent := strings.TrimSuffix(up, "/")
	const lib = "internal/jslinecov/testdata/repo/lib.js"
	const naming = "package gateselect\n\nvar fixture = \"" + lib + "\"\n"
	lexer := "package gateselect\n\nimport \"testing\"\n\n" +
		"func TestLexer(t *testing.T) {\n\t_ = map[string][]string{\"" + parent + "\\\\fixture\": {\"" + parent + "\", \"fixture\"}}\n}\n"
	for name, c := range map[string]struct {
		tests       map[string]string
		code        int
		want, never string
	}{
		"repro sibling file holds parent literal": {
			tests: map[string]string{
				"internal/gateselect/lexer_difference_test.go": lexer,
				"internal/gateselect/naming_test.go":           naming,
			},
			code: 0, want: "test-read-scopes-check: ok", never: "naming_test.go",
		},
		"real root-relative read in same file": {
			tests: map[string]string{
				"internal/gateselect/lexer_difference_test.go": "package gateselect\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
					"func TestRead(t *testing.T) {\n\troot := filepath.Join(\"" + parent + "\", \"" + parent + "\")\n\t_, _ = os.ReadFile(filepath.Join(root, \"" + lib + "\"))\n}\n",
				"internal/gateselect/naming_test.go": naming,
			},
			code: 1, want: "internal/gateselect/lexer_difference_test.go names " + lib + ", outside its entries", never: "naming_test.go",
		},
		"read in file B through root helper in file A": {
			tests: map[string]string{
				"internal/gateselect/root_helper_test.go": "package gateselect\n\nimport \"path/filepath\"\n\nfunc repoRoot() string { return filepath.Join(\"" + parent + "\", \"" + parent + "\") }\n",
				"internal/gateselect/caller_test.go": "package gateselect\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
					"func TestCaller(t *testing.T) {\n\t_, _ = os.ReadFile(filepath.Join(repoRoot(), \"" + lib + "\"))\n}\n",
				"internal/gateselect/naming_test.go": naming,
			},
			code: 1, want: "internal/gateselect/caller_test.go names " + lib + ", outside its entries", never: "naming_test.go",
		},
		"read in file C through transitive helper chain": {
			tests: map[string]string{
				"internal/gateselect/a_test.go": "package gateselect\n\nimport \"path/filepath\"\n\nfunc rawRoot() string { return filepath.Join(\"" + parent + "\", \"" + parent + "\") }\n",
				"internal/gateselect/b_test.go": "package gateselect\n\nimport \"path/filepath\"\n\nfunc repoPath(rel string) string { return filepath.Join(rawRoot(), rel) }\n",
				"internal/gateselect/c_test.go": "package gateselect\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestC(t *testing.T) {\n\t_, _ = os.ReadFile(repoPath(\"" + lib + "\"))\n}\n",
			},
			code: 1, want: "internal/gateselect/c_test.go names " + lib + ", outside its entries",
		},
		"helper in file B receives root from file A": {
			tests: map[string]string{
				"internal/gateselect/a_test.go": "package gateselect\n\nimport (\n\t\"path/filepath\"\n\t\"testing\"\n)\n\nfunc TestA(t *testing.T) {\n\treadFrom(filepath.Join(\"" + parent + "\", \"" + parent + "\"))\n}\n",
				"internal/gateselect/b_test.go": "package gateselect\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n)\n\nfunc readFrom(root string) {\n\t_, _ = os.ReadFile(filepath.Join(root, \"" + lib + "\"))\n}\n",
			},
			code: 1, want: "internal/gateselect/b_test.go names " + lib + ", outside its entries",
		},
		"clean helper in file with parent literal does not widen unrelated caller": {
			tests: map[string]string{
				"internal/gateselect/a_test.go":      "package gateselect\n\nimport \"testing\"\n\nfunc cleanHelper(s string) string { return s }\n\nfunc TestOther(t *testing.T) { _ = \"" + parent + "\" }\n",
				"internal/gateselect/naming_test.go": "package gateselect\n\nimport \"testing\"\n\nfunc TestNaming(t *testing.T) { _ = cleanHelper(\"" + lib + "\") }\n",
			},
			code: 0, want: "test-read-scopes-check: ok", never: "naming_test.go",
		},
		"TestMain reaching root widens the package": {
			tests: map[string]string{
				"internal/gateselect/a_test.go":      "package gateselect\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\t_ = \"" + parent + "\"\n\tos.Exit(m.Run())\n}\n",
				"internal/gateselect/naming_test.go": naming,
			},
			code: 1, want: "internal/gateselect/naming_test.go names " + lib + ", outside its entries",
		},
		"Chdir widens the package": {
			tests: map[string]string{
				"internal/gateselect/a_test.go":      "package gateselect\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestChdir(t *testing.T) {\n\t_ = os.Chdir(\"" + parent + "\")\n}\n",
				"internal/gateselect/naming_test.go": naming,
			},
			code: 1, want: "internal/gateselect/naming_test.go names " + lib + ", outside its entries",
		},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			lib:                              "export const x = 1\n",
			"internal/gateselect/g.go":       "package gateselect\n",
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"internal/gateselect":[]}}`,
		}
		for file, body := range c.tests {
			files[file] = body
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || c.never != "" && strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}

// V1-5287: a string literal starting or ending on a line carrying
// //corvint:fixture-path is not root evidence even when it contains a ".."
// climb, so other literals in the file are not resolved from the repository
// root. Only the marked literal is exempt: an unmarked climb, a marker on
// another line, or a second unmarked climb in the same file still counts.
func TestFixtureMarkedParentClimbIsNoRootLocator_V1_5287(t *testing.T) {
	parent := strings.TrimSuffix(up, "/")
	marker := "//" + "corvint:fixture-path"
	for name, c := range map[string]struct {
		test        string
		code        int
		want, never string
	}{
		"marked single-line climb yields no finding": {
			test: "package p\n\nvar src = \"package x\\nvar _ = filepath.Join(\\\"" + parent + "\\\", \\\"a\\\")\\n\" " + marker + "\nvar other = \"docs/specs/a.md\"\n",
			code: 0, want: "test-read-scopes-check: ok",
		},
		"marked multiline raw climb yields no finding": {
			test: "package p\n\nvar src = `package x\nvar _ = filepath.Join(\"" + parent + "\", \"a\")\n` " + marker + "\nvar other = \"docs/specs/a.md\"\n",
			code: 0, want: "test-read-scopes-check: ok",
		},
		"unmarked climb still counts": {
			test: "package p\n\nvar src = `package x\nvar _ = filepath.Join(\"" + parent + "\", \"a\")\n`\nvar other = \"docs/specs/a.md\"\n",
			code: 1, want: "p/workflow_edit_oracle_test.go names docs/specs/a.md, outside its entries",
		},
		"marked climb does not exempt unmarked climb in same file": {
			test:  "package p\n\nvar src = \"" + parent + "\" " + marker + "\nvar realTop = \"" + parent + "\"\nvar other = \"docs/specs/a.md\"\n",
			code:  1,
			want:  "p/workflow_edit_oracle_test.go:4 holds \"" + parent + "\"",
			never: "p/workflow_edit_oracle_test.go:3",
		},
		"marker on another line does not exempt climb": {
			test: "package p\n\n" + marker + "\nvar src = \"" + parent + "\"\nvar other = \"docs/specs/a.md\"\n",
			code: 1, want: "p/workflow_edit_oracle_test.go names docs/specs/a.md, outside its entries",
		},
		"marked climb inside temp-root-only function keeps exemption": {
			test: "package p\n\nimport (\n\t\"os\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n" +
				"var realRoot = \"" + parent + "\"\n\n" +
				"func TestTemp(t *testing.T) {\n" +
				"\tdir := t.TempDir()\n" +
				"\t_ = \"package x\\nvar _ = \\\"" + parent + "\\\"\\n\" " + marker + "\n" +
				"\t_ = os.WriteFile(filepath.Join(dir, \"docs/specs/a.md\"), nil, 0o600)\n}\n",
			code: 0, want: "test-read-scopes-check: ok",
		},
	} {
		files := map[string]string{
			"go.mod":                         "module example.test/m\n\ngo 1.27\n",
			"docs/specs/a.md":                "# a\n",
			"p/p.go":                         "package p\n",
			"p/workflow_edit_oracle_test.go": c.test,
			".corvint/test-read-scopes.json": `{"profile":"corvint-test-read-scopes/0","packages":{"p":[]}}`,
		}
		var stdout, stderr bytes.Buffer
		code := run(writeRepository(t, files), &stdout, &stderr)
		output := stdout.String() + stderr.String()
		if code != c.code || !strings.Contains(output, c.want) || c.never != "" && strings.Contains(output, c.never) {
			t.Errorf("%s: code=%d want %d; output %q lacks %q or reports %q", name, code, c.code, output, c.want, c.never)
		}
	}
}
