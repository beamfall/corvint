//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const outsideModuleUnboundedTest = "test/copied/fixture_test.go"

// outsideModuleUnboundedRepository is outsideModuleRepository with a second Go
// test outside every module, whose environment variable may name any path.
func outsideModuleUnboundedRepository(t *testing.T, body string, files map[string]string) string {
	t.Helper()
	root, _ := outsideModuleRepository(t)
	all := map[string]string{
		outsideModuleUnboundedTest: "package copied\n\nimport (\n\t_ \"embed\"\n\t\"os\"\n\t\"testing\"\n)\n\n//go:embed replies.json\nvar replies []byte\n\nfunc TestCopied(t *testing.T) {\n\t" + body + "\n}\n",
		"test/copied/replies.json": "{}\n",
	}
	for name, content := range files {
		all[name] = content
	}
	writeInventoryFiles(t, root, all)
	commitAll(t, root, "fixture")
	return root
}

// STR-V0-8766 (V1-5801): a Go test outside every module that only its own
// unbounded read selects cannot be run by the go command, so it no longer
// makes a TypeScript change run everything; `corvint test` names it.
func TestSTRV08766UnboundedModulelessGoTestIsLeftOut(t *testing.T) {
	t.Setenv("GO111MODULE", "")
	t.Setenv("GOENV", filepath.Join(t.TempDir(), "env"))
	root := outsideModuleUnboundedRepository(t, `t.Log(os.Getenv("ADDRESS"), replies)`, nil)
	base := gitOutput(t, root, "rev-parse", "HEAD")
	writeInventoryFiles(t, root, map[string]string{"src/step.ts": "export const step = 2\n"})
	commitAll(t, root, "change")

	_, raw, stderr, code := runAffectedCLI(t, root, "--base", base)
	if code != 0 || !strings.Contains(string(raw), `"cause":{"unit":"go:test/copied"`) {
		t.Fatalf("control: the plan does not select the unbounded reader: %d %s %s", code, stderr, raw)
	}
	if !strings.Contains(string(raw), `"selectionVerdict":{"scope":"narrowed","unknown":[]`) {
		t.Fatalf("want a narrowed verdict: %s", raw)
	}
	stdout, stderr := outsideModuleDryRun(t, root, base)
	if strings.Contains(stdout, `"scope":"FULL"`) || strings.Contains(stdout, `"go","test"`) {
		t.Fatalf("plan is FULL or runs go test: %s", stdout)
	}
	if !strings.Contains(stderr, "corvint-test: EXCLUDED go:test/copied: Go files outside every module") {
		t.Fatalf("the excluded package is not named: %s", stderr)
	}
}

// STR-V0-8766: any path of the change that names the package, a declared Go
// run, a changed manifest and GOPATH mode each keep the full Go plan.
func TestSTRV08766ReachedModulelessGoTestStaysFull(t *testing.T) {
	unbounded := `t.Log(os.Getenv("ADDRESS"), replies)`
	for _, test := range []struct {
		name, mode, body string
		files, change    map[string]string
	}{
		{name: "its embedded file", body: unbounded, change: map[string]string{"test/copied/replies.json": "[]\n"}},
		{name: "its own source", body: unbounded, change: map[string]string{outsideModuleUnboundedTest: "package copied\n"}},
		{name: "a file below its directory", body: unbounded, change: map[string]string{"test/copied/data/new.json": "[]\n"}},
		{name: "a file its literal names", body: unbounded + "\n\t_, _ = os.ReadFile(\"../../src/step.ts\")", change: map[string]string{"src/step.ts": "export const step = 2\n"}},
		{name: "GOPATH mode", mode: "off", body: unbounded, change: map[string]string{"src/step.ts": "export const step = 2\n"}},
		{name: "a changed manifest", body: unbounded, change: map[string]string{"src/step.ts": "export const step = 2\n", "tools/go.mod": "module example.test/tools\n\ngo 1.27.0\n"}},
		{name: "a declared Go run", body: unbounded,
			files:  map[string]string{".corvint/test-commands.json": `{"profile": "corvint-test-commands/0", "go": {"flags": ["-count=1"]}, "languages": {}, "runners": {"vitest": ["npx", "vitest", "run"]}}`},
			change: map[string]string{"src/step.ts": "export const step = 2\n"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("GO111MODULE", test.mode)
			t.Setenv("GOENV", filepath.Join(t.TempDir(), "env"))
			root := outsideModuleUnboundedRepository(t, test.body, test.files)
			base := gitOutput(t, root, "rev-parse", "HEAD")
			writeInventoryFiles(t, root, test.change)
			commitAll(t, root, "change")
			stdout, stderr := outsideModuleDryRun(t, root, base)
			if !strings.Contains(stdout, `"scope":"FULL"`) || strings.Contains(stderr, "EXCLUDED go:test/copied:") {
				t.Fatalf("want the full Go plan with the package kept: %s %s", stdout, stderr)
			}
		})
	}
}
