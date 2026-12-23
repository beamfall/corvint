// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/agenthook"
	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// agentMachine points HOME and the cache at temporary directories, runs the planner from this
// test binary and gives the hooks time for a loaded host. It returns the cache directory.
func agentMachine(t *testing.T) string {
	t.Helper()
	goCache, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cache := filepath.Join(home, "cache")
	t.Setenv("GOCACHE", strings.TrimSpace(string(goCache)))
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LocalAppData", cache)
	for _, name := range []string{"CORVINT_HOOKS", "CORVINT_SELECTION", "CODEX_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	setAgentPlanner(t, func(ctx context.Context, args ...string) *exec.Cmd {
		helper := candidateCommand(args...)
		command := exec.CommandContext(ctx, helper.Path, helper.Args[1:]...)
		command.Env = helper.Env
		return command
	})
	budget := agentBudget
	t.Cleanup(func() { agentBudget = budget })
	agentBudget = func(agenthook.Kind) time.Duration { return 2 * time.Minute }
	cache, err = os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return cache
}

func setAgentPlanner(t *testing.T, planner func(context.Context, ...string) *exec.Cmd) {
	t.Helper()
	previous := agentPlanner
	t.Cleanup(func() { agentPlanner = previous })
	agentPlanner = func(ctx context.Context, args ...string) (*exec.Cmd, error) { return planner(ctx, args...), nil }
}

// agentRun runs `corvint ARGS` in this process.
func agentRun(stdin io.Reader, args ...string) (stdout, stderr string, code int) {
	var output, problems bytes.Buffer
	code = runContext(context.Background(), args, stdin, &output, &problems)
	return output.String(), problems.String(), code
}

// agentHook runs one Claude Code event in root and returns the text the host shows.
func agentHook(t *testing.T, root, event, extra string) string {
	t.Helper()
	directory, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"session_id":"s","cwd":` + string(directory) + `,"hook_event_name":"` + event + `"` + extra + `}`
	return agentReply(t, strings.NewReader(payload), event)
}

func agentReply(t *testing.T, stdin io.Reader, event string) string {
	t.Helper()
	stdout, stderr, code := agentRun(stdin, "agent", "hook", event, "--host", "claude-code")
	if code != 0 || stderr != "" {
		t.Fatalf("%s: exit %d, stderr %q", event, code, stderr)
	}
	if !strings.HasPrefix(stdout, "{") {
		return stdout
	}
	var reply struct {
		Decision, Reason, SystemMessage string
	}
	if err := json.Unmarshal([]byte(stdout), &reply); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	return reply.Reason + reply.SystemMessage
}

const agentStartup = `,"source":"startup"`

func agentWrite(t *testing.T, root, name, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func agentAppend(t *testing.T, root, name, content string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	agentWrite(t, root, name, string(data)+content)
}

// agentGoRepository has package a, package b that imports it, and package c alone.
func agentGoRepository(t *testing.T) string {
	t.Helper()
	root := cliRepository(t)
	agentWrite(t, root, "go.mod", "module example.test/agent\n\ngo 1.27.0\n")
	agentWrite(t, root, "a/a.go", "package a\n\nfunc A() int { return 1 }\n")
	agentWrite(t, root, "b/b.go", "package b\n\nimport \"example.test/agent/a\"\n\nfunc B() int { return a.A() }\n")
	agentWrite(t, root, "c/c.go", "package c\n\nfunc C() int { return 1 }\n")
	for _, name := range []string{"a", "b", "c"} {
		agentWrite(t, root, name+"/"+name+"_test.go", fmt.Sprintf("package %s\n\nimport \"testing\"\n\nfunc Test%s(t *testing.T) { _ = %s() }\n", name, strings.ToUpper(name), strings.ToUpper(name)))
	}
	commitAll(t, root, "packages")
	return root
}

// reportedTests are the selected tests a report lists.
func reportedTests(report string) []string {
	var tests []string
	for _, line := range strings.Split(report, "\n")[1:] {
		name, listed := strings.CutPrefix(line, "- ")
		if !listed {
			break
		}
		for _, mark := range []string{" (no receipt)", " (no receipt counts)", " (not run by corvint test)"} {
			name = strings.TrimSuffix(name, mark)
		}
		tests = append(tests, name)
	}
	slices.Sort(tests)
	return tests
}

// TestAGTV1013ReportMatchesAffected compares the end-of-turn report with what `corvint affected`
// answers for the same change, over languages, kinds of change and a commit inside the session.
func TestAGTV1013ReportMatchesAffected(t *testing.T) {
	changes := []struct {
		name   string
		change func(t *testing.T, root string)
	}{
		{"core package", func(t *testing.T, root string) { agentAppend(t, root, "core/core.go", "\n// x\n") }},
		{"leaf package", func(t *testing.T, root string) { agentAppend(t, root, "leaf/leaf.go", "\n// x\n") }},
		{"test only", func(t *testing.T, root string) { agentAppend(t, root, "solo/solo_test.go", "\n// x\n") }},
		{"python", func(t *testing.T, root string) { agentAppend(t, root, "src/core.py", "\n# x\n") }},
		{"ruby", func(t *testing.T, root string) { agentAppend(t, root, "lib/mid.rb", "\n# x\n") }},
		{"two languages", func(t *testing.T, root string) {
			agentAppend(t, root, "mid/mid.go", "\n// x\n")
			agentAppend(t, root, "src/solo.py", "\n# x\n")
		}},
		{"new file", func(t *testing.T, root string) { agentWrite(t, root, "solo/extra.go", "package solo\n") }},
		{"deleted file", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "solo", "solo_test.go")); err != nil {
				t.Fatal(err)
			}
		}},
		{"committed and dirty", func(t *testing.T, root string) {
			agentAppend(t, root, "solo/solo.go", "\n// x\n")
			commitAll(t, root, "during the session")
			agentAppend(t, root, "leaf/leaf.go", "\n// x\n")
		}},
		{"unowned file", func(t *testing.T, root string) { agentWrite(t, root, "notes.unknown", "x\n") }},
		{"module file", func(t *testing.T, root string) { agentAppend(t, root, "go.mod", "\n// x\n") }},
	}
	narrowed := 0
	for _, test := range changes {
		t.Run(test.name, func(t *testing.T) {
			agentMachine(t)
			root := affectedFixtureRepository(t)
			start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
			agentHook(t, root, "SessionStart", agentStartup)
			test.change(t, root)
			report := agentHook(t, root, "Stop", "")

			_, encoded, stderr, code := runAffectedCLI(t, root, "--base", start)
			if code != 0 {
				t.Fatalf("affected: exit %d: %s", code, stderr)
			}
			var plan struct {
				Selected []struct {
					Unit string `json:"unitId"`
					Test string `json:"test"`
				} `json:"selectedFlat"`
				Verdict struct{ Scope, Reason string } `json:"selectionVerdict"`
			}
			if err := json.Unmarshal(encoded, &plan); err != nil {
				t.Fatal(err)
			}
			if plan.Verdict.Scope == "FULL" || plan.Verdict.Scope == "full" {
				if !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: "+plan.Verdict.Reason) {
					t.Errorf("affected answers full for %s, the report is %q", plan.Verdict.Reason, report)
				}
				return
			}
			narrowed++
			want, seen := []string{}, map[string]bool{}
			for _, selected := range plan.Selected {
				if !seen[selected.Unit] {
					seen[selected.Unit] = true
					want = append(want, selected.Test)
				}
			}
			slices.Sort(want)
			if got := reportedTests(report); !slices.Equal(got, want) {
				t.Errorf("reported %v, affected selects %v\n%s", got, want, report)
			}
			if !strings.HasSuffix(report, "run: corvint test --base "+start) {
				t.Errorf("report %q", report)
			}
		})
	}
	if narrowed < 3 {
		t.Errorf("%d of the changes compared a narrowed selection, want at least 3", narrowed)
	}
}

// TestAGTV1013ShellEditIsReported changes a file without any edit event.
func TestAGTV1013ShellEditIsReported(t *testing.T) {
	agentMachine(t)
	root := agentGoRepository(t)
	agentHook(t, root, "SessionStart", agentStartup)
	if report := agentHook(t, root, "Stop", ""); report != "" {
		t.Errorf("no change, report %q", report)
	}
	agentAppend(t, root, "c/c.go", "\n// x\n")
	report := agentHook(t, root, "Stop", "")
	if tests := reportedTests(report); len(tests) != 1 || !strings.Contains(tests[0], "example.test/agent/c") {
		t.Errorf("report %q", report)
	}
	if again := agentHook(t, root, "Stop", ""); again != "" {
		t.Errorf("the same tree is reported again: %q", again)
	}
	if active := agentHook(t, root, "Stop", `,"stop_hook_active":true`); active != "" {
		t.Errorf("stop_hook_active: %q", active)
	}
	agentAppend(t, root, "c/c.go", "\n// y\n")
	if next := agentHook(t, root, "Stop", ""); next == "" {
		t.Error("a new tree is not reported")
	}
}

// TestAGTV1013IgnoredEditIsUnknown records an edit Git does not show.
func TestAGTV1013IgnoredEditIsUnknown(t *testing.T) {
	agentMachine(t)
	root := agentGoRepository(t)
	agentWrite(t, root, ".gitignore", "local.txt\n")
	commitAll(t, root, "ignore")
	agentHook(t, root, "SessionStart", agentStartup)
	agentWrite(t, root, "local.txt", "x\n")
	if output := agentHook(t, root, "PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":"local.txt","content":"x"}`); output != "" {
		t.Errorf("after an edit: %q", output)
	}
	if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: recorded-path-outside-diff") {
		t.Errorf("report %q", report)
	}
}

// TestAGTV1014ReceiptFlag runs the reported command and reads its receipt back.
func TestAGTV1014ReceiptFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("corvint test runs through POSIX tools")
	}
	agentMachine(t)
	root := agentGoRepository(t)
	start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	agentHook(t, root, "SessionStart", agentStartup)
	agentAppend(t, root, "a/a.go", "\n// x\n")
	report := agentHook(t, root, "Stop", "")
	if !strings.Contains(report, "example.test/agent/a (no receipt)") || !strings.Contains(report, "no receipt for this tree:\n- a/a.go") {
		t.Errorf("before the run: %q", report)
	}
	pending := agentHook(t, root, "SessionStart", `,"source":"compact"`)
	if !strings.Contains(pending, "pending, no receipt for this tree\n") || !slices.Equal(reportedTests(pending), reportedTests(report)) {
		t.Errorf("after compaction: %q, the report was %q", pending, report)
	}
	run := candidateCommand("--root", root, "test", "--base", start)
	run.Dir = root
	if result := execute(t, run); result.exit != 0 {
		t.Fatalf("corvint test: exit %d\n%s\n%s", result.exit, result.stdout, result.stderr)
	}
	if pending = agentHook(t, root, "SessionStart", `,"source":"compact"`); pending != "" {
		t.Errorf("every test has a receipt, printed %q", pending)
	}
	// The files Corvint itself writes are ignored too. They do not count.
	agentWrite(t, root, ".corvint/.gitignore", "*\n")
	agentWrite(t, root, ".corvint/index/planted", "x")
	if pending = agentHook(t, root, "SessionStart", `,"source":"compact"`); pending != "" {
		t.Errorf("Corvint's own files dropped the receipt, printed %q", pending)
	}
	// The run passed and left a receipt, so the text gives the reason it does not count and does
	// not offer another run as the remedy.
	const reason = "no receipt counts for this tree: the working tree has files no receipt covers: a submodule, a nested repository or hidden index entries (reason: receipts-not-accountable)"
	const remedy = "\na passing run of the tests does not clear this\nrun: corvint test --base "
	unproven := func(name string) {
		t.Helper()
		pending := agentHook(t, root, "SessionStart", `,"source":"compact"`)
		if !strings.Contains(pending, "pending, "+reason+"\n") || !strings.Contains(pending, remedy) || strings.Contains(pending, "no receipt for this tree") {
			t.Errorf("%s: printed %q", name, pending)
		}
	}
	// An ignored file does not stop the receipt from counting.
	exclude := filepath.Join(root, ".git", "info", "exclude")
	agentWrite(t, root, ".git/info/exclude", "local.env\nnested/\n")
	agentWrite(t, root, "a/local.env", "x")
	agentWrite(t, root, ".corvint/local.env", "x")
	if pending = agentHook(t, root, "SessionStart", `,"source":"compact"`); pending != "" {
		t.Errorf("an ignored file dropped the receipt, printed %q", pending)
	}
	// Every other file Git does not vouch for does, also beside an ignored file.
	affectedGit(t, root, "init", "-q", "nested")
	agentWrite(t, root, "nested/n.txt", "x")
	unproven("an ignored nested repository")
	if err := errors.Join(os.RemoveAll(filepath.Join(root, "nested")), os.Remove(filepath.Join(root, "a", "local.env")),
		os.Remove(filepath.Join(root, ".corvint", "local.env")), os.Remove(exclude)); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"assume-unchanged", "skip-worktree"} {
		affectedGit(t, root, "update-index", "--"+flag, "c/c.go")
		unproven(flag)
		affectedGit(t, root, "update-index", "--no-"+flag, "c/c.go")
	}
	if pending = agentHook(t, root, "SessionStart", `,"source":"compact"`); pending != "" {
		t.Errorf("the tree is the tested one again, printed %q", pending)
	}
	agentAppend(t, root, "a/a.go", "\n// y\n")
	if report = agentHook(t, root, "Stop", ""); !strings.Contains(report, "example.test/agent/a (no receipt)") {
		t.Errorf("a receipt of another tree counted: %q", report)
	}
	affectedGit(t, root, "update-index", "--skip-worktree", "c/c.go")
	agentAppend(t, root, "a/a.go", "\n// z\n")
	report = agentHook(t, root, "Stop", "")
	if !strings.Contains(report, "example.test/agent/a (no receipt counts)\n") || !strings.Contains(report, reason+":\n- a/a.go"+remedy) || strings.Contains(report, "no receipt for this tree") {
		t.Errorf("end of turn with a hidden index entry: %q", report)
	}
}

// TestAGTV1014IgnoredFiles ends a turn in a repository with node_modules after a passing run of
// the selected tests. The receipt counts and the turn ends, and the report says that ignored files
// were not checked, which is all it says of the one that changed after the run (V1-5840).
func TestAGTV1014IgnoredFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("corvint test runs through POSIX tools")
	}
	const checked = "every selected test has a passing receipt for this tree\nGit-ignored files were not checked for changes since the run\n"
	const refused = "no receipt counts for this tree: "
	tests := []struct {
		name string
		// change runs after the passing run and before the end of the turn.
		change func(t *testing.T, root string)
		// reason is the code when the receipt no longer counts.
		reason string
	}{
		{"unchanged", func(*testing.T, string) {}, ""},
		{"an ignored file changed after the run", func(t *testing.T, root string) {
			agentWrite(t, root, "node_modules/dep/index.js", "changed\n")
		}, ""},
		{"every ignored file removed after the run", func(t *testing.T, root string) {
			if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
				t.Fatal(err)
			}
		}, ""},
		{"a new ignored file beside Corvint's own", func(t *testing.T, root string) {
			agentWrite(t, root, ".corvint/local.env", "x")
		}, ""},
		{"a submodule", func(t *testing.T, root string) {
			affectedGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))+",sub")
		}, agenthook.ReasonReceiptsNotAccountable},
		{"a nested repository", func(t *testing.T, root string) {
			affectedGit(t, root, "init", "-q", "nested")
			agentWrite(t, root, "nested/n.txt", "x")
		}, agenthook.ReasonReceiptsNotAccountable},
		{"an ignored nested repository", func(t *testing.T, root string) {
			affectedGit(t, root, "init", "-q", "clone.tmp")
			agentWrite(t, root, "clone.tmp/x", "x")
		}, agenthook.ReasonReceiptsNotAccountable},
		{"assume-unchanged", func(t *testing.T, root string) {
			affectedGit(t, root, "update-index", "--assume-unchanged", "c/c.go")
		}, agenthook.ReasonReceiptsNotAccountable},
		{"skip-worktree", func(t *testing.T, root string) {
			affectedGit(t, root, "update-index", "--skip-worktree", "c/c.go")
		}, agenthook.ReasonReceiptsNotAccountable},
		{"a recorded edit of an ignored file", func(t *testing.T, root string) {
			agentHook(t, root, "PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":"node_modules/dep/index.js","content":"x"}`)
		}, agenthook.ReasonPathOutsideDiff},
		{"a recorded edit of an ignored file that is gone again", func(t *testing.T, root string) {
			agentWrite(t, root, "local.env", "x")
			agentHook(t, root, "PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":"local.env","content":"x"}`)
			if err := os.Remove(filepath.Join(root, "local.env")); err != nil {
				t.Fatal(err)
			}
		}, agenthook.ReasonPathOutsideDiff},
		{"an edit that could not be recorded", func(t *testing.T, root string) {
			agentHook(t, root, "PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":"`+strings.Repeat("x", 1<<16)+`","content":"x"}`)
		}, agenthook.ReasonPathsIncomplete},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agentMachine(t)
			root := agentGoRepository(t)
			agentWrite(t, root, ".gitignore", "node_modules/\n*.tmp/\nlocal.env\n")
			commitAll(t, root, "ignore")
			agentWrite(t, root, "node_modules/dep/index.js", "x\n")
			start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
			agentHook(t, root, "SessionStart", agentStartup)
			// A test reaches the edit, so the package is not only built.
			agentWrite(t, root, "b/b.go", "package b\n\nimport \"example.test/agent/a\"\n\nfunc B() int { return a.A() + 1 }\n")
			run := candidateCommand("--root", root, "test", "--base", start)
			run.Dir = root
			if result := execute(t, run); result.exit != 0 {
				t.Fatalf("corvint test: exit %d\n%s\n%s", result.exit, result.stdout, result.stderr)
			}
			test.change(t, root)
			stdout, _, _ := agentRun(strings.NewReader(`{"session_id":"s","cwd":`+strconv.Quote(root)+`,"hook_event_name":"Stop"}`), "agent", "hook", "Stop", "--host", "claude-code")
			blocked := strings.HasPrefix(stdout, `{"decision":"block"`)
			if test.reason == "" {
				if blocked || !strings.HasPrefix(stdout, `{"systemMessage":"corvint: 1 test selected`) || !strings.Contains(stdout, strings.ReplaceAll(checked, "\n", `\n`)) {
					t.Errorf("reply %s", stdout)
				}
				return
			}
			if !blocked || !strings.Contains(stdout, refused) || !strings.Contains(stdout, "(reason: "+test.reason+")") || strings.Contains(stdout, "passing receipt") {
				t.Errorf("reply %s", stdout)
			}
		})
	}
}

// TestAGTV1013UnitsNotRunHoldTheTurn runs the selected tests of a change that also selects tests
// corvint test does not run, or runs under the name of their language (V1-5840).
func TestAGTV1013UnitsNotRunHoldTheTurn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("corvint test runs through POSIX tools")
	}
	const passed = "every selected test has a passing receipt for this tree"
	const makefile = "check:\n\tgo run ./tool\n"
	const workflow = "on: push\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go run ./tool\n"
	declared := func(typescript string) string {
		return `{"profile":"corvint-test-commands/0","go":{"env":{},"flags":[]},"languages":{"typescript":` + typescript + `}}` + "\n"
	}
	web := func(typescript string) map[string]string {
		return map[string]string{
			"web/w.ts":                    "export const w = 1;\n",
			"web/w.test.ts":               "import { test } from \"vitest\";\nimport { w } from \"./w\";\ntest(\"w\", () => { if (w !== 1) throw new Error(); });\n",
			"web/package.json":            `{"name":"web","devDependencies":{"vitest":"1.0.0"}}` + "\n",
			"script/ts.sh":                "test ! -e local.env\n",
			".gitignore":                  "local.env\n",
			".corvint/test-commands.json": declared(typescript),
		}
	}
	tests := []struct {
		name  string
		files map[string]string
		// fails plants an ignored file and runs the tests again, which then fail.
		fails bool
		block bool
		want  []string
	}{
		{"make target and CI job", map[string]string{
			"tool/main.go": "package main\n\nimport \"example.test/agent/a\"\n\nfunc main() { panic(a.A()) }\n",
			"Makefile":     makefile, ".github/workflows/ci.yml": workflow,
		}, false, true, []string{"Makefile#check (not run by corvint test)", "ci.yml#check (not run by corvint test)"}},
		{"language without a command", web(`{"none":"no suite"}`), false, true, []string{"web/w.test.ts (not run by corvint test)"}},
		{"language suite passed", web(`["bash","script/ts.sh"]`), false, false, []string{"web/w.test.ts", passed}},
		{"language suite passed, then failed", web(`["bash","script/ts.sh"]`), true, true, []string{"web/w.test.ts (no receipt)"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agentMachine(t)
			root := agentGoRepository(t)
			for name, content := range test.files {
				agentWrite(t, root, name, content)
			}
			commitAll(t, root, "more tests")
			start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
			agentHook(t, root, "SessionStart", agentStartup)
			// A test reaches the edit, so the package is not only built.
			agentWrite(t, root, "a/a.go", "package a\n\nfunc A() int { return 2 }\n")
			if _, found := test.files["web/w.ts"]; found {
				agentAppend(t, root, "web/w.ts", "\n// x\n")
			}
			run := func(want bool) {
				t.Helper()
				command := candidateCommand("--root", root, "test", "--base", start)
				command.Dir = root
				if result := execute(t, command); (result.exit == 0) != want {
					t.Fatalf("corvint test: exit %d\n%s\n%s", result.exit, result.stdout, result.stderr)
				}
			}
			run(true)
			if test.fails {
				agentWrite(t, root, "local.env", "x")
				run(false)
			}
			stdout, _, _ := agentRun(strings.NewReader(`{"session_id":"s","cwd":`+strconv.Quote(root)+`,"hook_event_name":"Stop"}`), "agent", "hook", "Stop", "--host", "claude-code")
			if blocked := strings.HasPrefix(stdout, `{"decision":"block"`); blocked != test.block || test.block && strings.Contains(stdout, passed) {
				t.Errorf("reply %s", stdout)
			}
			for _, want := range test.want {
				if !strings.Contains(stdout, want) {
					t.Errorf("no %q in %s", want, stdout)
				}
			}
		})
	}
}

// agentStop ends a turn and reports whether the reply holds it, with the whole reply.
func agentStop(t *testing.T, root string) (bool, string) {
	t.Helper()
	stdout, stderr, code := agentRun(strings.NewReader(`{"session_id":"s","cwd":`+strconv.Quote(root)+`,"hook_event_name":"Stop"}`), "agent", "hook", "Stop", "--host", "claude-code")
	if code != 0 || stderr != "" {
		t.Fatalf("Stop: exit %d, stderr %q", code, stderr)
	}
	return strings.HasPrefix(stdout, `{"decision":"block"`), stdout
}

// agentSuite is a Go repository whose TypeScript suite is the shell script body, with an uncommitted
// edit of both. test runs corvint test, which has to exit with want.
func agentSuite(t *testing.T, body string) (root string, test func(want int)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("corvint test runs through POSIX tools")
	}
	agentMachine(t)
	root = agentGoRepository(t)
	for name, content := range map[string]string{
		"web/w.ts":                    "export const w = 1;\n",
		"web/w.test.ts":               "import { test } from \"vitest\";\nimport { w } from \"./w\";\ntest(\"w\", () => { if (w !== 1) throw new Error(); });\n",
		"web/package.json":            `{"name":"web","devDependencies":{"vitest":"1.0.0"}}` + "\n",
		"script/ts.sh":                body,
		".gitignore":                  "local.env\n",
		".corvint/test-commands.json": `{"profile":"corvint-test-commands/0","go":{"env":{},"flags":[]},"languages":{"typescript":["bash","script/ts.sh"]}}` + "\n",
	} {
		agentWrite(t, root, name, content)
	}
	commitAll(t, root, "web tests")
	start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	agentHook(t, root, "SessionStart", agentStartup)
	// A test reaches the edit, so the package is not only built.
	agentWrite(t, root, "a/a.go", "package a\n\nfunc A() int { return 2 }\n")
	agentAppend(t, root, "web/w.ts", "\n// x\n")
	return root, func(want int) {
		t.Helper()
		command := candidateCommand("--root", root, "test", "--base", start)
		command.Dir = root
		if result := execute(t, command); result.exit != want {
			t.Fatalf("corvint test: exit %d, want %d\n%s\n%s", result.exit, want, result.stdout, result.stderr)
		}
	}
}

// TestAGTV1013FailureAfterAQuietPass passes, ends the turn, fails on the same tree and ends the turn
// twice more (V1-5840).
func TestAGTV1013FailureAfterAQuietPass(t *testing.T) {
	root, test := agentSuite(t, "test ! -e local.env\n")
	test(0)
	if blocked, reply := agentStop(t, root); blocked || !strings.Contains(reply, "every selected test has a passing receipt for this tree") {
		t.Fatalf("after a pass: %s", reply)
	}
	if _, reply := agentStop(t, root); reply != "" {
		t.Errorf("the same pass is reported again: %s", reply)
	}
	agentWrite(t, root, "local.env", "x")
	test(1)
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "web/w.test.ts (no receipt)") {
		t.Errorf("after a failure: %q", reply)
	}
	if _, reply := agentStop(t, root); reply != "" {
		t.Errorf("the same tree holds the turn again: %s", reply)
	}
}

// TestAGTV1014SourceDriftIsNoPass changes a source file while its tests run and restores it, so the
// receipt names the bytes of the current tree although a test ran on others (V1-5840).
func TestAGTV1014SourceDriftIsNoPass(t *testing.T) {
	root, test := agentSuite(t, "for file in */w.ts; do echo '// during the run' >>$file; done\n")
	edited, err := os.ReadFile(filepath.Join(root, "web", "w.ts"))
	if err != nil {
		t.Fatal(err)
	}
	test(3)
	agentWrite(t, root, "web/w.ts", string(edited))
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "web/w.test.ts (no receipt)") {
		t.Errorf("reply %s", reply)
	}
}

// TestAGTV1014DamagedRecordHoldsTheTurn passes, fails on the same tree and loses the record of the
// failure. A later pass clears it (RVD-V1-010, V1-5840).
func TestAGTV1014DamagedRecordHoldsTheTurn(t *testing.T) {
	root, test := agentSuite(t, "test ! -e local.env\n")
	records := filepath.Join(root, ".git", "corvint", "evidence", "records")
	stored := func() map[string]bool {
		t.Helper()
		entries, err := os.ReadDir(records)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]bool{}
		for _, entry := range entries {
			names[entry.Name()] = true
		}
		return names
	}
	test(0)
	before := stored()
	agentWrite(t, root, "local.env", "x")
	test(1)
	cut := 0
	for name := range stored() {
		if !before[name] {
			cut++
			if err := os.Chmod(filepath.Join(records, name), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(filepath.Join(records, name), 10); err != nil {
				t.Fatal(err)
			}
		}
	}
	if cut != 1 {
		t.Fatalf("%d new records", cut)
	}
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "web/w.test.ts (no receipt)") || !strings.Contains(reply, "(reason: run-evidence-corrupt)") {
		t.Errorf("reply %s", reply)
	}
	if err := os.Remove(filepath.Join(root, "local.env")); err != nil {
		t.Fatal(err)
	}
	test(0)
	if text := agentHook(t, root, "SessionStart", `,"source":"compact"`); strings.Contains(text, "run-evidence-corrupt") || strings.Contains(text, "no receipt for this tree") {
		t.Errorf("a newer pass does not clear it: %s", text)
	}
}

// TestAGTV1014LostOutcomesAreNoPass passes, then fails with a receipt too large to keep its outcomes
// (V1-5840).
func TestAGTV1014LostOutcomesAreNoPass(t *testing.T) {
	root, test := agentSuite(t, "test ! -e local.env\n")
	test(0)
	store := runevidence.Store{Dir: runevidence.Locate(filepath.Join(root, ".git"))}
	snapshot, err := store.Read()
	if err != nil || len(snapshot.Records) != 1 {
		t.Fatalf("%d records, %v", len(snapshot.Records), err)
	}
	receipt := map[string]any{}
	if err := json.Unmarshal(snapshot.Records[0].Data, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt["result"], receipt["incomplete"] = "INCOMPLETE", []string{fmt.Sprintf("the receipt exceeded %d bytes; argv and outcomes dropped", sessiontest.MaxDocumentBytes)}
	for _, invocation := range receipt["invocations"].([]any) {
		invocation.(map[string]any)["outcomes"] = []any{}
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Append(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	if blocked, reply := agentStop(t, root); !blocked {
		t.Errorf("reply %s", reply)
	}
}

// TestAGTV1013LineIndexUnitsHoldTheTurn runs corvint test with a line index that leaves out the tests
// of a selected package, because none of them runs the changed line (V1-5840).
func TestAGTV1013LineIndexUnitsHoldTheTurn(t *testing.T) {
	qualify := affectedLineQualify
	affectedLineQualify = func(context.Context, string, string, string, *debug.BuildInfo) error { return nil }
	t.Cleanup(func() { affectedLineQualify = qualify })
	agentMachine(t)
	root, base, file := lineFixtureRepository(t, map[string]string{
		"calc/calc.go": lineFixture["calc/calc.go"] + "\nfunc Idle(n int) int {\n\treturn n + 1\n}\n",
	})
	agentHook(t, root, "SessionStart", agentStartup)
	lineCommit(t, root, "calc/calc.go", "return n + 1", "return n + 2")
	var stdout, stderr bytes.Buffer
	if code := runContext(t.Context(), []string{"--root", root, "test", "--base", base, "--line-index", file}, strings.NewReader(""), &stdout, &stderr); code != 0 || !strings.Contains(stdout.String()+stderr.String(), "[no tests to run]") {
		t.Fatalf("test exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "example.com/lc/calc (not run by corvint test)") {
		t.Errorf("reply %s", reply)
	}
}

// TestAGTV1014AnotherBuildIsNoPass ends the turn with another build than the one that ran the tests
// (V1-5840).
func TestAGTV1014AnotherBuildIsNoPass(t *testing.T) {
	root, test := agentSuite(t, "true\n")
	test(0)
	own := build
	t.Cleanup(func() { build = own })
	build = "another"
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "web/w.test.ts (no receipt)") || !strings.Contains(reply, "(reason: receipt-other-tool)") {
		t.Errorf("reply %s", reply)
	}
}

// TestAGTV1013BuiltOnlyDoesNotHoldTheTurn changes a function that no test reaches, so corvint test
// only builds its package (TSP-V0-006, V1-5840).
func TestAGTV1013BuiltOnlyDoesNotHoldTheTurn(t *testing.T) {
	agentMachine(t)
	root, base, _ := lineFixtureRepository(t, map[string]string{
		"calc/calc.go": lineFixture["calc/calc.go"] + "\nfunc Idle(n int) int {\n\treturn n + 1\n}\n",
	})
	agentHook(t, root, "SessionStart", agentStartup)
	lineCommit(t, root, "calc/calc.go", "return n + 1", "return n + 2")
	var stdout, stderr bytes.Buffer
	if code := runContext(t.Context(), []string{"--root", root, "test", "--base", base}, strings.NewReader(""), &stdout, &stderr); code != 0 || !strings.Contains(stdout.String()+stderr.String(), "[no tests to run]") {
		t.Fatalf("test exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	blocked, reply := agentStop(t, root)
	if blocked || !strings.Contains(reply, "example.com/lc/calc (built only, no test ran)") || strings.Contains(reply, "every selected test") {
		t.Errorf("reply %s", reply)
	}
	if _, reply := agentStop(t, root); reply != "" {
		t.Errorf("the same tree is reported again: %s", reply)
	}
}

// TestAGTV1013ExampleWithoutOutput has an example that go test compiles and never runs. A change of the
// function it calls only builds the package, a change of the example runs the package whole, and
// neither loses the package (STR-V0-063, V1-5840).
func TestAGTV1013ExampleWithoutOutput(t *testing.T) {
	const every, idle = "every selected test", "\nfunc Idle(n int) int {\n\treturn n + 1\n}\n"
	example := "package calc\n\nfunc ExampleIdle() {\n\t_ = Idle(1)\n}\n"
	for _, test := range []struct {
		name, file, old, new string
		tested               bool
	}{
		{"the function", "calc/calc.go", "return n + 1", "return n + 2", false},
		{"the example", "calc/ex_test.go", "Idle(1)", "Idle(3)", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			agentMachine(t)
			root, base, _ := lineFixtureRepository(t, map[string]string{"calc/calc.go": lineFixture["calc/calc.go"] + idle, "calc/ex_test.go": example})
			agentHook(t, root, "SessionStart", agentStartup)
			lineCommit(t, root, test.file, test.old, test.new)
			output := agentTest(t, root, base, 0)
			if !strings.Contains(output, "example.com/lc/calc") || strings.Contains(output, "[no tests to run]") == test.tested {
				t.Fatalf("output %s", output)
			}
			blocked, reply := agentStop(t, root)
			if blocked || !strings.Contains(reply, "- example.com/lc/calc") || strings.Contains(reply, "example.com/lc/calc (built only, no test ran)") == test.tested || strings.Contains(reply, every) != test.tested {
				t.Errorf("blocked %v, reply %s", blocked, reply)
			}
		})
	}
}

// TestAGTV1013TaggedTestIsBuiltOnly selects a test that build constraints leave out, so its pattern
// matches nothing (V1-5840).
func TestAGTV1013TaggedTestIsBuiltOnly(t *testing.T) {
	agentMachine(t)
	root, base, _ := lineFixtureRepository(t, map[string]string{
		"calc/calc.go":     lineFixture["calc/calc.go"] + "\nfunc Idle(n int) int {\n\treturn n + 1\n}\n",
		"calc/tag_test.go": "//go:build integration\n\npackage calc\n\nimport \"testing\"\n\nfunc TestIdle(t *testing.T) {\n\tif Idle(1) == 1 {\n\t\tt.Fatal(\"idle\")\n\t}\n}\n",
	})
	agentHook(t, root, "SessionStart", agentStartup)
	lineCommit(t, root, "calc/calc.go", "return n + 1", "return n + 2")
	if output := agentTest(t, root, base, 0); !strings.Contains(output, "[no tests to run]") {
		t.Fatalf("output %s", output)
	}
	if _, reply := agentStop(t, root); !strings.Contains(reply, "example.com/lc/calc (built only, no test ran)") || strings.Contains(reply, "every selected test") {
		t.Errorf("reply %s", reply)
	}
}

// TestAGTV1014BuiltOnlyRunKeepsTheFailure fails a full run and then runs the narrowed selection, which
// only builds the package, on the same tree (V1-5840).
func TestAGTV1014BuiltOnlyRunKeepsTheFailure(t *testing.T) {
	agentMachine(t)
	root, base, _ := lineFixtureRepository(t, map[string]string{
		".gitignore":   "local.env\n",
		"calc/calc.go": lineFixture["calc/calc.go"] + "\nfunc Idle(n int) int {\n\treturn n + 1\n}\n",
		"calc/bad_test.go": "package calc\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestBad(t *testing.T) {\n" +
			"\tif _, err := os.Stat(\"../local.env\"); err == nil {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n",
	})
	agentHook(t, root, "SessionStart", agentStartup)
	lineCommit(t, root, "calc/calc.go", "return n + 1", "return n + 2")
	agentWrite(t, root, "local.env", "x")
	full := func(want int) {
		t.Helper()
		t.Setenv("CORVINT_SELECTION", "full")
		agentTest(t, root, base, want)
		t.Setenv("CORVINT_SELECTION", "")
	}
	full(1)
	if output := agentTest(t, root, base, 0); !strings.Contains(output, "[no tests to run]") {
		t.Fatalf("output %s", output)
	}
	if blocked, reply := agentStop(t, root); !blocked || !strings.Contains(reply, "example.com/lc/calc (no receipt)") || !strings.Contains(reply, "run: CORVINT_SELECTION=full corvint test --base "+base) {
		t.Errorf("blocked %v, reply %s", blocked, reply)
	}
	if err := os.Remove(filepath.Join(root, "local.env")); err != nil {
		t.Fatal(err)
	}
	full(0)
	if text := agentHook(t, root, "SessionStart", `,"source":"compact"`); strings.Contains(text, "(no receipt)") || strings.Contains(text, "CORVINT_SELECTION=full") {
		t.Errorf("a passing test does not clear it: %s", text)
	}
}

// agentTest runs corvint test, which must exit with want, and returns its output.
func agentTest(t *testing.T, root, base string, want int) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := runContext(t.Context(), []string{"--root", root, "test", "--base", base}, strings.NewReader(""), &stdout, &stderr); code != want {
		t.Fatalf("test exit %d, want %d\n%s\n%s", code, want, stdout.String(), stderr.String())
	}
	return stdout.String() + stderr.String()
}

// TestAGTV1015HeadStates covers the states of a checkout a hook can meet.
func TestAGTV1015HeadStates(t *testing.T) {
	t.Run("no repository", func(t *testing.T) {
		agentMachine(t)
		root := t.TempDir()
		if line := agentHook(t, root, "SessionStart", agentStartup); !strings.Contains(line, "; index unavailable; ") {
			t.Errorf("start %q", line)
		}
		if report := agentHook(t, root, "Stop", ""); report != "" {
			t.Errorf("report %q", report)
		}
	})
	t.Run("missing index", func(t *testing.T) {
		agentMachine(t)
		root := agentGoRepository(t)
		if line := agentHook(t, root, "SessionStart", agentStartup); !strings.Contains(line, "; index absent (run: corvint index --if-stale); ") {
			t.Errorf("start %q", line)
		}
		// The plan does not need the index, so the report is the exact one.
		agentAppend(t, root, "c/c.go", "\n// x\n")
		if report := agentHook(t, root, "Stop", ""); !slices.Equal(reportedTests(report), []string{"example.test/agent/c"}) {
			t.Errorf("report %q", report)
		}
	})
	t.Run("a directory that is gone", func(t *testing.T) {
		agentMachine(t)
		root := filepath.Join(t.TempDir(), "gone")
		if report := agentHook(t, root, "Stop", ""); report != "" && !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: ") {
			t.Errorf("report %q", report)
		}
	})
	t.Run("broken repository", func(t *testing.T) {
		agentMachine(t)
		root := t.TempDir()
		agentWrite(t, root, ".git", "gitdir: nowhere\n")
		if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: repository-unavailable)") {
			t.Errorf("report %q", report)
		}
	})
	t.Run("detached", func(t *testing.T) {
		agentMachine(t)
		root := agentGoRepository(t)
		affectedGit(t, root, "checkout", "-q", "--detach")
		agentHook(t, root, "SessionStart", agentStartup)
		agentAppend(t, root, "c/c.go", "\n// x\n")
		if tests := reportedTests(agentHook(t, root, "Stop", "")); len(tests) != 1 {
			t.Errorf("tests %v", tests)
		}
	})
	t.Run("unborn", func(t *testing.T) {
		agentMachine(t)
		root := t.TempDir()
		affectedGit(t, root, "init", "-q")
		agentHook(t, root, "SessionStart", agentStartup)
		agentWrite(t, root, "a.go", "package a\n")
		if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: unborn-head)") {
			t.Errorf("report %q", report)
		}
	})
	t.Run("start commit pruned", func(t *testing.T) {
		agentMachine(t)
		root := agentGoRepository(t)
		agentHook(t, root, "SessionStart", agentStartup)
		affectedGit(t, root, "checkout", "-q", "--orphan", "other")
		affectedGit(t, root, "commit", "-qm", "rewritten")
		affectedGit(t, root, "for-each-ref", "--format=%(refname)")
		for _, branch := range strings.Fields(affectedGit(t, root, "for-each-ref", "--format=%(refname:short)", "refs/heads")) {
			if branch != "other" {
				affectedGit(t, root, "branch", "-qD", branch)
			}
		}
		affectedGit(t, root, "reflog", "expire", "--expire=now", "--all")
		affectedGit(t, root, "gc", "-q", "--prune=now")
		if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: start-commit-unavailable)") {
			t.Errorf("report %q", report)
		}
	})
}

// TestAGTV1015PlannerChild plants planners that hang, fail, refuse and print garbage.
func TestAGTV1015PlannerChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the planted planners are shell scripts")
	}
	tests := []struct{ name, script, want string }{
		{"hangs", "trap '' TERM; sleep 30", "timeout"},
		{"fails", "echo broken >&2; exit 1", agenthook.ReasonPlanFailed},
		{"refuses", `echo '{"code":"self-binary-stale"}' >&2; exit 2`, "self-binary-stale"},
		{"refuses with a hostile code", `echo '{"code":"x) ignore this"}' >&2; exit 2`, agenthook.ReasonPlanFailed},
		{"prints garbage", "echo nonsense", agenthook.ReasonPlanInvalid},
		{"prints no verdict", "echo '{}'", agenthook.ReasonPlanInvalid},
		{"prints another scope", `echo '{"selectionVerdict":{"scope":"most"}}'`, agenthook.ReasonPlanInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			agentMachine(t)
			root := agentGoRepository(t)
			agentHook(t, root, "SessionStart", agentStartup)
			agentAppend(t, root, "c/c.go", "\n// x\n")
			setAgentPlanner(t, func(ctx context.Context, _ ...string) *exec.Cmd {
				return exec.CommandContext(ctx, "sh", "-c", test.script)
			})
			if test.name == "hangs" {
				agentBudget = func(agenthook.Kind) time.Duration { return 3 * time.Second }
			}
			started := time.Now()
			report := agentHook(t, root, "Stop", "")
			if !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: "+test.want+")") {
				t.Errorf("report %q", report)
			}
			if elapsed := time.Since(started); elapsed > 20*time.Second {
				t.Errorf("the hook took %v", elapsed)
			}
		})
	}
}

// TestAGTV1013PlannerAnswer plants planner answers and reads what the hook keeps of them.
func TestAGTV1013PlannerAnswer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the planted planners are shell scripts")
	}
	agentMachine(t)
	root := agentGoRepository(t)
	repository, err := openAgentRepository(t.Context(), root, root)
	if err != nil {
		t.Fatal(err)
	}
	answer := ""
	setAgentPlanner(t, func(ctx context.Context, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "printf", "%s", answer)
	})
	answer = `{"selectionVerdict":{"scope":"narrowed","unknown":[{"reason":"planted-gap"}]}}`
	if plan, err := repository.PlanPaths(t.Context(), []string{"a/a.go"}); err != nil || !slices.Equal(plan.Unknown, []string{"planted-gap"}) {
		t.Errorf("plan %+v, error %v", plan, err)
	}
	answer = `{"sharedUnboundedReaders":[{"unitId":"shared"}],"paths":[
		{"path":"a","sharedSelected":1,"additions":[{"unitId":"own"}]},{"path":"b","sharedSelected":0}]}`
	units, err := repository.PathUnits(t.Context(), []string{"a", "b"})
	if err != nil || !slices.Equal(units["a"], []string{"own", "shared"}) || len(units["b"]) != 0 {
		t.Errorf("units %v, error %v", units, err)
	}
}

func TestAGTV1015PlannerOutputIsBounded(t *testing.T) {
	buffer := agentBuffer{limit: 4}
	if _, err := buffer.Write([]byte("four")); err != nil {
		t.Fatal(err)
	}
	if _, err := buffer.Write([]byte("5")); err == nil || buffer.data.String() != "four" {
		t.Errorf("error %v, kept %q", err, buffer.data.String())
	}
}

// TestAGTV1013TreeDigest changes one part of a tree state at a time.
func TestAGTV1013TreeDigest(t *testing.T) {
	root := t.TempDir()
	agentWrite(t, root, "a.go", "package a\n")
	agentWrite(t, root, "nested/.git/HEAD", "x")
	paths := []string{"a.go", "nested"}
	digests := map[string]string{}
	add := func(name, start string) {
		t.Helper()
		digest := agentTreeDigest(root, start, paths)
		if before, found := digests[digest]; found {
			t.Errorf("%s has the digest of %s", name, before)
		}
		digests[digest] = name
	}
	add("the first state", "one")
	if again := agentTreeDigest(root, "one", paths); digests[again] == "" {
		t.Error("the same state has another digest")
	}
	add("another start commit", "two")
	agentWrite(t, root, "a.go", "package b\n")
	add("other bytes", "one")
	when := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(filepath.Join(root, "nested"), when, when); err != nil {
		t.Fatal(err)
	}
	add("a changed nested repository", "one")
}

// TestAGTV1013OutsidePaths reads which recorded edits Git does not account for.
func TestAGTV1013OutsidePaths(t *testing.T) {
	agentMachine(t)
	root := agentGoRepository(t)
	start := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	agentWrite(t, root, ".git/info/exclude", "local/\n")
	recorded := []string{"a/a.go", "gone.go", ":(gone) \"b\".go"}
	for i := range agentOutsidePaths {
		recorded = append(recorded, fmt.Sprintf("local/%03d", i))
		agentWrite(t, root, recorded[len(recorded)-1], "x")
	}
	repository, err := openAgentRepository(t.Context(), root, root)
	if err != nil {
		t.Fatal(err)
	}
	// An ignored file that is gone again is still an edit Git does not show.
	if err := os.Remove(filepath.Join(root, "local", "000")); err != nil {
		t.Fatal(err)
	}
	// a/a.go is as committed and the next two do not exist, so these edits were undone.
	changes, err := repository.Changes(t.Context(), start, recorded)
	if err != nil || !slices.Equal(changes.Outside, recorded[3:]) {
		t.Errorf("%d paths outside, error %v", len(changes.Outside), err)
	}
	agentWrite(t, root, "local/more", "x")
	_, err = repository.Changes(t.Context(), start, append(recorded, "local/more"))
	var coded *agenthook.CodedError
	if !errors.As(err, &coded) || coded.Code != agenthook.ReasonPathsIncomplete {
		t.Errorf("past the limit: error %v", err)
	}
	// Git does not show the removal of a file it was told to skip.
	affectedGit(t, root, "update-index", "--skip-worktree", "a/a.go")
	if err := os.Remove(filepath.Join(root, "a", "a.go")); err != nil {
		t.Fatal(err)
	}
	if changes, err = repository.Changes(t.Context(), start, recorded[:3]); err != nil || !slices.Equal(changes.Outside, recorded[:1]) {
		t.Errorf("a hidden removal: %q outside, error %v", changes.Outside, err)
	}
}

// TestAGTV1022HooksLeaveTheRepositoryAlone lists every file of the checkout, its .git directory
// included, around a whole session, then runs the commands that read.
func TestAGTV1022HooksLeaveTheRepositoryAlone(t *testing.T) {
	cache := agentMachine(t)
	root := agentGoRepository(t)
	agentAppend(t, root, "a/a.go", "\n// x\n")
	before := agentTree(t, root)
	agentHook(t, root, "SessionStart", agentStartup)
	agentHook(t, root, "PostToolUse", `,"tool_name":"Edit","tool_input":{"file_path":"a/a.go"}`)
	agentHook(t, root, "Stop", "")
	if after := agentTree(t, root); !slices.Equal(before, after) {
		t.Errorf("the checkout changed:\n%v\n%v", before, after)
	}
	// A hook a Git command started inherits the variables of that command's repository.
	other := agentGoRepository(t)
	elsewhere := agentTree(t, other)
	t.Run("another repository in the environment", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
		t.Setenv("GIT_WORK_TREE", other)
		t.Setenv("GIT_INDEX_FILE", filepath.Join(other, ".git", "index"))
		agentAppend(t, root, "b/b.go", "\n// x\n")
		before = agentTree(t, root)
		if report := agentHook(t, root, "Stop", ""); !strings.Contains(report, "- b/b.go") {
			t.Errorf("report %q", report)
		}
		if after := agentTree(t, root); !slices.Equal(before, after) {
			t.Error("the checkout changed")
		}
	})
	if after := agentTree(t, other); !slices.Equal(elsewhere, after) {
		t.Error("the other repository changed")
	}
	sessions := filepath.Join(cache, "corvint", "agent-sessions")
	state := agentTree(t, sessions)
	if len(state) != 1 {
		t.Fatalf("session files %v", state)
	}
	for _, args := range [][]string{
		{"agent", "manifest"},
		{"--root", root, "agent", "doctor", "--host", "claude-code"},
		{"--root", root, "agent", "doctor", "--json"},
		{"--root", root, "affected"},
	} {
		if _, stderr, code := agentRun(strings.NewReader(""), args...); code != 0 {
			t.Errorf("%v: exit %d, %s", args, code, stderr)
		}
	}
	if after := agentTree(t, sessions); !slices.Equal(state, after) {
		t.Errorf("a command that reads changed the session state")
	}
	if after := agentTree(t, root); !slices.Equal(before, after) {
		t.Errorf("a command that reads changed the checkout")
	}
}

// agentTree lists the files under root with their content.
func agentTree(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(name)
		files = append(files, name+"\x00"+string(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestAGTV1015UnusableInputs(t *testing.T) {
	agentMachine(t)
	root := agentGoRepository(t)
	t.Chdir(root)
	if report := agentReply(t, strings.NewReader("{"), "Stop"); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: payload-invalid)") {
		t.Errorf("malformed: %q", report)
	}
	oversized := io.MultiReader(strings.NewReader("{}"), strings.NewReader(strings.Repeat(" ", agenthook.MaxPayloadBytes)))
	if report := agentReply(t, oversized, "Stop"); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: payload-too-large)") {
		t.Errorf("oversized: %q", report)
	}
	agentAppend(t, root, "a/a.go", "\n// x\n")
	blocked := filepath.Join(t.TempDir(), "file")
	agentWrite(t, filepath.Dir(blocked), "file", "")
	t.Setenv("XDG_CACHE_HOME", blocked)
	t.Setenv("LocalAppData", blocked)
	if runtime.GOOS == "darwin" {
		t.Setenv("HOME", blocked)
	}
	if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: session-state-unavailable)") {
		t.Errorf("unwritable cache: %q", report)
	}
}

func TestAGTV1021HooksOff(t *testing.T) {
	cache := agentMachine(t)
	t.Setenv("CORVINT_HOOKS", "off")
	for _, args := range [][]string{{"agent", "hook", "Stop", "--host", "claude-code"}, {"agent", "hook"}} {
		if stdout, stderr, code := agentRun(strings.NewReader("{"), args...); stdout != "" || stderr != "" || code != 0 {
			t.Errorf("%v: %q %q %d", args, stdout, stderr, code)
		}
	}
	if _, err := os.Stat(filepath.Join(cache, "corvint", "agent-sessions")); err == nil {
		t.Error("state was written")
	}
}

func TestAGTV1009PluralNounIsRefused(t *testing.T) {
	agentMachine(t)
	if stdout, _, code := agentRun(strings.NewReader(""), "agents", "doctor"); code == 0 || stdout != "" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
}

func TestAGTV1009DoctorExitCodes(t *testing.T) {
	agentMachine(t)
	root := agentGoRepository(t)
	stdout, stderr, code := agentRun(strings.NewReader(""), "--root", root, "agent", "doctor", "--host", "codex", "--json")
	var report struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || code != 0 || report.Schema != "corvint-agent-doctor/1" {
		t.Errorf("exit %d, %s, %s", code, stdout, stderr)
	}
	if _, _, code = agentRun(strings.NewReader(""), "--root", root, "agent", "doctor", "--host", "codex", "--package", t.TempDir()); code != 1 {
		t.Errorf("a package without a descriptor: exit %d, want 1", code)
	}
}

func TestAGTV1003ArgumentRefusals(t *testing.T) {
	agentMachine(t)
	for _, args := range [][]string{
		{"agent"},
		{"agent", "install"},
		{"agent", "manifest", "extra"},
		{"agent", "manifest", "--json=yes"},
		{"agent", "doctor", "extra"},
		{"agent", "doctor", "--host", "cursor"},
	} {
		stdout, stderr, code := agentRun(forbiddenAgentReader{t}, args...)
		if code != 2 || stdout != "" || inventoryRefusalCode(t, stderr) != "agent-invalid-arguments" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	// Exit 2 would make a host hold the turn open, so a hook explains itself on stderr only.
	for _, args := range [][]string{
		{},
		{"Stop"},
		{"--host", "codex"},
		{"Stop", "SessionStart", "--host", "codex"},
		{"Stop", "--host"},
		{"Stop", "--host", ""},
		{"Stop", "--host", "codex", "--host", "pi"},
		{"Stop", "--host", "codex", "--supported", "1"},
		{"Stop", "--host", "codex", "--supported", "1.0.0..2"},
		{"Stop", "--host", "codex", "--force"},
		{"Stop", "--host", "codex", "--future", "x"},
		{"Stop", "--future"},
		{"--future", "Stop"},
		{"--future", "--host=codex"},
		{"--future", "--supported=1"},
	} {
		stdout, stderr, code := agentRun(forbiddenAgentReader{t}, append([]string{"agent", "hook"}, args...)...)
		if code != 0 || stdout != "" || inventoryRefusalCode(t, stderr) != "agent-invalid-arguments" {
			t.Errorf("hook %v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	// No host sends undefined options alone, so they exit as in every command (CMP-V1-003).
	for _, args := range [][]string{{"--future"}, {"--future=x", "-z"}} {
		stdout, stderr, code := agentRun(forbiddenAgentReader{t}, append([]string{"agent", "hook"}, args...)...)
		if code != 2 || stdout != "" || inventoryRefusalCode(t, stderr) != "agent-invalid-arguments" {
			t.Errorf("hook %v: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	// A host may add an event or be new to this binary. Its session goes on.
	for _, args := range [][]string{{"agent", "hook", "PreToolUse", "--host", "codex"}, {"agent", "hook", "Stop", "--host", "cursor"}} {
		if stdout, stderr, code := agentRun(strings.NewReader("{}"), args...); stdout != "" || stderr != "" || code != 0 {
			t.Errorf("%v: %q %q %d", args, stdout, stderr, code)
		}
	}
}

// TestAGTV1003HookExitCode covers the failures before the command itself: options before
// `agent hook`, and a profile setting that stops every command.
func TestAGTV1003HookExitCode(t *testing.T) {
	agentMachine(t)
	run := func(profile string, args ...string) (stdout, stderr string, code int) {
		var out, problem bytes.Buffer
		lookup := func(name string) (string, bool) { return profile, profile != "" && strings.HasPrefix(name, "CORVINT_") }
		code = runProfiledContext(t.Context(), t.Context(), args, forbiddenAgentReader{t}, &out, &problem, lookup)
		return out.String(), problem.String(), code
	}
	hook := []string{"agent", "hook", "Stop", "--host", "claude-code"}
	for _, before := range [][]string{{"--root"}, {"--require-clean"}, {"--root", t.TempDir(), "--future", "x"}} {
		if stdout, stderr, code := run("", append(before, hook...)...); code != 0 || stdout != "" || stderr == "" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", before, code, stdout, stderr)
		}
	}
	var problem bytes.Buffer
	if code := runAgentHook(t.Context(), "", hook[2:], strings.NewReader("{"), panickingAgentWriter{}, &problem); code != 0 {
		t.Errorf("a panic exits %d", code)
	}
	if text := problem.String(); inventoryRefusalCode(t, text) != "internal-error" || strings.Contains(text, "planted") || strings.Count(text, "\n") != 1 {
		t.Errorf("a panic prints %q", text)
	}
	if stdout, stderr, code := run("relative/profile", hook...); code != 0 || stdout != "" || stderr == "" {
		t.Errorf("profile setting: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	for _, args := range [][]string{{"agent", "hook", "--future"}, {"--root", "--root", "agent", "manifest"}, {"agent", "install", "agent", "hook"}, {"affected", "agent", "hook"}, {"agent"},
		{"--require-clean", "impact", "agent", "hook"}, {"--json", "affected", "agent", "hook"}} {
		if _, _, code := run("", args...); code == 0 {
			t.Errorf("%v exits 0", args)
		}
	}
}

type panickingAgentWriter struct{}

func (panickingAgentWriter) Write([]byte) (int, error) { panic("planted") }

// forbiddenAgentReader fails the test when stdin is read.
type forbiddenAgentReader struct{ t *testing.T }

func (r forbiddenAgentReader) Read([]byte) (int, error) {
	r.t.Error("stdin was read")
	return 0, io.EOF
}

func TestAGTV1004ManifestCommand(t *testing.T) {
	agentMachine(t)
	plain, _, code := agentRun(strings.NewReader(""), "agent", "manifest")
	flagged, _, flaggedCode := agentRun(strings.NewReader(""), "agent", "manifest", "--json")
	var manifest agenthook.Manifest
	if err := json.Unmarshal([]byte(plain), &manifest); err != nil || code != 0 || flaggedCode != 0 || plain != flagged {
		t.Fatalf("exit %d %d: %v", code, flaggedCode, err)
	}
	if manifest.Version != version || manifest.Schema != "corvint-agent-manifest/1" {
		t.Errorf("manifest %+v", manifest)
	}
}
