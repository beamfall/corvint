//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
)

// outsideModuleRepository is the shape of V1-5800: a TypeScript repository
// with a Vitest runner and one Go test that belongs to no module.
func outsideModuleRepository(t *testing.T) (root, base string) {
	t.Helper()
	root = inventoryRepositoryAt(t, temporaryOutsideEveryModule(t), map[string]string{
		".corvint/test-commands.json": `{"profile": "corvint-test-commands/0", "languages": {}, "runners": {"vitest": ["npx", "vitest", "run"]}}`,
		"package.json":                `{"name": "web", "private": true, "devDependencies": {"vitest": "3.0.0"}, "scripts": {"test": "vitest run"}}`,
		"src/step.ts":                 "export const step = 1\n",
		"src/step.test.ts":            "import { expect, test } from 'vitest'\nimport { step } from './step'\ntest('step', () => { expect(step).toBe(1) })\n",
		"src/other.ts":                "export const other = 1\n",
		"src/other.test.ts":           "import { expect, test } from 'vitest'\nimport { other } from './other'\ntest('other', () => { expect(other).toBe(1) })\n",
		"test/sample-fixture/sample_fixture_test.go": "package fixture\n\nimport (\n\t_ \"embed\"\n\t\"testing\"\n\n\t\"example.test/cloud/internal/auth\"\n)\n\n//go:embed interactions.json\nvar interactions []byte\n\nfunc TestFixture(t *testing.T) { auth.Serve(t, interactions) }\n",
		"test/sample-fixture/interactions.json":      "{}\n",
	})
	return root, gitOutput(t, root, "rev-parse", "HEAD")
}

// temporaryOutsideEveryModule returns an empty folder with no go.mod or go.work above it. Such a
// file governs every fixture below it, so none would be outside every module. The usual
// temporary folder can lie inside a checkout; then the folder is made below /tmp.
func temporaryOutsideEveryModule(t *testing.T) string {
	t.Helper()
	governing := func(directory string) string {
		for current := directory; ; current = filepath.Dir(current) {
			for _, name := range []string{"go.mod", "go.work"} {
				if _, err := os.Lstat(filepath.Join(current, name)); err == nil {
					return filepath.Join(current, name)
				}
			}
			if current == filepath.Dir(current) {
				return ""
			}
		}
	}
	directory := t.TempDir()
	if governing(directory) == "" {
		return directory
	}
	own, err := os.MkdirTemp("/tmp", "corvint-outside-module-") // fixed-tmp: the usual temporary folder can lie inside a checkout
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(own) })
	if directory = filepath.Join(own, "root"); governing(own) != "" {
		t.Fatalf("%s is above both temporary folders; set TMPDIR outside every module", governing(own))
	}
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	return directory
}

func outsideModuleDryRun(t *testing.T, root, base string) (string, string) {
	t.Helper()
	code, stdout, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--full")
	if code != 0 && code != 3 {
		t.Fatalf("exit %d %s %s", code, stdout, stderr)
	}
	return stdout, stderr
}

// AFP-V0-901 (V1-5800): a TypeScript change beside a Go file outside every
// module plans no Go command and is not FULL; the Go package it leaves out is
// named with its reason.
func TestAFPV0901ForeignChangeLeavesAModulelessGoTestOut(t *testing.T) {
	t.Setenv("GO111MODULE", "")
	t.Setenv("GOENV", filepath.Join(t.TempDir(), "env"))
	root, base := outsideModuleRepository(t)
	writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
	commitAll(t, root, "change")

	_, raw, stderr, code := runAffectedCLI(t, root, "--base", base)
	if code != 0 {
		t.Fatalf("affected exit %d %s", code, stderr)
	}
	if !strings.Contains(string(raw), `"selectionVerdict":{"scope":"narrowed","unknown":[]`) || !strings.Contains(string(raw), `"frontierSites":{"go:module-path-unresolved":1}`) ||
		!strings.Contains(string(raw), `"go":{"packages":[],"state":"EMPTY_SELECTION"}`) {
		t.Fatalf("want a narrowed plan that still counts the gap site: %s", raw)
	}
	stdout, stderr := outsideModuleDryRun(t, root, base)
	if strings.Contains(stdout, `"scope":"FULL"`) || strings.Contains(stdout, `"go","test"`) {
		t.Fatalf("plan is FULL or runs go test: %s", stdout)
	}
	if !strings.Contains(stderr, "corvint-test: EXCLUDED go:test/sample-fixture: Go files outside every module (AFP-V0-901)") {
		t.Fatalf("the excluded package is not named: %s", stderr)
	}
}

// AFP-V0-901: a plan that reaches the package, a change that removes the root
// go.mod, and GOPATH mode each keep the package in the full Go plan.
func TestAFPV0901ReachedModulelessGoTestStaysFull(t *testing.T) {
	for _, test := range []struct {
		name   string
		mode   string
		goenv  string
		change func(t *testing.T, root string) (base string)
	}{
		{name: "changed", change: func(t *testing.T, root string) string {
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, map[string]string{"test/sample-fixture/interactions.json": "[]\n"})
			return base
		}},
		{name: "go.mod removed", change: func(t *testing.T, root string) string {
			writeInventoryFiles(t, root, map[string]string{"go.mod": "module example.test/web\n\ngo 1.27.0\n"})
			commitAll(t, root, "module")
			base := gitOutput(t, root, "rev-parse", "HEAD")
			if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
				t.Fatal(err)
			}
			return base
		}},
		{name: "GOPATH mode in Go's own configuration file", goenv: "GO111MODULE=off\n", change: func(t *testing.T, root string) string {
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
			return base
		}},
		{name: "GOPATH mode", mode: "off", change: func(t *testing.T, root string) string {
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
			return base
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GO111MODULE", test.mode)
			t.Setenv("GOENV", filepath.Join(t.TempDir(), "env"))
			if err := os.WriteFile(os.Getenv("GOENV"), []byte(test.goenv), 0o600); err != nil {
				t.Fatal(err)
			}
			root, _ := outsideModuleRepository(t)
			base := test.change(t, root)
			commitAll(t, root, "change")
			stdout, stderr := outsideModuleDryRun(t, root, base)
			if !strings.Contains(stdout, "the root module path cannot be read") || strings.Contains(stderr, "outside every module") {
				t.Fatalf("want the full Go fallback: %s %s", stdout, stderr)
			}
		})
	}
}

// AFP-V0-901: module mode is what the go command says it is, by environment,
// declared environment and Go's own configuration file, in that precedence;
// anything but on or unset, and no answer at all, is no proof of it.
func TestAFPV0901ModuleModeIsTheGoCommandsAnswer(t *testing.T) {
	for _, test := range []struct {
		name, environment, file string
		declared                []string
		path                    string
		want                    bool
	}{
		{name: "unset", want: true},
		{name: "on", environment: "on", want: true},
		{name: "off", environment: "off"},
		{name: "auto", environment: "auto"},
		{name: "configuration file", file: "GO111MODULE=off\n"},
		{name: "declared over the configuration file", file: "GO111MODULE=off\n", declared: []string{"GO111MODULE=on"}, want: true},
		{name: "declared off", declared: []string{"GO111MODULE=off"}},
		{name: "no go command", path: "/nonexistent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			configuration := filepath.Join(t.TempDir(), "env")
			if err := os.WriteFile(configuration, []byte(test.file), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOENV", configuration)
			t.Setenv("GO111MODULE", test.environment)
			if test.path != "" {
				t.Setenv("PATH", test.path)
			}
			if got := sessiontest.GoModuleMode(t.TempDir(), test.declared); got != test.want {
				t.Fatalf("module mode proven = %v, want %v", got, test.want)
			}
		})
	}
}

// AFP-V0-901: a go.mod above the repository makes its Go files packages the go
// command lists, so the full Go plan stays and none is excluded.
func TestAFPV0901ManifestAboveTheRepositoryStaysFull(t *testing.T) {
	t.Setenv("GO111MODULE", "")
	t.Setenv("GOENV", filepath.Join(t.TempDir(), "env"))
	root, base := outsideModuleRepository(t)
	writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
	commitAll(t, root, "change")
	if stdout, _ := outsideModuleDryRun(t, root, base); strings.Contains(stdout, "the root module path cannot be read") {
		t.Fatalf("the control is already full: %s", stdout)
	}
	manifest := filepath.Join(filepath.Dir(root), "go.mod")
	if _, err := os.Lstat(manifest); err == nil {
		t.Fatalf("%s exists", manifest)
	}
	if err := os.WriteFile(manifest, []byte("module example.test/parent\n\ngo 1.27.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(manifest) })
	stdout, stderr := outsideModuleDryRun(t, root, base)
	if !strings.Contains(stdout, "the root module path cannot be read") || strings.Contains(stderr, "outside every module") {
		t.Fatalf("want the full Go fallback: %s %s", stdout, stderr)
	}
}
