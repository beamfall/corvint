// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/agenthook"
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
		tests = append(tests, strings.TrimSuffix(name, " (no receipt)"))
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
	agentAppend(t, root, "a/a.go", "\n// y\n")
	if report = agentHook(t, root, "Stop", ""); !strings.Contains(report, "example.test/agent/a (no receipt)") {
		t.Errorf("a receipt of another tree counted: %q", report)
	}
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

// TestAGTV1022HooksLeaveTheRepositoryAlone lists every file of the checkout, its .git directory
// included, around a whole session, then runs the commands that read.
func TestAGTV1022HooksLeaveTheRepositoryAlone(t *testing.T) {
	cache := agentMachine(t)
	root := agentGoRepository(t)
	agentAppend(t, root, "a/a.go", "\n// x\n")
	affectedGit(t, root, "status", "--porcelain")
	before := agentTree(t, root)
	agentHook(t, root, "SessionStart", agentStartup)
	agentHook(t, root, "PostToolUse", `,"tool_name":"Edit","tool_input":{"file_path":"a/a.go"}`)
	agentHook(t, root, "Stop", "")
	if after := agentTree(t, root); !slices.Equal(before, after) {
		t.Errorf("the checkout changed:\n%v\n%v", before, after)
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
	if runtime.GOOS != "darwin" {
		if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: session-state-unavailable)") {
			t.Errorf("unwritable cache: %q", report)
		}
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
		{"agent", "hook"},
		{"agent", "hook", "Stop"},
		{"agent", "hook", "--host", "codex"},
		{"agent", "hook", "Stop", "SessionStart", "--host", "codex"},
		{"agent", "hook", "Stop", "--host"},
		{"agent", "hook", "Stop", "--host", "codex", "--host", "pi"},
		{"agent", "hook", "Stop", "--host", "codex", "--supported", "1"},
		{"agent", "hook", "Stop", "--host", "codex", "--force"},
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
	// A host may add an event or be new to this binary. Its session goes on.
	for _, args := range [][]string{{"agent", "hook", "PreToolUse", "--host", "codex"}, {"agent", "hook", "Stop", "--host", "cursor"}} {
		if stdout, stderr, code := agentRun(strings.NewReader("{}"), args...); stdout != "" || stderr != "" || code != 0 {
			t.Errorf("%v: %q %q %d", args, stdout, stderr, code)
		}
	}
}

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
