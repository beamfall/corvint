//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// outsideModuleRepository is the shape of V1-5800: a TypeScript repository
// with a Vitest runner and one Go test that belongs to no module.
func outsideModuleRepository(t *testing.T) (root, base string) {
	t.Helper()
	root = inventoryRepository(t, map[string]string{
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
		{name: "GOPATH mode", mode: "off", change: func(t *testing.T, root string) string {
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
			return base
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GO111MODULE", test.mode)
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
